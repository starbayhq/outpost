//go:build !linux

package system

import (
	"context"
	"io"
	"io/fs"
	"time"
)

// New returns local process facts on platforms without a Linux host implementation.
// Filesystem, account and command operations report ErrUnsupported.
func New() System { return unsupported{} }

type unsupported struct{ host }

func (unsupported) ReadFile(string) ([]byte, error) { return nil, ErrUnsupported }
func (unsupported) Stat(string) (File, error)       { return File{}, ErrUnsupported }
func (unsupported) Lstat(string) (File, error)      { return File{}, ErrUnsupported }
func (unsupported) Readlink(string) (string, error) { return "", ErrUnsupported }
func (unsupported) Resolve(string) (string, error)  { return "", ErrUnsupported }
func (unsupported) Executable() (string, error)     { return "", ErrUnsupported }

func (unsupported) LookupUser(string) (User, error)  { return User{}, ErrUnsupported }
func (unsupported) LookupUID(int) (User, error)      { return User{}, ErrUnsupported }
func (unsupported) Users() ([]User, error)           { return nil, ErrUnsupported }
func (unsupported) DiskUsage(string) (uint64, error) { return 0, ErrUnsupported }

func (unsupported) Query(...string) Result            { return Result{Code: -1, Err: ErrUnsupported.Error()} }
func (s unsupported) DevQuery(User, ...string) Result { return s.Query() }

func (unsupported) ExecuteContext(context.Context, []string, time.Duration) (Result, error) {
	return Result{Code: -1}, ErrUnsupported
}

func (unsupported) AcquireLock(string) (io.Closer, error) { return nil, ErrUnsupported }
func (unsupported) NewLog(string) (io.WriteCloser, error) { return nil, ErrUnsupported }

func (unsupported) WriteFileAtomic(string, []byte, fs.FileMode, bool) error {
	return ErrUnsupported
}

func (unsupported) SymlinkAtomic(string, string, bool) error { return ErrUnsupported }
func (unsupported) MkdirAll(string, fs.FileMode) error       { return ErrUnsupported }

func (unsupported) CreateAuthorizedKeys(context.Context, User, []byte) error {
	return ErrUnsupported
}

func (unsupported) DevRun(context.Context, User, []byte, ...string) error { return ErrUnsupported }

func (unsupported) DevExecute(context.Context, User, []string, time.Duration) (Result, error) {
	return Result{Code: -1}, ErrUnsupported
}

func (unsupported) InstallTool(context.Context, Tool) error { return ErrUnsupported }
