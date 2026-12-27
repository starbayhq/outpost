// Reads facts about Outpost from Outpost itself.
//
// scripts/facts.mjs copies this file into internal/cli of a scratch copy of the pinned source
// and runs it there with `go test`. Everything happens in memory, on the simulated host that
// Outpost's own tests use. No command reaches the computer it runs on.
package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/version"
	"github.com/starbayhq/outpost/testsupport"
)

// The boolean settings in the order of the starter configuration. A plan is named after them,
// with 1 for on: 11111101 is the starter.
var switches = []string{
	"machine.create_developer", "shell.path_block", "agents.codex",
	"baseline.ssh", "baseline.firewall", "baseline.tuning", "baseline.tailscale",
	"docker.rootless",
}

func settings(developer string, on func(int) bool) string {
	text, table := fmt.Sprintf("schema_version = %d\n\n[machine]\ndeveloper = %q\n", version.ConfigSchemaVersion, developer), "machine"
	for i, path := range switches {
		name, key, _ := strings.Cut(path, ".")
		if name != table {
			text += "\n[" + name + "]\n"
			table = name
		}
		text += fmt.Sprintf("%s = %t\n", key, on(i))
	}
	return text
}

type result struct {
	Args   []string `json:"args"`
	User   string   `json:"user"`
	Exit   int      `json:"exit"`
	Stdout string   `json:"stdout"`
	Stderr string   `json:"stderr,omitempty"`
}

// The run ID in the name of a log is random. Everything else in the output stays as it is.
var logID = regexp.MustCompile(`(apply|run|upgrade)-([0-9]{8}T[0-9]{6}Z)-[A-Z2-7]{26}\.log`)

func call(f system.System, uid int, in io.Reader, args ...string) result {
	var out, diag bytes.Buffer
	code := cli.RunContext(context.Background(), nil, args, f, in, &out, &diag)
	user := "root"
	if uid != 0 {
		user = "dev"
	}
	clean := func(b bytes.Buffer) string { return logID.ReplaceAllString(b.String(), "$1-$2-<run-id>.log") }
	return result{args, user, code, clean(out), clean(diag)}
}

func write(t *testing.T, name string, value any) {
	t.Helper()
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(value); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("OUTPOST_FACTS_DIR"), name), b.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestWebsiteFacts(t *testing.T) {
	if os.Getenv("OUTPOST_FACTS_DIR") == "" {
		t.Skip("set OUTPOST_FACTS_DIR")
	}
	t.Run("facts", facts)
	t.Run("plans", plans)
	t.Run("transcripts", transcripts)
	t.Run("builder", builder)
}

