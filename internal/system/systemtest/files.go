package systemtest

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/starbayhq/outpost/internal/system"
)

// Node stores file metadata and the content or link target for a fixture path.
type Node struct {
	// File supplies the entry's type, permissions, ownership and link count.
	system.File
	// Data holds regular file bytes and may contain binary data.
	Data string
	// Target stores the literal target of a symbolic link.
	Target string
}

// Dir sets directory metadata and creates any missing fixture parents.
func (f *Fake) Dir(path string, uid int, mode fs.FileMode) *Node {
	return f.put(path, fs.ModeDir|mode, uid)
}

// File sets a regular file's metadata and bytes, creating missing fixture parents.
func (f *Fake) File(path, data string, uid int, mode fs.FileMode) *Node {
	n := f.put(path, mode, uid)
	n.Data = data
	return n
}

// Link sets a root-owned symlink in the fixture, including at an occupied path.
func (f *Fake) Link(path, target string) {
	f.put(path, fs.ModeSymlink|0777, 0).Target = target
}

// Resolve follows fixture links and returns the resolved path.
func (f *Fake) Resolve(path string) (string, error) {
	if err := f.record("Resolve", path); err != nil {
		return "", err
	}
	return f.resolve(path, true)
}

// Stat reports metadata after following links.
func (f *Fake) Stat(path string) (system.File, error) { return f.info("Stat", path, true) }

// Lstat reports the final entry's own metadata.
func (f *Fake) Lstat(path string) (system.File, error) { return f.info("Lstat", path, false) }

// Readlink returns the literal target of a fixture symlink.
func (f *Fake) Readlink(path string) (string, error) {
	if err := f.record("Readlink", path); err != nil {
		return "", err
	}
	p, err := f.resolve(path, false)
	if err != nil {
		return "", err
	}
	if f.Nodes[p].Mode&fs.ModeSymlink == 0 {
		return "", fs.ErrInvalid
	}
	return f.Nodes[p].Target, nil
}

// ReadFile reads regular file bytes through links and enforces the inspection limit.
func (f *Fake) ReadFile(path string) ([]byte, error) {
	if err := f.record("ReadFile", path); err != nil {
		return nil, err
	}
	p, err := f.resolve(path, true)
	if err != nil {
		return nil, err
	}
	if !f.Nodes[p].Mode.IsRegular() {
		return nil, fs.ErrInvalid
	}
	if len(f.Nodes[p].Data) > system.InspectionLimit {
		return nil, system.ErrInspectionLimit
	}
	return []byte(f.Nodes[p].Data), nil
}

// MkdirAll creates missing root-owned directories after checking the fixture's ancestors.
func (f *Fake) MkdirAll(path string, mode fs.FileMode) error {
	if err := f.record("MkdirAll", path); err != nil {
		return err
	}
	if err := system.CheckWrite(writeFacts{f}, path, true); err != nil {
		return err
	}
	f.makeDirs(path, 0, mode)
	return system.TrustedDirectory(writeFacts{f}, path, false)
}

// WriteFileAtomic creates a file or, when requested, replaces an eligible fixture.
func (f *Fake) WriteFileAtomic(path string, data []byte, mode fs.FileMode, replace bool) error {
	if err := f.record("WriteFileAtomic", path, strconv.FormatBool(replace)); err != nil {
		return err
	}
	if mode&^0755 != 0 {
		return fs.ErrPermission
	}
	if err := system.CheckWrite(writeFacts{f}, path, false); err != nil {
		return err
	}
	if n := f.Nodes[path]; n != nil {
		if !replace {
			return fs.ErrExist
		}
		if !n.RootOwnedFile() {
			return fs.ErrPermission
		}
	} else if replace {
		return fs.ErrNotExist
	}
	f.File(path, string(data), 0, mode)
	return nil
}

// SymlinkAtomic creates a link to an absolute target at an unoccupied path.
func (f *Fake) SymlinkAtomic(path, target string, replace bool) error {
	if err := f.record("SymlinkAtomic", path, target); err != nil {
		return err
	}
	if replace || !filepath.IsAbs(target) {
		return fs.ErrPermission
	}
	if err := system.CheckWrite(writeFacts{f}, path, false); err != nil {
		return err
	}
	if f.Nodes[path] != nil {
		return fs.ErrExist
	}
	f.Link(path, target)
	return nil
}

func (f *Fake) put(path string, mode fs.FileMode, uid int) *Node {
	path = filepath.Clean(path)
	parent := filepath.Dir(path)
	if parent != path && f.Nodes[parent] == nil {
		f.Dir(parent, 0, 0755)
	}
	f.nextInode++
	node := &Node{File: system.File{Mode: mode, UID: uid, GID: uid, Links: 1, Inode: f.nextInode}}
	f.Nodes[path] = node
	return node
}

func (f *Fake) makeDirs(path string, uid int, mode fs.FileMode) {
	for _, dir := range system.PathChain(path) {
		if f.Nodes[dir] == nil {
			f.Dir(dir, uid, mode)
		}
	}
}

func (f *Fake) resolve(path string, follow bool) (string, error) {
	return f.resolveAs(path, follow, nil)
}

func (f *Fake) resolveAs(path string, follow bool, user *system.User) (string, error) {
	current := "/"
	links := 0
	for more := true; more; {
		if user != nil && f.Nodes[current].permissions(*user)&1 == 0 {
			return "", fs.ErrPermission
		}
		var part string
		part, path, more = strings.Cut(path, "/")
		switch part {
		case "", ".":
			continue
		case "..":
			current = filepath.Dir(current)
			continue
		}
		// The prefix is already clean and part is a single ordinary name.
		current = strings.TrimSuffix(current, "/") + "/" + part
		n := f.Nodes[current]
		if n == nil {
			return "", fs.ErrNotExist
		}
		if n.Mode&fs.ModeSymlink != 0 && (follow || more) {
			links++
			if links > 40 {
				return "", errors.New("symlink loop")
			}
			if filepath.IsAbs(n.Target) {
				current = "/"
			} else {
				current = filepath.Dir(current)
			}
			target := n.Target
			if more {
				target += "/" + path
			}
			path, more = target, true
		} else if more && !n.Mode.IsDir() {
			return "", errors.New("expected directory")
		}
	}
	return current, nil
}

func (f *Fake) info(method, path string, follow bool) (system.File, error) {
	if err := f.record(method, path); err != nil {
		return system.File{}, err
	}
	return f.nodeInfo(path, follow)
}

func (f *Fake) nodeInfo(path string, follow bool) (system.File, error) {
	p, err := f.resolve(path, follow)
	if err != nil {
		return system.File{}, err
	}
	return f.Nodes[p].File, nil
}

// Internal write checks must not appear as separate resource inspections.
type writeFacts struct{ *Fake }

func (f writeFacts) Euid() int                              { return f.UID }
func (f writeFacts) Lstat(path string) (system.File, error) { return f.nodeInfo(path, false) }
