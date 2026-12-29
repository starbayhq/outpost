// Package browser adds WebKit checks and optional interactive developer desktops.
package browser

import (
	_ "embed"

	"github.com/starbayhq/outpost"
)

//go:embed scripts/webkit.py
var webkit string

//go:embed scripts/outpost-browser
var helper string

//go:embed scripts/outpost-desktop
var desktop string

// WithDesktop adds private interactive displays alongside the headless browser.
// Include a systemd user manager in the same build.
func WithDesktop() []outpost.Resource {
	return append(resources("tigervnc-standalone-server", "xauth", "openbox", "scrot", "xdotool"),
		outpost.AgentHelper("/usr/local/bin/outpost-desktop", webkit+desktop, "browse", "exec", "screenshot"))
}

// Resources adds the Ubuntu packages and developer command to one component.
func Resources() []outpost.Resource {
	return resources()
}

func resources(extra ...string) []outpost.Resource {
	packages := []string{"python3-gi", "gir1.2-webkit-6.0", "xvfb", "fonts-dejavu-core", "fonts-liberation"}
	return []outpost.Resource{
		outpost.AptPackages(append(packages, extra...)...),
		outpost.AgentHelper("/usr/local/bin/outpost-browser", webkit+helper, "size", "click", "wait-for"),
	}
}
