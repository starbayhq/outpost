package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestAgentBuild(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) { exercise(t, arch) })
	}
}

func exercise(t *testing.T, arch string) {
	const dir = "/var/lib/outpost/scripts/"
	f := testsupport.FreshCloud()
	extra := components(arch)
	f.Script(outpost.Result{Out: arch + "\n"}, "dpkg", "--print-architecture")
	experimental := false
	run := func(want int, args ...string) string {
		t.Helper()
		f.Calls = nil
		var out strings.Builder
		if experimental {
			args = append(args, "--allow-experimental-platform")
		}
		code := testsupport.Run(args, f, nil, &out, &out, extra...)
		if code != want || args[0] != "apply" && len(f.Mutations()) != 0 {
			t.Fatalf("%v exited %d, mutations %d\n%s", args, code, len(f.Mutations()), &out)
		}
		return out.String()
	}
	var version struct {
		Extras []string `json:"extra_components"`
	}
	expected := []string{"user-manager", "agents"}
	probes := []string{"user-manager/enable"}
	if arch == "amd64" {
		expected = append(expected, "t3code")
		probes = append(probes, "t3code/cli", "t3code/service")
		f.Script(outpost.Result{}, dir+"t3code/update.check")
	}
	if err := json.Unmarshal([]byte(run(0, "version", "--json")), &version); err != nil || !slices.Equal(version.Extras, expected) {
		t.Fatalf("components %v, error %v", version.Extras, err)
	}
	starter := run(0, "init", "--print", "--developer", "dev")
	if cfg, err := outpost.ValidateConfig([]byte(starter), extra...); err != nil || cfg.Developer != "dev" || !cfg.CreateDeveloper {
		t.Fatalf("starter rejected: %v", err)
	}
	// Mirror examples/personal/coding-box.toml for the reduced plan.
	const config = "schema_version = 1\n[machine]\ndeveloper = \"dev\"\ncreate_developer = true\n[shell]\npath_block = true\n[agents]\ncodex = true\n"
	f.File("/etc/outpost/config.toml", config, 0, 0644)
	if arch == "arm64" {
		if !strings.Contains(run(3, "plan"), "--allow-experimental-platform") {
			t.Fatal("missing experimental architecture warning")
		}
		experimental = true
	}
	if _, err := outpost.ValidateConfig([]byte(config), agents); err == nil {
		t.Fatal("missing user manager accepted")
	}
	for _, pkg := range strings.Fields("iproute2 python3-gi gir1.2-webkit-6.0 xvfb fonts-dejavu-core fonts-liberation tigervnc-standalone-server xauth openbox scrot xdotool") {
		f.Package(pkg, "")
	}
	for _, id := range probes {
		f.Script(outpost.Result{Code: 1}, dir+id+".check")
	}
	install := f.OnExecute
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		if argv[0] == dir+"user-manager/enable" {
			f.Script(outpost.Result{}, argv[0]+".check")
			return outpost.Result{}, nil
		}
		return install(argv)
	}
	f.OnDevExecute = func(user outpost.User, argv []string) (outpost.Result, error) {
		if user != f.Accounts["dev"] || len(argv) != 1 || arch != "amd64" || !strings.HasPrefix(argv[0], dir+"t3code/") {
			t.Fatal("unexpected developer script", user, argv)
		}
		f.Script(outpost.Result{}, argv[0]+".check")
		return outpost.Result{}, nil
	}
	var plan struct {
		ID        string `json:"plan_id"`
		Resources []struct{ ID string }
	}
	raw := run(10, "plan", "--exit-code", "--json")
	if json.Unmarshal([]byte(raw), &plan) != nil || len(plan.ID) != 64 {
		t.Fatal(raw)
	}
	var ids []string
	for _, row := range plan.Resources {
		ids = append(ids, row.ID)
		if strings.HasPrefix(row.ID, "baseline/") || strings.HasPrefix(row.ID, "docker/") {
			t.Fatalf("unexpected baseline change %s", row.ID)
		}
	}
	for _, id := range []string{"workbench/tool:codex", "user-manager/enable", "agents/apt-packages"} {
		if !slices.Contains(ids, id) {
			t.Fatalf("missing %s", id)
		}
	}
	if slices.Contains(ids, "t3code/service") != (arch == "amd64") {
		t.Fatal("unexpected service selection")
	}
	tools := []string{"browser", "checkpoint", "desktop", "job", "workspace"}
	// A developer must be able to discover usable helpers without trying
	// an executable just because it exists on PATH.
	checkHelpers := func(code int, state, preserved string) {
		t.Helper()
		var report struct {
			Schema    int
			Command   string
			Selector  string
			Complete  bool
			ExitCode  int `json:"exit_code"`
			Resources []struct {
				ID, State                   string
				Preserved, Skipped, Waiting bool
			}
		}
		raw := run(code, "status", "agents", "--exit-code", "--json")
		if json.Unmarshal([]byte(raw), &report) != nil || report.Schema != 1 || report.Command != "status" ||
			report.Selector != "agents" || !report.Complete || report.ExitCode != code {
			t.Fatal(raw)
		}
		var found []string
		for _, row := range report.Resources {
			if tool, ok := strings.CutPrefix(row.ID, "agents/file:/usr/local/bin/outpost-"); ok {
				if row.State != state || row.Preserved != (tool == preserved) || row.Skipped || row.Waiting {
					t.Fatalf("unexpected status for %s: %+v", tool, row)
				}
				found = append(found, tool)
			}
		}
		slices.Sort(found)
		if !slices.Equal(found, tools) {
			t.Fatalf("found helpers %v, want %v", found, tools)
		}
	}
	checkHelpers(10, "pending", "")
	run(0, "apply", "--yes", "--expect-plan", plan.ID)
	for _, tool := range tools {
		path := "/usr/local/bin/outpost-" + tool
		n := f.Nodes[path]
		if !slices.Contains(ids, "agents/file:"+path) || n == nil || n.Mode != 0755 || !n.RootOwnedFile() || !strings.HasPrefix(n.Data, "#!/usr/bin/python3 -I") {
			t.Fatal("missing or incorrect helper", path)
		}
	}
	unit := f.Nodes["/home/dev/.config/systemd/user/outpost-t3code.service"]
	if arch == "amd64" && (unit == nil || unit.UID != f.Accounts["dev"].UID ||
		!strings.Contains(unit.Data, "serve --host 127.0.0.1 --port 3773")) || arch != "amd64" && unit != nil {
		t.Fatal("unexpected T3 Code unit")
	}
	run(0, "plan", "--exit-code")
	run(0, "status", "--exit-code")
	run(0, "apply", "--yes")
	run(0, "plan", "--exit-code")
	f.UID = f.Accounts["dev"].UID
	checkHelpers(0, "present", "")
	f.File("/usr/local/bin/outpost-job", "foreign file", f.UID, 0755)
	checkHelpers(0, "present", "job")
}
