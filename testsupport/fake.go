// Package testsupport runs extension tests against Outpost's in-memory host.
// Use the same component factories in a test as in the custom binary.
package testsupport

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

// Fake records host calls while keeping files, accounts and command results in memory.
// Use [New], [Ubuntu], [FreshCloud] or [Workbench] to initialize a fixture and Mutations to inspect attempted writes.
type Fake = systemtest.Fake

// New returns a Linux fake with an empty root directory and initialized fixture maps.
func New() *Fake {
	return systemtest.New()
}

// Ubuntu returns an Ubuntu 26.04 amd64 fake with root and dev accounts, a minimal
// configuration and scripted system queries.
func Ubuntu() *Fake {
	return systemtest.Ubuntu()
}

// FreshCloud returns a root-only Ubuntu 26.04 amd64 fixture without an Outpost
// configuration. It models the stock first install, including creation of dev
// from a synthetic SSH key. Extension scripts still need their own fixtures.
func FreshCloud() *Fake {
	f := systemtest.Workbench()
	f.VendorHost()
	for _, pkg := range []string{"jq", "ripgrep", "fd-find", "fzf", "neovim", "gcc", "g++", "make"} {
		f.Package(pkg, "")
	}
	delete(f.Nodes, paths.FDFind)
	delete(f.Nodes, paths.FDLink)
	delete(f.Nodes, paths.Config)
	delete(f.Nodes, "/etc/outpost")
	delete(f.Accounts, "dev")
	f.File("/etc/passwd", "root:x:0:0::/root:/bin/bash\n", 0, 0644)
	delete(f.Env, "SUDO_USER")
	for path := range f.Nodes {
		if path == "/home/dev" || strings.HasPrefix(path, "/home/dev/") {
			delete(f.Nodes, path)
		}
	}
	f.Dir("/root/.ssh", 0, 0700)
	f.File("/root/.ssh/authorized_keys", systemtest.TestKey()+" fixture\n", 0, 0600)
	f.Dir("/etc/ssh/sshd_config.d", 0, 0755)
	f.Package("ufw", "1")
	f.UFWFiles()
	f.Env["SSH_CONNECTION"] = "203.0.113.1 50000 203.0.113.10 22"
	const swapHeader = "Filename Type Size Used Priority\n"
	f.File("/proc/swaps", swapHeader, 0, 0444)
	f.Dir("/etc/sysctl.d", 0, 0755)
	f.Free["/"] = 80 << 30

	// Reflect the external commands' effects in the fake's live facts.
	ssh := []string{"sshd", "-T", "-C", "user=root"}
	const hardened = "port 22\npermitrootlogin prohibit-password\npasswordauthentication no\nkbdinteractiveauthentication no\n" +
		"authorizedkeysfile .ssh/authorized_keys\npubkeyauthentication yes\nx11forwarding no\n" + systemtest.SSHKeyPolicy
	f.Script(outpost.Result{Out: hardened}, append(slices.Clone(ssh),
		"-o", "PermitRootLogin=prohibit-password", "-o", "PasswordAuthentication=no",
		"-o", "KbdInteractiveAuthentication=no", "-o", "X11Forwarding=no")...)
	install := f.OnExecute
	f.OnExecute = func(argv []string) (outpost.Result, error) {
		switch {
		case slices.Equal(argv, []string{"useradd", "--create-home", "--home-dir", "/home/dev",
			"--shell", "/bin/bash", "--user-group", "--groups", "", "--", "dev"}):
			f.Account("dev", 1000, "/home/dev", "/bin/bash")
			f.Nodes["/etc/passwd"].Data += "dev:x:1000:1000::/home/dev:/bin/bash\n"
		case slices.Equal(argv, []string{"systemctl", "try-reload-or-restart", "ssh.service"}):
			f.Script(outpost.Result{Out: hardened}, ssh...)
		case slices.Equal(argv, []string{"/usr/sbin/ufw", "allow", "22/tcp"}):
			f.UFWPorts("22")
		case slices.Equal(argv, []string{"/usr/sbin/ufw", "--force", "enable"}):
			f.Nodes["/etc/ufw/ufw.conf"].Data = "ENABLED=yes\n"
		case slices.Equal(argv, []string{"/usr/sbin/mkswap", "--file", "--size", "4G", "/swapfile"}):
			f.File("/swapfile", "", 0, 0600)
		case slices.Equal(argv, []string{"systemctl", "enable", "--now", "swapfile.swap"}):
			const size = "4194300"
			f.Nodes["/proc/swaps"].Data = swapHeader + "/swapfile file " + size + " 0 -2\n"
			if mem := f.Nodes[paths.Meminfo]; mem != nil {
				for _, field := range []string{"SwapTotal", "SwapFree"} {
					mem.Data = strings.Replace(mem.Data, field+": 0 kB", field+": "+size+" kB", 1)
				}
			}
		}
		if len(argv) > 8 && argv[0] == "apt-get" && argv[1] == "install" && slices.Contains(argv[8:], "fd-find") {
			f.File(paths.FDFind, "", 0, 0755)
		}
		return install(argv)
	}
	return f
}