func facts(t *testing.T) {
	starter, err := config.Starter("dev", true)
	if err != nil {
		t.Fatal(err)
	}
	// Turn one setting on at a time and see which field of the real Config changes.
	var values map[string]any
	if err := toml.Unmarshal([]byte(starter), &values); err != nil {
		t.Fatal(err)
	}
	type setting struct {
		Path    string `json:"path"`
		Type    string `json:"type"`
		Field   string `json:"field,omitempty"`
		Starter any    `json:"starter"`
	}
	settingsList := []setting{{"schema_version", "integer", "", version.ConfigSchemaVersion}, {"machine.developer", "string", "Developer", "dev"}}
	covered := map[string]bool{"Developer": true}
	for i, path := range switches {
		cfg, err := config.Parse([]byte(settings("dev", func(j int) bool { return i == j })))
		if err != nil {
			t.Fatal(path, err)
		}
		v, field := reflect.ValueOf(cfg), ""
		for n := range v.NumField() {
			if v.Field(n).Kind() == reflect.Bool && v.Field(n).Bool() {
				if field != "" {
					t.Fatal("one setting changed two fields", path)
				}
				field = v.Type().Field(n).Name
			}
		}
		table, key, _ := strings.Cut(path, ".")
		on, ok := values[table].(map[string]any)[key].(bool)
		if field == "" || !ok {
			t.Fatal("the starter or the schema has changed", path)
		}
		covered[field] = true
		settingsList = append(settingsList, setting{path, "boolean", field, on})
	}
	for n := range reflect.TypeOf(config.Config{}).NumField() {
		if name := reflect.TypeOf(config.Config{}).Field(n).Name; !covered[name] {
			t.Fatal("the schema has a setting the website doesn't know", name)
		}
	}

	// The general help names every command. Ask each of them for its own help.
	general := call(testsupport.New(), 0, nil, "--help")
	help := map[string]string{"": general.Stdout}
	for _, row := range regexp.MustCompile(`(?m)^  ([a-z]+) {2,}\S`).FindAllStringSubmatch(general.Stdout, -1) {
		r := call(testsupport.New(), 0, nil, row[1], "--help")
		if r.Exit != 0 {
			t.Fatal(row[1], r)
		}
		// run keeps standard output for its script, so its help is on standard error.
		help[row[1]] = r.Stdout + r.Stderr
	}
	if general.Exit != 0 || help["info"] == "" || help["run"] == "" {
		t.Fatal("cannot read the commands from the general help", general)
	}

	type asset struct {
		URL       string            `json:"url"`
		SHA256    string            `json:"sha256"`
		Launchers map[string]string `json:"launchers"`
	}
	type tool struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Format  string `json:"format"`
		AMD64   asset  `json:"amd64"`
		ARM64   asset  `json:"arm64"`
	}
	var tools []tool
	for _, name := range []string{"mise", "tree-sitter", "gh", "rex", "codex"} {
		x, ok := components.WorkbenchTool(config.Config{Codex: true}, name)
		if !ok {
			t.Fatal("no tool", name)
		}
		tools = append(tools, tool{x.Name, x.Version, x.Format,
			asset{x.AMD64.URL, x.AMD64.SHA256, x.AMD64.Launchers}, asset{x.ARM64.URL, x.ARM64.SHA256, x.ARM64.Launchers}})
	}

	type problem struct {
		TOML    string `json:"toml"`
		Problem string `json:"problem"`
	}
	var problems []problem
	for _, text := range []string{
		"", "schema_version = 1\n", "schema_version = 2\n[machine]\ndeveloper = \"dev\"\n",
		"schema_version = \"1\"\n[machine]\ndeveloper = \"dev\"\n",
		"schema_version = 1\n[machine]\ndeveloper = \"root\"\n", "schema_version = 1\n[machine]\ndeveloper = \"Dev\"\n",
		"schema_version = 1\n[machine]\ndeveloper = 7\n",
		"schema_version = 1\n[machine]\ndeveloper = \"dev\"\n[baseline]\nshh = true\n",
		"schema_version = 1\n[machine]\ndeveloper = \"dev\"\n[baseline]\nssh = \"yes\"\n",
		"schema_version = 1\n[machine]\ndeveloper = \"dev\"\n[backup]\nenabled = true\n",
		"schema_version = 1\ndocker = true\n[machine]\ndeveloper = \"dev\"\n",
		"schema_version = 1\n[machine\ndeveloper = \"dev\"\n",
	} {
		if _, err := config.Parse([]byte(text)); err != nil {
			problems = append(problems, problem{text, err.Error()})
		} else {
			t.Fatal("this configuration should be refused", text)
		}
	}

	host := testsupport.FreshCloud()
	call(host, 0, nil, "init", "--developer", "dev")
	var report struct {
		Findings []struct{ Title string }
	}
	if err := json.Unmarshal([]byte(call(host, 0, nil, "doctor", "--updates", "--json").Stdout), &report); err != nil {
		t.Fatal(err)
	}
	var findings []string
	for _, f := range report.Findings {
		findings = append(findings, f.Title)
	}
	var names []string
	for _, c := range components.All(config.Config{}) {
		names = append(names, c.Name)
	}

	write(t, "facts.json", map[string]any{
		"version": version.Version, "configSchema": version.ConfigSchemaVersion, "command": paths.Command,
		"starter": starter, "settings": settingsList, "problems": problems, "help": help,
		"components": names, "findings": findings, "tools": tools,
		"corePackages": distro.CorePackages(), "dockerPackages": distro.DockerPackages(),
		"platform": map[string]string{
			"id": distro.ID, "name": distro.Name, "release": distro.Release, "codename": distro.Codename,
			"stableArch": platform.StableArch, "experimentalArch": platform.ExperimentalArch, "init": platform.RequiredInit,
		},
		"paths": map[string]string{
			"config": paths.Config, "secrets": paths.Secrets, "state": paths.StateDir, "scripts": paths.Scripts,
			"logs": paths.Logs, "lock": paths.ApplyLock, "fdLink": paths.FDLink, "fdFind": paths.FDFind,
		},
		"exitCodes": map[string]int{
			"ok": apperr.OK, "failure": apperr.Failure, "invalid": apperr.Invalid,
			"unsupported": apperr.Unsupported, "locked": apperr.Locked, "pending": apperr.Pending,
		},
	})
}

type planRow struct {
	Component string `json:"component"`
	ID        string `json:"id"`
	State     string `json:"state"`
	Message   string `json:"message"`
}

