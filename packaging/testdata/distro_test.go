// A fictitious release with unprefixed GNU utilities and its own apt layout.
// This file replaces the complete target profile only in TestAlternateProfile.
package distro

const (
	ID                  = "example"
	Name                = "Example"
	Server              = Name
	Release             = "42"
	Codename            = "sample"
	GNUCoreutilsPackage = "coreutils"
	GNUPrefix           = ""
	GNUCoreutils        = "/usr/bin/"
	SSHService          = "sshd"
	UFW                 = "/usr/bin/ufw"
	NFT                 = "/usr/bin/nft"
	IPTablesSave        = "/usr/bin/iptables-nft-save"
	IP6TablesSave       = "/usr/bin/ip6tables-nft-save"
	UFWDir              = "/etc/example/ufw/"
	UFWTemplates        = "/usr/share/example/ufw/"
	UFWConfig           = UFWDir + "ufw.conf"
	UFWDefaults         = "/etc/example/default/ufw"
	UFWRules            = UFWDir + "user.rules"
	UFW6Rules           = UFWDir + "user6.rules"
	AptConfig           = "/etc/example/apt.conf.d/"
	AptSources          = "/etc/example/sources.list.d/"
	SSHServerPackage    = "example-sshd"
	UpdatesPackage      = "example-updates"
	FirewallPackage     = "example-firewall"
	TailscalePackage    = "example-tailscale"
	FDExecutable        = "/usr/bin/example-fd"
)

func CorePackages() []string   { return []string{"example-tools", "example-fd"} }
func DockerPackages() []string { return []string{"example-docker"} }
func DockerSource() string     { return "fixture Docker source\n" }
func TailscaleSource() string  { return "fixture Tailscale source\n" }
