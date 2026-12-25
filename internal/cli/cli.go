// Package cli parses Starbay Outpost commands and runs them against the supplied system.
// It validates compiled components before inspecting the host and keeps their command
// permissions scoped to one invocation.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/doctor"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/version"
)

// Run executes a command with the caller's streams and returns its exit code.
// A non-nil name requires an existing machine claim.
// Commands that can run actions or extension probes listen for interruption while waiting to run.
func Run(
	name *string, args []string, s system.System, in io.Reader, out, stderr io.Writer,
	extra ...func(config.Config) resources.Component,
) int {
	o, err := parse(args, name)
	ctx := context.Background()
	if err == nil && o.needsInterruptContext(len(extra) > 0) {
		var stop context.CancelFunc
		ctx, stop = system.InterruptContext()
		defer stop()
	}
	return dispatch(ctx, o, err, s, system.Streams{In: in, Out: out, Err: stderr}, extra)
}

// RunContext uses the caller's cancellation policy and leaves process signals alone.
func RunContext(
	ctx context.Context, name *string, args []string, s system.System, in io.Reader, out, stderr io.Writer,
	extra ...func(config.Config) resources.Component,
) int {
	o, err := parse(args, name)
	return dispatch(ctx, o, err, s, system.Streams{In: in, Out: out, Err: stderr}, extra)
}

// Command predicates in system are process-wide. Hold the mutex until the invocation
// has finished using them and its deferred cleanup has run.
var invocation sync.Mutex

func dispatch(
	ctx context.Context, o options, parseErr error, s system.System, streams system.Streams,
	extra []func(config.Config) resources.Component,
) int {
	invocation.Lock()
	defer invocation.Unlock()
	// A blocked terminal must not hold the lock, so the notice is joined after the command.
	var notice sync.WaitGroup
	ctx = system.WithWaitNotice(ctx, func(program string) {
		notice.Go(func() {
			fmt.Fprintf(streams.Err, "\nWaiting for %s to finish. Stopping it partway could break the host.\n", program)
		})
	})
	s = system.WithQueryContext(s, ctx)

	if !paths.ValidName(paths.Command) {
		fmt.Fprintln(streams.Err, "Invalid command name compiled into this build.")
		return apperr.Invalid
	}

	// The zero-config pass validates the compiled declarations before the first host query.
	var declared composition
	err := errors.Join(parseErr, ctx.Err())
	if err == nil && (len(extra) > 0 || o.command == "run" || o.command == "operations" || o.scopedStatus()) {
		declared, err = compose(ctx, config.Config{}, extra, o, composition{})
	}
	if err == nil && o.interactive && !o.help && !terminalPair(s, streams.In, streams.Out) {
		err = usage("Interactive status requires a terminal for input and output. Use status --json for a pipe.")
	}
	showHelp := o.help || o.command == ""
	offline := showHelp || o.command == "version" || o.command == "operations"
	if err == nil && !offline {
		err = o.machine.check(system.NewReadOnly(s))
	}
	if err != nil {
		fmt.Fprintln(streams.Err, paths.Command+":", output.Redact(err.Error()))
		return apperr.Code(err)
	}

	messages := streams.Out
	if o.command == "run" {
		messages = streams.Err
	}
	w := output.New(s, messages, streams.Err, o.noColor || offline || o.json)
	w.Compact = o.compact
	var report *jsonReport
	if o.json && !showHelp {
		report = &jsonReport{Schema: 1, Command: o.command}
		if o.scopedStatus() {
			report.Selector = o.operand
		}
	}
	code := apperr.OK
	switch {
	case showHelp:
		body := output.Redact(help(o.command))
		if o.command == "run" {
			body += declared.operationHelp(o)
		}
		_, err = fmt.Fprintln(messages, body)
	case o.command == "operations":
		if report != nil {
			report.Operations = declared.operations(o)
		} else if text := strings.TrimSpace(declared.operationHelp(o)); text != "" {
			_, err = fmt.Fprintln(messages, text)
		} else {
			err = w.Text("No compiled operations.")
		}
	case o.command == "version":
		if report != nil {
			report.versionInfo = &versionInfo{
				Version: version.Version, ConfigSchemaVersion: version.ConfigSchemaVersion,
				StatusSelectors: []string{"component", "script"},
				Target: map[string]string{
					"id": distro.ID, "version_id": distro.Release, "required_init": platform.RequiredInit,
					"stable_arch": platform.StableArch, "experimental_arch": platform.ExperimentalArch,
				},
			}
		} else {
			err = w.Text(fmt.Sprintf("Starbay Outpost %s  (configuration schema %d)",
				version.Version, version.ConfigSchemaVersion))
		}
	case o.command == "init":
		err = initConfig(s, o, w)
	case o.command == "doctor":
		code, err = runDoctor(ctx, system.NewReadOnly(s), o, w, report)
	case o.interactive:
		code, err = interactiveStatus(ctx, s, streams, w, o, extra, declared)
	case o.command == "secret":
		if _, _, err = loadConfig(system.NewReadOnly(s), o, false); err == nil {
			err = storeSecret(ctx, s, streams.In, w, o)
		}
	default:
		code, err = runConfiguredCommand(ctx, s, streams, w, o, extra, declared, report)
	}

	notice.Wait()
	if report != nil {
		if writeErr := report.write(streams.Out, declared.extraNames, code, err); writeErr != nil {
			err = writeErr
		}
	} else if err == nil && !showHelp && !o.compact && len(declared.extraNames) != 0 &&
		(o.command == "version" || o.command == "doctor") {
		err = w.Text("Extra components: " + strings.Join(declared.extraNames, ", "))
	}
	if err != nil {
		w.Error(paths.Command + ": " + err.Error())
		return apperr.Code(err)
	}
	return code
}

func runDoctor(ctx context.Context, s system.Facts, o options, w output.Writer, report *jsonReport) (int, error) {
	d, err := doctor.Run(ctx, s, o.config, o.experimental, o.updates)
	if err != nil {
		return 0, err
	}
	if report != nil {
		report.Findings = d.Findings
		report.Measurements = d.Measurements
		for i, f := range report.Findings {
			report.Findings[i].Message = output.Redact(f.Message)
		}
		return d.ExitCode, nil
	}
	if err := w.Heading("Starbay Outpost  doctor"); err != nil {
		return 0, err
	}
	counts := map[string]int{}
	var text strings.Builder
	for _, f := range d.Findings {
		counts[f.Status]++
		if o.compact && f.Status == "pass" {
			continue
		}
		if err := w.Row(f.Status, fmt.Sprintf("%-22s  %s", f.Title, f.Message)); err != nil {
			return 0, err
		}
	}
	text.WriteString("\nSummary")
	for _, status := range []string{"pass", "warn", "fail", "unknown", "skip"} {
		fmt.Fprintf(&text, "  %d %s", counts[status], status)
	}
	return d.ExitCode, w.Text(text.String())
}
