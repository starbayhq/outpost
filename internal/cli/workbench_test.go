package cli_test

import (
	"bytes"
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
	"github.com/starbayhq/outpost/testsupport"
)

const baselineSwitches = "ssh=true\nfirewall=true\ntuning=true\n"

const vendorConfig = systemtest.Minimal + "[baseline]\ntailscale=true\n[docker]\nrootless=true\n"

func TestReadOnlyCommandEntryPoints(t *testing.T) {
	for _, host := range []struct {
		uid    int
		vendor bool
	}{{0, false}, {1000, false}, {0, true}} {
		for _, name := range []string{"doctor", "plan", "status"} {
			f := systemtest.Workbench()
			f.UID = host.uid
			if host.vendor {
				f.VendorHost()
				f.Dir("/etc/sysctl.d", 0, 0755)
				f.File("/proc/swaps", "Filename Type Size Used Priority\n", 0, 0444)
				f.Package("ufw", "")
				f.File("/root/.ssh/authorized_keys", systemtest.TestKey(), 0, 0600)
				f.Dir("/etc/ssh/sshd_config.d", 0, 0755)
				f.File(paths.Config, strings.Replace(vendorConfig, "[baseline]\n", "[baseline]\n"+baselineSwitches, 1), 0, 0644)
			}
			opts := []string{"--config", paths.Config, name}
			if name != "doctor" {
				opts = append(opts, "--exit-code")
			}
			code, out, msg := run(f, opts...)
			want, report := 10, "workbench/home:projects"
			if host.vendor {
				report = "pending  docker/mask:docker.service"
			}
			if host.vendor && name != "doctor" {
				for _, id := range []string{"ssh", "apt-packages:ufw", "firewall", "swap", "sysctl"} {
					if !strings.Contains(out, "pending  baseline/"+id) {
						t.Fatalf("%s missing baseline/%s\n%s", name, id, out)
					}
				}
			}
			if name == "doctor" {
				want, report = 0, "Reboot"
			}
			if code != want || msg != "" || !strings.Contains(out, report) || len(f.Mutations()) != 0 {
				t.Fatalf("%s %+v: exit %d, writes %v\n%s%s", name, host, code, f.Mutations(), out, msg)
			}
		}
	}
}

func TestDoctorConfigAtCommandBoundary(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		prepare  func(*systemtest.Fake)
		code     int
		messages []string
	}{
		{"bad content", []string{"--config", paths.Config}, func(f *systemtest.Fake) {
			f.File(paths.Config, systemtest.Minimal+"unknown=true\n[agents]\nclaude_code=false\n", 0, 0644)
		}, 1, []string{"fail", "machine.unknown", "agents.claude_code", "Reboot"}},
		{"implicit default absent", nil, func(f *systemtest.Fake) { delete(f.Nodes, paths.Config) }, 0, []string{"skip", paths.Command + " init", "Reboot"}},
		{"explicit default absent", []string{"--config=" + paths.Config}, func(f *systemtest.Fake) { delete(f.Nodes, paths.Config) }, 2, []string{"--config"}},
		{"explicit unreadable", []string{"--config", paths.Config}, func(f *systemtest.Fake) { f.Errors["ReadFile "+paths.Config] = fs.ErrPermission }, 2, []string{"--config"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Workbench()
			tc.prepare(f)
			code, out, msg := run(f, append([]string{"doctor"}, tc.args...)...)
			if code != tc.code || len(f.Mutations()) != 0 {
				t.Fatalf("exit %d, writes %v\n%s%s", code, f.Mutations(), out, msg)
			}
			for _, want := range tc.messages {
				if !strings.Contains(out+msg, want) {
					t.Errorf("missing %q in %s%s", want, out, msg)
				}
			}
		})
	}
}

