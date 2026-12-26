package usermanager

import (
	"bytes"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

const action = "/var/lib/outpost/scripts/user-manager/enable"
const probe = action + ".check"
const marker = "/var/lib/systemd/linger/dev"
const local = "dev:x:1000:1000::/home/dev:/bin/bash\n"

func installed() *testsupport.Fake {
	f := testsupport.Workbench()
	f.File("/etc/passwd", local, 0, 0644)
	f.File(action, enable, 0, 0755)
	f.File(probe, check, 0, 0755)
	return f
}

func TestCatalog(t *testing.T) {
	declared := Component(outpost.Config{})
	configured := Component(outpost.Config{Developer: "dev-alt", DockerRootless: true})
	for _, c := range []outpost.Component{declared, configured} {
		if c.Name != "user-manager" || !slices.Equal(c.Requires, []string{"account"}) || len(c.Resources) != 1 {
			t.Fatal(c.Name, c.Requires, len(c.Resources))
		}
		if c.Resources[0].ID() != "enable" {
			t.Fatal(c.Resources[0].ID())
		}
	}
	// CLI binding compares the guarded script's full declaration across passes.
	f := installed()
	f.File(marker, "", 0, 0644)
	f.Script(outpost.Result{}, probe)
	out := run(t, f, 0, "plan", "--exit-code")
	if !strings.Contains(out, "present  user-manager/enable") || !strings.Contains(out, "(setup, root, 1m0s)") || !strings.Contains(out, "check=healthy") {
		t.Fatal(out)
	}
}

func TestEnableReusesExistingScriptName(t *testing.T) {
	const path = "/var/lib/outpost/scripts/work/linger"
	factory := func(cfg outpost.Config) outpost.Component {
		return outpost.Component{Name: "work", Resources: []outpost.Resource{Enable(cfg, "linger")}}
	}
	f := testsupport.Workbench()
	f.File("/etc/passwd", local, 0, 0644)
	f.File(marker, "", 0, 0644)
	f.File(path, "#!/bin/bash\nexit 1\n", 0, 0755)
	f.File(path+".check", "#!/bin/bash\nexit 2\n", 0, 0755)
	f.Script(outpost.Result{}, path+".check")
	var out bytes.Buffer
	if code := testsupport.Run([]string{"apply", "--yes"}, f, nil, &out, &out, factory); code != 0 {
		t.Fatalf("apply exit %d: %s", code, &out)
	}
	if f.Nodes[path].Data != enable || f.Nodes[path+".check"].Data != check || f.Nodes[action] != nil {
		t.Fatal("expected both scripts at the original paths")
	}
	checked := false
	for _, c := range f.Calls {
		if c.Method == "ObserveScript" && slices.Equal(c.Args, []string{path + ".check"}) {
			checked = true
		}
		if c.Method == "Execute" {
			t.Fatal("unexpected setup on a healthy host", c)
		}
	}
	if !checked {
		t.Fatal("missing check at the original path")
	}
}

func TestJobs(t *testing.T) {
	const path = "/usr/local/bin/outpost-job"
	factory := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "work", Resources: []outpost.Resource{Jobs()}}
	}
	f := testsupport.Workbench()
	check := func(want int, args ...string) {
		t.Helper()
		f.Calls = nil
		var out bytes.Buffer
		code := testsupport.Run(args, f, nil, &out, &out, factory)
		if code != want || args[0] != "apply" && len(f.Mutations()) != 0 {
			t.Fatalf("%v exit %d: %s", args, code, &out)
		}
		for _, c := range f.Calls {
			if c.Method == "Execute" || c.Method == "DevExecute" || c.Method == "ObserveScript" {
				t.Fatal("unexpected job execution", c)
			}
		}
	}
	if Jobs().ID() != "file:"+path {
		t.Fatal(Jobs().ID())
	}
	check(10, "plan", "--exit-code")
	check(0, "apply", "--yes")
	if n := f.Nodes[path]; n == nil || !n.RootOwnedFile() || n.Mode != 0755 || n.Data != jobs ||
		!strings.HasPrefix(n.Data, "#!/usr/bin/python3 -ISB\n") {
		t.Fatal("expected the embedded job helper")
	}
	check(0, "plan", "--exit-code")
	check(0, "status", "--exit-code")
	f.Nodes[path].Data = "old"
	check(10, "plan", "--exit-code")
	check(0, "apply", "--yes")
	if f.Nodes[path].Data != jobs {
		t.Fatal("expected replacement of the old job helper")
	}
}

