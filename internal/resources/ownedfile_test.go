package resources

import (
	"context"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/starbayhq/outpost/internal/system"
	"github.com/starbayhq/outpost/internal/system/systemtest"
)

func TestOwnedFileInspectAndApply(t *testing.T) {
	const path = "/etc/example/app/settings"
	r := RootFile{Path: path, Content: "managed\n", Replace: true}
	for _, tc := range []struct {
		name, action string
		setup        func(*systemtest.Fake)
		wantErr      bool
	}{
		{name: "missing parents", action: "Create"},
		{name: "absent", action: "Create", setup: func(f *systemtest.Fake) { f.Dir("/etc/example/app", 0, 0755) }},
		{name: "equal", setup: func(f *systemtest.Fake) { f.File(path, r.Content, 0, 0644) }},
		{name: "content", action: "Replace", setup: func(f *systemtest.Fake) { f.File(path, "old", 0, 0644) }},
		{name: "permissions", action: "Replace", setup: func(f *systemtest.Fake) { f.File(path, r.Content, 0, 0755) }},
		{name: "special bits", action: "Replace", setup: func(f *systemtest.Fake) { f.File(path, r.Content, 0, fs.ModeSetuid|0644) }},
		{name: "writable", action: "Replace", setup: func(f *systemtest.Fake) { f.File(path, r.Content, 0, 0664) }},
		{name: "owner", setup: func(f *systemtest.Fake) { f.File(path, "old", 1000, 0644) }},
		{name: "group", setup: func(f *systemtest.Fake) { f.File(path, "old", 0, 0644).GID = 1000 }},
		{name: "hard link", setup: func(f *systemtest.Fake) { f.File(path, "old", 0, 0644).Links = 2 }},
		{name: "directory", setup: func(f *systemtest.Fake) { f.Dir(path, 0, 0755) }},
		{name: "FIFO", setup: func(f *systemtest.Fake) { f.File(path, "", 0, fs.ModeNamedPipe|0600) }},
		{name: "symlink", setup: func(f *systemtest.Fake) { f.Link(path, "/etc/other") }},
		{name: "foreign ancestor", wantErr: true, setup: func(f *systemtest.Fake) { f.Dir("/etc/example", 1000, 0755) }},
		{name: "writable ancestor", wantErr: true, setup: func(f *systemtest.Fake) { f.Dir("/etc/example", 0, 0775) }},
		{name: "symlink ancestor", wantErr: true, setup: func(f *systemtest.Fake) { f.Link("/etc/example", "/etc") }},
		{name: "file ancestor", wantErr: true, setup: func(f *systemtest.Fake) { f.File("/etc/example", "", 0, 0644) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := systemtest.New()
			if tc.setup != nil {
				tc.setup(f)
			}
			original := f.Nodes[path]
			wantPending := tc.action != ""
			pending, msg, err := r.Inspect(system.NewReadOnly(f))
			if (err != nil) != tc.wantErr || pending != wantPending || len(f.Mutations()) != 0 {
				t.Fatalf("pending=%t message=%q err=%v mutations=%v", pending, msg, err, f.Mutations())
			}
			if wantPending && msg != tc.action+" "+path+" (root:root 0644)." {
				t.Fatal(msg)
			}
			err = r.Apply(context.Background(), f)
			if (err != nil) != tc.wantErr {
				t.Fatal(err)
			}
			n := f.Nodes[path]
			if wantPending {
				if n == original || n == nil || n.Data != r.Content || n.Mode != 0644 || !n.RootOwnedFile() ||
					f.Nodes["/etc/example/app"].Mode != fs.ModeDir|0755 {
					t.Fatalf("file=%+v parent=%+v", n, f.Nodes["/etc/example/app"])
				}
				if pending, msg, err := r.Inspect(f); pending || err != nil {
					t.Fatal(pending, msg, err)
				}
			} else if n != original || len(f.Mutations()) != 0 {
				t.Fatal("unexpected change", f.Mutations())
			}
		})
	}
}

type timedFollowUps struct {
	*systemtest.Fake
	timeouts []time.Duration
}

func (f *timedFollowUps) ExecuteContext(ctx context.Context, argv []string, timeout time.Duration) (system.Result, error) {
	f.timeouts = append(f.timeouts, timeout)
	return f.Fake.ExecuteContext(ctx, argv, timeout)
}

// A published file never runs its follow-ups again, so refuse one that cannot run.
func TestEmptyFollowUpStopsBeforePublication(t *testing.T) {
	for _, bad := range [][]string{nil, {}, {""}} {
		r := RootFile{Path: "/etc/webapp/check", Content: "new", Replace: true, Then: [][]string{{"step-one"}, bad}}
		f := systemtest.New()
		if pending, _, err := r.Inspect(f); pending || err == nil {
			t.Fatal("planned an empty follow-up", err)
		}
		if err := r.Apply(t.Context(), f); err == nil || len(f.Mutations()) != 0 {
			t.Fatal("published before refusing the follow-up", err, f.Mutations())
		}
	}
}

