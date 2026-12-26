package main

import (
	"example.com/personal/components/workspace"
	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/extensions/usermanager"
)

func main() {
	outpost.MainForMachine("server", workspace.Component, usermanager.Component)
}