func TestPlatformAndInputFailuresBeforeWrites(t *testing.T) {
	for _, name := range []string{"init", "doctor", "plan", "status", "apply"} {
		f := systemtest.New()
		f.Kernel = "darwin"
		code, out, msg := run(f, name)
		if code != 3 || !strings.Contains(strings.ToLower(out+msg), "unsupported platform") || len(f.Mutations()) != 0 {
			t.Fatal(name, code, out, msg, f.Mutations())
		}
	}
	for _, name := range []string{"init", "apply"} {
		for _, pid := range []string{"init", ""} {
			f := systemtest.Workbench()
			f.File(paths.PIDOne, pid, 0, 0444)
			code, out, msg := run(f, name)
			if code != 3 || !strings.Contains(out+msg, "PID 1") || len(f.Mutations()) != 0 {
				t.Fatal(name, pid, code, out, msg, f.Mutations())
			}
		}
	}
	for _, name := range []string{"plan", "status", "apply"} {
		for _, src := range []string{"absent", "invalid"} {
			f := systemtest.Workbench()
			if src == "absent" {
				delete(f.Nodes, paths.Config)
			} else {
				f.File(paths.Config, "schema_version = false\n", 0, 0644)
			}
			code, out, msg := run(f, name, "--config", paths.Config)
			if src == "absent" && !strings.Contains(msg, "Run "+paths.Command+" init") {
				t.Fatal(name, msg)
			}
			if code != 2 || msg == "" || len(f.Mutations()) != 0 {
				t.Fatal(name, src, code, out, msg, f.Mutations())
			}
		}
	}
	for _, tc := range []struct {
		name  string
		setup func(*systemtest.Fake)
	}{
		{"not root", func(f *systemtest.Fake) { f.UID = 1000 }},
		{"untrusted executable", func(f *systemtest.Fake) { f.Nodes[f.Binary].UID = 1000 }},
		{"untrusted target of config symlink", func(f *systemtest.Fake) {
			f.File("/home/dev/config.toml", systemtest.Minimal, 1000, 0644)
			f.Link(paths.Config, "/home/dev/config.toml")
		}},
		{"writable parent", func(f *systemtest.Fake) { f.Dir("/etc/outpost", 0, 0775) }},
		{"unsafe log directory", func(f *systemtest.Fake) { f.Dir(paths.Logs, 1000, 0750) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Workbench()
			tc.setup(f)
			code, out, msg := run(f, "apply", "--yes")
			if code != 1 || msg == "" || len(f.Mutations()) != 0 {
				t.Fatal(code, out, msg, f.Mutations())
			}
		})
	}
}

func TestDeveloperCanReachHome(t *testing.T) {
	for _, mode := range []fs.FileMode{0700, 0750, 0711, 0755} {
		f := testsupport.FreshCloud()
		f.File(paths.Config, systemtest.Minimal+"create_developer=true\n", 0, 0644)
		f.Dir("/home", 0, mode)
		wantDoctor, wantPlan := 0, 10
		if mode&0001 == 0 {
			wantDoctor, wantPlan = 1, 1
		}
		d, _, _ := run(f, "doctor")
		p, _, _ := run(f, "plan", "--exit-code")
		if d != wantDoctor || p != wantPlan || len(f.Mutations()) != 0 {
			t.Errorf("new account under /home mode %04o: doctor %d, plan %d", mode, d, p)
		}
	}
	for _, missing := range []bool{true, false} {
		f := systemtest.Workbench()
		if code, _, diag := run(f, "apply", "--yes"); code != 0 {
			t.Fatal(diag)
		}
		if missing {
			delete(f.Nodes, "/home/dev")
		} else {
			f.Dir("/home", 0, 0750)
		}
		f.Calls = nil
		for _, cmd := range []string{"plan", "status"} {
			if code, _, diag := run(f, cmd, "--exit-code"); code != 1 || !strings.Contains(diag, "home") || len(f.Mutations()) != 0 {
				t.Errorf("%s with missing=%t: exit %d, %s", cmd, missing, code, diag)
			}
		}
	}
}

func TestUnwritableHomeStopsBeforeInstallingTools(t *testing.T) {
	for _, args := range [][]string{{"plan", "--exit-code"}, {"apply", "--yes"}} {
		f := systemtest.Workbench()
		f.Dir("/home/dev", 0, 0755)
		code, _, diag := run(f, args...)
		if code != 1 || !strings.Contains(diag, "writable") {
			t.Fatalf("%v exit %d, %s", args, code, diag)
		}
		for _, c := range f.Mutations() {
			if c.Method == "InstallTool" || c.Method == "DevRun" {
				t.Fatal(c)
			}
		}
	}
}

