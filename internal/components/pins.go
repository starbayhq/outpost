package components

import "github.com/starbayhq/outpost/internal/system"

var workbenchTools = []system.Tool{
	{Name: "mise", Version: "2026.12.6", Format: "raw",
		AMD64: system.Asset{
			URL:       "https://github.com/jdx/mise/releases/download/v2026.12.6/mise-v2026.12.6-linux-x64",
			SHA256:    "78c52668fc94bc7e4b82a902f9a192f80296edd7a04990c4ff4da47d174ccdef",
			Launchers: map[string]string{"mise": "mise"},
		},
		ARM64: system.Asset{
			URL:       "https://github.com/jdx/mise/releases/download/v2026.12.6/mise-v2026.12.6-linux-arm64",
			SHA256:    "1ce80ad2b79f13e322c33ae25ecb221b1951fc25c85d5c52a19d05d5d6772395",
			Launchers: map[string]string{"mise": "mise"},
		}},
	{Name: "tree-sitter", Version: "0.27.2", Format: "gz",
		AMD64: system.Asset{
			URL:       "https://github.com/tree-sitter/tree-sitter/releases/download/v0.27.2/tree-sitter-linux-x64.gz",
			SHA256:    "7ed56d152c52437397b9fcaa43cf341f49933cecc1ca291843f0d347c6e2cb3a",
			Launchers: map[string]string{"tree-sitter": "tree-sitter"},
		},
		ARM64: system.Asset{
			URL:       "https://github.com/tree-sitter/tree-sitter/releases/download/v0.27.2/tree-sitter-linux-arm64.gz",
			SHA256:    "34fcc5c4fa7bdd2058a2a45a03b6eb9a49b03a93b6d52ec750f99b1516d98d33",
			Launchers: map[string]string{"tree-sitter": "tree-sitter"},
		}},
	{Name: "gh", Version: "2.106.1", Format: "tar.gz",
		AMD64: system.Asset{
			URL:       "https://github.com/cli/cli/releases/download/v2.106.1/gh_2.106.1_linux_amd64.tar.gz",
			SHA256:    "1bbab1a7006c882dcfb729ea48dd592958b0a681b38da26692018f941955266d",
			Launchers: map[string]string{"gh": "gh_2.106.1_linux_amd64/bin/gh"},
		},
		ARM64: system.Asset{
			URL:       "https://github.com/cli/cli/releases/download/v2.106.1/gh_2.106.1_linux_arm64.tar.gz",
			SHA256:    "b661012cb007e5bb27ddc95946c1a4280d266f93af0c99cae7623b7480b72024",
			Launchers: map[string]string{"gh": "gh_2.106.1_linux_arm64/bin/gh"},
		}},
	{Name: "rex", Version: "1.0.1", Format: "tar.gz",
		AMD64: system.Asset{
			URL:       "https://blob.superlogical.com/download/rex/stable/fd6318a2a8b1aeb29f554dc25d55aaaa8febbdb0/rex-linux-amd64.tar.gz",
			SHA256:    "5edbd023e837b88cc376b547ac0c8408091930ba61cb941e5b429da1e22a19ac",
			Launchers: map[string]string{"rex": "rex"},
		},
		ARM64: system.Asset{
			URL:       "https://blob.superlogical.com/download/rex/stable/fd6318a2a8b1aeb29f554dc25d55aaaa8febbdb0/rex-linux-arm64.tar.gz",
			SHA256:    "8668f9a895c444e18c6df83094e290cdb920c5ae7cbc92eb4d3e12fc10d05cea",
			Launchers: map[string]string{"rex": "rex"},
		}},
	{Name: "codex", Version: "0.175.0", Format: "tar.gz",
		AMD64: system.Asset{
			URL:       "https://github.com/openai/codex/releases/download/rust-v0.175.0/codex-package-x86_64-unknown-linux-musl.tar.gz",
			SHA256:    "b9ee41b79c26c8317001828fc6dd4ea30b38c8b191ec53ae8d56bf3148672281",
			Launchers: map[string]string{"codex": "bin/codex"},
		},
		ARM64: system.Asset{
			URL:       "https://github.com/openai/codex/releases/download/rust-v0.175.0/codex-package-aarch64-unknown-linux-musl.tar.gz",
			SHA256:    "6eae104bf6fe9db0ab2549bd24153433e3cd85072a8f9a608de4071d49992c98",
			Launchers: map[string]string{"codex": "bin/codex"},
		}},
}
