// Package platform identifies the host from read-only system facts.
// Inspection and mutation share the same platform policy, with an additional init check for writes.
package platform

import (
	"regexp"
	"strings"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/distro"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
)

// Facts contains the host identifiers used by the platform checks.
type Facts struct {
	// Kernel is the operating system reported by the system boundary.
	Kernel string
	// ID is the distribution ID from os-release.
	ID string
	// Release is the distribution's VERSION_ID.
	Release string
	// Arch is the architecture reported by dpkg.
	Arch string
	// PIDOne is the name of process 1.
	PIDOne string
}

// The gate, command help and doctor share the same release and architecture policy.
const (
	StableArch         = "amd64"
	RequiredInit       = "systemd"
	Target             = distro.Name + " " + distro.Release
	ExperimentalArch   = "arm64"
	ExperimentalTarget = Target + " on " + ExperimentalArch
	UnsupportedHint    = "Unsupported platform. Use " + distro.Server + " " + distro.Release +
		" on " + StableArch + ". Arm64 requires --allow-experimental-platform."
)

func (f Facts) targetRelease() bool {
	return f.Kernel == "linux" && f.ID == distro.ID && f.Release == distro.Release
}

// Supported accepts amd64 on the target release and arm64 with an explicit opt-in.
func (f Facts) Supported(experimental bool) bool {
	return f.targetRelease() && (f.Arch == StableArch || experimental && f.Arch == ExperimentalArch)
}

// RequireMutation requires a supported platform with systemd as PID 1 before host changes.
func (f Facts) RequireMutation(experimental bool) error {
	if !f.Supported(experimental) {
		return apperr.New(apperr.Unsupported, UnsupportedHint+" Nothing was changed.")
	}
	if f.PIDOne != RequiredInit {
		return apperr.New(apperr.Unsupported,
			"Unsupported platform. Host changes require "+RequiredInit+" as PID 1. Nothing was changed.")
	}
	return nil
}

// Inspect only queries architecture and init on the target Linux release.
// Missing or invalid identifiers are left empty.
func Inspect(sys system.Facts) Facts {
	f := Facts{Kernel: sys.OS()}
	if f.Kernel != "linux" {
		return f
	}
	data, err := sys.ReadFile(paths.OSRelease)
	if err != nil {
		return f
	}
	var ids, releases int
	for line := range strings.SplitSeq(string(data), "\n") {
		key, v, _ := strings.Cut(strings.Trim(line, " \t\r"), "=")
		// Count malformed fields too, so a second declaration cannot hide.
		if i := strings.IndexAny(key, " \t"); i >= 0 {
			key, v = key[:i], ""
		}
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[0] == v[len(v)-1] {
			v = v[1 : len(v)-1]
		}
		switch key {
		case "ID":
			ids++
			f.ID = token(v)
		case "VERSION_ID":
			releases++
			f.Release = token(v)
		}
	}
	// Never choose between conflicting declarations when authorizing a host.
	if ids > 1 || releases > 1 {
		return Facts{Kernel: f.Kernel}
	}
	if !f.targetRelease() {
		return f
	}
	if arch, ok := system.Architecture(sys); ok {
		f.Arch = token(arch)
	}
	if comm, err := sys.ReadFile(paths.PIDOne); err == nil {
		f.PIDOne = token(strings.TrimSuffix(string(comm), "\n"))
	}
	return f
}

var identifier = regexp.MustCompile(`^[a-zA-Z0-9_.+-]{1,64}$`)

func token(s string) string {
	if identifier.MatchString(s) {
		return s
	}
	return ""
}
