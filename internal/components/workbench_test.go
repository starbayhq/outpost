package components

import (
	"bytes"
	"context"
	"crypto/sha1"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestWorkbenchPlansAndApplies(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		for _, enabled := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/optional=%t", arch, enabled), func(t *testing.T) {
				f := systemtest.Workbench()
				f.Script(system.Result{Out: arch + "\n"}, "dpkg", "--print-architecture")
				c := workbench(config.Config{Developer: "dev", Codex: enabled, PathBlock: enabled})
				plans := make(map[string]string)
				for _, r := range c.Resources {
					missing, plan, err := r.Inspect(system.NewReadOnly(f))
					if err != nil || !missing {
						t.Fatalf("fresh plan for %s: missing=%t, %q, %v", r.ID(), missing, plan, err)
					}
					plans[r.ID()] = plan
				}
				if len(f.Mutations()) != 0 {
					t.Fatal("inspection attempted mutations")
				}
				applyWorkbench(t, f, c)
				for _, r := range c.Resources {
					if missing, message, err := r.Inspect(system.NewReadOnly(f)); err != nil || missing {
						t.Fatalf("installed plan for %s: missing=%t, %q, %v", r.ID(), missing, message, err)
					}
				}
				for _, call := range f.Mutations() {
					switch call.Method {
					case "DevRun":
						if !slices.Contains([]string{"mkdir", "dd"}, call.Args[0]) {
							t.Errorf("unexpected developer action %v", call)
						}
					case "InstallTool":
						// System owns data-only publication.
					default:
						t.Errorf("unexpected mutation %v", call)
					}
				}
				for _, name := range []string{"projects", ".local/bin", ".config", ".config/mise", ".config/nvim"} {
					n := f.Nodes["/home/dev/"+name]
					if n == nil || n.UID != 1000 || !n.Mode.IsDir() {
						t.Fatalf("expected developer-owned directory ~/%s", name)
					}
				}
				if file := f.Nodes["/home/dev/.config/mise/config.toml"]; file == nil || file.Data != "[tools]\nnode = \"26.15.0\"\n" || file.UID != 1000 {
					t.Fatal("Node pin missing or owned by the wrong user")
				}
				const wantCodex = "Create a commit, push or tag only when the owner explicitly asks. Follow the repository's own commit convention; where it has none, use a lowercase type, an optional scope and an imperative subject.\n\n" +
					"For server tasks, prefer the host's Starbay Outpost skill. Use the installed binary for doctor, plan --exit-code, status --exit-code and run --help. Changes and named operations require an explicit request and an authorized session.\n"
				for name, content := range map[string]string{
					"/home/dev/.codex/AGENTS.md": wantCodex,
					bashrc:                       pathBlock,
					"/usr/local/bin/codex":       "",
				} {
					node := f.Nodes[name]
					if (node != nil) != enabled || node != nil && node.Data != content {
						t.Errorf("wrong optional resource state at %s", name)
					}
				}
				for _, tool := range workbenchTools {
					if tool.Name == "codex" && !enabled {
						continue
					}
					asset := tool.AMD64
					if arch == "arm64" {
						asset = tool.ARM64
					}
					for _, field := range []string{arch, tool.Version, asset.URL, asset.SHA256} {
						if !strings.Contains(plans["workbench/tool:"+tool.Name], field) {
							t.Errorf("%s plan omits %q", tool.Name, field)
						}
					}
					for name, member := range asset.Launchers {
						target := "/opt/outpost/" + tool.Name + "-" + tool.Version + "/" + member
						if node := f.Nodes["/usr/local/bin/"+name]; node == nil || node.Target != target {
							t.Errorf("expected %s to link to %s", name, target)
						}
					}
				}
				checkLazyVimStarter(t, f)
				f.Calls = nil
				applyWorkbench(t, f, c)
				if len(f.Mutations()) != 0 {
					t.Fatalf("repeat apply attempted mutations: %v", f.Mutations())
				}
			})
		}
	}
}

func applyWorkbench(t *testing.T, f system.System, c resources.Component) {
	t.Helper()
	for _, r := range c.Resources {
		if err := r.Apply(t.Context(), f); err != nil {
			t.Fatalf("apply %s: %v", r.ID(), err)
		}
	}
}

