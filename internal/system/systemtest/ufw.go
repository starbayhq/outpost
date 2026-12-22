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

// UFWPorts writes matching UFW descriptors and packet filter lines for each family.
func (f *Fake) UFWPorts(ports ...string) {
	for _, r := range []struct{ path, chain, any string }{
		{distro.UFWRules, "ufw-user-input", "0.0.0.0/0"},
		{distro.UFW6Rules, "ufw6-user-input", "::/0"},
	} {
		var b strings.Builder
		fmt.Fprintf(&b, "*filter\n:%s - [0:0]\n### RULES ###\n", r.chain)
		for _, port := range ports {
			fmt.Fprintf(&b, "\n### tuple ### allow tcp %s %s any %s in\n-A %s -p tcp --dport %s -j ACCEPT\n", port, r.any, r.any, r.chain, port)
		}
		if len(ports) != 0 {
			b.WriteString("\n### END RULES ###\n")
		}
		f.File(r.path, b.String()+"COMMIT\n", 0, 0640)
	}
}
