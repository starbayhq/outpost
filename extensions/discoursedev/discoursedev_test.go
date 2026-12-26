package discoursedev

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

const (
	action    = "/var/lib/outpost/scripts/discourse-dev/dv"
	probe     = action + ".check"
	updater   = "/var/lib/outpost/scripts/discourse-dev/update-dv"
	operation = "discourse-dev/update-dv"
)

func TestCatalog(t *testing.T) {
	c := Component(outpost.Config{})
	if !reflect.DeepEqual(c, Component(outpost.Config{Developer: "dev-alt", DockerRootless: true})) ||
		c.Name != "discourse-dev" || !slices.Equal(c.Requires, []string{"workbench"}) || len(c.Resources) != 2 {
		t.Fatal("unexpected component or configuration-dependent catalog")
	}
	s := c.Resources[0].(outpost.Script)
	if s.ID() != "dv" || s.Kind != "setup" || s.As != "developer" || strings.Contains(s.Check, "def mise(") || strings.Contains(s.Body, "def latest(") {
		t.Fatal("expected a developer setup with a separate probe")
	}
	op := c.Resources[1].(outpost.Script)
	if op.ID() != "update-dv" || op.As != "developer" || op.Kind != "operation" || op.Check != "" ||
		!strings.Contains(op.Body, "def latest(") || strings.Contains(op.Body, "def setup(") {
		t.Fatal("expected a separate developer operation")
	}
	run(t, testsupport.Workbench(), 0, "version")
	for _, args := range [][]string{{"run", "--help"}, {"run", operation, "--help"}, {"operations", operation}} {
		f := testsupport.New()
		out := run(t, f, 0, args...)
		if !strings.Contains(out, "Compiled operations\n  "+operation+" (developer, 5m0s)  "+op.Summary+"\n") || len(f.Calls) != 0 {
			t.Fatal(out, f.Calls)
		}
		if args[1] == operation && (!strings.Contains(out, "Body effect: changes") || !strings.Contains(out, "dv.toml")) {
			t.Fatal(out)
		}
	}
}

func run(t *testing.T, f *testsupport.Fake, want int, args ...string) string {
	t.Helper()
	f.Calls = nil
	var out, diag bytes.Buffer
	code := testsupport.Run(args, f, nil, &out, &diag, Component)
	if code != want {
		t.Fatalf("%v exit %d, want %d\n%s\n%s", args, code, want, out.String(), diag.String())
	}
	if args[0] != "apply" && !slices.Equal(args, []string{"run", operation}) && len(f.Mutations()) != 0 {
		t.Fatal(f.Mutations())
	}
	return out.String() + diag.String()
}

func reports(t *testing.T, f *testsupport.Fake, want int, state string, probes int) {
	t.Helper()
	for _, cmd := range []string{"plan", "status"} {
		out := run(t, f, want, cmd, "--exit-code")
		if !strings.Contains(out, "discourse-dev/dv") || !strings.Contains(out, state) {
			t.Fatal(out)
		}
		observed := 0
		for _, call := range f.Calls {
			if call.Method == "ObserveScript" {
				observed++
				if call.Args[len(call.Args)-1] != probe || !slices.Contains(call.Args, "USER=dev") ||
					(call.Args[0] == "/usr/sbin/runuser") != (f.UID == 0) {
					t.Fatal(cmd, call)
				}
			}
		}
		if observed != probes {
			t.Fatalf("%s observed %d probes, want %d", cmd, observed, probes)
		}
	}
}

func TestRetryAndInspection(t *testing.T) {
	f := testsupport.Workbench()
	reports(t, f, 10, "check=unavailable", 0)
	f.Script(outpost.Result{Code: 1}, probe)
	starts := 0
	f.OnDevExecute = func(u outpost.User, args []string) (outpost.Result, error) {
		if u.Name != "dev" || !slices.Equal(args, []string{action}) {
			t.Fatal(u, args)
		}
		starts++
		switch starts {
		case 1:
			return outpost.Result{Code: 1}, nil
		case 3:
			f.Script(outpost.Result{}, probe)
		}
		return outpost.Result{}, nil
	}
	run(t, f, 1, "apply", "--yes")
	reports(t, f, 10, "check=unhealthy", 1)
	f.Script(outpost.Result{Code: 2}, probe)
	reports(t, f, 1, "check failed with status 2", 1)
	f.Script(outpost.Result{Code: 1}, probe)
	if out := run(t, f, 1, "apply", "--yes"); !strings.Contains(out, "setup postcheck did not pass") {
		t.Fatal(out)
	}
	run(t, f, 0, "apply", "--yes")
	run(t, f, 0, "apply", "--yes")
	if starts != 3 {
		t.Fatal(starts)
	}
	for _, uid := range []int{0, 1000} {
		f.UID = uid
		reports(t, f, 0, "check=healthy", 1)
	}
}

