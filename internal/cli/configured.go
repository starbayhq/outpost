package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/trust"
)

func runConfiguredCommand(
	ctx context.Context, s system.System, streams system.Streams, w output.Writer, o options,
	extra []func(config.Config) resources.Component, declared composition, report *jsonReport,
) (int, error) {
	facts := system.NewReadOnly(s)
	if o.command == "plan" || o.command == "status" || o.command == "info" {
		facts = system.ReportFacts(s)
	}
	review := o.command == "plan" && o.json && facts.Euid() == 0
	host := platform.Inspect(facts)
	cfg, files, err := loadConfig(facts, host, o, len(declared.scripts) != 0 || review || o.command == "info")
	trusted := files.config != ""
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 0, err
	}
	// Check the same executable and configuration again after acquiring the lock.
	revalidate := func() error {
		if err := o.machine.check(facts); err != nil {
			return err
		}
		current, checked, err := loadConfig(facts, platform.Inspect(facts), o, false)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && (current != cfg || checked != files) {
			return errors.New("executable or configuration changed before execution")
		}
		return err
	}
	if o.command == "upgrade" {
		tool, ok := components.WorkbenchTool(cfg, o.operand)
		if !ok {
			return 0, usage("Unknown or disabled Workbench tool: " + o.operand)
		}
		if o.latest {
			tool, err = system.LatestTool(ctx, s, tool)
			if err != nil {
				return 0, err
			}
		}
		only := []resources.Component{components.WorkbenchUpgrade(tool)}
		if !o.yes {
			_, err := engine.Inspect(ctx, facts, only, w)
			return 0, err
		}
		return 0, engine.Apply(ctx, s, only, w, func([]engine.PendingRow) error { return revalidate() })
	}
	selected, err := compose(ctx, cfg, extra, o, declared)
	if err != nil {
		return 0, err
	}
	// Plain reports can still inspect resources when the binary cannot be verified.
	if !trusted {
		files.config, err = facts.Resolve(cmp.Or(o.config, paths.Config))
		files.binary, _ = facts.Executable()
	}
	if err == nil {
		err = resources.CheckDestinations(selected.components, files.config, files.binary)
	}
	if err != nil {
		return 0, usage(err.Error())
	}
	setCommandPolicy(selected.components)
	defer system.SetCommands(nil, nil, nil)
	if o.command == "info" {
		return 0, selected.info(ctx, facts, host, cfg.Developer, trusted, w, streams.Out, report)
	}
	if err := selected.bindScripts(s, cfg.Developer, &streams, o, trusted); err != nil {
		return 0, err
	}
	switch o.command {
	case "run":
		return 0, engine.Run(ctx, s, selected.scripts[o.operand], w, revalidate)
	case "apply":
		var setup, access bool
		authorize := func(pending []engine.PendingRow) error {
			for _, row := range pending {
				switch component, _, _ := strings.Cut(row.ID(), "/"); component {
				case "account", "baseline":
					setup, access = true, true
				case "workbench", "docker":
					setup = true
				}
			}
			if o.expectPlan != "" {
				id, err := planID(s, o.machine, cfg, pending)
				if err != nil {
					return err
				}
				if id != o.expectPlan {
					return errors.New("plan changed. Review plan --json again before applying")
				}
			}
			if o.filesOnly && len(pending) > 0 {
				if err := checkFilesOnly(pending); err != nil {
					return err
				}
				if err := w.Text("File-only apply blocks setup. Changes can take effect immediately. Files already written remain if a check fails."); err != nil {
					return err
				}
			}
			if !o.yes && len(pending) != 0 {
				if err := confirm(ctx, facts, streams.In, streams.Out, w, o.filesOnly); err != nil {
					return err
				}
			}
			return revalidate()
		}
		if err := engine.Apply(ctx, s, selected.components, w, authorize); err != nil {
			return 0, err
		}
		if o.filesOnly {
			return 0, w.Text("File-only apply complete. Verify with plan and status.")
		}
		// Changes to core or a custom component leave the first login as it was.
		verifyLogin := access && (cfg.CreateDeveloper || cfg.SSH || cfg.Firewall)
		if setup && !o.compact {
			return 0, w.Text(nextSteps(cfg, verifyLogin))
		}
		if verifyLogin {
			return 0, w.Text(sshReminder)
		}
		return 0, nil
	default: // plan, status
		if ctx.Err() == nil {
			facts = resources.ReportPackages(facts, selected.inspection)
		}
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		var pending []engine.PendingRow
		if report != nil {
			count := 0
			for _, c := range selected.inspection {
				count += len(c.Resources)
			}
			report.Resources = make([]resourceRow, 0, count)
			pending, err = engine.InspectRows(ctx, facts, selected.inspection, nil, report.row)
			if err == nil && review && trusted && len(pending) > 0 {
				report.PlanID, err = planID(s, o.machine, cfg, pending)
				if ctx.Err() != nil {
					report.PlanID, err = "", ctx.Err()
				}
				report.FilesOnlyEligible = err == nil && checkFilesOnly(pending) == nil
			}
		} else {
			pending, err = engine.Inspect(ctx, facts, selected.inspection, w)
		}
		if err == nil && o.exitCode && len(pending) > 0 {
			return apperr.Pending, nil
		}
		return 0, err
	}
}

