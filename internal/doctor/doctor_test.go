package doctor_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/doctor"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func runDoctor(t *testing.T, f *systemtest.Fake, configPath string) (doctor.Diagnosis, error) {
	t.Helper()
	d, err := doctor.Run(t.Context(), system.NewReadOnly(f), configPath, false, false)
	if len(f.Mutations()) != 0 {
		t.Fatal("doctor attempted to mutate the host")
	}
	if err == nil && d.ExitCode != apperr.Unsupported && len(d.Findings) != 14 {
		t.Fatalf("doctor returned %d findings, want 14", len(d.Findings))
	}
	for _, row := range d.Findings {
		if strings.Contains(row.Message, "private-marker") {
			t.Fatal("doctor exposed private data", row)
		}
	}
	return d, err
}

func finding(t *testing.T, d doctor.Diagnosis, title, status, text string) {
	t.Helper()
	for _, f := range d.Findings {
		if f.Title == title {
			if f.Status != status || !strings.Contains(f.Message, text) {
				t.Fatalf("unexpected finding %+v", f)
			}
			return
		}
	}
	t.Fatal("missing doctor finding", title)
}

func TestConfigDistinctionsAndContinuedDiagnosis(t *testing.T) {
	for _, tc := range []struct {
		name    string
		path    string
		setup   func(*systemtest.Fake)
		code    int
		finding string
		detail  string
	}{
		{"healthy", "", func(*systemtest.Fake) {}, 0, "pass", "valid and trusted"},
		{"unsafe", "", func(f *systemtest.Fake) { f.Nodes[paths.Config].Mode = 0666 }, 0, "warn", "root-owned"},
		{"invalid readable", paths.Config, func(f *systemtest.Fake) {
			f.File(paths.Config, "invalid contents with private-marker", 0, 0644)
		}, 1, "fail", "Invalid configuration"},
		{"absent default", "", func(f *systemtest.Fake) { delete(f.Nodes, paths.Config) }, 0, "skip", paths.Command + " init"},
		{"unreadable default", "", func(f *systemtest.Fake) { f.Errors["ReadFile "+paths.Config] = fs.ErrPermission }, 0, "unknown", "Cannot read"},
		{"absent explicit", paths.Config, func(f *systemtest.Fake) { delete(f.Nodes, paths.Config) }, 2, "", ""},
		{"unreadable explicit", paths.Config, func(f *systemtest.Fake) { f.Errors["ReadFile "+paths.Config] = fs.ErrPermission }, 2, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			tc.setup(f)
			d, err := runDoctor(t, f, tc.path)
			if tc.code == apperr.Invalid {
				if apperr.Code(err) != tc.code {
					t.Fatal("expected an explicit config usage error", err)
				}
				return
			}
			if err != nil || d.ExitCode != tc.code {
				t.Fatal("unexpected doctor status", d.ExitCode, err)
			}
			finding(t, d, "Configuration", tc.finding, tc.detail)
			finding(t, d, "Apt and dpkg", "pass", "no problems")
		})
	}
}

func TestUnsupportedPlatformStopsBeforeHostChecks(t *testing.T) {
	f := systemtest.New()
	f.Kernel = "darwin"
	d, err := runDoctor(t, f, "")
	if err != nil || d.ExitCode != apperr.Unsupported || len(d.Findings) != 1 {
		t.Fatal("expected only a platform failure", err)
	}
	finding(t, d, "Platform", "fail", "Ubuntu Server")
	for _, call := range f.Calls {
		if call.Method == "ReadFile" || call.Method == "Query" {
			t.Fatal("doctor tried to diagnose an unsupported host")
		}
	}
}

func TestExperimentalPlatformFinding(t *testing.T) {
	f := systemtest.Ubuntu()
	f.Script(system.Result{Out: "arm64\n"}, "dpkg", "--print-architecture")
	d, err := runDoctor(t, f, "")
	if err != nil || d.ExitCode != apperr.Unsupported || len(d.Findings) != 1 {
		t.Fatal(d, err)
	}
	finding(t, d, "Platform", "fail", "--allow-experimental-platform")
	d, err = doctor.Run(t.Context(), system.NewReadOnly(f), "", true, false)
	if err != nil || d.ExitCode != 0 || len(f.Mutations()) != 0 {
		t.Fatal(d, err, f.Mutations())
	}
	finding(t, d, "Platform", "warn", "Ubuntu 26.04 arm64. Experimental support enabled.")
}

