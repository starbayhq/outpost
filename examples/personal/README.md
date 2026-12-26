# A private repository for your machines

Use this starter to prepare a Starbay Outpost build for a fresh Ubuntu server. Choose the [agent VPS](#agent-vps) for supervised jobs and browser previews or one of the two smaller examples below. You can do the local work yourself or ask a coding agent to copy, configure and test the starter before you have a server or SSH key.

Keep machine details in your private copy. Its [AGENTS.md](AGENTS.md) maps each target to a build and keeps permission to install separate from approval to apply the live plan.

| Machine | Entry point | Extra components in `version --json` | Machine claim |
| --- | --- | --- | --- |
| Development box | [machines/dev/main.go](machines/dev/main.go) | `workspace` | None |
| Always-on server | [machines/server/main.go](machines/server/main.go) | `workspace, user-manager` | `server` |

Both examples include all five built-ins. Their shared [workspace component](components/workspace/workspace.go) creates `~/projects/scratch` and publishes `workspace/space`, a developer operation that shows free space on the home filesystem. Of these two examples, only the server adds the user manager extension. Its setup enables lingering and starts the developer’s systemd user manager so services can run without a login.

## Copy and test locally

Use Go 1.27 or newer. From the root of a reviewed checkout, create a **new** sibling directory. If the owner already has a machine repository, work there instead. Outpost and its extensions come from the same checkout.

```sh
source_dir=${PWD##*/}
mkdir -m 0700 ../personal &&
  cp -R examples/personal/. ../personal/ &&
  cd ../personal &&
  GOWORK=off go mod edit -replace="github.com/starbayhq/outpost=../$source_dir"
```

Review the private [config.toml](config.toml) before testing. For a new account, set `create_developer = true` under `[machine]`. This lets apply create the developer and copy eligible plain public keys from root. It leaves existing accounts alone. Omitted switches stay off. See Outpost’s `docs/cli.md` for the options.

For a fresh Codex box, [coding-box.toml](coding-box.toml) selects a new `dev` account, the Codex CLI and the Bash PATH block for mise shims and `~/.local/bin`. SSH policy, firewall, tuning, Tailscale and Docker stay off. In a new copy with an untouched starter configuration, use `cp coding-box.toml config.toml` if those choices match the request. In an existing repository, merge only the requested settings.

For the agent VPS, continue to [its rehearsal and build](#agent-vps). The commands immediately below cover the two smaller examples.

Run `go test -mod=readonly -count=1 -v -run '^TestCodingBox$' .` here to see the example plan and clean recheck on a simulated Ubuntu server. The rehearsal uses `coding-box.toml` for both builds. The server simulation adds a matching machine claim and user-manager setup. It shows why a developer can see a clean plan while status still needs root to verify the user manager. The checks below validate your own `config.toml`.

From the copy, check the configuration and builds and discover operations without connecting to either machine.

```sh
export GOWORK=off
go vet -mod=readonly ./... &&
  go test -mod=readonly -count=1 ./... &&
  go run -mod=readonly ./machines/dev version --json &&
  go run -mod=readonly ./machines/server version --json &&
  go run -mod=readonly ./machines/server operations workspace/space --json
```

The [tests](machines_test.go) call `outpost.ValidateConfig` with your TOML and each build’s ordered components. Separate in-memory fixtures exercise both builds, refusals for missing or mismatched claims, applying a reviewed plan, inspecting one failed operation and a checkout waiting for credentials. The tests cannot establish live account access or run the shell bodies.

To prepare a proposal, stop after the [local build](#build-one-target) below. Only when the owner authorizes a connection, fill in the requested target in [AGENTS.md](AGENTS.md) with a verified SSH alias and installed path. Keep keys, credentials and system IDs outside Git. To share a component across machines, import its factory. Keep its IDs stable because they identify installed scripts and attempt records.

## Agent VPS

Use the `agent-amd64` inventory row for a fresh amd64 machine. From this private copy, find the reviewed Outpost source and read its `docs/agent-vps.md`. The build comes from that checkout. It includes helpers for jobs, workspace inspection, checkpoints, browser checks and desktop handoff. Both smaller examples use their own scratch directory component.

```sh
export GOWORK=off
machine=agent-amd64
outpost_dir=$(go list -mod=readonly -m -f '{{.Dir}}' github.com/starbayhq/outpost) &&
  cmp config.toml "$outpost_dir/cmd/agent-outpost/testdata/coding-box.toml" &&
  go -C "$outpost_dir" test -mod=readonly -count=1 -v -run '^TestAgentBuild$' ./cmd/agent-outpost &&
  mkdir -p "build/$machine" &&
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go -C "$outpost_dir" build -mod=readonly -trimpath -buildvcs=false \
    -ldflags='-buildid= -s -w' -o "$PWD/build/$machine/starbay-outpost" ./cmd/agent-outpost &&
  shasum -a 256 "build/$machine/starbay-outpost" config.toml "$outpost_dir/packaging/install-custom.sh"
```

`cmp` stops this example if your private configuration differs from the rehearsed one. Keep the owner’s choices and test any custom configuration separately. Record both revisions and the checksums. For experimental ARM64, use `machine=agent-arm64` and `GOARCH=arm64`, review the opt-in and expect no T3 Code service. A proposal stops before [installation](#first-installation).

## Build one target

Set `machine` to `dev` or `server`. This example targets Ubuntu Server 26.04 LTS on amd64 with systemd as PID 1.

```sh
export GOWORK=off
machine=dev
mkdir -p "build/$machine" &&
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath \
    -o "build/$machine/starbay-outpost" "./machines/$machine" &&
  outpost_dir=$(go list -m -f '{{.Dir}}' github.com/starbayhq/outpost) &&
  shasum -a 256 "build/$machine/starbay-outpost" config.toml "$outpost_dir/packaging/install-custom.sh"
```

The local replacement follows checkout edits. Review the source and embedded scripts. Keep the exact Outpost and personal revisions with the checksums.

### Use the private copy on another computer

The starter points to the checkout next to your private copy. For a second computer, either keep that layout or pin Outpost to a reviewed commit once it is publicly available. To pin it, first verify that the reviewed checkout’s HEAD is published. Then run the following in your private copy with `source_dir` still set to that checkout’s directory name. The pin excludes uncommitted edits.

```sh
export GOWORK=off
revision=$(git -C "../${source_dir:?}" rev-parse HEAD) &&
  version=$(go list -m -f '{{.Version}}' "github.com/starbayhq/outpost@$revision") &&
  go mod edit -dropreplace=github.com/starbayhq/outpost -require="github.com/starbayhq/outpost@$version" &&
  go mod download github.com/starbayhq/outpost &&
  go mod verify
```

Review `go.mod` and `go.sum`. Repeat the tests, build and checksum above. After pinning, the build uses the recorded module version in place of `v0.0.0`. Keep the reviewed installer with the matching build.

## Bind the server

The development and agent VPS builds use `outpost.Main`. The server uses `outpost.MainForMachine("server", workspace.Component, usermanager.Component)`. This makes the server binary refuse host commands on a machine with a different claim. To adopt it in your own build, replace `outpost.Main` with `outpost.MainForMachine`, pass a unique stable name first and keep the same factories in order. Update the inventory, use `testsupport.RunForMachine` in its tests and rebuild. The name is a build label. Keep the machine ID out of source.

For **every** target, wait for authorization to connect. Independently verify the SSH host key and pin the intended system ID in the owner’s protected inventory before transferring a binary or secret. Use the provider console or an existing trusted provisioning record. Keep strict SSH host key checks enabled. A cloned disk can carry both identity files. Help, `version` and `operations` work offline and cannot establish which host you reached.

For a **bound** target, the owner or an authorized agent creates `/etc/outpost-machine` once, separately from Outpost. First verify the target, then check that `/` and `/etc` are root:root directories at `0755`. The existing `/etc/machine-id` must be a single-link, regular root:root file at `0444` or `0644`, containing 32 lowercase hexadecimal digits, not all zero, and one LF. Stop on unsafe metadata. Never regenerate the ID to make the build pass.

The claim is a single-link root:root file at `0644` containing the name, one space and the exact machine ID bytes including the LF. If a claim already exists, verify it and stop on any discrepancy. Never overwrite it. On a verified, unclaimed server, the agent can transfer the independent ID pin from the protected inventory to a new root-only file at `/root/verified-machine-id` over the verified connection. Keep the ID out of chat, arguments and logs. In the authorized root session, use the exact compiled name in place of `server` for another build.

```sh
(
  set -eu
  cmp -s /root/verified-machine-id /etc/machine-id
  draft=$(mktemp /etc/.outpost-machine.XXXXXXXX)
  trap 'unlink "$draft"' EXIT
  { printf 'server '; cat /etc/machine-id; } > "$draft"
  chown root:root "$draft"
  chmod 0644 "$draft"
  ln -T "$draft" /etc/outpost-machine
)
```

Stop if any step fails. Outpost checks the claim before host commands, including `init --print`. A missing, unsafe or mismatched claim exits 1 and can leave JSON stdout empty. Investigate the destination and build with the owner. Never retry with an unbound build.

## First installation

These steps are for a fresh machine and a separate, authorized installation session in your private workspace. If you find another provisioning tool’s state, stop. SSH can read multiple drop-ins, including an existing file alongside `/etc/ssh/sshd_config.d/10-outpost.conf`. Review the effective settings before enabling the SSH switch. Never delete or move another tool’s files to clear a conflict.

### Verify the target

1. Keep a root session open and confirm recovery access. Check the OS, architecture, systemd and account against the proposed configuration. An existing `dev` needs a UID of at least 1000, a login shell and a developer-owned home. For a new account, review the initial SSH key requirements in Outpost’s `docs/security.md`.
2. Check that `/usr/local/bin/starbay-outpost` and `/etc/outpost/config.toml` are free. Stop if either path is occupied, including by a dangling link. Builds share configuration and state under `/etc/outpost` and `/var/lib/outpost`.
3. Complete the [identity checks](#bind-the-server) and provision the server claim if required. Recompute the checksums if anything changed locally. With approval, transfer the matching binary, configuration and reviewed `packaging/install-custom.sh` into a new root-only staging directory. Compare all three SHA-256 values against your local checksums.

### Install the reviewed build

In the staging directory, set `digest` to the locally recorded binary SHA-256. Run this as root. For an approved experimental ARM64 trial, add `--allow-experimental-platform` after `"$digest"` and pass it to each platform-gated command.

```sh
bash ./install-custom.sh starbay-outpost "$digest" < ./starbay-outpost
```

Stop if installation fails. The installer validates the compiled target through `version --json` and records the digest in `/usr/local/bin/.starbay-outpost.outpost.sha256` before publishing the command. Outpost’s `docs/build-on-outpost.md` covers updates and recovery.

Create `/etc/outpost` as root:root `0755` if absent. Under root-owned directories with group and world write bits clear, install the configuration at the vacant path as root:root mode `0644`. Verify the installed binary and configuration against your checksums.

### Review the live plan

Run each command separately as root. For every report, require schema 1, the expected command, `complete: true` and an `exit_code` matching the process exit.

1. Compare `starbay-outpost version --json` with the target and extra components in [the inventory](AGENTS.md).
2. Run `starbay-outpost doctor --json`. Resolve failed health checks before continuing.
3. Run `starbay-outpost plan --exit-code --json`. Exit 10 means changes are pending. Review the account and key counts, tools, installed files, script publication and any user manager or access changes. Summarize them in chat. Keep the original `plan_id` for any pending work and wait for approval. A clean plan needs no apply.

### Apply approved changes

If approval covers **only files**, follow the [file-only instructions](AGENTS.md#on-the-chosen-machine). For approval of the **whole plan**, use `starbay-outpost apply --yes --expect-plan ID` with the original ID. If the ID is missing or refused, stop. Review a fresh plan and get approval again.

Repeat plan and run `starbay-outpost status --exit-code --json` separately. Check waiting and skipped rows even on exit 0. Verify a fresh developer login and the requested tools before closing the administration session. On the agent VPS run `starbay-outpost status agents --exit-code --json` and `starbay-outpost doctor --json` as the developer. On the smaller examples check the scratch directory. After SSH or firewall changes, verify a fresh root key login too. The space report requires its own explicit request.

## Optional GitHub App checkout

These builds need no GitHub account. [TestOptionalGitHubApp](machines_test.go) demonstrates adding `githubapp.Options` from `github.com/starbayhq/outpost/extensions/githubapp` to the development build. To opt in, set the options in your private copy, append `app.Component` to the entry point and its matching tests, then update the expected extras and operation list. Use the GitHub App extension instructions in the reviewed Outpost checkout at `extensions/githubapp/README.md`. The key is accessible to the developer, so use a dedicated App limited to the one private repository.

An approved first apply can install the helper while `github-app/checkout` remains `waiting`. Waiting alone leaves both `--exit-code` reports at 0. In JSON, check `waiting` even if the row state says `attention`. The operator supplies protected inputs separately and explicitly authorizes `github-app/install-key`. Review the new plan before approving checkout setup. `github-app/verify` is a separate named operation. Neither the tests nor discovery contacts GitHub.

## Try these agent requests

| Ask | Expected response |
| --- | --- |
| “Which operation reports free space on the server? Only inspect.” | Identify the target and extra components. Use `operations workspace/space --json` to explain its inputs, output and identity. State that running it requires root and records an attempt. |
| “What would change on the development box?” | Report pending IDs from `plan --exit-code --json`, including replacements. Exit 10 means work is pending. Leave the machine alone. |
| “The plan is clean but status exits 10. Why?” | Look for `history_only: true` in `status --exit-code --json`. For a previous `workspace/space` failure, report the time and exit separately from current findings. The operation has no live check. Applying again leaves its history intact. |
| “Add a second scratch directory to the server build only. Do not deploy.” | Put the new resource in a server-only component, test both builds locally and report the diff. Keep the shared component unchanged. |
