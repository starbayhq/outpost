// Package resources defines the units of work that built-in and extension components declare.
// Each resource inspects live facts for the plan. Apply rechecks pending work before changing
// the host through the system boundary.
package resources

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
)

// Resource describes one item in a plan. Implementations must support repeated inspection.
type Resource interface {
	// ID returns a stable name for use in plans, progress messages and errors.
	ID() string
	// Inspect reads the current state and explains what apply would do. A false result
	// also covers items deliberately left alone. An error stops the plan.
	Inspect(system.Facts) (missing bool, message string, err error)
	// Apply performs the change after the engine rechecks the item under the apply lock.
	Apply(context.Context, system.System) error
}

// CheckDestinations rejects overlapping file declarations and Outpost's own state, even behind guards.
// Guard results can change between inspections. Reserve the active configuration and executable too.
func CheckDestinations(components []Component, reserved ...string) error {
	owners := make(map[string]string)
	for _, c := range components {
		for _, r := range c.Resources {
			for _, path := range filePaths(r) {
				if slices.Contains(reserved, path) || path == paths.Config || path == paths.ApplyLock ||
					strings.HasPrefix(path, paths.StateDir+"/last-") || strings.HasPrefix(path, paths.Logs+"/") {
					return fmt.Errorf("%s declares %s, which Outpost manages itself", r.ID(), path)
				}
				if owner, ok := owners[path]; ok {
					return fmt.Errorf("conflicting file declarations for %s: %s and %s", path, owner, r.ID())
				}
				owners[path] = r.ID()
			}
		}
	}
	return nil
}

// Unwrap only our IDs and guards. A custom wrapper can supply its own Apply.
func underlying(r Resource) Resource {
	switch item := r.(type) {
	case identified:
		return underlying(item.Resource)
	case skipped:
		return underlying(item.Resource)
	}
	return r
}

// AgentHelper identifies installed commands by declaration, never by display ID.
func AgentHelper(r Resource) (string, []string) {
	file, ok := underlying(r).(RootFile)
	if !ok || !file.Replace || file.Mode != 0755 {
		return "", nil
	}
	if file.JobHelper && file.Path == system.JobHelper || slices.Contains([]string{
		"/usr/local/bin/outpost-workspace", "/usr/local/bin/outpost-checkpoint",
		"/usr/local/bin/outpost-browser", "/usr/local/bin/outpost-desktop",
	}, file.Path) {
		for _, name := range file.Capabilities {
			if !paths.ValidName(name) || output.Redact(name) != name {
				return file.Path, nil
			}
		}
		return file.Path, file.Capabilities
	}
	return "", nil
}

func filePaths(r Resource) []string {
	switch item := underlying(r).(type) {
	case Symlink:
		return []string{item.Path}
	case *Script:
		var paths []string
		for _, file := range item.files {
			paths = append(paths, file.Path)
		}
		return paths
	case interface{ FilePaths() []string }:
		return item.FilePaths()
	}
	return nil
}

// Component groups resources and the command predicates they need for one invocation.
type Component struct {
	// Name identifies the component in plan headings and extension resource IDs.
	Name string
	// Requires lists the names of components that must come before this one.
	Requires []string
	// Resources lists the items in inspection and apply order.
	Resources []Resource
	// Query admits additional read-only argument vectors for this invocation.
	Query func([]string) bool
	// Execute admits additional root command vectors for this invocation.
	Execute func([]string) bool
}

// Inspection describes the row for one resource. Pending work takes precedence over
// status-only attention when both apply to a script.
type Inspection struct {
	// Keep the precise change set behind the human-readable row.
	files    []fileChange
	packages []string
	// Pending reports whether apply has work to do.
	Pending bool
	// Waiting marks an unmet prerequisite that apply cannot supply in this plan.
	Waiting bool
	// Attention marks a status row for a script that needs attention without an apply change.
	Attention bool
	// CreateOnly forbids replacing files when an owned file or script planned no replacement.
	CreateOnly bool
	// Skipped marks a guard that prevented inspection. Preserved marks a foreign file.
	Skipped, Preserved bool
	// Replaces marks a pending replacement of an owned file or script.
	Replaces bool
	// KeyWarning describes a missing or unavailable default developer key file.
	KeyWarning string
	// InstalledVersion comes from a verified, single managed launcher.
	InstalledVersion string
	// FirewallConfigured identifies an enabled UFW installation with checked defaults.
	FirewallConfigured bool
	ScriptStatus
	// Message explains the inspection result or failure.
	Message string
	// Brief abbreviates long details for compact text reports.
	Brief string
}

// PlanDetails describes direct requests. Setup and package dependencies can do more.
type PlanDetails struct {
	CreateFiles       []string `json:"create_files,omitempty"`
	ReplaceFiles      []string `json:"replace_files,omitempty"`
	RequestedPackages []string `json:"requested_packages,omitempty"`
	MayRunSetup       bool     `json:"may_run_setup,omitempty"`
}

