package cli_test

import (
	"bytes"
	"context"
	"io/fs"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func run(s system.System, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	n := cli.RunContext(context.Background(), nil, args, s, nil, &stdout, &stderr)
	return n, stdout.String(), stderr.String()
}

func TestInvalidCompiledCommandName(t *testing.T) {
	original := paths.Command
	t.Cleanup(func() { paths.Command = original })
	for _, name := range []string{"", "-tool", "Ops", "bad/name", "two words", "bad\nname", strings.Repeat("x", 64)} {
		paths.Command = name
		for _, arg := range []string{"--help", "apply", "--unknown"} {
			f := systemtest.New()
			code, out, msg := run(f, arg)
			if code != apperr.Invalid || out != "" || msg != "Invalid command name compiled into this build.\n" || len(f.Calls) != 0 {
				t.Fatalf("name %q, arg %q: exit %d, stdout %q, stderr %q, calls %v", name, arg, code, out, msg, f.Calls)
			}
		}
	}
}

func TestPublicCommandsAndOptions(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 0, "Commands"}, {[]string{"--help"}, 0, "--no-color"}, {[]string{"--no-color", "version"}, 0, "0.1.0-dev"},
		{[]string{"-h"}, 0, "Usage: " + paths.Command + " <command> [options]"},
		{[]string{"run"}, 2, "See " + paths.Command + " run --help."},
		{[]string{"secret"}, 2, "See " + paths.Command + " secret --help."},
		{[]string{"init", "--help"}, 0, "--developer"}, {[]string{"doctor", "-h"}, 0, "--config PATH"},
		{[]string{"plan", "--help"}, 0, "--exit-code"}, {[]string{"--help", "status"}, 0, "--exit-code"}, {[]string{"--help", "apply"}, 0, "--yes"},
		{[]string{"status", "--help"}, 0, "check= shows current health and last= shows the most recent attempt"},
		{[]string{"status", "--help"}, 0, "[COMPONENT | COMPONENT/NAME]"}, {[]string{"status", "demo/job"}, 2, "Unknown script"},
		{[]string{"status", "cor", "--json"}, 2, "Unknown component"}, {[]string{"status", "core*"}, 2, "Unknown component"},
		{[]string{"status", "core", "--json", "--compact"}, 2, "either"},
		{[]string{"apply", "--help"}, 0, "--compact"}, {[]string{"version", "--compact"}, 2, "--compact belongs"},
		{[]string{"apply", "--yes", "--expect-plan", "short"}, 2, "one plan ID"},
		{[]string{"apply", "--expect-plan=" + strings.Repeat("a", 64)}, 2, "requires apply --yes"},
		{[]string{"upgrade", "gh", "--yes", "--expect-plan", strings.Repeat("a", 64)}, 2, "requires apply --yes"},
		{[]string{"apply", "--yes", "--expect-plan", strings.Repeat("a", 64), "--expect-plan", strings.Repeat("b", 64)}, 2, "one plan ID"},
		{[]string{"run", "demo/job", "--compact"}, 2, "--compact belongs"},
		{[]string{"upgrade", "--help"}, 0, "codex"}, {[]string{"upgrade"}, 2, "See " + paths.Command + " upgrade --help."},
		{[]string{"upgrade", "../tool", "--yes"}, 2, "requires one"}, {[]string{"upgrade", "gh", "mise"}, 2, "Unexpected positional"},
		{[]string{"upgrade", "codex", "--exit-code"}, 2, "belongs to plan"},
		{[]string{"upgrade", "codex", "--latest", "--help"}, 0, "--latest"},
		{[]string{"upgrade", "codex", "--latest=other"}, 2, "Unknown option"},
		{[]string{"apply", "--latest"}, 2, "belongs to upgrade"}, {[]string{"plan", "--latest"}, 2, "belongs to upgrade"},
		{[]string{"operations", "--help"}, 0, "without inspecting the host"},
		{[]string{"info", "--help"}, 0, "jobs_status"},
		{[]string{"info", "--yes"}, 2, "--yes belongs"}, {[]string{"info", "--exit-code"}, 2, "--exit-code belongs"},
		{[]string{"info", "--updates"}, 2, "--updates belongs"}, {[]string{"info", "dev"}, 2, "Unexpected positional"},
		{[]string{"plan", "--help"}, 0, "--json"}, {[]string{"doctor", "--help"}, 0, "--json"},
		{[]string{"plan", "--files-only"}, 2, "belongs to apply"},
		{[]string{"apply", "--yes", "--files-only"}, 2, "expect-plan ID"},
		{[]string{"apply", "--help"}, 0, "--files-only"},
		{[]string{"apply", "--updates"}, 2, "belongs to doctor"},
		{[]string{"status", "--updates"}, 2, "belongs to doctor"},
		{[]string{"doctor", "--help"}, 0, "--updates"},
		{[]string{"status", "--help"}, 0, "--json"}, {[]string{"--json", "version"}, 0, `"status_selectors"`},
		{[]string{"version", "--help"}, 0, "version [--json]"}, {[]string{"--help"}, 0, "Use --json with version"},
		{[]string{"version", "--json", "--compact"}, 2, "either"}, {[]string{"version", "--json", "--exit-code"}, 2, "belongs to plan"},
		{[]string{"init", "--print", "--json"}, 2, "--json belongs"}, {[]string{"apply", "--yes", "--json"}, 2, "--json belongs"},
		{[]string{"secret", "demo", "--json"}, 2, "--json belongs"}, {[]string{"run", "demo/job", "--json"}, 2, "--json belongs"},
		{[]string{"upgrade", "gh", "--json"}, 2, "--json belongs"}, {[]string{"status", "--compact", "--json"}, 2, "either"},
		{[]string{"doctor", "--offline"}, 2, "Unknown option"},
		{[]string{"apply", "--lock-timeout=0"}, 2, "Unknown option"}, {[]string{"init", "--config=/other"}, 2, "--config"},
		{[]string{"--config", "/other", "version"}, 2, "--config"}, {[]string{"backup"}, 2, "Unknown command. See " + paths.Command + " --help."},
		{[]string{""}, 2, "Unknown command"}, {[]string{"run", "demo/job"}, 2, "Unknown operation"},
		{[]string{"doctor", "other"}, 2, "Unexpected positional"}, {[]string{"--config"}, 2, "requires a value"},
		{[]string{"init", "--developer="}, 2, "requires a value"}, {[]string{"--print", "doctor"}, 2, "belong to init"},
		{[]string{"doctor", "--exit-code"}, 2, "belongs to plan"}, {[]string{"--yes", "plan"}, 2, "belongs to apply"},
	} {
		f := systemtest.Ubuntu()
		n, out, msg := run(f, tc.args...)
		if n != tc.code || !strings.Contains(out+msg, tc.want) || (tc.code == 0 && msg != "") ||
			(tc.code != 0 && (out != "" || !strings.HasPrefix(msg, paths.Command+": "))) {
			t.Fatal(tc.args, n, out, msg)
		}
		if len(f.Calls) != 0 {
			t.Fatalf("help, plain version and rejected arguments need no host calls: %v made %v", tc.args, f.Calls)
		}
	}
}

