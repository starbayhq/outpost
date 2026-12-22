package resources

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
)

// Symlink creates a link in a trusted directory and preserves existing entries.
type Symlink struct {
	// Path is the location of the link.
	Path string
	// Target is the expected link text and must exist before creation.
	Target string
}

// ID identifies the link by its path in the core component.
func (l Symlink) ID() string { return "core/symlink:" + l.Path }

// Inspect distinguishes an absent path, a matching link and a preserved foreign entry.
func (l Symlink) Inspect(s system.Facts) (bool, string, error) {
	dir := filepath.Dir(l.Path)
	check := system.TrustedDirectory
	if l.Path == paths.FDLink {
		check = system.TrustedSearchPath
	}
	if err := check(s, dir, false); err != nil {
		return false, "", fmt.Errorf("verify the trusted directory %s", dir)
	}
	f, err := s.Lstat(l.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, fmt.Sprintf("Link %s to %s.", l.Path, l.Target), nil
	}
	if err != nil {
		return false, "", fmt.Errorf("cannot inspect %s", l.Path)
	}
	if f.Mode&fs.ModeSymlink != 0 {
		target, err := s.Readlink(l.Path)
		if err != nil {
			return false, "", fmt.Errorf("cannot read the link at %s", l.Path)
		}
		if target == l.Target {
			return false, fmt.Sprintf("%s already points to %s.", l.Path, l.Target), nil
		}
	}
	return false, fmt.Sprintf("%s is occupied by an existing entry. Leaving it alone.", l.Path), nil
}

// Apply rechecks the path and creates the link exclusively if the target exists.
func (l Symlink) Apply(_ context.Context, s system.System) error {
	missing, _, err := l.Inspect(s)
	if err != nil || !missing {
		return err
	}
	if _, err := s.Stat(l.Target); err != nil {
		return fmt.Errorf("the link target %s does not exist", l.Target)
	}
	return s.SymlinkAtomic(l.Path, l.Target, false)
}
