package resources

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestAccountConflictsAndOptIn(t *testing.T) {
	for _, tc := range []struct {
		name   string
		create bool
		prep   func(*systemtest.Fake)
	}{
		{"system account", false, func(f *systemtest.Fake) { f.Account("dev", 501, "/home/dev", "/bin/bash") }},
		{"missing opt-in", false, func(f *systemtest.Fake) { delete(f.Accounts, "dev"); delete(f.Nodes, "/home/dev") }},
		{"occupied home", true, func(f *systemtest.Fake) { delete(f.Accounts, "dev") }},
		{"inaccessible home base", true, func(f *systemtest.Fake) {
			delete(f.Accounts, "dev")
			delete(f.Nodes, "/home/dev")
			f.Dir("/home", 0, 0750)
		}},
		{"unknown account", true, func(f *systemtest.Fake) { f.Errors["LookupUser dev"] = fs.ErrPermission }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := Account{Config: config.Config{Developer: "dev", CreateDeveloper: tc.create}}
			f := systemtest.Ubuntu()
			tc.prep(f)
			if _, _, err := a.Inspect(f); err == nil {
				t.Fatal("expected inspection error")
			}
			if err := a.Apply(t.Context(), f); err == nil || len(f.Mutations()) != 0 {
				t.Fatal("expected refusal before any mutation")
			}
		})
	}
}

func TestExistingAccountUsesDeveloperProbeAndIsPreserved(t *testing.T) {
	f := systemtest.Ubuntu()
	a := Account{Config: config.Config{Developer: "dev", CreateDeveloper: true}}
	keyFile := paths.AuthorizedKeys("/home/dev")
	delete(f.Nodes, keyFile)
	missing, message, err := a.Inspect(f)
	if err != nil || missing || !strings.Contains(message, "sudo -u dev -H -- /bin/sh") ||
		!strings.Contains(message, `mkdir -p -- "$HOME/.ssh" && cat >> "$HOME/.ssh/authorized_keys"`) {
		t.Fatal("expected manual SSH guidance for the existing account")
	}
	if calledWith(f, "ReadFile", keyFile) {
		t.Fatal("read keys outside developer credentials")
	}
	if !calledWith(f, "DevQuery", keyFile) {
		t.Fatal("missing developer-credential inspection")
	}
	if err := a.Apply(t.Context(), f); err != nil || len(f.Mutations()) != 0 {
		t.Fatal("existing user was not preserved")
	}
}

func TestExistingAccountKeyPath(t *testing.T) {
	const dir = "/home/dev/.ssh"
	key := paths.AuthorizedKeys("/home/dev")
	a := Account{Config: config.Config{Developer: "dev"}}
	for _, tc := range []struct {
		name, warning string
		setup         func(*systemtest.Fake)
	}{
		{"present", "", func(*systemtest.Fake) {}},
		{"directory", "unavailable", func(f *systemtest.Fake) { f.Dir(key, 1000, 0700); f.Nodes[key].Data = "entries" }},
		{"unreadable", "unavailable", func(f *systemtest.Fake) { f.Nodes[key].UID, f.Nodes[key].Mode = 0, 0600 }},
		{"root-owned but readable", "", func(f *systemtest.Fake) { f.Nodes[key].UID, f.Nodes[key].Mode = 0, 0644 }},
		{"empty", "missing_or_empty", func(f *systemtest.Fake) { f.Nodes[key].Data = "" }},
		{"missing directory", "missing_or_empty", func(f *systemtest.Fake) {
			delete(f.Nodes, key)
			delete(f.Nodes, dir)
		}},
		{"inaccessible home", "unavailable", func(f *systemtest.Fake) { f.Dir("/home/dev", 0, 0700) }},
		{"inaccessible directory", "unavailable", func(f *systemtest.Fake) { f.Dir(dir, 0, 0700) }},
		{"non-directory", "unavailable", func(f *systemtest.Fake) { f.File(dir, "", 1000, 0700) }},
		{"dangling directory link", "unavailable", func(f *systemtest.Fake) { f.Link(dir, "/missing") }},
		{"dangling key link", "unavailable", func(f *systemtest.Fake) { f.Link(key, "/missing") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			tc.setup(f)
			r, err := a.InspectDetails(f)
			if err != nil || r.Pending || r.KeyWarning != tc.warning || len(f.Mutations()) != 0 {
				t.Fatal("unexpected account status", r.KeyWarning, err)
			}
			probes := 0
			for _, call := range f.Calls {
				if call.Method == "LookupUser" {
					continue
				}
				probes++
				if call.Method != "DevQuery" || call.Args[1] != "test" ||
					tc.warning == "" && !slices.Equal(call.Args, []string{"dev", "test", "-f", key, "-a", "-r", key, "-a", "-s", key}) {
					t.Fatal("unexpected key inspection", call.Method)
				}
			}
			if tc.warning == "" && probes != 1 {
				t.Fatal("expected one check for a usable key file")
			}
		})
	}
}

