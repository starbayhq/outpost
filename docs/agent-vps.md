# Run coding agents on a VPS

Starbay Outpost has a [ready-to-build command](../cmd/agent-outpost/main.go) for one developer and their agents on a fresh Ubuntu Server 26.04 machine. Choose it when you need long builds, private web previews or a desktop you can take over. The [stock command](../README.md) keeps these extensions out. If you already maintain a machine build, select [the resources](extensions.md) there and keep its identity checks.

An owner can ask an agent to check a preview, run a test suite and come back with the result. The agent verifies the installed build, checks available capacity and chooses an unused port. It runs the work as the developer and reports the checkout, outcome and anything left running. Ask separately before changing the machine or interrupting someone else’s work.

## Build and review

Keep machine details and the reviewed configuration in a [private copy](../examples/personal/README.md#agent-vps). Choose `agent-amd64` or, with explicit opt-in, `agent-arm64` in the inventory. The personal `dev` and `server` examples have different tools. The [coding box TOML](../examples/personal/coding-box.toml) selects settings. The compiled command selects the helpers.

From a reviewed Outpost checkout with Go 1.27 or newer, rehearse the sample on both architectures. Read the proposed changes and the root and developer checks after a simulated apply. This uses an in-memory host. The simulation cannot establish package availability, service startup or login access.

```sh
go test -mod=readonly -count=1 -v -run '^TestAgentBuild$' ./cmd/agent-outpost
```

Build just the requested Linux executable. The [private copy instructions](../examples/personal/README.md#agent-vps) do this from the operator workspace. To build directly from the reviewed checkout, use the following for amd64.

```sh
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

1. Review the coding box configuration. It creates `dev` if absent, opts into the Bash PATH block and installs Codex. It leaves SSH policy, firewall, tuning, Tailscale and Docker off. Check the source of the new account’s SSH keys and the [Rex license and CPU requirement](../README.md) before approving changes. The general `init` starter selects additional settings.
2. With installation approval, follow [custom installation](build-on-outpost.md#install-a-custom-binary) with the name `starbay-outpost` and the digest you recorded. Verify the destination and `/usr/local/bin/starbay-outpost version --json` against the table. Stop on a mismatch.
3. With approval to prepare the configuration, put the reviewed TOML at `/etc/outpost/config.toml` as root:root `0644` on a trusted path. Preserve any existing file. As root run `starbay-outpost doctor --json`, then `starbay-outpost plan --exit-code --json`. Check each [report](cli.md#json-reports) against its process exit. Resolve failures before proceeding.
4. Plan exit 10 means work is pending. Review the account, access, packages, scripts, service startup and any existing files. Retain the `plan_id` from the complete, trusted root report. Summarize the changes for the owner. A clean plan needs no apply.
5. After separate approval for the whole plan, run `starbay-outpost apply --yes --expect-plan ID` with that original ID. Stop if the ID is missing or refused. After a failure, inspect what already changed and review a new plan. For a narrower approval, follow the [scope rules](cli.md#apply).
6. Keep the administration session open. Repeat the root plan and run `starbay-outpost status --exit-code --json`. Check waiting, skipped and preserved rows even on exit 0. Verify a [second login](operations.md#verify-developer-ssh-access). Keep the editor on loopback and connect through a verified private route. The owner handles pairing and sign-ins.

## Work as the developer

In the fresh developer login, verify the installed build and check the helper files and host health before opening a project.

```sh
r=/usr/local/bin/starbay-outpost
"$r" version --json
"$r" info --json
"$r" status agents --exit-code --json
"$r" doctor --json
```

Run these separately and follow the [report checks](../.agents/skills/starbay-outpost/SKILL.md#pick-the-smallest-relevant-check). Match the extras to the table. [Info](cli.md#info) reports tools, host pressure and jobs. Look for `jobs_status` of `available` before treating the job list as complete. Use `status` for exact resource details. For example, `agents/file:/usr/local/bin/outpost-job` must be present with no preserved, skipped or waiting flag before using that file. Full developer status can exit 10 because `user-manager/enable` needs root. Cross-check that row against the root report. Use the verified absolute paths for the developer commands below.

From a Git checkout, check the preview port and whether there’s room for another build. Check the installed helpers’ [capabilities](cli.md#info) for `handoff` and `check`, respectively, and `json` on both. If a capability is missing, check the verified helper’s `--help`. Run the following with the intended temporary directory. The example checks a 1 GiB budget.

```sh
/usr/local/bin/outpost-workspace --handoff --port 3000 --json
/usr/local/bin/outpost-job check --memory-mib 1024 --json
```

In the [handoff](../extensions/workspace/README.md#pick-up-another-session), match the listener’s `job_id` and worktree. Compare the Git revision and check local edits before reusing a preview. Review `partial` even on exit 0. The [budget check](extensions.md#check-a-job-budget) returns `fits`, `wait` or `unknown`. It reserves nothing. For a shortage, inspect the reported reason and any affected storage locations. On a small VPS, check whether `/tmp` uses memory before unpacking a large archive. Older helpers offer `outpost-workspace --port 3000` and [`outpost-job limits`](extensions.md#check-session-limits).

Choose a fresh name for each job. Confirm the job helper’s `json` and `expect-id` capabilities before using the handoff below. With `memory-mib`, `--memory-mib N` before `--` sets a hard limit for that job in MiB. Allow room for the supervisor and other work. The following small check looks for whitespace errors and conflict markers in unstaged changes.

```sh
/usr/local/bin/outpost-job start checks --timeout 300 --json -- git diff --check
```

Save the returned `job_id` with the machine and name. After reconnecting, set `id` to that saved value and run `/usr/local/bin/outpost-job wait checks --expect-id "$id" --timeout 30 --json`. Exit 0 confirms success. Exit 10 means the job is still in progress. Repeat the same wait. Check [other results and log access](extensions.md#resume-a-job) before retrying. Stop on an ID mismatch.

To cancel a job or release its result after review, confirm `stop-expect-id` or check the `stop` line in `--help` for `--expect-id`. Use `/usr/local/bin/outpost-job stop checks --expect-id "$id" --json` with the saved ID. If interrupted, [check the original job](extensions.md#cancel-a-job-or-release-its-result) before retrying.

For a trusted app already running on `http://127.0.0.1:3000/`, use `/usr/local/bin/outpost-browser http://127.0.0.1:3000/` for a [single screenshot](extensions.md#headless-browser-checks). When someone needs to interact with the same window, [open a temporary desktop](../extensions/browser/desktop.md) and pause agent input during handoff. The shared developer account is one trust boundary.

Use [workspace diagnostics](../extensions/workspace/README.md) to identify a listener or review an abandoned checkout. Never treat a quiet worktree as permission to delete it. Before rebuilding the server, [save and restore a checkpoint](../extensions/workspace/checkpoint.md) for unfinished Git work. Keep an independent copy off the machine and test it before relying on it.
