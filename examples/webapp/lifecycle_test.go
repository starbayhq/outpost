package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

const (
	gitHead     = "/home/dev/projects/webapp/.git/HEAD"
	scriptDir   = "/var/lib/outpost/scripts/webapp/"
	gitAction   = scriptDir + "git-init"
	echoAction  = scriptDir + "echo"
	healthCheck = scriptDir + "health.check"
	secretCheck = scriptDir + "secret-ready.check"
)

func TestWebappLifecycle(t *testing.T) {
	originalRevision := exampleRevision
	t.Cleanup(func() { exampleRevision = originalRevision })
	exampleRevision = "v1"
	f := testsupport.Workbench()
	f.Package("postgresql", "")
	f.Package("redis-server", "")
	f.Dir("/var/lib", 0, 0755)
	f.Script(outpost.Result{Code: 1}, gitAction+".check")
	f.Script(outpost.Result{Code: 1}, secretCheck)
	const units = scriptDir + "verify-units"
	f.Script(outpost.Result{Code: 1}, units+".check")
	f.Script(outpost.Result{}, healthCheck)
	gitRuns, echoRuns, reloads, echoExit := 0, 0, 0, 0
	apt := [][]string{
		{"apt-get", "--error-on=any", "update"},
		{"apt-get", "install", "-o", "DPkg::Lock::Timeout=300", "--assume-yes", "--no-install-recommends", "--no-remove", "--", "postgresql", "redis-server"},
	}
	syntaxChecks := 0
	f.OnExecute = func(a []string) (outpost.Result, error) {
		switch {
		case len(apt) > 0 && slices.Equal(a, apt[0]):
			apt = apt[1:]
			if a[1] == "install" {
				f.Package("postgresql", "1")
				f.Package("redis-server", "1")
			}
		case slices.Equal(a, []string{"/usr/bin/dash", "-n", helperPath}):
			syntaxChecks++
			if helper := f.Nodes[helperPath]; helper == nil || helper.Mode != 0755 {
				t.Fatal("syntax check ran before executable helper publication")
			}
		case slices.Equal(a, []string{units}):
			reloads++
			if reloads == 1 {
				return outpost.Result{Code: 1}, nil
			}
			f.Script(outpost.Result{}, units+".check")
		default:
			t.Fatalf("unexpected root action %q", a)
		}
		return outpost.Result{}, nil
	}
	f.OnDevExecute = func(u outpost.User, a []string) (outpost.Result, error) {
		if u != f.Accounts["dev"] {
			t.Fatal(u, a)
		}
		if slices.Equal(a, []string{echoAction}) {
			echoRuns++
			return outpost.Result{Code: echoExit}, nil
		}
		home := f.Nodes["/home/dev/projects/webapp"]
		if !slices.Equal(a, []string{gitAction}) || home == nil || home.UID != 1000 || !home.Mode.IsDir() {
			t.Fatal("unexpected developer action", a)
		}
		gitRuns++
		f.File(gitHead, "ref: refs/heads/main\n", u.UID, 0644)
		f.Script(outpost.Result{}, gitAction+".check")
		return outpost.Result{}, nil
	}
	const value = "fixture-bytes-only-in-secret-stdin\x00\n"
	secret := outpost.SecretPath(secretName)
	run := func(want int, argv ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		f.Calls = nil
		input := ""
		if argv[0] == "secret" {
			input = value
		}
		code := testsupport.Run(argv, f, strings.NewReader(input), &out, &stderr, webapp)
		if code != want {
			t.Fatalf("%v exited %d, want %d: %s%s", argv, code, want, &out, &stderr)
		}
		if (argv[0] == "plan" || argv[0] == "status") && len(f.Mutations()) != 0 {
			t.Fatal(f.Mutations())
		}
		if argv[0] == "run" && out.Len() != 0 {
			t.Fatalf("framework wrote to operation stdout: %q", out.String())
		}
		if argv[0] == "run" && want == 1 && !strings.Contains(stderr.String(), "run apply first") {
			t.Fatalf("refusal omitted repair guidance: %s", &stderr)
		}
		marker := strings.TrimSuffix(value, "\x00\n")
		if strings.Contains(out.String()+stderr.String()+fmt.Sprint(f.Calls), marker) {
			t.Fatal("fixture bytes appeared in output or call trace")
		}
		for _, c := range f.Calls {
			if c.Method == "ReadFile" && slices.Contains(c.Args, secret) {
				t.Fatal("inspection read secret bytes")
			}
			if c.Method == "NewLog" && strings.Contains(f.Nodes[c.Args[0]].Data, marker) {
				t.Fatal("fixture bytes appeared in a log")
			}
		}
		return out.String()
	}
	requireInOrder(t, run(0, "operations", "webapp/echo"), "webapp/echo (developer", "read-only",
		"Public sample bytes", "The same bytes on stdout", "Compare stdout", "records an attempt")
	if len(f.Calls) != 0 {
		t.Fatal(f.Calls)
	}
	for _, command := range []string{"plan", "status"} {
		report := run(10, command, "--exit-code")
		requireInOrder(t, report, "pending  webapp/apt-packages", "pending  webapp/root-file:/etc/webapp.conf",
			"pending  webapp/dev-dir:projects/webapp", "webapp/git-init", "Create "+helperPath, "webapp/echo", "webapp/health", "webapp/secret-ready", "Create "+unitPath, "Create "+timerPath)
	}
	run(1, "apply", "--yes")
	requireInOrder(t, run(10, "plan", "--exit-code"), "pending  webapp/verify-units", "1 pending.")
	run(0, "apply", "--yes")
	config := f.Nodes["/etc/webapp.conf"]
	if len(apt) != 0 || config == nil || !config.RootOwnedFile() || config.Mode != 0644 || config.Data != "mode=dev\n" {
		t.Fatal("incomplete bootstrap", apt, config)
	}
	config.Data = "operator content\n"
	if helper := f.Nodes[helperPath]; helper == nil || helper.Mode != 0755 || !helper.RootOwnedFile() ||
		f.Nodes[gitHead] == nil || gitRuns != 1 || echoRuns != 0 || reloads != 2 || syntaxChecks != 1 {
		t.Fatal("apply without a secret did not converge the unguarded resources")
	}
	command := "ExecStart=/usr/local/bin/" + outpost.CommandName() + " run webapp/echo --allow-experimental-platform"
	if unit := f.Nodes[unitPath]; unit == nil || !strings.Contains(unit.Data, command) ||
		!strings.Contains(unit.Data, "StandardInput=null") {
		t.Fatal("unit was not published with the fixed operation and closed stdin")
	}
	if timer := f.Nodes[timerPath]; timer == nil || !strings.Contains(timer.Data, "OnCalendar=hourly\nUnit=webapp.service") {
		t.Fatal("timer was not published with the hour and target unit")
	}
	run(0, "plan", "--exit-code")
	requireInOrder(t, run(10, "status", "--exit-code"), "webapp/echo", "last=never",
		"webapp/health", "check=healthy", "webapp/secret-ready", outpost.CommandName()+" secret "+secretName, "check=unhealthy")
	run(0, "secret", secretName)
	if node := f.Nodes[secret]; node == nil || node.Mode != 0600 || node.Data != value || !node.RootOwnedFile() {
		t.Fatal("secret publication failed")
	}
	f.Script(outpost.Result{}, secretCheck)
	run(0, "status", "--exit-code")
	echoExit = 7
	run(7, "run", "webapp/echo")
	requireInOrder(t, run(10, "status", "--exit-code"), "webapp/echo", "exit=7")
	run(0, "plan", "--exit-code")
	run(0, "apply", "--yes")
	requireInOrder(t, run(10, "status", "--exit-code"), "webapp/echo", "exit=7")
	if f.Nodes["/etc/webapp.conf"] != config || config.Data != "operator content\n" {
		t.Fatal("apply replaced an existing configuration")
	}
	if gitRuns != 1 || echoRuns != 1 || reloads != 2 || syntaxChecks != 1 {
		t.Fatal("converged apply reran actions", gitRuns, echoRuns, reloads, syntaxChecks)
	}
	echoExit = 0
	run(0, "run", "webapp/echo")
	requireInOrder(t, run(0, "status", "--exit-code"), "webapp/echo", "exit=0")

	v1Helper, v1Echo := f.Nodes[helperPath].Data, f.Nodes[echoAction].Data
	exampleRevision = "v2"
	requireInOrder(t, run(10, "plan", "--exit-code"), "Replace "+helperPath, "webapp/echo")
	run(1, "run", "webapp/echo")
	if echoRuns != 2 || f.Nodes[echoAction].Data != v1Echo {
		t.Fatal("run dispatched or installed the drifted operation")
	}
	requireInOrder(t, run(10, "status", "--exit-code"), "webapp/echo", "exit=1")
	run(0, "apply", "--yes")
	if helper, echo := f.Nodes[helperPath].Data, f.Nodes[echoAction].Data; helper == v1Helper ||
		!strings.Contains(helper, "gnutest -x /usr/local/bin/"+outpost.CommandName()) || echo == v1Echo ||
		!strings.Contains(echo, "exec /usr/bin/gnucat") || syntaxChecks != 2 || echoRuns != 2 {
		t.Fatal("apply did not repair both v2 files and check the helper without running echo")
	}
	run(0, "plan", "--exit-code")
	requireInOrder(t, run(10, "status", "--exit-code"), "webapp/echo", "exit=1")
	run(0, "run", "webapp/echo")
	requireInOrder(t, run(0, "status", "--exit-code"), "webapp/echo", "exit=0")
	f.Script(outpost.Result{Code: 1}, healthCheck)
	requireInOrder(t, run(10, "status", "--exit-code"), "webapp/health", "check=unhealthy")
	run(0, "plan", "--exit-code")
}

func requireInOrder(t *testing.T, report string, parts ...string) {
	t.Helper()
	remaining := report
	for _, part := range parts {
		i := strings.Index(remaining, part)
		if i < 0 {
			t.Fatalf("%q missing or out of order in %s", part, report)
		}
		remaining = remaining[i+len(part):]
	}
}
