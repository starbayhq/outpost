package cli

import (
	"errors"
	"io/fs"
	"regexp"

	"github.com/starbayhq/outpost/internal/system"
)

// machine binds one invocation to the compiled name and the first verified system ID.
type machine struct {
	name string
	id   string
}

var systemID = regexp.MustCompile("^[0-9a-f]{32}\n$")

func (m *machine) check(f system.Facts) error {
	if m == nil {
		return nil
	}
	for _, path := range []string{"/", "/etc"} {
		dir, err := f.Lstat(path)
		if err != nil || dir.Mode != fs.ModeDir|0755 || dir.UID != 0 || dir.GID != 0 {
			return errors.New("unsafe machine identity directory: " + path)
		}
	}
	id, err := identityFile(f, "/etc/machine-id")
	if err != nil {
		return err
	}
	if !systemID.MatchString(id) || id == "00000000000000000000000000000000\n" {
		return errors.New("invalid /etc/machine-id")
	}
	claim, err := identityFile(f, "/etc/outpost-machine")
	if err != nil {
		return err
	}
	if claim != m.name+" "+id || m.id != "" && id != m.id {
		return errors.New("machine identity mismatch: verify the target and build")
	}
	m.id = id
	return nil
}

func identityFile(f system.Facts, path string) (string, error) {
	node, err := f.Lstat(path)
	if err != nil || !node.RootOwnedFile() || node.Mode != 0644 && !(path == "/etc/machine-id" && node.Mode == 0444) {
		return "", errors.New("missing or unsafe machine identity file: " + path)
	}
	data, err := f.ReadFile(path)
	if err != nil {
		return "", errors.New("cannot read machine identity file: " + path)
	}
	return string(data), nil
}
