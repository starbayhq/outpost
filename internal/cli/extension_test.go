package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system/systemtest"
	"github.com/starbayhq/outpost/testsupport"
)

func TestExtraComponents(t *testing.T) {
	f := testsupport.Workbench()

	built := func(name string) func(outpost.Config) outpost.Component {
		return func(cfg outpost.Config) outpost.Component {
			return outpost.Component{Name: name, Resources: []outpost.Resource{
				outpost.DeveloperDir(cfg.Developer, "projects/"+name),
			}}
		}
	}
	var out, stderr bytes.Buffer
	run := func(want int, argv ...string) string {
		t.Helper()
		out.Reset()
		stderr.Reset()
		got := cli.RunContext(context.Background(), nil, argv, f, nil, &out, &stderr, built("webapp"), built("other"))
		if got != want {
			t.Fatalf("%v exited %d, want %d\n%s\n%s", argv, got, want, &out, &stderr)
		}
		return out.String()
	}
	for _, command := range []string{"version", "doctor"} {
		if got := run(0, command); !strings.Contains(got, "Extra components: webapp, other") {
			t.Fatal(got)
		}
	}
	for _, command := range []string{"plan", "status"} {
		report := run(10, command, "--exit-code", "--no-color")
		if strings.Count(report, "  pending  ") != 2 ||
			!strings.Contains(report, "pending  webapp/dev-dir:projects/webapp") ||
			!strings.Contains(report, "pending  other/dev-dir:projects/other") {
			t.Fatal(report)
		}
		last := -1
		for _, name := range []string{"account", "core", "workbench", "webapp", "other"} {
			offset := strings.Index("\n"+report, "\n"+name+"\n")
			if offset <= last {
				t.Fatalf("%s out of order in %s", name, report)
			}
			last = offset
		}
	}
	if len(f.Mutations()) != 0 {
		t.Fatal(f.Mutations())
	}
	run(0, "apply", "--yes")
	for _, n := range []string{"webapp", "other"} {
		if dir := f.Nodes["/home/dev/projects/"+n]; dir == nil || dir.UID != 1000 {
			t.Fatalf("missing developer directory for %s", n)
		}
	}
	run(0, "status", "--exit-code")
}

func TestNextStepsFollowBuiltInWork(t *testing.T) {
	const reminder = "Test a new SSH login from a second terminal"
	for _, compact := range []bool{false, true} {
		f := testsupport.FreshCloud()
		f.File(paths.Config, systemtest.Minimal+"create_developer=true\n", 0, 0644)
		apply := func(dirs ...string) string {
			t.Helper()
			args := []string{"apply", "--yes"}
			if compact {
				args = append(args, "--compact")
			}
			var out, stderr bytes.Buffer
			code := cli.RunContext(context.Background(), nil, args, f, nil, &out, &stderr, func(cfg outpost.Config) outpost.Component {
				c := outpost.Component{Name: "webapp"}
				for _, dir := range dirs {
					c.Resources = append(c.Resources, outpost.DeveloperDir(cfg.Developer, dir))
				}
				return c
			})
			if code != 0 || stderr.Len() != 0 {
				t.Fatalf("exit %d\n%s\n%s", code, &out, &stderr)
			}
			return out.String()
		}
		if report := apply("first"); !strings.Contains(report, reminder) || strings.Contains(report, "Next steps") == compact {
			t.Fatal(report)
		}
		if report := apply("first", "second"); f.Nodes["/home/dev/second"] == nil || strings.Contains(report, reminder) || strings.Contains(report, "Next steps") {
			t.Fatal(report)
		}
	}
}