func TestOwnedFileFollowUps(t *testing.T) {
	r := RootFile{Path: "/etc/webapp/check", Content: "new", Mode: 0755, Replace: true,
		Then: [][]string{{"step-one", "with space"}, {"step-two"}, {"step-three"}}}
	for _, fail := range []bool{false, true} {
		f := &timedFollowUps{Fake: systemtest.New()}
		f.File(r.Path, "old", 0, 0644)
		_, msg, _ := r.Inspect(f)
		if msg != `Replace /etc/webapp/check (root:root 0755), then run ["step-one" "with space"], then run ["step-two"], then run ["step-three"].` {
			t.Fatal(msg)
		}
		f.OnExecute = func(a []string) (system.Result, error) {
			if n := f.Nodes[r.Path]; n.Data != r.Content || n.Mode != 0755 {
				t.Fatal(n)
			}
			if fail && a[0] == "step-two" {
				return system.Result{Code: 13}, nil
			}
			return system.Result{}, nil
		}
		err := r.Apply(context.Background(), f)
		want := r.Then
		if fail {
			want = want[:2]
			if err == nil || !strings.Contains(err.Error(), `status 13. Run these remaining vectors as root in order: [["step-two"] ["step-three"]]`) {
				t.Fatal(err)
			}
		} else if err != nil {
			t.Fatal(err)
		}
		calls := f.Mutations()
		if len(calls) != len(want)+1 || calls[0].Method != "WriteFileAtomic" {
			t.Fatal(calls)
		}
		for i, a := range want {
			if calls[i+1].Method != "Execute" || !slices.Equal(a, calls[i+1].Args) || f.timeouts[i] != time.Minute {
				t.Fatal(calls, f.timeouts)
			}
		}
		f.Calls = nil
		if err := r.Apply(context.Background(), f); err != nil || len(f.Mutations()) != 0 {
			t.Fatal(err, f.Mutations())
		}
	}
}

func TestPlainRootFileRemainsCreateOnly(t *testing.T) {
	f := systemtest.New()
	r := RootFile{Path: "/etc/example/app", Content: "wanted"}
	if pending, _, err := r.Inspect(f); pending || err == nil {
		t.Fatal(pending, err)
	}
	n := f.File(r.Path, "operator content", 0, 0755)
	if pending, msg, err := r.Inspect(f); pending || err != nil || !strings.Contains(msg, "left unchanged") {
		t.Fatal(pending, msg, err)
	}
	if err := r.Apply(context.Background(), f); err == nil || f.Nodes[r.Path] != n {
		t.Fatal(err, f.Nodes[r.Path])
	}
}

func TestRootFileInspectionLimit(t *testing.T) {
	f := systemtest.New()
	f.Dir("/etc", 0, 0755)
	r := RootFile{Path: "/etc/test-file", Content: strings.Repeat("x", system.InspectionLimit+1)}
	if pending, _, err := r.Inspect(f); pending || err == nil || !strings.Contains(err.Error(), "desired file exceeds") {
		t.Fatal("planned a file that the next inspection cannot read", pending, err)
	}
	r.Content = r.Content[1:]
	if err := r.Apply(context.Background(), f); err != nil {
		t.Fatal(err)
	}
	if pending, _, err := r.Inspect(f); pending || err != nil {
		t.Fatal(pending, err)
	}
}

func TestOwnedFileInspectionLimit(t *testing.T) {
	f := systemtest.New()
	r := RootFile{Path: "/etc/test-file", Content: strings.Repeat("x", system.InspectionLimit), Replace: true}
	atLimit := r.Content
	r.Content += "x"
	if pending, _, err := r.Inspect(f); pending || err == nil || !strings.Contains(err.Error(), "desired file exceeds") {
		t.Fatal(pending, err)
	}
	if err := r.Apply(context.Background(), f); err == nil || len(f.Mutations()) != 0 {
		t.Fatal(err, f.Mutations())
	}
	old := f.File(r.Path, r.Content, 0, 0644)
	r.Content = atLimit
	if pending, msg, err := r.Inspect(f); !pending || err != nil || !strings.HasPrefix(msg, "Replace ") {
		t.Fatal(pending, msg, err)
	}
	if err := r.Apply(context.Background(), f); err != nil || f.Nodes[r.Path] == old {
		t.Fatal("could not replace oversized existing file", err)
	}
	if pending, msg, err := r.Inspect(f); pending || err != nil {
		t.Fatal(pending, msg, err)
	}
}
