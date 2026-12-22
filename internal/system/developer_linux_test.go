//go:build linux

package system

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestHomeArgv(t *testing.T) {
	u := User{Name: "dev", UID: 1000, Home: "/home/dev"}
	query := []string{"stat", "--printf=.", "/home/dev/.bashrc"}
	direct := []string{"/usr/bin/gnustat", "--printf=.", "/home/dev/.bashrc"}
	wrapped := append([]string{"/usr/sbin/runuser", "-u", "dev", "--", "/usr/bin/gnuenv", "-i",
		"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LANG=C.UTF-8", "LC_ALL=C.UTF-8", "HOME=/home/dev", "USER=dev"}, direct...)
	if got := homeArgv(u, query, true); !slices.Equal(got, wrapped) {
		t.Fatalf("from root: got %q, want %q", got, wrapped)
	}
	if got := homeArgv(u, query, false); !slices.Equal(got, direct) {
		t.Fatalf("as developer: got %q, want %q", got, direct)
	}
}

func TestInitialSSHDirectoryReservationLinux(t *testing.T) {
	guest := os.Getenv("OUTPOST_TEST_SSH_GUEST")
	if guest == "" {
		t.Skip("requires the disposable guest runner to set OUTPOST_TEST_SSH_GUEST")
	}
	if os.Geteuid() != 0 || !regexp.MustCompile(`^outpost-it-[a-z0-9][a-z0-9-]*$`).MatchString(guest) {
		t.Fatal("requires root and the name of the disposable guest this run created")
	}
	s := realSystem{}
	const markerPath = "/etc/outpost-it-machine"
	f, err := s.Lstat(markerPath)
	if err != nil || !f.Mode.IsRegular() || f.UID != 0 || f.Mode.Perm()&0022 != 0 {
		t.Fatal("requires a regular root-owned guest marker without group or other write access", err)
	}
	marker, err := s.ReadFile(markerPath)
	if err != nil || string(marker) != guest+"\n" {
		t.Fatal("guest marker must match OUTPOST_TEST_SSH_GUEST", err)
	}
	u, err := s.LookupUser("dev")
	if err != nil || u.UID < 1000 || u.Home != "/home/dev" {
		t.Fatal("requires the disposable dev account in /home/dev", err)
	}
	dir := filepath.Join(u.Home, ".ssh")
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("requires an unused .ssh path in the disposable account", err)
	}
	key := filepath.Join(dir, "authorized_keys")
	const fixture = "inert fixture\n"
	if err := s.CreateAuthorizedKeys(t.Context(), u, []byte(fixture)); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(dir)
	defer os.Remove(key)
	for path, mode := range map[string]fs.FileMode{dir: fs.ModeDir | 0700, key: 0600} {
		f, err := s.Lstat(path)
		if err != nil || f.Mode != mode || f.UID != u.UID || f.GID != u.GID {
			t.Fatalf("%s: metadata %+v, error %v", path, f, err)
		}
	}

	// Leave unrelated content, a distinct mode and a free key path in an occupied directory.
	keep := filepath.Join(dir, "keep")
	if err := os.Rename(key, keep); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(keep)
	if err := os.Chmod(dir, 0750); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	record := func(argv []string) error {
		_, err := fmt.Fprintf(&log, "%q\n", argv)
		return err
	}
	if err := s.CreateAuthorizedKeys(WithCommandLog(t.Context(), record), u, []byte("next")); err == nil {
		t.Fatal("accepted an occupied .ssh directory")
	}
	if !strings.Contains(log.String(), `"/usr/bin/gnumkdir" "-m" "0700" "--" "/home/dev/.ssh"`) ||
		strings.Count(log.String(), "\n") != 1 {
		t.Fatalf("expected only the exclusive directory creation, got %q", log.String())
	}
	if f, err := s.Lstat(dir); err != nil || f.Mode.Perm() != 0750 {
		t.Fatal("changed the existing directory mode", f.Mode, err)
	}
	if data, err := os.ReadFile(keep); err != nil || string(data) != fixture {
		t.Fatal("changed the existing directory contents", err)
	}
	if _, err := os.Lstat(key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("expected the key path to remain absent", err)
	}
}
