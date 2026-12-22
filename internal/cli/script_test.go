package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
	"github.com/starbayhq/outpost/testsupport"
)

const jobPath = paths.Scripts + "/demo/job"
const recordPath = paths.StateDir + "/last-demo.job"

func job(kind string) outpost.Script {
	s := outpost.Script{Kind: kind, Name: "job", Summary: "Test the declared operation", Body: "#!/bin/sh\nexit 0\n", As: "root", Timeout: time.Second}
	if kind == "setup" {
		s.Check = "#!/bin/sh\nexit 1\n"
	}
	return s
}
func component(rs ...outpost.Resource) func(outpost.Config) outpost.Component {
	return func(outpost.Config) outpost.Component { return outpost.Component{Name: "demo", Resources: rs} }
}
func scriptCLI(t *testing.T, host outpost.System, factory func(outpost.Config) outpost.Component, want int, args ...string) (string, string) {
	t.Helper()
	var out, diag bytes.Buffer
	code := cli.RunContext(context.Background(), nil, args, host, nil, &out, &diag, factory)
	if code != want {
		t.Fatalf("%q: exit %d want %d\n%s\n%s", args, code, want, out.String(), diag.String())
	}
	return out.String(), diag.String()
}

func TestCompiledOperationHelp(t *testing.T) {
	f := systemtest.New()
	const body = "#!/bin/sh\nexit 0\n"
	dev := outpost.DeveloperOperation("disk", "Report disk space", 10*time.Second, body)
	admin := outpost.RootOperation("audit", "Inspect services", time.Minute, body)
	factory := component(dev, job("setup"), outpost.Unless(admin, func(system.Facts) (string, error) {
		t.Fatal("help evaluated the guard")
		return "", nil
	}))
	const first = "demo/audit (root, 1m0s)  Inspect services"
	const second = "demo/disk (developer, 10s)  Report disk space"
	out, diag := scriptCLI(t, f, factory, 0, "run", "--help")
	if out != "" || !strings.HasSuffix(diag, "Compiled operations\n  "+first+"\n  "+second+"\n") {
		t.Fatal(out, diag)
	}
	out, diag = scriptCLI(t, f, factory, 0, "run", "demo/disk", "--help")
	if out != "" || !strings.Contains(diag, "Compiled operations\n  "+second+"\n    Body effect: unknown") || strings.Contains(diag, first) {
		t.Fatal(out, diag)
	}
	for _, id := range []string{"demo/job", "demo/missing"} {
		scriptCLI(t, f, factory, 2, "run", id, "--help")
	}
	_, diag = scriptCLI(t, f, component(job("check")), 0, "run", "--help")
	if strings.Contains(diag, "Compiled operations") || len(f.Calls) != 0 {
		t.Fatal(diag, f.Calls)
	}
}

func TestSingleScriptStatus(t *testing.T) {
	f := systemtest.Workbench()
	// A broken earlier resource or an unrelated guard must not block this report.
	f.Errors["LookupUser dev"] = fs.ErrPermission
	other := job("check")
	other.Name = "other"
	guarded := outpost.Unless(other, func(outpost.Facts) (string, error) {
		t.Fatal("inspected an unrelated script")
		return "", nil
	})
	args := []string{"status", "--exit-code", "demo/job"}
	installed := job("operation")
	installed.Check = installed.Body
	f.File(jobPath, installed.Body, 0, 0755)
	f.File(jobPath+".check", installed.Check, 0, 0755)
	f.Script(outpost.Result{}, jobPath+".check")
	report := inspectJSON(t, f, args, 0, true, component(guarded, installed))
	if len(report.Resources) != 1 || report.Resources[0].Check != "healthy" {
		t.Fatal(report)
	}
	var probes [][]string
	for _, call := range f.Calls {
		switch call.Method {
		case "LookupUser", "DevQuery":
			t.Fatal(call)
		case "ObserveScript":
			probes = append(probes, call.Args)
		}
	}
	if len(probes) != 1 || !slices.Equal(probes[0], []string{jobPath + ".check"}) {
		t.Fatal(probes)
	}
	f.Script(outpost.Result{Code: 2}, jobPath+".check")
	if failed := inspectJSON(t, f, args, 1, false, component(installed)); failed.Selector != "demo/job" || failed.Resources[0].State != "error" {
		t.Fatal(failed)
	}
}

func TestScriptStatusScope(t *testing.T) {
	f := systemtest.Workbench()
	args := []string{"status", "--exit-code", "demo/job"}
	for _, kind := range []string{"setup", "check", "operation"} {
		s := job(kind)
		s.As = "developer"
		r := inspectJSON(t, f, args, 10, true, component(s))
		if len(r.Resources) != 1 || r.Resources[0].ScriptKind != kind || r.Resources[0].As != s.As || r.Resources[0].State != "pending" {
			t.Fatal(r)
		}
	}
	guarded := outpost.WaitFor(job("operation"), func(outpost.Facts) (string, error) { return "Not ready.", nil })
	r := inspectJSON(t, f, args, 0, true, component(guarded))
	if !r.Resources[0].Waiting || r.Resources[0].Last == nil || r.Resources[0].State != "waiting" {
		t.Fatal(r)
	}
	for _, bad := range [][]string{
		{"status", "dem"}, {"status", "demo/"}, {"status", "demo*"}, {"status", "demo", "job"},
		{"plan", "demo"}, {"apply", "demo", "--yes"}, {"run", "demo"}, {"operations", "demo"},
		{"status", "demo/other"}, {"status", "demo/job", "extra"}, {"status", "demo/*"},
		{"status", "demo/file:/etc/demo"}, {"plan", "demo/job"}, {"apply", "demo/job", "--yes"},
	} {
		f.Calls = nil
		out, _ := scriptCLI(t, f, component(guarded, outpost.OwnedFile("/etc/demo", "", 0644)), 2, bad...)
		if out != "" || len(f.Calls) != 0 {
			t.Fatal(bad, out, f.Calls)
		}
	}
}

