package components_test

import (
	"bytes"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

const (
	sshDropIn = "/etc/ssh/sshd_config.d/10-outpost.conf"
	undoSSH   = "rm /etc/ssh/sshd_config.d/10-outpost.conf && systemctl try-reload-or-restart ssh"
	sshConfig = "PermitRootLogin prohibit-password\nPasswordAuthentication no\nKbdInteractiveAuthentication no\nX11Forwarding no\n"
	sshBefore = "permitrootlogin prohibit-password\nauthorizedkeysfile .ssh/authorized_keys\npubkeyauthentication yes\n" + systemtest.SSHKeyPolicy
	sshAfter  = sshBefore + "passwordauthentication no\nkbdinteractiveauthentication no\nx11forwarding no\n"
	swapPath  = "/etc/systemd/system/swapfile.swap"
	sysPath   = "/etc/sysctl.d/60-outpost.conf"
)

var (
	sshFacts   = []string{"sshd", "-T", "-C", "user=root"}
	projection = []string{"sshd", "-T", "-C", "user=root", "-o", "PermitRootLogin=prohibit-password", "-o", "PasswordAuthentication=no", "-o", "KbdInteractiveAuthentication=no", "-o", "X11Forwarding=no"}
	reloadSSH  = []string{"systemctl", "try-reload-or-restart", "ssh.service"}
	enableUFW  = []string{"/usr/sbin/ufw", "--force", "enable"}
	mkswap     = []string{"/usr/sbin/mkswap", "--file", "--size", "4G", "/swapfile"}
	enableSwap = []string{"systemctl", "enable", "--now", "swapfile.swap"}
	loadSysctl = []string{"/usr/sbin/sysctl", "-e", "-p", sysPath}
)

func TestBaselineSSH(t *testing.T) {
	validProjection := system.Result{Out: sshAfter}
	override := func(from, to string) string { return strings.Replace(sshAfter, from, to, 1) }
	r := components.All(config.Config{SSH: true})[3].Resources[0]
	for _, tc := range []struct {
		name, present, after string
		prepare              func(*systemtest.Fake)
		project              system.Result
		reload, queryExit    int
		wantErr              string
	}{
		{name: "no plain key", present: "contain no supported plain public keys", prepare: func(f *systemtest.Fake) {
			f.Nodes["/root/.ssh/authorized_keys"].Data = "restrict " + systemtest.TestKey()
		}},
		{name: "forbidden root", present: "PermitRootLogin is no", prepare: func(f *systemtest.Fake) {
			f.Script(system.Result{Out: "permitrootlogin no\n"}, sshFacts...)
		}},
		{name: "key type refused", present: "no supported plain public keys that sshd accepts", prepare: func(f *systemtest.Fake) {
			f.Script(system.Result{Out: strings.Replace(sshBefore, "ssh-ed25519,", "", 1)}, sshFacts...)
		}},
		{name: "directory missing", present: "SSH settings left unchanged", prepare: func(f *systemtest.Fake) {
			delete(f.Nodes, "/etc/ssh/sshd_config.d")
		}},
		{name: "occupied", present: "occupied", prepare: func(f *systemtest.Fake) {
			f.Link(sshDropIn, "/etc/ssh/sshd_config")
		}},
		{name: "bad exit", project: system.Result{Code: 255, Out: sshAfter}, wantErr: "SSH settings left unchanged"},
		{name: "bad projection", project: system.Result{Out: strings.Replace(sshAfter, "pubkeyauthentication yes", "notpubkeyauthentication yes\npubkeyauthentication yes-extra", 1)}, wantErr: "SSH settings left unchanged"},
		{name: "proposal refuses key type", project: system.Result{Out: override("ssh-ed25519,", "")}, wantErr: "SSH settings left unchanged"},
		{name: "proposal needs second factor", project: system.Result{Out: override("authenticationmethods any", "authenticationmethods publickey,password")}, wantErr: "SSH settings left unchanged"},
		{name: "reload fails", project: validProjection, reload: 1, wantErr: undoSSH},
		{name: "query fails", project: validProjection, queryExit: 255, after: sshAfter, wantErr: undoSSH},
		{name: "password still on", project: validProjection, after: override("passwordauthentication no", "passwordauthentication yes"), wantErr: undoSSH},
		{name: "keyboard interactive still on", project: validProjection, after: override("kbdinteractiveauthentication no", "kbdinteractiveauthentication yes"), wantErr: undoSSH},
		{name: "X11 still on", project: validProjection, after: override("x11forwarding no", "x11forwarding yes"), wantErr: undoSSH},
		{name: "missing public key setting", project: validProjection, after: override("pubkeyauthentication yes\n", ""), wantErr: undoSSH},
		{name: "public keys off", project: validProjection, after: override("pubkeyauthentication yes", "pubkeyauthentication no"), wantErr: undoSSH},
		{name: "conflicting settings", project: validProjection, after: sshAfter + "x11forwarding yes\n", wantErr: undoSSH},
		{name: "root unrestricted", project: validProjection, after: override("prohibit-password", "yes"), wantErr: undoSSH},
		{name: "root forbidden", project: validProjection, after: override("prohibit-password", "no"), wantErr: undoSSH},
		{name: "forced commands", project: validProjection, after: override("prohibit-password", "forced-commands-only"), wantErr: undoSSH},
		{name: "old spelling", project: validProjection, after: override("prohibit-password", "without-password")},
		{name: "applied", project: validProjection, after: sshAfter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.Dir("/etc/ssh/sshd_config.d", 0, 0755)
			f.File("/root/.ssh/authorized_keys", systemtest.TestKey(), 0, 0600)
			f.Script(system.Result{Out: sshBefore}, sshFacts...)
			if tc.prepare != nil {
				tc.prepare(f)
			}
			missing, message, err := r.Inspect(system.NewReadOnly(f))
			if err != nil || missing != (tc.present == "") || !strings.Contains(message, tc.present) || len(f.Mutations()) != 0 {
				t.Fatal(missing, message, err, f.Mutations())
			}
			if !missing {
				if strings.Contains(message, "Skip initial SSH keys.") {
					t.Fatal(message)
				}
				return
			}
			for _, want := range []string{"key only", "Password logins and X11 forwarding", "keep this session open", "second terminal", undoSSH} {
				if !strings.Contains(strings.ToLower(message), strings.ToLower(want)) {
					t.Errorf("plan missing %q: %s", want, message)
				}
			}
			f.Script(tc.project, projection...)
			f.OnExecute = func(a []string) (system.Result, error) {
				f.Script(system.Result{Code: tc.queryExit, Out: tc.after}, sshFacts...)
				return system.Result{Code: tc.reload}, nil
			}
			f.Calls = nil
			err = r.Apply(t.Context(), f)
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.HasSuffix(err.Error(), tc.wantErr)) {
				t.Fatal(err)
			}
			want := []systemtest.Call{{Method: "Query", Args: projection}}
			if tc.wantErr == "SSH settings left unchanged" {
				if f.Nodes[sshDropIn] != nil || len(f.Mutations()) != 0 {
					t.Fatal(f.Mutations())
				}
			} else {
				checkRootFile(t, f, sshDropIn, sshConfig)
				want = append(want,
					systemtest.Call{Method: "WriteFileAtomic", Args: []string{sshDropIn, "false"}},
					systemtest.Call{Method: "Execute", Args: reloadSSH})
				if tc.reload == 0 {
					want = append(want, systemtest.Call{Method: "Query", Args: sshFacts})
				}
			}
			var steps []systemtest.Call
			for _, c := range f.Calls {
				if slices.Contains([]string{"Query", "WriteFileAtomic", "Execute"}, c.Method) {
					steps = append(steps, c)
				}
			}
			if !reflect.DeepEqual(steps, want) {
				t.Fatal(steps, want)
			}
			if err == nil {
				f.Calls = nil
				f.Script(system.Result{Out: override("x11forwarding no", "x11forwarding yes")}, sshFacts...)
				pending, message, err := r.Inspect(system.ReportFacts(f))
				if pending || err == nil || !strings.Contains(err.Error(), "X11Forwarding") ||
					strings.Contains(message+err.Error(), undoSSH) || len(f.Mutations()) != 0 {
					t.Fatal("missed override after apply", pending, err, f.Calls)
				}
			}
		})
	}
}

