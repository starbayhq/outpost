package components_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestDockerConflictMatchesStock(t *testing.T) {
	const source = "/etc/apt/sources.list.d/outpost-docker.sources"
	const foreign = "This host has its own Docker. Leaving Docker alone."
	const occupied = source + " is occupied; left unchanged. Skipping dependent resources."
	units := []string{"docker.service", "docker.socket", "containerd.service"}
	rows := vendor(false, true)[1].Resources
	if len(rows) != len(dockerIDs) {
		t.Fatalf("got %d Docker rows, want %d", len(rows), len(dockerIDs))
	}
	for _, tc := range []struct {
		name   string
		masks  int
		path   string
		reason string
		err    error
	}{
		{"clean", 0, "", "", nil},
		{"partial masks", 2, "", "", nil},
		{"partial masks with Docker", 2, "/usr/bin/docker", foreign, nil},
		{"all masks with Docker", 3, "/usr/bin/docker", "", nil},
		{"occupied unit", 1, "/etc/systemd/system/docker.socket", foreign, nil},
		{"foreign source", 0, "/etc/apt/sources.list.d/docker.list", foreign, nil},
		{"partial masks with foreign source", 1, "/etc/apt/sources.list.d/docker.sources", foreign, nil},
		{"all masks with foreign source", 3, "/etc/apt/sources.list.d/docker.sources", "", nil},
		{"occupied vendor source", 0, source, occupied, nil},
		{"all masks with occupied vendor source", 3, source, occupied, nil},
		{"unreadable vendor source", 3, source, "", fs.ErrPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Workbench()
			f.VendorHost()
			for _, unit := range units[:tc.masks] {
				f.Link("/etc/systemd/system/"+unit, "/dev/null")
			}
			if tc.path != "" {
				f.File(tc.path, "foreign", 0, 0644)
			}
			if tc.err != nil {
				f.Errors["ReadFile "+source] = tc.err
			}
			reason, err := outpost.DockerConflict(f)
			if reason != tc.reason || err != tc.err {
				t.Fatalf("DockerConflict = %q, %v, want %q, %v", reason, err, tc.reason, tc.err)
			}
			blocked := reason != "" || err != nil
			for i, r := range rows {
				pending, msg, inspectErr := r.Inspect(f)
				// Without a conflict, only the existing masks are already present.
				wantPending := !blocked && i >= tc.masks
				if pending != wantPending || inspectErr != err || (blocked && msg != reason) {
					t.Errorf("%s: pending=%v message=%q err=%v, want pending=%v with guard %q %v",
						r.ID(), pending, msg, inspectErr, wantPending, reason, err)
				}
			}
			if calls := f.Mutations(); len(calls) != 0 {
				t.Fatalf("inspection mutated host: %v", calls)
			}
		})
	}
}

func TestOccupiedVendorSourceSkipsWholeGroup(t *testing.T) {
	for _, name := range []string{"docker", "tailscale"} {
		t.Run(name, func(t *testing.T) {
			f := systemtest.Workbench()
			f.VendorHost()
			source := "/etc/apt/sources.list.d/outpost-" + name + ".sources"
			original := f.File(source, "Types: deb\n", 0, 0644)
			cs := vendor(name == "tailscale", name == "docker")
			for range 2 {
				f.Calls = nil
				pending, report := inspect(t, f, cs)
				wantRows := len(cs[0].Resources) + len(cs[1].Resources)
				sourceLookups := 0
				for _, call := range f.Calls {
					if call.Method == "Lstat" && call.Args[0] == source {
						sourceLookups++
					}
				}
				if sourceLookups != wantRows {
					t.Fatalf("%d source lookups for %d vendor rows", sourceLookups, wantRows)
				}
				if len(pending) != 0 || strings.Count(report, source+" is occupied; left unchanged") != wantRows ||
					!strings.Contains(report, "Nothing to change.") {
					t.Fatalf("pending %v; want every vendor row to explain the occupied source\n%s", pending, report)
				}
				if changes := apply(t, f, cs); len(changes) != 0 {
					t.Fatalf("occupied vendor source allowed changes: %v", changes)
				}
				if n := f.Nodes[source]; n != original || n.Data != "Types: deb\n" || n.Mode != 0644 {
					t.Fatal("the occupied source changed")
				}
			}
		})
	}
}

func TestOccupiedTailscaleSourceWithIncompletePackage(t *testing.T) {
	f := systemtest.Workbench()
	f.VendorHost()
	const source = "/etc/apt/sources.list.d/outpost-tailscale.sources"
	f.File(source, "Types: deb\n", 0, 0644)
	query := []string{"dpkg-query", "-W", "-f", system.PackageFormat, "tailscale"}
	f.Script(system.Result{Out: "tailscale\tiU \t1\n"}, query...)

	cs := vendor(true, true)
	pending, plan := inspect(t, f, cs)
	if !slices.Equal(pending, dockerIDs) || strings.Count(plan, source+" is occupied") != len(tailscaleIDs) {
		t.Fatalf("want only Docker pending and every Tailscale row skipped, got %v\n%s", pending, plan)
	}
	if _, next := inspect(t, f, cs); next != plan {
		t.Fatalf("repeat plan changed\nfirst:\n%s\nsecond:\n%s", plan, next)
	}
	for _, call := range f.Calls {
		if call.Method == "Query" && slices.Equal(call.Args, query) {
			t.Fatal("queried the Tailscale package with an occupied source")
		}
	}
}
