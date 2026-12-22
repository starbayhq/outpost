package platform_test

import (
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/apperr"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestGateMatrix(t *testing.T) {
	for _, tc := range []struct {
		name, kernel, id, version, arch string
		flag, want                      bool
	}{
		{"release", "linux", "ubuntu", "26.04", "amd64", false, true}, {"experimental refused", "linux", "ubuntu", "26.04", "arm64", false, false},
		{"experimental enabled", "linux", "ubuntu", "26.04", "arm64", true, true}, {"noble", "linux", "ubuntu", "24.04", "amd64", true, false},
		{"debian", "linux", "debian", "26.04", "amd64", true, false}, {"macOS", "darwin", "ubuntu", "26.04", "amd64", true, false},
		{"missing os-release", "linux", "", "", "amd64", false, false}, {"other arch", "linux", "ubuntu", "26.04", "riscv64", true, false},
		{"missing dpkg", "linux", "ubuntu", "26.04", "", true, false},
		{"quoted arch", "linux", "ubuntu", "26.04", "'amd64'", true, false},
		{"padded arch", "linux", "ubuntu", "26.04", "amd64 ", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := systemtest.Ubuntu()
			s.Kernel = tc.kernel
			if tc.id == "" {
				delete(s.Nodes, paths.OSRelease)
			} else {
				s.File(paths.OSRelease, "ID='"+tc.id+"'\nVERSION_ID=\""+tc.version+"\"\nVERSION_CODENAME=resolute", 0, 0644)
			}
			s.Script(system.Result{Out: tc.arch}, "dpkg", "--print-architecture")
			f := platform.Inspect(s)
			if f.Supported(tc.flag) != tc.want {
				t.Errorf("%+v", f)
			}
			err := f.RequireMutation(tc.flag)
			if (err == nil) != tc.want {
				t.Fatalf("mutation gate for %+v: %v", f, err)
			}
			if err != nil && (apperr.Code(err) != apperr.Unsupported || !strings.Contains(err.Error(), platform.UnsupportedHint)) {
				t.Errorf("unexpected refusal: %v", err)
			}
			queries := 0
			for _, call := range s.Calls {
				if call.Method == "Query" {
					queries++
				}
			}
			target := tc.kernel == "linux" && tc.id == "ubuntu" && tc.version == "26.04"
			if target && queries != 1 || !target && queries != 0 || len(s.Mutations()) != 0 {
				t.Fatalf("unexpected platform inspection: %v", s.Calls)
			}
			if tc.want && (f.ID != tc.id || f.Release != tc.version || f.Arch != tc.arch || f.PIDOne != "systemd") {
				t.Fatal(f)
			}
		})
	}
}

func TestAmbiguousReleaseStopsBeforePackageQueries(t *testing.T) {
	for _, conflict := range []string{"ID=ubuntu", "ID=other", "VERSION_ID=13", "VERSION_ID=26.04"} {
		s := systemtest.Ubuntu()
		s.File(paths.OSRelease, conflict+"\nID=ubuntu\nVERSION_ID=26.04\n", 0, 0644)
		f := platform.Inspect(s)
		if f.Supported(true) || apperr.Code(f.RequireMutation(true)) != apperr.Unsupported {
			t.Errorf("conflicting %q accepted as %+v", conflict, f)
		}
		for _, call := range s.Calls {
			if call.Method == "Query" {
				t.Errorf("queried package manager for conflicting %q", conflict)
			}
		}
	}
}

func TestMutationRequiresLiveArchitectureAndSystemd(t *testing.T) {
	s := systemtest.Ubuntu()
	s.Script(system.Result{Code: 1, Out: "amd64\n"}, "dpkg", "--print-architecture")
	if host := platform.Inspect(s); host.Supported(true) || host.Arch != "" {
		t.Fatal("used output from a failed query", host)
	}
	s.Script(system.Result{Out: "arm64\n"}, "dpkg", "--print-architecture")
	for _, init := range []string{"", "other", "'systemd'", " systemd"} {
		s.File(paths.PIDOne, init, 0, 0444)
		host := platform.Inspect(s)
		if err := host.RequireMutation(true); !host.Supported(true) ||
			apperr.Code(err) != apperr.Unsupported || !strings.Contains(err.Error(), "systemd as PID 1") {
			t.Fatalf("platform %+v: %v", host, err)
		}
	}
}
