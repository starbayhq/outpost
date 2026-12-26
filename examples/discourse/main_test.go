package main

import (
	"bytes"
	_ "embed"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

//go:embed config.toml
var config string

const (
	scripts = "/var/lib/outpost/scripts/"
	manager = "user-manager/enable"
	docker  = "rootless-docker/setup"
	driver  = "rootless-docker/cgroup-driver"
	v2      = "rootless-docker/cgroup-v2"
	dv      = "discourse-dev/dv"
	update  = "discourse-dev/update-dv"
)

func fresh(cfg string) *testsupport.Fake {
	f := testsupport.Workbench()
	f.VendorHost()
	mise := f.Nodes["/usr/local/bin/mise"].Target
	delete(f.Nodes, mise)
	delete(f.Nodes, strings.TrimSuffix(mise, "/mise"))
	delete(f.Nodes, "/usr/local/bin/mise")
	f.Dir("/home/dev/.local", 1000, 0755)
	f.Dir("/home/dev/.config/mise", 1000, 0755)
	delete(f.Nodes, "/home/dev/.config/mise/config.toml")
	f.File("/etc/outpost/config.toml", cfg, 0, 0644)
	f.File("/etc/passwd", "dev:x:1000:1000::/home/dev:/bin/bash\n", 0, 0644)
	return f
}

func run(t *testing.T, f *testsupport.Fake, want int, args ...string) string {
	t.Helper()
	f.Calls = nil
	var out bytes.Buffer
	code := testsupport.Run(args, f, nil, &out, &out, components...)
	if code != want {
		t.Fatalf("%v exit %d, want %d\n%s", args, code, want, out.String())
	}
	if args[0] != "apply" && !slices.Equal(args, []string{"run", update}) && len(f.Mutations()) != 0 {
		t.Fatalf("%v wrote to host: %v", args, f.Mutations())
	}
	return out.String()
}

func TestRefusals(t *testing.T) {
	for _, tc := range []struct{ cfg, reason string }{
		{strings.Replace(config, "rootless = true", "rootless = false", 1), "rootless Docker requires docker.rootless = true"},
		{strings.Replace(config, `"dev"`, `"dev-alt"`, 1), "developer account dev-alt is missing"},
	} {
		f := fresh(tc.cfg)
		for _, cmd := range []string{"plan", "status"} {
			if out := run(t, f, 1, cmd, "--exit-code"); !strings.Contains(out, tc.reason) {
				t.Fatal(out)
			}
		}
	}
}

func TestMachine(t *testing.T) {
	help := run(t, testsupport.New(), 0, "run", "--help")
	_, ops, _ := strings.Cut(help, "Compiled operations\n")
	if !strings.HasPrefix(ops, "  "+update+" (developer,") || strings.Count(ops, "\n") != 1 {
		t.Fatal(help)
	}
	t.Run("existing", func(t *testing.T) { exercise(t, config, "dev") })
	t.Run("create", func(t *testing.T) {
		cfg := strings.Replace(config, `"dev"`, "\"dev-alt\"\ncreate_developer = true", 1)
		exercise(t, cfg, "dev-alt")
	})
}

func exercise(t *testing.T, cfg, dev string) {
	t.Helper()
	f := fresh(cfg)
	for _, cmd := range []string{"plan", "status"} {
		out := run(t, f, 10, cmd, "--exit-code")
		rest := out
		for _, id := range []string{"workbench/tool:mise", "workbench/home:.config/mise/config.toml",
			"docker/apt-packages", "docker/linger:" + dev, manager, docker, driver, v2, dv, update} {
			var ok bool
			if _, rest, ok = strings.Cut(rest, "pending  "+id+"  "); !ok {
				t.Fatalf("missing or out of order %s\n%s", id, out)
			}
		}
	}

	// Simulate unmet checks until the corresponding action succeeds.
	for _, id := range []string{manager, docker, dv} {
		f.Script(outpost.Result{Code: 1}, scripts+id+".check")
	}
	for _, id := range []string{driver, v2} {
		f.Script(outpost.Result{}, scripts+id+".check")
	}
	vendor := f.OnExecute
	f.OnExecute = func(args []string) (outpost.Result, error) {
		switch args[0] {
		case "useradd":
			f.Account("dev-alt", 1234, "/home/dev-alt", "/bin/bash")
			f.Nodes["/etc/passwd"].Data += "dev-alt:x:1234:1234::/home/dev-alt:/bin/bash\n"
		case scripts + manager:
			if f.Nodes["/var/lib/systemd/linger/"+dev] == nil {
				t.Fatal("missing stock linger marker")
			}
			f.Script(outpost.Result{}, scripts+manager+".check")
		}
		return vendor(args)
	}
	fail := true
	f.OnDevExecute = func(u outpost.User, args []string) (outpost.Result, error) {
		if u != f.Accounts[dev] || len(args) != 1 {
			t.Fatal(u, args)
		}
		if args[0] == scripts+docker && fail {
			return outpost.Result{Code: 2}, nil
		}
		if args[0] == scripts+dv {
			checkWorkbench(t, f, u)
		}
		if args[0] != scripts+update {
			f.Script(outpost.Result{}, args[0]+".check")
		}
		return outpost.Result{}, nil
	}

	run(t, f, 1, "apply", "--yes")
	checkScripts(t, f, dev, manager, docker)
	if out := run(t, f, 10, "plan", "--exit-code"); !strings.Contains(out, "pending  "+docker) {
		t.Fatal(out)
	}
	fail = false
	run(t, f, 0, "apply", "--yes")
	checkScripts(t, f, dev, docker, dv)
	run(t, f, 0, "plan", "--exit-code")
	out := run(t, f, 0, "status", "--exit-code")
	if strings.Count(out, "check=healthy") != 5 || !strings.Contains(out, "last=never") {
		t.Fatal(out)
	}
	checkScripts(t, f, dev, manager+".check", docker+".check", driver+".check", v2+".check", dv+".check")

	run(t, f, 0, "run", update)
	checkScripts(t, f, dev, update)
	out = run(t, f, 0, "status", "--exit-code")
	_, history, found := strings.Cut(out, "  "+update+"  ")
	row, _, _ := strings.Cut(history, "\n")
	if !found || !strings.Contains(row, " exit=0") {
		t.Fatal(out)
	}
	f.UID = f.Accounts[dev].UID
	if out := run(t, f, 10, "status", "--exit-code"); !strings.Contains(out, "attention  "+manager) || strings.Count(out, "check=healthy") != 4 {
		t.Fatal(out)
	}
}

func checkWorkbench(t *testing.T, f *testsupport.Fake, u outpost.User) {
	t.Helper()
	for _, dir := range []string{"", "/.local", "/.local/bin", "/.config", "/.config/mise"} {
		if n := f.Nodes[u.Home+dir]; n == nil || !n.Mode.IsDir() || n.UID != u.UID {
			t.Fatalf("expected %s to own directory %s", u.Name, u.Home+dir)
		}
	}
	seed := f.Nodes[u.Home+"/.config/mise/config.toml"]
	node := regexp.MustCompile(`^\[tools\]\nnode = "[0-9]+\.[0-9]+\.[0-9]+"\n$`)
	if seed == nil || !seed.Mode.IsRegular() || seed.UID != u.UID || !node.MatchString(seed.Data) {
		t.Fatalf("missing or invalid Workbench Node seed for %s", u.Name)
	}
}

// Check actions on apply and run, or the probes on read-only inspection.
func checkScripts(t *testing.T, f *testsupport.Fake, dev string, want ...string) {
	t.Helper()
	inspect := len(f.Mutations()) == 0
	var got []string
	for _, c := range f.Calls {
		if c.Method != "ObserveScript" && c.Method != "Execute" && c.Method != "DevExecute" {
			continue
		}
		path := c.Args[len(c.Args)-1]
		id, ok := strings.CutPrefix(path, scripts)
		if !ok || (c.Method == "ObserveScript") != inspect {
			continue
		}
		if id == manager || id == manager+".check" {
			if len(c.Args) != 1 || c.ScriptDeveloper != dev {
				t.Fatal(c)
			}
		} else if c.Args[0] != "/usr/sbin/runuser" || c.Args[2] != dev || !slices.Contains(c.Args, "USER="+dev) || c.ScriptDeveloper != "" {
			t.Fatal(c)
		}
		got = append(got, id)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("scripts %v, want %v", got, want)
	}
}
