# Run coding agents on a VPS

Starbay Outpost has a [ready-to-build command](../cmd/agent-outpost/main.go) for one developer and their agents on a fresh Ubuntu Server 26.04 machine. Choose it when you need long builds, private web previews or a desktop you can take over. The [stock command](../README.md) keeps these extensions out. If you already maintain a machine build, select [the resources](extensions.md) there and keep its identity checks.

An owner can ask an agent to check a preview, run a test suite and come back with the result. The agent verifies the installed build, checks available capacity and chooses an unused port. It runs the work as the developer and reports the checkout, outcome and anything left running. Ask separately before changing the machine or interrupting someone else’s work.

## Build and review

From a reviewed checkout on a computer with Go 1.27 or newer, run the simulated lifecycle and build the Linux executable.

```sh
go test -mod=readonly -count=1 ./cmd/agent-outpost
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -buildvcs=false \
    -ldflags='-buildid= -s -w' -o ./starbay-outpost ./cmd/agent-outpost
shasum -a 256 ./starbay-outpost
```

Record the revision and digest. This is a custom build with the usual `starbay-outpost` command name. It has no machine claim. Use one build per server.

| Extra component | What an approved apply adds |
| --- | --- |
| `user-manager` | A persistent systemd user manager for the developer. Jobs can continue after logout |
| `agents` | Five developer commands and the Ubuntu packages for WebKitGTK, fonts, virtual displays and desktop control. No running desktop by default |
| `t3code` on amd64 | The pinned T3 Code launcher and [user service](extensions.md#t3-code-user-service) on `127.0.0.1:3773`, plus `iproute2`. Updates are explicit |

For experimental ARM64, set `GOARCH=arm64`. Pass `--allow-experimental-platform` to the installer and platform-gated commands. Expect only `user-manager` and `agents`. The pinned T3 Code installer requires Linux x86-64.

1. Review the [coding box configuration](../examples/personal/coding-box.toml). It creates `dev` if absent, opts into the Bash PATH block and installs Codex. It leaves SSH policy, firewall, tuning, Tailscale and Docker off. Check the source of the new account’s SSH keys and the [Rex license and CPU requirement](../README.md) before approving changes. The general `init` starter selects additional settings.
2. With installation approval, follow [custom installation](build-on-outpost.md#install-a-custom-binary) with the name `starbay-outpost` and the digest you recorded. Verify the destination and `/usr/local/bin/starbay-outpost version --json` against the table. Stop on a mismatch.
3. With approval to prepare the configuration, put the reviewed TOML at `/etc/outpost/config.toml` as root:root `0644` on a trusted path. Preserve any existing file. Review `starbay-outpost plan --exit-code` as root. Exit 10 means work is pending. Check account access, package size, scripts, service startup and all existing files.
4. Apply only with separate approval for the plan. Keep the administration session open. Check a [second login](operations.md#verify-developer-ssh-access), then repeat `plan --exit-code` and `status --exit-code`. If a step fails, check what already changed before reviewing a new plan. Keep the editor on loopback and connect through a verified private route. The owner handles pairing and account sign-ins.

## Work as the developer

Check the installed `version --json` against the table, then run `/usr/local/bin/starbay-outpost status agents --exit-code --json`. Follow the [report checks](../.agents/skills/starbay-outpost/SKILL.md#pick-the-smallest-relevant-check). For example, `agents/file:/usr/local/bin/outpost-job` must be present with no preserved, skipped or waiting flag before using that file. Use the verified absolute path if the shell could resolve a different command.

From a Git checkout, check the host and preview port, then run a small job with the installed tools. The example checks unstaged changes for whitespace errors and conflict markers. Check project-specific runtimes in this shell before starting a build.

```sh
starbay-outpost doctor --json
outpost-workspace --port 3000
outpost-job start checks --timeout 300 -- git diff --check
```

After reconnecting, use `outpost-job list` and `outpost-job wait checks --timeout 30`. Only exit 0 confirms success. Exit 10 means the wait ended with work still in progress. Wait again on the same job. Inspect `outpost-job log checks` privately. Keep one worktree and one loopback port per concurrent task. A [storage guard](extensions.md#developer-jobs) can stop a job before the deadline. Inspect failures before retrying. Use [Rex](operations.md#reconnect-to-a-coding-session) for interactive work. A reboot ends these sessions.

For a trusted app already running on `http://127.0.0.1:3000/`, use `outpost-browser http://127.0.0.1:3000/` for a [single screenshot](extensions.md#headless-browser-checks). When someone needs to interact with the same window, [open a temporary desktop](../extensions/browser/desktop.md) and pause agent input during handoff. The shared developer account is one trust boundary.

Use [workspace diagnostics](../extensions/workspace/README.md) to identify a listener or review an abandoned checkout. Never treat a quiet worktree as permission to delete it. Before rebuilding the server, [save and restore a checkpoint](../extensions/workspace/checkpoint.md) for unfinished Git work. Keep an independent copy off the machine and test it before relying on it.
