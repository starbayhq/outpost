package rootlessdocker

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

const (
	config = "/etc/outpost/config.toml"
	dir    = "/var/lib/outpost/scripts/rootless-docker/"
	action = dir + "setup"
	check  = action + ".check"
	driver = dir + "cgroup-driver.check"
	v2     = dir + "cgroup-v2.check"
)

// Extensions cannot import one another. Stand in for the earlier manager row.
func manager(outpost.Config) outpost.Component {
	return outpost.Component{Name: "user-manager", Resources: []outpost.Resource{
		outpost.RootFile("/etc/manager-ready", ""),
	}}
}

func fresh() *testsupport.Fake {
	f := testsupport.Workbench()
	f.VendorHost()
	f.Nodes[config].Data += "[docker]\nrootless = true\n"
	f.Script(outpost.Result{Code: 1}, check)
	f.Script(outpost.Result{}, driver)
	f.Script(outpost.Result{}, v2)
	return f
}

func run(t *testing.T, f *testsupport.Fake, want int, args ...string) string {
	t.Helper()
	f.Calls = nil
	var out bytes.Buffer
	code := testsupport.Run(args, f, nil, &out, &out, manager, Component)
	if code != want {
		t.Fatalf("%v exit %d, want %d\n%s", args, code, want, out.String())
	}
	if args[0] != "apply" && len(f.Mutations()) != 0 {
		t.Fatalf("inspection wrote to host: %v", f.Mutations())
	}
	return out.String()
}

func TestCatalogAndOrder(t *testing.T) {
	for _, cfg := range []outpost.Config{{}, {Developer: "dev-alt", DockerRootless: true}} {
		c := Component(cfg)
		var ids []string
		for _, r := range c.Resources {
			ids = append(ids, r.ID())
		}
		if c.Name != "rootless-docker" || !slices.Equal(c.Requires, []string{"user-manager"}) ||
			!slices.Equal(ids, []string{"setup", "cgroup-driver", "cgroup-v2"}) {
			t.Fatal(c.Name, c.Requires, ids)
		}
	}
	for _, factories := range [][]func(outpost.Config) outpost.Component{{Component}, {Component, manager}} {
		f := fresh()
		var out bytes.Buffer
		code := testsupport.Run([]string{"plan"}, f, nil, &out, &out, factories...)
		if code != 2 || !strings.Contains(out.String(), `"rootless-docker" requires "user-manager"`) || len(f.Calls) != 0 {
			t.Fatal(code, out.String(), f.Calls)
		}
	}

	// Outpost compares every compiled field of each script in both passes.
	f := fresh()
	for _, cmd := range []string{"plan", "status"} {
		report := run(t, f, 10, cmd, "--exit-code")
		out := report
		for _, want := range []string{"pending  docker/apt-packages", "pending  user-manager/",
			"pending  rootless-docker/setup", "select the rootless context", "(setup, developer,",
			"pending  rootless-docker/cgroup-driver", "pending  rootless-docker/cgroup-v2"} {
			var ok bool
			if _, out, ok = strings.Cut(out, want); !ok {
				t.Fatalf("missing or out of order %q\n%s", want, report)
			}
		}
	}
	if out := run(t, f, 10, "plan", "--compact", "--exit-code"); !strings.Contains(out, "select the rootless context") {
		t.Fatal(out)
	}
}

func TestRequiredPreparation(t *testing.T) {
	for _, conflict := range []string{"disabled", "/usr/bin/docker", "/etc/apt/sources.list.d/outpost-docker.sources"} {
		f := fresh()
		want := "rootless Docker requires docker.rootless = true"
		if conflict == "disabled" {
			f.Nodes[config].Data = strings.Replace(f.Nodes[config].Data, "true", "false", 1)
		} else {
			f.File(conflict, "foreign", 0, 0644)
			reason, err := outpost.DockerConflict(f)
			if err != nil || reason == "" {
				t.Fatal(reason, err)
			}
			want = reason
		}
		for _, cmd := range []string{"plan", "status"} {
			out := run(t, f, 1, cmd, "--exit-code")
			if !strings.Contains(out, "rootless-docker/setup: "+want) {
				t.Fatal(out)
			}
		}
	}
}