// Workbench returns an [Ubuntu] fake with no pending changes under its minimal
// configuration. Managed launchers and home entries let tests focus on extensions.
func Workbench() *Fake {
	f := systemtest.Workbench()
	for _, name := range []string{"mise", "tree-sitter", "gh", "rex"} {
		tool, ok := components.WorkbenchTool(outpost.Config{}, name)
		if !ok || f.InstallTool(context.Background(), tool) != nil {
			panic("cannot seed Workbench fixture for " + name)
		}
	}
	f.Calls = nil
	for _, dir := range []string{"projects", ".local/bin", ".config", ".config/nvim"} {
		f.Dir("/home/dev/"+dir, 1000, 0755)
	}
	f.File("/home/dev/.config/mise/config.toml", "", 1000, 0644)
	return f
}

// Run invokes the CLI on f with the supplied streams and returns its exit code.
// A test can capture stdout and stderr separately and check the recorded host calls.
//
//	host := testsupport.Ubuntu()
//	var stdout, stderr bytes.Buffer
//	code := testsupport.Run([]string{"version"}, host, nil, &stdout, &stderr, webapp)
//	if code != 0 || len(host.Mutations()) != 0 {
//		t.Fatalf("exit %d, mutations %v, stderr %s", code, host.Mutations(), &stderr)
//	}
func Run(
	args []string, f *Fake, in io.Reader, out, stderr io.Writer,
	extra ...func(outpost.Config) outpost.Component,
) int {
	return cli.RunContext(context.Background(), nil, args, f, in, out, stderr, extra...)
}

// RunForMachine exercises the same claim checks as outpost.MainForMachine.
func RunForMachine(
	name string, args []string, f *Fake, in io.Reader, out, stderr io.Writer,
	extra ...func(outpost.Config) outpost.Component,
) int {
	return cli.RunContext(context.Background(), &name, args, f, in, out, stderr, extra...)
}

// InstalledFiles lists final path, UID:GID, mode and SHA-256 in write order.
// Call after a successful fake apply with synthetic inputs and a fresh call log.
func InstalledFiles(f *Fake) []string {
	var files []string
	for _, c := range f.Calls {
		var path string
		switch {
		case c.Method == "WriteFileAtomic":
			path = c.Args[0]
		case c.Method == "DevRun" && c.Args[0] == "dd":
			path = strings.TrimPrefix(c.Args[1], "of=")
		case c.Method == "DevRun" && c.Args[0] == "mv":
			path = c.Args[len(c.Args)-1]
		default:
			continue
		}
		if n := f.Nodes[path]; n != nil && n.Mode.IsRegular() {
			files = append(files, fmt.Sprintf("%s %d:%d %04o %x", path, n.UID, n.GID, n.Mode, sha256.Sum256([]byte(n.Data))))
		}
	}
	return files
}