func TestBaselineSSHReview(t *testing.T) {
	for _, tc := range []struct {
		name, file, message string
		uid, queries, exit  int
		disabled            bool
	}{
		{name: "disabled", file: sshConfig, disabled: true},
		{name: "foreign", file: "# custom\n", message: "occupied"},
		{name: "developer", uid: 1000, file: sshConfig, message: "Run as root"},
		{name: "verified", file: sshConfig, queries: 1, message: "is present"},
		{name: "query failed", file: sshConfig, queries: 1, exit: 255, message: "Check sshd -T -C user=root"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.UID = tc.uid
			f.File(sshDropIn, tc.file, 0, 0644)
			queries := 0
			f.OnQuery = func(a []string) (system.Result, bool) {
				if !slices.Equal(a, sshFacts) {
					t.Fatal("unexpected query", a)
				}
				queries++
				return system.Result{Out: sshAfter, Code: tc.exit}, true
			}
			f.Calls = nil
			for _, r := range components.All(config.Config{SSH: !tc.disabled})[3].Resources {
				pending, message, err := r.Inspect(system.ReportFacts(f))
				if pending || (err != nil) != (tc.exit != 0) || !strings.Contains(message, tc.message) {
					t.Fatal(pending, message, err)
				}
			}
			if queries != tc.queries || len(f.Mutations()) != 0 {
				t.Fatal(f.Calls)
			}
		})
	}
}

