package personal_test

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/personal/components/workspace"
	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/extensions/aptupdate"
	"github.com/starbayhq/outpost/extensions/browser"
	"github.com/starbayhq/outpost/extensions/githubapp"
	"github.com/starbayhq/outpost/extensions/gitupdate"
	"github.com/starbayhq/outpost/extensions/misepin"
	"github.com/starbayhq/outpost/extensions/systemd"
	"github.com/starbayhq/outpost/extensions/usermanager"
	"github.com/starbayhq/outpost/testsupport"
)

const operation = "workspace/space"

//go:embed config.toml
var config []byte

func TestLocalConfig(t *testing.T) {
	if _, err := outpost.ValidateConfig(config, workspace.Component); err != nil {
		t.Errorf("dev config.toml: %v", err)
	}
	if _, err := outpost.ValidateConfig(config, workspace.Component, usermanager.Component); err != nil {
		t.Errorf("server config.toml: %v", err)
	}
}

func TestServerClaim(t *testing.T) {
	f := testsupport.Workbench()
	id := strings.Repeat("1", 32)
	f.File("/etc/machine-id", id+"\n", 0, 0444)
	for _, name := range []string{"", "dev"} {
		if name != "" {
			f.ClaimMachine(name, id)
		}
		for _, args := range [][]string{{"status", "--json"}, {"apply", "--yes"}} {
			var out, diag bytes.Buffer
			code := testsupport.RunForMachine("server", args, f, nil, &out, &diag, workspace.Component, usermanager.Component)
			if code != 1 || out.Len() != 0 || diag.Len() == 0 || len(f.Mutations()) != 0 ||
				strings.Contains(diag.String(), id) {
				t.Fatalf("%v with claim %q: exit %d, writes %v", args, name, code, f.Mutations())
			}
		}
	}
}

func TestInspectMachines(t *testing.T) {
	for _, name := range []string{"dev", "server"} {
		t.Run(name, func(t *testing.T) {
			f := testsupport.Workbench()
			if name == "server" {
				f.ClaimMachine(name, strings.Repeat("1", 32))
			}
			f.File("/etc/passwd", "dev:x:1000:1000::/home/dev:/bin/bash\n", 0, 0644)
			f.UID = f.Accounts["dev"].UID
			for _, cmd := range []string{"operations", "plan", "status"} {
				args, want := []string{cmd, "--json"}, 0
				if cmd != "operations" {
					args, want = append(args, "--exit-code"), 10
				}
				var report struct {
					Complete   bool
					Extras     []string `json:"extra_components"`
					Operations []struct {
						ID, As, Effect string
						RecordsAttempt bool `json:"records_attempt"`
						RequiresRoot   bool `json:"requires_root"`
					}
					Resources []struct{ ID, State string }
				}
				out := runMachine(t, f, name, want, args...)
				if json.Unmarshal([]byte(out), &report) != nil || !report.Complete ||
					slices.Contains(report.Extras, "user-manager") != (name == "server") {
					t.Fatal(out)
				}
				if cmd == "operations" {
					if len(report.Operations) != 1 {
						t.Fatal(out)
					}
					op := report.Operations[0]
					if op.ID != operation || op.As != "developer" || op.Effect != "read-only" || !op.RequiresRoot || !op.RecordsAttempt {
						t.Fatal(op)
					}
					continue
				}
				pending := map[string]bool{}
				for _, row := range report.Resources {
					pending[row.ID] = row.State == "pending"
				}
				if !pending[operation] || !pending["workspace/dev-dir:projects/scratch"] ||
					pending["user-manager/enable"] != (name == "server") {
					t.Fatal(pending)
				}
			}
		})
	}
}

func runMachine(t *testing.T, f *testsupport.Fake, name string, want int, args ...string) string {
	t.Helper()
	f.Calls = nil
	var out bytes.Buffer
	var got int
	if name == "server" {
		got = testsupport.RunForMachine(name, args, f, nil, &out, &out, workspace.Component, usermanager.Component)
	} else {
		got = testsupport.Run(args, f, nil, &out, &out, workspace.Component)
	}
	if got != want {
		t.Fatalf("%v exit %d, want %d\n%s", args, got, want, &out)
	}
	if args[0] != "apply" && args[0] != "run" && len(f.Mutations()) > 0 {
		t.Fatalf("%v wrote to host: %v", args, f.Mutations())
	}
	return out.String()
}