func TestInitSelection(t *testing.T) {
	for _, tc := range []struct {
		name   string
		setup  func(*systemtest.Fake)
		args   []string
		want   string
		create bool
	}{
		{"explicit overrides sudo", func(f *systemtest.Fake) { f.Env["SUDO_USER"] = "unused" }, []string{"--developer", "dev"}, "dev", false},
		{"explicit missing", nil, []string{"--developer", "dev2"}, "dev2", true},
		{"explicit mapped existing UID", func(f *systemtest.Fake) { f.Account("dev", 501, "/home/dev", "/bin/bash") }, []string{"--developer", "dev"}, "dev", false},
		{"sudo user", func(f *systemtest.Fake) { f.Account("dev2", 1001, "/home/dev2", "/bin/bash"); f.UID = 1001 }, nil, "dev", false},
		{"invoking user", func(f *systemtest.Fake) { f.UID = 1000; f.Env["SUDO_USER"] = "root" }, nil, "dev", false},
		{"unique human", func(f *systemtest.Fake) {
			delete(f.Env, "SUDO_USER")
			delete(f.Accounts, "dev")
			f.Account("dev2", 59999, "/home/dev2", "/bin/bash")
			f.Account("service", 999, "/var/lib/service", "/bin/bash")
			f.Account("disabled", 1003, "/home/disabled", "/usr/sbin/nologin")
			f.Account("absent", 1004, "/absent", "/bin/bash")
			delete(f.Nodes, "/absent")
			f.Account("high", 60000, "/home/high", "/bin/bash")
		}, nil, "dev2", false},
		{"no humans", func(f *systemtest.Fake) { delete(f.Env, "SUDO_USER"); delete(f.Accounts, "dev") }, nil, "dev", true},
		{"two humans dev exists", func(f *systemtest.Fake) {
			delete(f.Env, "SUDO_USER")
			f.Account("ubuntu", 1001, "/home/ubuntu", "/bin/bash")
		}, nil, "dev", false},
		{"two humans dev missing", func(f *systemtest.Fake) {
			delete(f.Env, "SUDO_USER")
			delete(f.Accounts, "dev")
			f.Account("dev2", 1001, "/home/dev2", "/bin/bash")
			f.Account("ubuntu", 1002, "/home/ubuntu", "/bin/bash")
		}, nil, "dev", true},
		{"portable preview", func(f *systemtest.Fake) { f.Kernel = "darwin"; f.UID = 1000; clear(f.Accounts) }, []string{"--developer=dev"}, "dev", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			if tc.setup != nil {
				tc.setup(f)
			}
			code, out, err := run(f, append([]string{"init", "--print"}, tc.args...)...)
			c, e := config.Parse([]byte(out))
			if code != 0 || err != "" || e != nil || c.Developer != tc.want || c.CreateDeveloper != tc.create || !c.PathBlock || !c.Codex {
				t.Fatal(code, err, out, e)
			}
			if len(f.Mutations()) != 0 {
				t.Fatal(f.Mutations())
			}
			if f.UID == 0 {
				delete(f.Nodes, paths.Config)
				code, _, err := run(f, append([]string{"init"}, tc.args...)...)
				if code != 0 || err != "" || f.Nodes[paths.Config].Data != out {
					t.Fatal("written starter differs from preview", code, err)
				}
			}
		})
	}
}

