package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
	"github.com/starbayhq/outpost/internal/version"
)

type reportContract struct {
	Schema            int
	Command           string
	Selector          string
	ExitCode          int `json:"exit_code"`
	Complete          bool
	PlanID            string   `json:"plan_id"`
	FilesOnlyEligible bool     `json:"files_only_eligible"`
	Extra             []string `json:"extra_components"`
	Summary           map[string]int
	Measurements      map[string]any
	Findings          []map[string]string
	Resources         []struct {
		Component, ID, State, Message, Check, As string
		ScriptKind                               string   `json:"script_kind"`
		KeyWarning                               string   `json:"key_warning"`
		InstalledVersion                         string   `json:"installed_version"`
		CreateFiles                              []string `json:"create_files"`
		ReplaceFiles                             []string `json:"replace_files"`
		RequestedPackages                        []string `json:"requested_packages"`
		MayRunSetup                              bool     `json:"may_run_setup"`
		HistoryOnly                              bool     `json:"history_only"`
		Skipped, Waiting, Preserved, Replaces    bool
		Last                                     *struct {
			Started  string
			ExitCode *int `json:"exit_code"`
		}
	}
}

func TestKeyWarningDoesNotAuthorizeAccountRepair(t *testing.T) {
	f := systemtest.Workbench()
	key := paths.AuthorizedKeys("/home/dev")
	check := func(want string) {
		t.Helper()
		report := inspectJSON(t, f, []string{"status", "account", "--exit-code"}, 0, true)
		if len(report.Resources) != 1 || report.Resources[0].State != "present" ||
			report.Resources[0].KeyWarning != want || (report.Summary["key_warnings"] == 1) != (want != "") ||
			report.Summary["current_attention"] != 0 {
			t.Fatal(report)
		}
	}
	check("")
	delete(f.Nodes, key)
	check("missing_or_empty")
	code, out, diag := run(f, "status", "--compact", "--no-color", "--exit-code", "account")
	if code != 0 || !strings.Contains(out, "authorized_keys is missing or empty") || !strings.Contains(out, "  warn ") ||
		!strings.Contains(out, "Test a second SSH login.") || strings.Contains(out, "cat >>") ||
		strings.Contains(out, "Nothing to change.") || diag != "" || len(f.Mutations()) != 0 {
		t.Fatal(code, out, diag)
	}
	f.UID = 1001
	check("unavailable")
}

func TestToolStatusIdentifiesPublishedVersionAndForeignLauncher(t *testing.T) {
	f := upgradeHost()
	f.File("/usr/local/bin/mise", "independent", 1000, 0755)
	r := inspectJSON(t, f, []string{"status", "workbench"}, 0, true)
	var managed, foreign bool
	for _, row := range r.Resources {
		switch row.ID {
		case "workbench/tool:codex":
			managed = row.InstalledVersion == "0.9.0" && !row.Preserved
		case "workbench/tool:mise":
			foreign = row.InstalledVersion == "" && row.Preserved
		default:
			if row.InstalledVersion != "" {
				t.Fatal(row)
			}
		}
	}
	if !managed || !foreign || r.Summary["preserved"] != 1 {
		t.Fatal(r)
	}
	for _, link := range []string{"../../.." + previousCodex, "/opt/../" + previousCodex} {
		f.Link(codexLink, link)
		inspectJSON(t, f, []string{"status", "workbench"}, 1, false)
	}
}

func TestOperationWithoutProbeReportsAttemptAfterGuard(t *testing.T) {
	for _, next := range []string{"7", "-"} {
		f := systemtest.Workbench()
		op := job("operation")
		f.File(jobPath, op.Body, 0, 0755)
		if next == "-" {
			f.File(recordPath, "2026-12-01T00:00:00Z 7\n", 0, 0644)
		}
		guarded := outpost.Unless(op, func(outpost.Facts) (string, error) {
			f.File(recordPath, "2026-12-02T00:00:00Z "+next+"\n", 0, 0644)
			return "", nil
		})
		r := inspectJSON(t, f, []string{"status", "demo/job", "--exit-code"}, 10, true, component(guarded))
		if r.Resources[0].HistoryOnly != (next == "7") || !strings.Contains(r.Resources[0].Message, "2026-12-02") {
			t.Fatal(r)
		}
	}
}