func TestMemoryLimits(t *testing.T) {
	const path = "/var/lib/outpost/scripts/work/memory"
	factory := func(high, maximum uint32) func(outpost.Config) outpost.Component {
		return func(cfg outpost.Config) outpost.Component {
			return outpost.Component{Name: "work", Resources: []outpost.Resource{MemoryLimits(cfg, high, maximum)}}
		}
	}
	for _, limits := range [][2]uint32{{0, 256}, {512, 256}, {512, 512}} {
		if _, err := outpost.ValidateConfig([]byte(installed().Nodes["/etc/outpost/config.toml"].Data),
			factory(limits[0], limits[1])); err == nil {
			t.Fatal("invalid limits accepted", limits)
		}
	}
	f := installed()
	f.Script(outpost.Result{Code: 1}, path+".check")
	starts := 0
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		if !slices.Equal(argv, []string{path}) {
			t.Fatal(argv)
		}
		starts++
		f.Script(outpost.Result{}, path+".check")
		return outpost.Result{}, nil
	}
	run := func(want int, args ...string) string {
		t.Helper()
		f.Calls = nil
		var out bytes.Buffer
		code := testsupport.Run(args, f, nil, &out, &out, factory(512, 768))
		if code != want || args[0] != "apply" && len(f.Mutations()) != 0 {
			t.Fatalf("%v exit %d: %s", args, code, &out)
		}
		return out.String()
	}
	if out := run(10, "plan", "--exit-code"); !strings.Contains(out, "work/memory  Set MemoryHigh=512M and MemoryMax=768M") {
		t.Fatal(out)
	}
	run(0, "apply", "--yes")
	run(0, "apply", "--yes")
	if starts != 1 || f.Nodes[path].Data != memory+"apply(512, 768)\n" || f.Nodes[path+".check"].Data != memory+"check(512, 768)\n" {
		t.Fatal("unexpected memory setup")
	}
	run(0, "status", "--exit-code")
	f.Script(outpost.Result{Code: 1}, path+".check")
	run(10, "plan", "--exit-code")
	f.UID = f.Accounts["dev"].UID
	if out := run(10, "status", "--exit-code"); !strings.Contains(out, "check=unavailable") {
		t.Fatal(out)
	}
	f.UID = 0
	f.Nodes["/etc/passwd"].Data = ""
	run(1, "plan", "--exit-code")
}

func run(t *testing.T, f *testsupport.Fake, want int, args ...string) string {
	t.Helper()
	f.Calls = nil
	var out, diag bytes.Buffer
	code := testsupport.Run(args, f, nil, &out, &diag, Component)
	if code != want {
		t.Fatalf("%v exit %d, want %d\n%s\n%s", args, code, want, out.String(), diag.String())
	}
	if args[0] != "apply" && len(f.Mutations()) != 0 {
		t.Fatalf("inspection wrote to host: %v", f.Mutations())
	}
	return out.String() + diag.String()
}

func TestSetupRetry(t *testing.T) {
	f := testsupport.Workbench()
	f.File("/etc/passwd", local, 0, 0644)
	f.Script(outpost.Result{Code: 1}, probe)
	f.Script(outpost.Result{Code: 1}, action)
	if out := run(t, f, 1, "apply", "--yes"); !strings.Contains(out, "user-manager/enable") {
		t.Fatal(out)
	}
	for _, cmd := range []string{"plan", "status"} {
		out := run(t, f, 10, cmd, "--exit-code")
		if !strings.Contains(out, "pending  user-manager/enable") || !strings.Contains(out, "check=unhealthy") {
			t.Fatal(out)
		}
		f.Script(outpost.Result{Code: 2}, probe)
		if out := run(t, f, 1, cmd, "--exit-code"); !strings.Contains(out, "check failed with status 2") {
			t.Fatal(out)
		}
		f.Script(outpost.Result{Code: 1}, probe)
	}
	starts := 0
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		if !slices.Equal(argv, []string{action}) {
			t.Fatal(argv)
		}
		starts++
		f.File(marker, "", 0, 0644)
		f.Script(outpost.Result{}, probe)
		return outpost.Result{}, nil
	}
	run(t, f, 0, "apply", "--yes")
	run(t, f, 0, "apply", "--yes")
	if starts != 1 {
		t.Fatal(starts)
	}
	for _, cmd := range []string{"plan", "status"} {
		if out := run(t, f, 0, cmd, "--exit-code"); !strings.Contains(out, "check=healthy") {
			t.Fatal(out)
		}
	}

	f.UID = 1000
	if out := run(t, f, 10, "status", "--exit-code"); !strings.Contains(out, "check=unavailable") {
		t.Fatal(out)
	}
	for _, c := range f.Calls {
		if c.Method == "ObserveScript" {
			t.Fatal("developer dispatched root probe")
		}
	}
}