func TestComponentNameValidation(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--help"}, {"init", "--print"}, {"doctor"}, {"plan"}, {"apply"}} {
		for _, names := range [][]string{{""}, {"webapp", "webapp"}, {"workbench"}, {"core"}} {
			f := testsupport.Ubuntu()
			var out, stderr bytes.Buffer
			var factories []func(outpost.Config) outpost.Component
			for _, name := range names {
				factories = append(factories, func(cfg outpost.Config) outpost.Component {
					if cfg.Developer != "" {
						t.Fatalf("%v used wrong configuration: %+v", args, cfg)
					}
					return outpost.Component{Name: name}
				})
			}
			code := cli.RunContext(context.Background(), nil, args, f, nil, &out, &stderr, factories...)
			want := "Invalid or duplicate component name: " + names[len(names)-1]
			if code != 2 || len(f.Calls) != 0 || out.Len() != 0 || !strings.Contains(stderr.String(), want) {
				t.Fatalf("%v %q: code=%d stdout=%q stderr=%q calls=%v", args, names, code, &out, &stderr, f.Calls)
			}
		}
	}
}

func TestActualComponentNameValidation(t *testing.T) {
	for _, command := range []string{"plan", "apply"} {
		f := testsupport.Ubuntu()
		var out, stderr bytes.Buffer
		code := cli.RunContext(context.Background(), nil, []string{command}, f, nil, &out, &stderr,
			func(cfg outpost.Config) outpost.Component {
				if cfg.Developer != "" {
					return outpost.Component{Name: "other"}
				}
				return outpost.Component{Name: "webapp"}
			})
		if code != 2 || len(f.Mutations()) != 0 {
			t.Fatalf("%s: code %d mutations %v stderr %s", command, code, f.Mutations(), &stderr)
		}
	}
}

// Its value-receiver ID would panic on a nil pointer.
type nilResource struct{ outpost.Resource }

func TestIncompleteDeclarationsFailOffline(t *testing.T) {
	for _, tc := range []struct {
		name    string
		factory func(outpost.Config) outpost.Component
		want    string
	}{
		{"factory", nil, "factory"},
		{"resource", component(nil), "resource"},
		{"guarded resource", component(outpost.Unless(nil, outpost.NeedsRoot)), "resource"},
		{"script", component((*outpost.Script)(nil)), "resource"},
		{"typed nil", component((*nilResource)(nil)), "resource"},
		{"guard", component(outpost.WaitFor(job("operation"), nil)), "guard"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := testsupport.Ubuntu()
			cfg, err := outpost.ValidateConfig([]byte(f.Nodes[paths.Config].Data), tc.factory)
			if err == nil || !strings.Contains(err.Error(), tc.want) || cfg != (outpost.Config{}) {
				t.Fatalf("validation returned %v, %v", cfg, err)
			}
			out, diag := scriptCLI(t, f, tc.factory, 2, "version")
			if out != "" || !strings.Contains(diag, tc.want) || len(f.Calls) != 0 {
				t.Fatal(out, diag, f.Calls)
			}
		})
	}
}

