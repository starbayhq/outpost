package engine_test

import (
	"bytes"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/engine"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func filePaths(s *systemtest.Fake, method string) []string {
	var paths []string
	for _, call := range s.Calls {
		if call.Method == method {
			paths = append(paths, call.Args[0])
		}
	}
	return paths
}

func TestApplyFailureAndRetryFromLiveState(t *testing.T) {
	s := systemtest.New()
	s.Dir("/example", 0, 0755)
	file := func(name string) resources.RootFile {
		return resources.RootFile{Path: "/example/" + name, Content: "new"}
	}
	a, b, c := file("a"), file("b"), file("c")
	group := []resources.Component{{Name: "fixture", Resources: []resources.Resource{a, b, c}}}
	var out bytes.Buffer
	w := output.New(s, &out, &out, true)
	yes := func([]engine.PendingRow) error { return nil }
	s.Errors["WriteFileAtomic "+b.Path] = fs.ErrPermission
	err := engine.Apply(t.Context(), s, group, w, yes)
	if err == nil || !strings.Contains(err.Error(), b.ID()) || s.Nodes[a.Path] == nil || s.Nodes[b.Path] != nil || s.Nodes[c.Path] != nil {
		t.Fatal(err, out.String())
	}
	if !strings.Contains(err.Error(), "/logs/apply-") {
		t.Fatal("missing log location", err)
	}
	delete(s.Errors, "WriteFileAtomic "+b.Path)
	s.File(a.Path, "changed since first apply", 0, 0644)
	s.Calls = nil
	if err := engine.Apply(t.Context(), s, group, w, yes); err != nil {
		t.Fatal(err)
	}
	writes := filePaths(s, "WriteFileAtomic")
	if !slices.Equal(writes, []string{b.Path, c.Path}) || s.Nodes[a.Path].Data != "changed since first apply" {
		t.Fatal(writes)
	}
}

func TestApplyRechecksApprovedItemsAndStopsOnInspectionFailure(t *testing.T) {
	s := systemtest.New()
	s.Dir("/example", 0, 0755)
	const path = "/example/later"
	first := resources.WithID(resources.RootFile{Path: path, Content: "supplied independently"}, "first")
	failInspect := false
	described := resources.Unless(resources.RootFile{Path: path, Content: "new"}, func(f system.Facts) (string, error) {
		if _, ok := f.(system.System); ok {
			t.Fatal("inspection received mutation methods")
		}
		if failInspect {
			return "check the input", fs.ErrPermission
		}
		return "", nil
	})
	group := []resources.Component{{Name: "one", Resources: []resources.Resource{first}}, {Name: "two", Resources: []resources.Resource{described}}}
	var out bytes.Buffer
	w := output.New(s, &out, &out, true)
	called := false
	confirm := func([]engine.PendingRow) error { called = true; return nil }
	if err := engine.Apply(t.Context(), s, group, w, confirm); err != nil || !called {
		t.Fatal(err)
	}
	if s.Nodes[path].Data != "supplied independently" || strings.Contains(out.String(), "Applying "+described.ID()) {
		t.Fatal(out.String())
	}
	called = false
	s.Calls = nil
	delete(s.Nodes, path)
	failInspect = true
	err := engine.Apply(t.Context(), s, group, w, confirm)
	if err == nil || !strings.Contains(err.Error(), described.ID()) || !strings.Contains(out.String(), "check the input") || called {
		t.Fatal(err, out.String())
	}
	for _, call := range s.Calls {
		if call.Method == "NewLog" || call.Method == "WriteFileAtomic" {
			t.Fatal("continued after failed inspection", call)
		}
	}
}
