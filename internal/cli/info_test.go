package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
	"github.com/starbayhq/outpost/internal/version"
)

const (
	helperBody = "#!/bin/sh\n# private-fixture\n"
	oneJob     = `{"name":"ssh-test","state":"running","job_id":"11111111111111111111111111111111","extra":"private-fixture"}`
	twoJobs    = oneJob + `,{"name":"basic","state":"failed","job_id":"22222222222222222222222222222222"}`
	listStart  = `{"schema":1,"command":"list","complete":true,"exit_code":0,"jobs":[`
)

type jobHost struct {
	*systemtest.Fake
	queries []system.User
	result  system.Result
	cancel  context.CancelFunc
}

func (f *jobHost) ListDeveloperJobs(u system.User) system.Result {
	f.queries = append(f.queries, u)
	if f.cancel != nil {
		f.cancel()
	}
	return f.result
}

func infoHost() *jobHost {
	f := systemtest.Ubuntu()
	f.File(system.JobHelper, helperBody, 0, 0755)
	f.Terminal = true
	return &jobHost{Fake: f, result: system.Result{Out: listStart + twoJobs + `]}`}}
}

type snapshot struct {
	reportContract
	OS, Release, Architecture, Version, Actor string
	Systemd                                   bool `json:"systemd_pid1"`
	Trusted                                   bool `json:"trusted_inputs"`
	Tools                                     []struct {
		Name, State, Version string
		Capabilities         []string
	}
	JobsStatus  string `json:"jobs_status"`
	Jobs        []map[string]any
	Maintenance struct {
		Work   string
		Active *int   `json:"active_jobs"`
		Slice  string `json:"t3_agent_slice"`
		Reboot *bool  `json:"reboot_requested"`
	}
}

func (r snapshot) tool(name string) string {
	for _, item := range r.Tools {
		if item.Name == name {
			return strings.TrimSpace(item.State + " " + item.Version)
		}
	}
	return ""
}

func readInfo(t *testing.T, f *jobHost, extra ...func(outpost.Config) outpost.Component) snapshot {
	t.Helper()
	var out, diag bytes.Buffer
	code := cli.RunContext(t.Context(), nil, []string{"info", "--json"}, f, nil, &out, &diag, extra...)
	var r snapshot
	if err := json.Unmarshal(out.Bytes(), &r); err != nil || code != 0 || diag.Len() != 0 || r.Command != "info" || r.Schema != 1 ||
		!r.Complete || r.ExitCode != 0 || r.Version != version.Version || r.Extra == nil || r.Tools == nil || len(f.Mutations()) != 0 ||
		strings.Contains(out.String(), "private-fixture") || strings.Contains(out.String(), `\u001b`) {
		t.Fatal(err, code, out.String(), diag.String(), f.Mutations())
	}
	return r
}

func TestInfoStock(t *testing.T) {
	f := &jobHost{Fake: upgradeHost()}
	f.File("/usr/local/bin/mise", "independent", 1000, 0755)
	f.File(system.JobHelper, helperBody, 0, 0755)
	f.Free["/"] = 0
	f.File("/proc/stat", "cpu  100 20\ncpu0 80 0\ncpu3 20 20\nintr 12\n", 0, 0444)
	f.Used["/home"] = [2]int{40, 95}
	f.File("/proc/pressure/memory", "unavailable", 0, 0444)
	f.Calls = nil
	r := readInfo(t, f)
	if !r.Trusted || r.Actor != "root" || r.OS != "ubuntu" || r.Release != "26.04" || r.Architecture != "amd64" || !r.Systemd ||
		r.Measurements["online_cpus"] != float64(2) || r.Measurements["mem_total_kib"] != float64(2097152) ||
		len(r.Extra) != 0 || r.JobsStatus != "not_configured" || r.Jobs != nil || len(f.queries) != 0 || r.tool("outpost-job") != "" ||
		r.tool("codex") != "installed 0.9.0" || r.tool("mise") != "preserved" || r.Measurements["mem_available_kib"] != float64(1048576) ||
		r.Measurements["memory_some_avg60"] != nil || r.Measurements["cpu_some_avg60"] != float64(0) || len(r.Findings) == 0 {
		t.Fatalf("%+v", r)
	}
	queries := 0
	for _, call := range f.Calls {
		if call.Method == "Query" {
			queries++
			if !slices.Equal(call.Args, []string{"dpkg", "--print-architecture"}) {
				t.Fatal(call)
			}
		}
	}
	if queries != 1 || r.Findings[0]["title"] != "Disk" || r.Findings[0]["status"] != "fail" {
		t.Fatal(queries, r.Findings)
	}
}

