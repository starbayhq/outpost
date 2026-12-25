package components_test

import (
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestPinnedToolLauncherSet(t *testing.T) {
	const bin = "/usr/local/bin/"
	tool := outpost.PinnedTool(outpost.Tool{
		Name: "example", Version: "2", Format: "tar.gz",
		AMD64: outpost.Asset{URL: "https://example.com/tool", SHA256: strings.Repeat("0", 64),
			Launchers: map[string]string{"b": "bin/sha256", "a": "a"}},
	})
	arm := systemtest.Ubuntu()
	arm.Script(system.Result{Out: "arm64\n"}, "dpkg", "--print-architecture")
	if pending, _, err := tool.Inspect(arm); pending || err == nil || err.Error() != "tool example has no launchers for arm64" {
		t.Fatal("expected empty launcher set rejection", err)
	}

	f := systemtest.Ubuntu()
	f.Dir(bin, 0, 0755)
	if pending, message, err := tool.Inspect(f); !pending || err != nil || !strings.Contains(message, bin+"a, "+bin+"b") {
		t.Fatal(pending, message, err)
	}
	f.File(bin+"b", "", 0, 0755)
	if pending, _, err := tool.Inspect(f); pending || err == nil || !strings.Contains(err.Error(), "partial launcher layout") {
		t.Fatal("expected partial layout error", err)
	}
	f.Link(bin+"a", "/usr/bin/a")
	f.Dir(bin, 0, 0700)
	if pending, message, err := tool.Inspect(f); pending || err != nil || message != bin+"a, "+bin+"b is present, not installed by Outpost." {
		t.Fatal(pending, message, err)
	}

	// A complete, trusted installation stays in place, even on an earlier version.
	f.Dir(bin, 0, 0755)
	for _, dir := range []string{"/opt/outpost/example-1/", "/opt/outpost/example-2/"} {
		// The digit in sha256 is part of the filename, even when the pin is "2".
		for name, member := range map[string]string{"a": "a", "b": "bin/sha256"} {
			f.File(dir+member, "", 0, 0755)
			f.Link(bin+name, dir+member)
		}
		want := bin + "a points to " + dir + "a, " + bin + "b points to " + dir + "bin/sha256."
		if pending, message, err := tool.Inspect(f); pending || err != nil || message != want {
			t.Fatal(pending, message, err)
		}
		if err := tool.Apply(t.Context(), f); err != nil || len(f.Mutations()) != 0 {
			t.Fatalf("managed launchers should stay untouched: %v, %v", err, f.Mutations())
		}
	}
}

// A plan must report what InstallTool would refuse, before apply changes anything else.
func TestPinnedToolRefusedInPlan(t *testing.T) {
	good := outpost.Tool{Name: "example", Version: "1.0.0", Format: "raw", AMD64: outpost.Asset{
		URL: "https://example.com/tool", SHA256: strings.Repeat("0", 64), Launchers: map[string]string{"example": "example"}}}
	for _, tc := range []struct {
		name, want string
		edit       func(*outpost.Tool, *systemtest.Fake)
	}{
		{"accepted", "", func(*outpost.Tool, *systemtest.Fake) {}},
		{"writable launcher directory", "unsafe directory /usr/local/bin", func(_ *outpost.Tool, f *systemtest.Fake) { f.Dir("/usr/local/bin", 0, 0777) }},
		{"private launcher directory", "unsafe directory /usr/local/bin", func(_ *outpost.Tool, f *systemtest.Fake) { f.Dir("/usr/local/bin", 0, 0700) }},
		{"missing launcher directory", "/usr/local/bin", func(_ *outpost.Tool, f *systemtest.Fake) { delete(f.Nodes, "/usr/local/bin") }},
		{"missing release parent", "/opt/outpost", func(_ *outpost.Tool, f *systemtest.Fake) {
			for path := range f.Nodes {
				if path == "/opt" || strings.HasPrefix(path, "/opt/") {
					delete(f.Nodes, path)
				}
			}
		}},
		{"foreign release directory", "unsafe directory /opt/outpost", func(_ *outpost.Tool, f *systemtest.Fake) { f.Dir("/opt/outpost", 1000, 0755) }},
		{"HTTP", "invalid pin", func(p *outpost.Tool, _ *systemtest.Fake) { p.AMD64.URL = "http://example.com/tool" }},
		{"URL credentials", "invalid pin", func(p *outpost.Tool, _ *systemtest.Fake) { p.AMD64.URL = "https://dev@example.com/tool" }},
		{"short digest", "invalid pin", func(p *outpost.Tool, _ *systemtest.Fake) { p.AMD64.SHA256 = "00" }},
		{"unknown format", "invalid pin", func(p *outpost.Tool, _ *systemtest.Fake) { p.Format = "zip" }},
		{"escaping member", "invalid pin", func(p *outpost.Tool, _ *systemtest.Fake) {
			p.Format, p.AMD64.Launchers = "tar.gz", map[string]string{"example": "../example"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, tool := systemtest.Ubuntu(), good
			tc.edit(&tool, f)
			pending, message, err := outpost.PinnedTool(tool).Inspect(f)
			installErr := f.InstallTool(t.Context(), tool)
			if tc.want == "" {
				if !pending || err != nil || installErr != nil {
					t.Fatal(pending, err, installErr)
				}
				return
			}
			if pending || err == nil || !strings.Contains(err.Error(), tc.want) || installErr == nil {
				t.Fatal(pending, message, err, installErr)
			}
		})
	}
}
