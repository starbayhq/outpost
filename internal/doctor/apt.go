package doctor

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/system"
)

func (m *Measurements) packageFindings(s system.Facts) (Finding, Finding, Finding) {
	names := []string{distro.FirewallPackage, distro.UpdatesPackage}
	root := s.Euid() == 0
	if root {
		names = append(names, distro.SSHServerPackage)
	}
	missing, err := system.MissingPackages(s, names)
	status := func(name string) (bool, error) {
		if err != nil {
			// Retry independently so one incomplete package cannot obscure the other findings.
			return system.PackageStatus(s, name)
		}
		return !slices.Contains(missing, name), nil
	}
	var serverAbsent bool
	if root {
		present, err := status(distro.SSHServerPackage)
		serverAbsent = err == nil && !present
	}
	ufw, ufwErr := status(distro.FirewallPackage)
	updates, updatesErr := status(distro.UpdatesPackage)
	return ssh(s, serverAbsent), m.firewall(s, ufw, ufwErr), unattended(s, updates, updatesErr)
}

func packageAudit(s system.Facts) Finding {
	const title = "Apt and dpkg"
	r := s.Query(system.PackageAudit()...)
	if r.Code != 0 {
		return Finding{title, unknown, "Cannot complete dpkg --audit. Inspect the package database."}
	}
	if strings.TrimSpace(r.Out) != "" || strings.TrimSpace(r.Err) != "" {
		return Finding{title, fail, "Package database needs attention. Inspect dpkg --audit before using apt."}
	}
	return Finding{title, pass, "dpkg --audit reports no problems."}
}

const aptVersion = `[0-9][a-zA-Z0-9.+:~-]*`

var aptRow = regexp.MustCompile(`^([a-z0-9][a-z0-9.+-]*)/([a-zA-Z0-9.+_~:/,-]+) ` +
	aptVersion + ` ([a-z0-9-]+) \[(installed(?:,automatic)?|upgradable from: ` + aptVersion + `)\]\n$`)

func (metrics *Measurements) pendingUpdates(s system.Facts) Finding {
	const title = "Pending updates"
	unavailable := Finding{title, unknown, "Cannot count pending packages. Check the local APT lists."}
	r := s.Query(system.AptPending()...)
	if r.Code != 0 || r.Err != "" {
		return unavailable
	}
	seen := make(map[[2]string]bool)
	count, indexed := 0, false
	for line := range strings.Lines(r.Out) {
		m := aptRow.FindStringSubmatch(line)
		if m == nil || m[2] == "now" {
			return unavailable
		}
		key := [2]string{m[1], m[3]}
		if seen[key] {
			return unavailable
		}
		seen[key] = true
		indexed = indexed || m[1] == "apt"
		if strings.HasPrefix(m[4], "upgradable from: ") {
			count++
		} else if m[1] != "apt" {
			return unavailable
		}
	}
	if !indexed {
		return unavailable
	}
	metrics.PendingUpdates = &count
	if count == 0 {
		return Finding{title, pass, "No pending package updates in local APT lists."}
	}
	return Finding{title, warn, fmt.Sprintf("%d pending in local APT lists (all origins). Review apt list --upgradable.", count)}
}

const updatesTitle = "Security updates"

func unattended(s system.Facts, present bool, err error) Finding {
	if err != nil {
		return Finding{updatesTitle, unknown, "Cannot inspect the " + distro.UpdatesPackage + " package."}
	}
	if !present {
		return Finding{updatesTitle, warn,
			"Unattended upgrades are absent. Review how the host receives security updates."}
	}
	r := s.Query(system.AptConfig()...)
	if r.Code != 0 || strings.TrimSpace(r.Out) == "" {
		return Finding{updatesTitle, unknown, "Cannot read apt settings for unattended upgrades."}
	}
	return periodicUpgrades(r.Out)
}

func periodicUpgrades(settings string) Finding {
	enabled, interval, security := "1", "0", false
	for line := range strings.SplitSeq(settings, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}
		value = strings.Trim(strings.TrimSuffix(value, ";"), "\"")
		switch key {
		case "APT::Periodic::Enable":
			enabled = value
		case "APT::Periodic::Unattended-Upgrade":
			interval = value
		case "Unattended-Upgrade::Allowed-Origins::":
			// Legacy pairs treat commas as literal characters.
			if strings.Contains(value, ",") {
				continue
			}
			origin, suite, ok := strings.Cut(value, ":")
			if !ok {
				origin, suite, _ = strings.Cut(value, " ")
			}
			security = security || selectsSecurity("o="+origin+",a="+suite)
		case "Unattended-Upgrade::Origins-Pattern::":
			security = security || selectsSecurity(value)
		}
	}
	days, err := strconv.ParseUint(interval, 10, 32)
	always := interval == "always"
	switch {
	case enabled != "0" && enabled != "1", !always && err != nil:
		return Finding{updatesTitle, unknown, "Unrecognized settings. Review apt's periodic upgrade configuration."}
	case enabled == "0", !always && days == 0:
		return Finding{updatesTitle, warn, "Periodic unattended upgrades are disabled. Review apt's update schedule."}
	case !security:
		return Finding{updatesTitle, unknown,
			"Periodic unattended upgrades are enabled. Verify the allowed origins " +
				"cover security updates."}
	}
	return Finding{updatesTitle, pass, "Periodic unattended upgrades and a security origin are configured."}
}

// updateNames expands the variables unattended-upgrades accepts in its origins.
var updateNames = strings.NewReplacer("${distro_id}", distro.Name, "${distro_codename}", distro.Codename)

// selectsSecurity reports whether an unattended-upgrades pattern covers the whole
// security suite. Every field must match the suite's release metadata. A component
// or site narrows the pattern, so neither counts.
func selectsSecurity(pattern string) bool {
	// Python's fnmatch and Go's path.Match disagree on character classes and escapes.
	if strings.ContainsAny(pattern, "[]\\") {
		return false
	}
	for field := range strings.SplitSeq(updateNames.Replace(pattern), ",") {
		key, value, _ := strings.Cut(field, "=")
		var want string
		switch strings.TrimSpace(key) {
		case "o", "origin", "l", "label":
			want = distro.Name
		case "a", "archive", "suite":
			want = distro.Codename + "-security"
		case "n", "codename":
			want = distro.Codename
		}
		if match, _ := path.Match(strings.TrimSpace(value), want); !match || want == "" {
			return false
		}
	}
	return true
}