func TestOperationCannotReportAnOldProbeAgainstANewAttempt(t *testing.T) {
	const failed = "2026-12-01T00:00:00Z 7\n"
	for _, previous := range []string{"", "2026-12-01T00:00:00Z -\n", failed} {
		f := systemtest.Workbench()
		op := job("operation")
		op.Check = op.Body
		f.File(jobPath, op.Body, 0, 0755)
		f.File(jobPath+".check", op.Check, 0, 0755)
		if previous != "" {
			f.File(recordPath, previous, 0, 0644)
		}
		f.OnQuery = func(argv []string) (outpost.Result, bool) {
			if argv[0] != jobPath+".check" {
				return outpost.Result{}, false
			}
			// A second failure can have the same second and exit code.
			f.File(recordPath, failed, 0, 0644)
			return outpost.Result{}, true
		}
		args := []string{"status", "demo/job", "--exit-code"}
		r := inspectJSON(t, f, args, 1, false, component(op))
		if len(r.Resources) != 1 || r.Resources[0].State != "error" || r.Resources[0].HistoryOnly ||
			!strings.Contains(r.Resources[0].Message, "changed during inspection") {
			t.Fatal(r)
		}
		f.OnQuery = nil
		f.Script(outpost.Result{}, jobPath+".check")
		r = inspectJSON(t, f, args, 10, true, component(op))
		if !r.Resources[0].HistoryOnly {
			t.Fatal(r)
		}
	}
}

// Check the command boundary even on terminals, where text output can include color.
func inspectJSON(t *testing.T, f *systemtest.Fake, args []string, code int, complete bool, extras ...func(outpost.Config) outpost.Component) reportContract {
	t.Helper()
	f.Terminal, f.Calls = true, nil
	var out, diag bytes.Buffer
	got := cli.RunContext(t.Context(), nil, append(args, "--json"), f, nil, &out, &diag, extras...)
	var r reportContract
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Schema != 1 || r.Command != args[0] ||
		got != code || r.ExitCode != code || r.Complete != complete || r.Extra == nil ||
		(r.Summary != nil) != (complete && r.Command == "status") || r.Summary != nil && r.Summary["total"] != len(r.Resources) ||
		complete && diag.Len() != 0 || len(f.Mutations()) != 0 ||
		r.FilesOnlyEligible && r.PlanID == "" || r.PlanID != "" && (args[0] != "plan" || !complete || f.UID != 0 || len(r.PlanID) != 64) {
		t.Fatalf("%v: code %d, parse error %v, writes %v\n%s%s", args, got, err, f.Mutations(), &out, &diag)
	}
	for _, marker := range []string{"private-fixture", "#!/", "\x1b", `\u001b`, systemtest.TestKey()} {
		if strings.Contains(out.String()+diag.String(), marker) {
			t.Fatalf("%v leaked a fixture or terminal escape", args)
		}
	}
	return r
}