func TestScriptRegistration(t *testing.T) {
	for _, tc := range []struct {
		field  string
		change func(*outpost.Script)
	}{
		{"Check", func(s *outpost.Script) { s.Check = "" }},
		{"Check", func(s *outpost.Script) { s.Kind = "check" }},
		{"Check", func(s *outpost.Script) { s.Check = "#!/usr/bin/env private-fixture\n" }},
		{"Kind", func(s *outpost.Script) { s.Kind = "custom" }},
		{"Name", func(s *outpost.Script) { s.Name = "../bad" }},
		{"As", func(s *outpost.Script) { s.As = "someone" }},
		{"Timeout", func(s *outpost.Script) { s.Timeout = 0 }},
		{"Body", func(s *outpost.Script) { s.Body = "private-fixture" }},
		{"Body", func(s *outpost.Script) { s.Body += "\x00" }},
		{"Summary", func(s *outpost.Script) { s.Summary = "two\nprivate-fixture" }},
	} {
		s := job("setup")
		tc.change(&s)
		f := systemtest.New()
		_, diag := scriptCLI(t, f, component(s), 2, "--help")
		if len(f.Calls) != 0 || !strings.Contains(diag, "demo/"+s.Name) ||
			!strings.Contains(diag, tc.field) || strings.Contains(diag, "private-fixture") {
			t.Fatal(diag, f.Calls)
		}
	}
	s := job("operation")
	f := systemtest.New()
	file := resources.WithID(outpost.OwnedFile("/etc/demo", "", 0644), s.Name)
	for _, pair := range [][]outpost.Resource{{s, s}, {s, file}, {file, &s}} {
		_, diag := scriptCLI(t, f, component(pair...), 2, "version")
		if !strings.Contains(diag, "Duplicate script ID: demo/job") || len(f.Calls) != 0 {
			t.Fatal(diag, f.Calls)
		}
	}
	scriptCLI(t, f, func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "bad/name", Resources: []outpost.Resource{s}}
	}, 2, "run", "demo/job")
	for _, args := range [][]string{{"run"}, {"run", "../demo/job"}, {"run", "", "demo/job"}, {"run", "demo/job", "extra"}, {"run", "demo/job", "--"},
		{"run", "demo/job", "--yes"}, {"run", "demo/job", "--exit-code"}, {"run", "demo/unknown"}} {
		out, _ := scriptCLI(t, f, component(s), 2, args...)
		if out != "" || len(f.Calls) != 0 {
			t.Fatal(args, out, f.Calls)
		}
	}
	out, diag := scriptCLI(t, f, component(s), 0, "run", "--help")
	if out != "" || !strings.HasPrefix(diag, "Usage: "+outpost.CommandName()+" run COMPONENT/NAME ") {
		t.Fatal(out, diag)
	}
	for _, change := range []func(*outpost.Script){
		func(s *outpost.Script) { s.Body += "changed" }, func(s *outpost.Script) { s.Check = s.Body },
		func(s *outpost.Script) { s.As = "developer" }, func(s *outpost.Script) { s.Timeout *= 2 },
	} {
		f = systemtest.Workbench()
		scriptCLI(t, f, func(c outpost.Config) outpost.Component {
			s := job("operation")
			if c.Developer != "" {
				change(&s)
			}
			return component(s)(c)
		}, 2, "run", "demo/job")
		if len(f.Mutations()) != 0 {
			t.Fatal(f.Mutations())
		}
	}
}

func TestScriptSetupLifecycle(t *testing.T) {
	f := systemtest.Workbench()
	s := job("setup")
	s.As = "developer"
	health := job("check")
	health.Name = "health"
	rs := component(s, health)
	f.Script(outpost.Result{Code: 1}, jobPath+".check")
	f.Script(outpost.Result{}, paths.Scripts+"/demo/health.check")
	runs := 0
	f.OnQuery = func(a []string) (outpost.Result, bool) {
		return outpost.Result{}, runs >= 2 && slices.Equal(a, []string{jobPath + ".check"})
	}
	f.OnDevExecute = func(u outpost.User, a []string) (outpost.Result, error) {
		if !slices.Equal(a, []string{jobPath}) || u.Name != "dev" {
			t.Fatal(u, a)
		}
		runs++
		return outpost.Result{}, nil
	}
	report, _ := scriptCLI(t, f, rs, 10, "plan", "--exit-code")
	if strings.Count(report, "  demo/job  ") != 1 || len(f.Mutations()) != 0 {
		t.Fatal(report, f.Mutations())
	}
	_, diag := scriptCLI(t, f, rs, 1, "apply", "--yes")
	if runs != 1 || !strings.Contains(diag, "postcheck") {
		t.Fatal(runs, diag)
	}
	scriptCLI(t, f, rs, 0, "apply", "--yes")
	scriptCLI(t, f, rs, 0, "apply", "--yes")
	if runs != 2 {
		t.Fatal(runs)
	}
	for p, body := range map[string]string{jobPath: s.Body, jobPath + ".check": s.Check, paths.Scripts + "/demo/health.check": health.Body} {
		if n := f.Nodes[p]; n == nil || n.Mode != 0755 || !n.RootOwnedFile() || n.Data != body {
			t.Fatal(p, n)
		}
	}
	f.Calls = nil
	report, _ = scriptCLI(t, f, rs, 0, "status", "--exit-code")
	if len(f.Mutations()) != 0 || strings.Count(report, "  demo/job  ") != 1 || !strings.Contains(report, "check=healthy") {
		t.Fatal(report, f.Mutations())
	}
	f.Script(outpost.Result{Code: 1}, paths.Scripts+"/demo/health.check")
	scriptCLI(t, f, rs, 10, "status", "--exit-code")
	scriptCLI(t, f, rs, 0, "plan", "--exit-code")
	f.Script(outpost.Result{Code: 7}, paths.Scripts+"/demo/health.check")
	scriptCLI(t, f, rs, 1, "status", "--exit-code")
	scriptCLI(t, f, rs, 2, "run", "demo/job")
	scriptCLI(t, f, rs, 2, "run", "demo/health")
}

