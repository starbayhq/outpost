//go:build linux

package system

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"syscall"
	"testing"
	"testing/iotest"
	"time"
)

func TestExecutableSHA256(t *testing.T) {
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256(data)
	if got, err := (realSystem{}).ExecutableSHA256(); err != nil || !bytes.Equal(got, want[:]) {
		t.Fatalf("image digest %x, error %v", got, err)
	}
}

func TestRootScriptChildEnvironment(t *testing.T) {
	t.Setenv("OUTPOST_DEVELOPER", "caller")
	ctx := context.WithValue(t.Context(), rootScriptDeveloperKey{}, "dev")
	argv := []string{"/usr/bin/printenv", "OUTPOST_DEVELOPER"}
	var out bytes.Buffer
	action := run(ctx, argv, time.Second, nil, scriptForeground, &Streams{Out: &out})
	if action.Code != 0 || out.String() != "dev\n" {
		t.Fatalf("script exit %d, developer %q", action.Code, out.String())
	}
	probe := run(ctx, argv, time.Second, nil, scriptForeground, nil)
	if probe.Code != 0 {
		t.Fatal("missing variable in silent probe", probe)
	}
	// Even the same context cannot add the name to an ordinary command.
	ordinary := run(ctx, argv, time.Second, nil, captureOutput, nil)
	if ordinary.Code != 1 || ordinary.Out != "" {
		t.Fatalf("ordinary exit %d, developer %q", ordinary.Code, ordinary.Out)
	}
}

func TestNewResetsUmask(t *testing.T) {
	previous := syscall.Umask(0077)
	defer syscall.Umask(previous)
	New()
	if got := syscall.Umask(0022); got != 0022 {
		t.Fatalf("umask = %#o, want 0022", got)
	}
}

func TestCommandBoundaries(t *testing.T) {
	if queryTimeout <= 0 || queryTimeout > time.Minute {
		t.Fatal("unbounded query timeout")
	}
	for _, timeout := range []time.Duration{0, -1} {
		if r := run(context.Background(), []string{"must-never-start"}, timeout, nil, captureOutput, nil); r.Code != -1 {
			t.Fatal(r)
		}
	}
	if r := run(context.Background(), nil, time.Second, nil, captureOutput, nil); r.Code != -1 {
		t.Fatal(r)
	}
	var b limitedBuffer
	data := bytes.Repeat([]byte{'x'}, InspectionLimit)
	n, err := b.ReadFrom(struct{ io.Reader }{bytes.NewReader(data)})
	if err != nil || n != InspectionLimit || b.truncated || b.buf.Len() != InspectionLimit {
		t.Fatal(n, err)
	}
	n, err = b.ReadFrom(struct{ io.Reader }{io.MultiReader(bytes.NewReader(data), iotest.ErrReader(fs.ErrClosed))})
	if !errors.Is(err, fs.ErrClosed) || n != InspectionLimit || !b.truncated || b.buf.Len() != InspectionLimit {
		t.Fatal(n, err)
	}
}

func TestReadFileBounds(t *testing.T) {
	s, dir := realSystem{}, t.TempDir()
	if _, err := s.ReadFile(dir); !errors.Is(err, fs.ErrInvalid) {
		t.Fatal("directory", err)
	}
	path := dir + "/file"
	data := bytes.Repeat([]byte{'x'}, InspectionLimit+1)
	for _, size := range []int{0, 17, 4096, InspectionLimit, InspectionLimit + 1} {
		if err := os.WriteFile(path, data[:size], 0600); err != nil {
			t.Fatal(err)
		}
		got, err := s.ReadFile(path)
		if size > InspectionLimit {
			if !errors.Is(err, ErrInspectionLimit) || got != nil {
				t.Fatal(size, len(got), err)
			}
		} else if err != nil || !bytes.Equal(got, data[:size]) {
			t.Fatal(size, len(got), err)
		}
	}
}

func TestRealCommandSurfacesRejectOtherPrivilege(t *testing.T) {
	root := []string{"/usr/bin/true", "root"}
	dev := []string{"/usr/bin/true", "dev"}
	SetCommands(nil, func(a []string) bool { return slices.Equal(a, root) }, func(a []string) bool { return slices.Equal(a, dev) })
	t.Cleanup(func() { SetCommands(nil, nil, nil) })
	s := realSystem{}
	ctx := context.Background()
	for _, a := range [][]string{dev, {"/usr/bin/true", "root-near-miss"}} {
		if _, err := s.ExecuteContext(ctx, a, time.Second); !errors.Is(err, fs.ErrPermission) {
			t.Fatal("unexpected root admission", a, err)
		}
	}
	u := User{Name: "dev", UID: 1000, Home: "/home/dev"}
	for _, a := range [][]string{root, {"/usr/bin/true", "dev-near-miss"}} {
		if _, err := s.DevExecute(ctx, u, a, time.Second); !errors.Is(err, fs.ErrPermission) {
			t.Fatal("unexpected developer admission", a, err)
		}
	}
}
