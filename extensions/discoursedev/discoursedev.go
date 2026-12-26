// Package discoursedev installs the Discourse dv CLI independently of Docker.
package discoursedev

import (
	_ "embed"
	"time"

	"github.com/starbayhq/outpost"
)

var (
	//go:embed scripts/common.py
	common string
	//go:embed scripts/action.py
	manage string
	//go:embed scripts/dv
	install string
	//go:embed scripts/dv.check
	verify string
	//go:embed scripts/update-dv
	update string

	installDV = common + manage + install
	checkDV   = common + verify
	updateDV  = common + manage + update
)

// Component pins dv for the configured developer and checks it without running mise.
func Component(outpost.Config) outpost.Component {
	return outpost.Component{
		Name:     "discourse-dev",
		Requires: []string{"workbench"},
		Resources: []outpost.Resource{
			outpost.Script{
				Name: "dv", Kind: "setup", As: "developer", Timeout: 5 * time.Minute,
				Summary: "Install dv with mise and create ~/.config/mise/conf.d/dv.toml at 1.0.116 if absent",
				Body:    installDV,
				Check:   checkDV,
			},
			outpost.Script{
				Name: "update-dv", Kind: "operation", As: "developer", Timeout: 5 * time.Minute,
				Summary: "Update the pinned dv CLI to the latest stable release",
				Body:    updateDV,
				Effect:  "changes", Stdin: "none", Output: "Silent on success. Diagnostics on stderr.",
				Prerequisites: "Working dv setup, reviewed mise and access to GitHub releases.",
				Verify:        "Check discourse-dev/dv in status and compare the version in ~/.config/mise/conf.d/dv.toml with the release.",
			},
		},
	}
}
