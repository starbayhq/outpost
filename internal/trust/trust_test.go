package trust_test

import (
	"io/fs"
	"testing"

	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/system/systemtest"
	"github.com/starbayhq/outpost/internal/trust"
)

func TestOwnershipAndPathTypes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		setup   func(*systemtest.Fake)
		trusted bool
	}{
		{"root-owned", func(*systemtest.Fake) {}, true},
		{"non-root owner", func(f *systemtest.Fake) { f.Nodes[paths.Config].UID = 1000 }, false},
		{"group-writable parent", func(f *systemtest.Fake) { f.Nodes["/etc"].Mode |= 0020 }, false},
		{"world-writable root", func(f *systemtest.Fake) { f.Nodes["/"].Mode |= 0002 }, false},
		{"world-writable file", func(f *systemtest.Fake) { f.Nodes[paths.Config].Mode |= 0002 }, false},
		{"special file", func(f *systemtest.Fake) { f.Nodes[paths.Config].Mode = fs.ModeNamedPipe }, false},
		{"directory", func(f *systemtest.Fake) { f.Dir(paths.Config, 0, 0755) }, false},
		{"symlink to user file", func(f *systemtest.Fake) { f.File("/etc/target", "", 1000, 0644); f.Link(paths.Config, "../target") }, false},
		{"symlink to trusted file", func(f *systemtest.Fake) { f.File("/etc/target", "", 0, 0644); f.Link(paths.Config, "../target") }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.Ubuntu()
			tc.setup(f)
			got, err := trust.Check(f, paths.Config)
			if err != nil || got.Trusted != tc.trusted || got.Reason == "" {
				t.Fatal(got, err)
			}
			if tc.name == "symlink to trusted file" && got.Path != "/etc/target" {
				t.Fatal(got)
			}
		})
	}
}

func TestUnavailableAndLoop(t *testing.T) {
	f := systemtest.Ubuntu()
	f.Link("/cycle", "/cycle")
	for _, p := range []string{"/cycle", "/absent"} {
		if _, err := trust.Check(f, p); err == nil {
			t.Fatal(p)
		}
	}
	f.Binary = "/home/dev/bin/starbay-outpost"
	f.File(f.Binary, "", 0, 0755)
	got, err := trust.Running(f)
	if err != nil || got.Trusted {
		t.Fatal(got, err)
	}
}