func TestDeveloperHomeReadiness(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*systemtest.Fake)
		want   string
	}{
		{"wrong owner", func(f *systemtest.Fake) { f.Dir("/home/dev", 0, 0755) }, "permissions"},
		{"read-only", func(f *systemtest.Fake) { f.Dir("/home/dev", 1000, 0500) }, "permissions"},
		{"no traversal", func(f *systemtest.Fake) { f.Dir("/home/dev", 1000, 0600) }, "permissions"},
		{"occupied", func(f *systemtest.Fake) { delete(f.Accounts, "dev") }, "occupied"},
		{"unsafe parent", func(f *systemtest.Fake) {
			delete(f.Accounts, "dev")
			f.Dir("/home", 0, 0777)
		}, "trusted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.File(paths.Config, systemtest.Minimal+"create_developer=true\n", 0, 0644)
			tc.change(f)
			d, err := runDoctor(t, f, "")
			if err != nil || d.ExitCode != apperr.Failure {
				t.Fatalf("got exit %d, error %v", d.ExitCode, err)
			}
			finding(t, d, "Developer account", "fail", tc.want)
		})
	}
}

func TestActionableHostFindings(t *testing.T) {
	f := systemtest.Ubuntu()
	f.Script(system.Result{Out: "degraded\n", Code: 1}, "systemctl", "is-system-running")
	f.Script(system.Result{Out: "permitrootlogin yes\npasswordauthentication yes\n"}, "sshd", "-T", "-C", "user=root")
	f.Script(system.Result{Out: "    (ALL) NOPASSWD: /path/to/private-command\n"}, "sudo", "-n", "-l", "-U", "dev")
	f.Script(system.Result{Out: "incomplete package\n"}, "dpkg", "--audit")
	f.Script(system.Result{Out: "APT::Periodic::Unattended-Upgrade \"1\";\nUnattended-Upgrade::Allowed-Origins:: \"${distro_id}:${distro_codename}-security\";\n"}, "apt-config", "dump")
	f.File(paths.Meminfo, "MemAvailable: 409600 kB\n", 0, 0444)
	f.File(paths.Reboot, "", 0, 0644)
	f.Used["/"] = [2]int{23, 85}
	pressure, _ := runDoctor(t, f, "")
	finding(t, pressure, "Disk", "warn", "85% inodes used")
	f.Free["/var"] = 0
	d, err := runDoctor(t, f, "")
	if err != nil || d.ExitCode != apperr.Failure {
		t.Fatal("expected failed diagnosis", err)
	}
	finding(t, d, "Systemd", "warn", "degraded")
	finding(t, d, "Developer account", "pass", "login shell")
	finding(t, d, "Developer sudo", "warn", "has sudo access")
	finding(t, d, "Root SSH", "warn", "PermitRootLogin yes")
	finding(t, d, "Disk", "fail", "1 GiB")
	finding(t, d, "Memory", "warn", "400 MiB")
	finding(t, d, "Apt and dpkg", "fail", "Inspect dpkg --audit")
	finding(t, d, "Security updates", "pass", "security origin")
	finding(t, d, "Reboot", "warn", "requests a reboot")
	for _, row := range d.Findings {
		if strings.Contains(row.Message, "private-command") {
			t.Fatal("doctor exposed sudo policy details")
		}
	}
}

func TestPackageFindingsShareOneQueryAndFailIndependently(t *testing.T) {
	const server, updates = "openssh-server", "unattended-upgrades"
	for _, tc := range []struct {
		absent, broken, ssh, security, detail string
		queries                               int
	}{
		{"", "", "pass", "unknown", "allowed origins", 1},
		{server, "", "skip", "unknown", "allowed origins", 1},
		{updates, "", "pass", "warn", "absent", 1},
		{server, updates, "skip", "unknown", "Cannot inspect", 4},
		{updates, server, "pass", "warn", "absent", 4},
		{"", "ufw", "pass", "unknown", "allowed origins", 4},
	} {
		f := systemtest.Ubuntu()
		f.Package("ufw", "1")
		f.File("/etc/ufw/ufw.conf", "ENABLED=yes\n", 0, 0644)
		f.File("/etc/default/ufw", systemtest.UFWDefaults, 0, 0644)
		if tc.absent != "" {
			f.Package(tc.absent, "")
		}
		if tc.broken != "" {
			f.Script(system.Result{Out: "malformed\n"}, "dpkg-query", "-W", "-f", system.PackageFormat, tc.broken)
		}
		d, err := runDoctor(t, f, "")
		if err != nil {
			t.Fatal(err)
		}
		finding(t, d, "Root SSH", tc.ssh, "")
		finding(t, d, "Security updates", tc.security, tc.detail)
		if tc.broken == "ufw" {
			finding(t, d, "Firewall", "unknown", "package")
		} else {
			finding(t, d, "Firewall", "unknown", "configured as enabled")
		}
		var queries int
		for _, c := range f.Calls {
			if c.Method == "Query" && c.Args[0] == "dpkg-query" {
				queries++
			}
		}
		if queries != tc.queries {
			t.Errorf("absent %q, broken %q: got %d package queries, want %d", tc.absent, tc.broken, queries, tc.queries)
		}
	}
}