func TestApplyConfirmationAndLock(t *testing.T) {
	for _, tc := range []struct {
		name, answer, detail string
		tty                  bool
	}{
		{"piped yes", "yes\n", "Review " + paths.Command + " plan, then run apply --yes", false},
		{"terminal declines", "no\n", "declined", true},
		{"terminal EOF", "", "declined", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Workbench()
			f.Terminal = tc.tty
			var out, msg bytes.Buffer
			code := cli.RunContext(context.Background(), nil, []string{"apply"}, f, bytes.NewBufferString(tc.answer), &out, &msg)
			if code != 1 || !strings.Contains(msg.String(), tc.detail) || !strings.Contains(out.String(), "pending") {
				t.Fatal(code, out.String(), msg.String())
			}
			for _, c := range f.Mutations() {
				if c.Method != "MkdirAll" && c.Method != "AcquireLock" {
					t.Fatal("unexpected operation before approval", c)
				}
			}
		})
	}
	f := systemtest.Workbench()
	f.Dir(paths.StateDir, 0, 0755)
	lock, err := f.AcquireLock(paths.ApplyLock)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	f.Calls = nil
	for _, args := range [][]string{{"--yes", "apply"}, {"apply", "--compact", "--yes"}} {
		code, out, msg := run(f, args...)
		if code != 4 || !strings.Contains(msg, "lock") || strings.Contains(out, "pending") {
			t.Fatal(code, out, msg)
		}
	}
	for _, c := range f.Calls {
		if c.Method == "InstallTool" || c.Method == "NewLog" || c.Method == "DevRun" {
			t.Fatal("contending apply proceeded", c)
		}
	}
}

func TestPromptColorPreservesDefaultDecline(t *testing.T) {
	for _, plain := range []bool{false, true} {
		f := systemtest.Workbench()
		f.Terminal = true
		args := []string{"apply"}
		if plain {
			args = append(args, "--no-color")
		}
		var out, diag bytes.Buffer
		in := bytes.NewBufferString("\nnext line\n")
		code := cli.RunContext(context.Background(), nil, args, f, in, &out, &diag)
		if code != 1 || !strings.Contains(diag.String(), "declined") || in.String() != "next line\n" {
			t.Fatalf("confirmation changed: exit %d, input %q, diagnostic %q", code, in.String(), diag.String())
		}
		want := "Apply these changes? [y/N]"
		if !plain {
			want = "\x1b[1;36m" + want + "\x1b[0m"
		}
		if !strings.HasSuffix(out.String(), want+"\n") || strings.Contains(diag.String(), "\x1b[1;31m") == plain {
			t.Fatalf("prompt or error missing in plain=%t mode", plain)
		}
	}
}

func TestApplyAndStatelessRepeat(t *testing.T) {
	for _, withSwitches := range []bool{false, true} {
		f := systemtest.Workbench()
		f.Terminal = true
		delete(f.Nodes, paths.AuthorizedKeys("/home/dev"))
		if withSwitches {
			f.File(paths.Config, systemtest.Minimal+"[shell]\npath_block=true\n[agents]\ncodex=true\n", 0, 0644)
		}
		f.File("/home/dev/projects/keep.txt", "keep me", 1000, 0600)
		f.Dir("/home/dev/projects", 1000, 0755)
		code, plan, msg := run(f, "plan")
		if code != 0 || msg != "" || !strings.Contains(plan, "a second SSH login") || len(f.Mutations()) != 0 ||
			strings.Contains(plan, "docker") || strings.Contains(plan, "baseline") {
			t.Fatal(code, plan, msg, f.Mutations())
		}
		for _, id := range []string{"workbench/tool:codex", "workbench/home:.bashrc"} {
			if strings.Contains(plan, id) != withSwitches {
				t.Fatal(id, plan)
			}
		}
		var out, stderr bytes.Buffer
		code = cli.RunContext(context.Background(), nil, []string{"apply"}, f, bytes.NewBufferString("yes\n"), &out, &stderr)
		if code != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), "Apply these changes?") || strings.Contains(out.String(), "Next steps in the root session") {
			t.Fatal(code, out.String(), stderr.String())
		}
		for _, next := range []string{"mise install", "mise exec -- node --version", "nvim", "git config --global --edit", "rex version", "Rex client over SSH"} {
			if !strings.Contains(out.String(), next) {
				t.Error(next, out.String())
			}
		}
		if strings.Contains(out.String(), "codex login") != withSwitches || strings.Contains(out.String(), "codex --version") != withSwitches {
			t.Fatal(out.String())
		}
		var logs []string
		for _, c := range f.Mutations() {
			if c.Method == "NewLog" {
				logs = append(logs, c.Args[0])
			}
		}
		if len(logs) != 1 || !strings.Contains(out.String(), logs[0]) || !strings.Contains(f.Nodes[logs[0]].Data, "mkdir") {
			t.Fatal("missing command log", logs, out.String())
		}
		for _, cmd := range []string{"plan", "status", "apply"} {
			f.Calls = nil
			opts := []string{cmd, "--exit-code"}
			if cmd == "apply" {
				opts = []string{"apply", "--yes"}
			}
			code, report, err := run(f, opts...)
			if code != 0 || err != "" || !strings.Contains(report, "No managed changes.") || !strings.Contains(report, "a second SSH login") {
				t.Fatal(cmd, code, report, err)
			}
			if cmd != "apply" {
				if len(f.Mutations()) != 0 {
					t.Fatal(f.Mutations())
				}
				continue
			}
			if strings.Contains(report, "Next steps") {
				t.Fatal("repeated the next steps", report)
			}
			for _, c := range f.Mutations() {
				if c.Method == "NewLog" {
					logs = append(logs, c.Args[0])
				}
				if slices.Contains([]string{"DevRun", "InstallTool", "Execute", "SymlinkAtomic", "WriteFileAtomic", "CreateAuthorizedKeys"}, c.Method) {
					t.Fatal("unnecessary change", c)
				}
			}
		}
		if len(logs) != 2 || logs[0] == logs[1] || f.Nodes["/home/dev/projects/keep.txt"].Data != "keep me" {
			t.Fatal("log collision or changed existing file", logs)
		}
	}
}