// PlanDetails uses the reviewed actions without another host inspection.
func (i Inspection) PlanDetails() *PlanDetails {
	setup := i.ScriptKind == "setup"
	if !i.Pending || !setup && len(i.files)+len(i.packages) == 0 {
		return nil
	}
	// Never give a client a partial list or an altered name to match against a policy.
	for _, name := range i.packages {
		if output.Redact(name) != name {
			return nil
		}
	}
	d := &PlanDetails{RequestedPackages: i.packages, MayRunSetup: setup}
	for _, f := range i.files {
		if !utf8.ValidString(f.path) || output.Redact(f.path) != f.path {
			return nil
		}
		if f.state == drift {
			d.ReplaceFiles = append(d.ReplaceFiles, f.path)
		} else {
			d.CreateFiles = append(d.CreateFiles, f.path)
		}
	}
	return d
}

// FilesOnly accepts an unavailable setup check only when publishing that check.
func (i Inspection) FilesOnly(r Resource) bool {
	if len(i.files) == 0 || i.Preserved || i.PlanDetails() == nil {
		return false
	}
	switch item := underlying(r).(type) {
	case RootFile:
		return item.Replace && item.Validation == nil && len(item.Then) == 0
	case *Script:
		return item.scriptBinding != nil && i.Check != "unhealthy" &&
			(i.Check != "unavailable" || i.files[len(i.files)-1].path == item.files[len(item.files)-1].Path)
	}
	return false
}

type reviewKey struct{}

// CheckChanges lets a pending row shrink without approving another file or package.
func (i Inspection) CheckChanges(next Inspection) error {
	for _, change := range next.files {
		if err := i.checkFile(change.path, change.state); err != nil {
			return err
		}
	}
	for _, pkg := range next.packages {
		if !slices.Contains(i.packages, pkg) {
			return fmt.Errorf("%s was not in the reviewed package request. Run plan again.", pkg)
		}
	}
	return nil
}

// ApplyPlanned carries the original review through wrappers to the final write.
func ApplyPlanned(ctx context.Context, s system.System, r Resource, reviewed Inspection) error {
	return r.Apply(context.WithValue(ctx, reviewKey{}, &reviewed), s)
}

// ScriptStatus contains only reportable script fields, including the identity
// of a guarded script. Check and Last are present only when assessed.
type ScriptStatus struct {
	ScriptKind string   `json:"script_kind,omitempty"`
	As         string   `json:"as,omitempty"`
	Check      string   `json:"check,omitempty"`
	Last       *Attempt `json:"last,omitempty"`
	// HistoryOnly marks a completed failure as the sole reason for attention.
	HistoryOnly bool `json:"history_only,omitempty"`
}

// Describe inspects a resource and reports its plan or status state in a single result.
func Describe(ctx context.Context, r Resource, f system.Facts) (Inspection, error) {
	if err := ctx.Err(); err != nil {
		return Inspection{}, err
	}
	switch item := r.(type) {
	case identified:
		return Describe(ctx, item.Resource, f)
	case skipped:
		if reason, err := item.check(f); reason != "" || err != nil {
			return Inspection{Message: reason, Waiting: item.waiting, Skipped: err == nil && !item.waiting}, err
		}
		return Describe(ctx, item.Resource, f)
	case RootFile:
		state, detail, err := item.inspect(f)
		result := Inspection{Pending: state == absent || state == drift, CreateOnly: state == absent,
			Preserved: state == occupied, Replaces: state == drift, Message: detail}
		if result.Pending {
			result.files = []fileChange{{item.Path, state}}
		}
		return result, err
	case *RootFile:
		return Describe(ctx, *item, f)
	case interface {
		InspectDetails(system.Facts) (Inspection, error)
	}:
		return item.InspectDetails(f)
	case *Script:
		return item.describe(f)
	}
	pending, message, err := r.Inspect(f)
	return Inspection{Pending: pending, Message: message}, err
}

// WithID changes a resource's plan ID and forwards its operations and command declarations.
func WithID(r Resource, id string) Resource {
	return identified{r, id}
}

// Unless reports r as present while skip returns a reason. The guard runs during inspection,
// including the engine's recheck before apply.
func Unless(r Resource, skip func(system.Facts) (string, error)) Resource {
	return skipped{r, guard{check: skip}}
}

// WaitFor keeps an unmet prerequisite visible without scheduling the resource.
func WaitFor(r Resource, check func(system.Facts) (string, error)) Resource {
	return skipped{r, guard{check: check, waiting: true}}
}

// Vectors returns the exact root and developer command vectors declared by r.
// A resource without command declarations returns two nil slices.
func Vectors(r Resource) (root, dev [][]string) {
	if declared, ok := r.(interface {
		Vectors() ([][]string, [][]string)
	}); ok {
		return declared.Vectors()
	}
	return nil, nil
}

type identified struct {
	Resource
	id string
}

// ID returns the name assigned by WithID.
func (r identified) ID() string { return r.id }

// Vectors preserves the wrapped resource's command declarations under its new ID.
func (r identified) Vectors() ([][]string, [][]string) { return Vectors(r.Resource) }

type guard struct {
	check   func(system.Facts) (string, error)
	waiting bool
}

type skipped struct {
	Resource
	guard
}

// Inspect checks the guard before inspecting the wrapped resource.
func (r skipped) Inspect(f system.Facts) (bool, string, error) {
	result, err := Describe(context.Background(), r, f)
	return result.Pending || result.Attention, result.Message, err
}

// Vectors preserves the wrapped resource's declarations even when the guard skips the item.
func (r skipped) Vectors() ([][]string, [][]string) { return Vectors(r.Resource) }
