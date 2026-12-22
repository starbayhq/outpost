//go:build linux

package system

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// MkdirAll creates missing components and verifies the completed directory chain.
func (s realSystem) MkdirAll(path string, mode fs.FileMode) error {
	if err := CheckWrite(s, path, true); err != nil {
		return err
	}
	for _, dir := range PathChain(path)[1:] {
		if err := mkdirIfAbsent(dir, mode); err != nil {
			return err
		}
	}
	return TrustedDirectory(s, path, false)
}

// WriteFileAtomic stages the bytes beside their destination and publishes the completed file.
func (s realSystem) WriteFileAtomic(path string, data []byte, mode fs.FileMode, replace bool) error {
	if mode&^0755 != 0 {
		return fs.ErrPermission
	}
	if err := CheckWrite(s, path, false); err != nil {
		return err
	}
	var old fs.FileInfo
	if replace {
		var err error
		old, err = os.Lstat(path)
		info, err := fileInfo(old, err)
		if err != nil {
			return err
		}
		if !info.RootOwnedFile() {
			return fs.ErrPermission
		}
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".outpost-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = errors.Join(f.Chown(0, 0), f.Chmod(mode), f.Sync())
	}
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	if replace {
		return replaceChecked(f.Name(), path, old)
	}
	return renameExclusive(f.Name(), path)
}

// SymlinkAtomic creates a link to an absolute target at an unoccupied path.
func (s realSystem) SymlinkAtomic(path, target string, replace bool) error {
	if replace || !filepath.IsAbs(target) {
		return fs.ErrPermission
	}
	if err := CheckWrite(s, path, false); err != nil {
		return err
	}
	return os.Symlink(target, path)
}

// AcquireLock validates the open lock file and takes a nonblocking exclusive flock.
func (s realSystem) AcquireLock(path string) (io.Closer, error) {
	if err := CheckWrite(s, path, false); err != nil {
		return nil, err
	}
	flags := os.O_RDONLY | syscall.O_NOFOLLOW | syscall.O_NONBLOCK | syscall.O_NOCTTY
	f, err := os.OpenFile(path, flags, 0)
	if errors.Is(err, fs.ErrNotExist) {
		if e := s.WriteFileAtomic(path, nil, 0600, false); e != nil && !errors.Is(e, fs.ErrExist) {
			return nil, e
		}
		f, err = os.OpenFile(path, flags, 0)
	}
	if err != nil {
		return nil, err
	}
	info, err := fileInfo(f.Stat())
	if err != nil || info.Mode != 0600 || !info.RootOwnedFile() {
		f.Close()
		return nil, fs.ErrPermission
	}
	return flock(f)
}

// NewLog creates a fresh root:root log with mode 0640.
func (s realSystem) NewLog(path string) (io.WriteCloser, error) {
	if err := CheckWrite(s, path, false); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return nil, err
	}
	if err := errors.Join(f.Chown(0, 0), f.Chmod(0640)); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// An existing entry keeps its mode. Callers check the directory chain separately.
func mkdirIfAbsent(path string, mode fs.FileMode) error {
	if err := os.Mkdir(path, mode); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		return err
	}
	return os.Chmod(path, mode)
}

func replaceChecked(from, path string, old fs.FileInfo) error {
	current, err := os.Lstat(path)
	info, err := fileInfo(current, err)
	if err != nil {
		return err
	}
	if !info.RootOwnedFile() || !os.SameFile(old, current) {
		return fs.ErrPermission
	}
	return os.Rename(from, path)
}

func flock(f *os.File) (io.Closer, error) {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return f, nil
}

// syscall omits renameat2 on the supported targets. Use the Linux UAPI
// syscall numbers with RENAME_NOREPLACE for directories as well as files.
func renameExclusive(from, to string) error {
	nr := map[string]uintptr{"amd64": 316, "arm64": 276}[runtime.GOARCH]
	if nr == 0 {
		return ErrUnsupported
	}
	a, e := syscall.BytePtrFromString(from)
	b, err := syscall.BytePtrFromString(to)
	if err := errors.Join(e, err); err != nil {
		return err
	}
	const atFDCWD = ^uintptr(99)
	_, _, errno := syscall.Syscall6(nr,
		atFDCWD, uintptr(unsafe.Pointer(a)), atFDCWD, uintptr(unsafe.Pointer(b)), 1, 0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}