func TestConfiguredScriptCatalog(t *testing.T) {
	op := job("operation")
	check := job("check")
	check.Name = "health"
	changed := check
	changed.As = "developer"
	changedBody := check
	changedBody.Body += "exit 1\n"
	guarded := outpost.Unless(changed, func(outpost.Facts) (string, error) {
		t.Fatal("evaluated a guard before validating the catalog")
		return "", nil
	})
	one := []outpost.Resource{op}
	both := []outpost.Resource{op, check}
	file := outpost.OwnedFile(jobPath, "other", 0644)
	apply := []string{"apply", "--yes"}
	run := []string{"run", "demo/job"}
	const missing = "Script missing from configured catalog: demo/"
	const differs = "Script differs from its compile-time declaration: demo/health"

	for _, tc := range []struct {
		name       string
		args       []string
		declared   []outpost.Resource
		configured []outpost.Resource
		want       string
	}{
		{"dropped", apply, both, one, missing + "health"},
		{"dropped last", apply, one, nil, missing + "job"},
		{"dropped several", []string{"plan"}, both, nil, missing + "health"},
		{"dropped before run", run, both, one, missing + "health"},
		{"dropped selected script", []string{"status", "demo/job"}, one, nil, missing + "job"},
		{"dropped selected check", []string{"status", "demo/health"}, both, one, missing + "health"},
		{"dropped outside selection", []string{"status", "demo/job"}, both, one, missing + "health"},
		{"dropped selected operation", run, one, nil, "Unknown operation: demo/job"},
		{"added", apply, one, both, differs},
		{"changed", []string{"status"}, both, []outpost.Resource{op, changed}, differs},
		{"changed outside selection", []string{"status", "demo/job"}, both, []outpost.Resource{op, changed}, differs},
		{"changed outside component", []string{"status", "core"}, both, []outpost.Resource{op, changed}, differs},
		{"changed body", []string{"plan"}, both, []outpost.Resource{op, changedBody}, differs},
		{"changed under guard", apply, both, []outpost.Resource{op, guarded}, differs},
		{"changed and dropped", apply, both, []outpost.Resource{changed}, differs},
		{"duplicate file", apply, nil, []outpost.Resource{file, file}, "conflicting file declarations for " + jobPath + ": demo/file:" + jobPath + " and demo/file:" + jobPath},
		{"script path", apply, one, []outpost.Resource{op, outpost.Unless(file, outpost.NeedsRoot)}, "conflicting file declarations for " + jobPath + ": demo/job and demo/file:" + jobPath},
		{"lock", apply, nil, []outpost.Resource{outpost.OwnedFile(paths.ApplyLock, "", 0644)}, "demo/file:" + paths.ApplyLock + " declares " + paths.ApplyLock + ", which Outpost manages itself"},
		{"guarded log", apply, nil, []outpost.Resource{outpost.Unless(outpost.RootFile(paths.Logs+"/apply.log", ""), outpost.NeedsRoot)}, "demo/root-file:" + paths.Logs + "/apply.log declares " + paths.Logs + "/apply.log, which Outpost manages itself"},
		{"attempt record", apply, one, []outpost.Resource{op, outpost.OwnedFile(paths.StateDir+"/last-demo.job", "", 0644)}, "demo/file:" + paths.StateDir + "/last-demo.job declares " + paths.StateDir + "/last-demo.job, which Outpost manages itself"},
		{"configuration", apply, nil, []outpost.Resource{outpost.OwnedFile(paths.Config, "", 0644)}, "demo/file:" + paths.Config + " declares " + paths.Config + ", which Outpost manages itself"},
		{"launcher", apply, nil, []outpost.Resource{outpost.RootFile("/usr/local/bin/mise", "")}, "conflicting file declarations for /usr/local/bin/mise: workbench/tool:mise and demo/root-file:/usr/local/bin/mise"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			factory := func(cfg outpost.Config) outpost.Component {
				rs := tc.declared
				if cfg.Developer != "" {
					rs = tc.configured
				}
				return outpost.Component{Name: "demo", Resources: rs}
			}
			f := testsupport.Workbench()
			if _, err := outpost.ValidateConfig([]byte(f.Nodes[paths.Config].Data), factory); err == nil || !strings.Contains(err.Error(), "demo/") {
				t.Fatalf("local validation missed catalog change: %v", err)
			}
			out, diag := scriptCLI(t, f, factory, 2, tc.args...)
			if out != "" || diag != outpost.CommandName()+": "+tc.want+"\n" || len(f.Mutations()) != 0 {
				t.Fatalf("stdout=%q stderr=%q writes=%v", out, diag, f.Mutations())
			}
		})
	}
}

