// Package trust checks ownership and permissions along a resolved file path.
// Privileged callers use the canonical path returned by a successful check.
package trust

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/starbayhq/outpost/internal/system"
)

// Result describes the first failed check or confirms that the full path is trusted.
type Result struct {
	// Path is the canonical absolute path inspected.
	Path string
	// Trusted reports whether the file and all its parents passed.
	Trusted bool
	// Reason explains the trust decision.
	Reason string
}

// Check resolves path and inspects its ancestors from the root down to the file.
// Trust requires root ownership, no group or world write permission, and a regular
// file below directories. Resolution and inspection failures return an error.
func Check(sys system.Facts, path string) (Result, error) {
	canonical, err := sys.Resolve(path)
	if err != nil {
		return Result{}, err
	}
	if !filepath.IsAbs(canonical) {
		return Result{}, errors.New("could not establish an absolute path")
	}
	for _, p := range system.PathChain(canonical) {
		info, err := sys.Lstat(p)
		if err != nil {
			return Result{}, err
		}
		if reason := untrustedReason(info, p == canonical); reason != "" {
			return Result{Path: canonical, Reason: fmt.Sprintf("%s %s.", p, reason)}, nil
		}
	}
	return Result{
		Path: canonical, Trusted: true,
		Reason: "File and parent directories pass the ownership and mode checks.",
	}, nil
}

// Running checks the file identified by the system as the running executable.
func Running(sys system.Facts) (Result, error) {
	exe, err := sys.Executable()
	if err != nil {
		return Result{}, err
	}
	return Check(sys, exe)
}

func untrustedReason(info system.File, leaf bool) string {
	switch {
	case leaf && !info.Mode.IsRegular():
		return "must be a regular file"
	case !leaf && !info.Mode.IsDir():
		return "must be a directory"
	case info.UID != 0:
		return "has a non-root owner"
	case info.Mode.Perm()&0022 != 0:
		return "is group- or world-writable"
	default:
		return ""
	}
}
