package system

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	toolRoot     = "/opt/outpost"
	launcherRoot = "/usr/local/bin"
)

// ToolUpgrade describes the single launcher an explicit Workbench upgrade can switch.
type ToolUpgrade struct {
	Tool
	Asset
	Launcher, From, To string
}

// InspectUpgrade accepts the exact installation layout published by InstallTool.
func InspectUpgrade(f Facts, t Tool) (ToolUpgrade, error) {
	arch, read := Architecture(f)
	a, ok := ToolAsset(t, arch)
	if !read || !ok || len(a.Launchers) != 1 {
		return ToolUpgrade{}, ErrUnsupported
	}
	if !validTool(t, a) {
		return ToolUpgrade{}, fs.ErrInvalid
	}
	u := ToolUpgrade{Tool: t, Asset: a}
	var member string
	for name, path := range a.Launchers {
		u.Launcher, member = launcherRoot+"/"+name, path
	}
	if err := TrustedSearchPath(f, launcherRoot, false); err != nil {
		return u, err
	}
	link, err := f.Lstat(u.Launcher)
	if err != nil || link.Mode&fs.ModeSymlink == 0 || link.UID != 0 || link.GID != 0 || link.Links != 1 {
		return u, fmt.Errorf("expected an existing Outpost-managed launcher at %s", u.Launcher)
	}
	u.From, err = f.Readlink(u.Launcher)
	old := LauncherVersion(t, member, u.From)
	before, after := releaseNumbers(old), releaseNumbers(t.Version)
	if err != nil || before == nil || after == nil {
		return u, fmt.Errorf("unrecognized launcher target for %s", u.Launcher)
	}
	if !ManagedExecutable(f, u.From) {
		return u, fmt.Errorf("unsafe or missing executable for %s", u.Launcher)
	}
	if slices.Compare(before, after) > 0 {
		return u, fmt.Errorf("refusing to downgrade %s from %s to %s", t.Name, old, t.Version)
	}
	dest := toolRoot + "/" + t.Name + "-" + t.Version
	u.To = dest + "/" + member
	if u.From != u.To {
		if _, err := f.Lstat(dest); !errors.Is(err, fs.ErrNotExist) {
			return u, fmt.Errorf("occupied or unreadable release directory %s", dest)
		}
	}
	return u, nil
}

// LauncherVersion matches this tool's release directory and architecture-specific
// member. Some archives also include the installed version in the member path.
func LauncherVersion(t Tool, member, target string) string {
	rest, managed := strings.CutPrefix(target, toolRoot+"/"+t.Name+"-")
	version, path, found := strings.Cut(rest, "/")
	// Only substitute full release numbers. A custom pin like "2" can also
	// occur in a fixed member name such as bin/sha256.
	if version != t.Version && releaseNumbers(t.Version) != nil {
		if releaseNumbers(version) == nil {
			return ""
		}
		member = strings.ReplaceAll(member, t.Version, version)
	}
	if !managed || !found || !safeName(version) || path != member {
		return ""
	}
	return version
}

// ManagedExecutable verifies a published tool and the developer's path to it.
func ManagedExecutable(f Facts, target string) bool {
	if err := TrustedSearchPath(f, filepath.Dir(target), false); err != nil {
		return false
	}
	file, err := f.Lstat(target)
	return err == nil && file.RootOwnedFile() && file.Mode == 0755
}

// Recheck binds the write to the reviewed pair of releases and the same architecture.
func (u ToolUpgrade) Recheck(f Facts) error {
	current, err := InspectUpgrade(f, u.Tool)
	if err != nil {
		return err
	}
	if u.From == u.To || current.From != u.From || current.To != u.To ||
		current.Launcher != u.Launcher || current.SHA256 != u.SHA256 {
		return errors.New("tool changed since the upgrade plan")
	}
	return nil
}

// Workbench pins use three decimal components, including calendar releases.
func releaseNumbers(version string) []uint64 {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return nil
	}
	var numbers []uint64
	for _, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil || strconv.FormatUint(n, 10) != part {
			return nil
		}
		numbers = append(numbers, n)
	}
	return numbers
}