func TestInfoDeveloperJobs(t *testing.T) {
	extra := component(outpost.JobHelper(helperBody), outpost.Unless(job("setup"), func(outpost.Facts) (string, error) {
		t.Fatal("info evaluated an unrelated guard")
		return "", nil
	}))
	for uid, actor := range map[int]string{0: "root", 1000: "developer"} {
		f := infoHost()
		f.UID = uid
		r := readInfo(t, f, extra)
		if r.Actor != actor || !r.Trusted || r.JobsStatus != "available" || len(r.Jobs) != 2 || r.tool("outpost-job") != "installed" ||
			!slices.Equal(r.Extra, []string{"demo"}) || !slices.Equal(f.queries, []system.User{f.Accounts["dev"]}) {
			t.Fatalf("%+v %v", r, f.queries)
		}
		for i, state := range []string{"running", "failed"} {
			if len(r.Jobs[i]) != 3 || r.Jobs[i]["state"] != state || len(r.Jobs[i]["job_id"].(string)) != 32 {
				t.Fatal(r.Jobs)
			}
		}
		for _, flag := range [][]string{{"info"}, {"info", "--no-color"}} {
			out, diag := scriptCLI(t, f, extra, 0, flag...)
			if strings.Contains(out, "\x1b") != (len(flag) == 1) || diag != "" || strings.Contains(out, "private-fixture") {
				t.Fatal(out, diag)
			}
			for _, row := range r.Jobs {
				if !strings.Contains(out, fmt.Sprintf("%s  %s", row["name"], row["job_id"])) {
					t.Fatal(out)
				}
			}
		}
		f.result.Out = listStart + `]}`
		if empty := readInfo(t, f, extra); empty.JobsStatus != "available" || empty.Jobs == nil || len(empty.Jobs) != 0 {
			t.Fatal(empty.Jobs)
		}
	}
}

func TestInfoJobDetails(t *testing.T) {
	extra := component(outpost.AgentHelper(system.JobHelper, helperBody, "expect-id", "check"))
	f := infoHost()
	f.result.Out = listStart + `
	{"name":"tests","state":"failed","job_id":"11111111111111111111111111111111","failure":{"reason":"oom-kill","message":"private-fixture"},"duration_ms":12500,"peak_memory_bytes":1572864},
	{"name":"exit","state":"failed","job_id":"22222222222222222222222222222222","failure":{"reason":"exit-code","exit_code":42}},
	{"name":"stopped","state":"failed","job_id":"33333333333333333333333333333333","failure":{"reason":"signal","signal":9}},
	{"name":"slow","state":"timeout","job_id":"44444444444444444444444444444444","failure":{"reason":"timeout"},"duration_ms":0,"peak_memory_bytes":null}]}`
	r := readInfo(t, f, extra)
	if len(f.queries) != 1 || len(r.Jobs) != 4 || r.Maintenance.Work != "no_activity_observed" ||
		r.Maintenance.Active == nil || *r.Maintenance.Active != 0 || r.Maintenance.Slice != "not_configured" {
		t.Fatal(r)
	}
	j := r.Jobs[3]
	if j["duration_ms"] != 12500.0 || j["peak_memory_bytes"] != 1572864.0 || j["failure"].(map[string]any)["reason"] != "oom-kill" ||
		r.Jobs[1]["duration_ms"] != 0.0 || r.Jobs[1]["peak_memory_bytes"] != nil {
		t.Fatal(r.Jobs)
	}
	out, diag := scriptCLI(t, f, extra, 0, "info", "--no-color")
	if diag != "" || strings.Contains(out, "private-fixture") {
		t.Fatal(out, diag)
	}
	for _, want := range []string{"expect-id, check", "out of memory", "12.5s", "peak 1.5 MiB", "exit 42", "signal 9"} {
		if !strings.Contains(strings.Join(strings.Fields(out), " "), want) {
			t.Fatal(want, out)
		}
	}
}