// Apply must read live settings each time. A single report can share one reading.
func TestReportSharesSSHSettings(t *testing.T) {
	f := disabledUFW()
	f.Dir("/etc/ssh/sshd_config.d", 0, 0755)
	f.File("/root/.ssh/authorized_keys", systemtest.TestKey(), 0, 0600)
	rs := components.All(config.Config{SSH: true, Firewall: true})[3].Resources
	for _, tc := range []struct {
		facts   system.Facts
		queries int
	}{{system.ReportFacts(f), 1}, {system.NewReadOnly(f), 2}} {
		f.Calls = nil
		for _, r := range rs {
			if _, _, err := r.Inspect(tc.facts); err != nil {
				t.Fatal(err)
			}
		}
		queries := 0
		for _, c := range f.Calls {
			if c.Method == "Query" && slices.Equal(c.Args, sshFacts) {
				queries++
			}
		}
		if queries != tc.queries {
			t.Fatalf("%d sshd queries, want %d", queries, tc.queries)
		}
	}
}

func TestBaselineFirewall(t *testing.T) {
	ports := "port 22\nport 65535\nport 022\nlistenaddress 203.0.113.2:22\nlistenaddress 203.0.113.2:65535\n"
	for _, tc := range []struct {
		name, state, policy, ports, connection, message string
		pending                                         bool
	}{
		{"ports", "ENABLED=no", "DROP", ports, "203.0.113.1 12345 203.0.113.2 2200", "22, 65535, 2200", true},
		{"connection duplicate", "ENABLED=no", "DROP", ports, "203.0.113.1 12345 203.0.113.2 22", "22, 65535,", true},
		{"connected without sshd settings", "ENABLED=no", "DROP", "", "203.0.113.1 12345 203.0.113.2 2200", "Cannot verify SSH ports", false},
		{"already enabled", "ENABLED=yes", "DROP", ports, "", "configured as enabled. Rules left unchanged", false},
		{"different policy", "ENABLED=no", "ACCEPT", ports, "", "policy is not DROP", false},
		{"missing state with ACCEPT policy", "", "ACCEPT", "port 22\n", "", "Check ENABLED", false},
		{"no port", "ENABLED=no", "DROP", "port 0\nport -1\nport 65536\n", "", "Cannot verify SSH ports", false},
		{"not installed", "", "", "port 22\n", "", "ports 22,", true},
		{"policy file missing", "ENABLED=no", "", "port 22\n", "", "DEFAULT_INPUT_POLICY", false},
		{"state file missing", "", "DROP", "port 22\n", "", "Check ENABLED", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			baseline := components.All(config.Config{Firewall: true})[3:4]
			r := baseline[0].Resources[1]
			f := systemtest.Ubuntu()
			f.Package("ufw", "1")
			if tc.name == "not installed" {
				f.Package("ufw", "")
			}
			if tc.state != "" && tc.policy != "" {
				f.UFWFiles()
			}
			if tc.state != "" {
				f.File("/etc/ufw/ufw.conf", "# state\n"+tc.state+"\n", 0, 0644)
			}
			if tc.policy != "" {
				f.File(ufwDefaults, strings.Replace(dropPolicy, "DROP", tc.policy, 1), 0, 0644)
			}
			f.Script(system.Result{Out: tc.ports}, sshFacts...)
			if tc.connection != "" {
				f.Env["SSH_CONNECTION"] = tc.connection
			}
			missing, message, err := r.Inspect(system.NewReadOnly(f))
			if err != nil || missing != tc.pending || !strings.Contains(message, tc.message) || len(f.Mutations()) != 0 {
				t.Error(missing, message, err, f.Mutations())
			}
			for _, c := range f.Calls {
				if c.Method == "Query" && !slices.Equal(c.Args, sshFacts) && !slices.Equal(c.Args, system.PackageLookup("ufw")) {
					t.Fatal("unexpected firewall query", c)
				}
			}
			f.OnExecute = saveAllow(f)
			if !tc.pending {
				if changes := apply(t, f, baseline); len(changes) != 0 {
					t.Fatal("unexpected firewall changes", changes)
				}
			}
			if tc.name == "ports" {
				f.Script(system.Result{Out: "port 2222\n"}, sshFacts...)
				if err := r.Apply(t.Context(), f); err == nil || len(f.Mutations()) != 0 {
					t.Fatal("accepted changed ports")
				}
				f.Script(system.Result{Out: tc.ports}, sshFacts...)
				if err := r.Apply(t.Context(), f); err != nil {
					t.Fatal(err)
				}
				want := []systemtest.Call{
					{Method: "Execute", Args: []string{"/usr/sbin/ufw", "allow", "22/tcp"}},
					{Method: "Execute", Args: []string{"/usr/sbin/ufw", "allow", "65535/tcp"}},
					{Method: "Execute", Args: []string{"/usr/sbin/ufw", "allow", "2200/tcp"}},
					{Method: "Execute", Args: enableUFW},
				}
				if got := f.Mutations(); !reflect.DeepEqual(got, want) {
					t.Fatal(got, want)
				}
			}
		})
	}
}

const (
	ufwState    = "/etc/ufw/ufw.conf"
	ufwDefaults = "/etc/default/ufw"
	dropPolicy  = systemtest.UFWDefaults
)