func TestForeignFDAndLinkedBashrcPreserveFilesAndConverge(t *testing.T) {
	f := systemtest.Workbench()
	f.File(paths.Config, systemtest.Minimal+"[shell]\npath_block=true\n", 0, 0644)
	const bashrc, target, projects = "/home/dev/.bashrc", "/home/dev/bash.local", "/home/dev/projects"
	f.File(paths.FDLink, "existing fd", 0, 0755)
	f.File(target, "# developer preferences\n", 1000, 0640)
	f.Link(bashrc, target)
	original := map[string]systemtest.Node{paths.FDLink: *f.Nodes[paths.FDLink], bashrc: *f.Nodes[bashrc], target: *f.Nodes[target]}

	for _, step := range []struct {
		cmd, flag string
		code      int
	}{
		{"plan", "--exit-code", 10}, {"apply", "--yes", 0},
		{"plan", "--exit-code", 0}, {"status", "--exit-code", 0},
	} {
		f.Calls = nil
		code, out, msg := run(f, step.cmd, step.flag)
		if code != step.code || msg != "" {
			t.Fatalf("%s returned %d\n%s%s", step.cmd, code, out, msg)
		}
		for _, want := range []string{"present  core/symlink:" + paths.FDLink, "present  workbench/home:.bashrc", "As the developer, add these lines", "export PATH"} {
			if !strings.Contains(out, want) {
				t.Errorf("%s omitted %q\n%s", step.cmd, want, out)
			}
		}
		for path, want := range original {
			if got := f.Nodes[path]; got == nil || *got != want {
				t.Fatalf("%s changed %s", step.cmd, path)
			}
		}
		dir := f.Nodes[projects]
		if step.code == 10 && dir != nil || step.code == 0 && (dir == nil || !dir.Mode.IsDir() || dir.UID != 1000) {
			t.Fatalf("unexpected projects directory after %s: %+v", step.cmd, dir)
		}
		if step.cmd != "apply" && len(f.Mutations()) != 0 {
			t.Fatalf("%s attempted mutations: %v", step.cmd, f.Mutations())
		}
	}
}

func TestExperimentalFlagAtEntry(t *testing.T) {
	f := systemtest.Workbench()
	f.Script(system.Result{Out: "arm64\n"}, "dpkg", "--print-architecture")
	code, _, _ := run(f, "plan")
	if code != 3 {
		t.Fatal(code)
	}
	code, out, msg := run(f, "--allow-experimental-platform", "plan", "--exit-code")
	if code != 10 || !strings.Contains(out, "workbench") || len(f.Mutations()) != 0 {
		t.Fatal(code, out, msg, f.Mutations())
	}
}

