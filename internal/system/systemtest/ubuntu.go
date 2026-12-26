package systemtest

import (
	"encoding/base64"

	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
)

// Minimal is the schema 1 configuration for the fixture developer, dev.
const Minimal = "schema_version = 1\n[machine]\ndeveloper = \"dev\"\n"

// SSHKeyPolicy holds the key settings that sshd -T prints on stock Ubuntu 26.04, without certificates.
const SSHKeyPolicy = "authenticationmethods any\nrequiredrsasize 1024\nrevokedkeys none\npubkeyacceptedalgorithms ssh-ed25519," +
	"ecdsa-sha2-nistp256,ecdsa-sha2-nistp384,ecdsa-sha2-nistp521,sk-ssh-ed25519@openssh.com," +
	"sk-ecdsa-sha2-nistp256@openssh.com,rsa-sha2-512,rsa-sha2-256\n"

// TestKey returns a synthetic SSH public key for parser and initial account tests.
func TestKey() string {
	data := append([]byte("\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20"), make([]byte, 32)...)
	return "ssh-ed25519 " + base64.StdEncoding.EncodeToString(data)
}

// Ubuntu returns a local Ubuntu 26.04 amd64 fixture with systemd, root and dev.
func Ubuntu() *Fake {
	f := New()
	f.Env["SUDO_USER"] = "dev"
	f.Env["LANG"] = "C.UTF-8"
	f.Account("root", 0, "/root", "/bin/bash")
	f.Account("dev", 1000, "/home/dev", "/bin/bash")
	f.File("/bin/bash", "", 0, 0755)
	f.File(paths.AuthorizedKeys("/home/dev"), TestKey()+" fixture", 1000, 0600)
	f.Dir("/usr/local/bin", 0, 0755)
	f.Binary = "/opt/outpost/test/bin/starbay-outpost"
	f.File(f.Binary, "", 0, 0755)
	f.File(paths.OSRelease, "ID=ubuntu\nVERSION_ID=\"26.04\"\nVERSION_CODENAME=resolute\n", 0, 0644)
	f.File(paths.PIDOne, "systemd\n", 0, 0444)
	f.File(paths.Meminfo, "MemTotal: 2097152 kB\nMemAvailable: 1048576 kB\n"+
		"SwapTotal: 0 kB\nSwapFree: 0 kB\n", 0, 0444)
	for _, resource := range []string{"memory", "io", "cpu"} {
		f.File("/proc/pressure/"+resource, "some avg10=0.00 avg60=0.00 avg300=0.00 total=0\n"+
			"full avg10=0.00 avg60=0.00 avg300=0.00 total=0\n", 0, 0444)
	}
	f.File("/proc/vmstat", "pgfault 12\noom_kill 0\n", 0, 0444)
	f.File("/proc/sys/fs/inotify/max_user_watches", "524288\n", 0, 0644)
	f.File("/proc/sys/fs/inotify/max_user_instances", "128\n", 0, 0644)
	f.File(paths.Config, Minimal, 0, 0644)
	f.Free["/"] = 10 << 30
	f.Free["/var"] = 2 << 30
	f.Free["/home"] = 8 << 30
	f.Free["/tmp"] = 1 << 29
	script := func(out string, argv ...string) { f.Script(system.Result{Out: out}, argv...) }
	script("amd64\n", "dpkg", "--print-architecture")
	script("running\n", "systemctl", "is-system-running")
	script("0\n", system.FailedUnits()...)
	for _, pkg := range []string{"cloud-init", "unattended-upgrades", "openssh-server"} {
		f.Package(pkg, "1")
	}
	script("", "dpkg", "--audit")
	script("APT::Periodic::Unattended-Upgrade \"1\";\n", "apt-config", "dump")
	f.Script(system.Result{Code: 1, Err: "User dev is not allowed to run sudo on this host."},
		"sudo", "-n", "-l", "-U", "dev")
	script("port 22\npermitrootlogin prohibit-password\npasswordauthentication no\n"+
		"authorizedkeysfile .ssh/authorized_keys\npubkeyauthentication yes\n"+SSHKeyPolicy, system.RootSSH()...)
	return f
}