func saveAllow(f *systemtest.Fake) func([]string) (system.Result, error) {
	var saved []string
	return func(a []string) (system.Result, error) {
		if len(a) == 3 && a[1] == "allow" {
			saved = append(saved, strings.TrimSuffix(a[2], "/tcp"))
			f.UFWPorts(saved...)
		}
		if slices.Equal(a, enableUFW) {
			f.Nodes[ufwState].Data = "ENABLED=yes\n"
		}
		return system.Result{}, nil
	}
}

func disabledUFW() *systemtest.Fake {
	f := systemtest.Ubuntu()
	f.Package("ufw", "1")
	f.UFWFiles()
	return f
}

func TestFirewallRequiresCompleteSSHSettings(t *testing.T) {
	for _, tc := range []struct {
		name, ports, conn string
		code              int
	}{
		{"query failed", "port 22", "203.0.113.1 50000 203.0.113.2 22", 255},
		{"missing port", "port 22\nport", "", 0},
		{"zero", "port 22\nport 0", "", 0},
		{"too high", "port 22\nport 65536", "", 0},
		{"signed", "port 22\nport +2", "", 0},
		{"protocol", "port 22\nport 22/tcp", "", 0},
		{"extra field", "port 22\nport 40 extra", "", 0},
		{"different listener", "port 22\nlistenaddress 203.0.113.2:2222", "", 0},
		{"unbound port", "port 22\nport 8443\nlistenaddress 203.0.113.2:22", "", 0},
		{"bad listener", "port 22\nlistenaddress unknown", "", 0},
		{"short listener", "port 22\nlistenaddress", "", 0},
		{"empty connection", "port 22", "", 0},
		{"truncated", "port 22", "203.0.113.1 50000 203.0.113.2", 0},
		{"extra token", "port 22", "203.0.113.1 50000 203.0.113.2 22 2200", 0},
		{"client address", "port 22", "bad 50000 203.0.113.2 22", 0},
		{"server address", "port 22", "203.0.113.1 50000 bad 22", 0},
		{"client port", "port 22", "203.0.113.1 0 203.0.113.2 22", 0},
		{"server port", "port 22", "203.0.113.1 50000 203.0.113.2 65536", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := components.All(config.Config{Firewall: true})[3].Resources[1]
			f := disabledUFW()
			f.Script(system.Result{Out: tc.ports, Code: tc.code}, sshFacts...)
			if tc.conn != "" || tc.name == "empty connection" {
				f.Env["SSH_CONNECTION"] = tc.conn
			}
			pending, message, err := r.Inspect(system.NewReadOnly(f))
			if pending || err != nil || !strings.Contains(message, "Firewall left unchanged") {
				t.Fatal(pending, message, err)
			}
			if err := r.Apply(t.Context(), f); err == nil || len(f.Mutations()) != 0 {
				t.Fatal("applied without reviewed ports", err, f.Mutations())
			}
		})
	}
}