func TestVersionReports(t *testing.T) {
	first := func(cfg outpost.Config) outpost.Component {
		if cfg != (outpost.Config{}) {
			t.Fatal("version loaded configuration")
		}
		return outpost.Component{Name: "webapp"}
	}
	guarded := outpost.Unless(job("operation"), func(outpost.Facts) (string, error) {
		t.Fatal("version evaluated a guard")
		return "", nil
	})
	for _, tc := range []struct {
		machine *string
		extras  []func(outpost.Config) outpost.Component
		names   []any
		suffix  string
	}{
		{nil, nil, []any{}, ""},
		{new("private-fixture"), []func(outpost.Config) outpost.Component{first, component(guarded)},
			[]any{"webapp", "demo"}, "Extra components: webapp, demo\n"},
	} {
		f := systemtest.New()
		f.Terminal = true
		var out, diag bytes.Buffer
		code := cli.RunContext(t.Context(), tc.machine, []string{"version"}, f, nil, &out, &diag, tc.extras...)
		text := fmt.Sprintf("Starbay Outpost %s  (configuration schema %d)\n", version.Version, version.ConfigSchemaVersion)
		if code != 0 || diag.Len() != 0 || out.String() != text+tc.suffix || len(f.Calls) != 0 {
			t.Fatal(code, out.String(), diag.String(), f.Calls)
		}
		out.Reset()
		code = cli.RunContext(t.Context(), tc.machine, []string{"version", "--json"}, f, nil, &out, &diag, tc.extras...)
		want := map[string]any{
			"schema": float64(1), "command": "version", "exit_code": float64(0), "complete": true,
			"extra_components": tc.names, "version": version.Version, "config_schema_version": float64(version.ConfigSchemaVersion),
			"status_selectors": []any{"component", "script"},
			"target": map[string]any{
				"id": "ubuntu", "version_id": "26.04", "required_init": "systemd",
				"stable_arch": "amd64", "experimental_arch": "arm64",
			},
		}
		var got map[string]any
		if err := json.Unmarshal(out.Bytes(), &got); err != nil || !reflect.DeepEqual(got, want) ||
			code != 0 || diag.Len() != 0 || len(f.Calls) != 0 {
			t.Fatal(err, code, out.String(), diag.String(), f.Calls)
		}
	}
}

func TestVersionJSONPreflight(t *testing.T) {
	f := systemtest.New()
	out, diag := scriptCLI(t, f, nil, 2, "version", "--json")
	if out != "" || !strings.Contains(diag, "Missing component factory") || len(f.Calls) != 0 {
		t.Fatal(out, diag, f.Calls)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var stdout, stderr bytes.Buffer
	code := cli.RunContext(ctx, nil, []string{"version", "--json"}, f, nil, &stdout, &stderr)
	if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "context canceled") || len(f.Calls) != 0 {
		t.Fatal(code, stdout.String(), stderr.String(), f.Calls)
	}
}

func TestOtherReportsOmitVersionFields(t *testing.T) {
	for _, cmd := range []string{"doctor", "plan", "status", "operations"} {
		code, out, diag := run(systemtest.Workbench(), cmd, "--json")
		var fields map[string]json.RawMessage
		if code != 0 || json.Unmarshal([]byte(out), &fields) != nil {
			t.Fatal(cmd, code, out, diag)
		}
		for _, key := range []string{"version", "config_schema_version", "status_selectors", "target"} {
			if _, ok := fields[key]; ok {
				t.Errorf("%s included %s", cmd, key)
			}
		}
	}
}

func TestCancelledInspections(t *testing.T) {
	for _, command := range []string{"status", "plan", "doctor"} {
		for _, format := range []string{"--compact", "--json"} {
			for _, when := range []string{"platform", "packages", "guard", "last"} {
				if command == "doctor" && when != "platform" {
					continue
				}
				t.Run(command+"/"+format+"/"+when, func(t *testing.T) {
					ctx, cancel := context.WithCancel(t.Context())
					defer cancel()
					f := systemtest.Workbench()
					f.OnQuery = func(argv []string) (outpost.Result, bool) {
						if when == "platform" && slices.Equal(argv, []string{"dpkg", "--print-architecture"}) {
							cancel()
						}
						if when == "packages" && slices.Contains(argv, "git") && slices.Contains(argv, "tar") {
							cancel()
							return outpost.Result{Code: 1}, true
						}
						return outpost.Result{}, false
					}
					guard := func(stage string) func(outpost.Facts) (string, error) {
						return func(outpost.Facts) (string, error) {
							if ctx.Err() != nil {
								t.Fatal("ran a guard after cancellation")
							}
							if when == stage {
								cancel()
							}
							return "", nil
						}
					}
					f.Package("tar", "1")
					extra := component(outpost.AptPackages("tar"), outpost.Unless(outpost.Unless(job("operation"), guard("last")), guard("guard")))
					var out, diag bytes.Buffer
					code := cli.RunContext(ctx, nil, []string{command, format}, f, nil, &out, &diag, extra)
					if code != 1 || !strings.Contains(diag.String(), "context canceled") || len(f.Mutations()) != 0 {
						t.Fatalf("exit %d, diagnostic %q, mutations %v", code, diag.String(), f.Mutations())
					}
					if format == "--json" {
						var r reportContract
						if err := json.Unmarshal(out.Bytes(), &r); err != nil || r.Complete || r.ExitCode != code || r.PlanID != "" || r.FilesOnlyEligible || r.Summary != nil {
							t.Fatalf("invalid cancellation report: %v, complete %t, exit %d, ID %q", err, r.Complete, r.ExitCode, r.PlanID)
						}
					}
					for _, c := range f.Calls {
						if (when == "platform" || when == "packages") && c.Method == "DevQuery" {
							t.Fatal("queried developer after cancellation")
						}
					}
				})
			}
		}
	}
}

