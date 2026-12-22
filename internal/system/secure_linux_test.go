//go:build linux

package system

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestFlockContentionAndRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	for i := 0; i < 2; i++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		held, err := flock(f)
		if err != nil {
			t.Fatal(err)
		}
		other, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := flock(other); !errors.Is(err, ErrLocked) {
			t.Fatal(err)
		}
		if err := held.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRenameExclusiveKeepsForeignDestination(t *testing.T) {
	p := t.TempDir()
	a, b := filepath.Join(p, "first"), filepath.Join(p, "second")
	for _, file := range []string{a, b} {
		if err := os.WriteFile(file, []byte(file), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := renameExclusive(a, b); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(b); err != nil || string(got) != b {
		t.Fatal(string(got), err)
	}
}

func trustedTestDirectory(t *testing.T) string {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("atomic root-owned publication needs a root Linux test session")
	}
	dir, err := os.MkdirTemp("/root", ".outpost-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

func TestWriteFileAtomicCreateReplaceAndSecretMode(t *testing.T) {
	dir := trustedTestDirectory(t)
	path := filepath.Join(dir, "fixture")
	s := realSystem{}
	first := []byte("first\n")
	if err := s.WriteFileAtomic(path, first, 0755, true); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("replaced a missing file", err)
	}
	if err := s.WriteFileAtomic(path, first, 0755, false); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	info, err := s.Lstat(path)
	if err != nil || info.Mode != 0755 || !info.RootOwnedFile() {
		t.Fatal(info, err)
	}
	if err := s.WriteFileAtomic(path, nil, 0644, false); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	if err := s.WriteFileAtomic(path, nil, 0666, true); !errors.Is(err, fs.ErrPermission) {
		t.Fatal(err)
	}
	value := []byte("opaque fixture\x00\xff\r\n ")
	if err := s.WriteFileAtomic(path, value, 0600, true); err != nil {
		t.Fatal(err)
	}
	info, err = s.Lstat(path)
	if err != nil || info.Mode != 0600 || !info.RootOwnedFile() {
		t.Fatal(info, err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, value) {
		t.Fatal("replacement did not publish exact bytes", err)
	}
	buf := make([]byte, len(first))
	if _, err := old.Read(buf); err != nil || !bytes.Equal(buf, first) {
		t.Fatal("replacement changed the old inode", err)
	}
	if items, err := os.ReadDir(dir); err != nil || len(items) != 1 {
		t.Fatal("unexpected staging files", items, err)
	}
}

func TestWriteFileAtomicRefusesUnsafeReplacement(t *testing.T) {
	dir := trustedTestDirectory(t)
	s := realSystem{}
	target := filepath.Join(dir, "target")
	if err := s.WriteFileAtomic(target, []byte("preserve"), 0600, false); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		setup func(string) error
	}{
		{"symlink", func(p string) error { return os.Symlink(target, p) }},
		{"directory", func(p string) error { return os.Mkdir(p, 0700) }},
		{"hardlink", func(p string) error { return os.Link(target, p) }},
		{"owner", func(p string) error {
			if err := s.WriteFileAtomic(p, nil, 0600, false); err != nil {
				return err
			}
			return os.Chown(p, 1000, 0)
		}},
		{"group", func(p string) error {
			if err := s.WriteFileAtomic(p, nil, 0600, false); err != nil {
				return err
			}
			return os.Chown(p, 0, 1000)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name)
			if err := tc.setup(path); err != nil {
				t.Fatal(err)
			}
			before, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.WriteFileAtomic(path, []byte("new"), 0600, true); !errors.Is(err, fs.ErrPermission) {
				t.Fatal(err)
			}
			if after, err := os.Lstat(path); err != nil || !os.SameFile(before, after) {
				t.Fatal("occupied path changed", err)
			}
		})
	}
	if data, err := os.ReadFile(target); err != nil || string(data) != "preserve" {
		t.Fatal("linked target changed", err)
	}
	if err := s.WriteFileAtomic(filepath.Join(dir, "symlink", "child"), nil, 0600, true); err == nil {
		t.Fatal("accepted a symlink parent")
	}
}

func TestReplaceCheckedRevalidatesBeforeRename(t *testing.T) {
	dir := trustedTestDirectory(t)
	path, stage, other := filepath.Join(dir, "path"), filepath.Join(dir, "stage"), filepath.Join(dir, "other")
	s := realSystem{}
	for _, p := range []string{path, stage, other} {
		if err := s.WriteFileAtomic(p, []byte(filepath.Base(p)), 0600, false); err != nil {
			t.Fatal(err)
		}
	}
	old, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Link(path, link); err != nil {
		t.Fatal(err)
	}
	if err := replaceChecked(stage, path, old); !errors.Is(err, fs.ErrPermission) {
		t.Fatal("accepted a new link to the same inode", err)
	}
	if err := os.Rename(other, path); err != nil {
		t.Fatal(err)
	}
	if err := replaceChecked(stage, path, old); !errors.Is(err, fs.ErrPermission) {
		t.Fatal("accepted a different eligible inode", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "other" {
		t.Fatal("concurrent replacement changed", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := replaceChecked(stage, path, old); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("published over a removed file", err)
	}
}
