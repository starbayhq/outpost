// Package config reads the desired state from a strict, versioned TOML file.
// Optional settings are off when omitted. Starter renders the defaults proposed by init.
package config

import (
	"errors"
	"fmt"
	"regexp"

	"github.com/BurntSushi/toml"
	"github.com/starbayhq/outpost/internal/version"
)

// Config holds the developer account and the optional changes selected by the operator.
type Config struct {
	// Developer names the non-root account used for daily development.
	Developer string
	// CreateDeveloper permits creating Developer when the account is absent.
	CreateDeveloper bool
	// PathBlock permits the workbench PATH block in the developer's .bashrc.
	PathBlock bool
	// Codex selects the Codex CLI and its starter instructions.
	Codex bool
	// Tailscale selects the vendor apt source and package for manual enrollment.
	Tailscale bool
	// DockerRootless prepares Docker for rootless setup by the developer.
	DockerRootless bool
	// SSH selects the sshd settings for key-only logins.
	SSH bool
	// Firewall selects the UFW rules that allow the detected SSH ports.
	Firewall bool
	// Tuning selects the swap and kernel settings.
	Tuning bool
}

// Parse decodes TOML and reports configuration problems together.
// A syntax error identifies the line without echoing its contents.
func Parse(data []byte) (Config, error) {
	var values map[string]any
	if err := toml.Unmarshal(data, &values); err != nil {
		if syntax, ok := errors.AsType[toml.ParseError](err); ok {
			return Config{}, Problems{fmt.Sprintf("config: invalid TOML at line %d.", syntax.Position.Line)}
		}
		return Config{}, Problems{"config: invalid TOML."}
	}
	return Validate(values)
}

// Starter returns the init configuration for developer and the given account creation policy.
func Starter(developer string, create bool) (string, error) {
	if err := DeveloperName(developer); err != nil {
		return "", err
	}
	return fmt.Sprintf(starterTemplate, version.ConfigSchemaVersion, developer, create), nil
}

// DeveloperName checks the account name grammar and rejects the root account.
func DeveloperName(name string) error {
	if name == "root" || !account.MatchString(name) {
		return errors.New("machine.developer: choose a non-root account matching " + account.String() + ".")
	}
	return nil
}

var account = regexp.MustCompile("^[a-z_][a-z0-9_-]{0,31}$")

const starterTemplate = `# Starbay Outpost configuration
schema_version = %d

[machine]
# The non-root account for daily development.
developer = %q
# Allow apply to create this account if it is missing.
create_developer = %t

[shell]
# Allow apply to add the workbench PATH block to the developer's ~/.bashrc.
path_block = true

[agents]
# Install Codex CLI for the developer.
codex = true

[baseline]
# Require key-only SSH logins and turn off X11 forwarding.
ssh = true
# Allow the SSH ports and enable UFW.
firewall = true
# Configure swap and kernel settings.
tuning = true
# Install Tailscale from its signed apt source. Connecting the machine stays manual.
tailscale = false

[docker]
# Install Docker for rootless use by the developer. No root daemon runs.
rootless = true
`