func TestInitWritesOnceAndExplainsCreation(t *testing.T) {
	f := systemtest.Ubuntu()
	delete(f.Nodes, paths.Config)
	delete(f.Accounts, "dev")
	delete(f.Env, "SUDO_USER")
	code, out, err := run(f, "init")
	if code != 0 || err != "" || !strings.Contains(out, "~/.bashrc") || !strings.Contains(out, "Codex") || !strings.Contains(out, "second developer login") {
		t.Fatal(code, out, err)
	}
	file := f.Nodes[paths.Config]
	c, e := config.Parse([]byte(file.Data))
	if e != nil || !c.CreateDeveloper || c.Developer != "dev" || file.UID != 0 || file.Mode.Perm() != 0644 {
		t.Fatal(c, e, file)
	}
	if len(f.Mutations()) != 2 || f.Mutations()[0].Method != "MkdirAll" || f.Mutations()[1].Method != "WriteFileAtomic" {
		t.Fatal(f.Mutations())
	}
	f.Calls = nil
	code, out, err = run(f, "init", "--developer", "root")
	if code != 0 || !strings.Contains(out, "already exists") || file != f.Nodes[paths.Config] || len(f.Mutations()) != 0 {
		t.Fatal(code, out, err)
	}
}

func TestInitPreviewRefusesRedactedConfiguration(t *testing.T) {
	f := systemtest.Ubuntu()
	delete(f.Nodes, paths.Config)
	// This synthetic account name matches the output filter.
	name := "dev-sk-" + strings.Repeat("x", 16)
	code, out, stderr := run(f, "init", "--print", "--developer", name)
	if code != apperr.Invalid || out != "" ||
		stderr != paths.Command+": Cannot print the starter configuration without redacting it.\n" {
		t.Fatalf("preview returned %d, stdout length %d, stderr %q", code, len(out), stderr)
	}
	if writes := f.Mutations(); len(writes) != 0 {
		t.Fatalf("preview made %d writes", len(writes))
	}

	code, _, stderr = run(f, "init", "--developer", name)
	if code != 0 || stderr != "" {
		t.Fatalf("init exited %d: %s", code, stderr)
	}
	cfg, err := config.Parse([]byte(f.Nodes[paths.Config].Data))
	if err != nil || cfg.Developer != name {
		t.Fatal("init did not store the requested account in a usable configuration")
	}
}

