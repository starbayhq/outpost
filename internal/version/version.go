// Package version defines the release and configuration schema identities.
// The CLI, configuration parser and release builder share these values.
package version

// Version identifies the binary release in command output and release archives.
const Version = "0.1.0-dev"

// ConfigSchemaVersion is the schema_version required in a configuration file.
const ConfigSchemaVersion = 1
