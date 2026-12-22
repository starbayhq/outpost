package resources

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestRootFileFollowUp(t *testing.T) {
	then := []string{"/usr/sbin/modprobe", "nf_tables"}
	r := RootFile{Path: "/etc/modules-load.d/x.conf", Content: "nf_tables\n", Then: [][]string{then}}
	for _, ok := range []bool{true, false} {
		f := systemtest.New()
		f.Dir("/etc/modules-load.d", 0, 0755)
		if ok {
			f.Script(system.Result{}, then...)
		}
		missing, message, err := r.Inspect(f)
		if err != nil || !missing || !strings.HasSuffix(message, "then run /usr/sbin/modprobe nf_tables.") {
			t.Fatal(missing, message, err)
		}
		err = r.Apply(context.Background(), f)
		calls := f.Mutations()
		if len(calls) != 2 || calls[0].Method != "WriteFileAtomic" || !slices.Equal(calls[1].Args, then) || f.Nodes[r.Path].Data != r.Content {
			t.Fatal("follow-up must run after the write", calls)
		}
		if ok != (err == nil) || !ok && !strings.Contains(err.Error(), "is in place, but") || !ok && !strings.Contains(err.Error(), "Run /usr/sbin/modprobe nf_tables as root by hand") {
			t.Fatal(ok, err)
		}
		f.Calls = nil
		if missing, _, err := r.Inspect(f); err != nil || missing {
			t.Fatal("the written file must be present", err)
		}
		if err := r.Apply(context.Background(), f); err == nil || len(f.Mutations()) != 1 {
			t.Fatal("an existing file must not be replaced or followed up", err, f.Mutations())
		}
	}
}

func TestUnlessAndDeviceLink(t *testing.T) {
	f := systemtest.New()
	f.Dir("/etc/systemd/system", 0, 0755)
	l := Symlink{Path: "/etc/systemd/system/docker.service", Target: "/dev/null"}
	reason := ""
	r := Unless(l, func(system.Facts) (string, error) { return reason, nil })
	if missing, _, err := r.Inspect(f); err != nil || !missing || r.ID() != l.ID() {
		t.Fatal(missing, err)
	}
	reason = "skip"
	if missing, message, err := r.Inspect(f); err != nil || missing || message != "skip" {
		t.Fatal(missing, message, err)
	}
	if err := r.Apply(context.Background(), f); err == nil || len(f.Mutations()) != 0 {
		t.Fatal("a missing target must stop the link", err)
	}
	f.File("/dev/null", "", 0, fs.ModeDevice|fs.ModeCharDevice|0666)
	if err := r.Apply(context.Background(), f); err != nil || f.Nodes[l.Path].Target != "/dev/null" {
		t.Fatal(err)
	}
}
