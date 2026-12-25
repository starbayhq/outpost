package distro_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
	"github.com/starbayhq/outpost/testsupport"
)

func TestPort(t *testing.T) {
	f := testsupport.Workbench()
	run := func(want int, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		if code := testsupport.Run(args, f, nil, &out, &diag); code != want {
			t.Fatalf("%v exited %d, want %d\n%s%s", args, code, want, out.String(), diag.String())
		}
		return out.String() + diag.String()
	}
	var version struct{ Target map[string]string }
	if err := json.Unmarshal([]byte(run(0, "version", "--json")), &version); err != nil {
		t.Fatal(err)
	}
	if version.Target["id"] != "example" || version.Target["version_id"] != "42" ||
		!strings.Contains(run(0, "--help"), "Example 42") ||
		outpost.GNUCoreutilsPackage != "coreutils" || outpost.WithGNUCoreutils("@GNU@stat") != "stat" {
		t.Fatal("target data did not reach the CLI and public helpers", version)
	}
	run(3, "apply", "--yes", "--allow-experimental-platform")
	if len(f.Mutations()) != 0 {
		t.Fatal("changed the Ubuntu fixture", f.Mutations())
	}

	f.File("/etc/os-release", "ID=example\nVERSION_ID=42\n", 0, 0644)
	// Workbench preinstalls Ubuntu packages. None should satisfy a target query.
	f.OnQuery = func(argv []string) (outpost.Result, bool) {
		if argv[0] == "dpkg-query" {
			for _, pkg := range argv[len(system.PackageLookup()):] {
				if !strings.HasPrefix(pkg, "example-") {
					t.Fatalf("unexpected package lookup %q", argv)
				}
			}
		}
		return outpost.Result{}, false
	}
	f.Package("example-sshd", "")
	f.Package("example-updates", "")
	health := run(0, "doctor")
	for _, want := range []string{"Example 42", "OpenSSH server package is absent", "Unattended upgrades are absent"} {
		if !strings.Contains(health, want) {
			t.Fatalf("missing %q in %s", want, health)
		}
	}

	f.Nodes["/etc/outpost/config.toml"].Data += "\n[baseline]\nssh = true\nfirewall = true\ntailscale = true\n[docker]\nrootless = true\n"
	f.VendorHost()
	f.Dir("/etc/example/sources.list.d", 0, 0755)
	f.Dir("/etc/example/apt.conf.d", 0, 0755)
	delete(f.Nodes, "/usr/local/bin/fd")
	delete(f.Nodes, "/usr/bin/example-fd")
	for _, pkg := range []string{"example-tools", "example-fd", "example-firewall", "example-tailscale", "example-docker"} {
		f.Package(pkg, "")
	}
	f.Package("example-sshd", "1")
	f.Dir("/etc/ssh/sshd_config.d", 0, 0755)
	f.File("/root/.ssh/authorized_keys", systemtest.TestKey(), 0, 0600)
	const ssh = "port 2222\npermitrootlogin prohibit-password\nauthorizedkeysfile .ssh/authorized_keys\npubkeyauthentication yes\n" + systemtest.SSHKeyPolicy
	f.Script(outpost.Result{Out: ssh}, "sshd", "-T", "-C", "user=root")
	f.Script(outpost.Result{Out: ssh}, "sshd", "-T", "-C", "user=root",
		"-o", "PermitRootLogin=prohibit-password", "-o", "PasswordAuthentication=no",
		"-o", "KbdInteractiveAuthentication=no", "-o", "X11Forwarding=no")

	var plan struct {
		ID        string `json:"plan_id"`
		Resources []struct{ ID, State, Message string }
	}
	if err := json.Unmarshal([]byte(run(10, "plan", "--exit-code", "--json")), &plan); err != nil {
		t.Fatal(err)
	}
	pending := make(map[string]string)
	for _, row := range plan.Resources {
		if row.State == "pending" {
			pending[row.ID] = row.Message
		}
	}
	for id, want := range map[string]string{
		"core/apt-packages:tools":         "example-tools, example-fd",
		"core/symlink:/usr/local/bin/fd":  "Link /usr/local/bin/fd to /usr/bin/example-fd.",
		"baseline/ssh":                    "systemctl try-reload-or-restart sshd",
		"baseline/apt-packages:ufw":       "example-firewall",
		"baseline/firewall":               "Allow SSH on TCP ports 2222, then enable UFW",
		"baseline/apt-packages:tailscale": "example-tailscale",
		"docker/apt-packages":             "example-docker",
	} {
		if !strings.Contains(pending[id], want) {
			t.Fatalf("%s: want %q in %q", id, want, pending[id])
		}
	}
	if len(f.Mutations()) != 0 {
		t.Fatal("read-only commands changed the fixture", f.Mutations())
	}

	// A newly observed SSH port must invalidate the reviewed firewall rules.
	f.Env["SSH_CONNECTION"] = "203.0.113.1 50000 203.0.113.2 2200"
	if got := run(1, "apply", "--yes", "--expect-plan", plan.ID); !strings.Contains(got, "plan changed") {
		t.Fatal("expected a stale plan refusal", got)
	}
	for _, call := range f.Mutations() {
		if call.Method != "MkdirAll" && call.Method != "AcquireLock" {
			t.Fatalf("changed plan reached %v", call)
		}
	}
	delete(f.Env, "SSH_CONNECTION")

	expectCommands(t, f, ssh)
	run(0, "apply", "--yes", "--expect-plan", plan.ID)
	if target, err := f.Readlink("/usr/local/bin/fd"); err != nil || target != "/usr/bin/example-fd" {
		t.Fatal("wrong fd link", target, err)
	}
	f.Calls = nil
	run(0, "plan", "--exit-code")
	run(0, "status", "--exit-code")
	if len(f.Mutations()) != 0 {
		t.Fatal("clean reports changed the fixture", f.Mutations())
	}
	if f.Nodes["/etc/example/apt.conf.d/52outpost-tailscale"] == nil {
		t.Error("missing Tailscale update policy in the target apt directory")
	}
	for name, want := range map[string]string{
		"docker":    "fixture Docker source\n",
		"tailscale": "fixture Tailscale source\n",
	} {
		node := f.Nodes["/etc/example/sources.list.d/outpost-"+name+".sources"]
		if node == nil || node.Data != want {
			t.Errorf("wrong %s source", name)
		}
	}
}