func TestPackageReportScopeAndFallback(t *testing.T) {
	f := systemtest.Workbench()
	f.Package("tar", "")
	f.Package("zip", "")
	demo := component(outpost.AptPackages("zip", "git", "tar"))
	guarded := func(outpost.Config) outpost.Component {
		r := outpost.Unless(outpost.AptPackages("guarded"), func(outpost.Facts) (string, error) { return "disabled", nil })
		return outpost.Component{Name: "disabled", Resources: []outpost.Resource{r}}
	}
	queries := func(want int) {
		t.Helper()
		var got [][]string
		for _, call := range f.Calls {
			if call.Method == "Query" && call.Args[0] == "dpkg-query" {
				if slices.Contains(call.Args, "guarded") {
					t.Fatal("queried behind a guard", call)
				}
				got = append(got, call.Args)
			}
		}
		if len(got) != want {
			t.Fatalf("want %d package queries, got %v", want, got)
		}
	}
	before := inspectJSON(t, f, []string{"plan"}, 0, true, demo, guarded)
	queries(1)
	if before.PlanID == "" || !slices.Equal(before.Resources[len(before.Resources)-2].RequestedPackages, []string{"zip", "tar"}) {
		t.Fatal(before)
	}
	inspectJSON(t, f, []string{"status", "disabled"}, 0, true, demo, guarded)
	queries(0)
	inspectJSON(t, f, []string{"status", "demo"}, 0, true, demo, guarded)
	queries(1)
	f.OnQuery = func(argv []string) (outpost.Result, bool) {
		return outpost.Result{Out: "git\tii \t1\n"}, slices.Contains(argv, "tar") && slices.Contains(argv, "make")
	}
	after := inspectJSON(t, f, []string{"plan"}, 0, true, demo, guarded)
	queries(3)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("incomplete batch changed the plan")
	}
	f.OnQuery, f.Calls = nil, nil
	f.Package("zip", "1")
	var diag bytes.Buffer
	code := cli.RunContext(t.Context(), nil, []string{"apply", "--yes", "--expect-plan", before.PlanID}, f, nil, io.Discard, &diag, demo, guarded)
	queries(2)
	if code != 1 || !strings.Contains(diag.String(), "plan changed") {
		t.Fatal(code, &diag)
	}
	for _, call := range f.Mutations() {
		if call.Method != "MkdirAll" && call.Method != "AcquireLock" {
			t.Fatal(call)
		}
	}
}