func TestRunningExecutableIsReserved(t *testing.T) {
	const target = "/usr/local/bin/custom-build"
	factory := component(outpost.Unless(outpost.OwnedFile(target, "replacement", 0755), outpost.NeedsRoot))
	for _, args := range [][]string{{"plan"}, {"plan", "--json"}, {"status"}, {"apply", "--yes"}} {
		f := testsupport.Workbench()
		f.Binary = target
		f.File(target, "installed", 0, 0755)
		out, diag := scriptCLI(t, f, factory, 2, args...)
		if !strings.Contains(out+diag, "declares "+target+", which Outpost manages itself") || len(f.Mutations()) != 0 {
			t.Fatalf("%v: out=%q, diag=%q, writes=%v", args, out, diag, f.Mutations())
		}
	}
}

// The configuration can also be selected with --config or through a link.
func TestSelectedConfigurationIsReserved(t *testing.T) {
	const target = "/etc/example/outpost.toml"
	factory := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "demo", Resources: []outpost.Resource{outpost.OwnedFile(target, "", 0644)}}
	}
	for _, args := range [][]string{{"apply", "--yes", "--config", target}, {"plan", "--config", "/etc/link.toml"}, {"apply", "--yes"}} {
		f := testsupport.Workbench()
		f.File(target, f.Nodes[paths.Config].Data, 0, 0644)
		f.Link("/etc/link.toml", target)
		f.Link(paths.Config, target)
		_, diag := scriptCLI(t, f, factory, 2, args...)
		if !strings.Contains(diag, "demo/file:"+target+" declares "+target+", which Outpost manages itself") || len(f.Mutations()) != 0 {
			t.Fatalf("%v: %q, writes %v", args, diag, f.Mutations())
		}
	}
}

func TestValidatedOwnedFile(t *testing.T) {
	const live, staged = "/etc/demo.conf", "/opt/demo.conf"
	v := outpost.Validation{Candidate: staged, Command: []string{"/usr/bin/check", staged}, Summary: "Update the demo"}
	factory := component(outpost.OwnedFile(staged, "new", 0644), outpost.ValidatedOwnedFile(live, "new", 0644, v))
	f := testsupport.Workbench()
	f.File(live, "old", 0, 0644)
	out, _ := scriptCLI(t, f, factory, 0, "plan", "--json")
	if !strings.Contains(out, `"replaces":true`) || !strings.Contains(out, v.Summary) || len(f.Mutations()) > 0 {
		t.Fatal(out)
	}
	for _, exit := range []int{1, 0} {
		f.Script(outpost.Result{Code: exit}, v.Command...)
		scriptCLI(t, f, factory, exit, "apply", "--yes")
		if f.Nodes[staged].Data != "new" || f.Nodes[live].Data != []string{"new", "old"}[exit] {
			t.Fatal("unexpected publication after validator exit", exit)
		}
	}
}

func TestConfiguredScriptGuard(t *testing.T) {
	factory := func(cfg outpost.Config) outpost.Component {
		guard := func(outpost.Facts) (string, error) {
			t.Fatal("evaluated the zero-config guard")
			return "", nil
		}
		if cfg.Developer != "" {
			guard = func(outpost.Facts) (string, error) { return "disabled for " + cfg.Developer, nil }
		}
		return component(outpost.Unless(job("operation"), guard))(cfg)
	}
	f := testsupport.Workbench()
	out, diag := scriptCLI(t, f, factory, 0, "plan", "--exit-code")
	if !strings.Contains(out, "present  demo/job  disabled for dev\n") || diag != "" || len(f.Mutations()) != 0 {
		t.Fatalf("stdout=%q stderr=%q writes=%v", out, diag, f.Mutations())
	}
}

