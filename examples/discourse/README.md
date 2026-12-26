# A Discourse development machine

Build a custom Starbay Outpost command for Discourse development. Three optional extensions start the developer’s systemd user manager, set up rootless Docker and install the Discourse `dv` CLI. The [entry point](main.go) and [tests](main_test.go) use the same factories in the same order. You can run the tests on your computer without a server or Docker.

If you only want `dv`, use `outpost.Main(discoursedev.Component)` in a separate build and omit the Docker switch. Arrange Docker independently for container work.

## Review before building

Review Outpost, the Go dependencies, the extensions and their embedded scripts. Compiled code has the privileges of the process. Outpost checks files and command vectors but cannot sandbox authors or guarantee that probes and their children are observational. The Docker switch adds a signed vendor apt source. Package maintainer scripts run as root. Setup and operation streams pass through unredacted.

Use Go 1.27 or newer. [go.mod](go.mod) has one direct requirement, `github.com/starbayhq/outpost`. The local replacement supplies Outpost and all three extensions from the same reviewed checkout. The version `v0.0.0` is a placeholder. From the checkout root, copy the example to a temporary directory and build for both Linux targets.

```sh
(
  set -e
  export GOWORK=off
  checkout=$PWD
  work=$(mktemp -d)
  ln -s "$checkout" "$work/starbay-outpost"
  cp -R examples/discourse "$work/discourse"
  cd "$work/discourse"
  go mod edit -replace=github.com/starbayhq/outpost=../starbay-outpost
  go vet -mod=readonly ./...
  go test -mod=readonly -count=1 ./...
  flags='-X github.com/starbayhq/outpost/internal/paths.Command=discourse-outpost'
  for arch in amd64 arm64; do
    CGO_ENABLED=0 GOOS=linux GOARCH="$arch" go build -mod=readonly -trimpath \
      -ldflags "$flags" -o "$work/discourse-outpost-$arch" .
  done
  shasum -a 256 "$work"/discourse-outpost-* config.toml "$checkout/packaging/install-custom.sh"
  printf 'Build output in %s\n' "$work"
)
```

**Before distribution**, once the source is published, remove the replacement and pin Outpost to a reviewed commit’s Go pseudo-version or a published tag containing the extensions. Refresh and review `go.mod` and `go.sum`. Repeat vet, tests and both static builds outside the checkout with `GOWORK=off` and no replacement. Retest every upgrade.

## Prepare a disposable guest

Use a fresh, authorized Ubuntu Server 26.04 LTS amd64 guest with systemd as PID 1. Arm64 is experimental and needs `--allow-experimental-platform` on the installer and platform-gated commands. Allow for apt, Workbench and GitHub downloads. Verify the destination and keep a root session and recovery access available. Destroy the guest after testing.

- [config.toml](config.toml) expects an existing local `dev` with UID at least 1000, matching forward and reverse lookups, a login shell and a developer-owned home. For an absent account, review the initial access plan and explicitly add `create_developer = true` under `[machine]` to permit creation and eligible initial SSH key seeding.
- Keep `docker.rootless = true` for this composition. Docker needs the map helpers, at least 65,536 subordinate UIDs and GIDs each, a writable runtime directory and a working user bus. Stock preparation installs the packages. Check existing allocations and resolve shortages manually in `/etc/subuid` and `/etc/subgid`.
- dv needs Python 3.11+ at `/usr/bin/python3` and Linux exclusive rename support (`renameat2` with `RENAME_NOREPLACE`). Setup and updates require `/usr/local/bin/mise` to point to `/opt/outpost/mise-2026.12.6/mise` with the reviewed Workbench SHA-256 for the architecture. Workbench can preserve another release. Resolve a mismatch manually.
- Keep the Workbench Node seed. In `~/.config/mise/conf.d/`, additional TOML fragments must each contain just `[tools]` and one distinct short tool name with a quoted three-part numeric version. Resolve links, hooks, other overrides and a shadowing `~/.local/bin/dv` manually.

All builds share state under `/var/lib/outpost` and the default configuration at `/etc/outpost/config.toml`. Check that the configuration path and `/usr/local/bin/discourse-outpost` are free. Stop on any existing entry, including a dangling link. Never move or overwrite it.

