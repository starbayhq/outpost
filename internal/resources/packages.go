package resources

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/system"
)

// Packages installs the requested apt packages that are missing from the host.
type Packages struct {
	// Names gives the package names in their requested order.
	Names []string
	// BeforeInstall rechecks prerequisites that must hold after the apt refresh.
	BeforeInstall func(system.Facts) error
}

// ID returns the stock package resource ID.
func (Packages) ID() string { return "core/apt-packages:tools" }

// ReportPackages combines explicit package lists. Never look through a guard.
func ReportPackages(f system.Facts, components []Component) system.Facts {
	var groups [][]string
	for _, c := range components {
		for _, r := range c.Resources {
			for id, ok := r.(identified); ok; id, ok = r.(identified) {
				r = id.Resource
			}
			if p, ok := r.(Packages); ok && !slices.ContainsFunc(p.Names, func(n string) bool { return strings.Contains(n, ":") }) {
				groups = append(groups, p.Names)
			}
		}
	}
	return system.WithReportPackages(f, groups)
}

// Inspect reports missing packages and stops on an ambiguous dpkg state.
func (p Packages) Inspect(s system.Facts) (bool, string, error) {
	r, err := p.InspectDetails(s)
	return r.Pending, r.Message, err
}

// InspectDetails retains the exact names behind the displayed request.
func (p Packages) InspectDetails(s system.Facts) (Inspection, error) {
	missing, err := missingPackages(s, p.Names)
	if err != nil {
		return Inspection{}, err
	}
	if len(missing) == 0 {
		return Inspection{Message: "All requested packages are installed."}, nil
	}
	return Inspection{Pending: true, packages: missing, Message: packageRequest(missing)}, nil
}

func packageRequest(missing []string) string {
	return "Refresh apt lists and request missing packages: " + strings.Join(missing, ", ") +
		". Apt resolves dependencies and refuses any package removal."
}

// Apply refreshes apt lists, rechecks missing packages, and requests them with removal disabled.
func (p Packages) Apply(ctx context.Context, s system.System) error {
	plan, _ := ctx.Value(reviewKey{}).(*Inspection)
	missing, err := p.requested(ctx, s, plan)
	if err != nil || len(missing) == 0 {
		return err
	}
	if err := Command(ctx, s, 15*time.Minute, "apt-get update", system.AptUpdate()); err != nil {
		return err
	}
	// Another package manager can finish work while apt refreshes the lists.
	missing, err = p.requested(ctx, s, &Inspection{packages: missing})
	if err != nil || len(missing) == 0 {
		return err
	}
	if p.BeforeInstall != nil {
		if err := p.BeforeInstall(system.NewReadOnly(s)); err != nil {
			return err
		}
	}
	return Command(ctx, s, 30*time.Minute, "apt-get install", system.AptInstall(missing...))
}

func (p Packages) requested(ctx context.Context, s system.Facts, plan *Inspection) ([]string, error) {
	missing, err := missingPackages(s, p.Names)
	// Cancellation can interrupt dpkg-query before it returns complete rows.
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err == nil && plan != nil {
		// A wrapper embedding only Resource forwards the description but loses
		// the structured list. Require the identical request in that case.
		if plan.packages == nil && plan.Message == packageRequest(missing) {
			return missing, nil
		}
		err = plan.CheckChanges(Inspection{packages: missing})
	}
	return missing, err
}

// Command runs a checked argument vector and reports a failed step.
func Command(
	ctx context.Context, s system.System, timeout time.Duration, step string, argv []string,
) error {
	r, err := s.ExecuteContext(ctx, argv, timeout)
	if err == nil && r.Code != 0 {
		err = fmt.Errorf("command exited with status %d", r.Code)
	}
	if err == nil {
		return nil
	}
	if len(argv) != 0 && argv[0] == "apt-get" {
		if diagnostic := aptDiagnostic(r); diagnostic != "" {
			return fmt.Errorf("%s failed: %w\n%s", step, err, diagnostic)
		}
	}
	return fmt.Errorf("%s failed: %w", step, err)
}

func missingPackages(s system.Facts, names []string) ([]string, error) {
	missing, err := system.MissingPackages(s, names)
	if err != nil {
		return nil, fmt.Errorf("%w. Inspect dpkg --audit", err)
	}
	return missing, nil
}

var aptURL = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^[:space:]'"]+`)

func aptDiagnostic(r system.Result) string {
	stream := strings.TrimSpace(r.Err)
	stdout := stream == ""
	if stdout {
		stream = r.Out
	}
	if strings.Contains(stream, "://") {
		stream = aptURL.ReplaceAllString(stream, "[repository URL]")
	}
	var lines []string
	for line := range strings.SplitSeq(output.Redact(stream), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || stdout && !strings.HasPrefix(line, "E:") &&
			!strings.HasPrefix(line, "Err:") && !strings.HasPrefix(line, "Error:") {
			continue
		}
		runes := 0
		for i := range line {
			if runes == 240 {
				line = line[:i] + "..."
				break
			}
			runes++
		}
		lines = append(lines, line)
		if len(lines) == 4 {
			break
		}
	}
	return strings.Join(lines, "\n")
}
