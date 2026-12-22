package components

import (
	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/resources"
)

func core() resources.Component {
	return resources.Component{
		Name: "core",
		Resources: []resources.Resource{
			resources.Packages{Names: distro.CorePackages()},
			resources.Symlink{Path: paths.FDLink, Target: paths.FDFind},
		},
	}
}
