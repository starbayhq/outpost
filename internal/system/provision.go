package system

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
)

// ValidTarget reports whether path is absolute, lexically clean and strictly below /.
func ValidTarget(path string) bool {
	return filepath.IsAbs(path) && path != "/" && filepath.Clean(path) == path
}

// CheckWrite requires root, a clean absolute destination and trusted parent directories.
func CheckWrite(s Facts, path string, missingParents bool) error {
	if !ValidTarget(path) || s.Euid() != 0 {
		return fs.ErrPermission
	}
	return TrustedDirectory(s, filepath.Dir(path), missingParents)
}

// TrustedDirectory checks canonical absolute directory components. Missing trailing
// components may be created below the last verified root-only parent.
func TrustedDirectory(s Facts, path string, allowMissing bool) error {
	return trustedDirectory(s, path, allowMissing, false)
}

// TrustedSearchPath additionally requires traversal for users outside the owning group.
func TrustedSearchPath(s Facts, path string, allowMissing bool) error {
	return trustedDirectory(s, path, allowMissing, true)
}

func trustedDirectory(s Facts, path string, allowMissing, search bool) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return fs.ErrInvalid
	}
	for _, p := range PathChain(path) {
		f, err := s.Lstat(p)
		if allowMissing && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !f.Mode.IsDir() || f.UID != 0 || f.Mode.Perm()&0022 != 0 || search && f.Mode&0001 == 0 {
			return fmt.Errorf("unsafe directory %s", p)
		}
	}
	return nil
}

// PathChain lists a canonical absolute path and its ancestors, root first.
func PathChain(path string) []string {
	dirs := []string{path}
	for parent := filepath.Dir(path); parent != path; parent = filepath.Dir(path) {
		dirs = append(dirs, parent)
		path = parent
	}
	slices.Reverse(dirs)
	return dirs
}

// ToolAsset selects the pinned asset for a supported dpkg architecture.
func ToolAsset(t Tool, arch string) (Asset, bool) {
	switch arch {
	case "amd64":
		return t.AMD64, true
	case "arm64":
		return t.ARM64, true
	}
	return Asset{}, false
}

// CheckTool validates a pin and the directories InstallTool publishes to, so a plan
// reports either problem before apply changes anything.
func CheckTool(s Facts, t Tool, a Asset) error {
	u, err := url.Parse(a.URL)
	digest, hexErr := hex.DecodeString(a.SHA256)
	if !validTool(t, a) || err != nil || !secureURL(u) || hexErr != nil || len(digest) != sha256.Size {
		return fmt.Errorf("invalid pin for tool %s. Check its names, format, HTTPS URL and SHA-256", t.Name)
	}
	err = TrustedSearchPath(s, launcherRoot, false)
	if err == nil {
		err = TrustedSearchPath(s, filepath.Dir(toolRoot), false) // Only toolRoot itself is created.
	}
	if err == nil {
		err = TrustedSearchPath(s, toolRoot, true)
	}
	if err != nil {
		return fmt.Errorf("cannot install %s under %s and %s: %w", t.Name, toolRoot, launcherRoot, err)
	}
	return nil
}

func secureURL(u *url.URL) bool {
	return u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

func validTool(t Tool, a Asset) bool {
	if !safeName(t.Name) || !safeName(t.Version) || len(a.Launchers) == 0 ||
		!slices.Contains([]string{"raw", "gz", "tar.gz"}, t.Format) ||
		t.Format != "tar.gz" && len(a.Launchers) != 1 {
		return false
	}
	for name, member := range a.Launchers {
		if !safeName(name) || !filepath.IsLocal(member) || member == "." ||
			filepath.Clean(member) != member ||
			t.Format != "tar.gz" && filepath.Base(member) != member {
			return false
		}
	}
	return true
}

func safeName(s string) bool {
	const allowed = "abcdefghijklmnopqrstuvwxyz0123456789.-_"
	return s != "." && s != ".." && s != "" && strings.Trim(s, allowed) == ""
}
