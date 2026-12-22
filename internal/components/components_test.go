package components_test

import (
	"slices"
	"testing"

	"github.com/starbayhq/outpost/internal/components"
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/paths"
	"github.com/starbayhq/outpost/internal/resources"
)

func TestBuiltInOrderAndIDs(t *testing.T) {
	cs := components.All(config.Config{Developer: "dev"})
	var names []string
	seen := map[string]bool{}
	for _, c := range cs {
		names = append(names, c.Name)
		for _, r := range c.Resources {
			if seen[r.ID()] || r.ID() == "" {
				t.Fatal("duplicate or empty resource ID", r.ID())
			}
			seen[r.ID()] = true
		}
	}
	if !slices.Equal(names, []string{"account", "core", "workbench", "baseline", "docker"}) {
		t.Fatal("unexpected component order", names)
	}
	if len(cs[3].Resources) != 0 || len(cs[4].Resources) != 0 || cs[4].Execute != nil {
		t.Fatal("switches that are off must add no resources and no commands")
	}
	if len(cs[0].Resources) != 1 {
		t.Fatal("developer account and initial keys must converge in one resource")
	}
	if _, ok := cs[0].Resources[0].(*resources.Account); !ok {
		t.Fatal("expected developer account resource")
	}
	p := cs[1].Resources[0].(resources.Packages)
	if !slices.Equal(p.Names, []string{"git", "curl", "ca-certificates", "jq", "unzip", "ripgrep", "fd-find", "fzf", "neovim", "gcc", "g++", "make"}) {
		t.Fatal("unexpected core packages", p.Names)
	}
	if l := cs[1].Resources[1].(resources.Symlink); l.Path != paths.FDLink || l.Target != paths.FDFind {
		t.Fatal("unexpected fd link", l)
	}
}
