// Package distro holds the target release, host tools and package data.
// Both the system boundary and components consume it without probing the host.
package distro

import _ "embed"

const (
	ID       = "ubuntu"
	Name     = "Ubuntu"
	Server   = Name + " Server"
	Release  = "26.04"
	Codename = "resolute"

	// Ubuntu installs GNU tools alongside an alternate coreutils implementation.
	GNUCoreutilsPackage = "gnu-coreutils"
	GNUPrefix           = "gnu"
	GNUCoreutils        = "/usr/bin/" + GNUPrefix
	SSHService          = "ssh"
	UFW                 = "/usr/sbin/ufw"
	NFT                 = "/usr/sbin/nft"
	IPTablesSave        = "/usr/sbin/iptables-nft-save"
	IP6TablesSave       = "/usr/sbin/ip6tables-nft-save"
	UFWDir              = "/etc/ufw/"
	UFWTemplates        = "/usr/share/ufw/"
	UFWConfig           = UFWDir + "ufw.conf"
	UFWDefaults         = "/etc/default/ufw"
	UFWRules            = UFWDir + "user.rules"
	UFW6Rules           = UFWDir + "user6.rules"
	AptConfig           = "/etc/apt/apt.conf.d/"
	SSHServerPackage    = "openssh-server"
	UpdatesPackage      = "unattended-upgrades"
	FirewallPackage     = "ufw"
	TailscalePackage    = "tailscale"
	AptSources          = "/etc/apt/sources.list.d/"
	FDExecutable        = "/usr/bin/fdfind"
)

// CorePackages returns a fresh list in plan order.
func CorePackages() []string {
	return []string{
		"git", "curl", "ca-certificates", "jq", "unzip", "ripgrep",
		"fd-find", "fzf", "neovim", "gcc", "g++", "make",
	}
}

// DockerPackages includes the rootless runtime's Ubuntu dependencies.
func DockerPackages() []string {
	return []string{
		"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin",
		"docker-compose-plugin", "docker-ce-rootless-extras", "uidmap", "slirp4netns",
	}
}

//go:embed ubuntu/outpost-docker.sources
var dockerSource string

//go:embed ubuntu/outpost-tailscale.sources
var tailscaleSource string

// DockerSource and TailscaleSource each include the repository's signing key.
func DockerSource() string    { return dockerSource }
func TailscaleSource() string { return tailscaleSource }
