package githubapp

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

var example = Options{
	Slug: "example-app", Owner: "dev", Repository: "example-private",
	PublicOrigin: "example/project", Checkout: "projects/project",
}

const (
	scripts = "/var/lib/outpost/scripts/github-app/"
	probe   = scripts + "checkout.check"
)

func host() *testsupport.Fake {
	f := testsupport.Workbench()
	f.Package("python3", "1")
	f.Package("openssl", "1")
	f.Package("gnu-coreutils", "1")
	return f
}

func run(t *testing.T, f *testsupport.Fake, want int, args ...string) string {
	t.Helper()
	f.Calls = nil
	var out, diag bytes.Buffer
	code := testsupport.Run(args, f, nil, &out, &diag, example.Component)
	if code != want {
		t.Fatalf("%v exit %d, want %d\n%s\n%s", args, code, want, out.String(), diag.String())
	}
	if args[0] != "apply" && (args[0] != "run" || slices.Contains(args, "--help")) && len(f.Mutations()) != 0 {
		t.Fatal(f.Mutations())
	}
	result := out.String() + diag.String()
	if strings.Contains(result, "fixture-private-data") {
		t.Fatal("credential in output")
	}
	return result
}

func TestBuildOptions(t *testing.T) {
	for _, change := range []func(*Options, string){
		func(o *Options, value string) { o.Slug = value },
		func(o *Options, value string) { o.Owner = value },
		func(o *Options, value string) { o.Repository = value },
		func(o *Options, value string) { o.PublicOrigin = "example/" + value },
		func(o *Options, value string) { o.PublicOrigin = value + "/project" },
		func(o *Options, value string) { o.Checkout = "projects/" + value },
	} {
		for _, value := range []string{"", "..", ".", "/path", "a/b", "'\\", "a b", "-x", "a\n", "a@b", strings.Repeat("a", 101)} {
			o := example
			change(&o, value)
			f := testsupport.New()
			var out bytes.Buffer
			if testsupport.Run([]string{"version"}, f, nil, &out, &out, o.Component) != 2 || len(f.Calls) != 0 {
				t.Fatalf("accepted invalid options %#v", o)
			}
		}
	}
	for _, value := range []string{"dev/EXAMPLE-private", "https://github.com/dev/project", "dev/project.git", "dev/project.GIT", "dev/proj..ect", "project"} {
		o := example
		o.PublicOrigin = value
		if o.valid() {
			t.Error(value)
		}
	}
	for _, value := range []string{"project", ".config/project", "/projects/project", "projects/../tmp", "projects/.git", "projects/project.git"} {
		o := example
		o.Checkout = value
		if o.valid() {
			t.Error(value)
		}
	}
}

func TestCatalog(t *testing.T) {
	c := example.Component(outpost.Config{})
	other := example.Component(outpost.Config{Developer: "dev-alt", DockerRootless: true})
	if c.Name != "github-app" || !slices.Equal(c.Requires, []string{"workbench"}) || len(c.Resources) != 5 {
		t.Fatal(c.Name, c.Requires, len(c.Resources))
	}
	for i, id := range []string{"apt-packages", "file:" + helper, "install-key", "verify", "checkout"} {
		if c.Resources[i].ID() != id || other.Resources[i].ID() != id {
			t.Fatal("unstable catalog", id)
		}
	}
	for _, i := range []int{2, 3} {
		s := c.Resources[i].(outpost.Script)
		if s != other.Resources[i].(outpost.Script) || s.Kind != "operation" || s.Check != "" {
			t.Fatal("configuration-dependent operation", s.ID())
		}
	}
	for _, id := range []string{"install-key", "verify"} {
		description := run(t, testsupport.New(), 0, "operations", "github-app/"+id)
		if strings.Contains(description, "unknown") || strings.Contains(description, "SECRET =") ||
			(strings.Contains(description, "Stdin: none") != (id == "verify")) {
			t.Fatal("missing or unsafe operation guidance", id)
		}
	}
	if !strings.Contains(c.Resources[2].(outpost.Script).Body, outpost.SecretPath("github-app-key")) {
		t.Fatal("wrong secret slot")
	}
	f := testsupport.New()
	run(t, f, 0, "version")
	out := run(t, f, 0, "run", "--help")
	if len(f.Calls) != 0 || !strings.Contains(out, "github-app/install-key (root,") || !strings.Contains(out, "github-app/verify (developer,") || strings.Contains(out, "github-app/checkout") {
		t.Fatal(out, f.Calls)
	}
	run(t, f, 2, "run", "github-app/checkout")
	// Binding plan with a nonempty developer checks both declarations of the guarded setup.
	run(t, host(), 10, "plan", "--exit-code")
}

