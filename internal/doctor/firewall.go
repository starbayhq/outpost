package doctor

import (
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/ufw"
)

func (m *Measurements) firewall(s system.Facts, present bool, err error) Finding {
	const title = "Firewall"
	if err != nil {
		return Finding{title, unknown, "Cannot determine whether UFW is installed. Check the package database."}
	}
	if !present {
		return Finding{title, warn, "UFW is absent. Review how this host restricts inbound access."}
	}
	cfg, err := ufw.Inspect(s)
	if err != nil {
		return Finding{title, unknown, err.Error()}
	}
	m.UFWEnabled = &cfg.Enabled
	switch {
	case cfg.Warning != "":
		state := "disabled"
		if cfg.Enabled {
			state = "enabled"
		}
		return Finding{title, warn, "UFW is configured as " + state + ". " + cfg.Warning + " Review inbound access."}
	case !cfg.Enabled:
		return Finding{title, warn, "UFW is configured as disabled. Review inbound access and allow SSH before enabling it."}
	}
	const enabled = "UFW is configured as enabled. "
	v4, v6 := inputPolicies(s)
	if v4 == "" || v6 == "" {
		return Finding{title, unknown, enabled + "Cannot confirm both live input policies. Check firewall rules as root."}
	}
	m.IPv4Input, m.IPv6Input = v4, v6
	if v4 != "drop" || v6 != "drop" {
		return Finding{title, warn, enabled + "The IPv4 or IPv6 INPUT policy is ACCEPT. Review live firewall rules."}
	}
	return Finding{title, pass, enabled + "IPv4 and IPv6 INPUT policies are DROP. Verify allow rules and external reachability separately."}
}

// Inspect only the conventional iptables-nft base chains. Never treat their
// default policies as evidence about individual packets or earlier rules.
func inputPolicies(s system.Facts) (string, string) {
	if node, err := s.Stat("/sys/module/nf_tables"); s.Euid() != 0 || err != nil || !node.Mode.IsDir() {
		return "", ""
	}
	if _, err := s.Stat(distro.NFT); errors.Is(err, fs.ErrNotExist) {
		return xtablesInput(s, distro.IPTablesSave), xtablesInput(s, distro.IP6TablesSave)
	}
	var data struct {
		Nftables []struct {
			Chain struct{ Family, Table, Name, Type, Hook, Policy string }
		}
	}
	r := s.Query(system.FilterChains()...)
	if r.Code != 0 || r.Err != "" || json.Unmarshal([]byte(r.Out), &data) != nil {
		return "", ""
	}
	policy := make(map[string]string)
	for _, row := range data.Nftables {
		c := row.Chain
		if c.Table != "filter" || c.Name != "INPUT" || c.Family != "ip" && c.Family != "ip6" {
			continue
		}
		if policy[c.Family] != "" || c.Type != "filter" || c.Hook != "input" || c.Policy != "drop" && c.Policy != "accept" {
			return "", ""
		}
		policy[c.Family] = c.Policy
	}
	return policy["ip"], policy["ip6"]
}

var inputHeader = regexp.MustCompile(`^:INPUT (DROP|ACCEPT) \[[0-9]+:[0-9]+\]$`)

// Minimal UFW installs can lack nft. Use the current rules in memory without
// -t (which can load modules). Keep only the filter table's INPUT policy.
func xtablesInput(s system.Facts, program string) string {
	r := s.Query(program)
	_, table, ok := strings.Cut(r.Out, "\n*filter\n")
	if r.Code != 0 || r.Err != "" || !ok || strings.Contains(table, "\n*filter\n") || strings.Contains(r.Out, "# Table `filter'") {
		return ""
	}
	body, _, complete := strings.Cut(table, "\nCOMMIT\n")
	first, _, _ := strings.Cut(body, "\n")
	m := inputHeader.FindStringSubmatch(first)
	if !complete || m == nil || strings.Contains(body, "\n:INPUT ") || strings.Contains(body, "\n*") {
		return ""
	}
	return strings.ToLower(m[1])
}