func TestDeveloperFileDirectChild(t *testing.T) {
	const target = "/home/dev/settings.txt"
	content := "example\n"
	f := systemtest.Workbench()
	f.Errors["DevRun mkdir"] = fs.ErrPermission
	r := DeveloperItem("dev-file:settings.txt", "dev", "settings.txt", &content)
	if pending, _, err := r.Inspect(system.NewReadOnly(f)); err != nil || !pending {
		t.Fatalf("fresh inspection returned pending=%t, err=%v", pending, err)
	}
	if err := r.Apply(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	calls := f.Mutations()
	if len(calls) != 1 || calls[0].Method != "DevRun" || !slices.Equal(calls[0].Args, []string{"dd", "of=" + target, "conv=excl", "status=none"}) {
		t.Fatalf("expected one exclusive developer write, got %v", calls)
	}
	node := f.Nodes[target]
	if node == nil || node.UID != f.Accounts["dev"].UID || node.Data != content {
		t.Fatalf("unexpected file at %s: %+v", target, node)
	}
	f.Calls = nil
	if err := r.Apply(t.Context(), f); err != nil || len(f.Mutations()) != 0 || f.Nodes[target] != node {
		t.Fatalf("repeat apply returned %v with mutations %v", err, f.Mutations())
	}
}

func TestDeveloperItemPathComponentLimit(t *testing.T) {
	f := systemtest.Workbench()
	name := strings.Repeat("é", 127) + "a" // 255 bytes
	valid := DeveloperItem("item", "dev", "missing/"+name, nil)
	if pending, _, err := valid.Inspect(system.ReportFacts(f)); err != nil || !pending {
		t.Fatal("valid path longer than 255 bytes", pending, err)
	}
	for _, path := range []string{name + "b", "missing/parent/" + name + "b/file"} {
		for _, dev := range []string{"dev", "absent"} {
			item := DeveloperItem("item", dev, path, nil)
			f.Calls = nil
			if pending, _, err := item.Inspect(system.ReportFacts(f)); err == nil || pending || !strings.Contains(err.Error(), "255 bytes") {
				t.Fatal("accepted oversized path component", pending, err)
			}
			if err := item.Apply(t.Context(), f); err == nil || len(f.Calls) != 0 {
				t.Fatal("host access for oversized path component", err, f.Calls)
			}
		}
	}
}

func TestWorkbenchOptionalResourcesAreIndependent(t *testing.T) {
	for _, cfg := range []config.Config{
		{Developer: "dev", PathBlock: true},
		{Developer: "dev", Codex: true},
	} {
		ids := map[string]bool{}
		for _, r := range workbench(cfg).Resources {
			ids[r.ID()] = true
		}
		if ids["workbench/home:.bashrc"] != cfg.PathBlock ||
			ids["workbench/tool:codex"] != cfg.Codex ||
			ids["workbench/home:.codex/AGENTS.md"] != cfg.Codex {
			t.Errorf("unexpected optional resources for %+v", cfg)
		}
	}
}

func TestWorkbenchPlansHomeAfterAccountCreation(t *testing.T) {
	f := systemtest.Workbench()
	delete(f.Accounts, "dev")
	for _, r := range workbench(config.Config{Developer: "dev", CreateDeveloper: true, PathBlock: true, Codex: true}).Resources {
		if _, isHome := r.(homeItem); !isHome {
			continue
		}
		missing, plan, err := r.Inspect(system.NewReadOnly(f))
		if err != nil || !missing || !strings.Contains(plan, "after the developer account exists") {
			t.Errorf("%s: missing=%t, %q, %v", r.ID(), missing, plan, err)
		}
		const wantBashrc = "Add the PATH block to ~/.bashrc after the developer account exists. An existing file is rewritten with mode 0600.\n" + pathBlock
		if (r.ID() == "workbench/home:.bashrc") != (plan == wantBashrc) {
			t.Errorf("%s: unexpected PATH wording %q", r.ID(), plan)
		}
	}
	for _, call := range f.Calls {
		if call.Method == "DevQuery" || call.Method == "DevRun" {
			t.Errorf("developer command before account exists: %v", call)
		}
	}
}

func TestWorkbenchDeveloperQueries(t *testing.T) {
	f := systemtest.Workbench()
	cs := []resources.Component{workbench(config.Config{Developer: "dev", Codex: true})}
	var out bytes.Buffer
	w := output.New(f, &out, &out, true)
	if err := engine.Apply(t.Context(), f, cs, w, func([]engine.PendingRow) error { return nil }); err != nil {
		t.Fatal(err, out.String())
	}
	// Six items, each inspected for the plan, the recheck and the write.
	checkHomeQueries(t, f, 96, 0, 18)
	f.Calls = nil
	if pending, err := engine.Inspect(t.Context(), system.ReportFacts(f), cs, w); err != nil || len(pending) != 0 || len(f.Mutations()) != 0 {
		t.Fatal(pending, err, f.Mutations())
	}
	checkHomeQueries(t, f, 12, 6, 1)
}

func checkHomeQueries(t *testing.T, f *systemtest.Fake, wantQueries, wantStats, wantHomes int) {
	t.Helper()
	queries, stats, homes := 0, 0, 0
	for _, call := range f.Calls {
		switch call.Method {
		case "ReadFile", "Lstat", "Stat", "Readlink", "Resolve":
			if strings.HasPrefix(call.Args[0], "/home/dev") {
				t.Fatal("privileged home access", call)
			}
		case "DevQuery":
			queries++
			if call.Args[1] == "stat" {
				stats++
			}
			if slices.Equal(call.Args[1:], []string{"test", "-L", "/home/dev"}) {
				homes++
			}
		}
	}
	if queries != wantQueries || stats != wantStats || homes != wantHomes {
		t.Errorf("got %d developer queries, %d stat probes and %d home checks, want %d, %d and %d",
			queries, stats, homes, wantQueries, wantStats, wantHomes)
	}
}

func TestHomeTraversal(t *testing.T) {
	f := systemtest.Workbench()
	f.Dir("/home/dev/parent", 1000, 0700)
	item := DeveloperItem("item", "dev", "parent/child", nil)
	pending, _, err := item.Inspect(system.ReportFacts(f))
	if !pending || err != nil {
		t.Fatal(pending, err)
	}
	checkHomeQueries(t, f, 5, 1, 1) // Home, parent, failed stat, link check and a single creation check.
	f.Dir("/home/dev/parent", 1000, 0600)
	if err := item.Apply(t.Context(), f); err == nil {
		t.Fatal("applied through an unsearchable directory")
	}
	f.Link("/home/dev/parent", "parent")
	if err := item.Apply(t.Context(), f); err != nil || len(f.Mutations()) != 0 {
		t.Fatal("followed a looping link", err, f.Mutations())
	}
}

func TestHomeReportProbesOccupiedEntriesOnce(t *testing.T) {
	const dir = "/home/dev"
	for _, uid := range []int{0, 1000} {
		f := systemtest.Workbench()
		f.UID = uid
		f.Dir(dir+"/projects", 1000, 0500)
		f.Link(dir+"/dangling", "/missing")
		f.Link(dir+"/loop", "loop")
		f.File(dir+"/projects/config", "private", 1000, 0000)
		report := system.ReportFacts(f)
		for _, path := range []string{"projects", "dangling", "loop", "projects/config"} {
			item := DeveloperItem("item", "dev", path, nil)
			if pending, message, err := item.Inspect(report); err != nil || pending || !strings.Contains(message, "is present") {
				t.Fatal(path, pending, message, err)
			}
		}
		var queries []string
		for _, call := range f.Calls {
			if call.Method == "DevQuery" {
				queries = append(queries, call.Args[1])
			}
			if call.Method == "ReadFile" || call.Method == "Lstat" && strings.HasPrefix(call.Args[0], dir) {
				t.Fatal("privileged home access", call)
			}
		}
		if !slices.Equal(queries, []string{"test", "stat", "stat", "stat", "test", "stat"}) || len(f.Mutations()) != 0 {
			t.Fatal(queries, f.Mutations())
		}
		f.Link(dir+"/projects", "/elsewhere")
		if pending, message, err := DeveloperItem("item", "dev", "projects/config", nil).Inspect(report); err != nil || pending || !strings.Contains(message, "not a real directory") {
			t.Fatal("reused a developer-controlled entry", pending, message, err)
		}
	}
}

func TestHomeWriteRequiresOnlyTheNearestExistingParent(t *testing.T) {
	f := systemtest.Workbench()
	f.Dir("/home/dev", 1000, 0500)
	f.Dir("/home/dev/projects", 1000, 0700)
	item := DeveloperItem("item", "dev", "projects/new/file", nil)
	if pending, _, err := item.Inspect(f); err != nil || !pending {
		t.Fatal("writable project directory", pending, err)
	}
	f.Dir("/home/dev/projects", 0, 0755)
	if _, _, err := item.Inspect(f); err == nil {
		t.Fatal("missing directory under a read-only parent")
	}
	f.Dir("/home/dev/projects/new/file", 1000, 0700)
	if pending, _, err := item.Inspect(f); err != nil || pending {
		t.Fatal("existing entry needs no write", pending, err)
	}
	item = homeItem{developer: "dev", path: ".bashrc", kind: homePATH}
	if _, _, err := item.Inspect(f); err == nil {
		t.Fatal("allowed a PATH change in a read-only home")
	}
}

func TestWorkbenchPreservesForeignPaths(t *testing.T) {
	f := systemtest.Workbench()
	f.File("/usr/local/bin/mise", "foreign tool", 0, 0755)
	f.Link("/home/dev/projects", "/example/missing")
	f.Link("/home/dev/.local", "/example/missing")
	f.File("/home/dev/.config/mise/config.toml", "existing config", 1000, 0600)
	f.Dir("/home/dev/.config/nvim", 1000, 0700)
	f.File("/home/dev/.codex/AGENTS.md", "existing instructions", 1000, 0600)
	existing := maps.Clone(f.Nodes)
	applyWorkbench(t, f, workbench(config.Config{Developer: "dev", Codex: true}))
	for name, node := range existing {
		if f.Nodes[name] != node {
			t.Errorf("replaced existing path %s", name)
		}
	}
	if f.Nodes["/home/dev/projects"].Target != "/example/missing" || f.Nodes["/home/dev/.local/bin"] != nil ||
		f.Nodes["/home/dev/.config/nvim/init.lua"] != nil {
		t.Fatal("changed an occupied developer path")
	}
}

func TestWorkbenchMatchesLauncherToSelectedAsset(t *testing.T) {
	tool, _ := WorkbenchTool(config.Config{}, "gh")
	r := pinnedTool{tool}
	for _, tc := range []struct {
		target string
		valid  bool
	}{
		{"/opt/outpost/mise-2026.12.6/mise", false},
		{"/opt/outpost/gh-2.9.0/gh_2.9.0_linux_arm64/bin/gh", false},
		{"/opt/outpost/gh-2.9.0/gh_2.8.0_linux_amd64/bin/gh", false},
		{"/opt/outpost/gh-test/gh_test_linux_amd64/bin/gh", false},
		{"/opt/outpost/gh-2.9.0/gh_2.9.0_linux_amd64/bin/gh", true},
		{"/opt/outpost/gh-999.0.0/gh_999.0.0_linux_amd64/bin/gh", true},
	} {
		f := systemtest.Workbench()
		f.File(tc.target, "", 0, 0755)
		f.Link("/usr/local/bin/gh", tc.target)
		if pending, _, err := r.Inspect(f); pending || (err == nil) != tc.valid {
			t.Errorf("%s: pending=%t, err=%v", tc.target, pending, err)
		}
		if err := r.Apply(t.Context(), f); (err == nil) != tc.valid || len(f.Mutations()) != 0 {
			t.Errorf("%s: apply error %v, mutations %v", tc.target, err, f.Mutations())
		}
	}
}

func TestWorkbenchRefusesPartialTool(t *testing.T) {
	const dir, launcher = "/opt/outpost/mise-2026.12.6", "/usr/local/bin/mise"
	const occupied = "unexpected entry at managed installation path " + dir
	const incomplete = "incomplete or unsafe managed installation at " + dir + ". Remove that directory and run apply again."
	r := pinnedTool{workbenchTools[0]}
	for _, tc := range []struct {
		name, want string
		setup      func(*systemtest.Fake)
	}{
		{"unlinked tree", incomplete, func(f *systemtest.Fake) { f.Dir(dir, 0, 0755) }},
		{"version file", occupied, func(f *systemtest.Fake) { f.File(dir, "", 0, 0644) }},
		{"version symlink", occupied, func(f *systemtest.Fake) { f.Link(dir, "/example/missing") }},
		{"failed directory inspection", "cannot inspect managed installation at " + dir, func(f *systemtest.Fake) {
			f.Errors["Lstat "+dir] = fs.ErrPermission
		}},
		{"dangling launcher", "", func(f *systemtest.Fake) { f.Link(launcher, dir+"/mise") }},
		{"dangling earlier launcher", "", func(f *systemtest.Fake) { f.Link(launcher, "/opt/outpost/mise-2026.12.5/mise") }},
		{"wrong member", "", func(f *systemtest.Fake) { f.Link(launcher, dir+"/other") }},
		{"untrusted member", "", func(f *systemtest.Fake) {
			f.File(dir+"/mise", "", 1000, 0755)
			f.Link(launcher, dir+"/mise")
		}},
		{"root-only executable", "", func(f *systemtest.Fake) {
			f.File(dir+"/mise", "", 0, 0700)
			f.Link(launcher, dir+"/mise")
		}},
		{"inaccessible release", "", func(f *systemtest.Fake) {
			f.Dir(dir, 0, 0750)
			f.File(dir+"/mise", "", 0, 0755)
			f.Link(launcher, dir+"/mise")
		}},
		{"extra executable link", "", func(f *systemtest.Fake) {
			f.File(dir+"/mise", "", 0, 0755).Links = 2
			f.Link(launcher, dir+"/mise")
		}},
		{"extra launcher link", "", func(f *systemtest.Fake) {
			f.File(dir+"/mise", "", 0, 0755)
			f.Link(launcher, dir+"/mise")
			f.Nodes[launcher].Links = 2
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Workbench()
			tc.setup(f)
			missing, _, err := r.Inspect(f)
			if err == nil || missing || tc.want != "" && err.Error() != tc.want {
				t.Fatalf("partial installation: missing=%t, error=%v, want refusal %q", missing, err, tc.want)
			}
			if err := r.Apply(t.Context(), f); err == nil || len(f.Mutations()) > 0 {
				t.Fatal("apply accepted partial installation")
			}
		})
	}
}

const (
	bashrc        = "/home/dev/.bashrc"
	bashrcFixture = "sensitive-value-fixture"
)

var bashrcItem = homeItem{developer: "dev", path: ".bashrc", kind: homePATH}

func TestWorkbenchBashrcReport(t *testing.T) {
	f := systemtest.Workbench()
	file := f.File(bashrc, pathBlock, 1000, 0400)
	report := system.ReportFacts(f)
	if pending, message, err := bashrcItem.Inspect(report); err != nil || pending || !strings.Contains(message, "block is present") {
		t.Fatal(pending, message, err)
	}
	checkHomeQueries(t, f, 4, 0, 1) // Home, path step including -L, file suitability and cat.

	file.UID, file.Mode = 0, 0644
	if pending, message, err := bashrcItem.Inspect(report); err != nil || pending || !strings.Contains(message, "does not own") {
		t.Fatal(pending, message, err)
	}
	file.UID = 1000
	file.Data = ""
	if pending, message, err := bashrcItem.Inspect(report); err != nil || !pending || !strings.Contains(message, "Prepend") {
		t.Fatal(pending, message, err)
	}
	file.Mode = 0
	if _, _, err := bashrcItem.Inspect(report); err == nil || len(f.Mutations()) != 0 {
		t.Fatal("unreadable .bashrc", err, f.Mutations())
	}
}

func TestWorkbenchPlansForBashrcAppearingDuringConfirmation(t *testing.T) {
	const original = "# developer settings\n"
	f := systemtest.Workbench()
	cs := []resources.Component{{Name: "workbench", Resources: []resources.Resource{bashrcItem}}}
	var plan bytes.Buffer
	err := engine.Apply(t.Context(), f, cs, output.New(f, &plan, &plan, true), func([]engine.PendingRow) error {
		const want = "Create ~/.bashrc with the PATH block. If a suitable file appears first, " +
			"prepend the block and set its mode to 0600."
		if !strings.Contains(plan.String(), want) {
			t.Errorf("plan omits the possible PATH edit:\n%s", plan.String())
		}
		f.File(bashrc, original, 1000, 0644)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := f.Nodes[bashrc]; got.Data != pathBlock+original || got.Mode != 0600 {
		t.Fatalf("unexpected .bashrc contents or mode: %q, %v", got.Data, got.Mode)
	}
}

func TestWorkbenchEditsBashrcAsDeveloper(t *testing.T) {
	original := "# comment\r\nexport SAMPLE=" + bashrcFixture
	f := systemtest.Workbench()
	f.File(bashrc, original, 1000, 0640)
	f.UID = 1000
	missing, plan, err := bashrcItem.Inspect(system.NewReadOnly(f))
	if err != nil || !missing || strings.Contains(plan, bashrcFixture) || !strings.Contains(plan, pathBlock) || !strings.Contains(plan, "0600") {
		t.Fatal("developer plan did not safely show the exact Bash action", err)
	}
	f.UID = 0
	var log bytes.Buffer
	if err := bashrcItem.Apply(system.WithCommandLog(t.Context(), output.CommandLog(&log)), f); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log.String(), bashrcFixture) || !strings.Contains(log.String(), `"runuser" "-u" "dev" "--"`) {
		t.Fatal("command log must show developer execution without shell contents")
	}
	got := f.Nodes[bashrc]
	if got.Data != pathBlock+original || got.Mode != 0600 || got.UID != 1000 {
		t.Fatal("Bash replacement changed original bytes or used unexpected ownership/mode")
	}
	for name := range f.Nodes {
		if strings.HasPrefix(name, "/home/dev/.outpost-") {
			t.Errorf("successful edit left a staging path %s", name)
		}
	}
	for _, call := range f.Calls {
		if strings.Contains(strings.Join(call.Args, " "), bashrcFixture) {
			t.Fatalf("secret entered command arguments for %s", call.Method)
		}
		if call.Method == "ReadFile" || call.Method == "WriteFileAtomic" {
			t.Fatalf("home edit used root I/O: %s", call.Method)
		}
	}
	f.Calls = nil
	if err := bashrcItem.Apply(t.Context(), f); err != nil || len(f.Mutations()) != 0 {
		t.Fatal("repeat PATH apply changed the existing block", err)
	}
	checkHomeQueries(t, f, 7, 0, 1)
}

func TestWorkbenchSkipsUnsuitableBashrc(t *testing.T) {
	for name, setup := range map[string]func(*systemtest.Fake){
		"link":        func(f *systemtest.Fake) { f.Link(bashrc, "/example/missing") },
		"directory":   func(f *systemtest.Fake) { f.Dir(bashrc, 1000, 0700) },
		"wrong owner": func(f *systemtest.Fake) { f.File(bashrc, bashrcFixture, 0, 0644) },
		"markers":     func(f *systemtest.Fake) { f.File(bashrc, bashrcFixture+"\n"+pathBlock, 1000, 0600) },
		"duplicate":   func(f *systemtest.Fake) { f.File(bashrc, pathBlock+bashrcFixture+"\n"+pathBlock, 1000, 0600) },
		"non-Bash":    func(f *systemtest.Fake) { f.Account("dev", 1000, "/home/dev", "/bin/zsh") },
		"full": func(f *systemtest.Fake) {
			f.File(bashrc, strings.Repeat("#", system.InspectionLimit-len(pathBlock)+1), 1000, 0644)
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := systemtest.Workbench()
			setup(f)
			missing, message, err := bashrcItem.Inspect(system.ReportFacts(f))
			if err != nil || missing || !strings.Contains(message, "left unchanged") ||
				!strings.HasSuffix(message, pathBlock) || strings.Contains(message, bashrcFixture) {
				t.Fatal("expected the manual PATH block without a pending action or private contents")
			}
			original := f.Nodes[bashrc]
			projects := homeItem{developer: "dev", path: "projects", kind: homeDirectory}
			applyWorkbench(t, f, resources.Component{Resources: []resources.Resource{bashrcItem, projects}})
			if f.Nodes[bashrc] != original || f.Nodes["/home/dev/projects"] == nil || len(f.Mutations()) != 1 {
				t.Fatal("unsafe .bashrc was edited or unrelated work did not proceed")
			}
		})
	}
}

func TestWorkbenchLeavesBashrcReadable(t *testing.T) {
	f := systemtest.Workbench()
	f.File(bashrc, strings.Repeat("#", system.InspectionLimit-len(pathBlock)), 1000, 0600)
	if err := bashrcItem.Apply(t.Context(), f); err != nil || len(f.Nodes[bashrc].Data) != system.InspectionLimit {
		t.Fatal("expected an edit up to the limit", err)
	}
	if pending, _, err := bashrcItem.Inspect(system.ReportFacts(f)); pending || err != nil {
		t.Fatal("cannot inspect the edited file", pending, err)
	}
}

type failedHomeQuery struct {
	*systemtest.Fake
	flag, path string
	result     system.Result
}

func (f failedHomeQuery) DevQuery(u system.User, a ...string) system.Result {
	if a[0] == "test" && a[1] == f.flag && a[2] == f.path {
		return f.result
	}
	return f.Fake.DevQuery(u, a...)
}

func TestHomeReportRequiresParentAccess(t *testing.T) {
	for _, uid := range []int{0, 1000} {
		for _, result := range []system.Result{{Code: 1}, {Code: -1}, {Out: "unexpected"}} {
			f := systemtest.Workbench()
			f.UID = uid
			// Lose search access after the path step, or fail the compound check itself.
			report := system.ReportFacts(failedHomeQuery{f, "-w", "/home/dev", result})
			for _, path := range []string{"missing", "missing/child"} {
				if pending, _, err := DeveloperItem("item", "dev", path, nil).Inspect(report); err == nil || pending {
					t.Fatal("assumed creation was possible", path, result)
				}
			}
		}
	}
}

func TestWorkbenchStopsOnBashrcInspectionErrors(t *testing.T) {
	for _, result := range []system.Result{{Code: -1}, {Code: 1, Err: bashrcFixture}, {Code: 1, Out: bashrcFixture}} {
		f := systemtest.Workbench()
		f.File(bashrc, pathBlock, 1000, 0600)
		report := system.ReportFacts(failedHomeQuery{f, "-f", bashrc, result})
		if _, message, err := bashrcItem.Inspect(report); err == nil || strings.Contains(message+err.Error(), bashrcFixture) {
			t.Fatal("expected a redacted error for a failed combined test")
		}
		checkHomeQueries(t, f, 2, 0, 1) // Stop before the individual tests.
	}
	for _, flag := range []string{"", "-L", "-e", "-f", "-O"} {
		t.Run(flag, func(t *testing.T) {
			f := systemtest.Workbench()
			mode := fs.FileMode(0600)
			if flag == "" {
				mode = 0 // cat fails after the file passes the suitability tests.
			}
			f.File(bashrc, bashrcFixture, 1000, mode)
			sys := failedHomeQuery{f, flag, bashrc, system.Result{Code: -1, Err: bashrcFixture}}
			if flag == "-O" {
				sys.result.Code = 1 // A command diagnostic is distinct from a false test.
			}
			missing, message, err := bashrcItem.Inspect(system.NewReadOnly(sys))
			if missing || err == nil || strings.Contains(message+err.Error(), bashrcFixture) {
				t.Fatal("expected a redacted inspection error")
			}
			if err := bashrcItem.Apply(t.Context(), sys); err == nil || len(f.Mutations()) != 0 {
				t.Fatal("apply proceeded after failed inspection")
			}
		})
	}
}

type editingDeveloper struct{ *systemtest.Fake }

func (f editingDeveloper) DevRun(ctx context.Context, u system.User, input []byte, a ...string) error {
	if a[0] == "chmod" {
		f.Nodes[bashrc].Data = "concurrent edit\n"
	}
	return f.Fake.DevRun(ctx, u, input, a...)
}

func TestWorkbenchLeavesStageOnConcurrentBashrcEdit(t *testing.T) {
	f := systemtest.Workbench()
	f.File(bashrc, "before\n", 1000, 0600)
	err := bashrcItem.Apply(t.Context(), editingDeveloper{f})
	if err == nil || !strings.Contains(err.Error(), "changed before publication") || !strings.Contains(err.Error(), "/home/dev/.outpost-") {
		t.Fatalf("concurrent edit was not reported with its staging directory: %v", err)
	}
	if f.Nodes[bashrc].Data != "concurrent edit\n" {
		t.Fatal("concurrent edit lost")
	}
	for name, n := range f.Nodes {
		if strings.HasPrefix(name, "/home/dev/.outpost-") && n.Mode == fs.ModeDir|0700 {
			return
		}
	}
	t.Fatal("failed edit did not retain private staging directory")
}

func checkLazyVimStarter(t *testing.T, f *systemtest.Fake) {
	t.Helper()
	blobs := map[string]string{
		".gitignore":              "cc5457ab807fad274a186d863d5b7c225948363d",
		".neoconf.json":           "7c480874658bdf329eb36d3e5aabd9bf9e0636a6",
		"LICENSE":                 "261eeb9e9f8b2b4b0d119366dda99c6fd7d35c64",
		"README.md":               "185280b0165c72d6005b4a319a8fc7ab40eada49",
		"init.lua":                "2514f9ed90d831793ec8b5ca4666040996d01e09",
		"lua/config/autocmds.lua": "4221e75867a5413b47250a33fcc7bab4afd406ad",
		"lua/config/keymaps.lua":  "2c134f7bc119a0f2b376b750965eb32559d37b05",
		"lua/config/lazy.lua":     "d73bfa104703557f2cb466d9c89485ae1d4f7be0",
		"lua/config/options.lua":  "3ea1454fa3580ee1ca5e9e9e03b87e5269aed64b",
		"lua/plugins/example.lua": "17f53d6f6f2429f0b13a07cdc8f4a63bcdc947a4",
		"stylua.toml":             "5d6c50dce955fe8b2d86106d4cc4616f5fc2fd59",
	}
	starter, err := fs.Sub(lazyvimStarter, "lazyvim")
	if err != nil {
		t.Fatal(err)
	}
	gitObject := func(kind string, body []byte) [sha1.Size]byte {
		return sha1.Sum(append(fmt.Appendf(nil, "%s %d\x00", kind, len(body)), body...))
	}
	var tree func(string) [sha1.Size]byte
	tree = func(dir string) [sha1.Size]byte {
		entries, err := fs.ReadDir(starter, dir)
		if err != nil {
			t.Fatal(err)
		}
		var data bytes.Buffer
		for _, e := range entries {
			p := path.Join(dir, e.Name())
			var digest [sha1.Size]byte
			mode := "100644"
			if e.IsDir() {
				mode = "40000"
				digest = tree(p)
			} else {
				content, err := fs.ReadFile(starter, p)
				if err != nil {
					t.Fatal(err)
				}
				n := f.Nodes["/home/dev/.config/nvim/"+p]
				if n == nil || n.Data != string(content) || n.UID != 1000 {
					t.Errorf("wrong starter file at %s", p)
				}
				digest = gitObject("blob", content)
				if fmt.Sprintf("%x", digest) != blobs[p] {
					t.Fatalf("unexpected Git blob for %s", p)
				}
				delete(blobs, p)
			}
			fmt.Fprintf(&data, "%s %s\x00", mode, e.Name())
			data.Write(digest[:])
		}
		return gitObject("tree", data.Bytes())
	}
	digest := tree(".")
	if len(blobs) != 0 || fmt.Sprintf("%x", digest) != "40894316c01237389aab089ca65cd8ec1b27500b" {
		t.Fatalf("wrong LazyVim tree %x, with %d missing blobs", digest, len(blobs))
	}
}
