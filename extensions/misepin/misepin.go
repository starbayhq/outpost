// Package misepin supplies developer scripts for Workbench's mise installation.
package misepin

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"time"

	"github.com/starbayhq/outpost"
)

//go:embed scripts/probe.py
var probe string

//go:embed scripts/install.py
var install string

// NodeCheck returns a developer probe for the Workbench Node pin and required commands.
func NodeCheck(required ...string) string {
	names, _ := json.Marshal(append([]string{}, required...))
	return probe + fmt.Sprintf("check('node', required=%s)\n", names)
}

var stable = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// Go pins the requested version of Go, including on existing installations.
func Go(version string) outpost.Script {
	return setup("go", version, "Install and pin Go "+version+" with mise", 15*time.Minute)
}

// Lazygit selects the initial release only if the developer has no pin.
func Lazygit(initial string) outpost.Script {
	return setup("lazygit", initial, "Install lazygit with mise (initial pin "+initial+")", 5*time.Minute)
}

func setup(name, version, summary string, timeout time.Duration) outpost.Script {
	if !stable.MatchString(version) {
		return outpost.Script{} // Reject the declaration during catalog validation.
	}
	args := fmt.Sprintf("(%q, %q)\n", name, version)
	return outpost.Script{Name: name, Kind: "setup", As: "developer", Summary: summary, Timeout: timeout,
		Body: probe + install + "apply" + args, Check: probe + "check" + args}
}

// UpdateLazygit requests a stable release and refuses downgrades.
func UpdateLazygit() outpost.Script {
	s := outpost.DeveloperOperation("update-lazygit", "Update lazygit to the latest stable release", 5*time.Minute,
		probe+install+"apply('lazygit', None)\n")
	s.Effect, s.Stdin, s.Output = "changes", "none", "Current and target versions"
	s.Prerequisites, s.Verify = "Existing lazygit pin and working mise.", "Check lazygit --version as the developer."
	return s
}
