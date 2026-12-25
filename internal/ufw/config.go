// Package ufw inspects UFW configuration without running UFW or inferring live rules.
package ufw

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/system"
)

// Config describes the settings relevant to activation.
type Config struct {
	Enabled bool
	Warning string
}

// Inspect reads the state and defaults of an installed UFW package.
func Inspect(s system.Facts) (Config, error) {
	var cfg Config
	state := settings(s, distro.UFWConfig)["ENABLED"]
	if state != "yes" && state != "no" {
		return cfg, errors.New("Cannot determine UFW state. Check ENABLED and file access in " + distro.UFWConfig + ".")
	}
	cfg.Enabled = state == "yes"
	defaults := settings(s, distro.UFWDefaults)
	for _, key := range []string{"DEFAULT_INPUT_POLICY", "IPV6", "DEFAULT_OUTPUT_POLICY", "MANAGE_BUILTINS", "DEFAULT_FORWARD_POLICY", "DEFAULT_APPLICATION_POLICY"} {
		switch key + "=" + defaults[key] {
		case "DEFAULT_INPUT_POLICY=DROP", "IPV6=yes", "DEFAULT_OUTPUT_POLICY=ACCEPT", "MANAGE_BUILTINS=no",
			"DEFAULT_FORWARD_POLICY=DROP", "DEFAULT_FORWARD_POLICY=REJECT",
			"DEFAULT_APPLICATION_POLICY=SKIP", "DEFAULT_APPLICATION_POLICY=DROP", "DEFAULT_APPLICATION_POLICY=REJECT":
			continue
		case "DEFAULT_INPUT_POLICY=ACCEPT", "DEFAULT_INPUT_POLICY=REJECT":
			cfg.Warning = "UFW incoming policy is not DROP."
		case "IPV6=no":
			cfg.Warning = "UFW IPv6 support is disabled."
		case "DEFAULT_OUTPUT_POLICY=DROP", "DEFAULT_OUTPUT_POLICY=REJECT":
			cfg.Warning = "UFW restricts outbound traffic by default."
		case "MANAGE_BUILTINS=yes":
			cfg.Warning = "With MANAGE_BUILTINS=yes, UFW can flush rules managed by other tools."
		case "DEFAULT_FORWARD_POLICY=ACCEPT", "DEFAULT_APPLICATION_POLICY=ACCEPT":
			cfg.Warning = key + " allows traffic by default."
		default:
			return cfg, fmt.Errorf("Cannot determine UFW policy. Check %s in %s.", key, distro.UFWDefaults)
		}
		break
	}
	return cfg, nil
}

var framework = []string{
	distro.UFWDir + "before.rules", distro.UFWDir + "before6.rules", distro.UFWDir + "before.init",
	distro.UFWDir + "after.rules", distro.UFWDir + "after6.rules", distro.UFWDir + "after.init",
}

// CheckAbsent guards against reinstalling over residual configuration.
func CheckAbsent(s system.Facts) error {
	for _, path := range append([]string{distro.UFWConfig, distro.UFWDefaults, distro.UFWRules, distro.UFW6Rules}, framework...) {
		_, err := s.Lstat(path)
		if !errors.Is(err, fs.ErrNotExist) || system.TrustedDirectory(s, filepath.Dir(path), true) != nil {
			return fmt.Errorf("UFW package is absent. Review %s before installation.", path)
		}
	}
	return nil
}

// RuleConflict preserves customized user rules. Only plain allows for the
// reviewed ports can be reused. Each successful allow must have persisted in
// both families before another rule is added or the firewall is enabled.
func RuleConflict(s system.Facts, ports []string, required int) string {
	// Other rule files and hooks can override a saved SSH allowance. Compare
	// them to this installation's package templates, including vendor symlinks.
	for _, path := range framework {
		template, err := s.Resolve(distro.UFWTemplates + filepath.Base(path))
		if data := readFile(s, path); data == "" || err != nil || !strings.HasPrefix(template, distro.UFWTemplates) || data != readFile(s, template) {
			return "Cannot confirm stock " + path + ". Review UFW rules and hooks before enabling it."
		}
	}
	for _, family := range []struct{ path, chain, any string }{
		{distro.UFWRules, "ufw-user-input", "0.0.0.0/0"},
		{distro.UFW6Rules, "ufw6-user-input", "::/0"},
	} {
		data := readFile(s, family.path)
		if !sshRules(data, family.chain, family.any, ports, required) {
			return "Cannot confirm the expected SSH allowances in " + family.path + ". Review saved rules before enabling UFW."
		}
	}
	return ""
}