func TestUbuntuUpdateSettings(t *testing.T) {
	const origin = "Unattended-Upgrade::Origins-Pattern:: \"origin=Ubuntu,archive=resolute-security\";\n"
	for _, tc := range []struct{ enable, interval, status string }{
		{"1", "always", "pass"}, {"1", "0", "warn"}, {"0", "1", "warn"},
		{"other", "1", "unknown"}, {"0", "other", "unknown"},
	} {
		f := systemtest.Ubuntu()
		settings := origin + "APT::Periodic::Enable \"" + tc.enable + "\";\n" +
			"APT::Periodic::Unattended-Upgrade \"" + tc.interval + "\";\n"
		f.Script(system.Result{Out: settings}, "apt-config", "dump")
		d, err := runDoctor(t, f, "")
		if err != nil {
			t.Fatal(err)
		}
		finding(t, d, "Security updates", tc.status, "")
	}
}

func TestUbuntuSecurityOrigins(t *testing.T) {
	const allowed, pattern = "Allowed-Origins", "Origins-Pattern"
	for _, tc := range []struct{ setting, value, status string }{
		{allowed, "${distro_id}:${distro_codename}-security", "pass"},
		{allowed, "Ubuntu:resolute-security", "pass"},
		{allowed, "Ubuntu resolute-security", "pass"},
		{pattern, "origin=${distro_id},archive=${distro_codename}-security,label=Ubuntu", "pass"},
		{pattern, "o=Ubuntu, a=resolute-security, n=resolute", "pass"},
		{pattern, "suite=*-security", "pass"},
		{pattern, "archive=?esolute-security", "pass"},
		{pattern, "origin=Ubuntu", "pass"}, // Every Ubuntu suite.

		{allowed, "${distro_id}:${distro_codename}-updates", "unknown"},
		{allowed, "${distro_id}ESMApps:${distro_codename}-apps-security", "unknown"},
		{allowed, "Ubuntu:noble-security", "unknown"},
		{allowed, "Ubuntu:[!r]*", "unknown"},
		{allowed, "Ubuntu:resolute-security,o=Ubuntu", "unknown"},
		{allowed, "example-security", "unknown"},
		{pattern, "site=non-security.example.com", "unknown"},
		{pattern, "origin=Ubuntu,site=security.ubuntu.com", "unknown"}, // The mirror in use can differ.
		{pattern, "origin=Ubuntu,archive=resolute-security,component=main", "unknown"},
		{pattern, "origin=example-security", "unknown"},
		{pattern, "origin=Debian,archive=resolute-security", "unknown"},
		{pattern, "origin=Ubuntu,archive=[!r]*", "unknown"},
		{pattern, "archive=\\resolute-security", "unknown"},
		{pattern, "archive=[-security", "unknown"},
		{pattern, "", "unknown"},
	} {
		t.Run(tc.setting+" "+tc.value, func(t *testing.T) {
			f := systemtest.Ubuntu()
			f.Script(system.Result{Out: "APT::Periodic::Unattended-Upgrade \"1\";\n" +
				"Unattended-Upgrade::" + tc.setting + ":: \"" + tc.value + "\";\n"}, "apt-config", "dump")
			d, err := runDoctor(t, f, "")
			if err != nil {
				t.Fatal(err)
			}
			finding(t, d, "Security updates", tc.status, "")
		})
	}
}

func TestNonRootDoctorOmitsPrivilegedQueries(t *testing.T) {
	f := systemtest.Ubuntu()
	f.UID = 1000
	d, err := runDoctor(t, f, "")
	if err != nil || d.ExitCode != 0 {
		t.Fatal("non-root diagnosis failed", err)
	}
	finding(t, d, "Root SSH", "unknown", "as root")
	finding(t, d, "Developer sudo", "unknown", "as root")
	for _, c := range f.Calls {
		if c.Method == "Query" && (slices.Contains(c.Args, "sshd") || slices.Contains(c.Args, "sudo") || slices.Contains(c.Args, "openssh-server")) {
			t.Fatal("ran a privileged inspection without root")
		}
	}
}