func applyReviewed(t *testing.T, f *testsupport.Fake, name string) {
	t.Helper()
	var plan struct {
		Complete bool
		ID       string `json:"plan_id"`
	}
	out := runMachine(t, f, name, 10, "plan", "--exit-code", "--json")
	if json.Unmarshal([]byte(out), &plan) != nil || !plan.Complete || len(plan.ID) != 64 {
		t.Fatal(out)
	}
	runMachine(t, f, name, 0, "apply", "--yes", "--expect-plan", plan.ID)
}

//go:embed coding-box.toml
var codingBox string

func TestCodingBox(t *testing.T) {
	for _, name := range []string{"dev", "server"} {
		t.Run(name, func(t *testing.T) { checkCodingBox(t, name) })
	}
}

func checkCodingBox(t *testing.T, name string) {
	f := testsupport.FreshCloud()
	if name == "server" {
		f.ClaimMachine(name, strings.Repeat("1", 32))
		// The fake runs no shell. Let the user-manager probe pass only after setup.
		const enable = "/var/lib/outpost/scripts/user-manager/enable"
		f.Script(outpost.Result{Code: 1}, enable+".check")
		install := f.OnExecute
		f.OnExecute = func(argv []string) (outpost.Result, error) {
			if slices.Equal(argv, []string{enable}) {
				f.Script(outpost.Result{}, enable+".check")
				return outpost.Result{}, nil
			}
			return install(argv)
		}
	}
	f.File("/etc/outpost/config.toml", codingBox, 0, 0644)
	runMachine(t, f, name, 0, "doctor", "--compact")
	plan := runMachine(t, f, name, 10, "plan", "--compact", "--exit-code")
	for _, id := range []string{"account/user-account:dev", "workbench/tool:codex", "workbench/tool:rex",
		"workbench/home:.bashrc", "workbench/home:.codex/AGENTS.md", "workbench/home:.config/mise/config.toml",
		"workspace/dev-dir:projects/scratch", operation} {
		if !strings.Contains(plan, "pending  "+id+"  ") {
			t.Fatalf("missing %s in example plan\n%s", id, plan)
		}
	}
	if strings.Contains(plan, "baseline/") || strings.Contains(plan, "docker/") {
		t.Fatal("coding box changes the host baseline or Docker")
	}
	if strings.Contains(plan, "pending  user-manager/enable  ") != (name == "server") {
		t.Fatal("unexpected user-manager selection")
	}
	if name == "dev" {
		t.Log("Simulated first plan for coding-box.toml on Ubuntu 26.04 amd64\n" + plan)
	} else {
		t.Log("The bound server also plans user-manager/enable.")
	}
	applyReviewed(t, f, name)
	keys := f.Nodes["/home/dev/.ssh/authorized_keys"]
	if keys == nil || keys.UID != f.Accounts["dev"].UID || keys.Mode != 0600 || keys.Data == "" {
		t.Fatal("expected a developer-owned login key file seeded by the simulated apply")
	}
	for _, cmd := range []string{"plan", "status"} {
		out := runMachine(t, f, name, 0, cmd, "--compact", "--exit-code")
		if out != "Nothing to change.\n" {
			t.Fatalf("%s still has work after simulated apply\n%s", cmd, out)
		}
		t.Logf("After simulated apply, %s returned 0. %s", cmd, out)
	}
	if name == "server" {
		f.UID = f.Accounts["dev"].UID
		runMachine(t, f, name, 0, "plan", "--exit-code")
		out := runMachine(t, f, name, 10, "status", "--compact", "--exit-code")
		if !strings.Contains(out, "attention  user-manager/enable") || !strings.Contains(out, "check=unavailable") {
			t.Fatal(out)
		}
		t.Log("As dev, plan is clean. Status needs root to check the user manager.")
	}
}

func TestOperationHistory(t *testing.T) {
	f := testsupport.Workbench()
	applyReviewed(t, f, "dev")
	if files := testsupport.InstalledFiles(f); len(files) != 1 || !strings.HasPrefix(files[0], "/var/lib/outpost/scripts/"+operation+" 0:0 0755 ") {
		t.Fatal(files)
	}
	if out := runMachine(t, f, "dev", 0, "status", "--exit-code"); !strings.Contains(out, "last=never") {
		t.Fatal(out)
	}
	f.Script(outpost.Result{Code: 1}, "/var/lib/outpost/scripts/"+operation)
	runMachine(t, f, "dev", 1, "run", operation)
	f.UID = f.Accounts["dev"].UID
	runMachine(t, f, "dev", 0, "plan", "--exit-code")
	if out := runMachine(t, f, "dev", 10, "status", operation, "--exit-code"); !strings.Contains(out, "attention  "+operation+"  history only") || !strings.Contains(out, "exit=1") {
		t.Fatal(out)
	}
}

