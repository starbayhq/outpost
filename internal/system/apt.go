package system

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// PackageFormat requests the package name, three status columns and version from dpkg-query.
const PackageFormat = "${Package}\t${db:Status-Abbrev}\t${Version}\n"

// Build fresh vectors for both callers and command policy. Changing a returned
// slice must never change which commands the next call admits.
func architectureQuery() []string { return []string{"dpkg", "--print-architecture"} }
func PackageAudit() []string      { return []string{"dpkg", "--audit"} }
func AptConfig() []string         { return []string{"apt-config", "dump"} }
func AptUpdate() []string         { return []string{"apt-get", "--error-on=any", "update"} }

// AptPending lists upgrade candidates and apt itself, so missing indexes cannot
// look like a clean report. Keep both caches in memory and take no locks.
func AptPending() []string {
	return []string{"apt", "list", "-qq", "-o", "Debug::NoLocking=true",
		"-o", "Dir::Cache::pkgcache=", "-o", "Dir::Cache::srcpkgcache=",
		"-o", "APT::Cmd::Disable-Script-Warning=true", "?or(?upgradable,?exact-name(apt))"}
}

// PackageLookup builds the exact status query used by the host and fake.
func PackageLookup(names ...string) []string {
	return append([]string{"dpkg-query", "-W", "-f", PackageFormat}, names...)
}

// AptInstall requests only the named packages and their dependencies, without removal.
func AptInstall(names ...string) []string {
	return append([]string{
		"apt-get", "install", "-o", "DPkg::Lock::Timeout=300",
		"--assume-yes", "--no-install-recommends", "--no-remove", "--",
	}, names...)
}

// Of the package queries, only these may be reused within a read-only report.
func packageQuery(argv []string) bool {
	return slices.Equal(argv, architectureQuery()) || packageArgs(argv, PackageLookup())
}

var packageName = regexp.MustCompile(`^[a-z0-9][a-z0-9.+-]*(?::[a-z0-9][a-z0-9-]*)?$`)

func packageArgs(argv, prefix []string) bool {
	if len(argv) <= len(prefix) || !slices.Equal(argv[:len(prefix)], prefix) {
		return false
	}
	for _, pkg := range argv[len(prefix):] {
		if !packageName.MatchString(pkg) {
			return false
		}
	}
	return true
}

// Architecture reads the host's package architecture, independent of the binary's target.
func Architecture(s Facts) (string, bool) {
	r := s.Query(architectureQuery()...)
	return strings.TrimRight(r.Out, "\n"), r.Code == 0
}

// WithReportPackages shares one validated lookup across unguarded declarations.
// Keep speculative failures out of the cache so each resource can report its own error.
func WithReportPackages(s Facts, groups [][]string) Facts {
	ro, _ := s.(readOnly)
	if ro.observations == nil || len(groups) < 2 {
		return s
	}
	names := slices.Concat(groups...)
	missing, err := MissingPackages(NewReadOnly(ro.Facts), names)
	if err != nil {
		return s
	}
	ro.packages = make(map[string]bool, len(names))
	for _, name := range names {
		ro.packages[name] = true
	}
	for _, name := range missing {
		ro.packages[name] = false
	}
	return ro
}

// PackageStatus reports whether pkg is installed.
// It returns an error for an ambiguous response or an incomplete package state.
func PackageStatus(s Facts, pkg string) (bool, error) {
	ro, _ := s.(readOnly)
	if present, known := ro.packages[pkg]; known {
		return present, nil
	}
	r := s.Query(PackageLookup(pkg)...)
	diagnostic := strings.TrimPrefix(strings.TrimSpace(r.Err), "dpkg-query: ")
	if r.Code == 1 && r.Out == "" && diagnostic == "no packages found matching "+pkg {
		return false, nil
	}
	if r.Code != 0 || r.Err != "" {
		return false, errors.New("cannot establish installed state for " + pkg)
	}
	return installed(pkg, r.Out)
}

// MissingPackages returns missing packages in declaration order, even when dpkg sorts the rows.
func MissingPackages(s Facts, names []string) ([]string, error) {
	rows, err := packageRows(s, names)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, name := range names {
		var present bool
		if rows == nil {
			present, err = PackageStatus(s, name)
		} else if line, found := rows[name]; found {
			present, err = installed(name, line)
		}
		if err != nil {
			return nil, err
		}
		if !present {
			missing = append(missing, name)
		}
	}
	return missing, nil
}

// A nil map selects PackageStatus for single names, fully cached groups or
// architecture qualifiers (dpkg omits those from the Package field).
func packageRows(s Facts, names []string) (map[string]string, error) {
	if len(names) < 2 {
		return nil, nil
	}
	ro, _ := s.(readOnly)
	covered := ro.packages != nil
	rows := make(map[string]string, len(names))
	argv := slices.Grow(PackageLookup(), len(names))
	for _, name := range names {
		if strings.Contains(name, ":") {
			return nil, nil
		}
		if _, known := ro.packages[name]; !known {
			covered = false
		}
		if _, duplicate := rows[name]; !duplicate {
			argv = append(argv, name)
			rows[name] = "" // A missing row must fail validation unless dpkg reports it absent.
		}
	}
	if covered {
		return nil, nil
	}
	r := s.Query(argv...)
	unknown := errors.New("cannot establish installed state for requested packages")
	if r.Code == 1 && strings.TrimSpace(r.Err) != "" {
		for line := range strings.Lines(r.Err) {
			line = strings.TrimPrefix(strings.TrimSpace(line), "dpkg-query: ")
			name, ok := strings.CutPrefix(line, "no packages found matching ")
			if _, requested := rows[name]; !ok || !requested {
				return nil, unknown
			}
			delete(rows, name)
		}
	} else if r.Code != 0 || r.Err != "" {
		return nil, unknown
	}
	for line := range strings.Lines(r.Out) {
		name, _, _ := strings.Cut(line, "\t")
		if prev, requested := rows[name]; !requested || prev != "" {
			return nil, unknown
		}
		rows[name] = line
	}
	return rows, nil
}

func installed(pkg, line string) (bool, error) {
	name, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
	status, version, ok := strings.Cut(rest, "\t")
	base, _, _ := strings.Cut(pkg, ":")
	if !ok || name != pkg && name != base || len(status) != 3 || strings.Contains(version, "\t") {
		return false, errors.New("cannot establish installed state for " + pkg)
	}
	switch status[1:] {
	case "i ":
		if version != "" {
			return true, nil
		}
	case "n ", "c ":
		return false, nil
	}
	return false, errors.New("incomplete dpkg state for " + pkg)
}