// Every combination of the switches on the same fresh server.
func plans(t *testing.T) {
	all := map[string]any{}
	for n := range 1 << len(switches) {
		on := func(i int) bool { return n>>i&1 == 1 }
		name := ""
		for i := range switches {
			name += map[bool]string{true: "1", false: "0"}[on(i)]
		}
		f := testsupport.FreshCloud()
		f.Dir("/etc/outpost", 0, 0755)
		f.File(paths.Config, settings("dev", on), 0, 0644)
		f.Calls = nil
		r := call(f, 0, nil, "plan", "--json")
		var report struct {
			Complete  bool
			Resources []planRow
		}
		if err := json.Unmarshal([]byte(r.Stdout), &report); err != nil {
			t.Fatal(name, err, r)
		}
		if len(f.Mutations()) != 0 {
			t.Fatal("plan changed the simulated host", name, f.Mutations())
		}
		plan := map[string]any{"rows": report.Resources, "complete": report.Complete}
		if r.Stderr != "" {
			plan["stderr"] = r.Stderr
		}
		// Apply it as well, for the steps it leaves to the reader.
		done := call(f, 0, nil, "apply", "--yes")
		plan["applyExit"] = done.Exit
		if _, steps, ok := strings.Cut(done.Stdout, "Next steps for dev"); ok {
			plan["next"] = "Next steps for dev" + steps
		} else {
			plan["applyError"] = done.Stderr
		}
		all[name] = plan
	}
	write(t, "plans.json", all)
}