After any configuration edits, recompute the checksums. With approval, transfer the matching build, configuration and reviewed `packaging/install-custom.sh` to a new root-only staging directory. Compare all three SHA-256 values against the ones you recorded locally. Follow the [custom installer guide](../../docs/build-on-outpost.md#install-a-custom-binary) with the compiled command name `discourse-outpost`. For amd64, set `digest` to the binary’s trusted SHA-256 and run the following as root in that directory.

```sh
bash ./install-custom.sh discourse-outpost "$digest" < ./discourse-outpost-amd64 &&
  /usr/local/bin/discourse-outpost version --json
```

Verify the installed checksum, compiled target and extra components. Under trusted root-owned parents with group and world write bits clear, create `/etc/outpost` as root:root mode `0755` if absent. Install the reviewed configuration as root:root mode `0644` only at the vacant path. Verify its checksum.

## Read the plan

As root, run `discourse-outpost plan --exit-code`. Expect exit 10 for pending work. Review the account, Core, Workbench and stock Docker rows first. Docker masks the system units, prepares `nf_tables`, adds its apt source, installs packages and seeds linger. A disabled switch or stock Docker conflict stops inspection.

| ID in plan order | Role and identity | Expected work |
| --- | --- | --- |
| `user-manager/enable` | Setup as root | Enable linger if needed and start `user@UID.service` |
| `rootless-docker/setup` | Setup as developer | Install or repair the user service, enable and start it and select the `rootless` context |
| `rootless-docker/cgroup-driver` | Check as developer | Report the systemd cgroup driver in status |
| `rootless-docker/cgroup-v2` | Check as developer | Check for cgroup v2 in status |
| `discourse-dev/dv` | Setup as developer | Install only dv through mise, starting at 1.0.116, and create `~/.config/mise/conf.d/dv.toml` if absent |
| `discourse-dev/update-dv` | Operation as developer | Install the operation body for explicit updates |

On a fresh plan the script files are pending and checks can be unavailable. With separate approval to apply, run `discourse-outpost apply` as root in a terminal and confirm the printed plan. For an agent, use the [reviewed plan ID](../../docs/cli.md#apply) from the full root JSON plan. Apply installs the scripts, runs unmet setup actions and rechecks them. It never runs the dv updater.

Repeat `discourse-outpost plan --exit-code` and `discourse-outpost status --exit-code` as root. Expect 0 from both when converged and healthy. Status also returns 10 for attention, including missing cgroup controls. The developer’s status cannot run the root manager probe and can report 10 even on a healthy machine.

## First login and updates

Keep the administration session open until you verify a fresh developer login. In that login, check the actual PATH. The sample leaves shell startup alone. Include `$HOME/.local/bin` and `$HOME/.local/share/mise/shims` in the session PATH. Verify that `docker` resolves to `/usr/bin/docker` and `dv` to the mise shim. Check for Docker overrides and confirm the selected context is `rootless` at `unix://$XDG_RUNTIME_DIR/docker.sock` before contacting the engine.

```sh
export PATH="$HOME/.local/share/mise/shims:$HOME/.local/bin:$PATH"
command -v docker
command -v dv
docker context inspect --format '{{.Name}}|{{.Endpoints.docker.Host}}'
```

Once those match, check rootless mode with plain `docker info`. The stock install reminder is conditional. Skip the installer when setup already succeeded. Compare `mise which dv` and `DV_SKIP_UPDATE_CHECK=1 dv version` with the managed pin. Leave images, containers, repository access, forwarding and sign-ins to the developer.

Inspect the sole operation with `discourse-outpost operations discourse-dev/update-dv --json`. After setup, an explicitly authorized `discourse-outpost run discourse-dev/update-dv` as root runs immediately without confirmation. It trusts GitHub’s latest stable release metadata and checks the archive digest through the reviewed mise release. It verifies resolution before switching the pin and rejects downgrades. Avoid dv’s in-place updater.

## Recovery and checks

Apply stops on failure and leaves earlier changes in place. Read the reported ID and command log. Fix the cause, review a fresh plan and obtain approval before trying again. When the user manager is stopped, look for `user-manager/enable` before `rootless-docker/setup`. With a recognized Docker unit, apply can finish enabling or starting it and selecting the context. Resolve foreign units, contexts, endpoints and configuration manually. Never force installation. Investigate cgroup warnings separately.

After an interrupted dv update, check status and the active pin. Finish any pending setup with approval. Retry the explicit operation only when authorized and other writers have stopped. Apply preserves managed versions. A successful operation replaces the last failed attempt in status.

The [in-memory tests](main_test.go) cover both account choices, setup order, a failed Docker setup, a retry and the updater’s attempt record. They simulate script results. Use a disposable guest to verify actual downloads, first login, startup after reboot and recovery. Use a disposable clone for `dv extract`. Extraction can reset branches and discard local changes.