func TestSetupRetryAndHealth(t *testing.T) {
	f := fresh()
	attempts := 0
	f.OnDevExecute = func(u outpost.User, argv []string) (outpost.Result, error) {
		if u != f.Accounts["dev"] || !slices.Equal(argv, []string{action}) || f.Nodes["/etc/manager-ready"] == nil {
			t.Fatal(u, argv)
		}
		attempts++
		switch attempts {
		case 1:
			return outpost.Result{Code: 2}, nil
		case 2: // Installer claimed success without satisfying the postcheck.
		case 3:
			f.Script(outpost.Result{}, check)
		default:
			t.Fatal("unexpected reinstall")
		}
		return outpost.Result{}, nil
	}
	if out := run(t, f, 1, "apply", "--yes"); !strings.Contains(out, "script exited with status 2") {
		t.Fatal(out)
	}
	for _, cmd := range []string{"plan", "status"} {
		out := run(t, f, 10, cmd, "--exit-code")
		if !strings.Contains(out, "pending  rootless-docker/setup") || !strings.Contains(out, "check=unhealthy") {
			t.Fatal(out)
		}
	}
	if out := run(t, f, 1, "apply", "--yes"); !strings.Contains(out, "setup postcheck did not pass") {
		t.Fatal(out)
	}
	run(t, f, 0, "apply", "--yes")
	for path, body := range map[string]string{
		action: probe + setup, check: probe + "probe setup\n",
		driver: probe + "probe driver\n", v2: probe + "probe v2\n",
	} {
		if n := f.Nodes[path]; n == nil || n.Data != body || n.Mode != 0755 || !n.RootOwnedFile() {
			t.Fatal(path)
		}
	}
	for _, path := range []string{driver, v2} {
		f.Script(outpost.Result{Code: 1}, path)
		run(t, f, 0, "plan", "--exit-code")
		run(t, f, 0, "apply", "--yes")
		f.UID = 1000
		out := run(t, f, 10, "status", "--exit-code")
		id := strings.TrimSuffix(strings.TrimPrefix(path, dir), ".check")
		if !strings.Contains(out, "attention  rootless-docker/"+id) || strings.Count(out, "check=unhealthy") != 1 {
			t.Fatal(out)
		}
		f.UID = 0
		f.Script(outpost.Result{}, path)
	}
	run(t, f, 0, "status", "--exit-code")
	f.Script(outpost.Result{Code: 3}, check)
	for _, cmd := range []string{"plan", "status"} {
		out := run(t, f, 1, cmd, "--exit-code")
		if !strings.Contains(out, "check failed with status 3") || !strings.Contains(out, "assign subordinate UIDs and GIDs manually") {
			t.Fatal(out)
		}
	}
}

func TestAwaitDeveloper(t *testing.T) {
	f := fresh()
	f.Nodes[config].Data = "schema_version = 1\n[machine]\ndeveloper = \"dev-alt\"\ncreate_developer = true\n[docker]\nrootless = true\n"
	f.File(action, probe+setup, 0, 0755)
	f.File(check, probe+"probe setup\n", 0, 0755)
	for _, cmd := range []string{"plan", "status"} {
		out := run(t, f, 10, cmd, "--exit-code")
		if !strings.Contains(out, "pending  rootless-docker/setup") || !strings.Contains(out, "check=unavailable") {
			t.Fatal(out)
		}
		for _, c := range f.Calls {
			if c.Method == "ObserveScript" {
				t.Fatal("probe before account creation", c)
			}
		}
	}
	vendor := f.OnExecute
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		if argv[0] == "useradd" {
			f.Account("dev-alt", 1234, "/home/dev-alt", "/bin/bash")
		}
		return vendor(argv)
	}
	f.OnDevExecute = func(u outpost.User, argv []string) (outpost.Result, error) {
		if u.Name != "dev-alt" || u.UID != 1234 || !slices.Equal(argv, []string{action}) {
			t.Fatal(u, argv)
		}
		f.Script(outpost.Result{}, check)
		return outpost.Result{}, nil
	}
	run(t, f, 0, "apply", "--yes")
	run(t, f, 0, "status", "--exit-code")
	var observed []string
	for _, c := range f.Calls {
		if c.Method == "ObserveScript" {
			if c.Args[2] != "dev-alt" || !slices.Contains(c.Args, "XDG_RUNTIME_DIR=/run/user/1234") {
				t.Fatal(c)
			}
			observed = append(observed, c.Args[len(c.Args)-1])
		}
	}
	if !slices.Equal(observed, []string{check, driver, v2}) {
		t.Fatal(observed)
	}
}