func TestAccountAndWorkbenchPending(t *testing.T) {
	f := testsupport.Workbench()
	mise := f.Nodes["/usr/local/bin/mise"].Target
	delete(f.Nodes, mise)
	delete(f.Nodes, strings.TrimSuffix(mise, "/mise"))
	delete(f.Nodes, "/usr/local/bin/mise")
	f.File("/etc/outpost/config.toml", "schema_version = 1\n[machine]\ndeveloper = \"dev-alt\"\ncreate_developer = true\n", 0, 0644)
	s := Component(outpost.Config{}).Resources[0].(outpost.Script)
	f.File(action, s.Body, 0, 0755)
	f.File(probe, s.Check, 0, 0755)
	f.File(updater, Component(outpost.Config{}).Resources[1].(outpost.Script).Body, 0, 0755)
	run(t, f, 1, "run", operation)
	for _, c := range f.Calls {
		if c.Method == "DevExecute" || c.Method == "Execute" {
			t.Fatal("update launched without developer", c)
		}
	}
	reports(t, f, 10, "pending  discourse-dev/dv", 0)
	f.Script(outpost.Result{Code: 1}, probe)
	f.OnExecute = func(args []string) (outpost.Result, error) {
		if args[0] != "useradd" {
			t.Fatal(args)
		}
		f.Account("dev-alt", 1234, "/home/dev-alt", "/bin/bash")
		return outpost.Result{}, nil
	}
	f.OnDevExecute = func(u outpost.User, args []string) (outpost.Result, error) {
		if u.Name != "dev-alt" || !slices.Equal(args, []string{action}) ||
			f.Nodes["/usr/local/bin/mise"] == nil || f.Nodes[u.Home+"/.config/mise/config.toml"] == nil {
			t.Fatal("setup before prerequisites", u, args)
		}
		f.Script(outpost.Result{}, probe)
		return outpost.Result{}, nil
	}
	run(t, f, 0, "apply", "--yes")
	f.OnDevExecute = func(u outpost.User, args []string) (outpost.Result, error) {
		if u != f.Accounts["dev-alt"] || !slices.Equal(args, []string{updater}) {
			t.Fatal(u, args)
		}
		return outpost.Result{}, nil
	}
	applyCalls := f.Calls
	run(t, f, 0, "run", operation)
	var calls []string
	for _, c := range append(applyCalls, f.Calls...) {
		if c.Method == "ObserveScript" || c.Method == "DevExecute" {
			path := c.Args[len(c.Args)-1]
			if !slices.Equal(c.Args, []string{"/usr/sbin/runuser", "-u", "dev-alt", "--",
				"/usr/bin/gnuenv", "-i", "-C", "/home/dev-alt",
				"PATH=/home/dev-alt/.local/bin:/home/dev-alt/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin",
				"LANG=C.UTF-8", "LC_ALL=C.UTF-8", "HOME=/home/dev-alt", "USER=dev-alt", "XDG_RUNTIME_DIR=/run/user/1234", path}) {
				t.Fatal(c)
			}
			calls = append(calls, path)
		}
	}
	if !slices.Equal(calls, []string{probe, probe, action, probe, updater}) {
		t.Fatal(calls)
	}
}

func TestExplicitUpdate(t *testing.T) {
	f := testsupport.Workbench()
	f.Script(outpost.Result{}, probe)
	starts := 0
	f.OnDevExecute = func(u outpost.User, args []string) (outpost.Result, error) {
		if u.Name != "dev" || !slices.Equal(args, []string{updater}) {
			t.Fatal(u, args)
		}
		starts++
		if starts == 1 {
			return outpost.Result{Code: 7}, nil
		}
		return outpost.Result{}, nil
	}
	run(t, f, 0, "apply", "--yes")
	reports(t, f, 0, operation, 1)
	if starts != 0 {
		t.Fatal("implicit update")
	}
	run(t, f, 7, "run", operation)
	run(t, f, 0, "plan", "--exit-code")
	run(t, f, 0, "apply", "--yes")
	if out := run(t, f, 10, "status", "--exit-code"); !strings.Contains(out, "exit=7") || starts != 1 {
		t.Fatal(out, starts)
	}
	run(t, f, 0, "run", operation)
	reports(t, f, 0, "check=healthy", 1)
	if starts != 2 {
		t.Fatal(starts)
	}
}