func TestComponentRequirements(t *testing.T) {
	database := func(outpost.Config) outpost.Component { return outpost.Component{Name: "database"} }
	webapp := func(outpost.Config) outpost.Component {
		return outpost.Component{
			Name:      "webapp",
			Requires:  []string{"docker", "database"},
			Resources: []outpost.Resource{outpost.RootFile("/etc/webapp.conf", "")},
		}
	}

	t.Run("earlier extra and built-in", func(t *testing.T) {
		var out, stderr bytes.Buffer
		code := testsupport.Run([]string{"version"}, testsupport.New(), nil, &out, &stderr, database, webapp)
		if code != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), "Extra components: database, webapp") {
			t.Fatalf("version: code=%d stdout=%q stderr=%q", code, &out, &stderr)
		}
		for _, enabled := range []bool{false, true} {
			f := testsupport.Workbench()
			if enabled {
				f.VendorHost()
				f.File(paths.Config, vendorConfig, 0, 0644)
			}
			var out, stderr bytes.Buffer
			code := testsupport.Run([]string{"plan"}, f, nil, &out, &stderr, database, webapp)
			if code != 0 || stderr.Len() != 0 || len(f.Mutations()) != 0 ||
				strings.Contains(out.String(), "\ndocker\n") != enabled ||
				!strings.Contains(out.String(), "pending  webapp/root-file:/etc/webapp.conf") {
				t.Fatalf("docker.rootless=%t: code=%d stdout=%q stderr=%q writes=%v", enabled, code, &out, &stderr, f.Mutations())
			}
		}
	})

	for _, tc := range []struct {
		name  string
		extra []func(outpost.Config) outpost.Component
	}{
		{"missing", []func(outpost.Config) outpost.Component{webapp}},
		{"listed later", []func(outpost.Config) outpost.Component{webapp, database}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := outpost.CommandName() + `: Component "webapp" requires "database" to be listed before it.` + "\n"
			if _, err := outpost.ValidateConfig([]byte(testsupport.Ubuntu().Nodes[paths.Config].Data), tc.extra...); err == nil || !strings.Contains(err.Error(), "database") {
				t.Fatalf("local validation missed requirement: %v", err)
			}
			for _, args := range [][]string{
				nil, {"--help"}, {"version"}, {"init"}, {"init", "--print"}, {"doctor"}, {"plan"}, {"status"},
				{"apply"}, {"upgrade", "mise"}, {"secret", "app-token"}, {"run", "--help"}, {"run", "webapp/job"},
			} {
				f := testsupport.Ubuntu()
				var out, stderr bytes.Buffer
				code := testsupport.Run(args, f, nil, &out, &stderr, tc.extra...)
				if code != 2 || len(f.Calls) != 0 || out.Len() != 0 || stderr.String() != want {
					t.Fatalf("%v: code=%d stdout=%q stderr=%q calls=%v", args, code, &out, &stderr, f.Calls)
				}
			}
		})
	}

	want := outpost.CommandName() + `: Component "webapp" requires "webapp" to be listed before it.` + "\n"
	t.Run("requires itself", func(t *testing.T) {
		f := testsupport.Ubuntu()
		var out, stderr bytes.Buffer
		code := testsupport.Run([]string{"version"}, f, nil, &out, &stderr, func(outpost.Config) outpost.Component {
			return outpost.Component{Name: "webapp", Requires: []string{"webapp"}}
		})
		if code != 2 || len(f.Calls) != 0 || out.Len() != 0 || stderr.String() != want {
			t.Fatalf("version: code=%d stdout=%q stderr=%q calls=%v", code, &out, &stderr, f.Calls)
		}
	})

	t.Run("requires itself with loaded config", func(t *testing.T) {
		f := testsupport.Workbench()
		var out, stderr bytes.Buffer
		code := testsupport.Run([]string{"plan"}, f, nil, &out, &stderr, func(cfg outpost.Config) outpost.Component {
			c := outpost.Component{Name: "webapp"}
			if cfg.Developer != "" {
				c.Requires = []string{"webapp"}
			}
			return c
		})
		if code != 2 || len(f.Mutations()) != 0 || out.Len() != 0 || stderr.String() != want {
			t.Fatalf("plan: code=%d stdout=%q stderr=%q writes=%v", code, &out, &stderr, f.Mutations())
		}
	})
}