func TestVendorNextSteps(t *testing.T) {
	f := systemtest.Workbench()
	f.VendorHost()
	f.File(paths.Config, strings.Replace(vendorConfig, "[baseline]\n", "[baseline]\nssh=true\n", 1), 0, 0644)
	code, out, msg := run(f, "apply", "--yes")
	if code != 0 || msg != "" || !strings.Contains(out, "  If Docker preparation succeeded and rootless setup is still needed, run dockerd-rootless-setuptool.sh install.\nNext steps in the root session\n"+
		"  Test a new SSH login from a second terminal before you close this session.\n"+
		"  If Tailscale is installed and you want to join, run tailscale up --accept-dns=false --accept-routes=false --ssh=false.") {
		t.Fatal(code, out, msg)
	}
	for _, c := range f.Mutations() {
		if c.Method == "Execute" && (strings.Contains(c.Args[0], "tailscale") || strings.Contains(c.Args[0], "dockerd")) {
			t.Fatal("root ran a developer or enrolment step", c)
		}
	}
	if code, out, msg = run(f, "status", "--exit-code"); code != 0 || !strings.Contains(out, "Nothing to change.") {
		t.Fatal(code, out, msg)
	}
}

func TestApplyWithoutDockerKeepsSSHReminder(t *testing.T) {
	for _, option := range []string{"[baseline]\nssh", "[baseline]\nfirewall", "create_developer"} {
		for _, args := range [][]string{{"apply", "--yes"}, {"apply", "--yes", "--compact"}} {
			f := testsupport.FreshCloud()
			if option != "create_developer" {
				f.Account("dev", 1000, "/home/dev", "/bin/bash")
			}
			f.File(paths.Config, systemtest.Minimal+option+"=true\n[docker]\nrootless=false\n", 0, 0644)
			code, out, msg := run(f, args...)
			if code != 0 || msg != "" || strings.Contains(out, "dockerd-rootless-setuptool.sh") ||
				!strings.HasSuffix(out, "Test a new SSH login from a second terminal before you close this session.\n") {
				t.Errorf("%s %v: exit %d\n%s%s", option, args, code, out, msg)
			}
		}
	}
}

func TestSkippedVendorSetupKeepsAdviceConditional(t *testing.T) {
	f := systemtest.Workbench()
	f.VendorHost()
	f.File(paths.Config, vendorConfig, 0, 0644)
	for _, name := range []string{"docker", "tailscale"} {
		f.File("/etc/apt/sources.list.d/"+name+".list", "deb x\n", 0, 0644)
	}
	code, out, msg := run(f, "apply", "--yes")
	if code != 0 || msg != "" || !strings.Contains(out, "If Docker preparation succeeded") ||
		!strings.Contains(out, "If Tailscale is installed") || strings.Contains(out, "Test a new SSH login") {
		t.Fatal(code, out, msg)
	}
}

func TestCompactReports(t *testing.T) {
	f := systemtest.Workbench()
	f.Free["/"] = 0
	code, full, _ := run(f, "doctor")
	_, summary, found := strings.Cut(full, "\nSummary")
	got, report, msg := run(f, "--compact", "doctor")
	if code != 1 || got != code || msg != "" || !found || !strings.HasSuffix(report, "\nSummary"+summary) ||
		strings.Contains(report, "  pass ") || !strings.Contains(report, "  fail     Disk") || len(f.Mutations()) != 0 {
		t.Fatal(got, report, msg, f.Mutations())
	}
	f.Free["/"] = 10 << 30
	code, plan, msg := run(f, "plan", "--compact", "--exit-code")
	if code != 10 || msg != "" || !strings.Contains(plan, "SHA-256") || strings.Contains(plan, "  present ") ||
		strings.Contains(plan, "\nworkbench\n") || len(f.Mutations()) != 0 {
		t.Fatal(code, plan, msg, f.Mutations())
	}
	code, report, msg = run(f, "apply", "--compact", "--yes")
	if code != 0 || msg != "" || !strings.HasPrefix(report, plan+"Command log: ") ||
		strings.Count(report, "Applying workbench ") != 1 || !strings.HasSuffix(report, "..\n") || strings.Contains(report, "Next steps") {
		t.Fatal(code, report, msg)
	}
	f.Calls = nil
	code, report, msg = run(f, "status", "--compact", "--exit-code")
	if code != 0 || report != "Nothing to change.\n" || msg != "" || len(f.Mutations()) != 0 {
		t.Fatal(code, report, msg, f.Mutations())
	}
}