const (
	hook     = `(?:input|output|forward)`
	logLimit = ` -m limit --limit 3/min --limit-burst 10`
)

// The packaged templates omit END RULES. Permit only chain declarations before
// the UI section and the exact lines UFW writes after it. Logging chains run before
// the SSH allowance, so a REJECT rule there would block new logins.
var ruleHeader = regexp.MustCompile(`^\*filter\n(?::ufw6?-[a-z-]+ - \[0:0\]\n)+$`)
var ruleTail = regexp.MustCompile(`^(?:\n|### (?:END )?(?:LOGGING|RATE LIMITING) ###\n|` +
	`-A ufw6?-after-logging-` + hook + ` -j LOG --log-prefix "\[UFW (?:BLOCK|ALLOW)\] "(?:` + logLimit + `)?\n|` +
	`-A ufw6?-logging-deny -m conntrack --ctstate INVALID -j LOG --log-prefix "\[UFW AUDIT INVALID\] "(?:` + logLimit + `)?\n|` +
	`-A ufw6?-logging-(?:deny -j LOG --log-prefix "\[UFW BLOCK|allow -j LOG --log-prefix "\[UFW ALLOW)\] "(?:` + logLimit + `)?\n|` +
	`-I ufw6?-before-logging-` + hook + ` -j LOG --log-prefix "\[UFW AUDIT\] "(?:(?: -m conntrack --ctstate NEW)?` + logLimit + `)?\n|` +
	`-I ufw6?-user-logging-` + hook + ` -j RETURN\n|` +
	`-I ufw6?-logging-deny -m conntrack --ctstate INVALID -j RETURN` + logLimit + `\n|` +
	`-A ufw6?-user-limit -m limit --limit 3/minute -j LOG --log-prefix "\[UFW LIMIT BLOCK\] "\n|` +
	`-A ufw6?-user-limit -j REJECT\n|-A ufw6?-user-limit-accept -j ACCEPT\n)*COMMIT\n$`)

func sshRules(data, chain, any string, ports []string, required int) bool {
	header, rest, ok := strings.Cut(data, "### RULES ###\n")
	if !ok || !ruleHeader.MatchString(header) || !strings.Contains(header, "\n:"+chain+" - [0:0]\n") {
		return false
	}
	rules, tail, end := strings.Cut(rest, "### END RULES ###\n")
	if !end {
		rules, tail = "", rest
	}
	for i, port := range ports {
		pair := fmt.Sprintf("### tuple ### allow tcp %s %s any %s in\n-A %s -p tcp --dport %s -j ACCEPT\n", port, any, any, chain, port)
		if before, after, saved := strings.Cut(rules, pair); saved {
			rules = before + after
		} else if i < required {
			return false
		}
	}
	// A chain of the other family belongs in the other file.
	family := " " + strings.TrimSuffix(chain, "user-input")
	return strings.Trim(rules, "\n") == "" && ruleTail.MatchString(tail) &&
		strings.Count(tail, " ufw") == strings.Count(tail, family)
}

// Each caller requires nonempty, trusted contents. Missing or unreadable files
// must never look like an empty rule set or valid settings.
func readFile(s system.Facts, path string) string {
	info, err := s.Lstat(path)
	if err != nil || !info.RootOwnedFile() || info.Mode.Perm()&0022 != 0 || system.TrustedDirectory(s, filepath.Dir(path), false) != nil {
		return ""
	}
	data, err := s.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

// Accept only literal assignments. Shell expressions or duplicate settings
// could override an earlier value. Never evaluate or print the file contents.
var assignment = regexp.MustCompile(`^([A-Z][A-Z0-9_]*)=([a-zA-Z0-9_./-]+|"[a-zA-Z0-9_./ -]*")$`)

func settings(s system.Facts, path string) map[string]string {
	data := readFile(s, path)
	values := make(map[string]string)
	for line := range strings.SplitSeq(data, "\n") {
		if text := strings.TrimSpace(line); text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		match := assignment.FindStringSubmatch(line)
		if match == nil || (path == distro.UFWConfig) != (match[1] == "ENABLED" || match[1] == "LOGLEVEL") {
			return nil
		}
		if _, duplicate := values[match[1]]; duplicate {
			return nil
		}
		values[match[1]] = strings.Trim(match[2], `"`)
	}
	return values
}
