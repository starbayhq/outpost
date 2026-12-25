package system

import (
	"path/filepath"
	"regexp"
	"slices"

	"github.com/starbayhq/outpost/internal/distro"
)

var (
	accountName                        = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	extraQuery, extraExecute, extraDev func([]string) bool
)

// SetCommands registers the additional predicates for one CLI invocation.
// The CLI serializes invocations and clears these predicates when it returns.
func SetCommands(query, execute, dev func([]string) bool) {
	extraQuery, extraExecute, extraDev = query, execute, dev
}

// RejectsRootVector reports whether an active invocation excludes argv from root execution.
func RejectsRootVector(argv []string) bool {
	return (extraQuery != nil || extraExecute != nil || extraDev != nil) && !canExecute(argv)
}

func canQuery(argv []string) bool   { return allowedQuery(argv) || admits(extraQuery, argv) }
func canExecute(argv []string) bool { return allowedExecute(argv) || admits(extraExecute, argv) }

func admits(predicate func([]string) bool, argv []string) bool {
	return predicate != nil && len(argv) != 0 && argv[0] != "" && predicate(slices.Clone(argv))
}

// FailedUnits requests only the system manager's count, without unit names or diagnostics.
func FailedUnits() []string {
	return []string{"systemctl", "show", "--property=NFailedUnits", "--value", "--no-pager"}
}

// RootSSH requests sshd's effective settings for a root login.
func RootSSH() []string { return []string{"sshd", "-T", "-C", "user=root"} }

// FilterChains requests chain metadata without rules, addresses or counters.
func FilterChains() []string { return []string{distro.NFT, "--json", "list", "chains"} }

func allowedQuery(argv []string) bool {
	return packageQuery(argv) || slices.Equal(argv, PackageAudit()) || slices.Equal(argv, AptConfig()) ||
		slices.Equal(argv, AptPending()) || slices.Equal(argv, FailedUnits()) || slices.Equal(argv, FilterChains()) ||
		len(argv) == 1 && (argv[0] == distro.IPTablesSave || argv[0] == distro.IP6TablesSave) ||
		slices.Equal(argv, []string{"systemctl", "is-system-running"}) ||
		slices.Equal(argv, RootSSH()) ||
		len(argv) == 5 && slices.Equal(argv[:4], []string{"sudo", "-n", "-l", "-U"}) && accountName.MatchString(argv[4])
}

func allowedExecute(argv []string) bool {
	if len(argv) == 11 && argv[0] == "useradd" && accountName.MatchString(argv[10]) {
		name := argv[10]
		return slices.Equal(argv, []string{
			"useradd", "--create-home", "--home-dir", filepath.Join("/home", name),
			"--shell", "/bin/bash", "--user-group", "--groups", "", "--", name,
		})
	}
	return slices.Equal(argv, AptUpdate()) || packageArgs(argv, AptInstall())
}
