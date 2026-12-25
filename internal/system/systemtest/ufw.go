package systemtest

import (
	"fmt"
	"strings"

	"github.com/starbayhq/outpost/internal/distro"
)

// UFWDefaults contains the activation settings from the Ubuntu package.
const UFWDefaults = "IPV6=yes\nDEFAULT_INPUT_POLICY=\"DROP\"\nDEFAULT_OUTPUT_POLICY=\"ACCEPT\"\n" +
	"DEFAULT_FORWARD_POLICY=\"DROP\"\nDEFAULT_APPLICATION_POLICY=\"SKIP\"\nMANAGE_BUILTINS=no\n"

// UFWFiles supplies a disabled installation with empty saved rules.
func (f *Fake) UFWFiles() {
	f.File(distro.UFWConfig, "ENABLED=no\n", 0, 0644)
	f.File(distro.UFWDefaults, UFWDefaults, 0, 0644)
	for _, name := range []string{"before.rules", "before6.rules", "after.rules", "after6.rules", "before.init", "after.init"} {
		f.File(distro.UFWDir+name, "package template\n", 0, 0640)
		f.File(distro.UFWTemplates+name, "package template\n", 0, 0644)
	}
	f.UFWPorts()
}

// UFWPorts writes the files UFW 0.36.2 ships when no port is given. Otherwise it writes
// the files that ufw allow saves for the ports at the default log level.
func (f *Fake) UFWPorts(ports ...string) {
	const limit = "-A ufw-user-limit -m limit --limit 3/minute -j LOG --log-prefix \"[UFW LIMIT BLOCK] \"\n" +
		"-A ufw-user-limit -j REJECT\n-A ufw-user-limit-accept -j ACCEPT\n"
	const logging = " before-logging-input before-logging-output before-logging-forward user-logging-input user-logging-output" +
		" user-logging-forward after-logging-input after-logging-output after-logging-forward logging-deny logging-allow"
	for _, r := range []struct{ path, prefix, any, limits, stock, saved string }{
		{distro.UFWRules, "ufw", "0.0.0.0/0", " user-limit user-limit-accept", limit,
			"\n### RATE LIMITING ###\n" + limit + "### END RATE LIMITING ###\n"},
		{distro.UFW6Rules, "ufw6", "::/0", "", "", ""},
	} {
		chains, body := "user-input user-output user-forward", r.stock
		if len(ports) != 0 {
			chains, body = chains+logging, ""
			for _, port := range ports {
				body += fmt.Sprintf("\n### tuple ### allow tcp %s %s any %s in\n-A %s-user-input -p tcp --dport %s -j ACCEPT\n",
					port, r.any, r.any, r.prefix, port)
			}
			body += "\n### END RULES ###\n\n### LOGGING ###\n" + strings.ReplaceAll(`-A ufw-after-logging-input -j LOG --log-prefix "[UFW BLOCK] " LIMIT
-A ufw-after-logging-forward -j LOG --log-prefix "[UFW BLOCK] " LIMIT
-I ufw-logging-deny -m conntrack --ctstate INVALID -j RETURN LIMIT
-A ufw-logging-deny -j LOG --log-prefix "[UFW BLOCK] " LIMIT
-A ufw-logging-allow -j LOG --log-prefix "[UFW ALLOW] " LIMIT
`, "LIMIT", "-m limit --limit 3/min --limit-burst 10") + "### END LOGGING ###\n" + r.saved
			body = strings.ReplaceAll(body, " ufw-", " "+r.prefix+"-")
		}
		data := "*filter\n"
		for _, chain := range strings.Fields(chains + r.limits) {
			data += ":" + r.prefix + "-" + chain + " - [0:0]\n"
		}
		f.File(r.path, data+"### RULES ###\n"+body+"COMMIT\n", 0, 0640)
	}
}