func TestInfoRejectsInvalidJobDetails(t *testing.T) {
	for _, detail := range []string{
		`"failure":{"reason":"private-fixture"}`, `"failure":{"reason":"timeout"}`,
		`"failure":{"reason":"signal"}`, `"failure":{"reason":"signal","signal":65}`, `"failure":{"reason":"exit-code","exit_code":256}`,
		`"failure":{"reason":"oom-kill","exit_code":2}`, `"duration_ms":-1`, `"peak_memory_bytes":"private-fixture"`,
	} {
		f := infoHost()
		f.result.Out = listStart + strings.Replace(twoJobs, `"state":"failed"`, `"state":"failed",`+detail, 1) + `]}`
		r := readInfo(t, f, component(outpost.JobHelper(helperBody)))
		if r.JobsStatus != "unavailable" || r.Jobs != nil || r.Maintenance.Active != nil || r.Maintenance.Work != "unknown" {
			t.Fatal(detail, r)
		}
	}
}

func TestInfoCapabilitiesRequireVerifiedContent(t *testing.T) {
	const path = "/usr/local/bin/outpost-workspace"
	for _, tc := range []struct {
		what, capability string
		edit             func(*jobHost)
	}{
		{"invalid label", "bad\nprivate-fixture", func(*jobHost) {}},
		{"different bytes", "handoff", func(f *jobHost) { f.Nodes[path].Data = "newer" }},
		{"untrusted config", "handoff", func(f *jobHost) { f.Nodes[paths.Config].UID = 1000 }},
	} {
		t.Run(tc.what, func(t *testing.T) {
			f := infoHost()
			f.File(path, helperBody, 0, 0755)
			tc.edit(f)
			r := readInfo(t, f, component(outpost.AgentHelper(path, helperBody, tc.capability)))
			if r.tool("outpost-workspace") == "" || len(f.queries) != 0 {
				t.Fatal(r)
			}
			for _, tool := range r.Tools {
				if len(tool.Capabilities) != 0 {
					t.Fatal(tool)
				}
			}
		})
	}
}

func TestInfoMaintenance(t *testing.T) {
	const events = "/sys/fs/cgroup/user.slice/user-1000.slice/user@1000.service/app.slice/app-t3code.slice/app-t3code-agents.slice/cgroup.events"
	t3 := func(outpost.Config) outpost.Component {
		s := job("setup")
		s.Name = "service"
		return outpost.Component{Name: "t3code", Resources: []outpost.Resource{s}}
	}
	helper := component(outpost.JobHelper(helperBody))
	for _, tc := range []struct{ data, slice, work string }{
		{"populated 1\nfrozen 0\n", "populated", "busy"},
		{"frozen 0\npopulated 0\n", "empty", "no_activity_observed"},
		{"populated 0\npopulated 1\n", "unknown", "unknown"},
		{"populated private-fixture\n", "unknown", "unknown"},
		{"frozen 0\n", "unknown", "unknown"},
		{"", "unknown", "unknown"},
	} {
		f := infoHost()
		f.UID = 1000
		f.result.Out = listStart + `]}`
		if tc.data != "" {
			f.File(events, tc.data, 0, 0444)
		}
		m := readInfo(t, f, helper, t3).Maintenance
		if m.Active == nil || *m.Active != 0 || m.Slice != tc.slice || m.Work != tc.work || m.Reboot == nil || *m.Reboot || len(f.queries) != 1 {
			t.Fatalf("%+v: %+v", tc, m)
		}
		if tc.slice == "populated" {
			var text bytes.Buffer
			code := cli.RunContext(t.Context(), nil, []string{"info", "--no-color"}, f, nil, &text, &text, helper, t3)
			if code != 0 || !strings.Contains(text.String(), "T3 agent processes present") || strings.Contains(text.String(), "work in progress") {
				t.Fatal(text.String())
			}
		}
	}
	f := infoHost()
	f.File(paths.Reboot, "", 0, 0644)
	stopping := strings.NewReplacer("ssh-test", "preview", "111", "333", "running", "stopping").Replace(oneJob)
	f.result.Out = listStart + stopping + "," + twoJobs + `]}`
	m := readInfo(t, f, helper, t3).Maintenance
	if m.Work != "busy" || m.Slice != "unknown" || m.Active == nil || *m.Active != 2 || m.Reboot == nil || !*m.Reboot {
		t.Fatal(m)
	}
	f.File(events, "populated 1\n", 0, 0444)
	f.Errors["Stat "+paths.Reboot] = fs.ErrPermission
	m = readInfo(t, f, t3).Maintenance
	if m.Work != "busy" || m.Active != nil || m.Reboot != nil {
		t.Fatal(m)
	}
	f.Nodes[paths.Config].UID = 1000
	f.Calls = nil
	m = readInfo(t, f, helper, t3).Maintenance
	if m.Work != "unknown" || m.Active != nil || m.Slice != "unknown" {
		t.Fatal(m)
	}
	for _, call := range f.Calls {
		if slices.Contains(call.Args, events) {
			t.Fatal(call)
		}
	}
}

