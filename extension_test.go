package outpost_test

import (
	"bytes"
	"embed"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestGNUCoreutilsTarget(t *testing.T) {
	const text = "/usr/bin/@GNU@mv --no-copy && @GNU@test -f file # @OTHER@"
	const want = "/usr/bin/gnumv --no-copy && gnutest -f file # @OTHER@"
	if outpost.GNUCoreutilsPackage != "gnu-coreutils" || outpost.WithGNUCoreutils(text) != want ||
		outpost.WithGNUCoreutils(want) != want {
		t.Fatal("unexpected target tools", outpost.GNUCoreutilsPackage, outpost.WithGNUCoreutils(text))
	}
}

func TestValidateConfig(t *testing.T) {
	const text = "schema_version = 1\nmachine.developer = 'dev'\nagents.codex = true\n"
	want := outpost.Config{Developer: "dev", Codex: true}
	data := []byte(text)
	if cfg, err := outpost.ValidateConfig(data); err != nil || cfg != want {
		t.Fatal(cfg, err)
	}
	var passes []outpost.Config
	factory := func(cfg outpost.Config) outpost.Component {
		passes = append(passes, cfg)
		op := outpost.DeveloperOperation("report", "Report usage", time.Minute, "#!/bin/sh\nexit 0\n")
		guard := func(outpost.Facts) (string, error) {
			t.Fatal("local validation ran a guard")
			return "", nil
		}
		return outpost.Component{Name: "demo", Resources: []outpost.Resource{outpost.WaitFor(op, guard)}}
	}
	cfg, err := outpost.ValidateConfig(data, factory)
	if err != nil || cfg != want || !slices.Equal(passes, []outpost.Config{{}, want}) {
		t.Fatal(cfg, err, passes)
	}
	for _, tc := range []struct {
		data []byte
		want string
	}{
		{[]byte(text + "machine.develper = 'private-fixture'\n"), "Did you mean machine.developer?"},
		{[]byte(text + "[private-fixture"), "invalid TOML at line 4"},
		{make([]byte, (8<<20)+1), "inspection limit"},
	} {
		got, err := outpost.ValidateConfig(tc.data, factory)
		if got != (outpost.Config{}) || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-fixture") {
			t.Errorf("want %q and a zero Config, got %v, %v", tc.want, got, err)
		}
	}
}

func TestRootScriptDeveloper(t *testing.T) {
	const path = "/var/lib/outpost/scripts/demo/prepare"
	const body = "#!/bin/sh\nexit 0\n"
	setup := outpost.Script{Kind: "setup", As: "root", Name: "prepare", Summary: "Prepare a fixture",
		Body: body, Check: body, Timeout: time.Second}
	demo := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "demo", Resources: []outpost.Resource{
			setup,
			outpost.OwnedFile("/etc/demo.conf", "ok", 0644, []string{"/usr/bin/true"}),
		}}
	}
	host := testsupport.Workbench()
	host.Env["OUTPOST_DEVELOPER"] = "caller"
	host.Script(outpost.Result{Code: 1}, path+".check")
	host.OnExecute = func(argv []string) (outpost.Result, error) {
		if slices.Equal(argv, []string{path}) {
			host.Script(outpost.Result{}, path+".check")
		}
		return outpost.Result{}, nil
	}
	run := func(want int, args ...string) string {
		t.Helper()
		host.Calls = nil
		var out, diag bytes.Buffer
		if code := testsupport.Run(args, host, nil, &out, &diag, demo); code != want {
			t.Fatalf("%v exited %d, want %d\n%s%s", args, code, want, &out, &diag)
		}
		if calls := host.Mutations(); len(calls) != 0 && (args[0] != "apply" || want != 0) {
			t.Fatal(args, calls)
		}
		return out.String()
	}

	run(0, "apply", "--yes")
	type call struct{ method, path, developer string }
	var calls []call
	var log string
	for _, c := range host.Calls {
		switch c.Method {
		case "NewLog":
			log = host.Nodes[c.Args[0]].Data
		case "ObserveScript", "Execute":
			if len(c.Args) != 1 {
				t.Fatal(c)
			}
			calls = append(calls, call{c.Method, c.Args[0], c.ScriptDeveloper})
		}
	}
	want := []call{
		{"ObserveScript", path + ".check", "dev"},
		{"Execute", path, "dev"},
		{"ObserveScript", path + ".check", "dev"},
		{"Execute", "/usr/bin/true", ""},
	}
	if !slices.Equal(calls, want) {
		t.Fatalf("calls %v, want %v", calls, want)
	}
	if !strings.Contains(log, `["`+path+`"]`) || !strings.Contains(log, `["`+path+`.check"]`) ||
		strings.Contains(log, "OUTPOST_DEVELOPER") {
		t.Fatal(log)
	}

	host.UID = 1000
	run(1, "apply", "--yes")
	for _, command := range []string{"plan", "status"} {
		if report := run(0, command); !strings.Contains(report, "check=unavailable") {
			t.Fatal(report)
		}
		for _, c := range host.Calls {
			if c.Method == "ObserveScript" {
				t.Fatal("root check ran as developer", c)
			}
		}
	}

	// The same compiled check can run before apply creates the new account.
	host.UID = 0
	const config = "schema_version=1\nmachine.developer='dev2'\nmachine.create_developer=true\n"
	host.File("/etc/outpost/config.toml", config, 0, 0644)
	for _, command := range []string{"plan", "status"} {
		report := run(0, command)
		var name string
		for _, c := range host.Calls {
			if c.Method == "ObserveScript" {
				name = c.ScriptDeveloper
			}
		}
		if name != "dev2" || !strings.Contains(report, "check=healthy") {
			t.Fatal(name, report)
		}
	}
}

