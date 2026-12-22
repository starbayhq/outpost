//go:build linux

package system

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
)

func TestAcquireLockWithNonzeroEffectiveGID(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires a root Linux test session")
	}
	if os.Getegid() == 0 {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(exe, "-test.run=^TestAcquireLockWithNonzeroEffectiveGID$")
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 0, Gid: 1}}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("root with GID 1: %v\n%s", err, out)
		}
		return
	}

	path := filepath.Join(trustedTestDirectory(t), "lock")
	s := realSystem{}
	held, err := s.AcquireLock(path)
	if err != nil {
		t.Fatalf("root with GID %d could not acquire a new lock: %v", os.Getegid(), err)
	}
	if err := held.Close(); err != nil {
		t.Fatal(err)
	}
	if f, err := s.Lstat(path); err != nil || !f.RootOwnedFile() || f.Mode != 0600 {
		t.Fatalf("lock metadata %+v, error %v", f, err)
	}
	if err := os.Chown(path, 0, os.Getegid()); err != nil {
		t.Fatal(err)
	}
	if held, err := s.AcquireLock(path); !errors.Is(err, fs.ErrPermission) {
		if held != nil {
			held.Close()
		}
		t.Fatalf("lock with caller's nonzero group: got %v, want permission denied", err)
	}
}