func checkFilesOnly(pending []engine.PendingRow) error {
	for _, row := range pending {
		if !row.FilesOnly(row.Resource) {
			return fmt.Errorf("--files-only refused %s. Review the full plan before applying", row.ID())
		}
	}
	return nil
}

const sshReminder = "Test a new SSH login from a second terminal before you close this session."

func nextSteps(cfg config.Config, verifyLogin bool) string {
	steps := "Next steps for " + cfg.Developer + " in the developer session" +
		"\n  Run mise install. For the starter, check Node with mise exec -- node --version." +
		"\n  Launch nvim once and let it finish installing plugins and parsers before you quit." +
		"\n  Set your Git identity with git config --global --edit." +
		"\n  Run rex version. Check for Linger=yes with loginctl show-user \"$USER\" -p Linger before connecting with a Rex client over SSH."
	if cfg.Codex {
		steps += "\n  Check codex --version before signing in with codex login."
	}
	if cfg.DockerRootless {
		steps += "\n  If Docker preparation succeeded and rootless setup is still needed, run dockerd-rootless-setuptool.sh install."
	}
	if verifyLogin || cfg.Tailscale {
		steps += "\nNext steps in the root session"
	}
	if verifyLogin {
		steps += "\n  " + sshReminder
	}
	if cfg.Tailscale {
		steps += "\n  If Tailscale is installed and you want to join, run tailscale up " +
			"--accept-dns=false --accept-routes=false --ssh=false."
	}
	return steps
}

type inputPaths struct{ config, binary string }

// loadConfig returns both resolved paths only when both passed the trust checks.
// Mutations require both. Read-only commands may still inspect with probes disabled.
func loadConfig(s system.Facts, host platform.Facts, o options, probes bool) (config.Config, inputPaths, error) {
	mutation := o.writesUnderLock() || o.command == "secret"
	if mutation {
		if err := host.RequireMutation(o.experimental); err != nil {
			return config.Config{}, inputPaths{}, err
		}
		if s.Euid() != 0 {
			return config.Config{}, inputPaths{},
				errors.New(o.command + " requires the root administration session")
		}
	} else if !host.Supported(o.experimental) {
		return config.Config{}, inputPaths{}, apperr.New(apperr.Unsupported, platform.UnsupportedHint)
	}

	path := cmp.Or(o.config, paths.Config)
	unreadable := "Cannot read the configuration. " +
		"Run " + paths.Command + " init or choose a readable --config path."
	var trusted inputPaths
	if mutation || probes {
		exe, exeErr := trust.Running(s)
		file, fileErr := trust.Check(s, path)
		switch {
		case exeErr == nil && fileErr == nil && exe.Trusted && file.Trusted:
			path, trusted = file.Path, inputPaths{file.Path, exe.Path}
		case mutation && (exeErr != nil || !exe.Trusted):
			return config.Config{}, inputPaths{}, errors.New(o.command +
				" requires an installed executable under trusted root-owned directories")
		case mutation && fileErr != nil:
			return config.Config{}, inputPaths{}, usage(unreadable)
		case mutation:
			return config.Config{}, inputPaths{}, errors.New("untrusted configuration: " + file.Reason)
		}
	}
	data, err := s.ReadFile(path)
	if err != nil {
		return config.Config{}, inputPaths{}, usage(unreadable)
	}
	cfg, err := config.Parse(data)
	if err != nil {
		return cfg, inputPaths{}, usage(err.Error())
	}
	return cfg, trusted, nil
}
