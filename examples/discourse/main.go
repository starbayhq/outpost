// Command starbay-outpost adds rootless Docker setup and the Discourse dv CLI.
package main

import (
	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/recipes/discoursedev"
	"github.com/starbayhq/outpost/recipes/rootlessdocker"
	"github.com/starbayhq/outpost/recipes/usermanager"
)

var recipes = []func(outpost.Config) outpost.Component{
	usermanager.Component,
	rootlessdocker.Component,
	discoursedev.Component,
}

func main() {
	outpost.Main(recipes...)
}
