package main

import (
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/testsupport"
)

func TestRootFilePreservesOperatorContent(t *testing.T) {
	f := testsupport.Ubuntu()
	const path = "/etc/webapp.conf"
	file := f.File(path, "operator content\n", 0, 0644)
	r := outpost.RootFile(path, "mode=dev\n")
	if pending, _, err := r.Inspect(f); err != nil || pending || len(f.Mutations()) != 0 {
		t.Fatal("occupied file should be left alone", pending, err)
	}
	if err := r.Apply(t.Context(), f); err == nil || f.Nodes[path] != file || file.Data != "operator content\n" {
		t.Fatal("expected exclusive create", err)
	}
}

func TestDeveloperFileAndPinnedTool(t *testing.T) {
	f := testsupport.Ubuntu()
	asset := outpost.Asset{
		URL:       "https://example.com/demo-tool",
		SHA256:    strings.Repeat("0", 64), // The fake host downloads nothing.
		Launchers: map[string]string{"demo-tool": "demo-tool"},
	}
	want := []string{"dev-file:projects/webapp/README", "tool:demo-tool"}
	for i, r := range []outpost.Resource{
		outpost.DeveloperFile("dev", "projects/webapp/README", "Read me.\n"),
		outpost.PinnedTool(outpost.Tool{Name: "demo-tool", Version: "1", Format: "raw", AMD64: asset, ARM64: asset}),
	} {
		if r.ID() != want[i] {
			t.Fatalf("ID %q, want %q", r.ID(), want[i])
		}
		if pending, _, err := r.Inspect(f); err != nil || !pending {
			t.Fatalf("%s: %t %v", r.ID(), pending, err)
		}
		if err := r.Apply(t.Context(), f); err != nil {
			t.Fatal(err)
		}
		if pending, _, err := r.Inspect(f); err != nil || pending {
			t.Fatalf("%s: %t %v", r.ID(), pending, err)
		}
	}
	got := f.Nodes["/home/dev/projects/webapp/README"]
	if got.UID != 1000 || got.Data != "Read me.\n" {
		t.Fatal(got)
	}
}