func TestInitRefusals(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*systemtest.Fake)
		args  []string
		want  int
	}{
		{"root name", nil, []string{"--developer", "root"}, 2},
		{"root alias", func(f *systemtest.Fake) { f.Account("alias", 0, "/root", "/bin/bash") }, []string{"--developer", "alias"}, 2},
		{"invalid syntax", nil, []string{"--developer", "dev;command"}, 2},
		{"default path nonroot", func(f *systemtest.Fake) { f.UID = 1000 }, nil, 1},
		{"unknown account database", func(f *systemtest.Fake) { f.Errors["LookupUser dev"] = fs.ErrPermission }, nil, 1},
		{"unreadable parent", func(f *systemtest.Fake) { f.Errors["Lstat "+paths.Config] = fs.ErrPermission }, nil, 1},
		{"darwin", func(f *systemtest.Fake) { f.Kernel = "darwin" }, nil, 3},
		{"arm64", func(f *systemtest.Fake) { f.Script(system.Result{Out: "arm64"}, "dpkg", "--print-architecture") }, nil, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			delete(f.Nodes, paths.Config)
			if tc.setup != nil {
				tc.setup(f)
			}
			code, out, err := run(f, append([]string{"init"}, tc.args...)...)
			if code != tc.want || out != "" || err == "" || len(f.Mutations()) != 0 {
				t.Fatal(code, out, err, f.Mutations())
			}
		})
	}
}

func TestExistingDanglingLinkAndForeignFile(t *testing.T) {
	f := systemtest.Ubuntu()
	for _, link := range []bool{true, false} {
		if link {
			f.Link(paths.Config, "/absent")
		} else {
			f.File(paths.Config, "foreign data", 1000, 0600)
		}
		node := *f.Nodes[paths.Config]
		code, out, _ := run(f, "init")
		if code != 0 || !strings.Contains(out, "already exists") || *f.Nodes[paths.Config] != node || len(f.Mutations()) > 0 {
			t.Fatal(out)
		}
	}
}

func TestInitAtomicFailureAndRace(t *testing.T) {
	for _, test := range []struct {
		err  error
		code int
	}{{fs.ErrExist, 0}, {fs.ErrPermission, 1}} {
		f := systemtest.Ubuntu()
		delete(f.Nodes, paths.Config)
		f.Errors["WriteFileAtomic "+paths.Config] = test.err
		code, out, err := run(f, "init")
		if code != test.code || f.Nodes[paths.Config] != nil {
			t.Fatal(code, out, err)
		}
		if test.err == fs.ErrExist && !strings.Contains(out, "already exists") {
			t.Fatal(out)
		}
	}
}