func calledWith(f *systemtest.Fake, method, arg string) bool {
	return slices.ContainsFunc(f.Calls, func(c systemtest.Call) bool {
		return c.Method == method && slices.Contains(c.Args, arg)
	})
}

func TestLinkIsExclusiveAndRecognizesMatchingTarget(t *testing.T) {
	l := Symlink{paths.FDLink, paths.FDFind}
	f := systemtest.New()
	f.Dir(filepath.Dir(l.Path), 0, 0755)
	missing, message, err := l.Inspect(f)
	if err != nil || !missing || !strings.Contains(message, l.Target) || len(f.Mutations()) != 0 {
		t.Fatal("expected a read-only plan for the new fd link")
	}
	if err := l.Apply(t.Context(), f); err == nil || len(f.Mutations()) != 0 {
		t.Fatal("cannot create fd link without an executable fdfind")
	}
	f.File(l.Target, "", 0, 0755)
	if err := l.Apply(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	if missing, _, err := l.Inspect(f); err != nil || missing {
		t.Fatal("expected correct destination to satisfy the resource")
	}
	f.Dir(filepath.Dir(l.Path), 0, 0700)
	if _, _, err := l.Inspect(f); err == nil {
		t.Fatal("accepted an inaccessible launcher directory")
	}
}

func TestLinkPreservesForeignEntries(t *testing.T) {
	l := Symlink{paths.FDLink, paths.FDFind}
	for _, tc := range []struct {
		name string
		put  func(*systemtest.Fake)
	}{
		{"file", func(f *systemtest.Fake) { f.File(l.Path, "preserve", 0, 0755) }},
		{"directory", func(f *systemtest.Fake) { f.Dir(l.Path, 0, 0755) }},
		{"link", func(f *systemtest.Fake) { f.File("/usr/bin/other", "", 0, 0755); f.Link(l.Path, "/usr/bin/other") }},
		{"dangling link", func(f *systemtest.Fake) { f.Link(l.Path, "/usr/bin/other") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.New()
			tc.put(f)
			before := *f.Nodes[l.Path]
			missing, message, err := l.Inspect(f)
			if err != nil || missing || !strings.Contains(message, "Leaving it alone") {
				t.Fatal("foreign entry should be reported as present", message, err)
			}
			if err := l.Apply(t.Context(), f); err != nil || len(f.Mutations()) != 0 || *f.Nodes[l.Path] != before {
				t.Fatal("apply should preserve the foreign entry without blocking", err)
			}
		})
	}
}

func TestLinkKeepsInspectionErrors(t *testing.T) {
	l := Symlink{paths.FDLink, paths.FDFind}
	for _, method := range []string{"Lstat", "Readlink"} {
		f := systemtest.New()
		f.Link(l.Path, "/usr/bin/other")
		f.Errors[method+" "+l.Path] = fs.ErrPermission
		if _, _, err := l.Inspect(f); err == nil {
			t.Fatalf("inspection ignored a %s failure", method)
		}
	}
}

func TestPackagesOnlyRequestMissingAndStopOnFailure(t *testing.T) {
	p := Packages{Names: []string{"git", "gcc", "make"}}
	update := []string{"apt-get", "--error-on=any", "update"}
	install := []string{"apt-get", "install", "-o", "DPkg::Lock::Timeout=300", "--assume-yes", "--no-install-recommends", "--no-remove", "--", "gcc", "make"}
	for _, tc := range []struct {
		name, fail            string
		installedDuringUpdate bool
	}{
		{name: "success"},
		{name: "update failed", fail: "update"},
		{name: "install failed", fail: "install"},
		{name: "installed during refresh", installedDuringUpdate: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.New()
			f.Package("git", "1")
			f.Package("gcc", "")
			f.Package("make", "")
			missing, message, err := p.Inspect(f)
			if err != nil || !missing || !strings.Contains(message, "gcc, make") || !strings.Contains(message, "refuses any package removal") || len(f.Mutations()) != 0 {
				t.Fatal("expected a read-only plan naming the missing packages and apt safeguards")
			}
			f.OnExecute = func(argv []string) (system.Result, error) {
				if tc.installedDuringUpdate {
					f.Package("gcc", "1")
					f.Package("make", "1")
				}
				if slices.Contains(argv, tc.fail) {
					return system.Result{Code: 100, Err: "E: Unable to resolve package dependencies\nW: Repository https://example.com?secret=private-marker"}, errors.New("command exited with status 100")
				}
				return system.Result{}, nil
			}
			var log bytes.Buffer
			err = p.Apply(system.WithCommandLog(t.Context(), output.CommandLog(&log)), f)
			if (err != nil) != (tc.fail != "") || err != nil && !strings.Contains(err.Error(), "apt-get "+tc.fail) {
				t.Fatal("unexpected apt result", err)
			}
			if err != nil && (!strings.Contains(err.Error(), "Unable to resolve package dependencies") ||
				strings.Contains(err.Error(), "private-marker")) {
				t.Fatal("expected a specific apt diagnostic with the source URL redacted")
			}
			if !strings.Contains(log.String(), "apt-get") || strings.Contains(log.String(), "Unable to resolve") ||
				strings.Contains(log.String(), "private-marker") {
				t.Fatal("command log should contain argv and omit apt diagnostics")
			}
			calls := f.Mutations()
			if len(calls) == 0 || !slices.Equal(calls[0].Args, update) {
				t.Fatal("apply must start by updating apt")
			}
			if tc.fail == "update" || tc.installedDuringUpdate {
				if len(calls) != 1 {
					t.Fatal("unexpected install after update", calls)
				}
			} else if len(calls) != 2 || !slices.Equal(calls[1].Args, install) {
				t.Fatal("unexpected install arguments", calls)
			}
		})
	}
}

