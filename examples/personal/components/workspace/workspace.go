// Package workspace adds a scratch directory and a disk space report to both machines.
package workspace

import (
	"time"

	"github.com/starbayhq/outpost"
)

func Component(cfg outpost.Config) outpost.Component {
	return outpost.Component{Name: "workspace", Resources: []outpost.Resource{
		outpost.DeveloperDir(cfg.Developer, "projects/scratch"),
		outpost.Script{
			Kind:          "operation",
			Name:          "space",
			As:            "developer",
			Timeout:       10 * time.Second,
			Summary:       "Show free space on the developer's home filesystem",
			Effect:        "read-only",
			Prerequisites: "The developer's home is accessible",
			Stdin:         "none",
			Output:        "Disk usage including the device and mount path",
			Verify:        "Check for exit 0 and a filesystem row with available space",
			Body:          "#!/bin/sh\nexec /usr/bin/df -h -- \"$HOME\"\n",
		},
	}}
}
