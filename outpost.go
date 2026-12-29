// Package outpost lets a Go program add compiled components to the Starbay Outpost CLI.
// Each factory returns a named component with resources in apply order.
//
//	func webapp(cfg outpost.Config) outpost.Component {
//		return outpost.Component{
//			Name: "webapp",
//			Resources: []outpost.Resource{
//				outpost.DeveloperDir(cfg.Developer, "projects/webapp"),
//			},
//		}
//	}
//
// Call outpost.Main(webapp) from main and pass the same factory to testsupport.Run in tests.
package outpost

import (
	"embed"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

// Main runs the CLI with extra components after the built-ins, in argument order,
// and exits with its status. Each factory must accept a zero Config during
// declaration validation and give its component a stable, unique name.
// Declare Requires even with a zero Config so Main can check the order before host inspection.
func Main(extra ...func(Config) Component) {
	os.Exit(cli.Run(nil, os.Args[1:], system.New(), os.Stdin, os.Stdout, os.Stderr, extra...))
}

// MainForMachine runs a custom build only on an already claimed machine.
// Help, version and operations remain available offline. Outpost never writes the claim.
func MainForMachine(name string, extra ...func(Config) Component) {
	os.Exit(cli.Run(&name, os.Args[1:], system.New(), os.Stdin, os.Stdout, os.Stderr, extra...))
}

// CommandName returns the command name selected at build time for messages and installed units.
func CommandName() string { return paths.Command }

// Config names the Developer account and carries the CreateDeveloper opt-in.
// PathBlock and Codex select workbench features. SSH, Firewall, Tuning, Tailscale
// and DockerRootless select host features.
type Config = config.Config

// ValidateConfig checks component order, file destinations and scripts with
// both a zero Config and the parsed TOML configuration. It returns a zero
// Config on error. It does not check a machine claim, inspect resources or run guards.
func ValidateConfig(data []byte, extra ...func(Config) Component) (Config, error) {
	return cli.ValidateConfig(data, extra)
}

// Component groups Resources under one Name in the order they should be applied.
// Its optional Query and Execute predicates admit additional argument vectors for
// inspection and root execution. Match only the exact vectors the component needs.
// Requires lists the names of built-ins or earlier extra components. Built-ins
// count even when their switches are off. Use Unless to guard resources that
// depend on a setting.
type Component = resources.Component

// Resource describes one change. A custom resource implements these methods.
//
//	ID() string
//	Inspect(outpost.Facts) (missing bool, message string, err error)
//	Apply(context.Context, outpost.System) error
//
// ID is local to the component. Inspect reports whether work is pending and supplies
// the plan message. An error stops inspection. The engine reinspects pending resources before applying them.
// A resource may implement Vectors() (root, dev [][]string) to declare exact commands
// and FilePaths() []string to declare fixed file destinations for conflict checks.
type Resource = resources.Resource

// Script declares a compiled action or probe in a component's resource list.
// Set Kind to "setup", "operation" or "check" and As to "root" or "developer".
// Give it a local Name, a single-line Summary, a Body with a system-interpreter
// shebang and a positive Timeout. A setup requires a Check, an operation may
// supply one, and a check uses Body as its probe. Probes get closed stdin and
// must run silently, exiting 0 for a satisfied check or 1 for an unmet condition.
// Actions inherit the caller's stdin, stdout and stderr.
// Operations may describe their body with Effect ("read-only", "changes",
// "destructive" or "unknown") and single-line Stdin, Output, Prerequisites
// and Verify notes. These are public guidance. A run always requires root
// and records an attempt even for a read-only body.
// Root actions and probes receive machine.developer in OUTPOST_DEVELOPER
// even before the account exists. Developer scripts use USER.
type Script = resources.Script

// EmbeddedText returns a reader for scripts and files compiled into a component.
// A missing file panics during declaration. Use names fixed by the component.
func EmbeddedText(files embed.FS) func(string) string {
	// Both factory passes read the same immutable files.
	var mu sync.Mutex
	cache := make(map[string]string)
	return func(name string) string {
		mu.Lock()
		defer mu.Unlock()
		if text, ok := cache[name]; ok {
			return text
		}
		data, err := files.ReadFile(name)
		if err != nil {
			panic(err)
		}
		text := string(data)
		cache[name] = text
		return text
	}
}

// DeveloperOperation declares a script that runs as the configured developer only on request.
func DeveloperOperation(name, summary string, timeout time.Duration, body string) Script {
	return Script{Kind: "operation", As: "developer", Name: name, Summary: summary, Timeout: timeout, Body: body}
}

// RootOperation declares a script that runs as root only on request.
// Its body can read the configured developer name from OUTPOST_DEVELOPER.
func RootOperation(name, summary string, timeout time.Duration, body string) Script {
	return Script{Kind: "operation", As: "root", Name: name, Summary: summary, Timeout: timeout, Body: body}
}

// Facts provides the read-only host observations and queries available to Inspect.
type Facts = system.Facts

// System adds filesystem changes and root and developer commands to Facts for Apply.
type System = system.System

// File describes one entry returned by Lstat, such as its mode, owner and link count.
type File = system.File

// User identifies a host account by name, UID, GID, home directory and login shell.
type User = system.User

// Result holds a command's exit code, stdout in Out, and stderr or a host diagnostic
// in Err. A refused query can return code -1. Execution methods can also return a Go error.
type Result = system.Result

// Tool identifies a pinned release by Name and Version. Format is "raw", "gz" or
// "tar.gz". AMD64 and ARM64 select the asset for the corresponding architecture.
type Tool = system.Tool

// Asset specifies an HTTPS URL and SHA-256 digest for one architecture.
// Launchers maps each command name in /usr/local/bin to a path in the unpacked tool.
type Asset = system.Asset

// GNUCoreutilsPackage provides the GNU utilities used by the target build.
const GNUCoreutilsPackage = distro.GNUCoreutilsPackage

// WithGNUCoreutils expands the @GNU@ executable prefix in a compiled script.
// For example, /usr/bin/@GNU@mv selects the target's GNU mv.
func WithGNUCoreutils(script string) string {
	return strings.ReplaceAll(script, "@GNU@", distro.GNUPrefix)
}

// AptPackages requests the missing apt packages in names. Its local ID is "apt-packages".
func AptPackages(names ...string) Resource {
	return resources.WithID(resources.Packages{Names: slices.Clone(names)}, "apt-packages")
}

// PinnedTool installs a tool when its launchers and version directory are absent.
// It preserves foreign launchers and reports partial installations. Its local ID is "tool:<name>".
func PinnedTool(tool Tool) Resource {
	return components.PinnedTool(tool)
}

// DeveloperDir creates an absent directory as dev at a clean path relative to dev's home.
// Its local ID is "dev-dir:<relative>".
func DeveloperDir(dev, relative string) Resource {
	return components.DeveloperItem("dev-dir:"+relative, dev, relative, nil)
}

// DeveloperFile writes content as dev at an absent, clean path relative to dev's home.
// Its local ID is "dev-file:<relative>".
func DeveloperFile(dev, relative, content string) Resource {
	return components.DeveloperItem("dev-file:"+relative, dev, relative, &content)
}

// RootFile creates a root:root file at mode 0644 when its clean absolute path is
// absent under an existing trusted directory. Its local ID is "root-file:<path>".
func RootFile(path, content string) Resource {
	return resources.RootFile{Path: path, Content: content}
}

// OwnedFile manages content and mode at an absolute path reserved for the component.
// It creates missing parents under trusted directories and replaces a regular, single-link
// root:root file when its bytes or mode differ. Content is limited to 8 MiB.
// A zero mode selects 0644. Set only permission bits in 0755.
// After publication, apply runs each command in then as root in order. If one fails,
// the file stays in place and apply reports the remaining vectors for manual recovery.
// Its local ID is "file:<path>".
func OwnedFile(path, content string, mode fs.FileMode, then ...[]string) Resource {
	file := resources.RootFile{Path: path, Content: content, Mode: mode, Replace: true, Then: then}
	return resources.WithID(file, "file:"+path)
}

// JobHelper declares the supervised job command. Unlike an ordinary OwnedFile,
// this opts into info running "list --json" as the developer. That command
// must be observational. Prefer usermanager.Jobs in extension builds.
func JobHelper(content string) Resource {
	return AgentHelper(system.JobHelper, content)
}

// AgentHelper declares a 0755 owned command. For the five standard helper paths,
// info reports capabilities only on an exact match. At /usr/local/bin/outpost-job
// this also opts into the same observational query as JobHelper.
func AgentHelper(path, content string, capabilities ...string) Resource {
	file := resources.RootFile{Path: path, Content: content, Mode: 0755, Replace: true,
		JobHelper: path == system.JobHelper, Capabilities: slices.Clone(capabilities)}
	return resources.WithID(file, "file:"+file.Path)
}

// Validation declares the candidate path, validator command and public summary.
// Before optionally checks a prerequisite at apply before invoking the validator.
type Validation = resources.Validation

// ValidatedOwnedFile publishes content only after a one-minute root command
// validates a separate matching OwnedFile installed earlier. Command must name
// an absolute executable and include Candidate as an argument. A foreign
// destination stops inspection. The local ID is "file:<path>".
func ValidatedOwnedFile(path, content string, mode fs.FileMode, v Validation) Resource {
	v.Command = slices.Clone(v.Command)
	file := resources.RootFile{Path: path, Content: content, Mode: mode, Replace: true, Validation: &v}
	return resources.WithID(file, "file:"+path)
}

// SecretPath returns the storage path for a valid secret name. The caller supplies
// 1 to 63 lowercase ASCII letters, digits or hyphens, starting with a letter or digit.
func SecretPath(name string) string {
	return paths.Secrets + "/" + name
}

// Unless inspects r when skip returns an empty reason. A nonempty reason reports r
// as present with that message. An error from skip stops inspection.
func Unless(r Resource, skip func(Facts) (string, error)) Resource {
	return resources.Unless(r, skip)
}

// WaitFor defers r while guard reports an unmet prerequisite. The reason
// remains visible in compact reports. Apply only acts on planned, pending work.
func WaitFor(r Resource, guard func(Facts) (string, error)) Resource {
	return resources.WaitFor(r, guard)
}

// DockerConflict returns the built-in rootless Docker skip reason or an inspection error.
// An empty reason and nil error mean no conflict. Check Config.DockerRootless separately.
func DockerConflict(f Facts) (string, error) {
	return components.DockerConflict(f)
}

// NeedsRoot is an Unless guard for inspections that require root access.
// It skips the protected resource in a developer's report.
func NeedsRoot(f Facts) (string, error) {
	if f.Euid() != 0 {
		return "Inspection unavailable as developer. Check as root.", nil
	}
	return "", nil
}