func TestPackageQueryPreservesOrderAndRechecks(t *testing.T) {
	f := systemtest.New()
	p := Packages{Names: []string{"make", "git", "gcc", "g++"}}
	query := []string{"dpkg-query", "-W", "-f", system.PackageFormat, "make", "git", "gcc", "g++"}
	f.Script(system.Result{
		Code: 1, Out: "gcc\trc \t1\ngit\tii \t1\n",
		Err: "dpkg-query: no packages found matching g++\ndpkg-query: no packages found matching make\n",
	}, query...)
	missing, message, err := p.Inspect(system.ReportFacts(f))
	if err != nil || !missing || !strings.Contains(message, "make, gcc, g++") ||
		len(f.Calls) != 1 || !slices.Equal(f.Calls[0].Args, query) {
		t.Fatal(message, err, f.Calls)
	}
	f.OnExecute = func(a []string) (system.Result, error) {
		if a[2] == "update" {
			f.Script(system.Result{
				Code: 1, Out: "gcc\tii \t1\ngit\tii \t1\n",
				Err: "dpkg-query: no packages found matching g++\ndpkg-query: no packages found matching make\n",
			}, query...)
		}
		return system.Result{}, nil
	}
	if err := p.Apply(t.Context(), f); err != nil {
		t.Fatal(err)
	}
	changes := f.Mutations()
	if len(changes) != 2 || !slices.Equal(changes[1].Args[8:], []string{"make", "g++"}) {
		t.Fatal(changes)
	}
}

func TestCancelledPackageQueryStopsBeforeApt(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f := systemtest.New()
	f.OnQuery = func(argv []string) (system.Result, bool) {
		cancel()
		return system.Result{Code: -1}, true
	}
	p := Packages{Names: []string{"git", "make"}}
	if err := p.Apply(ctx, f); !errors.Is(err, context.Canceled) || strings.Contains(err.Error(), "dpkg --audit") || len(f.Mutations()) != 0 {
		t.Fatal(err, f.Calls)
	}
}

func TestAmbiguousPackageQueryStopsBeforeApt(t *testing.T) {
	const git = "git\tii \t1\n"
	const curl = "curl\tii \t1\n"
	const absent = "dpkg-query: no packages found matching curl\n"
	for _, r := range []system.Result{
		{Out: git}, {Out: git + curl + curl}, {Out: git + curl + "make\tii \t1\n"},
		{Out: git + "curl\tiU \t1\n"}, {Out: git + "curl\tii \t\n"},
		{Code: 1, Out: git + curl}, {Code: 1, Out: git + curl, Err: absent},
		{Code: 1, Out: git, Err: absent + "unexpected warning\n"},
		{Code: 1, Out: git, Err: absent + absent}, {Code: 2, Out: git, Err: absent},
	} {
		f := systemtest.New()
		f.Script(r, "dpkg-query", "-W", "-f", system.PackageFormat, "git", "curl")
		p := Packages{Names: []string{"git", "curl"}}
		if pending, _, err := p.Inspect(system.ReportFacts(f)); err == nil || pending {
			t.Errorf("ambiguous reply %+v yielded pending=%t, err=%v", r, pending, err)
		}
		if err := p.Apply(t.Context(), f); err == nil || !strings.Contains(err.Error(), "dpkg --audit") || len(f.Mutations()) != 0 {
			t.Errorf("ambiguous reply %+v yielded %v and %v", r, err, f.Mutations())
		}
	}
}

func TestAptDiagnosticKeepsLateErrorsAndRedactsBeforeClipping(t *testing.T) {
	const secret = "private-marker"
	line := strings.Repeat("界", 240)
	r := system.Result{Out: strings.Repeat("progress\n", 4096) +
		"-----BEGIN PRIVATE KEY-----\nE: " + secret + "\n-----END PRIVATE KEY-----\n" +
		"E: https://example.com/" + secret + "\nErr: token=" + secret + "\nError: last\n"}
	if got := aptDiagnostic(r); got != "E: [repository URL]\nErr: token=[redacted]\nError: last" {
		t.Fatal(got)
	}
	r.Err = line + "\n" + line + "界\nthird\nfourth\nfifth"
	if got := aptDiagnostic(r); got != line+"\n"+line+"...\nthird\nfourth" {
		t.Fatal(got)
	}
}