func TestKnownRunRefusesAndRecordsBodyState(t *testing.T) {
	s := job("operation")
	for _, setup := range []func(*systemtest.Fake){
		func(*systemtest.Fake) {}, func(f *systemtest.Fake) { f.File(jobPath, s.Body+"drift", 0, 0755) },
		func(f *systemtest.Fake) { f.File(jobPath, s.Body, 0, 0644) }, func(f *systemtest.Fake) { f.File(jobPath, s.Body, 1000, 0755) },
		func(f *systemtest.Fake) { f.File(jobPath, s.Body, 0, 0755).Links = 2 }, func(f *systemtest.Fake) { f.Link(jobPath, paths.Config) },
		func(f *systemtest.Fake) { f.Dir(jobPath, 0, 0755) }, func(f *systemtest.Fake) { f.Dir(paths.Scripts+"/demo", 0, 0777) },
		func(f *systemtest.Fake) { f.File(jobPath, s.Body, 0, 0755).GID = 1000 },
		func(f *systemtest.Fake) {
			f.File(jobPath, s.Body, 0, 0755)
			f.Errors["ReadFile "+jobPath] = fs.ErrPermission
		},
	} {
		f := systemtest.Workbench()
		setup(f)
		original := f.Nodes[jobPath]
		f.File(recordPath, "2026-01-01T00:00:00Z 0\n", 0, 0644)
		out, diag := scriptCLI(t, f, component(s), 1, "run", "demo/job")
		n := f.Nodes[recordPath]
		if out != "" || !strings.Contains(diag, "run apply first") || n.Mode != 0644 || !strings.HasSuffix(n.Data, " 1\n") || f.Nodes[jobPath] != original {
			t.Fatal(out, diag, n)
		}
		for _, c := range f.Calls {
			if c.Method == "Execute" || c.Method == "DevExecute" {
				t.Fatal(c)
			}
		}
	}
}

type streamHost struct {
	*systemtest.Fake
	stream func(context.Context, []string, *system.Streams) (system.Result, error)
}

func (h streamHost) ExecuteContext(ctx context.Context, a []string, d time.Duration) (system.Result, error) {
	if err := system.LogCommand(ctx, a); err != nil {
		return system.Result{Code: -1}, err
	}
	return h.stream(ctx, a, nil)
}
func (h streamHost) BindScript(path, developer string, timeout time.Duration, streams *system.Streams) system.ScriptCall {
	if streams == nil {
		return h.Fake.BindScript(path, developer, timeout, nil)
	}
	return system.BindIdentity(h, path, developer, true, func(ctx context.Context, a []string) (int, error) {
		r, err := h.stream(ctx, a, streams)
		return r.Code, err
	})
}

