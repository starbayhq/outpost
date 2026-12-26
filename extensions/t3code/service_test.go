package t3code

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestServiceCatalog(t *testing.T) {
	for _, name := range []string{"", "../editor", "-editor", "editor.service", "a b", "a\nb", strings.Repeat("a", 64)} {
		if Service(outpost.Config{}, name, editorUnit).Name != "" {
			t.Errorf("accepted unit stem %q", name)
		}
	}
	if Service(outpost.Config{}, "editor", "").Name != "" {
		t.Error("accepted empty unit")
	}

	c := Service(outpost.Config{}, "editor", editorUnit)
	var ids []string
	for _, r := range c.Resources {
		ids = append(ids, r.ID())
	}
	if c.Name != "t3code" || !slices.Equal(c.Requires, []string{"user-manager"}) ||
		!slices.Equal(ids, []string{"cli", "update", "dev-file:.config/systemd/user/editor.service", "service"}) {
		t.Fatal(c.Name, c.Requires, ids)
	}
	update := c.Resources[1].(outpost.Script)
	setup := c.Resources[3].(outpost.Script)
	if c.Resources[0] != CLI() || update.Kind != "operation" || update.As != "developer" ||
		update.Effect != "changes" || update.Stdin != "none" || setup.Kind != "setup" || setup.As != "developer" {
		t.Fatal("unexpected service roles")
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(editorUnit)))
	// Keep the Bash fixture and the installed entry points in sync.
	common := "#!/bin/bash\nunit=editor.service\ndigest=" + digest + "\n" + text("scripts/service.sh")
	actions := common + text("scripts/manage.sh")
	record := text("scripts/runtime.sh")
	if setup.Check != common+record+"probe\n" || setup.Body != actions+"setup\n" ||
		update.Body != actions+"update\n" || update.Check != CLI().Check+"unit=editor.service\n"+record+text("scripts/version.sh") {
		t.Error("unexpected service script binding")
	}
}

func TestServiceInspection(t *testing.T) {
	// The CLI compares script declarations across both factory passes.
	manager := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "user-manager", Resources: []outpost.Resource{outpost.RootFile("/etc/manager-ready", "")}}
	}
	editor := func(cfg outpost.Config) outpost.Component { return Service(cfg, "editor", editorUnit) }
	f := testsupport.Workbench()
	f.Account("dev-alt", 1234, "/home/dev-alt", "/bin/bash")
	f.Nodes["/etc/outpost/config.toml"].Data = "schema_version = 1\n[machine]\ndeveloper = \"dev-alt\"\n"
	const dir = "/var/lib/outpost/scripts/t3code/"
	run := func(want int, args ...string) string {
		t.Helper()
		f.Calls = nil
		var out strings.Builder
		code := testsupport.Run(args, f, nil, &out, &out, manager, editor)
		if code != want || (args[0] == "plan" || args[0] == "status") && len(f.Mutations()) != 0 {
			t.Fatalf("%v exit %d, mutations %v\n%s", args, code, f.Mutations(), &out)
		}
		return out.String()
	}
	f.Script(outpost.Result{}, dir+"cli.check")
	f.Script(outpost.Result{}, dir+"service.check")
	run(0, "apply", "--yes")
	if n := f.Nodes["/home/dev-alt/.config/systemd/user/editor.service"]; n == nil || n.UID != 1234 || n.Data != editorUnit {
		t.Fatal("unit not installed for the configured developer")
	}
	f.Script(outpost.Result{}, dir+"update.check")
	for _, cmd := range []string{"plan", "status"} {
		for _, tc := range []struct {
			probe, exit int
			row         string
		}{{0, 0, "present  t3code/service"}, {1, 10, "pending  t3code/service"}} {
			f.Script(outpost.Result{Code: tc.probe}, dir+"service.check")
			if out := run(tc.exit, cmd, "--exit-code"); !strings.Contains(out, tc.row) {
				t.Fatal(out)
			}
		}
	}

	// A failed restart can leave a healthy unit serving the previous version.
	f.Script(outpost.Result{}, dir+"service.check")
	f.Script(outpost.Result{Code: 1}, dir+"update")
	run(1, "run", "t3code/update")
	f.Script(outpost.Result{Code: 1}, dir+"update.check")
	run(0, "plan", "--exit-code")
	if out := run(10, "status", "t3code", "--exit-code"); !strings.Contains(out, "present  t3code/service") ||
		!strings.Contains(out, "attention  t3code/update") || strings.Contains(out, "history only") {
		t.Fatal(out)
	}
	for _, tc := range []struct {
		probe, current, history int
		health                  string
	}{{1, 1, 0, "unhealthy"}, {0, 0, 1, "healthy"}} {
		f.Script(outpost.Result{Code: tc.probe}, dir+"update.check")
		out := run(10, "status", "t3code/update", "--json", "--exit-code")
		var report struct {
			Summary   map[string]int
			Resources []struct{ ID, State, Check string }
		}
		if json.Unmarshal([]byte(out), &report) != nil ||
			len(report.Resources) != 1 || report.Resources[0].ID != "t3code/update" || report.Resources[0].State != "attention" ||
			report.Resources[0].Check != tc.health || report.Summary["current_attention"] != tc.current || report.Summary["history_only"] != tc.history {
			t.Fatal(out)
		}
	}
}