func TestBeforeAccountCreation(t *testing.T) {
	f := installed()
	f.File("/etc/outpost/config.toml", "schema_version = 1\n[machine]\ndeveloper = \"dev-alt\"\ncreate_developer = true\n", 0, 0644)
	f.Script(outpost.Result{Code: 1}, probe)
	if out := run(t, f, 10, "plan", "--exit-code"); !strings.Contains(out, "pending  user-manager/enable") {
		t.Fatal(out)
	}
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		switch argv[0] {
		case "useradd":
			f.Account("dev-alt", 1234, "/home/dev-alt", "/bin/bash")
			f.Nodes["/etc/passwd"].Data += "dev-alt:x:1234:1234::/home/dev-alt:/bin/bash\n"
		case action:
			if f.Accounts["dev-alt"].UID != 1234 {
				t.Fatal("setup ran before account creation")
			}
			f.Script(outpost.Result{}, probe)
		default:
			t.Fatal(argv)
		}
		return outpost.Result{}, nil
	}
	run(t, f, 0, "apply", "--yes")
	var calls []string
	for _, c := range f.Calls {
		if c.Method == "Execute" && c.Args[0] == "useradd" && !slices.Equal(calls, []string{probe}) {
			t.Fatal("expected a probe before account creation", calls)
		}
		if c.Method == "ObserveScript" || c.Method == "Execute" && c.Args[0] == action {
			if c.ScriptDeveloper != "dev-alt" || len(c.Args) != 1 {
				t.Fatal(c)
			}
			calls = append(calls, c.Args[0])
		}
	}
	if len(calls) < 3 || calls[0] != probe || !slices.Equal(calls[len(calls)-2:], []string{action, probe}) {
		t.Fatal(calls)
	}
}

func TestRefuseBeforeProbe(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*testsupport.Fake)
		want   string
	}{
		{"NSS only", func(f *testsupport.Fake) { f.Nodes["/etc/passwd"].Data = "" }, "requires a local developer"},
		{"different UID", func(f *testsupport.Fake) { f.Nodes["/etc/passwd"].Data = strings.Replace(local, "1000", "1234", 1) }, "matching, valid UID"},
		{"duplicate", func(f *testsupport.Fake) { f.Nodes["/etc/passwd"].Data += local }, "ambiguous local"},
		{"read failure", func(f *testsupport.Fake) { f.Errors["ReadFile /etc/passwd"] = fs.ErrPermission }, "cannot read local accounts"},
		{"reverse failure", func(f *testsupport.Fake) { f.Errors["LookupUID 1000"] = fs.ErrNotExist }, "does not resolve back"},
		{"directory", func(f *testsupport.Fake) { f.Dir(marker, 0, 0755) }, "regular file"},
		{"link", func(f *testsupport.Fake) { f.Link(marker, "/etc/passwd") }, "regular file"},
		{"stat failure", func(f *testsupport.Fake) { f.Errors["Lstat "+marker] = fs.ErrPermission }, "cannot inspect linger marker"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := installed()
			tc.change(f)
			f.Script(outpost.Result{Code: 1}, probe)
			for _, cmd := range []string{"plan", "status"} {
				out := run(t, f, 1, cmd, "--exit-code")
				if !strings.Contains(out, "user-manager/enable") || !strings.Contains(out, tc.want) {
					t.Fatal(out)
				}
				for _, c := range f.Calls {
					if c.Method == "ObserveScript" {
						t.Fatal("unsafe probe", c)
					}
				}
			}
		})
	}
}

type wrongOwner struct{ outpost.Facts }

func (wrongOwner) LookupUID(uid int) (outpost.User, error) {
	return outpost.User{Name: "dev-alt", UID: uid}, nil
}

func TestLookupDisagreement(t *testing.T) {
	f := installed()
	r := Component(outpost.Config{Developer: "dev", CreateDeveloper: true}).Resources[0]
	if _, _, err := r.Inspect(wrongOwner{f}); err == nil || !strings.Contains(err.Error(), "does not resolve back") {
		t.Fatal(err)
	}
	// An NSS miss with a local account cannot be repaired by useradd.
	delete(f.Accounts, "dev")
	if _, _, err := r.Inspect(f); err == nil || !strings.Contains(err.Error(), "cannot resolve developer") {
		t.Fatal(err)
	}
	if len(f.Mutations()) > 0 {
		t.Fatal(f.Mutations())
	}
}