func TestRunStreamsAndLastAttempt(t *testing.T) {
	f := systemtest.Workbench()
	s := job("operation")
	s.Check = s.Body
	factory := component(s)
	f.Script(outpost.Result{}, jobPath+".check")
	scriptCLI(t, f, factory, 0, "apply", "--yes")
	report, _ := scriptCLI(t, f, factory, 0, "status", "--exit-code")
	if !strings.Contains(report, "last=never") || strings.Count(report, "  demo/job  ") != 1 {
		t.Fatal(report)
	}
	raw := []byte("payload\x00\xff\r\n")
	want := 7
	h := streamHost{f, func(ctx context.Context, a []string, streams *system.Streams) (outpost.Result, error) {
		if !slices.Equal(a, []string{jobPath}) || !strings.HasSuffix(f.Nodes[recordPath].Data, " -\n") {
			t.Fatal(a, f.Nodes[recordPath])
		}
		if streams == nil {
			t.Fatal("missing raw streams")
		}
		if _, err := io.Copy(streams.Out, streams.In); err != nil {
			t.Fatal(err)
		}
		if _, err := streams.Err.Write([]byte("error-stream\x00\xff")); err != nil {
			t.Fatal(err)
		}
		return outpost.Result{Code: want}, nil
	}}
	for _, code := range []int{7, 0} {
		want = code
		var out, diag bytes.Buffer
		got := cli.RunContext(context.Background(), nil, []string{"run", "demo/job"}, h, bytes.NewReader(raw), &out, &diag, factory)
		if got != want || !bytes.Equal(out.Bytes(), raw) || !bytes.Contains(diag.Bytes(), []byte("error-stream\x00\xff")) {
			t.Fatal(got, out.Bytes(), diag.String())
		}
		for p, n := range f.Nodes {
			if strings.Contains(p, "/logs/run-") && (strings.Contains(n.Data, "payload") || strings.Contains(n.Data, "error-stream") || strings.Contains(n.Data, s.Body) || !strings.Contains(n.Data, "start ") || !strings.Contains(n.Data, jobPath) || !strings.Contains(n.Data, "exit ")) {
				t.Fatal(n.Data)
			}
		}
		f.Calls = nil
		statusCode := 0
		if want != 0 {
			statusCode = 10
		}
		report, _ = scriptCLI(t, f, factory, statusCode, "status", "--exit-code")
		if len(f.Mutations()) != 0 || !strings.Contains(report, fmt.Sprintf("exit=%d", want)) || !strings.Contains(report, "check=healthy") ||
			strings.Contains(report, "attention  demo/job  history only") != (want != 0) {
			t.Fatal(report, f.Mutations())
		}
		scriptCLI(t, f, factory, 0, "status")
		scriptCLI(t, f, factory, 0, "plan", "--exit-code")
		scriptCLI(t, f, factory, 0, "apply", "--yes")
		scriptCLI(t, f, factory, statusCode, "status", "--exit-code")
	}
}

