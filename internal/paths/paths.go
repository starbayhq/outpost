// Package paths defines the host paths shared by inspection and provisioning.
// It also validates the names used for secret files and compiled scripts.
package paths

import (
	"path/filepath"
	"regexp"

	"github.com/starbayhq/outpost/internal/distro"
)

// Command is the CLI name compiled into this build. The configuration and state paths stay fixed.
var Command = "starbay-outpost"

const (
	// Config is the default system configuration file.
	Config = "/etc/outpost/config.toml"
	// Secrets is the directory for root-owned secret files.
	Secrets = "/etc/outpost/secrets"
	// OSRelease identifies the operating system and release.
	OSRelease = "/etc/os-release"
	// PIDOne contains the name of the init process.
	PIDOne = "/proc/1/comm"
	// RunningImage refers to the executable image of the current process.
	RunningImage = "/proc/self/exe"
	// Meminfo contains the kernel's memory statistics.
	Meminfo = "/proc/meminfo"
	// Reboot is the flag file that requests a reboot.
	Reboot = "/run/reboot-required"
	// StateDir holds the lock, logs, installed scripts and operation records.
	StateDir = "/var/lib/outpost"
	// Scripts holds executable bodies installed by compiled extensions.
	Scripts = StateDir + "/scripts"
	// Logs holds the command logs for apply and run.
	Logs = StateDir + "/logs"
	// ApplyLock is shared by apply and named operations.
	ApplyLock = StateDir + "/lock"
	// FDLink is the fd launcher created by Outpost.
	FDLink = "/usr/local/bin/fd"
	// FDFind is the executable provided by the target's core packages.
	FDFind = distro.FDExecutable
	// HomeBase is the parent of home directories for newly created accounts.
	HomeBase = "/home"
)

// AuthorizedKeys returns the default authorized_keys path under home.
func AuthorizedKeys(home string) string {
	return filepath.Join(home, ".ssh", "authorized_keys")
}

// ValidName accepts 1–63 lowercase ASCII letters, digits or hyphens.
// The first character must be a letter or digit.
func ValidName(name string) bool {
	return safeName.MatchString(name)
}

var safeName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
