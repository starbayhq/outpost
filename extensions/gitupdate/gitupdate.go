// Package gitupdate fast-forwards selected developer checkouts on request.
package gitupdate

import (
	_ "embed"
	"io/fs"
	"regexp"
	"strings"
	"time"

	"github.com/starbayhq/outpost"
)

// Checkout pairs one directory with its exact HTTPS origin. Dir is a name under
// ~/projects, or FOLDER/NAME for a folder directly in the developer's home.
type Checkout struct{ Dir, Origin string }

var (
	//go:embed scripts/update
	script string
	name   = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*/)?[A-Za-z0-9][A-Za-z0-9._-]*$`)
	origin = regexp.MustCompile(`^https://[A-Za-z0-9.-]+(/[A-Za-z0-9._-]+)+$`)
	path   = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)
)

// Operation skips checkouts selected by any home-relative exclusion path.
// An empty list or unsafe checkout fields fail catalog validation.
func Operation(checkouts []Checkout, exclude ...string) outpost.Script {
	for _, p := range exclude {
		if !path.MatchString(p) || !fs.ValidPath(p) {
			return outpost.Script{}
		}
	}
	seen := map[string]bool{}
	rows := make([]string, len(checkouts))
	for i, c := range checkouts {
		dir := strings.TrimPrefix(c.Dir, "projects/")
		if seen[dir] || !name.MatchString(c.Dir) || !origin.MatchString(c.Origin) {
			return outpost.Script{}
		}
		seen[dir] = true
		rows[i] = strings.Join(append([]string{c.Dir, c.Origin}, exclude...), " ")
	}
	if len(rows) == 0 {
		return outpost.Script{}
	}
	body := strings.Replace(script, "# checkouts", strings.Join(rows, "\n"), 1)
	s := outpost.DeveloperOperation("update-repositories", "Fast-forward clean main branches in the selected checkouts", 15*time.Minute, body)
	s.Effect, s.Stdin, s.Output = "changes", "none", "Updated, skipped and failed checkouts"
	s.Prerequisites, s.Verify = "Access to project remotes.", "Review skipped branches and compare updated main revisions."
	return s
}
