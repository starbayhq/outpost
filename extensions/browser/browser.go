// Package browser adds an on-demand WebKit check for local web applications.
package browser

import (
	_ "embed"

	"github.com/starbayhq/outpost"
)

//go:embed scripts/outpost-browser
var helper string

// Resources adds the Ubuntu packages and developer command to one component.
func Resources() []outpost.Resource {
	return []outpost.Resource{
		outpost.AptPackages("python3-gi", "gir1.2-webkit-6.0", "xvfb", "fonts-dejavu-core", "fonts-liberation"),
		outpost.OwnedFile("/usr/local/bin/outpost-browser", helper, 0755),
	}
}
