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
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/starbayhq/outpost/internal/paths"
)

// New returns the Linux host and sets the process umask to 022.
func New() System {
	syscall.Umask(0022)
	return realSystem{}
}

type realSystem struct {
	host
	queryCtx context.Context
}

// ReadFile follows links and bounds the read on the opened regular file.
func (realSystem) ReadFile(path string) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrInvalid
	}
	// Size is a hint. Leave room for the EOF read and bound growing or virtual files.
	size := min(max(info.Size(), 0), InspectionLimit+1)
	data := bytes.NewBuffer(make([]byte, 0, int(size)+bytes.MinRead))
	_, err = data.ReadFrom(io.LimitReader(f, InspectionLimit+1))
	if data.Len() > InspectionLimit {
		return nil, ErrInspectionLimit
	}
	return data.Bytes(), err
}

func (realSystem) Stat(path string) (File, error)       { return fileInfo(os.Stat(path)) }
func (realSystem) Lstat(path string) (File, error)      { return fileInfo(os.Lstat(path)) }
func (realSystem) Readlink(path string) (string, error) { return os.Readlink(path) }

// Resolve returns the absolute path after evaluating symlinks.
func (realSystem) Resolve(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	return filepath.Abs(resolved)
}

// Executable checks the named file against the running process image.
func (realSystem) Executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	image, imageErr := os.Stat(paths.RunningImage)
	named, namedErr := os.Stat(path)
	if imageErr != nil || namedErr != nil || !os.SameFile(image, named) {
		return "", errors.New("running executable has been replaced")
	}
	return path, nil
}

// Hash the running image, even if the installer has replaced the launcher.
func (realSystem) ExecutableSHA256() ([]byte, error) {
	image, err := os.Open(paths.RunningImage)
	if err != nil {
		return nil, err
	}
	defer image.Close()
	h := sha256.New()
	_, err = io.Copy(h, image)
	return h.Sum(nil), err
}

// DiskUsage returns available bytes from the filesystem containing path.
func (s realSystem) DiskUsage(path string) (uint64, error) {
	free, _, _, err := s.DiskStats(path)
	return free, err
}

func (realSystem) DiskStats(path string) (uint64, int, int, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, 0, err
	}
	percent := func(used, free uint64) int {
		if used+free == 0 {
			return -1
		}
		return int(100 * float64(used) / float64(used+free))
	}
	return st.Bavail * uint64(st.Bsize), percent(st.Blocks-st.Bfree, st.Bavail), percent(st.Files-st.Ffree, st.Ffree), nil
}

func (s realSystem) Users() ([]User, error)               { return s.passwd() }
func (s realSystem) LookupUser(name string) (User, error) { return s.oneUser(name) }
func (s realSystem) LookupUID(uid int) (User, error)      { return s.oneUser(strconv.Itoa(uid)) }

// The static binary uses getent to consult the host's account databases,
// including login shells and NSS accounts that a cgo-free os/user can miss.
func (s realSystem) passwd(key ...string) ([]User, error) {
	argv := append([]string{"getent", "--", "passwd"}, key...)
	result := s.query(argv)
	if result.Code == 2 && len(key) == 1 {
		return nil, fs.ErrNotExist
	}
	if result.Code != 0 {
		return nil, errors.New("account lookup unavailable")
	}
	var users []User
	for line := range strings.SplitSeq(strings.TrimSuffix(result.Out, "\n"), "\n") {
		fields := strings.Split(line, ":")
		if len(fields) != 7 {
			return nil, errors.New("invalid passwd entry")
		}
		uid, e1 := strconv.Atoi(fields[2])
		gid, e2 := strconv.Atoi(fields[3])
		if e1 != nil || e2 != nil || uid < 0 || gid < 0 {
			return nil, errors.New("invalid account identity")
		}
		users = append(users, User{fields[0], uid, gid, fields[5], fields[6]})
	}
	return users, nil
}

func (s realSystem) oneUser(key string) (User, error) {
	users, err := s.passwd(key)
	if err != nil {
		return User{}, err
	}
	if len(users) != 1 {
		return User{}, errors.New("ambiguous account lookup")
	}
	return users[0], nil
}

func terminal(f *os.File) bool {
	var t syscall.Termios
	_, _, errno := syscall.Syscall(
		syscall.SYS_IOCTL, f.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&t)),
	)
	return errno == 0
}

func fileInfo(fi fs.FileInfo, err error) (File, error) {
	if err != nil {
		return File{}, err
	}
	st := fi.Sys().(*syscall.Stat_t)
	return File{Mode: fi.Mode(), UID: int(st.Uid), GID: int(st.Gid), Links: uint64(st.Nlink),
		Inode: st.Ino, ChangedNS: st.Ctim.Nano()}, nil
}
