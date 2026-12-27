// Runs `info` on the agent VPS build, with jobs to report.
//
// scripts/facts.mjs copies this file into cmd/agent-outpost of the scratch copy, where it uses
// the build's own components and configuration. The simulated server has no systemd user manager,
// so the jobs below stand in for the answer of `outpost-job list --json`.
package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/testsupport"
)

const jobs = `{"schema": 1, "command": "list", "complete": true, "exit_code": 0, "jobs": [
	{"name": "whitespace", "job_id": "5b0e7c92d1f84a36a7c3e95f20d8b641", "state": "succeeded", "duration_ms": 1840, "peak_memory_bytes": 9437184, "failure": null},
	{"name": "tests", "job_id": "c81f3a6d07e94b52b6d09e4471fa2c38", "state": "running", "duration_ms": 95210, "peak_memory_bytes": 731906048, "failure": null}]}`

type agentHost struct{ *testsupport.Fake }

func (agentHost) ListDeveloperJobs(system.User) system.Result { return system.Result{Out: jobs} }

func TestWebsiteAgent(t *testing.T) {
	folder := os.Getenv("OUTPOST_FACTS_DIR")
	if folder == "" {
		t.Skip("set OUTPOST_FACTS_DIR")
	}
	const scripts = "/var/lib/outpost/scripts/"
	f := testsupport.FreshCloud()
	f.File("/proc/stat", "cpu  100 0\ncpu0 60 0\ncpu1 40 0\n", 0, 0444)
	f.Dir("/etc/outpost", 0, 0755)
	f.File("/etc/outpost/config.toml", codingBox, 0, 0644)
	for _, pkg := range strings.Fields("iproute2 python3-gi gir1.2-webkit-6.0 xvfb fonts-dejavu-core fonts-liberation tigervnc-standalone-server xauth openbox scrot xdotool") {
		f.Package(pkg, "")
	}
	for _, id := range []string{"user-manager/enable", "t3code/cli", "t3code/service"} {
		f.Script(outpost.Result{Code: 1}, scripts+id+".check")
	}
	f.Script(outpost.Result{}, scripts+"t3code/update.check")
	install := f.OnExecute
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		if argv[0] != scripts+"user-manager/enable" {
			return install(argv)
		}
		f.Script(outpost.Result{}, argv[0]+".check")
		return outpost.Result{}, nil
	}
	f.OnDevExecute = func(_ outpost.User, argv []string) (outpost.Result, error) {
		f.Script(outpost.Result{}, argv[0]+".check")
		return outpost.Result{}, nil
	}

	type result struct {
		Args   []string `json:"args"`
		User   string   `json:"user"`
		Exit   int      `json:"exit"`
		Stdout string   `json:"stdout"`
	}
	run := func(user string, args ...string) result {
		t.Helper()
		var out, diag bytes.Buffer
		code := cli.RunContext(t.Context(), nil, args, agentHost{f}, nil, &out, &diag, components("amd64")...)
		if code != 0 || diag.Len() != 0 {
			t.Fatal(args, code, out.String(), diag.String())
		}
		return result{args, user, code, out.String()}
	}
	run("root", "apply", "--yes")
	f.UID, f.Calls = f.Accounts["dev"].UID, nil
	list := map[string]result{"info-agent": run("dev", "info"), "info-agent-json": run("dev", "info", "--json")}
	if len(f.Mutations()) != 0 {
		t.Fatal("info changed the simulated host", f.Mutations())
	}
	data, err := json.Marshal(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "agent.json"), data, 0644); err != nil {
		t.Fatal(err)
	}
}
