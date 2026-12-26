package cli_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestBuiltinComponentStatus(t *testing.T) {
	f := systemtest.Workbench()
	f.UID = 1000
	r := inspectJSON(t, f, []string{"status", "core", "--exit-code"}, 0, true)
	if r.Selector != "core" || len(r.Resources) != 2 || r.Resources[0].Component != "core" || r.Resources[1].Component != "core" {
		t.Fatal(r)
	}
	for _, call := range f.Calls {
		if call.Method == "LookupUser" || call.Method == "DevQuery" {
			t.Fatal(call)
		}
	}
	f.Package("curl", "")
	code, out, diag := run(f, "status", "--compact", "core", "--exit-code", "--no-color")
	if code != 10 || diag != "" || !strings.Contains(out, "pending  core/apt-packages:tools") ||
		!strings.HasSuffix(out, "1 pending.\n") || strings.Contains(out, "present") || len(f.Mutations()) != 0 {
		t.Fatal(code, out, diag, f.Mutations())
	}
	for _, name := range []string{"docker", "baseline", "demo"} {
		r := inspectJSON(t, f, []string{"status", name}, 2, false, component())
		if r.Selector != name || r.Resources != nil {
			t.Fatal(r)
		}
	}
	f.VendorHost()
	f.File("/etc/example.toml", vendorConfig, 0, 0644)
	r = inspectJSON(t, f, []string{"status", "docker", "--config", "/etc/example.toml"}, 0, true)
	if r.Selector != "docker" || len(r.Resources) == 0 || r.Summary["pending"] == 0 {
		t.Fatal(r)
	}
	for _, row := range r.Resources {
		if row.Component != "docker" {
			t.Fatal(row)
		}
	}
}

func TestAccountStatusWithInaccessibleKeys(t *testing.T) {
	f := systemtest.Workbench()
	f.Dir("/home/dev/.ssh", 0, 0700)
	r := inspectJSON(t, f, []string{"status", "account", "--exit-code"}, 0, true)
	if len(r.Resources) != 1 || r.Resources[0].State != "present" || r.Resources[0].KeyWarning != "unavailable" ||
		r.Summary["key_warnings"] != 1 || r.Summary["current_attention"] != 0 ||
		!strings.Contains(r.Resources[0].Message, "Cannot inspect") || strings.Contains(r.Resources[0].Message, "cat >>") {
		t.Fatal("expected an access warning without instructions to append to the inaccessible file")
	}
}

func TestWorkbenchStatusRequiresSearchableLauncherDirectory(t *testing.T) {
	f := systemtest.Workbench()
	if code, _, diag := run(f, "apply", "--yes"); code != 0 {
		t.Fatal(code, diag)
	}
	args := []string{"status", "workbench", "--exit-code"}
	inspectJSON(t, f, args, 0, true)
	f.Dir("/usr/local/bin", 0, 0700)
	inspectJSON(t, f, []string{"status", "--exit-code"}, 1, false)
	if code, _, diag := run(f, "upgrade", "mise"); code != 1 || len(f.Mutations()) != 0 {
		t.Fatal(code, diag, f.Mutations())
	}
	r := inspectJSON(t, f, args, 1, false)
	if len(r.Resources) != 1 || r.Resources[0].ID != "workbench/tool:mise" || r.Resources[0].State != "error" {
		t.Fatal(r)
	}
}

