# Workbench pins

Starbay Outpost includes mise, Tree-sitter CLI, GitHub CLI and Rex in the Workbench component. Enable Codex with `agents.codex = true`. Run `starbay-outpost status workbench` to see your launchers and home files. An ordinary apply preserves existing installations. To change a version, [preview an upgrade](operations.md#upgrade-one-workbench-tool).

Before downloading Rex, review [Superlogical’s license](https://www.superlogical.com/terms). Downloading, installing or using Rex indicates acceptance. Its [Linux binary](https://www.superlogical.com/rex/docs/linux/installation) requires SSE4.2 on amd64. It provides the server and CLI. For interactive sessions, [connect with a Rex client](operations.md#reconnect-to-a-coding-session).

These are the [pins compiled into Outpost](../internal/components/pins.go). Each SHA-256 covers the download before decompression.

Rex review on 2026-12-29 confirmed that the [stable release feed](https://blob.superlogical.com/api/releases/rex/stable) still lists 1.0.1. The release commit, Linux archive URLs and SHA-256 values match both pins below.

| Tool and version | Linux | Format | Download | SHA-256 | Launcher |
| --- | --- | --- | --- | --- | --- |
| mise 2026.12.6 | amd64 | raw | [mise-v2026.12.6-linux-x64](https://github.com/jdx/mise/releases/download/v2026.12.6/mise-v2026.12.6-linux-x64) | `78c52668fc94bc7e4b82a902f9a192f80296edd7a04990c4ff4da47d174ccdef` | `/usr/local/bin/mise` |
| mise 2026.12.6 | arm64 | raw | [mise-v2026.12.6-linux-arm64](https://github.com/jdx/mise/releases/download/v2026.12.6/mise-v2026.12.6-linux-arm64) | `1ce80ad2b79f13e322c33ae25ecb221b1951fc25c85d5c52a19d05d5d6772395` | `/usr/local/bin/mise` |
| Tree-sitter CLI 0.27.2 | amd64 | gz | [tree-sitter-linux-x64.gz](https://github.com/tree-sitter/tree-sitter/releases/download/v0.27.2/tree-sitter-linux-x64.gz) | `7ed56d152c52437397b9fcaa43cf341f49933cecc1ca291843f0d347c6e2cb3a` | `/usr/local/bin/tree-sitter` |
| Tree-sitter CLI 0.27.2 | arm64 | gz | [tree-sitter-linux-arm64.gz](https://github.com/tree-sitter/tree-sitter/releases/download/v0.27.2/tree-sitter-linux-arm64.gz) | `34fcc5c4fa7bdd2058a2a45a03b6eb9a49b03a93b6d52ec750f99b1516d98d33` | `/usr/local/bin/tree-sitter` |
| GitHub CLI 2.106.1 | amd64 | tar.gz | [gh_2.106.1_linux_amd64.tar.gz](https://github.com/cli/cli/releases/download/v2.106.1/gh_2.106.1_linux_amd64.tar.gz) | `1bbab1a7006c882dcfb729ea48dd592958b0a681b38da26692018f941955266d` | `/usr/local/bin/gh` |
| GitHub CLI 2.106.1 | arm64 | tar.gz | [gh_2.106.1_linux_arm64.tar.gz](https://github.com/cli/cli/releases/download/v2.106.1/gh_2.106.1_linux_arm64.tar.gz) | `b661012cb007e5bb27ddc95946c1a4280d266f93af0c99cae7623b7480b72024` | `/usr/local/bin/gh` |
| Rex 1.0.1 | amd64 | tar.gz | [rex-linux-amd64.tar.gz](https://blob.superlogical.com/download/rex/stable/fd6318a2a8b1aeb29f554dc25d55aaaa8febbdb0/rex-linux-amd64.tar.gz) | `5edbd023e837b88cc376b547ac0c8408091930ba61cb941e5b429da1e22a19ac` | `/usr/local/bin/rex` |
| Rex 1.0.1 | arm64 | tar.gz | [rex-linux-arm64.tar.gz](https://blob.superlogical.com/download/rex/stable/fd6318a2a8b1aeb29f554dc25d55aaaa8febbdb0/rex-linux-arm64.tar.gz) | `8668f9a895c444e18c6df83094e290cdb920c5ae7cbc92eb4d3e12fc10d05cea` | `/usr/local/bin/rex` |
| Codex 0.175.0 | amd64 | tar.gz | [codex-package-x86_64-unknown-linux-musl.tar.gz](https://github.com/openai/codex/releases/download/rust-v0.175.0/codex-package-x86_64-unknown-linux-musl.tar.gz) | `b9ee41b79c26c8317001828fc6dd4ea30b38c8b191ec53ae8d56bf3148672281` | `/usr/local/bin/codex` |
| Codex 0.175.0 | arm64 | tar.gz | [codex-package-aarch64-unknown-linux-musl.tar.gz](https://github.com/openai/codex/releases/download/rust-v0.175.0/codex-package-aarch64-unknown-linux-musl.tar.gz) | `6eae104bf6fe9db0ab2549bd24153433e3cd85072a8f9a608de4071d49992c98` | `/usr/local/bin/codex` |

Each launcher links to an executable under `/opt/outpost/<name>-<version>/`. The mise, Tree-sitter and Rex executables sit directly inside that directory. GitHub CLI uses `gh_2.106.1_linux_<arch>/bin/gh` and Codex uses `bin/codex`.

## Sources and licences

- mise is MIT. Upstream publishes a checksum list, Minisign and OpenPGP signatures, and Packslip evidence. [Release](https://github.com/jdx/mise/releases/tag/v2026.12.6) · [Licence](https://github.com/jdx/mise/blob/v2026.12.6/LICENSE)
- Tree-sitter CLI is MIT. The gzip digests come from the release asset metadata. [Release](https://github.com/tree-sitter/tree-sitter/releases/tag/v0.27.2) · [Licence](https://github.com/tree-sitter/tree-sitter/blob/v0.27.2/LICENSE)
- GitHub CLI is MIT. The archive digests match the upstream checksum list. GitHub also publishes a release attestation. [Release](https://github.com/cli/cli/releases/tag/v2.106.1) · [Licence](https://github.com/cli/cli/blob/v2.106.1/LICENSE)
- Rex is proprietary. Superlogical’s [stable release feed](https://blob.superlogical.com/api/releases/rex/stable) supplies the release commit, archive URLs and SHA-256 digests. Outpost downloads the archive directly from Superlogical. The Outpost release contains no Rex binary.
- Codex is Apache-2.0 with bundled third-party notices. Outpost checks the digest of the complete archive. Preserve the full package and notices. [Release](https://github.com/openai/codex/releases/tag/rust-v0.175.0) · [Licence](https://github.com/openai/codex/blob/rust-v0.175.0/LICENSE) · [NOTICE](https://github.com/openai/codex/blob/rust-v0.175.0/NOTICE)

## Publication and setup

Outpost [downloads over HTTPS](security.md#downloads) into a root-only directory under `/opt/outpost`. It checks the SHA-256 before unpacking with `gzip -d` or `tar -xzf ARCHIVE --no-same-owner --no-same-permissions` as needed. It then renames the verified tree into `/opt/outpost/<name>-<version>/` and creates the launcher link.

For a managed tool, Outpost checks that the launcher symlink and executable each have a single link and are owned by `root:root`. The executable must be a regular file at `0755`. Plan and status check every directory on the paths to the launcher and executable, including `/usr/local/bin`. Each directory must be root-owned, deny writes by group and others, and grant search permission to users outside the owning group. Outpost preserves foreign launchers and refuses unexpected or partial layouts. If publication left a version directory without its launcher, inspect the directory. Move it aside only after confirming that it’s unused, then review a new plan. Stock apply installs pinned Workbench tools without executing them.

For one managed launcher, plan and status JSON include `installed_version` when the link points directly to the canonical executable path. This is the version in the installed path. Outpost never executes the tool or downloads release metadata for this report. A foreign launcher has `preserved: true` and no managed version.

For a new account, `/` and `/home` must grant search permission to users outside the owning group. An existing developer’s missing or inaccessible home stops inspection. For a new entry, plan checks that the developer can write to its nearest existing parent. Replacing `~/.bashrc` also requires a writable home. Preserved entries need no write access. Apply rechecks before writing.

Outpost creates missing directories at `~/projects`, `~/.local/bin` and `~/.config`. It writes a starter `~/.config/mise/config.toml` for Node `26.15.0` if the file is absent. Run `mise install` as the developer to install the selected runtime. With Codex enabled, Outpost creates a missing `~/.codex/AGENTS.md` with [instructions for shared worktrees, long jobs, resource checks and server changes](../internal/components/codex.md). Every Codex build uses the same instructions. They tell agents to check that optional commands are available before using them. Apply preserves an existing file. To adopt revisions, compare the two files as the developer and review any merge separately.

Outpost copies the [Apache-2.0 LazyVim starter](../THIRD-PARTY-NOTICES.md) only if `~/.config/nvim` is absent. Tests compare the embedded files with their pinned Git blob IDs. The [first editor launch](operations.md#first-login-as-the-developer) downloads plugins as the developer. Verify the setup in that login.

### Use the operator skill

The [operator skill](../.agents/skills/starbay-outpost/SKILL.md) lives in the checkout. Invoke it with `$starbay-outpost` in Codex or `/starbay-outpost` in Claude Code. To use it from other projects, run the following as the developer from the root of a trusted checkout on Ubuntu. Choose the line pair for each agent you use. The links follow local edits and branch changes. Existing destinations are preserved.

```sh
mkdir -p ~/.agents/skills
ln -sT "$PWD/.agents/skills/starbay-outpost" ~/.agents/skills/starbay-outpost
mkdir -p ~/.claude/skills
ln -sT "$PWD/.agents/skills/starbay-outpost" ~/.claude/skills/starbay-outpost
```

Open a fresh session in another project. Ask the agent to check for a Codex update without installing it. Expect a preview using `upgrade codex --latest`. If the machine runs a custom build, use its server instructions and installed binary.

## Bash PATH block

With `shell.path_block = true`, a block between `# >>> outpost PATH >>>` and `# <<< outpost PATH <<<` prepends the developer’s mise shims and `~/.local/bin`. Apply then gives manual next steps for the first editor launch, `codex login` when enabled, and `git config --global --edit`. Claude Code is outside the installer. [Claude Code vendor setup](https://code.claude.com/docs/en/setup)

Each part is added only when absent from `PATH`. Apply creates a missing `~/.bashrc` with the block alone. For an existing developer account, the plan for a missing file also covers prepending the block if a suitable file appears by recheck. Before publishing the edit with mode `0600`, Outpost checks that the file still contains the bytes it read. The plan shows the block for manual setup and leaves the file alone when the login shell is not Bash, or `~/.bashrc` is a link, not a regular file, not the developer’s, has stray markers, or would exceed 8 MiB with the block.

After ruling out a symbolic link, plan and status use one developer command to check whether `~/.bashrc` is a readable, nonempty regular file owned by the developer. If the test returns false without output, Outpost checks each case separately so an empty file can still receive the block. Apply always runs the individual checks.

## Bump a pin

1. Download both new assets. Compute their SHA-256 and compare it with the upstream checksums or signatures. Record the source under Sources and licences.
2. Edit the version, URLs, digests and launcher paths in `workbenchTools`, and the table above. Run `go test ./...` and the integration `fresh` group on both targets.

Outpost keeps an installed release when its launcher points to the expected executable for that tool and architecture. This includes earlier and newer releases. A launcher into another managed tool or a different architecture’s archive member stops inspection. Preview the target with `upgrade TOOL` for the compiled pin or `upgrade TOOL --latest` for the latest stable release. With approval, add `--yes` as root. A new `--latest` call resolves the release again. Both upgrade modes leave the old installation in place. Seeded files such as the Node version in `~/.config/mise/config.toml` are never rewritten. [Upgrade one tool](operations.md#upgrade-one-workbench-tool)