func TestReviewedApply(t *testing.T) {
	const path = "/etc/example.conf"
	extra := component(outpost.OwnedFile(path, "desired", 0644))
	review := func(f *systemtest.Fake) string {
		t.Helper()
		var out bytes.Buffer
		code := cli.RunContext(t.Context(), new("example"), []string{"plan", "--json", "--exit-code"}, f, nil, &out, &out, extra)
		var r reportContract
		if code != 10 || len(f.Mutations()) > 0 || json.Unmarshal(out.Bytes(), &r) != nil || !r.Complete || len(r.PlanID) != 64 ||
			strings.Contains(out.String(), testID) {
			t.Fatalf("review exit %d: %s", code, &out)
		}
		return r.PlanID
	}
	for _, change := range []string{"none", "replacement", "converged", "extra work", "image", "configuration", "machine", "initial keys"} {
		t.Run(change, func(t *testing.T) {
			f := claimedHost()
			if change == "initial keys" {
				delete(f.Accounts, "dev")
				delete(f.Nodes, "/home/dev")
				f.Nodes[paths.Config].Data += "create_developer = true\n"
				f.File(paths.AuthorizedKeys("/root"), systemtest.TestKey(), 0, 0600)
			}
			id := review(f)
			switch change {
			case "initial keys": // Same type and count, different key.
				f.Nodes[paths.AuthorizedKeys("/root")].Data = strings.TrimSuffix(systemtest.TestKey(), "A") + "B"
			case "replacement":
				f.File(path, "other", 0, 0644)
			case "converged":
				f.File(path, "desired", 0, 0644)
			case "extra work":
				f.Package("curl", "")
			case "image":
				f.Nodes[f.Binary].Data = "different build"
			case "configuration":
				f.Nodes[paths.Config].Data += "create_developer = true\n"
			case "machine":
				other := strings.Repeat("2", 32) + "\n"
				f.Nodes[idFile].Data, f.Nodes[claimFile].Data = other, "example "+other
			}
			var diag bytes.Buffer
			args := []string{"apply", "--compact", "--yes", "--expect-plan", id}
			code := cli.RunContext(t.Context(), new("example"), args, f, nil, io.Discard, &diag, extra)
			if change == "none" {
				if code != 0 || f.Nodes[path] == nil || f.Nodes[path].Data != "desired" {
					t.Fatalf("apply exit %d: %s", code, &diag)
				}
				return
			}
			if code != 1 || !strings.Contains(diag.String(), "plan changed") {
				t.Fatalf("changed plan exit %d: %s", code, &diag)
			}
			for _, call := range f.Mutations() {
				if call.Method != "MkdirAll" && call.Method != "AcquireLock" {
					t.Fatalf("changed plan reached %v", call)
				}
			}
		})
	}
}

func TestPlanIDRequiresTrustedPendingWork(t *testing.T) {
	f := systemtest.Workbench()
	if code, _, diag := run(f, "apply", "--yes"); code != 0 {
		t.Fatal(diag)
	}
	plan := []string{"plan", "--exit-code"}
	if r := inspectJSON(t, f, plan, 0, true); r.PlanID != "" {
		t.Fatal("converged plan has an ID")
	}
	f.Package("curl", "")
	f.Nodes[f.Binary].UID = 1000
	if r := inspectJSON(t, f, plan, 10, true); r.PlanID != "" {
		t.Fatal("untrusted plan has an ID")
	}
	f.Nodes[f.Binary].UID = 0
	f.Errors["ReadFile "+f.Binary] = io.ErrUnexpectedEOF
	inspectJSON(t, f, plan, 1, false)
}

func TestJSONDoctor(t *testing.T) {
	f := systemtest.Workbench()
	f.UID = 1000
	f.Script(outpost.Result{Out: "apt/stable,now 2.0 amd64 [installed]\nfoo/stable 2.0 amd64 [upgradable from: 1.0]\n"}, system.AptPending()...)
	full := inspectJSON(t, f, []string{"doctor", "--updates"}, 0, true)
	if full.Measurements["pending_updates"] != float64(1) || full.Measurements["failed_units"] != float64(0) ||
		full.Measurements["memory_some_avg60"] != float64(0) || full.Measurements["memory_full_avg60"] != float64(0) {
		t.Fatal(full.Measurements)
	}
	if len(full.Findings) != 20 || full.Findings[19]["title"] != "Pending updates" || full.Findings[19]["status"] != "warn" {
		t.Fatal(full)
	}
	r := inspectJSON(t, f, []string{"doctor"}, 0, true)
	if _, ok := r.Measurements["pending_updates"]; ok {
		t.Fatal("pending package count without opt-in")
	}
	if len(r.Findings) != 19 || r.Findings[0]["title"] != "Platform" || r.Findings[0]["message"] == "" ||
		r.Findings[4]["status"] != "unknown" || r.Findings[5]["status"] != "unknown" {
		t.Fatal(r)
	}
	f.File(paths.Config, "invalid = 'private-fixture'\n", 0, 0644)
	r = inspectJSON(t, f, []string{"doctor"}, 1, true)
	if len(r.Findings) != 19 || r.Findings[2]["status"] != "fail" || r.Findings[3]["status"] != "skip" {
		t.Fatal(r)
	}
	inspectJSON(t, f, []string{"doctor", "--config", "/missing"}, 2, false)
	f.Kernel = "darwin"
	r = inspectJSON(t, f, []string{"doctor"}, 3, false)
	if len(r.Findings) != 1 || r.Findings[0]["status"] != "fail" {
		t.Fatal(r)
	}
}