func TestInfoPrioritizesLiveJobsWithoutTruncatingJSON(t *testing.T) {
	f := infoHost()
	extra := component(outpost.JobHelper(helperBody))
	var jobs []string
	for i := 9; i > 0; i-- {
		jobs = append(jobs, fmt.Sprintf(`{"name":"finished-%d","state":"succeeded","job_id":"%032x"}`, i, i))
	}
	f.result.Out = listStart + strings.Join(jobs, ",") + "," + twoJobs + `]}`
	r := readInfo(t, f, extra)
	if len(r.Jobs) != 11 || r.Jobs[0]["name"] != "ssh-test" || r.Jobs[1]["name"] != "basic" || r.Jobs[2]["name"] != "finished-1" {
		t.Fatal(r.Jobs)
	}
	out, _ := scriptCLI(t, f, extra, 0, "info", "--no-color")
	if !strings.Contains(out, "3 more jobs") || !strings.Contains(out, "ssh-test") || strings.Contains(out, "finished-7") || !strings.Contains(out, "1024 MiB available of 2048 MiB") {
		t.Fatal(out)
	}
}

func TestInfoWrapsLongJobNames(t *testing.T) {
	f := infoHost()
	for _, width := range []int{30, 31, 63} {
		name := strings.Repeat("x", width)
		f.result.Out = listStart + strings.Replace(oneJob, "ssh-test", name, 1) + `]}`
		out, _ := scriptCLI(t, f, component(outpost.JobHelper(helperBody)), 0, "info", "--no-color")
		sep := "  "
		if width > 30 {
			sep = "\n                "
		}
		if !strings.Contains(out, name+sep+strings.Repeat("1", 32)+"\n") {
			t.Fatal(out)
		}
	}
}

func TestInfoRequiresConfirmedHelper(t *testing.T) {
	for _, tc := range []struct {
		what, state string
		change      func(*jobHost)
	}{
		{"missing", "missing", func(f *jobHost) { delete(f.Nodes, system.JobHelper) }},
		{"content", "drifted", func(f *jobHost) { f.Nodes[system.JobHelper].Data = "other" }},
		{"mode", "drifted", func(f *jobHost) { f.Nodes[system.JobHelper].Mode = 0644 }},
		{"owned by developer", "preserved", func(f *jobHost) { f.Nodes[system.JobHelper].UID = 1000 }},
		{"parent", "unknown", func(f *jobHost) { f.Nodes["/usr/local/bin"].UID = 1000 }},
		{"untrusted config", "installed", func(f *jobHost) { f.Nodes[paths.Config].UID = 1000 }},
		{"untrusted executable", "installed", func(f *jobHost) { f.Nodes[f.Binary].Mode = 0777 }},
		{"different caller", "installed", func(f *jobHost) { f.UID = 1001 }},
		{"absent developer", "installed", func(f *jobHost) { delete(f.Accounts, "dev") }},
		{"no systemd", "installed", func(f *jobHost) { delete(f.Nodes, paths.PIDOne) }},
	} {
		t.Run(tc.what, func(t *testing.T) {
			f := infoHost()
			tc.change(f)
			r := readInfo(t, f, component(outpost.JobHelper(helperBody)))
			if len(f.queries) != 0 || r.JobsStatus != "unavailable" || r.Jobs != nil || r.tool("outpost-job") != tc.state || r.Trusted == strings.HasPrefix(tc.what, "untrusted") {
				t.Fatal(r, len(f.queries))
			}
		})
	}
	f := infoHost()
	r := readInfo(t, f, component(outpost.OwnedFile(system.JobHelper, helperBody, 0755)))
	if len(f.queries) != 0 || r.JobsStatus != "not_configured" || r.tool("outpost-job") != "" {
		t.Fatal(r)
	}
}

