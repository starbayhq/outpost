package system_test

import (
	"bytes"
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestPackageStatusRequiresCompleteInstallation(t *testing.T) {
	f := systemtest.New()
	for _, out := range []string{"git\tii \t\n", "git\tiU \t1\n", "git\tiiR\t1\n", "other\tii \t1\n"} {
		f.Script(system.Result{Out: out}, "dpkg-query", "-W", "-f", system.PackageFormat, "git")
		if installed, err := system.PackageStatus(system.NewReadOnly(f), "git"); installed || err == nil {
			t.Errorf("accepted incomplete or mismatched package status %q", out)
		}
	}
}

func TestPackageQueriesRejectAmbiguousDiagnostics(t *testing.T) {
	const absent = "dpkg-query: no packages found matching git\n"
	const row = "git\tii \t1\n"
	f := systemtest.New()
	f.Package("curl", "")
	for _, r := range []system.Result{
		{Code: 1, Err: absent, Out: row}, {Code: 1, Err: absent, Out: "\n"},
		{Code: 1, Err: "no packages found matching curl", Out: row},
		{Code: 1, Err: absent + "unexpected warning\n"}, {Code: 1, Err: absent + absent},
		{Code: 1, Out: row}, {Err: absent},
		{Err: absent, Out: row}, {Err: "unexpected warning\n", Out: row},
	} {
		f.Script(r, system.PackageLookup("git")...)
		for _, names := range [][]string{{"git"}, {"git", "git"}, {"git", "git", "curl"}} {
			if _, err := system.MissingPackages(f, names); err == nil {
				t.Errorf("%v accepted ambiguous reply %+v", names, r)
			}
		}
	}
}

func TestPackageBatchHonorsIndividualOverride(t *testing.T) {
	f := systemtest.Workbench()
	f.OnQuery = func(argv []string) (system.Result, bool) {
		return system.Result{Code: 1, Err: "dpkg-query: no packages found matching git"},
			slices.Equal(argv, system.PackageLookup("git"))
	}
	got, err := system.MissingPackages(f, []string{"git", "git", "curl"})
	if err != nil || !slices.Equal(got, []string{"git", "git"}) || len(f.Calls) != 1 {
		t.Fatal(got, err, f.Calls)
	}
}

func TestRepeatedPackagesUseOneLiveQueryPerRequest(t *testing.T) {
	f := systemtest.New()
	names := []string{"make", "curl", "make", "git", "curl"}
	query := []string{"dpkg-query", "-W", "-f", system.PackageFormat, "make", "curl", "git"}
	f.Package("make", "")
	f.Package("curl", "1")
	f.Package("git", "")
	for i, want := range [][]string{{"make", "make", "git"}, {"git"}} {
		got, err := system.MissingPackages(f, names)
		if err != nil || !slices.Equal(got, want) || len(f.Calls) != i+1 || !slices.Equal(f.Calls[i].Args, query) {
			t.Fatal(got, err, f.Calls)
		}
		f.Package("make", "1")
	}
	f.Script(system.Result{Out: "curl\tii \t1\ncurl\tii \t1\nmake\tii \t1\ngit\tii \t1\n"}, query...)
	if _, err := system.MissingPackages(f, names); err == nil {
		t.Fatal("accepted duplicate dpkg rows")
	}
}

func TestFakeToolRequiresSupportedArchitecture(t *testing.T) {
	tool := system.Tool{Name: "example", Version: "1", Format: "raw",
		AMD64: system.Asset{Launchers: map[string]string{"example": "example"}}}
	for _, result := range []system.Result{{Out: "other\n"}, {Code: 1, Out: "amd64\n"}} {
		f := systemtest.Workbench()
		f.Script(result, "dpkg", "--print-architecture")
		if err := f.InstallTool(t.Context(), tool); !errors.Is(err, system.ErrUnsupported) || f.Nodes["/usr/local/bin/example"] != nil {
			t.Errorf("architecture %+v: error %v, expected refusal before publication", result, err)
		}
	}
}

func TestUpgradeRequiresPublishedLayout(t *testing.T) {
	const launcher = "/usr/local/bin/example"
	const from = "/opt/outpost/example-1.9.0/bin/example"
	tool := system.Tool{Name: "example", Version: "1.10.0", Format: "tar.gz",
		AMD64: system.Asset{Launchers: map[string]string{"example": "bin/example"}}}
	f := systemtest.Workbench()
	f.File(from, "old", 0, 0755)
	f.Link(launcher, from)
	u, err := system.InspectUpgrade(f, tool)
	if err != nil || u.From != from || u.To != "/opt/outpost/example-1.10.0/bin/example" {
		t.Fatal(u, err)
	}
	for _, dir := range []string{"/usr/local/bin", "/opt/outpost/example-1.9.0"} {
		f.Dir(dir, 0, 0700)
		if _, err := system.InspectUpgrade(f, tool); err == nil {
			t.Errorf("accepted developer-inaccessible %s", dir)
		}
		f.Dir(dir, 0, 0755)
	}
	f.UID = 1000
	if !errors.Is(f.UpgradeTool(t.Context(), u), fs.ErrPermission) {
		t.Fatal("unprivileged switch")
	}
	f.UID = 0
	f.Dir("/opt/outpost/example-1.10.0", 0, 0755)
	if err := f.UpgradeTool(t.Context(), u); err == nil || f.Nodes[launcher].Target != from {
		t.Fatal("reused occupied release", err)
	}
	delete(f.Nodes, "/opt/outpost/example-1.10.0")
	for _, path := range []string{
		"/opt/outpost/example-1.8.0/bin/example",
		"/opt/outpost/example-01.9.0/bin/example",
		"/opt/outpost/example-1.9.0-rc/bin/example",
		"/opt/outpost/example-1.9.0/other",
		"/opt/outpost/example-1.9.0/../bin/example",
	} {
		f.File(path, "other", 0, 0755)
		f.Link(launcher, path)
		if err := f.UpgradeTool(t.Context(), u); err == nil || f.Nodes[launcher].Target != path {
			t.Fatal("replaced changed launcher", path, err)
		}
	}
	for _, member := range []string{"../example", "/bin/example", "bin/../example"} {
		tool.AMD64.Launchers["example"] = member
		if _, err := system.InspectUpgrade(f, tool); !errors.Is(err, fs.ErrInvalid) {
			t.Fatal("unsafe member", member, err)
		}
	}
}

func TestFakeSymlinkChecksDestinationAndTarget(t *testing.T) {
	f := systemtest.New()
	original := f.File("/bin/existing", "keep", 0, 0755)
	f.Link("/alias", "/bin")
	f.Link("/tools/rel", "../alias")
	if got, err := f.Resolve("/tools/rel/existing"); got != "/bin/existing" || err != nil {
		t.Error("lost the path after a relative link", got, err)
	}
	if _, err := f.Resolve("/tools/rel/existing/"); err == nil {
		t.Error("accepted a regular file with a trailing slash")
	}
	if err := f.SymlinkAtomic("/bin/existing", "/tool", true); !errors.Is(err, fs.ErrPermission) || f.Nodes["/bin/existing"] != original {
		t.Error("permitted link replacement", err)
	}
	if err := f.SymlinkAtomic("/bin/new", "relative", false); !errors.Is(err, fs.ErrPermission) {
		t.Error("permitted a relative target", err)
	}
	if err := f.SymlinkAtomic("/alias/tool", "/tool", false); err == nil || f.Nodes["/bin/tool"] != nil {
		t.Error("followed a linked parent", err)
	}
}

func TestFakeRefusesWritesWithoutRoot(t *testing.T) {
	f := systemtest.Workbench()
	f.UID = 1000
	_, logErr := f.NewLog("/log")
	_, execErr := f.ExecuteContext(t.Context(), []string{"apt-get", "--error-on=any", "update"}, time.Minute)
	for name, err := range map[string]error{
		"NewLog": logErr, "ExecuteContext": execErr,
		"SymlinkAtomic": f.SymlinkAtomic("/link", "/tool", false),
		"InstallTool":   f.InstallTool(t.Context(), system.Tool{}),
	} {
		if !errors.Is(err, fs.ErrPermission) {
			t.Errorf("non-root %s: got %v, want permission denied", name, err)
		}
	}
}

func TestFakeDeveloperLinkChecks(t *testing.T) {
	f := systemtest.Ubuntu()
	u := f.Accounts["dev"]
	const link = "/home/dev/link"
	f.Link(link, "target")
	f.File("/home/dev/target", "data", u.UID, 0600)
	for _, flag := range []string{"-L", "-e", "-s", "-f", "-O"} {
		if r := f.DevQuery(u, "test", flag, link); r.Code != 0 {
			t.Errorf("test %s: %+v", flag, r)
		}
	}
	f.Dir("/closed", 0, 0700)
	f.File("/closed/data", "data", u.UID, 0600)
	f.Link(link, "/closed/data")
	if f.DevQuery(u, "test", "-L", link).Code != 0 || f.DevQuery(u, "test", "-f", link).Code != 1 ||
		f.DevQuery(u, "cat", "--", link).Code == 0 {
		t.Fatal("developer must see the link without being able to reach its target")
	}
}

func TestFakeChecksDeveloperHomeAdmission(t *testing.T) {
	f := systemtest.New()
	f.Account("dev", 1000, "/home/dev", "/bin/bash")
	u := f.Accounts["dev"]
	if r := f.DevQuery(u, "test", "-d", "/"); r.Code != -1 {
		t.Fatalf("query outside the developer home: got code %d, want -1", r.Code)
	}
	var log bytes.Buffer
	ctx := system.WithCommandLog(t.Context(), output.CommandLog(&log))
	for _, tc := range []struct {
		name  string
		stdin []byte
		argv  []string
	}{
		{"empty vector", nil, nil},
		{"unexpected stdin", []byte{}, []string{"mkdir", "-p", "--", "/home/dev/projects"}},
		{"unlisted mode", nil, []string{"chmod", "0666", "--", "/home/dev/file"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := f.DevRun(ctx, u, tc.stdin, tc.argv...); !errors.Is(err, fs.ErrPermission) {
				t.Fatalf("got %v, want permission denied", err)
			}
		})
	}
	f.UID = u.UID
	if err := f.DevRun(ctx, u, nil, "mkdir", "-p", "--", "/home/dev/projects"); !errors.Is(err, fs.ErrPermission) {
		t.Fatal("non-root developer write", err)
	}
	f.UID = 0
	if log.Len() != 0 || f.Nodes["/home/dev/projects"] != nil {
		t.Fatal("a refused operation logged a command or created a directory")
	}
	if err := f.DevRun(ctx, u, nil, "mkdir", "-p", "--", "/home/dev/projects"); err != nil {
		t.Fatal(err)
	}
	if r := f.DevQuery(u, "test", "-d", "/home/dev/projects"); r.Code != 0 {
		t.Fatalf("query of created directory: got code %d, want 0", r.Code)
	}
}

func TestInitialSSHDirectoryReservationFake(t *testing.T) {
	f := systemtest.New()
	f.Account("dev", 1000, "/home/dev", "/bin/bash")
	u := f.Accounts["dev"]
	const dir = "/home/dev/.ssh"
	f.Dir(dir, u.UID, 0750)
	if err := f.CreateAuthorizedKeys(t.Context(), u, []byte("inert fixture\n")); !errors.Is(err, fs.ErrExist) {
		t.Fatalf("occupied directory: got %v, want %v", err, fs.ErrExist)
	}
	want := []systemtest.Call{
		{Method: "CreateAuthorizedKeys", Args: []string{u.Name}},
		{Method: "DevRun", Args: []string{"mkdir", "-m", "0700", "--", dir}},
	}
	if got := f.Mutations(); !reflect.DeepEqual(got, want) {
		t.Fatalf("mutations: got %v, want %v", got, want)
	}
	if n := f.Nodes[dir]; n == nil || n.Mode != fs.ModeDir|0750 || f.Nodes[dir+"/authorized_keys"] != nil {
		t.Fatal("expected the occupied directory to retain its mode and the key path to remain absent")
	}
}

func TestFakeLockRequiresRootOwnerGroupAndSingleLink(t *testing.T) {
	for _, tc := range []struct {
		name               string
		caller, owner, gid int
		links              uint64
	}{
		{"non-root caller", 1000, 0, 0, 1},
		{"non-root owner", 0, 1000, 0, 1},
		{"non-root group", 0, 0, 1000, 1},
		{"two links", 0, 0, 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.New()
			f.UID = tc.caller
			n := f.File("/lock", "", tc.owner, 0600)
			n.GID, n.Links = tc.gid, tc.links
			if _, err := f.AcquireLock("/lock"); !errors.Is(err, fs.ErrPermission) {
				t.Fatalf("got %v, want permission denied", err)
			}
		})
	}
}