func TestExtensionComponentStatus(t *testing.T) {
	f := systemtest.Workbench()
	const query = "/usr/bin/example-query"
	f.Script(outpost.Result{}, query)
	check := job("check")
	f.File(jobPath+".check", check.Body, 0, 0755)
	other := func(outpost.Config) outpost.Component {
		return outpost.Component{
			Name:  "demo-extra",
			Query: func(argv []string) bool { return slices.Equal(argv, []string{query}) },
			Resources: []outpost.Resource{outpost.Unless(check, func(outpost.Facts) (string, error) {
				t.Fatal("unrelated component inspected")
				return "", nil
			})},
		}
	}
	guard := func(f outpost.Facts) (string, error) {
		if f.Query(query).Code != 0 {
			t.Fatal("guard lost its query policy")
		}
		return "", nil
	}
	extra := component(outpost.Unless(check, guard), outpost.RootFile("/etc/example.conf", ""))
	f.File("/etc/example.conf", "", 0, 0644)
	args := []string{"status", "demo", "--exit-code"}
	for _, tc := range []struct {
		probe, code int
		health      string
	}{
		{0, 0, "healthy"}, {1, 10, "unhealthy"}, {2, 1, ""},
	} {
		f.Script(outpost.Result{Code: tc.probe}, jobPath+".check")
		r := inspectJSON(t, f, args, tc.code, tc.code != 1, other, extra)
		if r.Selector != "demo" || !slices.Equal(r.Extra, []string{"demo-extra", "demo"}) ||
			len(r.Resources) == 0 || r.Resources[0].ID != "demo/job" || r.Resources[0].Check != tc.health {
			t.Fatal(r)
		}
		if tc.code == 1 {
			if len(r.Resources) != 1 || r.Resources[0].State != "error" {
				t.Fatal(r)
			}
		} else if len(r.Resources) != 2 || r.Resources[1].ID != "demo/root-file:/etc/example.conf" {
			t.Fatal(r)
		}
		var probes []string
		for _, call := range f.Calls {
			switch call.Method {
			case "LookupUser", "DevQuery":
				t.Fatal(call)
			case "ObserveScript":
				probes = append(probes, call.Args...)
			}
		}
		if !slices.Equal(probes, []string{jobPath + ".check"}) || system.NewReadOnly(f).Query(query).Code == 0 {
			t.Fatal("unexpected probes or leaked query policy", probes)
		}
	}
	f.Nodes[paths.Config].UID = 1000
	r := inspectJSON(t, f, args, 10, true, other, extra)
	if r.Resources[0].Check != "unavailable" || r.Summary["current_attention"] != 1 {
		t.Fatal(r)
	}
}

func TestStatusSummary(t *testing.T) {
	f := systemtest.Workbench()
	op := job("operation")
	f.File(jobPath, op.Body, 0, 0755)
	const failure = "2026-01-01T00:00:00Z 7\n"
	f.File(recordPath, failure, 0, 0644)
	waiting := op
	waiting.Name = "blocked"
	f.File(paths.StateDir+"/last-demo.blocked", failure, 0, 0644)
	f.File("/etc/foreign", "", 1000, 0644)
	guard := func(outpost.Facts) (string, error) { return "token=private-fixture", nil }
	extra := component(op, outpost.WaitFor(waiting, guard), outpost.RootFile("/etc/pending", ""),
		outpost.Unless(outpost.RootFile("/etc/skipped", ""), guard), outpost.RootFile("/etc/foreign", ""))
	want := map[string]int{
		"total": 5, "pending": 1, "current_attention": 1, "history_only": 1,
		"waiting": 1, "skipped": 1, "preserved": 1,
	}
	r := inspectJSON(t, f, []string{"status", "demo"}, 0, true, extra)
	if !maps.Equal(r.Summary, want) || !r.Resources[1].Waiting || r.Resources[1].State != "attention" {
		t.Fatal(r)
	}
	r = inspectJSON(t, f, []string{"status", "demo/job", "--exit-code"}, 10, true, extra)
	want = map[string]int{
		"total": 1, "pending": 0, "current_attention": 0, "history_only": 1,
		"waiting": 0, "skipped": 0, "preserved": 0,
	}
	if !maps.Equal(r.Summary, want) {
		t.Fatal(r)
	}
}

func TestComponentSelectorFiltering(t *testing.T) {
	f := systemtest.Workbench()
	for _, name := range []string{"demo/*", "demo*", "\x1b", "token=private-fixture", "demo/job", "--json", "-i", "a\nb"} {
		extra := func(outpost.Config) outpost.Component {
			return outpost.Component{Name: name, Resources: []outpost.Resource{outpost.RootFile("/etc/example", "")}}
		}
		f.Calls = nil
		if out, diag := scriptCLI(t, f, extra, 2, "status", "--json"); out != "" || len(f.Calls) != 0 ||
			!strings.Contains(diag, "Invalid component name") || strings.Contains(diag, "private-fixture") {
			t.Fatal(out, diag, f.Calls)
		}
	}
}
