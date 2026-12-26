package components

import (
	_ "embed"

	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/resources"
)

const miseConfig = "[tools]\nnode = \"26.15.0\"\n"

//go:embed codex.md
var codexInstructions string

func workbench(cfg config.Config) resources.Component {
	c := resources.Component{Name: "workbench"}
	for _, tool := range workbenchTools {
		if tool.Name != "codex" || cfg.Codex {
			c.Resources = append(c.Resources, pinnedTool{tool})
		}
	}
	c.Resources = append(c.Resources,
		homeItem{developer: cfg.Developer, path: "projects", kind: homeDirectory},
		homeItem{developer: cfg.Developer, path: ".local/bin", kind: homeDirectory},
		homeItem{developer: cfg.Developer, path: ".config", kind: homeDirectory},
		homeItem{cfg.Developer, ".config/mise/config.toml", homeFile, miseConfig, " with Node 26.15.0"},
		homeItem{cfg.Developer, ".config/nvim", homeStarter, "", " with the LazyVim starter"},
	)
	if cfg.Codex {
		c.Resources = append(c.Resources,
			homeItem{cfg.Developer, ".codex/AGENTS.md", homeFile, codexInstructions, ""})
	}
	if cfg.PathBlock {
		c.Resources = append(c.Resources,
			homeItem{developer: cfg.Developer, path: ".bashrc", kind: homePATH})
	}
	return c
}
