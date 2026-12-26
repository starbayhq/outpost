package system_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func boundaryViolations(file *ast.File, cli bool) []string {
	var denied []string
	aliases := map[string]string{}
	dotPath := false
	for _, imp := range file.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if p == "os/exec" || p == "os/user" || p == "syscall" || p == "net" ||
			strings.HasPrefix(p, "net/") && p != "net/url" && p != "net/netip" {
			denied = append(denied, "import "+p)
		}
		if p != "os" && p != "path/filepath" {
			continue
		}
		name := filepath.Base(p)
		if imp.Name != nil {
			name = imp.Name.Name
		}
		if name == "." {
			if p == "os" {
				denied = append(denied, "dot import of os")
			} else {
				dotPath = true
			}
		} else {
			aliases[name] = p
		}
	}
	hostPath := []string{"Walk", "WalkDir", "Glob", "EvalSymlinks", "Abs"}
	ast.Inspect(file, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.SelectorExpr:
			pkg, ok := v.X.(*ast.Ident)
			if !ok {
				return true
			}
			member := v.Sel.Name
			switch aliases[pkg.Name] {
			case "os":
				if !cli || !slices.Contains([]string{"Args", "Stdin", "Stdout", "Stderr", "Exit"}, member) {
					denied = append(denied, "os."+member)
				}
			case "path/filepath":
				if slices.Contains(hostPath, member) {
					denied = append(denied, "filepath."+member)
				}
			}
			// The selector's member cannot be a bare dot-imported reference.
			return false
		case *ast.Ident:
			if dotPath && v.Obj == nil && slices.Contains(hostPath, v.Name) {
				denied = append(denied, "filepath."+v.Name)
			}
		}
		return true
	})
	return denied
}

const modulePath = "github.com/starbayhq/outpost"

// Check the stock binary's full dependency graph, including internal/system
// and packages outside the source scan. The source scan separately checks
// which packages the extensions themselves import.
func checkStockDependencies(t *testing.T) map[string]bool {
	t.Helper()
	cmd := exec.Command("go", "list", "-deps", "-mod=readonly", "-buildvcs=false", "-f", "{{.Standard}} {{.ImportPath}}", "std", "./cmd/starbay-outpost")
	cmd.Dir = "../.."
	cmd.Env = append(cmd.Environ(), "CGO_ENABLED=0", "GOPROXY=off", "GOTOOLCHAIN=local")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	std := map[string]bool{}
	sawRoot := false
	for line := range strings.Lines(string(out)) {
		standard, path, _ := strings.Cut(strings.TrimSpace(line), " ")
		if standard == "true" {
			std[path] = true
		}
		if path == modulePath {
			sawRoot = true
		}
		if path == modulePath+"/extensions" || strings.HasPrefix(path, modulePath+"/extensions/") {
			t.Errorf("stock binary depends on %s", path)
		}
	}
	if !sawRoot {
		t.Fatal("stock dependency scan skipped the root package")
	}
	return std
}

