package system

import (
	"errors"
	"io/fs"
	"path/filepath"
)

// LoginShell reports whether the account names an executable login shell.
// The false, nologin and true programs mark accounts without an interactive shell.
func LoginShell(s Facts, u User) (bool, error) {
	switch filepath.Base(u.Shell) {
	case "false", "nologin", "true":
		return false, nil
	}
	if !filepath.IsAbs(u.Shell) {
		return false, nil
	}
	info, err := s.Stat(u.Shell)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return info.Mode.IsRegular() && info.Mode.Perm()&0111 != 0, err
}
