// Package system provides Outpost's boundary for inspecting and changing the host.
// Facts supplies observations to inspections. System adds privileged operations
// for apply and named commands.
package system

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"time"
)

// Facts supplies file, account and command observations to inspections.
type Facts interface {
	// OS returns the operating system name used by Go.
	OS() string
	// ReadFile follows links and reads a regular file up to InspectionLimit bytes.
	ReadFile(path string) ([]byte, error)
	// Stat follows the final symlink when reading metadata.
	Stat(path string) (File, error)
	// Lstat reads metadata for the final entry itself.
	Lstat(path string) (File, error)
	// Readlink returns the target stored in a symbolic link.
	Readlink(path string) (string, error)
	// Resolve follows links and returns an absolute path.
	Resolve(path string) (string, error)
	// Executable returns the path to the running binary. Linux verifies its inode.
	Executable() (string, error)

	// LookupUser looks up an account by login name.
	LookupUser(name string) (User, error)
	// LookupUID looks up an account by numeric user ID.
	LookupUID(uid int) (User, error)
	// Users lists accounts visible through the host's account database.
	Users() ([]User, error)
	// Euid returns the effective user ID of the caller.
	Euid() int

	// DiskUsage returns the available bytes on the filesystem containing path.
	DiskUsage(path string) (uint64, error)
	// Getenv returns a variable's value and whether it is set.
	Getenv(key string) (string, bool)
	// IsTerminal reports whether w refers to a terminal.
	IsTerminal(w io.Writer) bool
	// Now returns the host's current time.
	Now() time.Time

	// Query runs an admitted inspection command with its literal arguments.
	Query(argv ...string) Result
	// DevQuery inspects a path in the developer's home as that account.
	DevQuery(developer User, argv ...string) Result
}

// System adds changes to the host, its files and the developer's home.
type System interface {
	Facts

	// ExecuteContext runs an admitted root command for up to timeout. After that, or once ctx
	// ends, apt-get install, ufw and useradd still finish and the call waits for them.
	// Its result carries the command status and output. A failure also returns an error.
	ExecuteContext(ctx context.Context, argv []string, timeout time.Duration) (Result, error)
	// AcquireLock takes a nonblocking exclusive lock. Close the handle to release it.
	AcquireLock(path string) (io.Closer, error)
	// NewLog creates a root-owned 0640 log exclusively.
	NewLog(path string) (io.WriteCloser, error)
	// WriteFileAtomic publishes data at path. Replacement requires a root-owned,
	// single-link regular file and returns fs.ErrNotExist if path is missing.
	// Creation returns fs.ErrExist if another entry takes its place.
	WriteFileAtomic(path string, data []byte, mode fs.FileMode, replace bool) error
	// SymlinkAtomic creates a symlink at path pointing to target. Linux requires
	// an absolute target and replace set to false.
	SymlinkAtomic(path, target string, replace bool) error
	// MkdirAll creates missing directories below trusted parents with the requested mode.
	MkdirAll(path string, mode fs.FileMode) error
	// CreateAuthorizedKeys seeds the new developer's .ssh directory with the supplied keys.
	CreateAuthorizedKeys(ctx context.Context, developer User, data []byte) error
	// DevRun runs a fixed home operation as the developer. Only dd accepts stdin.
	DevRun(ctx context.Context, developer User, stdin []byte, argv ...string) error
	// DevExecute runs a declared command as the developer. Command failures return
	// both the command result and an error.
	DevExecute(ctx context.Context, developer User, argv []string, timeout time.Duration) (Result, error)
	// InstallTool verifies and publishes the host architecture's pinned asset and launchers.
	InstallTool(ctx context.Context, tool Tool) error
}

// File describes the metadata used to inspect ownership, type and permissions.
type File struct {
	// Mode holds the file type and permission bits.
	Mode fs.FileMode
	// UID and GID identify the owner and group.
	UID, GID int
	// Links counts the hard links to the inode.
	Links uint64
	// Inode and ChangedNS distinguish atomic publications with identical content.
	Inode     uint64
	ChangedNS int64
}