func TestOnlySystemAccessesHost(t *testing.T) {
	root := filepath.Join("..", "..")
	std := checkStockDependencies(t)
	scanned := map[string]bool{}
	// "." is the module-root package only. packaging/ is the release builder, not part of the product binary.
	for _, tree := range []string{".", "cmd", "internal", "extensions", "testsupport"} {
		err := filepath.WalkDir(filepath.Join(root, tree), func(path string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if e.IsDir() && tree == "." && path != root {
				return filepath.SkipDir
			}
			if e.IsDir() || filepath.Ext(path) != ".go" || filepath.Dir(path) == filepath.Join(root, "internal", "system") {
				return nil
			}
			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}
			scanned[filepath.ToSlash(path)] = true
			if tree == "extensions" {
				for _, imp := range file.Imports {
					p, _ := strconv.Unquote(imp.Path.Value)
					if !std[p] && p != modulePath && !(strings.HasSuffix(path, "_test.go") && p == modulePath+"/testsupport") {
						t.Errorf("%s imports %s outside the extension API", path, p)
					}
				}
			}
			cli := filepath.Dir(path) == filepath.Join(root, "internal", "cli") || tree == "cmd" || tree == "."
			for _, use := range boundaryViolations(file, cli) {
				t.Errorf("%s crosses the system boundary: %s", path, use)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []string{"../../outpost.go", "../../testsupport/fake.go", "../../cmd/starbay-outpost/main.go", "../../extensions/usermanager/usermanager.go"} {
		if !scanned[want] {
			t.Errorf("boundary scan skipped %s", want)
		}
	}
}

func TestBoundaryScannerControls(t *testing.T) {
	check := func(imp, expr string, cli, wantDenied bool) {
		t.Helper()
		file, e := parser.ParseFile(token.NewFileSet(), "control.go", "package other\nimport "+imp+"\nvar _ = "+expr, 0)
		if e != nil {
			t.Fatal(e)
		}
		got := boundaryViolations(file, cli)
		if (len(got) > 0) != wantDenied {
			t.Errorf("%s %s: %v", imp, expr, got)
		}
	}
	for _, p := range []string{"os/exec", "os/user", "syscall", "net", "net/http", "net/http/httptest", "net/rpc", "net/netip/nested", "net/urlx"} {
		check("_ "+strconv.Quote(p), "0", false, true)
	}
	for _, p := range []string{"net/url", "net/netip"} {
		check("_ "+strconv.Quote(p), "0", false, false)
	}
	for _, member := range []string{"Walk", "WalkDir", "Glob", "EvalSymlinks", "Abs", "Join", "Clean", "IsAbs"} {
		block := !slices.Contains([]string{"Join", "Clean", "IsAbs"}, member)
		check(`"path/filepath"`, "filepath."+member, false, block)
		check(`fp "path/filepath"`, "fp."+member, false, block)
		check(`. "path/filepath"`, member, false, block)
	}
	check(`host "os"`, "host.ReadFile", true, true)
	check(`host "os"`, "host.Stdin", true, false)
	check(`"os"`, "os.Stdin", false, true)
	check(`. "os"`, "Getenv", true, true)
}

func TestCheckedInExample(t *testing.T) {
	data, err := os.ReadFile("../../examples/minimal.toml")
	if err != nil {
		t.Fatal(err)
	}
	starter, err := config.Starter("dev", true)
	if err != nil || !bytes.Equal(data, []byte(starter)) {
		t.Fatal("checked-in example differs from generated config", err)
	}
	c, err := config.Parse(data)
	if err != nil || c.Developer != "dev" || !c.CreateDeveloper || !c.PathBlock || !c.Codex || c.Tailscale || !c.DockerRootless {
		t.Fatal(c, err)
	}
}

func TestPackageBatchUsesIndividualQueryFixtures(t *testing.T) {
	f := systemtest.New()
	f.Package("git", "1")
	f.OnQuery = func(argv []string) (system.Result, bool) {
		return system.Result{Code: 1, Err: "no packages found matching curl"},
			slices.Equal(argv, []string{"dpkg-query", "-W", "-f", system.PackageFormat, "curl"})
	}
	missing, err := system.MissingPackages(f, []string{"curl", "git"})
	if err != nil || !slices.Equal(missing, []string{"curl"}) || len(f.Calls) != 1 {
		t.Fatal(missing, err, f.Calls)
	}
	if _, err := system.MissingPackages(f, []string{"git", "make"}); err == nil {
		t.Fatal("accepted an unscripted package")
	}
}

func TestPackageReportUsesTheWholeQuery(t *testing.T) {
	f := systemtest.New()
	report := system.ReportFacts(f)
	f.Package("git", "1")
	f.Package("curl", "")
	f.Package("make", "1")
	check := func(names, want []string, calls int) {
		t.Helper()
		got, err := system.MissingPackages(report, names)
		if err != nil || !slices.Equal(got, want) || len(f.Calls) != calls {
			t.Fatal(names, got, err, f.Calls)
		}
	}
	check([]string{"git", "curl"}, []string{"curl"}, 1)
	f.Package("curl", "1")
	check([]string{"git", "curl"}, []string{"curl"}, 1)
	check([]string{"make", "curl"}, nil, 2)
	check([]string{"curl"}, nil, 3)
	f.Script(system.Result{Out: "git\tii \t1\n"}, "dpkg-query", "-W", "-f", system.PackageFormat, "git:amd64")
	check([]string{"git:amd64", "curl"}, nil, 4)
	f.Package("gcc", "")
	check([]string{"gcc", "gcc"}, []string{"gcc", "gcc"}, 5)
	f.Script(system.Result{Code: 1, Err: "no packages found matching git:amd64"},
		"dpkg-query", "-W", "-f", system.PackageFormat, "git:arm64")
	if present, err := system.PackageStatus(report, "git:arm64"); err == nil || present {
		t.Fatal("accepted a diagnostic for a different architecture")
	}
	for _, bad := range []string{"--help", "make*", "", "a\x00b"} {
		if r := report.Query("dpkg-query", "-W", "-f", system.PackageFormat, "git", bad); r.Code != -1 {
			t.Fatal("admitted invalid package name", bad, r)
		}
	}
	if len(f.Calls) != 6 || len(f.Mutations()) != 0 {
		t.Fatal(f.Calls)
	}
}

func TestReportPackageGroups(t *testing.T) {
	f := systemtest.Workbench()
	f.Package("tar", "")
	f.Package("git:arm64", "")
	groups := [][]string{{"git", "tar"}, {"curl", "git"}}
	report := system.WithReportPackages(system.ReportFacts(f), groups)
	f.Package("tar", "1")
	for _, tc := range []struct {
		names, missing []string
		calls          int
	}{
		{[]string{"tar", "git", "tar"}, []string{"tar", "tar"}, 1},
		{[]string{"git", "make", "gcc"}, nil, 2}, // A partially covered group is still one query.
		{[]string{"git:arm64", "git"}, []string{"git:arm64"}, 3},
	} {
		missing, err := system.MissingPackages(report, tc.names)
		if err != nil || !slices.Equal(missing, tc.missing) || len(f.Calls) != tc.calls {
			t.Fatal(tc.names, missing, err, f.Calls)
		}
	}
	ro := system.WithReportPackages(system.NewReadOnly(f), groups)
	if present, err := system.PackageStatus(ro, "tar"); !present || err != nil || len(f.Calls) != 4 {
		t.Fatal(present, err, f.Calls)
	}
}

func TestDeveloperTestExpressions(t *testing.T) {
	f := systemtest.Workbench()
	u := f.Accounts["dev"]
	h, child := u.Home, u.Home+"/child"
	ro := system.NewReadOnly(f)
	for _, argv := range [][]string{
		{"test", "-d", h, "-a", "-x", h, "-a", "!", "-L", child},
		{"test", "-w", h, "-a", "-x", h, "-a", "!", "-e", h + "/missing"},
		{"test", "-d", h, "-a", "-O", h, "-a", "-x", h, "-a", "-w", h},
		{"test", "-f", child, "-a", "-O", child, "-a", "-r", child, "-a", "-s", child},
		{"test", "-f", child, "-a", "-r", child, "-a", "-s", child},
	} {
		f.File(child, "fixture", u.UID, 0600)
		if r := ro.DevQuery(u, argv...); r.Code != 0 {
			t.Fatal(argv, r)
		}
		for i := range argv {
			bad := slices.Clone(argv)
			bad[i] = "/outside"
			if r := ro.DevQuery(u, bad...); r.Code != -1 {
				t.Fatal("accepted altered expression", bad, r)
			}
		}
		if len(argv) == 10 {
			for _, p := range []string{h, child + "/nested", child + "/../file", child + "/"} {
				argv[9] = p
				if r := ro.DevQuery(u, argv...); r.Code != -1 {
					t.Fatal("accepted non-child", argv)
				}
			}
		}
	}
	if len(f.Calls) != 5 {
		t.Fatal("rejected vector reached host", f.Calls)
	}
	f.Account("dev", u.UID+1, h, "/bin/bash")
	if r := ro.DevQuery(u, "test", "-d", h, "-a", "-x", h, "-a", "!", "-L", child); r.Code != -1 {
		t.Fatal("used stale developer identity", r)
	}
}

func TestReadOnlyBoundary(t *testing.T) {
	f := systemtest.Ubuntu()
	ro := system.NewReadOnly(f)
	if _, ok := ro.(system.System); ok {
		t.Fatal("facts exposed mutation methods")
	}
	u := f.Accounts["dev"]
	for _, argv := range [][]string{{"apt-get", "update"}, {"sudo", "-n", "-l", "-U", "--help"}, {"sh", "-c", "true"}, {"systemctl", "start", "unit"}} {
		if result := ro.Query(argv...); result.Code != -1 {
			t.Fatal(argv, result)
		}
	}
	for _, argv := range [][]string{{"cat", "/root/.ssh/authorized_keys"}, {"cat", "--", "/home/dev/../outside"}, {"dd", "of=/home/dev/file", "conv=excl", "status=none"}} {
		if result := ro.DevQuery(u, argv...); result.Code != -1 {
			t.Fatal(argv, result)
		}
	}
	if len(f.Calls) != 0 {
		t.Fatal(f.Calls)
	}
	if r := ro.Query("dpkg", "--audit"); r.Code != 0 || len(f.Calls) != 1 {
		t.Fatal(r, f.Calls)
	}
	if r := ro.DevQuery(u, "test", "-d", u.Home); r.Code != 0 || len(f.Mutations()) != 0 {
		t.Fatal(r, f.Calls)
	}

	// A report may reuse a package result. The next report must see live state.
	report := system.ReportFacts(f)
	f.Package("git", "1")
	system.PackageStatus(report, "git")
	f.Package("git", "")
	if present, _ := system.PackageStatus(report, "git"); !present {
		t.Fatal("repeated package query")
	}
	if present, err := system.PackageStatus(system.ReportFacts(f), "git"); present || err != nil {
		t.Fatal("stale package report", err)
	}

	// A declared query may pass through. An execute declaration must stay out.
	query := []string{"/usr/bin/systemctl", "show", "--property=LoadState", "webapp.service"}
	execute := []string{"/usr/bin/systemctl", "is-active", "webapp.service"}
	system.SetCommands(
		func(a []string) bool { return slices.Equal(a, query) },
		func(a []string) bool { return slices.Equal(a, execute) },
		nil,
	)
	t.Cleanup(func() { system.SetCommands(nil, nil, nil) })
	f.Calls = nil
	f.Script(system.Result{Out: "ready"}, query...)
	if r := ro.Query(query...); r.Code != 0 || r.Out != "ready" {
		t.Fatal(r)
	}
	if r := ro.Query(execute...); r.Code != -1 || r.Err != system.ErrReadOnly.Error() {
		t.Fatal(r)
	}
	if len(f.Calls) != 1 || f.Calls[0].Method != "Query" || len(f.Mutations()) != 0 {
		t.Fatal(f.Calls)
	}
}

func TestHomeLinkCacheScope(t *testing.T) {
	f := systemtest.Workbench()
	u := f.Accounts["dev"]
	report := system.ReportFacts(f)
	check := func(s system.Facts, user system.User, code int) {
		t.Helper()
		if r := system.HomeLink(s, user); r.Code != code {
			t.Fatal(r, code)
		}
	}
	check(report, u, 1)
	other := u
	other.UID++
	check(report, other, -1)
	f.Link(u.Home, "/elsewhere")
	check(system.ReportFacts(f), u, 0)
	check(system.NewReadOnly(f), u, 0)
	check(f, u, 0)
	f.Dir("/home", 1000, 0755)
	f.Dir(u.Home, 1000, 0755)
	report = system.ReportFacts(f)
	check(report, u, 1)
	f.Link(u.Home, "/elsewhere")
	check(report, u, 0)
	if len(f.Mutations()) != 0 {
		t.Fatal(f.Mutations())
	}
}

func TestDeveloperStatPolicy(t *testing.T) {
	f := systemtest.Workbench()
	u := f.Accounts["dev"]
	report := system.ReportFacts(f)
	for _, args := range [][]string{
		{"stat", "--printf=.", "/root"}, {"stat", "--printf=.", u.Home + "/../other"},
		{"stat", "--printf=%n", u.Home}, {"stat", "-L", u.Home}, {"stat", "--printf=.", u.Home, u.Home},
	} {
		if report.DevQuery(u, args...).Code != -1 || len(f.Calls) != 0 {
			t.Fatal("unexpected access", args, f.Calls)
		}
	}
	if r := report.DevQuery(u, "stat", "--printf=.", u.Home); r.Code != 0 || r.Out != "." || r.Err != "" {
		t.Fatal(r)
	}
	f.Account("dev", u.UID+1, u.Home, u.Shell)
	if r := report.DevQuery(u, "stat", "--printf=.", u.Home); r.Code != -1 {
		t.Fatal("used stale developer identity", r)
	}
}