func TestAgentChecks(t *testing.T) {
	checks := func(outpost.Config) outpost.Component {
		return outpost.Component{
			Name: "checks", Requires: []string{"user-manager"},
			Resources: append(browser.Resources(), usermanager.Jobs()),
		}
	}
	if _, err := outpost.ValidateConfig(config, usermanager.Component, checks); err != nil {
		t.Fatal(err)
	}
	if _, err := outpost.ValidateConfig(config, checks); err == nil {
		t.Fatal("missing user manager")
	}
}

func TestOptionalExtensions(t *testing.T) {
	app := gitupdate.Checkout{Dir: "app", Origin: "https://example.com/dev/app.git"}
	op := gitupdate.Operation([]gitupdate.Checkout{app}, "projects/active")
	if op.As != "developer" || !strings.Contains(op.Body, "app "+app.Origin+" projects/active\n") {
		t.Fatal("unexpected checkout declaration")
	}
	check := func(valid bool, scripts ...outpost.Resource) {
		t.Helper()
		_, err := outpost.ValidateConfig(config, func(outpost.Config) outpost.Component {
			return outpost.Component{Name: "optional", Resources: scripts}
		})
		if (err == nil) != valid {
			t.Fatalf("want valid=%t, got %v", valid, err)
		}
	}
	work := gitupdate.Checkout{Dir: "work/app", Origin: app.Origin}
	if op := gitupdate.Operation([]gitupdate.Checkout{app, work}); !strings.Contains(op.Body, "\napp "+app.Origin+"\nwork/app "+app.Origin+"\n") {
		t.Fatal("unexpected checkout folders")
	}
	check(true, op, aptupdate.Operation(), misepin.Go("1.2.3"), misepin.Lazygit("1.2.3"), misepin.UpdateLazygit(),
		systemd.Service("app", 8080), systemd.Backup("archive", 24*time.Hour))
	check(false, misepin.Go("latest"))
	check(false, systemd.Service("../app", 0))
	for _, list := range [][]gitupdate.Checkout{{app, app}, {app, {Dir: "projects/app", Origin: app.Origin}},
		{{Dir: "../app", Origin: app.Origin}}, {{Dir: "/app", Origin: app.Origin}}, {{Dir: "work/../app", Origin: app.Origin}}, {{Dir: "work/team/app", Origin: app.Origin}},
		{{Dir: "app", Origin: app.Origin + "\nother"}}} {
		check(false, gitupdate.Operation(list))
	}
}

// TestOptionalGitHubApp adds the extension only to this fake development machine.
func TestOptionalGitHubApp(t *testing.T) {
	app := githubapp.Options{
		Slug: "example-app", Owner: "dev", Repository: "example-private",
		PublicOrigin: "example/project", Checkout: "projects/project",
	}
	f := testsupport.Workbench()
	for _, pkg := range []string{"python3", "openssl", "gnu-coreutils"} {
		f.Package(pkg, "1")
	}
	var out bytes.Buffer
	if code := testsupport.Run([]string{"apply", "--yes"}, f, nil, &out, &out, workspace.Component, app.Component); code != 0 {
		t.Fatal(code, &out)
	}
	check := func(command, state string, want int) {
		t.Helper()
		f.Calls = nil
		out.Reset()
		args := []string{command, "--json", "--exit-code"}
		code := testsupport.Run(args, f, nil, &out, &out, workspace.Component, app.Component)
		var report struct {
			Complete  bool
			Resources []struct {
				ID, State string
				Waiting   bool
			}
		}
		if code != want || len(f.Mutations()) > 0 || json.Unmarshal(out.Bytes(), &report) != nil || !report.Complete {
			t.Fatalf("%v exit %d, writes %v\n%s", args, code, f.Mutations(), &out)
		}
		for _, row := range report.Resources {
			if row.ID == "github-app/checkout" && row.State == state && row.Waiting == (state == "waiting") {
				return
			}
		}
		t.Fatalf("expected checkout %s in %s", state, &out)
	}
	check("plan", "waiting", 0)
	check("status", "waiting", 0)
	// Only simulate the metadata that the guard checks. Never request a real key.
	f.Dir("/home/dev/.outpost-github-app", 1000, 0700)
	f.File("/home/dev/.outpost-github-app/credential", "fixture", 1000, 0600)
	check("plan", "pending", 10)
}
