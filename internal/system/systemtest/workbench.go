package systemtest

import (
	"io/fs"

	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
)

// Workbench adds the installed core packages and the fd launcher to the Ubuntu fixture.
func Workbench() *Fake {
	f := Ubuntu()
	for _, n := range []string{
		"git", "curl", "ca-certificates", "jq", "unzip", "ripgrep",
		"fd-find", "fzf", "neovim", "gcc", "g++", "make",
	} {
		f.Package(n, "1")
	}
	f.Dir("/usr/local/bin", 0, 0755)
	f.File(paths.FDFind, "", 0, 0755)
	f.Link(paths.FDLink, paths.FDFind)
	return f
}

// ClaimMachine gives the fake a matching identity and claim. Use a synthetic
// 32-digit hexadecimal ID without a trailing newline.
func (f *Fake) ClaimMachine(name, id string) {
	f.File("/etc/machine-id", id+"\n", 0, 0444)
	f.File("/etc/outpost-machine", name+" "+id+"\n", 0, 0644)
}

// Package scripts dpkg-query for n. An empty version marks the package absent.
func (f *Fake) Package(n, version string) {
	r := system.Result{Out: n + "\tii \t" + version + "\n"}
	if version == "" {
		r = system.Result{Code: 1, Err: "dpkg-query: no packages found matching " + n}
	}
	f.Script(r, system.PackageLookup(n)...)
}

// VendorPackages lists the packages requested by the Docker and baseline fixtures.
var VendorPackages = []string{
	"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin",
	"docker-compose-plugin", "docker-ce-rootless-extras", "uidmap", "slirp4netns", "tailscale",
}

// VendorHost adds the directories the docker and baseline components write to,
// marks their packages absent, and lets apt-get install what it is asked for.
func (f *Fake) VendorHost() {
	for _, d := range []string{
		"/etc/systemd/system", "/etc/modules-load.d", "/etc/apt/sources.list.d",
		"/etc/apt/apt.conf.d", "/var/lib/systemd/linger",
	} {
		f.Dir(d, 0, 0755)
	}
	f.File("/dev/null", "", 0, fs.ModeDevice|fs.ModeCharDevice|0666)
	for _, p := range VendorPackages {
		f.Package(p, "")
	}
	f.OnExecute = func(a []string) (system.Result, error) {
		if len(a) > 8 && a[1] == "install" {
			for _, p := range a[8:] {
				f.Package(p, "1")
			}
		}
		return system.Result{}, nil
	}
}