func TestDeveloperScriptEnvironment(t *testing.T) {
	const path = "/var/lib/outpost/scripts/demo/report"
	op := outpost.DeveloperOperation("report", "Report state", time.Second, "#!/bin/sh\nexit 0\n")
	demo := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "demo", Resources: []outpost.Resource{op}}
	}
	host := testsupport.Workbench()
	host.File(path, op.Body, 0, 0755)
	host.Script(outpost.Result{}, path)
	var out, diag bytes.Buffer
	if code := testsupport.Run([]string{"run", "demo/report"}, host, nil, &out, &diag, demo); code != 0 {
		t.Fatal(code, diag.String())
	}
	want := []string{"/usr/sbin/runuser", "-u", "dev", "--", "/usr/bin/gnuenv", "-i", "-C", "/home/dev",
		"PATH=/home/dev/.local/bin:/home/dev/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin",
		"LANG=C.UTF-8", "LC_ALL=C.UTF-8", "HOME=/home/dev", "USER=dev", "XDG_RUNTIME_DIR=/run/user/1000", path}
	for _, c := range host.Calls {
		if c.Method == "DevExecute" {
			if !slices.Equal(c.Args, want) || c.ScriptDeveloper != "" {
				t.Fatal(c)
			}
			return
		}
	}
	t.Fatal("developer script did not run")
}

//go:embed go.mod
var files embed.FS

func TestEmbeddedText(t *testing.T) {
	text := outpost.EmbeddedText(files)
	if got := text("go.mod"); !strings.HasPrefix(got, "module github.com/starbayhq/outpost\n") {
		t.Fatalf("unexpected embedded text %q", got)
	}
	if allocs := testing.AllocsPerRun(10, func() { text("go.mod") }); allocs != 0 {
		t.Fatalf("reading the same embedded file again allocated %v times", allocs)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("missing script did not fail at declaration")
		}
	}()
	text("missing")
}

func TestNeedsRoot(t *testing.T) {
	host := testsupport.Ubuntu()
	const path = "/etc/webapp.conf"
	host.File(path, "old", 0, 0600)
	file := outpost.Unless(outpost.OwnedFile(path, "new", 0600), outpost.NeedsRoot)
	host.UID = 1000
	host.Calls = nil
	pending, msg, err := file.Inspect(host)
	if pending || err != nil || !strings.Contains(msg, "Check as root") ||
		len(host.Calls) != 1 || host.Calls[0].Method != "Euid" {
		t.Fatalf("developer inspection = %v %q %v, calls %v", pending, msg, err, host.Calls)
	}
	host.UID = 0
	if pending, msg, err := file.Inspect(host); !pending || err != nil || !strings.Contains(msg, "Replace") {
		t.Fatalf("root inspection = %v %q %v", pending, msg, err)
	}
	if calls := host.Mutations(); len(calls) != 0 {
		t.Fatalf("inspection mutated host: %v", calls)
	}
}

func TestDockerConflictGuard(t *testing.T) {
	host := testsupport.Workbench()
	host.VendorHost()
	file := outpost.Unless(outpost.RootFile("/etc/demo.conf", "demo"), outpost.DockerConflict)
	if pending, msg, err := file.Inspect(host); !pending || err != nil {
		t.Fatalf("clean host: %v %q %v", pending, msg, err)
	}

	const socket = "/etc/systemd/system/docker.socket"
	host.Link(socket, "/lib/systemd/system/docker.socket")
	if pending, msg, err := file.Inspect(host); pending || msg != "This host has its own Docker. Leaving Docker alone." || err != nil {
		t.Fatalf("foreign socket: %v %q %v", pending, msg, err)
	}

	host.Link(socket, "/dev/null")
	host.Errors["Lstat /etc/apt/sources.list.d/outpost-docker.sources"] = fs.ErrPermission
	if pending, msg, err := file.Inspect(host); pending || msg != "" || err != fs.ErrPermission {
		t.Fatalf("source inspection failed: %v %q %v", pending, msg, err)
	}
	if calls := host.Mutations(); len(calls) != 0 {
		t.Fatalf("inspection mutated host: %v", calls)
	}
}
