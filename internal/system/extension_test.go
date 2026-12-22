package system

import (
	"slices"
	"testing"
)

func TestExtensionCommandPolicy(t *testing.T) {
	SetCommands(nil, nil, nil)
	t.Cleanup(func() { SetCommands(nil, nil, nil) })
	query := []string{"/usr/bin/systemctl", "show", "--property=LoadState", "webapp.service"}
	execute := []string{"/usr/bin/systemctl", "is-active", "webapp.service"}
	other := []string{"/usr/bin/systemctl", "is-active", "other.service"}
	// The examples/webapp spool vectors.
	spoolQuery := []string{"/usr/bin/gnutest", "-d", "/var/lib/webapp-spool"}
	spoolMkdir := []string{"/usr/bin/gnumkdir", "-m", "0755", "--", "/var/lib/webapp-spool"}
	for _, argv := range [][]string{query, execute, other, spoolQuery, spoolMkdir} {
		if canQuery(argv) || canExecute(argv) {
			t.Fatalf("stock admitted %q", argv)
		}
	}
	SetCommands(func(a []string) bool { return slices.Equal(a, query) },
		func(a []string) bool { return slices.Equal(a, execute) }, nil)
	if !canQuery(query) || canExecute(query) || !canExecute(execute) || canQuery(execute) {
		t.Fatal("fixed vectors must work only on their registered surfaces")
	}
	if canQuery(other) || canExecute(other) {
		t.Fatal("unregistered vector admitted")
	}
	SetCommands(nil, nil, nil)
	if canQuery(query) || canExecute(execute) {
		t.Fatal("stock admitted a vector after reset")
	}
	if !canQuery([]string{"dpkg", "--audit"}) ||
		!canExecute([]string{"apt-get", "--error-on=any", "update"}) {
		t.Fatal("stock vectors were narrowed")
	}
}

// CanExecuteForTest checks admission without executing a host command.
func CanExecuteForTest(a []string) bool { return canExecute(a) }

func TestDeveloperVectorGuardsGnuenv(t *testing.T) {
	SetCommands(nil, nil, func([]string) bool { return true })
	t.Cleanup(func() { SetCommands(nil, nil, nil) })
	u := User{Name: "dev", UID: 1000, Home: "/home/dev"}
	for _, a := range [][]string{nil, {""}, {"-"}, {"--"}, {"--chdir=/root"}, {"PATH=/tmp"}, {"/bin/e=x"}} {
		if got := DeveloperVector(u, a); got != nil {
			t.Errorf("admitted %q as %q", a, got)
		}
	}
	argv := []string{"/usr/bin/git", "init", "path=with-dash"}
	want := append([]string{"/usr/sbin/runuser", "-u", "dev", "--", "/usr/bin/gnuenv", "-i", "-C", "/home/dev",
		"PATH=/home/dev/.local/bin:/home/dev/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin",
		"LANG=C.UTF-8", "LC_ALL=C.UTF-8", "HOME=/home/dev", "USER=dev", "XDG_RUNTIME_DIR=/run/user/1000"}, argv...)
	if got := DeveloperVector(u, argv); !slices.Equal(got, want) {
		t.Fatal(got, want)
	}
	// Probes run by the developer skip only the runuser prefix.
	if got := developerArgv(u, argv, false); !slices.Equal(got, want[4:]) {
		t.Fatal(got, want[4:])
	}
	for _, bad := range []User{
		{Name: "-dev", UID: 1000, Home: "/home/dev"},
		{Name: "dev", UID: 0, Home: "/home/dev"},
		{Name: "dev", UID: 999, Home: "/home/dev"},
		{Name: "dev", UID: 1000, Home: "/"},
		{Name: "dev", UID: 1000, Home: "/home/d/../dev"},
	} {
		if got := DeveloperVector(bad, argv); got != nil {
			t.Errorf("admitted invalid identity %+v", bad)
		}
	}
}
