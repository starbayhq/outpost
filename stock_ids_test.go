package outpost_test

import (
	"slices"
	"testing"

	"github.com/starbayhq/outpost"
	"github.com/starbayhq/outpost/internal/components"
)

func TestStockResourceIDs(t *testing.T) {
	var got []string
	for _, c := range components.All(outpost.Config{Developer: "dev", Codex: true, PathBlock: true, Tailscale: true, DockerRootless: true, SSH: true, Firewall: true, Tuning: true}) {
		for _, r := range c.Resources {
			got = append(got, r.ID())
		}
	}
	want := []string{
		"account/user-account:dev", "core/apt-packages:tools", "core/symlink:/usr/local/bin/fd",
		"workbench/tool:mise", "workbench/tool:tree-sitter", "workbench/tool:gh",
		"workbench/tool:herdr-core", "workbench/tool:codex",
		"workbench/home:projects", "workbench/home:.local/bin", "workbench/home:.config",
		"workbench/home:.config/mise/config.toml", "workbench/home:.config/nvim",
		"workbench/home:.codex/AGENTS.md", "workbench/home:.bashrc",
		"baseline/ssh", "baseline/apt-packages:ufw", "baseline/firewall", "baseline/swap", "baseline/sysctl",
		"baseline/tailscale-source", "baseline/tailscale-updates", "baseline/apt-packages:tailscale",
		"docker/mask:docker.service", "docker/mask:docker.socket", "docker/mask:containerd.service",
		"docker/modules", "docker/apt-source", "docker/apt-packages", "docker/linger:dev",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("stock IDs = %q, want %q", got, want)
	}
}
