// Package usermanager keeps the developer's systemd user manager running between logins.
package usermanager

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/starbayhq/outpost"
)

//go:embed scripts/enable
var enableTemplate string

//go:embed scripts/enable.check
var checkTemplate string

var (
	enable = outpost.WithGNUCoreutils(enableTemplate)
	check  = outpost.WithGNUCoreutils(checkTemplate)
)

//go:embed scripts/memory.py
var memory string

//go:embed scripts/outpost-job
var jobs string

// Jobs installs a command developers can use to run jobs under their user manager.
func Jobs() outpost.Resource {
	return outpost.AgentHelper("/usr/local/bin/outpost-job", jobs, "json", "check", "memory-mib", "expect-id", "stop-expect-id")
}

// MemoryLimits follows setup of the developer's user manager. The limits are
// in MiB. A zero maximum leaves the hard limit alone.
func MemoryLimits(cfg outpost.Config, high, max uint32) outpost.Resource {
	if high == 0 || max != 0 && max <= high {
		return outpost.Script{} // Reject the declaration during catalog validation.
	}
	summary := fmt.Sprintf("Set MemoryHigh=%dM", high)
	if max != 0 {
		summary += fmt.Sprintf(" and MemoryMax=%dM", max)
	}
	args := fmt.Sprintf("(%d, %d)\n", high, max)
	return withLocalDeveloper(cfg, outpost.Script{
		Name: "memory", Kind: "setup", As: "root", Timeout: time.Minute,
		Summary: summary + " on the developer's user slice now and at boot",
		Body:    memory + "apply" + args, Check: memory + "check" + args,
	})
}

// Component enables linger and starts the local developer's user manager.
func Component(cfg outpost.Config) outpost.Component {
	return outpost.Component{
		Name:      "user-manager",
		Requires:  []string{"account"},
		Resources: []outpost.Resource{Enable(cfg, "enable")},
	}
}

// Enable returns the linger and user manager setup under a caller's script name.
func Enable(cfg outpost.Config, name string) outpost.Resource {
	return withLocalDeveloper(cfg, outpost.Script{
		Name: name, Kind: "setup", As: "root", Timeout: time.Minute,
		Summary: "Enable linger and start the developer's systemd user manager",
		Body:    enable, Check: check,
	})
}

func withLocalDeveloper(cfg outpost.Config, setup outpost.Script) outpost.Resource {
	return outpost.Unless(setup, func(f outpost.Facts) (string, error) {
		return "", inspect(f, cfg)
	})
}

func inspect(f outpost.Facts, cfg outpost.Config) error {
	// A failed test -f alone cannot distinguish absence from a bad marker.
	marker, err := f.Lstat("/var/lib/systemd/linger/" + cfg.Developer)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("cannot inspect linger marker: %w", err)
	}
	if err == nil && !marker.Mode.IsRegular() {
		return errors.New("linger marker must be a regular file")
	}

	// The probe reads the local file. Outpost looks up the name through NSS
	// and logind resolves the numeric UID back to a name.
	data, err := f.ReadFile("/etc/passwd")
	if err != nil {
		return fmt.Errorf("cannot read local accounts: %w", err)
	}
	var local []string
	for line := range strings.Lines(string(data)) {
		if strings.HasPrefix(line, cfg.Developer+":") {
			if local != nil {
				return errors.New("ambiguous local developer account")
			}
			local = strings.Split(line, ":")
		}
	}
	user, err := f.LookupUser(cfg.Developer)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && cfg.CreateDeveloper && local == nil {
			return nil
		}
		return fmt.Errorf("cannot resolve developer account: %w", err)
	}
	if user.Name != cfg.Developer || user.UID < 1000 || user.UID == 65535 || user.UID >= 4294967295 ||
		len(local) != 7 || local[2] != strconv.Itoa(user.UID) {
		return errors.New("user manager requires a local developer with a matching, valid UID")
	}
	owner, err := f.LookupUID(user.UID)
	if err != nil || owner.Name != user.Name || owner.UID != user.UID {
		return errors.New("developer UID does not resolve back to the configured account")
	}
	return nil
}