func expectCommands(t *testing.T, f *testsupport.Fake, ssh string) {
	core := system.AptInstall("example-tools", "example-fd")
	reload := []string{"systemctl", "try-reload-or-restart", "sshd.service"}
	enable := []string{"/usr/bin/ufw", "--force", "enable"}
	commands := [][]string{
		system.AptUpdate(), core, reload,
		system.AptUpdate(), system.AptInstall("example-firewall"),
		{"/usr/bin/ufw", "allow", "2222/tcp"}, enable,
		system.AptUpdate(), system.AptInstall("example-tailscale"),
		{"/usr/sbin/modprobe", "nf_tables"},
		system.AptUpdate(), system.AptInstall("example-docker"),
	}
	install := f.OnExecute
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		if len(commands) == 0 || !slices.Equal(argv, commands[0]) {
			t.Fatalf("unexpected command %q, remaining %q", argv, commands)
		}
		commands = commands[1:]
		switch {
		case slices.Equal(argv, core):
			f.File("/usr/bin/example-fd", "", 0, 0755)
		case slices.Equal(argv, system.AptInstall("example-firewall")):
			f.UFWFiles()
		case slices.Equal(argv, []string{"/usr/bin/ufw", "allow", "2222/tcp"}):
			f.UFWPorts("2222")
		case slices.Equal(argv, reload):
			f.Script(outpost.Result{Out: ssh + "passwordauthentication no\nkbdinteractiveauthentication no\nx11forwarding no\n"},
				"sshd", "-T", "-C", "user=root")
		case slices.Equal(argv, enable):
			f.File("/etc/example/ufw/ufw.conf", "ENABLED=yes\n", 0, 0644)
		}
		return install(argv)
	}
	t.Cleanup(func() {
		if len(commands) != 0 {
			t.Errorf("missing commands %q", commands)
		}
	})
}
