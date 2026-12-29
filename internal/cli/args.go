package cli

import (
	"regexp"
	"slices"
	"strings"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
)

type options struct {
	machine      *machine
	command      string
	operand      string
	config       string
	expectPlan   string
	developer    string
	help         bool
	noColor      bool
	compact      bool
	interactive  bool
	json         bool
	experimental bool
	preview      bool
	exitCode     bool
	filesOnly    bool
	updates      bool
	latest       bool
	yes          bool
}

func (o options) needsInterruptContext(hasExtras bool) bool {
	probes := hasExtras && (o.command == "plan" || o.command == "status" || o.command == "info")
	return !o.help && (o.writesUnderLock() || o.latest || probes)
}

func (o options) writesUnderLock() bool {
	return o.command == "apply" || o.command == "run" || o.command == "upgrade" && o.yes
}

func (o options) scopedStatus() bool {
	return o.command == "status" && o.operand != ""
}

func usage(message string) error {
	return apperr.New(apperr.Invalid, message)
}

var planDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

func parse(args []string, name *string) (options, error) {
	var o options
	if name != nil {
		if !paths.ValidName(*name) {
			return o, usage("Invalid machine name compiled into this build.")
		}
		o.machine = &machine{name: *name}
	}
	flags := map[string]*bool{
		"-h": &o.help, "--help": &o.help, "--no-color": &o.noColor,
		"-i": &o.interactive, "--interactive": &o.interactive,
		"--json": &o.json, "--compact": &o.compact, "--exit-code": &o.exitCode,
		"--print": &o.preview, "--latest": &o.latest, "--yes": &o.yes,
		"--files-only": &o.filesOnly, "--updates": &o.updates,
		"--allow-experimental-platform": &o.experimental,
	}
	values := map[string]*string{
		"--developer": &o.developer, "--config": &o.config, "--expect-plan": &o.expectPlan,
	}
	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if flag := flags[arg]; flag != nil {
			*flag = true
			continue
		}
		if !strings.HasPrefix(arg, "-") {
			if err := o.positional(arg); err != nil {
				return o, err
			}
			continue
		}
		key, value, assigned := strings.Cut(arg, "=")
		dest := values[key]
		if dest == nil {
			return o, usage("Unknown option. See " + paths.Command + " --help.")
		}
		if !assigned && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			value, args = args[0], args[1:]
		}
		if value == "" {
			return o, usage(key + " requires a value.")
		}
		if key == "--expect-plan" && (o.expectPlan != "" || !planDigest.MatchString(value)) {
			return o, usage("--expect-plan requires one plan ID from plan --json.")
		}
		*dest = value
	}
	return o, o.validate()
}

func (o *options) positional(arg string) error {
	if arg != "" && o.operand == "" && slices.Contains([]string{"secret", "run", "operations", "status", "upgrade"}, o.command) {
		if o.command == "secret" && !paths.ValidName(arg) {
			return usage("Invalid secret name. Use 1–63 lowercase letters, digits or hyphens, " +
				"starting with a letter or digit.")
		}
		o.operand = arg
		return nil
	}
	if o.command != "" {
		return usage("Unexpected positional argument. See --help.")
	}
	if _, ok := commandHelp[arg]; !ok {
		return usage("Unknown command. See " + paths.Command + " --help.")
	}
	o.command = arg
	return nil
}

func (o options) validate() error {
	switch {
	case o.config != "" && !slices.Contains([]string{"info", "doctor", "plan", "apply", "status", "secret", "run", "upgrade"}, o.command):
		return usage("--config belongs to info, doctor, plan, apply, status, secret, run and upgrade.")
	case o.command == "upgrade" && (!o.help || o.operand != "") && !paths.ValidName(o.operand):
		return usage("upgrade requires one Workbench tool name. See " + paths.Command + " upgrade --help.")
	case o.latest && o.command != "upgrade":
		return usage("--latest belongs to upgrade.")
	case o.updates && o.command != "doctor":
		return usage("--updates belongs to doctor.")
	case o.filesOnly && o.command != "apply":
		return usage("--files-only belongs to apply.")
	case o.filesOnly && o.yes && o.expectPlan == "" && !o.help:
		return usage("Use --expect-plan ID from plan --json with apply --files-only --yes.")
	case o.command == "run" && o.operand == "" && !o.help:
		return usage("run requires COMPONENT/NAME. See " + paths.Command + " run --help.")
	case o.command == "secret" && o.operand == "" && !o.help:
		return usage("secret requires NAME. See " + paths.Command + " secret --help.")
	case (o.preview || o.developer != "") && o.command != "init":
		return usage("--print and --developer belong to init.")
	case o.yes && o.command != "apply" && o.command != "upgrade":
		return usage("--yes belongs to apply and upgrade.")
	case o.expectPlan != "" && (o.command != "apply" || !o.yes):
		return usage("--expect-plan requires apply --yes.")
	case o.exitCode && o.command != "plan" && o.command != "status":
		return usage("--exit-code belongs to plan and status.")
	case o.json && !slices.Contains([]string{"version", "info", "doctor", "plan", "status", "operations"}, o.command):
		return usage("--json belongs to version, info, doctor, plan, status and operations.")
	case o.json && o.compact:
		return usage("Choose either --json or --compact.")
	case o.interactive && (o.command != "status" || o.compact || o.json):
		return usage("Use --interactive with status alone or a status selector, without --compact or --json.")
	case o.compact && !slices.Contains([]string{"doctor", "plan", "apply", "status"}, o.command):
		return usage("--compact belongs to doctor, plan, apply and status.")
	}
	return nil
}