func TestRunLockAndIncompleteAttempt(t *testing.T) {
	f := systemtest.Workbench()
	factory := component(job("operation"))
	scriptCLI(t, f, factory, 0, "apply", "--yes")
	// Suspend run just after its started record and interleave a real apply lock attempt.
	h := streamHost{f, func(ctx context.Context, a []string, streams *system.Streams) (outpost.Result, error) {
		// Independent CLI processes have their own invocation mutex. Interleave the
		// same status reader here, while this foreground action still owns the lock.
		op, err := resources.BindScript(job("operation"), "demo", ctx, "status", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		var live bytes.Buffer
		before := len(f.Mutations())
		cs := []resources.Component{{Name: "demo", Resources: []resources.Resource{op}}}
		attention, err := engine.Inspect(t.Context(), system.NewReadOnly(f), cs, output.New(f, &live, io.Discard, true))
		if err != nil || len(attention) != 1 || !strings.Contains(live.String(), "no exit recorded") || len(f.Mutations()) != before {
			t.Fatal(live.String(), err, f.Mutations())
		}
		w := output.New(f, io.Discard, io.Discard, true)
		if err := engine.Apply(ctx, f, nil, w, func([]engine.PendingRow) error { return nil }); apperr.Code(err) != 4 {
			t.Fatal(err)
		}
		f.Errors["WriteFileAtomic "+recordPath] = fs.ErrPermission
		return outpost.Result{}, nil
	}}
	scriptCLI(t, h, factory, 1, "run", "demo/job")
	delete(f.Errors, "WriteFileAtomic "+recordPath)
	if !strings.HasSuffix(f.Nodes[recordPath].Data, " -\n") {
		t.Fatal(f.Nodes[recordPath])
	}
	lock, err := f.AcquireLock(paths.ApplyLock)
	if err != nil {
		t.Fatal(err)
	}
	old := f.Nodes[recordPath]
	f.Calls = nil
	report, _ := scriptCLI(t, f, factory, 10, "status", "--exit-code")
	if !strings.Contains(report, "no exit recorded") || len(f.Mutations()) != 0 {
		t.Fatal(report, f.Mutations())
	}
	scriptCLI(t, f, factory, 4, "run", "demo/job")
	if old != f.Nodes[recordPath] {
		t.Fatal("contender replaced attempt")
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	f.Script(outpost.Result{}, jobPath)
	scriptCLI(t, f, factory, 0, "run", "demo/job")
	scriptCLI(t, f, factory, 0, "status", "--exit-code")
	for _, data := range []string{"", "bad", "2026-12-10T00:00:00Z 999\n", "2026-12-10T00:00:00Z 0\nextra"} {
		f.Nodes[recordPath].Data = data
		scriptCLI(t, f, factory, 1, "status")
	}
	scriptCLI(t, f, factory, 1, "run", "demo/job")
	if !strings.Contains(f.Nodes[recordPath].Data, "extra") {
		t.Fatal("malformed record was replaced")
	}
	f.Link(recordPath, paths.Config)
	scriptCLI(t, f, factory, 1, "run", "demo/job")
}

func TestSkippedScriptUsesItsGuardsOnRun(t *testing.T) {
	f := systemtest.Workbench()
	s := job("operation")
	skip := true
	inner := func(outpost.Facts) (string, error) {
		if skip {
			return "script is disabled", nil
		}
		return "", nil
	}
	factory := component(outpost.Unless(outpost.Unless(s, inner), func(outpost.Facts) (string, error) { return "", nil }))
	scriptCLI(t, f, factory, 0, "apply", "--yes")
	_, diag := scriptCLI(t, f, factory, 1, "run", "demo/job")
	if f.Nodes[jobPath] != nil || !strings.Contains(diag, "script is disabled") || !strings.HasSuffix(f.Nodes[recordPath].Data, " 1\n") {
		t.Fatal(diag, f.Nodes[jobPath], f.Nodes[recordPath])
	}
	skip = false
	scriptCLI(t, f, factory, 0, "apply", "--yes")
	f.Script(outpost.Result{Code: 7}, jobPath)
	scriptCLI(t, f, factory, 7, "run", "demo/job")
}

func TestUnavailableDeveloperSetup(t *testing.T) {
	for _, create := range []bool{false, true} {
		f := testsupport.Workbench()
		s := job("setup")
		s.As = "developer"
		f.File(jobPath, s.Body, 0, 0755)
		f.File(jobPath+".check", s.Check, 0, 0755)
		// A developer-owned configuration allows inspection but disables probes.
		f.File(paths.Config, systemtest.Minimal+fmt.Sprintf("create_developer=%t\n", create), 1000, 0644)
		factory := component(s)
		plan := inspectJSON(t, f, []string{"plan", "--exit-code"}, 0, true, factory)
		if row := plan.Resources[len(plan.Resources)-1]; row.State != "present" || row.Check != "unavailable" {
			t.Fatal(row)
		}
		for _, missing := range []bool{false, true} {
			if missing {
				delete(f.Accounts, "dev")
			}
			want := "attention"
			if missing && create {
				want = "pending"
			}
			r := inspectJSON(t, f, []string{"status", "demo/job", "--exit-code"}, 10, true, factory)
			if row := r.Resources[0]; row.State != want || row.Check != "unavailable" {
				t.Fatal(row)
			}
		}
	}
}

func TestScriptPrivilegedChecksAndRunGates(t *testing.T) {
	for _, change := range []func(*systemtest.Fake){
		func(f *systemtest.Fake) { f.UID = 1000 }, func(f *systemtest.Fake) { f.Nodes[paths.Config].UID = 1000 },
		func(f *systemtest.Fake) { f.Nodes[f.Binary].Mode = 0777 },
	} {
		f := systemtest.Workbench()
		s := job("operation")
		s.Check = s.Body
		factory := component(s)
		scriptCLI(t, f, factory, 0, "apply", "--yes")
		change(f)
		f.Calls = nil
		scriptCLI(t, f, factory, 10, "status", "--exit-code")
		out, _ := scriptCLI(t, f, factory, 10, "status", "demo/job", "--exit-code")
		if !strings.Contains(out, "check=unavailable") {
			t.Fatal(out)
		}
		scriptCLI(t, f, factory, 1, "run", "demo/job")
		if len(f.Mutations()) != 0 {
			t.Fatal(f.Mutations())
		}
		for _, c := range f.Calls {
			if c.Method == "ObserveScript" {
				t.Fatal(c)
			}
		}
	}
	f := systemtest.Workbench()
	f.Kernel = "darwin"
	scriptCLI(t, f, component(job("operation")), 3, "run", "demo/job")
	if len(f.Mutations()) != 0 {
		t.Fatal(f.Mutations())
	}
}

type changingConfigHost struct{ *systemtest.Fake }

func (h changingConfigHost) AcquireLock(path string) (io.Closer, error) {
	lock, err := h.Fake.AcquireLock(path)
	if err == nil {
		h.Link("/etc/current.toml", "/etc/next.toml")
	}
	return lock, err
}

func TestRunRechecksSelectedConfigUnderLock(t *testing.T) {
	h := changingConfigHost{systemtest.Workbench()}
	h.Link("/etc/current.toml", paths.Config)
	h.File("/etc/next.toml", systemtest.Minimal+"create_developer=true\n", 0, 0644)
	op := job("operation")
	h.File(jobPath, op.Body, 0, 0755)
	prior := h.File(recordPath, "2026-01-01T00:00:00Z 0\n", 0, 0644)
	out, diag := scriptCLI(t, h, component(op), 1, "run", "demo/job", "--config", "/etc/current.toml")
	if out != "" || !strings.Contains(diag, "configuration changed") || h.Nodes[recordPath] != prior {
		t.Fatal(out, diag, h.Nodes[recordPath])
	}
	for _, c := range h.Mutations() {
		if c.Method != "MkdirAll" && c.Method != "AcquireLock" {
			t.Fatal("run proceeded after the configuration changed", c)
		}
	}
}

func TestAttemptWriteAndAuditFailures(t *testing.T) {
	for _, method := range []string{"NewLog", "AppendLog", "WriteFileAtomic " + recordPath} {
		f := systemtest.Workbench()
		factory := component(job("operation"))
		f.File(jobPath, job("operation").Body, 0, 0755)
		f.Errors[method] = errors.New("fixture failure")
		scriptCLI(t, f, factory, 1, "run", "demo/job")
		if f.Nodes[recordPath] != nil {
			t.Fatal(f.Nodes[recordPath])
		}
		for _, c := range f.Calls {
			if c.Method == "Execute" {
				t.Fatal(c)
			}
		}
	}
}

func TestScriptPlanDisclosesBothFiles(t *testing.T) {
	s := job("setup")
	f := systemtest.Workbench()
	f.File(jobPath, "previous", 0, 0755)
	report, _ := scriptCLI(t, f, component(s), 10, "plan", "--exit-code")
	var lines []string
	for line := range strings.SplitSeq(report, "\n") {
		if strings.Contains(line, "  demo/job  ") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 || !strings.Contains(lines[0], "Replace "+jobPath+" (") || !strings.Contains(lines[0], "Create "+jobPath+".check (") || len(f.Mutations()) != 0 {
		t.Fatal(lines, f.Mutations())
	}
}

func TestActionDriftKeepsExactCompanionVisible(t *testing.T) {
	s := job("operation")
	s.Check = s.Body
	f := systemtest.Workbench()
	f.File(jobPath, "old action", 0, 0755)
	check := f.File(jobPath+".check", s.Check, 0, 0755)
	f.Script(outpost.Result{}, jobPath+".check")
	for _, exact := range []bool{true, false} {
		f.Calls = nil
		want := "check=healthy"
		if !exact {
			check.Data = "old companion"
			want = "check=unavailable"
		}
		out, _ := scriptCLI(t, f, component(s), 10, "status", "--exit-code")
		called := slices.ContainsFunc(f.Calls, func(c systemtest.Call) bool { return c.Method == "ObserveScript" })
		if !strings.Contains(out, "pending  demo/job") || !strings.Contains(out, "Replace "+jobPath) || !strings.Contains(out, want) || !strings.Contains(out, "last=never") || called != exact || len(f.Mutations()) != 0 {
			t.Fatal(exact, out, f.Mutations())
		}
	}
}

func TestSetupInheritsOnlyItsOwnStreams(t *testing.T) {
	const payload = "setup-input\x00\xff\nnext line\n"
	childErr := []byte("setup-stderr\xff")
	for _, tc := range []struct {
		args   []string
		answer string
	}{
		{[]string{"apply", "--yes"}, ""},
		{[]string{"apply"}, " Yes \r\n"},
		{[]string{"apply", "--compact"}, "yes\n"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			f := systemtest.Workbench()
			f.Terminal = tc.answer != ""
			in := bytes.NewBufferString(tc.answer + payload)
			f.Script(outpost.Result{Code: 1}, jobPath+".check")
			factory := component(outpost.OwnedFile("/etc/test-followup", "ok", 0644, []string{"/usr/bin/true"}), job("setup"))
			var out, diag bytes.Buffer
			var followup, setup bool
			h := streamHost{f, func(ctx context.Context, a []string, streams *system.Streams) (outpost.Result, error) {
				if slices.Equal(a, []string{"/usr/bin/true"}) {
					if streams != nil {
						t.Fatal("unrelated follow-up inherited script streams")
					}
					followup = true
					return outpost.Result{}, nil
				}
				if !slices.Equal(a, []string{jobPath}) || streams == nil || streams.In != in {
					t.Fatalf("expected the setup action with the original input stream, got %q", a)
				}
				setup = true
				f.Script(outpost.Result{}, jobPath+".check")
				n, copyErr := io.Copy(streams.Out, streams.In)
				if n != int64(len(payload)) {
					t.Fatalf("setup received %d bytes, want %d", n, len(payload))
				}
				_, writeErr := streams.Err.Write(childErr)
				return outpost.Result{}, errors.Join(copyErr, writeErr)
			}}
			code := cli.RunContext(t.Context(), nil, tc.args, h, in, &out, &diag, factory)
			if code != 0 || !followup || !setup || !strings.Contains(out.String(), payload) || bytes.Contains(out.Bytes(), childErr) ||
				!strings.Contains(out.String(), "\nApplying demo/job\n"+payload) || !bytes.Equal(diag.Bytes(), childErr) {
				t.Fatal(code, followup, setup, out.String(), diag.String())
			}
			for p, n := range f.Nodes {
				if strings.HasPrefix(p, paths.Logs+"/apply-") && (strings.Contains(n.Data, "setup-input") || strings.Contains(n.Data, "setup-stderr")) {
					t.Fatal(n.Data)
				}
			}
		})
	}
}

type finalFailureHost struct {
	*systemtest.Fake
	logWrite, logClose, finalRecord bool
}
type finalFailureLog struct {
	io.WriteCloser
	host *finalFailureHost
}

func (l finalFailureLog) Write(p []byte) (int, error) {
	if l.host.logWrite && bytes.HasPrefix(p, []byte("exit ")) {
		return 0, errors.New("exit log failed")
	}
	return l.WriteCloser.Write(p)
}
func (l finalFailureLog) Close() error {
	if l.host.logClose {
		return errors.Join(l.WriteCloser.Close(), errors.New("close log failed"))
	}
	return l.WriteCloser.Close()
}
func (h *finalFailureHost) NewLog(path string) (io.WriteCloser, error) {
	l, err := h.Fake.NewLog(path)
	if err != nil {
		return nil, err
	}
	return finalFailureLog{l, h}, nil
}
func (h *finalFailureHost) WriteFileAtomic(path string, data []byte, mode fs.FileMode, replace bool) error {
	if h.finalRecord && path == recordPath && !bytes.HasSuffix(data, []byte(" -\n")) {
		return errors.New("exit record failed")
	}
	return h.Fake.WriteFileAtomic(path, data, mode, replace)
}
func TestRunFinalizesLogAndRecordIndependently(t *testing.T) {
	for _, tc := range []struct{ write, close, record bool }{{true, false, false}, {false, true, false}, {false, false, true}, {true, true, true}} {
		h := &finalFailureHost{systemtest.Workbench(), tc.write, tc.close, tc.record}
		s := job("operation")
		h.File(jobPath, s.Body, 0, 0755)
		h.OnExecute = func([]string) (outpost.Result, error) { return outpost.Result{Code: 7}, nil }
		_, diag := scriptCLI(t, h, component(s), 1, "run", "demo/job")
		if !strings.Contains(diag, "result 7") || strings.Contains(diag, "exit log failed") != tc.write || strings.Contains(diag, "close log failed") != tc.close || strings.Contains(diag, "exit record failed") != tc.record {
			t.Fatal(tc, diag)
		}
		want := " 7\n"
		if tc.record {
			want = " -\n"
		}
		if !strings.HasSuffix(h.Nodes[recordPath].Data, want) {
			t.Fatal(tc, h.Nodes[recordPath])
		}
	}
}

func TestRunCancellationIsRecorded(t *testing.T) {
	f := systemtest.Workbench()
	s := job("operation")
	f.File(jobPath, s.Body, 0, 0755)
	ctx, cancel := context.WithCancel(context.Background())
	h := streamHost{f, func(ctx context.Context, _ []string, _ *system.Streams) (outpost.Result, error) {
		cancel()
		return outpost.Result{Code: 124}, ctx.Err()
	}}
	var out, diag bytes.Buffer
	if got := cli.RunContext(ctx, nil, []string{"run", "demo/job"}, h, nil, &out, &diag, component(s)); got != 124 || !strings.HasSuffix(f.Nodes[recordPath].Data, " 124\n") {
		t.Fatal(got, diag.String(), f.Nodes[recordPath])
	}
}

func TestScriptInterpreterSyntax(t *testing.T) {
	for _, header := range []string{"#!", "#!sh", "#!/", "#!/bin/../bin/sh", "#!/bin/sh/", "#!/bin/sh\r",
		"#!/tmp/sh", "#!/usr/local/bin/sh", "#!/usr/bin/tools/sh", "#!/usr/bin/env sh", "#!/bin/gnuenv -S sh -eu"} {
		for _, companion := range []bool{false, true} {
			f := systemtest.New()
			s := job("setup")
			if companion {
				s.Check = header + "\nexit 0\n"
			} else {
				s.Body = header + "\nexit 0\n"
			}
			scriptCLI(t, f, component(s), 2, "version")
			if len(f.Calls) != 0 {
				t.Fatal(header, f.Calls)
			}
		}
	}
	for _, header := range []string{"#!/bin/sh", "#! /usr/bin/python3", "#!\t/bin/bash -eu"} {
		s := job("check")
		s.Body = header + "\n"
		scriptCLI(t, systemtest.New(), component(s), 0, "version")
	}
}

func TestLoggedSetupProbes(t *testing.T) {
	f := systemtest.Workbench()
	s := job("setup")
	s.As = "developer"
	f.File(jobPath, s.Body, 0, 0755)
	f.File(jobPath+".check", s.Check, 0, 0755)
	f.Script(outpost.Result{Code: 1, Out: "private-probe-output", Err: "private-probe-error"}, jobPath+".check")
	f.OnDevExecute = func(outpost.User, []string) (outpost.Result, error) {
		f.Script(outpost.Result{Out: "private-probe-output"}, jobPath+".check")
		return outpost.Result{Out: "private-setup-output"}, nil
	}
	out, diag := scriptCLI(t, f, component(s), 0, "apply", "--yes")
	if !strings.Contains(out, "Applying demo/job") || strings.Contains(out+diag, "private-") {
		t.Fatal(out, diag)
	}
	for path, n := range f.Nodes {
		if strings.HasPrefix(path, paths.Logs+"/apply-") {
			body, probe := fmt.Sprintf("%q]", jobPath), fmt.Sprintf("%q]", jobPath+".check")
			before, after, found := strings.Cut(n.Data, body)
			if !found || !strings.Contains(before, probe) || !strings.Contains(after, probe) || !strings.Contains(before, `"/usr/sbin/runuser" "-u" "dev"`) || strings.Contains(n.Data, "private-") || strings.Contains(n.Data, "#!") {
				t.Fatal(n.Data)
			}
			return
		}
	}
	t.Fatal("apply log missing")
}

func TestScriptEvidenceIsSeparateFromRedactedText(t *testing.T) {
	for _, name := range []string{"ssh-backup", "sk-configuration-sync"} {
		f := systemtest.Workbench()
		s := job("operation")
		s.Name, s.Check = name, s.Body
		s.Summary = "Check ssh-agent status token=private-fixture"
		s.Prerequisites = "Use token=private-fixture"
		factory := component(s)
		id := "demo/" + name
		f.File(paths.Scripts+"/"+id, s.Body, 0, 0755)
		f.File(paths.Scripts+"/"+id+".check", s.Check, 0, 0755)
		f.File(paths.StateDir+"/last-demo."+name, "2026-12-01T00:00:00Z 7\n", 0, 0644)
		f.Script(outpost.Result{Code: 1}, paths.Scripts+"/"+id+".check")
		out, _ := scriptCLI(t, f, factory, 10, "status", id, "--compact", "--exit-code")
		one := inspectJSON(t, f, []string{"status", id, "--exit-code"}, 10, true, factory)
		catalog, _ := scriptCLI(t, f, factory, 0, "operations", id, "--json")
		for _, args := range [][]string{{"operations"}, {"operations", id}, {"run", "--help"}, {"run", id, "--help"}} {
			list, help := scriptCLI(t, f, factory, 0, args...)
			if !strings.Contains(list+help, id+" (root, ") || strings.Contains(list+help, "private-fixture") {
				t.Errorf("%v: missing operation ID or unsafe output", args)
			}
		}
		if one.Selector != id || len(one.Resources) != 1 || one.Resources[0].ID != id ||
			!strings.Contains(catalog, `"id":"`+id+`"`) || !strings.Contains(out, "attention  "+id+"  ") ||
			strings.Contains(out+catalog, "private-fixture") {
			t.Fatal("missing script ID or unsafe output", name)
		}
		for _, text := range []string{out, one.Resources[0].Message} {
			if !strings.Contains(text, "check=unhealthy") || !strings.Contains(text, "exit=7") {
				t.Fatal("missing live or recorded evidence", name)
			}
		}
		guarded := component(outpost.Unless(s, func(outpost.Facts) (string, error) {
			return "Authorization: private-fixture\n" + systemtest.TestKey(), nil
		}))
		out, _ = scriptCLI(t, f, guarded, 10, "status", id, "--compact", "--exit-code")
		one = inspectJSON(t, f, []string{"status", id, "--exit-code"}, 10, true, guarded)
		if strings.Contains(out, "private-fixture") || strings.Contains(out, systemtest.TestKey()) ||
			!strings.Contains(out, "exit=7") || !strings.Contains(one.Resources[0].Message, "exit=7") {
			t.Fatal("guard text exposed or attempt missing", name)
		}
	}
}

func TestCompactStatusKeepsAttemptsAndHealth(t *testing.T) {
	f := systemtest.Workbench()
	s := job("operation")
	s.Check = s.Body
	factory := component(s)
	f.File(recordPath, "2026-12-01T00:00:00Z 7\n", 0, 0644)
	f.Script(outpost.Result{Code: 1}, jobPath+".check")
	for _, installed := range []bool{false, true} {
		state, health := "pending", "unavailable"
		if installed {
			f.File(jobPath, s.Body, 0, 0755)
			f.File(jobPath+".check", s.Check, 0, 0755)
			state, health = "attention", "unhealthy"
		}
		out, _ := scriptCLI(t, f, factory, 10, "status", "--compact", "--exit-code")
		one, _ := scriptCLI(t, f, factory, 10, "status", "--compact", "demo/job", "--exit-code")
		if strings.Contains(out+one, "history only") {
			t.Fatal(out, one)
		}
		for _, want := range []string{state + "  demo/job", "check=" + health, "last=2026-12-01T00:00:00Z exit=7"} {
			if !strings.Contains(out, want) || !strings.Contains(one, want) || len(f.Mutations()) != 0 {
				t.Fatal(out, f.Mutations())
			}
		}
	}
}

func TestStatusSeparatesPreviousFailures(t *testing.T) {
	f := systemtest.Workbench()
	s := job("operation")
	other := s
	other.Name = "other"
	factory := component(s, other, outpost.RootFile("/etc/example.conf", ""))
	scriptCLI(t, f, factory, 0, "apply", "--yes")
	f.Calls = nil
	delete(f.Nodes, "/etc/example.conf")
	const stamp = "2026-01-01T00:00:00Z"
	f.File(recordPath, stamp+" 7\n", 0, 0644)
	f.File(paths.StateDir+"/last-demo.other", stamp+" -\n", 0, 0644)
	plan, _ := scriptCLI(t, f, factory, 10, "plan", "--compact", "--exit-code")
	if !strings.HasSuffix(plan, "1 pending.\n") || strings.Contains(plan, "history only") {
		t.Fatal(plan)
	}
	for _, args := range [][]string{{"status"}, {"status", "--compact"}} {
		out, _ := scriptCLI(t, f, factory, 0, args...)
		if !strings.Contains(out, "attention  demo/job  history only  ") ||
			!strings.Contains(out, "last="+stamp+" exit=7\n") ||
			!strings.Contains(out, "no exit recorded") ||
			!strings.HasSuffix(out, "Current findings  2    History only  1\n") {
			t.Fatal(out)
		}
		one, _ := scriptCLI(t, f, factory, 10, append(args, "demo/job", "--exit-code")...)
		if !strings.Contains(one, "attention  demo/job  history only  ") ||
			!strings.HasSuffix(one, "Current findings  0    History only  1\n") {
			t.Fatal(one)
		}
	}
	if len(f.Mutations()) != 0 {
		t.Fatal(f.Mutations())
	}
}

func TestCompactPlanOnlyShortensFreshScripts(t *testing.T) {
	f := systemtest.Workbench()
	s := job("setup")
	factory := component(s)
	plan := func(want ...string) {
		t.Helper()
		out, _ := scriptCLI(t, f, factory, 10, "plan", "--compact", "--exit-code")
		for _, detail := range want {
			if !strings.Contains(out, detail) || len(f.Mutations()) != 0 {
				t.Fatal(out, f.Mutations())
			}
		}
	}
	plan("pending  demo/job  Install setup (root)", s.Summary, "run setup if the check is unmet")
	f.File(jobPath, "old", 0, 0755)
	plan("Replace "+jobPath+" (", "Create "+jobPath+".check (")
	f.File(jobPath, s.Body, 0, 0755)
	plan("Create " + jobPath + ".check (")
	f.File(jobPath+".check", s.Check, 0, 0755)
	f.Script(outpost.Result{Code: 1}, jobPath+".check")
	plan("check=unhealthy", "run setup if the check is unmet")
}
