// Command agent-outpost builds Starbay Outpost with the developer tools selected.
package main

import (
	"runtime"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/extensions/browser"
	"github.com/starbayhq/outpost/extensions/t3code"
	"github.com/starbayhq/outpost/extensions/usermanager"
	"github.com/starbayhq/outpost/extensions/workspace"
)

func agents(outpost.Config) outpost.Component {
	return outpost.Component{
		Name: "agents", Requires: []string{"user-manager"},
		Resources: append(browser.WithDesktop(), usermanager.Jobs(), workspace.Report(), workspace.Checkpoint()),
	}
}

func components(arch string) []func(outpost.Config) outpost.Component {
	build := []func(outpost.Config) outpost.Component{usermanager.Component, agents}
	// The pinned standalone T3 Code CLI has a Linux x64 asset.
	if arch == "amd64" {
		build = append(build, t3code.Component)
	}
	return build
}

func main() {
	outpost.Main(components(runtime.GOARCH)...)
}
