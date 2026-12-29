// Package workspace adds developer commands for inspecting and recovering Git worktrees.
package workspace

import (
	_ "embed"

	"github.com/starbayhq/outpost"
)

//go:embed scripts/outpost-workspace
var report string

//go:embed scripts/outpost-checkpoint
var checkpoint string

// Report installs read-only diagnostics for listeners, processes and worktrees.
func Report() outpost.Resource {
	return outpost.AgentHelper("/usr/local/bin/outpost-workspace", report, "json", "port", "handoff")
}

// Checkpoint installs the Git bundle save and restore command.
func Checkpoint() outpost.Resource {
	return outpost.AgentHelper("/usr/local/bin/outpost-checkpoint", checkpoint, "save", "restore")
}