func TestDoctorWorkloadMeasurements(t *testing.T) {
	f := systemtest.Workbench()
	f.UID = 1000
	f.Free["/home"] = 0
	f.Used["/tmp"] = [2]int{89, -1}
	d := inspectJSON(t, f, []string{"doctor"}, 0, true)
	for key, want := range map[string]float64{
		"mem_available_kib": 1048576, "swap_total_kib": 0, "swap_free_kib": 0, "oom_kills_since_boot": 0,
		"cpu_some_avg60": 0, "io_some_avg60": 0, "io_full_avg60": 0,
		"inotify_max_user_watches": 524288, "inotify_max_user_instances": 128,
	} {
		if d.Measurements[key] != want {
			t.Errorf("%s = %v, want %v", key, d.Measurements[key], want)
		}
	}
	disks := d.Measurements["filesystems"].(map[string]any)
	if len(disks) != 4 || disks["/home"].(map[string]any)["available_bytes"] != float64(0) ||
		!reflect.DeepEqual(disks["/tmp"], map[string]any{"available_bytes": float64(1 << 29), "used_percent": float64(89)}) {
		t.Fatal(disks)
	}
	for _, path := range []string{paths.Meminfo, "/proc/vmstat", "/proc/pressure/io", "/proc/pressure/cpu",
		"/proc/sys/fs/inotify/max_user_instances"} {
		delete(f.Nodes, path)
	}
	delete(f.Free, "/home")
	d = inspectJSON(t, f, []string{"doctor"}, 0, true)
	for key := range d.Measurements {
		if key != "filesystems" && key != "memory_some_avg60" && key != "memory_full_avg60" && key != "failed_units" {
			t.Fatalf("unexpected measurement %s", key)
		}
	}
	if _, ok := d.Measurements["filesystems"].(map[string]any)["/home"]; ok {
		t.Fatal("unavailable home filesystem reported")
	}
}

func TestJSONInspection(t *testing.T) {
	f := systemtest.Workbench()
	f.File("/etc/demo", "private-fixture", 1000, 0644)
	guarded := outpost.Unless(outpost.RootFile("/etc/other", "private-fixture"), func(outpost.Facts) (string, error) {
		return "token=private-fixture\n" + systemtest.TestKey(), nil
	})
	f.File("/etc/update", "existing", 0, 0644)
	extra := component(outpost.OwnedFile("/etc/demo", "private-fixture", 0644), guarded,
		outpost.OwnedFile("/etc/update", "private-fixture", 0644))
	first := func(outpost.Config) outpost.Component { return outpost.Component{Name: "webapp"} }
	for _, command := range []string{"plan", "status"} {
		r := inspectJSON(t, f, []string{command, "--exit-code"}, 10, true, first, extra)
		rows := r.Resources
		if !slices.Equal(r.Extra, []string{"webapp", "demo"}) || len(rows) < 3 || rows[0].Component != "account" ||
			rows[0].State != "present" || !rows[len(rows)-3].Preserved || !rows[len(rows)-2].Skipped ||
			!strings.Contains(rows[len(rows)-2].Message, "[redacted]") || !rows[len(rows)-1].Replaces {
			t.Fatal(r)
		}
		inspectJSON(t, f, []string{command}, 0, true)
		inspectJSON(t, f, []string{command, "--config", "/missing"}, 2, false)
	}
}

