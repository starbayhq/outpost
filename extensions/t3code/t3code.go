// Package t3code installs the standalone T3 Code CLI and optionally manages a user service.
package t3code

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"regexp"
	"time"

	"github.com/starbayhq/outpost"
)

//go:embed scripts
var files embed.FS

var text = outpost.EmbeddedText(files)

//go:embed editor.service
var editorUnit string

// Component enables the standard loopback service on Linux amd64 after user-manager.
func Component(cfg outpost.Config) outpost.Component {
	c := Service(cfg, "outpost-t3code", editorUnit)
	c.Resources = append([]outpost.Resource{outpost.AptPackages("iproute2")}, c.Resources...)
	return c
}

// CLI seeds an absent launcher. The build chooses how to run and update it.
func CLI() outpost.Script {
	return outpost.Script{Name: "cli", Kind: "setup", As: "developer", Timeout: 15 * time.Minute,
		Summary: "Install the verified T3 Code CLI for Linux amd64 in ~/.local/bin if absent",
		Body:    text("scripts/cli"), Check: text("scripts/cli.check")}
}

var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// Service includes CLI, an explicit update operation and a build-supplied systemd
// user unit. Pass its stem and exact contents. It must serve ~/.t3 on 127.0.0.1:3773.
func Service(cfg outpost.Config, name, unit string) outpost.Component {
	if !validName.MatchString(name) || unit == "" {
		return outpost.Component{}
	}
	file := name + ".service"
	common := fmt.Sprintf("#!/bin/bash\nunit=%s\ndigest=%x\n", file, sha256.Sum256([]byte(unit))) + text("scripts/service.sh")
	actions := common + text("scripts/manage.sh")
	cli := CLI()
	update := outpost.DeveloperOperation("update", "Update T3 Code to stable and restart the user service if needed",
		15*time.Minute, actions+"update\n")
	record := text("scripts/runtime.sh")
	update.Check = cli.Check + "unit=" + file + "\n" + record + text("scripts/version.sh")
	update.Effect, update.Stdin, update.Output = "changes", "none", "Before and after versions and service readiness"
	update.Prerequisites = "Run outside T3 Code with explicit approval to interrupt active turns."
	update.Verify = "Check the running version, loopback listener and authenticated access over SSH."
	return outpost.Component{Name: "t3code", Requires: []string{"user-manager"}, Resources: []outpost.Resource{
		cli, update,
		outpost.DeveloperFile(cfg.Developer, ".config/systemd/user/"+file, unit),
		outpost.Script{Name: "service", Kind: "setup", As: "developer", Timeout: 3 * time.Minute,
			Summary: "Enable and start " + file + " on 127.0.0.1:3773",
			Body:    actions + "setup\n", Check: common + record + "probe\n"},
	}}
}