// RootOwnedFile reports whether f is a regular file owned by UID and GID 0 with one link.
func (f File) RootOwnedFile() bool {
	return f.Mode.IsRegular() && f.UID == 0 && f.GID == 0 && f.Links == 1
}

// User identifies an account as reported by the host's account database.
type User struct {
	// Name is the account's login name.
	Name string
	// UID and GID are the numeric user ID and primary group ID.
	UID, GID int
	// Home and Shell are the account's home directory and login shell.
	Home, Shell string
}

// Result carries the status and output of a command.
type Result struct {
	// Code is the exit status. Some queries use 1 for a negative answer.
	// A boundary refusal uses -1.
	Code int
	// Out holds captured standard output.
	Out string
	// Err holds captured standard error or a boundary diagnostic.
	Err string
}

// Tool pins a release and its architecture-specific downloads.
type Tool struct {
	// Name and Version identify the release directory.
	Name, Version string
	// Format is the payload format (raw, gz or tar.gz).
	Format string
	// AMD64 and ARM64 hold the asset pins for the supported architectures.
	AMD64, ARM64 Asset
}

// Asset describes a pinned download and the files to expose as commands.
type Asset struct {
	// URL is the HTTPS download location. SHA256 is the expected hexadecimal digest.
	URL, SHA256 string
	// Launchers maps each command name to its relative path inside the release.
	Launchers map[string]string
}

var (
	// ErrReadOnly reports that the requested operation is unavailable for inspection.
	ErrReadOnly = errors.New("command refused on a read-only system")
	// ErrLocked reports contention for the apply or operation lock.
	ErrLocked = errors.New("another apply holds the lock")
	// ErrUnsupported reports that the host cannot perform the requested operation.
	ErrUnsupported = errors.New("host inspection requires Linux")
	// ErrInspectionLimit reports a regular file larger than InspectionLimit.
	ErrInspectionLimit = errors.New("file exceeds inspection limit")
)

// InspectionLimit caps file reads and each captured command output stream, in bytes.
const InspectionLimit = 8 << 20

// DiskStats adds space and inode usage for doctor without extending the public Facts interface.
func DiskStats(s Facts, path string) (uint64, int, int, error) {
	if ro, ok := s.(readOnly); ok {
		s = ro.Facts
	}
	if host, ok := s.(interface {
		DiskStats(string) (uint64, int, int, error)
	}); ok {
		return host.DiskStats(path)
	}
	free, err := s.DiskUsage(path)
	return free, -1, -1, err
}

// NewReadOnly exposes only Facts and enforces the query policy before forwarding calls.
func NewReadOnly(s Facts) Facts { return readOnly{Facts: s} }

// ReportFacts shares package and sshd observations and protected home entry checks within one report.
func ReportFacts(s Facts) Facts { return readOnly{Facts: s, observations: new(sync.Map)} }

type readOnly struct {
	observations *sync.Map
	packages     map[string]bool
	// Facts limits the wrapper's method set to observations, even after a type assertion.
	Facts
}

// Query checks the invocation's read policy before forwarding argv.
func (s readOnly) Query(argv ...string) Result {
	if s.observations != nil && (packageQuery(argv) || slices.Equal(argv, RootSSH())) {
		key := strings.Join(argv, "\x00")
		if r, ok := s.observations.Load(key); ok {
			return r.(Result)
		}
		r := s.Facts.Query(argv...)
		s.observations.Store(key, r)
		return r
	}
	if !canQuery(argv) {
		return Result{Code: -1, Err: ErrReadOnly.Error()}
	}
	return s.Facts.Query(argv...)
}

// DevQuery validates the command and home path before forwarding argv.
func (s readOnly) DevQuery(u User, argv ...string) Result {
	if !AllowsDeveloperQuery(u, argv) {
		return Result{Code: -1, Err: ErrReadOnly.Error()}
	}
	return s.Facts.DevQuery(u, argv...)
}
