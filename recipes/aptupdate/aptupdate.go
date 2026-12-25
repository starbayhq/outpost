// Package aptupdate installs pending package updates on request.
package aptupdate

import (
	_ "embed"
	"time"

	"github.com/starbayhq/outpost"
)

//go:embed scripts/update
var script string

// Operation refreshes the apt lists and upgrades installed packages without removing any.
func Operation() outpost.Script {
	s := outpost.RootOperation("update-packages", "Refresh apt lists and upgrade installed packages without removing any", 2*time.Hour, script)
	s.Effect, s.Stdin, s.Output = "changes", "none", "Result, the journal unit to read and any reboot request"
	s.Prerequisites = "Maintenance window with rescue access. Package scripts run as root and can restart services."
	s.Verify = "Run doctor --updates, check failed units and schedule any reboot separately."
	return s
}
