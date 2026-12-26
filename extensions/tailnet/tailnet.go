// Package tailnet lets a server look up names in its tailnet and keep its own DNS.
package tailnet

import (
	"regexp"

	"github.com/starbayhq/outpost"
)

var valid = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}\.ts\.net$`)

// Names sends lookups under domain, such as "example.ts.net", to Tailscale's resolver on
// this machine. All other names keep the DNS servers the host already uses. Apply restarts
// systemd-resolved after a change. An invalid domain gives a resource that Outpost refuses.
func Names(domain string) outpost.Resource {
	if !valid.MatchString(domain) {
		return outpost.Script{}
	}
	return outpost.OwnedFile("/etc/systemd/dns-delegate.d/tailnet.dns-delegate",
		"# Managed by Outpost. Only names in the tailnet go to Tailscale.\n[Delegate]\nDNS=100.100.100.100\nDomains=~"+domain+"\n",
		0644, []string{"systemctl", "try-restart", "systemd-resolved.service"})
}