func TestWaitForInstallAndExplicitOperations(t *testing.T) {
	f := host()
	const home = "/srv/dev-alt"
	f.Account("dev-alt", 1234, home, "/bin/bash")
	f.File("/etc/outpost/config.toml", "schema_version = 1\n[machine]\ndeveloper = \"dev-alt\"\n", 0, 0644)
	slot := outpost.SecretPath("github-app-key")
	key := filepath.Join(home, credential)
	f.File(slot, "fixture-private-data", 0, 0600)
	var actions []string
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		if !slices.Equal(argv, []string{scripts + "install-key"}) {
			t.Fatal(argv)
		}
		actions = append(actions, "install-key")
		f.Dir(filepath.Dir(key), 1234, 0700)
		f.File(key, "fixture-private-data", 1234, 0600)
		return outpost.Result{}, nil
	}
	f.OnDevExecute = func(u outpost.User, argv []string) (outpost.Result, error) {
		if u != f.Accounts["dev-alt"] || len(argv) != 1 || !slices.Contains([]string{scripts + "checkout", scripts + "verify"}, argv[0]) {
			t.Fatal(u, argv)
		}
		actions = append(actions, filepath.Base(argv[0]))
		if argv[0] == scripts+"checkout" {
			f.Script(outpost.Result{}, probe)
		}
		return outpost.Result{}, nil
	}
	run(t, f, 0, "apply", "--yes")
	if len(actions) != 0 || f.Nodes[scripts+"checkout"] != nil || f.Nodes[helper] == nil || f.Nodes[helper].Mode != 0755 {
		t.Fatal("checkout must wait, helper must install", actions)
	}
	for _, cmd := range []string{"plan", "status"} {
		out := run(t, f, 0, cmd, "--compact", "--exit-code")
		if !strings.Contains(out, "waiting  github-app/checkout") || !strings.Contains(out, "github-app/install-key") {
			t.Fatal(out)
		}
	}
	run(t, f, 0, "run", "github-app/install-key")
	found := false
	for _, c := range f.Calls {
		if c.Method == "Execute" && c.ScriptDeveloper == "dev-alt" {
			found = true
		}
	}
	if !found {
		t.Fatal("missing configured developer on root operation")
	}
	f.Script(outpost.Result{Code: 1}, probe)
	run(t, f, 10, "plan", "--exit-code")
	run(t, f, 0, "apply", "--yes")
	run(t, f, 0, "apply", "--yes")
	run(t, f, 0, "run", "github-app/verify")
	if !slices.Equal(actions, []string{"install-key", "checkout", "verify"}) {
		t.Fatal(actions)
	}
	check := f.Nodes[probe].Data
	if strings.Contains(check, "HTTPSConnection") || strings.Contains(check, "def access(") || strings.Contains(check, "def checkout(") {
		t.Fatal("probe contains action code")
	}
	for _, uid := range []int{0, 1234} {
		f.UID = uid
		for _, cmd := range []string{"plan", "status"} {
			out := run(t, f, 0, cmd, "--exit-code")
			if !strings.Contains(out, "check=healthy") {
				t.Fatal(out)
			}
			observed := 0
			for _, c := range f.Calls {
				if c.Method == "ObserveScript" {
					observed++
				}
				if c.Method == "ReadFile" && (slices.Contains(c.Args, slot) || slices.Contains(c.Args, key)) ||
					c.Method == "DevQuery" && slices.Contains(c.Args, "cat") && slices.Contains(c.Args, key) ||
					c.Method == "ObserveScript" && (c.Args[len(c.Args)-1] != probe || !slices.Contains(c.Args, "USER=dev-alt")) {
					t.Fatal("unexpected inspection", c)
				}
			}
			if observed != 1 {
				t.Fatalf("%s as uid %d observed %d probes, want one", cmd, uid, observed)
			}
		}
	}
	f.Script(outpost.Result{Code: 2}, probe)
	run(t, f, 1, "status")
}

func TestCredentialReadiness(t *testing.T) {
	f := host()
	if wait, err := ready(f, "dev-alt"); wait == "" || err != nil {
		t.Fatal(wait, err)
	}
	f.Errors["LookupUser dev-alt"] = errors.New("unavailable")
	if _, err := ready(f, "dev-alt"); err == nil {
		t.Fatal("ignored failed lookup")
	}
	key := "/home/dev/" + credential
	dir := filepath.Dir(key)
	for _, path := range []string{"/home/dev", dir, key} {
		f = host()
		f.Dir(dir, 1000, 0700)
		f.Link(path, "/elsewhere")
		if _, err := ready(f, "dev"); err == nil {
			t.Fatal("followed link", path)
		}
	}
	f = host()
	f.Dir(dir, 1000, 0700)
	if wait, err := ready(f, "dev"); wait == "" || err != nil {
		t.Fatal("safe empty directory must wait", wait, err)
	}
	f.File(key, "fixture", 1000, 0600)
	f.Calls = nil
	if wait, err := ready(f, "dev"); err != nil || wait != "" {
		t.Fatal(wait, err)
	}
	var queries int
	for _, call := range f.Calls {
		if call.Method == "DevQuery" {
			queries++
		}
	}
	if queries != 8 { // Three link checks, two existence checks and three access checks.
		t.Fatal(f.Calls)
	}
	f.Errors["DevQuery dev"] = errors.New("inspection failed")
	if _, err := ready(f, "dev"); err == nil {
		t.Fatal("ignored failed developer query")
	}
	for _, change := range []func(*testsupport.Fake){
		func(f *testsupport.Fake) { f.File(dir, "occupied", 1000, 0600) },
		func(f *testsupport.Fake) { f.Dir(dir, 1000, 0600) },
		func(f *testsupport.Fake) { f.Dir(dir, 0, 0700) },
		func(f *testsupport.Fake) { f.Dir(key, 1000, 0700) },
		func(f *testsupport.Fake) { f.File(key, "", 1000, 0600) },
		func(f *testsupport.Fake) { f.File(key, "fixture-private-data", 0, 0600) },
		func(f *testsupport.Fake) { f.File(key, "fixture-private-data", 1000, 0200) },
	} {
		f := host()
		f.Dir(dir, 1000, 0700)
		change(f)
		for _, command := range []string{"plan", "status"} {
			out := run(t, f, 1, command, "--compact", "--exit-code")
			if !strings.Contains(out, "GitHub App credential path") || strings.Contains(out, "waiting  github-app/checkout") {
				t.Fatal(out)
			}
		}
	}
}
