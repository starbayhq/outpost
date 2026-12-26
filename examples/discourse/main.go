// Command starbay-outpost adds rootless Docker setup and the Discourse dv CLI.
package main

import (
	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/extensions/discoursedev"
	"github.com/starbayhq/outpost/extensions/rootlessdocker"
	"github.com/starbayhq/outpost/extensions/usermanager"
)

var components = []func(outpost.Config) outpost.Component{
	usermanager.Component,
	rootlessdocker.Component,
	discoursedev.Component,
}

func main() {
	outpost.Main(components...)
}