// The parser accepts exactly the commands with a help entry.
var commandHelp = map[string]string{
	"info": " [--config PATH] [--json]\n\nShow tools, developer jobs, resource pressure and maintenance indicators.\n" +
		"Check jobs_status before treating a JSON job list as empty.",
	"version": " [--json]\n\nShow the release and configuration schema version.\n" +
		"Use --json to include the target platform and supported status selectors.",
	"init": " [--developer NAME] [--print]\n\nCreate " + paths.Config +
		". Use --print for a read-only preview.",
	"doctor": " [--config PATH] [--updates] [--compact | --json]\n\nInspect the host. Use --compact to hide passing findings.\n" +
		"Use --updates to count pending packages from local APT lists without refreshing them.",
	"plan": " [--config PATH] [--exit-code] [--compact | --json]\n\n" +
		"Inspect configured resources. With --exit-code, pending changes return 10.\n" +
		"Use --compact to hide present resources except SSH key warnings.",
	"apply": " [--config PATH] [--files-only] [--yes [--expect-plan ID]] [--compact]\n\n" +
		"Review and apply the plan as root. Use --yes for a noninteractive run.\n" +
		"Use --expect-plan with the ID from a reviewed root plan --json to refuse changed work.\n" +
		"Use --files-only to publish managed scripts and plain owned files. Setup actions are blocked.\n" +
		"With --files-only, --yes requires --expect-plan ID. Other pending work blocks the whole plan.\n" +
		"Use --compact to hide present resources and group progress by component.",
	"upgrade": " TOOL [--latest] [--config PATH] [--yes]\n\n" +
		"Preview the compiled pin or use --latest to look up the publisher's stable release.\n" +
		"Use --yes as root to verify the download and switch the launcher.\n" +
		"Tools: codex, gh, mise, rex, tree-sitter.",
	"status": " [COMPONENT | COMPONENT/NAME] [--config PATH] [--exit-code] [--compact | --json | -i]\n\n" +
		"Report resource state. On script rows, check= shows current health and last= shows the most recent attempt.\n" +
		"History only means a completed failure is the sole reason for attention on that row.\n" +
		"Give an exact component name or the exact ID of one setup, check or operation.\n" +
		"With --exit-code, pending changes or items needing attention return 10.\n" +
		"Use --compact to show pending work, waiting resources, SSH key warnings and items needing attention.\n" +
		"Use -i or --interactive in a terminal to browse, search and refresh a read-only snapshot.",
	"secret": " NAME [--config PATH]\n\n" +
		"Store or rotate a secret as root. Redirect a protected file or pipe 1 byte to 1 MiB " +
		"to standard input.",
	"operations": " [COMPONENT/NAME] [--json]\n\n" +
		"List compiled operations or describe one without inspecting the host or recording an attempt.",
	"run": " COMPONENT/NAME [--config PATH]\n\n" +
		"Run one installed operation as declared. Child input and output use the calling streams.",
}

func help(cmd string) string {
	body := cmd + commandHelp[cmd]
	if cmd == "" {
		body = `<command> [options]

Commands for inspection
  info        See the host, managed tools, developer jobs and resource pressure
  status      Check the machine, a component or a script. Use -i to explore
  doctor      Check the host, access and available resources
  plan        Review proposed changes
  operations  List or describe compiled operations without running them
  version     Show the release and configuration schema

Setup and changes
  init        Create the starter configuration
  apply       Confirm and apply planned changes
  upgrade     Preview or apply one Workbench tool upgrade
  secret      Store a named secret from standard input
  run         Run a compiled operation and record the attempt

Try
  ` + paths.Command + ` info --json
  ` + paths.Command + ` status -i
  ` + paths.Command + ` status workbench --exit-code --json

Use --json with version, info, doctor, plan, status or operations for a structured report.`
	}
	return "Usage: " + paths.Command + " " + body + `

Shared options
  --allow-experimental-platform  Accept ` + platform.ExperimentalTarget + `
  --no-color                     Disable terminal colors
  -h, --help                     Show help`
}
