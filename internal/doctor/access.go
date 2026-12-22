package doctor

import (
	"errors"
	"io/fs"
	"strings"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/resources"
	"github.com/starbayhq/outpost/internal/system"
)

const developerAccount = "Developer account"

func access(s system.Facts, cfg config.Config) (Finding, Finding) {
	noSudo := Finding{"Developer sudo", skip, "Requires an existing developer account."}
	if cfg.Developer == "" {
		return Finding{developerAccount, skip, "Requires a valid developer configuration."}, noSudo
	}
	u, err := s.LookupUser(cfg.Developer)
	if errors.Is(err, fs.ErrNotExist) {
		if cfg.CreateDeveloper {
			if err := (resources.Account{Config: cfg}).CheckNewHome(s); err != nil {
				return Finding{developerAccount, fail, "Cannot create the account (" + err.Error() + ")."}, noSudo
			}
			return Finding{developerAccount, pass, "Account is absent. Apply can create it."}, noSudo
		}
		return Finding{developerAccount, fail,
			"Account is absent. Select an existing account or enable machine.create_developer."}, noSudo
	}
	if err != nil {
		return Finding{developerAccount, unknown,
			"Cannot inspect the configured account. Check the account database."}, noSudo
	}
	if u.UID < 1000 || u.Name != cfg.Developer {
		return Finding{
			developerAccount, fail, "Select a regular developer account with UID 1000 or higher.",
		}, noSudo
	}

	sudo := sudoAccess(s, u.Name)
	return developerLogin(s, u), sudo
}

func developerLogin(s system.Facts, u system.User) Finding {
	login, err := system.LoginShell(s, u)
	if err != nil {
		return Finding{developerAccount, unknown, "Cannot inspect the developer shell."}
	}
	if !login {
		return Finding{developerAccount, fail,
			"Developer shell is not suitable for login. Review the account's shell."}
	}
	if !system.ValidTarget(u.Home) {
		return Finding{developerAccount, fail, "Review the developer's configured home directory."}
	}
	home := s.DevQuery(u, "test", "-d", u.Home, "-a", "-O", u.Home, "-a", "-x", u.Home, "-a", "-w", u.Home)
	switch home.Code {
	case 0:
		return Finding{
			developerAccount, pass, "Developer has a login shell and owns a writable, accessible home directory.",
		}
	case 1:
		return Finding{developerAccount, fail,
			"Review the developer's home directory, ownership and permissions."}
	default:
		return Finding{developerAccount, unknown,
			"Cannot inspect the home as the developer. Rerun doctor as root or as the " +
				"configured developer."}
	}
}

func sudoAccess(s system.Facts, name string) Finding {
	const title = "Developer sudo"
	if s.Euid() != 0 {
		return Finding{title, unknown, "Run doctor as root to check effective developer sudo policy."}
	}
	r := s.Query("sudo", "-n", "-l", "-U", name)
	text := strings.TrimSpace(r.Out + "\n" + r.Err)
	denied := strings.HasPrefix(text, "User "+name+" is not allowed to run sudo on ")
	if denied && (r.Code == 0 || r.Code == 1) {
		return Finding{title, pass, "No sudo access reported for the developer."}
	}
	if r.Code == 0 {
		for line := range strings.SplitSeq(r.Out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "(") {
				return Finding{
					title, warn, "Developer has sudo access. Review whether daily development needs it.",
				}
			}
		}
	}
	return Finding{
		title, unknown, "Cannot establish developer sudo policy. Review sudo -l -U " + name + ".",
	}
}

func ssh(s system.Facts, serverAbsent bool) Finding {
	const title = "Root SSH"
	if s.Euid() != 0 {
		return Finding{title, unknown, "Run doctor as root to inspect sshd settings for root."}
	}
	if serverAbsent {
		return Finding{title, skip, "OpenSSH server package is absent."}
	}
	settings := resources.RootSSHSettings(s)
	root, password := settings["permitrootlogin"], settings["passwordauthentication"]
	switch root {
	case "yes", "no", "without-password", "prohibit-password", "forced-commands-only":
	default:
		return Finding{title, unknown, "Cannot determine PermitRootLogin. Check sshd configuration."}
	}
	message := "PermitRootLogin " + root + "."
	if password == "yes" || password == "no" {
		message += " PasswordAuthentication " + password + "."
	} else {
		message += " PasswordAuthentication is unknown."
	}
	if root == "yes" || password == "yes" {
		return Finding{
			title, warn, message + " Verify a key-based developer login before reviewing SSH access.",
		}
	}
	if password != "no" {
		return Finding{title, unknown, message + " Check sshd configuration."}
	}
	return Finding{title, pass, message}
}
