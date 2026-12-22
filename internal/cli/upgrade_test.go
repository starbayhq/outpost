package cli_test

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/cli"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

const (
	codexLink     = "/usr/local/bin/codex"
	previousCodex = "/opt/outpost/codex-0.9.0/bin/codex"
)

func upgradeHost() *systemtest.Fake {
	f := systemtest.Workbench()
	f.File(paths.Config, systemtest.Minimal+"[agents]\ncodex = true\n", 0, 0644)
	f.File(previousCodex, "keep", 0, 0755)
	f.Link(codexLink, previousCodex)
	return f
}

func TestWorkbenchUpgrade(t *testing.T) {
	for _, tool := range []struct{ name, launcher, previous string }{
		{"codex", codexLink, previousCodex},
		{"herdr-core", "/usr/local/bin/hc", "/opt/outpost/herdr-core-0.0.1/herdr-core"},
		{"gh", "/usr/local/bin/gh", "/opt/outpost/gh-2.9.0/gh_2.9.0_linux_amd64/bin/gh"},
		{"mise", "/usr/local/bin/mise", "/opt/outpost/mise-2025.12.1/mise"},
		{"tree-sitter", "/usr/local/bin/tree-sitter", "/opt/outpost/tree-sitter-0.1.0/tree-sitter"},
	} {
		t.Run(tool.name, func(t *testing.T) {
			f := upgradeHost()
			f.File(tool.previous, "keep", 0, 0755)
			f.Link(tool.launcher, tool.previous)
			f.UID = 1000
			code, preview, diag := run(f, "upgrade", tool.name)
			if code != 0 || diag != "" || !strings.Contains(preview, "from "+tool.previous+" to ") ||
				!strings.Contains(preview, "SHA-256 ") || len(f.Mutations()) != 0 {
				t.Fatal(code, preview, diag, f.Mutations())
			}
			f.UID = 0
			code, report, diag := run(f, "upgrade", tool.name, "--yes")
			target := f.Nodes[tool.launcher].Target
			if code != 0 || diag != "" || target == tool.previous || f.Nodes[tool.previous].Data != "keep" ||
				!strings.Contains(preview, " to "+target) || !strings.HasPrefix(report, preview) ||
				strings.Contains(report, "Next steps") {
				t.Fatal(code, report, diag, target)
			}
			code, again, diag := run(f, "--yes", "upgrade", tool.name)
			if code != 0 || diag != "" || !strings.Contains(again, "already points to "+target) {
				t.Fatal(code, again, diag)
			}
			switches := 0
			for _, c := range f.Mutations() {
				switch c.Method {
				case "UpgradeTool":
					switches++
				case "MkdirAll", "AcquireLock", "NewLog", "AppendLog":
				default:
					t.Fatal("unrelated mutation", c)
				}
			}
			if switches != 1 {
				t.Fatal("expected exactly one switch", switches)
			}
		})
	}
}

func TestUpgradeRejectsUnsafeState(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*systemtest.Fake)
		code   int
	}{
		{"disabled", func(f *systemtest.Fake) { f.File(paths.Config, systemtest.Minimal, 0, 0644) }, 2},
		{"wrong caller", func(f *systemtest.Fake) { f.UID = 1000 }, 1},
		{"unsafe config", func(f *systemtest.Fake) { f.Nodes[paths.Config].UID = 1000 }, 1},
		{"unsafe binary", func(f *systemtest.Fake) { f.Nodes[f.Binary].Mode = 0777 }, 1},
		{"lock held", func(f *systemtest.Fake) { f.Errors["AcquireLock"] = system.ErrLocked }, 4},
		{"download failed", func(f *systemtest.Fake) { f.Errors["UpgradeTool"] = errors.New("verification failed") }, 1},
		{"no launcher", func(f *systemtest.Fake) { delete(f.Nodes, codexLink) }, 1},
		{"foreign file", func(f *systemtest.Fake) { f.File(codexLink, "foreign", 0, 0755) }, 1},
		{"foreign link", func(f *systemtest.Fake) { f.Link(codexLink, "/usr/bin/codex") }, 1},
		{"different tool", func(f *systemtest.Fake) { f.Link(codexLink, "/opt/outpost/other-0.9.0/bin/codex") }, 1},
		{"wrong member", func(f *systemtest.Fake) { f.Link(codexLink, "/opt/outpost/codex-0.9.0/bin/other") }, 1},
		{"untrusted launcher", func(f *systemtest.Fake) { f.Nodes[codexLink].UID = 1000 }, 1},
		{"unsafe directory", func(f *systemtest.Fake) { f.Nodes["/usr/local/bin"].Mode = fs.ModeDir | 0777 }, 1},
		{"unsafe release", func(f *systemtest.Fake) { f.Nodes[previousCodex].Mode = 0777 }, 1},
		{"missing release", func(f *systemtest.Fake) { delete(f.Nodes, previousCodex) }, 1},
		{"downgrade", func(f *systemtest.Fake) {
			const newer = "/opt/outpost/codex-999.0.0/bin/codex"
			f.File(newer, "", 0, 0755)
			f.Link(codexLink, newer)
		}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := upgradeHost()
			tc.change(f)
			original := f.Nodes[codexLink]
			code, out, diag := run(f, "upgrade", "codex", "--yes")
			if code != tc.code || diag == "" || f.Nodes[codexLink] != original {
				t.Fatal(code, out, diag)
			}
			for _, c := range f.Mutations() {
				if c.Method == "UpgradeTool" && tc.name != "download failed" {
					t.Fatal("attempted switch", c)
				}
			}
		})
	}
}

func TestUpgradeDoesNotRunExtensions(t *testing.T) {
	f := upgradeHost()
	extra := func(outpost.Config) outpost.Component {
		return outpost.Component{Name: "demo", Resources: []outpost.Resource{
			outpost.Unless(job("setup"), func(outpost.Facts) (string, error) {
				t.Fatal("upgrade invoked an unrelated inspection")
				return "", nil
			}),
		}}
	}
	var out bytes.Buffer
	code := cli.RunContext(t.Context(), nil, []string{"upgrade", "codex", "--yes"}, f, nil, &out, &out, extra)
	if code != 0 || f.Nodes[codexLink].Target == previousCodex {
		t.Fatal(code, out.String())
	}
}

func TestUpgradeRequiresSamePackageAfterPlanning(t *testing.T) {
	f := upgradeHost()
	var queries int
	f.OnQuery = func(a []string) (system.Result, bool) {
		if len(a) == 2 && a[0] == "dpkg" && a[1] == "--print-architecture" {
			queries++
			// The first platform check and plan see amd64. The locked recheck
			// selects a different package for the same tool and launcher.
			if queries > 2 {
				return system.Result{Out: "arm64\n"}, true
			}
		}
		return system.Result{}, false
	}
	code, out, diag := run(f, "upgrade", "codex", "--yes", "--allow-experimental-platform")
	if code != 1 || !strings.Contains(diag, "changed since the upgrade plan") ||
		!strings.Contains(out, "SHA-256") || f.Nodes[codexLink].Target != previousCodex {
		t.Fatal(code, out, diag)
	}
}
