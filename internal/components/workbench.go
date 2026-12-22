package components

import (
	"github.com/starbayhq/outpost/internal/config"
	"github.com/starbayhq/outpost/internal/resources"
)

const (
	miseConfig        = "[tools]\nnode = \"26.15.0\"\n"
	codexInstructions = "Create a commit, push or tag only when the owner explicitly asks. " +
		"Follow the repository's own commit convention; where it has none, " +
		"use a lowercase type, an optional scope and an imperative subject.\n\n" +
		"For server tasks, prefer the host's Starbay Outpost skill. Use the installed binary for doctor, plan --exit-code, " +
		"status --exit-code and run --help. Changes and named operations require an explicit request and an authorized session.\n"
)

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