func TestFirewallPreservesUncertainConfiguration(t *testing.T) {
	for name, change := range map[string]func(*systemtest.Fake){
		"ambiguous state": func(f *systemtest.Fake) { f.Nodes[ufwState].Data += "ENABLED=yes\n" },
		"malformed state": func(f *systemtest.Fake) { f.Nodes[ufwState].Data = "ENABLED=maybe\n" },
		"unreadable":      func(f *systemtest.Fake) { f.Errors["ReadFile "+ufwState] = fs.ErrPermission },
		"linked": func(f *systemtest.Fake) {
			f.File("/etc/other.conf", dropPolicy, 0, 0644)
			f.Link(ufwDefaults, "/etc/other.conf")
		},
		"untrusted file":        func(f *systemtest.Fake) { f.Nodes[ufwDefaults].UID = 1000 },
		"untrusted directory":   func(f *systemtest.Fake) { f.Nodes["/etc/ufw"].Mode |= 0020 },
		"prior drop":            func(f *systemtest.Fake) { f.Nodes["/etc/ufw/before.rules"].Data += "-A ufw-before-input -j DROP\n" },
		"custom hook":           func(f *systemtest.Fake) { f.Nodes["/etc/ufw/after.init"].Data += "exit 1\n" },
		"missing template":      func(f *systemtest.Fake) { delete(f.Nodes, "/usr/share/ufw/after6.rules") },
		"both missing":          func(f *systemtest.Fake) { delete(f.Nodes, ufwState); delete(f.Nodes, ufwDefaults) },
		"ambiguous policy":      func(f *systemtest.Fake) { f.Nodes[ufwDefaults].Data += "DEFAULT_INPUT_POLICY=ACCEPT\n" },
		"ambiguous IPv6":        func(f *systemtest.Fake) { f.Nodes[ufwDefaults].Data += "IPV6=yes\nIPV6=no\n" },
		"missing output policy": func(f *systemtest.Fake) { f.Nodes[ufwDefaults].Data = "DEFAULT_INPUT_POLICY=DROP\n" },
		"outbound blocked":      func(f *systemtest.Fake) { f.Nodes[ufwDefaults].Data = strings.Replace(dropPolicy, "ACCEPT", "DROP", 1) },
		"disabled IPv6": func(f *systemtest.Fake) {
			f.Nodes[ufwDefaults].Data = strings.Replace(dropPolicy, "IPV6=yes", "IPV6=no", 1)
		},
		"manages chains": func(f *systemtest.Fake) {
			f.Nodes[ufwDefaults].Data = strings.Replace(dropPolicy, "BUILTINS=no", "BUILTINS=yes", 1)
		},
		"unknown forward policy": func(f *systemtest.Fake) { f.Nodes[ufwDefaults].Data += "DEFAULT_FORWARD_POLICY=unknown\n" },
		"existing IPv4 deny": func(f *systemtest.Fake) {
			f.File("/etc/ufw/user.rules", "-A ufw-user-input -p tcp --dport 22 -j DROP", 0, 0640)
		},
		"existing IPv6 limit": func(f *systemtest.Fake) {
			f.File("/etc/ufw/user6.rules", "### tuple ### limit tcp 22 any any any in", 0, 0640)
		},
		"commented allow": func(f *systemtest.Fake) {
			f.File("/etc/ufw/user.rules", "### tuple ### allow tcp 22 any any any in comment=00", 0, 0640)
		},
		"invalid tuple": func(f *systemtest.Fake) { f.File("/etc/ufw/user.rules", "### tuple ### allow", 0, 0640) },
		"disappearing rules": func(f *systemtest.Fake) {
			f.File("/etc/ufw/user.rules", "", 0, 0640)
			f.Errors["ReadFile /etc/ufw/user.rules"] = fs.ErrNotExist
		},
		"unreadable rules": func(f *systemtest.Fake) {
			f.File("/etc/ufw/user.rules", "", 0, 0640)
			f.Errors["ReadFile /etc/ufw/user.rules"] = fs.ErrPermission
		},
		"enabled without defaults": func(f *systemtest.Fake) { f.Nodes[ufwState].Data = "ENABLED=yes\n"; delete(f.Nodes, ufwDefaults) },
	} {
		t.Run(name, func(t *testing.T) {
			f := disabledUFW()
			change(f)
			f.OnQuery = func(a []string) (system.Result, bool) {
				if !slices.Equal(a, system.PackageLookup("ufw")) && !slices.Equal(a, sshFacts) {
					t.Fatal("unexpected query", a)
				}
				return system.Result{}, false
			}
			baseline := components.All(config.Config{Firewall: true})[3:4]
			if row, err := resources.Describe(t.Context(), baseline[0].Resources[1], f); err != nil || !row.Waiting || row.Pending {
				t.Fatal("manual review missing", row, err)
			}
			if got := apply(t, f, baseline); len(got) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestFirewallRechecksBeforeEachCommand(t *testing.T) {
	for _, tc := range []struct {
		name   string
		before int
		change func(*systemtest.Fake)
	}{
		{"state missing before first rule", 0, func(f *systemtest.Fake) { delete(f.Nodes, ufwState) }},
		{"package disappeared", 0, func(f *systemtest.Fake) { f.Package("ufw", "") }},
		{"changed sshd", 1, func(f *systemtest.Fake) { f.Script(system.Result{Out: "port 2200\n"}, sshFacts...) }},
		{"changed session", 1, func(f *systemtest.Fake) { f.Env["SSH_CONNECTION"] = "203.0.113.1 50000 203.0.113.2 2200" }},
		{"no sshd output", 2, func(f *systemtest.Fake) { f.Script(system.Result{Code: 255}, sshFacts...) }},
		{"policy missing", 2, func(f *systemtest.Fake) { delete(f.Nodes, ufwDefaults) }},
		{"no saved rules", 1, func(f *systemtest.Fake) { f.UFWPorts() }},
		{"substituted port", 2, func(f *systemtest.Fake) { f.UFWPorts("22", "443") }},
		{"IPv6 allowance missing", 2, func(f *systemtest.Fake) { delete(f.Nodes, "/etc/ufw/user6.rules") }},
		{"policy changed", 2, func(f *systemtest.Fake) { f.Nodes[ufwDefaults].Data = "DEFAULT_INPUT_POLICY=ACCEPT" }},
		{"conflicting rule", 2, func(f *systemtest.Fake) {
			f.File("/etc/ufw/user.rules", "### tuple ### deny tcp 22 any any any in", 0, 0640)
		}},
		{"enabled before first rule", 0, func(f *systemtest.Fake) { f.Nodes[ufwState].Data = "ENABLED=yes" }},
		{"enabled concurrently", 1, func(f *systemtest.Fake) { f.Nodes[ufwState].Data = "ENABLED=yes" }},
		{"allow failed", 1, func(f *systemtest.Fake) {}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := disabledUFW()
			f.Script(system.Result{Out: "port 22\nport 2222\n"}, sshFacts...)
			r := components.All(config.Config{Firewall: true})[3].Resources[1]
			if pending, _, err := r.Inspect(system.NewReadOnly(f)); !pending || err != nil {
				t.Fatal(pending, err)
			}
			if tc.before == 0 {
				tc.change(f)
			}
			save := saveAllow(f)
			f.OnExecute = func(a []string) (system.Result, error) {
				save(a)
				if len(f.Mutations()) == tc.before {
					tc.change(f)
				}
				if tc.name == "allow failed" {
					return system.Result{Code: 1}, nil
				}
				return system.Result{}, nil
			}
			err := r.Apply(t.Context(), f)
			if (err == nil) != (tc.name == "enabled before first rule") || len(f.Mutations()) != tc.before {
				t.Fatal(err, f.Mutations())
			}
			for _, call := range f.Mutations() {
				if call.Args[1] != "allow" {
					t.Fatal("enabled after drift", call)
				}
			}
		})
	}
}

func TestFirewallAcceptsPlainAllows(t *testing.T) {
	f := disabledUFW()
	f.UFWPorts("22")
	f.OnExecute = saveAllow(f)
	got := apply(t, f, components.All(config.Config{Firewall: true})[3:4])
	if len(got) != 2 || !slices.Equal(got[0].Args, []string{"/usr/sbin/ufw", "allow", "22/tcp"}) || !slices.Equal(got[1].Args, enableUFW) {
		t.Fatal(got)
	}
}

func TestFirewallChecksSavedRulePairs(t *testing.T) {
	for _, path := range []string{"/etc/ufw/user.rules", "/etc/ufw/user6.rules"} {
		for _, edit := range [][2]string{
			{"### tuple", " ### tuple"},
			{"### tuple", "### tuple ### allow tcp 22 any any any in\n### tuple"},
			{"allow tcp 22", "allow tcp 8080"},
			{"--dport 22", "--dport 22 -s 203.0.113.0/24"},
			{"-j ACCEPT", "-j DROP"},
			{"### END RULES ###", ""},
			{"COMMIT", "-P INPUT ACCEPT\nCOMMIT"},
			{"COMMIT", "-A ufw-user-input -j DROP\nCOMMIT"},
			{"### RULES ###", "-A INPUT -j ACCEPT\n### RULES ###"},
			{"### LOGGING ###", "### LOGGING ###\n-A ufw-user-logging-input -j REJECT"},
			{"### LOGGING ###", "### LOGGING ###\n-A ufw6-before-logging-input -p tcp -j REJECT"},
			{"### LOGGING ###", "### LOGGING ###\n-I ufw-before-logging-input -j RETURN"},
			{"### LOGGING ###", "### LOGGING ###\n-A ufw-user-limit -p tcp --dport 22 -j RETURN"},
			{`-j LOG --log-prefix "[UFW BLOCK] "`, `-j LOG --log-prefix "[UFW BLOCK] " -j DROP`},
		} {
			f := disabledUFW()
			f.UFWPorts("22")
			rules := f.Nodes[path]
			rules.Data = strings.Replace(rules.Data, edit[0], edit[1], 1)
			firewall := components.All(config.Config{Firewall: true})[3].Resources[1]
			row, err := resources.Describe(t.Context(), firewall, f)
			if err != nil || !row.Waiting || row.Pending || !strings.Contains(row.Message, path) {
				t.Fatalf("%s: accepted %q: %+v, %v", path, edit, row, err)
			}
		}
	}
}

// These lines come from ufw logging LEVEL with the Ubuntu 26.04 package, version 0.36.2-9build1.
func TestFirewallAcceptsLogLevels(t *testing.T) {
	const limit = " -m limit --limit 3/min --limit-burst 10"
	medium := `-A ufw-after-logging-input -j LOG --log-prefix "[UFW BLOCK] "` + limit + `
-A ufw-after-logging-output -j LOG --log-prefix "[UFW ALLOW] "` + limit + `
-A ufw-logging-deny -m conntrack --ctstate INVALID -j LOG --log-prefix "[UFW AUDIT INVALID] "` + limit + `
-A ufw-logging-deny -j LOG --log-prefix "[UFW BLOCK] "` + limit + `
-A ufw-logging-allow -j LOG --log-prefix "[UFW ALLOW] "` + limit + `
-I ufw-before-logging-input -j LOG --log-prefix "[UFW AUDIT] " -m conntrack --ctstate NEW` + limit + "\n"
	for level, rules := range map[string]string{
		"off":    "-I ufw-user-logging-input -j RETURN\n-I ufw-user-logging-output -j RETURN\n-I ufw-user-logging-forward -j RETURN\n",
		"medium": medium,
		"high":   strings.ReplaceAll(medium, " -m conntrack --ctstate NEW", ""),
		"full":   strings.ReplaceAll(strings.ReplaceAll(medium, " -m conntrack --ctstate NEW", ""), limit, ""),
	} {
		t.Run(level, func(t *testing.T) {
			f := disabledUFW()
			f.UFWPorts("22")
			for path, chain := range map[string]string{"/etc/ufw/user.rules": " ufw-", "/etc/ufw/user6.rules": " ufw6-"} {
				before, rest, _ := strings.Cut(f.Nodes[path].Data, "### LOGGING ###\n")
				_, after, found := strings.Cut(rest, "### END LOGGING ###\n")
				if !found {
					t.Fatal("fixture has no logging section", path)
				}
				f.Nodes[path].Data = before + "### LOGGING ###\n" + strings.ReplaceAll(rules, " ufw-", chain) + "### END LOGGING ###\n" + after
			}
			row, err := resources.Describe(t.Context(), components.All(config.Config{Firewall: true})[3].Resources[1], f)
			if err != nil || !row.Pending {
				t.Fatalf("rejected saved rules: %+v, %v", row, err)
			}
		})
	}
}

// Every rejected line resembles one that UFW writes for another chain or level.
func TestFirewallRefusesOtherLogRules(t *testing.T) {
	const limit = " -m limit --limit 3/min --limit-burst 10"
	for _, rule := range []string{
		`-A ufw-after-logging-input -j LOG --log-prefix "[UFW CUSTOM] "` + limit,
		`-A ufw-after-logging-custom -j LOG --log-prefix "[UFW BLOCK] "` + limit,
		`-I ufw-after-logging-input -j LOG --log-prefix "[UFW BLOCK] "` + limit,
		`-A ufw-logging-deny -j LOG --log-prefix "[UFW ALLOW] "` + limit,
		`-A ufw-logging-allow -j LOG --log-prefix "[UFW BLOCK] "` + limit,
		`-A ufw-logging-deny -j LOG --log-prefix "[UFW BLOCK] " -m conntrack --ctstate NEW` + limit,
		`-I ufw-before-logging-input -j LOG --log-prefix "[UFW AUDIT] " -m conntrack --ctstate NEW`,
		`-I ufw-user-logging-input -j LOG --log-prefix "[UFW AUDIT] "`,
		"-I ufw-before-logging-input -j RETURN",
		`-A ufw6-after-logging-input -j LOG --log-prefix "[UFW BLOCK] "` + limit,
		"-I ufw-logging-deny -m conntrack --ctstate INVALID -j RETURN",
		"-A ufw-user-logging-input -p tcp --dport 22 -j REJECT",
	} {
		f := disabledUFW()
		f.UFWPorts("22")
		file := f.Nodes["/etc/ufw/user.rules"]
		file.Data = strings.Replace(file.Data, "### LOGGING ###\n", "### LOGGING ###\n"+rule+"\n", 1)
		row, err := resources.Describe(t.Context(), components.All(config.Config{Firewall: true})[3].Resources[1], f)
		if err != nil || row.Pending {
			t.Errorf("accepted %s: %v", rule, err)
		}
	}
}

func TestFirewallFreshInstall(t *testing.T) {
	for _, tc := range []struct {
		name     string
		commands int
	}{
		{"residual config", 0},
		{"residual rules", 0},
		{"config after refresh", 1},
		{"package still absent", 2},
		{"missing defaults", 2},
		{"enable had no effect", 4},
		{"safe install", 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.Package("ufw", "")
			if tc.name == "residual config" {
				f.File(ufwState, "ENABLED=yes", 0, 0644)
			}
			if tc.name == "residual rules" {
				f.File("/etc/ufw/user6.rules", "### tuple ### deny tcp 22 any any any in", 0, 0640)
			}
			var got [][]string
			f.OnExecute = func(a []string) (system.Result, error) {
				got = append(got, a)
				if slices.Equal(a, system.AptUpdate()) && tc.name == "config after refresh" {
					f.File(ufwDefaults, dropPolicy, 0, 0644)
				}
				if slices.Equal(a, system.AptInstall("ufw")) && tc.name != "package still absent" {
					f.Package("ufw", "1")
					f.File(ufwState, "ENABLED=no", 0, 0644)
					if tc.commands == 4 {
						f.UFWFiles()
					}
				}
				if len(a) == 3 && a[1] == "allow" {
					f.UFWPorts("22")
				}
				if slices.Equal(a, enableUFW) && tc.name != "enable had no effect" {
					f.Nodes[ufwState].Data = "ENABLED=yes\n"
				}
				return system.Result{}, nil
			}
			var out bytes.Buffer
			cs := components.All(config.Config{Firewall: true})[3:4]
			if tc.commands > 0 {
				if ids, _ := inspect(t, f, cs); len(ids) != 2 {
					t.Fatal(ids)
				}
			}
			err := engine.Apply(t.Context(), f, cs, output.New(f, &out, &out, true), func(rows []engine.PendingRow) error {
				if len(rows) != 2 || !strings.Contains(rows[1].Message, "ports 22,") {
					t.Fatal(rows)
				}
				return nil
			})
			want := [][]string{system.AptUpdate(), system.AptInstall("ufw"), {"/usr/sbin/ufw", "allow", "22/tcp"}, enableUFW}
			if (err == nil) != (tc.name == "safe install") || !slices.EqualFunc(got, want[:tc.commands], slices.Equal[[]string]) {
				t.Fatal(err, got, out.String())
			}
		})
	}
}

func TestBaselineTuning(t *testing.T) {
	rs := components.All(config.Config{Tuning: true})[3].Resources
	for _, tc := range []struct {
		name, present string
		prepare       func(*systemtest.Fake)
	}{
		{"active swap", "already active", func(f *systemtest.Fake) { f.Nodes["/proc/swaps"].Data += "/swap file 1 0 -2\n" }},
		{"unreadable swaps", "Cannot read /proc/swaps", func(f *systemtest.Fake) { f.Errors["ReadFile /proc/swaps"] = fs.ErrPermission }},
		{"occupied swapfile", "occupied", func(f *systemtest.Fake) { f.Link("/swapfile", "/absent") }},
		{"occupied unit", "occupied", func(f *systemtest.Fake) { f.File(swapPath, "other unit", 0, 0644) }},
		{"low space", "Less than 8 GiB", func(f *systemtest.Fake) { f.Free["/"] = 8<<30 - 1 }},
		{"applied", "", func(f *systemtest.Fake) { f.Free["/"] = 8 << 30 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.File("/proc/swaps", "Filename Type Size Used Priority\n", 0, 0444)
			f.Dir("/etc/systemd/system", 0, 0755)
			f.Dir("/etc/sysctl.d", 0, 0755)
			tc.prepare(f)
			missing, message, err := rs[0].Inspect(system.NewReadOnly(f))
			if err != nil || missing != (tc.present == "") || !strings.Contains(message, tc.present) || len(f.Mutations()) != 0 {
				t.Fatal(missing, message, err, f.Mutations())
			}
			if !missing {
				return
			}
			f.OnExecute = func([]string) (system.Result, error) { return system.Result{}, nil }
			for _, r := range rs {
				if err := r.Apply(t.Context(), f); err != nil {
					t.Fatal(err)
				}
			}
			checkRootFile(t, f, swapPath, "[Swap]\nWhat=/swapfile\n\n[Install]\nWantedBy=swap.target\n")
			checkRootFile(t, f, sysPath, `vm.swappiness = 10
net.ipv4.conf.all.accept_redirects = 0
net.ipv4.conf.default.accept_redirects = 0
net.ipv4.conf.all.send_redirects = 0
net.ipv4.conf.default.send_redirects = 0
net.ipv6.conf.all.accept_redirects = 0
net.ipv6.conf.default.accept_redirects = 0
`)
			want := []systemtest.Call{
				{Method: "Execute", Args: mkswap},
				{Method: "WriteFileAtomic", Args: []string{swapPath, "false"}},
				{Method: "Execute", Args: enableSwap},
				{Method: "WriteFileAtomic", Args: []string{sysPath, "false"}},
				{Method: "Execute", Args: loadSysctl},
			}
			if got := f.Mutations(); !reflect.DeepEqual(got, want) {
				t.Fatal(got, want)
			}
		})
	}
}

func checkRootFile(t *testing.T, f *systemtest.Fake, path, content string) {
	t.Helper()
	if n := f.Nodes[path]; n == nil || n.Data != content || n.Mode != 0644 || n.UID != 0 || n.GID != 0 {
		t.Fatalf("%s: got %+v", path, n)
	}
}

func TestBaselineCommandPredicates(t *testing.T) {
	for _, tc := range []struct {
		cfg   config.Config
		query [][]string
		exec  [][]string
	}{
		{cfg: config.Config{}},
		{config.Config{SSH: true}, [][]string{projection}, [][]string{reloadSSH}},
		{config.Config{Firewall: true}, nil, [][]string{enableUFW, {"/usr/sbin/ufw", "allow", "1/tcp"}, {"/usr/sbin/ufw", "allow", "65535/tcp"}}},
		{config.Config{Tuning: true}, nil, [][]string{mkswap, enableSwap}},
	} {
		c := components.All(tc.cfg)[3]
		for _, a := range [][]string{nil, projection, sshFacts, append(slices.Clone(projection), "-t")} {
			want := slices.ContainsFunc(tc.query, func(v []string) bool { return slices.Equal(a, v) })
			if got := c.Query != nil && c.Query(a); got != want {
				t.Errorf("query %q with %+v = %t, want %t", a, tc.cfg, got, want)
			}
		}
		for _, a := range [][]string{nil, reloadSSH, enableUFW, mkswap, enableSwap, loadSysctl,
			{"systemctl", "try-reload-or-restart", "ssh"}, {"systemctl", "enable", "swapfile.swap"},
			{"/usr/sbin/mkswap", "--file", "--size", "8G", "/swapfile"}, {"/usr/sbin/sysctl", "-p", sysPath},
			{"/usr/sbin/ufw", "enable"}, {"ufw", "allow", "22/tcp"}, {"/usr/sbin/ufw", "allow", "1/tcp"},
			{"/usr/sbin/ufw", "allow", "65535/tcp"}, {"/usr/sbin/ufw", "allow", "0/tcp"}, {"/usr/sbin/ufw", "allow", "65536/tcp"},
			{"/usr/sbin/ufw", "allow", "022/tcp"}, {"/usr/sbin/ufw", "allow", "22/udp"}, {"/usr/sbin/ufw", "allow", "22/tcp", "extra"},
		} {
			want := slices.ContainsFunc(tc.exec, func(v []string) bool { return slices.Equal(a, v) })
			if got := c.Execute != nil && c.Execute(a); got != want {
				t.Errorf("execute %q with %+v = %t, want %t", a, tc.cfg, got, want)
			}
		}
	}
}