func transcripts(t *testing.T) {
	list := map[string]result{}
	host := testsupport.FreshCloud()
	// The pinned fake has no /proc/stat, where a server lists its CPUs. Give it two.
	host.File("/proc/stat", "cpu  100 0\ncpu0 60 0\ncpu1 40 0\n", 0, 0444)
	run := func(name string, args ...string) { list[name] = call(host, host.UID, nil, args...) }
	// A refused apply prints the whole plan again before the reason. Keep the reason.
	refused := func(name string, args ...string) {
		r := call(host, host.UID, nil, args...)
		if r.Exit == 0 || r.Stderr == "" {
			t.Fatal("this command should be refused", args)
		}
		r.Stdout = ""
		list[name] = r
	}
	answer := func(name, text string, args ...string) {
		host.Terminal = true
		list[name] = call(host, host.UID, bytes.NewBufferString(text), append(args, "--no-color")...)
		host.Terminal = false
	}

	run("version", "version")
	run("version-json", "version", "--json")
	run("plan-without-config", "plan")
	run("init", "init", "--developer", "dev")
	run("init-again", "init", "--developer", "dev")
	run("doctor", "doctor")
	run("doctor-json", "doctor", "--json")
	run("doctor-compact", "doctor", "--compact")
	run("plan", "plan")
	run("plan-exit-code", "plan", "--exit-code")
	run("plan-compact", "plan", "--compact")
	run("plan-json", "plan", "--json")
	run("status-pending-json", "status", "workbench", "--exit-code", "--json")
	run("operations", "operations")
	run("operations-json", "operations", "--json")
	refused("apply-without-terminal", "apply")
	refused("apply-stale-plan", "apply", "--yes", "--expect-plan", strings.Repeat("0", 64))
	answer("apply-declined", "n\n", "apply")
	answer("apply", "y\n", "apply")
	// The pinned fake enables the swapfile in /proc/swaps but leaves /proc/meminfo unchanged.
	swap := strings.Fields(host.Nodes["/proc/swaps"].Data)
	if len(swap) != 10 || swap[5] != "/swapfile" || swap[8] != "0" {
		t.Fatal("expected one unused swapfile after apply")
	}
	mem := host.Nodes[paths.Meminfo]
	for _, field := range []string{"SwapTotal", "SwapFree"} {
		mem.Data = strings.Replace(mem.Data, field+": 0 kB", field+": "+swap[7]+" kB", 1)
	}
	run("clean-plan", "plan")
	run("clean-plan-exit-code", "plan", "--exit-code")
	run("clean-plan-json", "plan", "--json")
	run("status-clean", "status")
	run("status-clean-compact", "status", "--compact")
	run("status-clean-json", "status", "--exit-code", "--json")
	run("status-component", "status", "docker")
	run("apply-again", "apply", "--compact")
	answer("status-interactive", "3\n4\n\n\nq\n", "status", "-i")
	run("doctor-after", "doctor")

	// The developer sees the same machine with fewer rights.
	host.UID = 1000
	run("developer-plan", "plan")
	run("developer-apply", "apply")
	run("developer-doctor", "doctor")
	run("info", "info")
	host.UID = 0

	// A secret, and a name the command refuses.
	list["secret"] = call(host, 0, bytes.NewBufferString("synthetic value\n"), "secret", "app-token")
	list["secret-empty"] = call(host, 0, bytes.NewBufferString(""), "secret", "app-token")
	run("secret-name", "secret", "App_Token")

	// A machine that wants attention.
	host.File(paths.Reboot, "*** System restart required ***\n", 0, 0644)
	host.Used["/"] = [2]int{91, 12}
	run("doctor-attention", "doctor", "--compact")
	delete(host.Nodes, paths.Reboot)

	// Someone else holds the lock.
	host.Errors["AcquireLock"] = system.ErrLocked
	run("apply-locked", "apply", "--yes")
	delete(host.Errors, "AcquireLock")

	// A tool upgrade, from the older release that Outpost's tests use.
	const before = "/opt/outpost/codex-0.9.0/bin/codex"
	for path := range host.Nodes {
		if strings.HasPrefix(path, "/opt/outpost/codex-") {
			delete(host.Nodes, path)
		}
	}
	host.Dir("/opt/outpost/codex-0.9.0", 0, 0755)
	host.Dir("/opt/outpost/codex-0.9.0/bin", 0, 0755)
	host.File(before, "", 0, 0755)
	host.Link("/usr/local/bin/codex", before)
	run("upgrade", "upgrade", "codex")
	run("upgrade-yes", "upgrade", "codex", "--yes")
	run("upgrade-again", "upgrade", "codex")
	run("upgrade-status", "status", "workbench", "--compact")
	run("upgrade-unknown", "upgrade", "neovim")

	// Refusals before anything is read from the host.
	run("unknown-command", "backup")
	run("unknown-option", "plan", "--force")
	run("status-unknown", "status", "cor")
	run("run-unknown", "run", "demo/job")

	// An invalid file, a missing file and another platform.
	host.File("/root/typo.toml", "schema_version = 1\n[machine]\ndeveloper = \"dev\"\n[baseline]\nshh = true\n", 0, 0644)
	run("invalid-config", "plan", "--config", "/root/typo.toml")
	run("missing-config", "doctor", "--config", "/root/missing.toml")
	arm := testsupport.FreshCloud()
	arm.Script(system.Result{Out: "arm64\n"}, "dpkg", "--print-architecture")
	list["unsupported"] = call(arm, 0, nil, "doctor")
	list["unsupported-plan"] = call(arm, 0, nil, "plan")
	list["experimental"] = call(arm, 0, nil, "doctor", "--allow-experimental-platform")

	// An account that is already there, without a key of its own.
	existing := testsupport.FreshCloud()
	existing.Account("dev", 1000, "/home/dev", "/bin/bash")
	existing.Dir("/etc/outpost", 0, 0755)
	existing.File(paths.Config, settings("dev", func(i int) bool { return switches[i] != "baseline.tailscale" }), 0, 0644)
	list["existing-account"] = call(existing, 0, nil, "plan", "--compact")

	// A firewall that somebody already turned on.
	enabled := testsupport.FreshCloud()
	enabled.Dir("/etc/outpost", 0, 0755)
	enabled.File(paths.Config, settings("dev", func(i int) bool {
		return switches[i] == "machine.create_developer" || switches[i] == "baseline.firewall"
	}), 0, 0644)
	enabled.Nodes["/etc/ufw/ufw.conf"].Data = "ENABLED=yes\n"
	list["firewall-enabled"] = call(enabled, 0, nil, "plan")

	// Root without a key: SSH hardening waits for a way back in.
	keyless := testsupport.FreshCloud()
	delete(keyless.Nodes, "/root/.ssh/authorized_keys")
	call(keyless, 0, nil, "init", "--developer", "dev")
	list["root-without-key"] = call(keyless, 0, nil, "plan", "--compact")

	write(t, "transcripts.json", list)
}

// Every file the configuration builder can write, checked by the parser in the program.
func builder(t *testing.T) {
	path := os.Getenv("OUTPOST_BUILDER_CASES")
	if path == "" {
		t.Skip("no cases from the builder")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		TOML      string          `json:"toml"`
		Developer string          `json:"developer"`
		On        map[string]bool `json:"on"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("the builder wrote no cases")
	}
	for _, c := range cases {
		cfg, err := config.Parse([]byte(c.TOML))
		if err != nil {
			t.Fatalf("%v\n%s", err, c.TOML)
		}
		want := config.Config{
			Developer: c.Developer, CreateDeveloper: c.On["machine.create_developer"], PathBlock: c.On["shell.path_block"],
			Codex: c.On["agents.codex"], Tailscale: c.On["baseline.tailscale"], DockerRootless: c.On["docker.rootless"],
			SSH: c.On["baseline.ssh"], Firewall: c.On["baseline.firewall"], Tuning: c.On["baseline.tuning"],
		}
		if cfg != want {
			t.Fatalf("got %+v, want %+v\n%s", cfg, want, c.TOML)
		}
	}
	write(t, "builder.json", map[string]int{"cases": len(cases)})
}
