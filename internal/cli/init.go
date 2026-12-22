package cli

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/output"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/platform"
	"github.com/starbayhq/outpost/internal/system"
)

func initConfig(s system.System, o options, w output.Writer) error {
	ro := system.NewReadOnly(s)
	if o.preview {
		text, _, err := starter(ro, o.developer)
		if err != nil {
			return err
		}
		if output.Redact(text) != text {
			return usage("Cannot print the starter configuration without redacting it.")
		}
		return w.Text(text)
	}
	if err := platform.Inspect(ro).RequireMutation(o.experimental); err != nil {
		return err
	}
	const existing = "Configuration already exists. Left it unchanged."
	_, err := s.Lstat(paths.Config)
	if err == nil {
		return w.Text(existing)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return errors.New("cannot inspect the configuration path")
	}
	if s.Euid() != 0 {
		return errors.New("creating the system configuration requires root. " +
			"Use the root administration session or init --print")
	}
	text, create, err := starter(ro, o.developer)
	if err != nil {
		return err
	}
	dir := filepath.Dir(paths.Config)
	if err := system.TrustedDirectory(ro, dir, true); err != nil {
		return err
	}
	if err := s.MkdirAll(dir, 0755); err != nil {
		return errors.New("cannot create the configuration directory. Check its path and permissions")
	}
	err = s.WriteFileAtomic(paths.Config, []byte(text), 0644, false)
	if errors.Is(err, fs.ErrExist) {
		return w.Text(existing)
	}
	if err != nil {
		return errors.New("could not publish the new configuration. Check the destination permissions")
	}
	message := "Created " + paths.Config + ". Review " + paths.Command + " plan for the proposed SSH and " +
		"firewall changes, swap and kernel settings, ~/.bashrc edit, Codex installation " +
		"and rootless Docker installation."
	if create {
		message += " Apply will create the developer account. " +
			"Verify a second developer login before closing the root session."
	}
	return w.Text(message)
}

func starter(s system.Facts, developer string) (string, bool, error) {
	name, err := selectDeveloper(s, developer)
	if err != nil {
		return "", false, err
	}
	if err = config.DeveloperName(name); err != nil {
		return "", false, usage(err.Error())
	}
	create := true
	if s.OS() == "linux" {
		user, err := s.LookupUser(name)
		switch {
		case err == nil:
			if user.UID == 0 {
				return "", false, usage("Choose a regular non-root developer account.")
			}
			create = false
		case !errors.Is(err, fs.ErrNotExist):
			return "", false, errors.New("could not establish whether the developer account exists")
		}
	}
	text, err := config.Starter(name, create)
	return text, create, err
}

func selectDeveloper(s system.Facts, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if s.OS() != "linux" {
		return "dev", nil
	}
	if name, _ := s.Getenv("SUDO_USER"); name != "" && name != "root" {
		return name, nil
	}
	if uid := s.Euid(); uid != 0 {
		u, err := s.LookupUID(uid)
		if err != nil {
			return "", errors.New("cannot identify the invoking account. Pass --developer NAME")
		}
		return u.Name, nil
	}
	users, err := s.Users()
	if err != nil {
		return "", errors.New("cannot enumerate developer accounts. Pass --developer NAME")
	}
	var names []string
	for _, u := range users {
		if u.UID < 1000 || u.UID > 59999 || !filepath.IsAbs(u.Home) {
			continue
		}
		login, err := system.LoginShell(s, u)
		if err != nil {
			return "", errors.New("cannot inspect a login shell. Pass --developer NAME")
		}
		if !login {
			continue
		}
		home, err := s.Stat(u.Home)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", errors.New("cannot inspect a home directory. Pass --developer NAME")
		}
		if home.Mode.IsDir() {
			names = append(names, u.Name)
		}
	}
	if len(names) == 1 {
		return names[0], nil
	}
	return "dev", nil
}