func TestJSONPlanChangeScope(t *testing.T) {
	f := systemtest.Workbench()
	f.Package("jq", "")
	f.Package("curl", "")
	const masked = "sk-abcdefghijklmnop"
	f.Package(masked, "")
	f.File(jobPath, "private-fixture", 0, 0755)
	f.File("/etc/other", "foreign", 1000, 0644)
	extra := component(job("setup"), outpost.AptPackages(masked), outpost.OwnedFile("/etc/other", "private-fixture", 0644),
		outpost.RootFile("/etc/new", "private-fixture"), outpost.OwnedFile("/etc/token=private-fixture", "private-fixture", 0644))
	for _, command := range []string{"plan", "status"} {
		r := inspectJSON(t, f, []string{command, "--exit-code"}, 10, true, extra)
		var creates, replaces, packages, setups []string
		for _, row := range r.Resources {
			creates = append(creates, row.CreateFiles...)
			replaces = append(replaces, row.ReplaceFiles...)
			packages = append(packages, row.RequestedPackages...)
			if row.MayRunSetup {
				setups = append(setups, row.ID)
			}
		}
		if command == "status" {
			if len(creates)+len(replaces)+len(packages)+len(setups) != 0 {
				t.Fatal("plan details in status")
			}
		} else if !slices.Equal(creates, []string{jobPath + ".check", "/etc/new"}) ||
			!slices.Equal(replaces, []string{jobPath}) || !slices.Equal(packages, []string{"curl", "jq"}) ||
			!slices.Equal(setups, []string{"demo/job"}) {
			t.Fatalf("create %v, replace %v, request %v, setup %v", creates, replaces, packages, setups)
		}
	}
}

func TestJSONCheckAndAttempt(t *testing.T) {
	f := systemtest.Workbench()
	op := job("operation")
	op.Check = op.Body
	op.Body += "# private-fixture\n"
	factory := component(op)
	scriptCLI(t, f, factory, 0, "apply", "--yes")
	const start = "2026-01-01T00:00:00Z"
	for _, tc := range []struct {
		record, state, health string
		probe, code           int
	}{
		{"", "present", "healthy", 0, 0},
		{"0", "present", "healthy", 0, 0},
		{"0", "attention", "unhealthy", 1, 10},
		{"7", "attention", "healthy", 0, 10},
		{"7", "attention", "unhealthy", 1, 10},
		{"-", "attention", "healthy", 0, 10},
		{"private-fixture", "error", "healthy", 0, 1},
	} {
		if tc.record != "" {
			f.File(recordPath, start+" "+tc.record+"\n", 0, 0644)
		}
		f.Script(outpost.Result{Code: tc.probe, Out: "private-fixture", Err: "private-fixture"}, jobPath+".check")
		r := inspectJSON(t, f, []string{"status", "--exit-code"}, tc.code, tc.code != 1, factory)
		row := r.Resources[len(r.Resources)-1]
		probes := 0
		for _, call := range f.Calls {
			if call.Method == "ObserveScript" {
				probes++
			}
		}
		if row.ID != "demo/job" || row.ScriptKind != "operation" || row.As != "root" || row.State != tc.state || row.Check != tc.health || probes != 1 {
			t.Fatal(tc, row, probes)
		}
		if row.HistoryOnly != (tc.record == "7" && tc.health == "healthy") {
			t.Fatal(tc, row)
		}
		one := inspectJSON(t, f, []string{"status", "demo/job", "--exit-code"}, tc.code, tc.code != 1, factory)
		if r.Selector != "" || one.Selector != row.ID || len(one.Resources) != 1 || !reflect.DeepEqual(one.Resources[0], row) {
			t.Fatalf("single script report differs from full status: %+v, want %+v", one, row)
		}
		last := row.Last
		if tc.code == 1 {
			if last != nil {
				t.Fatal(last)
			}
			continue
		}
		if last == nil {
			t.Fatal("missing operation history")
		}
		switch tc.record {
		case "":
			if last.Started != "" || last.ExitCode != nil {
				t.Fatal(last)
			}
		case "-":
			if last.Started != start || last.ExitCode != nil {
				t.Fatal(last)
			}
		default:
			if last.Started != start || last.ExitCode == nil || strconv.Itoa(*last.ExitCode) != tc.record {
				t.Fatal(tc, last)
			}
		}
	}
	// A plan reads neither the operation's probe nor its malformed attempt.
	r := inspectJSON(t, f, []string{"plan", "--exit-code"}, 0, true, factory)
	if row := r.Resources[len(r.Resources)-1]; row.Check != "" || row.Last != nil || row.HistoryOnly {
		t.Fatal(row)
	}
	f.File(recordPath, start+" 7\n", 0, 0644)
	f.File(jobPath+".check", "private-fixture", 0, 0755)
	r = inspectJSON(t, f, []string{"status", "--exit-code"}, 10, true, factory)
	row := r.Resources[len(r.Resources)-1]
	if row.State != "pending" || !row.Replaces || row.HistoryOnly || row.Check != "unavailable" || row.Last == nil || row.Last.ExitCode == nil || *row.Last.ExitCode != 7 {
		t.Fatal(row)
	}
}