func TestInfoGuardUsesOnlyItsDeclaredQuery(t *testing.T) {
	f := infoHost()
	f.Script(system.Result{Out: "wait"}, "helper-check")
	guard := func(s outpost.Facts) (string, error) { return s.Query("helper-check").Out, nil }
	extra := func(cfg outpost.Config) outpost.Component {
		c := component(outpost.WaitFor(outpost.JobHelper(helperBody), guard))(cfg)
		c.Query = func(args []string) bool { return slices.Equal(args, []string{"helper-check"}) }
		return c
	}
	if r := readInfo(t, f, extra); r.tool("outpost-job") != "waiting" || len(f.queries) != 0 || r.Jobs != nil {
		t.Fatal(r)
	}
	if system.NewReadOnly(f).Query("helper-check").Code != -1 {
		t.Fatal("query policy escaped info")
	}
}

func TestInfoUnavailableList(t *testing.T) {
	ok := listStart + oneJob + `]}`
	for _, bad := range []system.Result{
		{Code: 1, Out: ok}, {Out: ok, Err: "private-fixture"}, {Out: ok + "private-fixture"},
		{Out: strings.Replace(ok, `"schema":1`, `"schema":2`, 1)},
		{Out: strings.Replace(ok, "list", "status", 1)},
		{Out: strings.Replace(ok, "true", "false", 1)},
		{Out: strings.Replace(ok, `"exit_code":0,`, "", 1)},
		{Out: strings.Replace(ok, "["+oneJob+"]", "null", 1)},
		{Out: strings.Replace(ok, "ssh-test", "--private-fixture", 1)},
		{Out: strings.Replace(ok, "running", "private-fixture", 1)},
		{Out: strings.Replace(ok, "111", "FFF", 1)},
		{Out: listStart + oneJob + "," + strings.Replace(oneJob, "ssh-test", "other", 1) + `]}`},
		{Out: listStart + oneJob + "," + strings.Replace(oneJob, "111", "aaa", 1) + `]}`},
	} {
		f := infoHost()
		f.result = bad
		if r := readInfo(t, f, component(outpost.JobHelper(helperBody))); r.JobsStatus != "unavailable" || r.Jobs != nil || len(f.queries) != 1 {
			t.Fatal(r, bad)
		}
	}
}

func TestInfoPreflightAndCancellation(t *testing.T) {
	f := infoHost()
	f.Script(system.Result{Out: "arm64\n"}, "dpkg", "--print-architecture")
	inspectJSON(t, f.Fake, []string{"info"}, 3, false)
	inspectJSON(t, f.Fake, []string{"info", "--allow-experimental-platform", "--config", "/missing"}, 2, false)
	inspectJSON(t, f.Fake, []string{"info", "--allow-experimental-platform", "--config", paths.Config}, 0, true)
	f = infoHost()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.cancel = cancel
	var out bytes.Buffer
	code := cli.RunContext(ctx, nil, []string{"info", "--json"}, f, nil, &out, io.Discard, component(outpost.JobHelper(helperBody)))
	var report snapshot
	if code == 0 || json.Unmarshal(out.Bytes(), &report) != nil || report.Complete || report.ExitCode != code || report.Jobs != nil || len(f.Mutations()) != 0 {
		t.Fatal(code, out.String())
	}
}