func TestHistoryOnlyRequiresUnobstructedInspection(t *testing.T) {
	f := systemtest.Workbench()
	s := job("operation")
	f.File(recordPath, "2026-01-01T00:00:00Z 1\n", 0, 0644)
	f.File(jobPath, s.Body, 0, 0755)
	check := func(r outpost.Resource, history bool) {
		t.Helper()
		report := inspectJSON(t, f, []string{"status", "demo/job", "--exit-code"}, 10, true, component(r))
		row := report.Resources[0]
		if row.State != "attention" || row.HistoryOnly != history || row.Last == nil {
			t.Fatal(row)
		}
	}
	check(s, true) // This operation has no probe.
	guard := func(outpost.Facts) (string, error) { return "Unavailable.", nil }
	check(outpost.Unless(s, guard), false)
	check(outpost.WaitFor(s, guard), false)
	f.File(jobPath, s.Body, 1000, 0755) // Foreign occupant.
	check(s, false)
	f.File(jobPath, s.Body, 0, 0755)
	s.Check = s.Body
	f.File(jobPath+".check", s.Check, 0, 0755)
	f.UID = 1000 // Cannot run the root probe.
	check(s, false)
}

func TestJSONWriteFailure(t *testing.T) {
	f := systemtest.Workbench()
	reader, writer := io.Pipe()
	reader.Close()
	var diag bytes.Buffer
	if code := cli.RunContext(t.Context(), nil, []string{"plan", "--json", "--exit-code"}, f, nil, writer, &diag); code != 1 || diag.Len() == 0 || len(f.Mutations()) > 0 {
		t.Fatal(code, diag.String(), f.Mutations())
	}
}

func TestJSONUnavailableProbe(t *testing.T) {
	f := systemtest.Workbench()
	setup := job("setup")
	f.File(jobPath, setup.Body, 0, 0755)
	f.File(jobPath+".check", setup.Check, 0, 0755)
	f.UID = 1000
	for _, command := range []string{"plan", "status"} {
		r := inspectJSON(t, f, []string{command, "--exit-code"}, 10, true, component(setup))
		row := r.Resources[len(r.Resources)-1]
		if row.ID != "demo/job" || row.Check != "unavailable" || row.Last != nil || row.Skipped ||
			row.As != "root" || row.ScriptKind != "setup" || r.Selector != "" || r.Resources[0].ScriptKind != "" {
			t.Fatal(row)
		}
		for _, call := range f.Calls {
			if call.Method == "ObserveScript" {
				t.Fatal("root probe ran as developer")
			}
		}
	}
}
