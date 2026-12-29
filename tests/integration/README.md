# Integration tests

The Starbay Outpost suite has ten stock scenarios in four independent guest groups and a separate group for optional developer helpers. Each group creates an isolated OrbStack machine with a synthetic default login. A failure stops later scenarios that depend on that guest. The remaining groups still run. On Linux, [offline recovery](#offline-recovery-on-linux) and the [agent VPS rehearsal](#agent-vps-on-linux) each use a fresh full VM.

## Run the suite

Use Bash, Python 3, shasum, and OrbStack on the host. Provide both the release directory and the independently reviewed SHA-256 of the **ELF** for that target. The checkout must contain the corresponding project installer and third-party notice. The runner checks the archive manifest, static ELF, installer bytes, starter attribution, and normalized archive headers before creating a guest.

The fresh guest downloads Rex and checks its version as the developer. Downloading Rex indicates acceptance of [Superlogical’s terms](https://www.superlogical.com/terms). An amd64 guest needs [SSE4.2](https://www.superlogical.com/rex/docs/linux/installation).

```sh
bash tests/integration/run.sh --arch amd64 --dry-run
bash tests/integration/run.sh --arch arm64 --allow-experimental-platform --dry-run
bash tests/integration/run.sh --arch amd64 --release-dir "$release_dir" --expect-binary-sha256 "$amd64_elf"
bash tests/integration/run.sh --arch arm64 --allow-experimental-platform --release-dir "$release_dir" --expect-binary-sha256 "$arm64_elf"
```

`--dry-run` only prints the groups and cases each run would use. To produce the expected ELF digest independently, compile `./cmd/starbay-outpost` with the flags in `packaging/build-release.go`, as `test-release.sh` does, and hash the result. Exit code 2 means invalid runner arguments.

Append a group name to select it. The default `all` runs the four stock groups. Pass `agents` separately to test the developer helpers from this checkout with a real user manager and virtual displays. Review the five helper scripts first. The guest installs Ubuntu’s WebKitGTK and virtual desktop dependencies, mounts small temporary filesystems for storage checks and needs a working user journal. It also checks that a job asking for 160 MiB with a 96 MiB ceiling and no swap reports an out-of-memory kill while another job keeps running. Each live group uses Ubuntu 26.04 except `platform`, which uses Ubuntu 24.04. Release extraction and SHA verification happen again in root-controlled guest staging. Supported guests use the project's offline `install.sh` and verify the installed executable before the first product command. On Ubuntu 24.04, guest preparation checks that the installer exits 3 and that the before and after snapshots match. The scenario then uses the verified unpacked binary.

On Apple Silicon, GNU tar can fail in translated amd64 guests. If the archive probe fails, run cases 01–08 only in a disposable full amd64 VM.

| Group | Scenarios | Guest assertions |
| --- | --- | --- |
| `fresh` | 01 read-only, 02 config, 03 first apply, 04 workbench, 05 PATH, 06 repeat | Config ownership, explicit-file diagnostics, read-only snapshots, account creation using the reviewed JSON plan ID, plain-key-only seeding, unchanged apt sources, packages and pinned tool layout, starter tree identity, actual second SSH login and effective sudo denial, PATH, repeat apply and key removal |
| `existing` | 07 preserve, 08 developer writes | Preserve an ordinary account, its groups, keys, editor directory, foreign launchers and files. Exercise omitted switches and opt-in Bash replacement. Check that developer-owned paths can be created when the root caller lacks DAC bypass and that a protected destination stays empty |
| `agents` | 11 agent tools | Run all five helpers as the test account. Check reconnect, a competing preview in a shared slice, startup task slots, low space and inodes, a stalled monitor, job and listener ownership across worktrees, cancellation and stale IDs, stale Git worktrees, checkpoint restore, two browser sizes, redirects, private desktop sockets, input, screenshots and deadline cleanup. The socket test stops at the viewer greeting |
| `refusals` | 09 lock and conflict | A held canonical lock returns 4. Once released, a config that names a missing account and disables creation fails with that account still absent |
| `platform` | 10 unsupported | On Ubuntu 24.04, `version` exits 0. With `--allow-experimental-platform`, `doctor`, `plan`, `status`, `init` and `apply --yes` each exit 3. Snapshots match before and after these CLI checks. The fresh arm64 group also checks the opt-in gate |

The fresh guest installs Ubuntu's OpenSSH server package for its stock `sshd -T` settings when the image omits it. The login control uses an ephemeral key, a separate loopback-only sshd, a pinned guest host key and a fresh public-key connection. Effective sudo policy and a harmless denied root command are separate checks. The suite never authenticates to an agent or launches a vendor installer. It reads the published workbench files and verifies the editor's eleven-file Git tree as the developer. The ordinary apply log supplies the GNU coreutils paths and argument forms. No syscall observer is used.

Read-only snapshots cover installed packages, systemd unit-file states, listening sockets, apt lists/cache, and filesystem contents and metadata under `/etc`, `/opt`, `/usr/local`, the developer home, root SSH directory, and product state. Repeat apply must preserve existing logs. The comparison allows only the new root-owned `0640` log reported by apply and the resulting change in directory size and timestamps. When a scenario fails, the runner keeps the last merged CLI output in a private, mode-0600 file under a temporary host directory before deleting the guest. Review it locally and publish only scrubbed observations. SSH fixture keys stay inside the guest.

## Offline recovery on Linux

Run [scenario 12](scenarios/12-recovery.sh) through [the recovery runner](recovery.sh) as an unprivileged user on Linux amd64 with KVM access. It needs Bash, QEMU (`qemu-img` and `qemu-system-x86_64`), `bsdtar` with ISO support, GNU coreutils and Python 3. Allow two virtual CPUs, 2 GiB of guest RAM and space under `$XDG_CACHE_HOME` or `~/.cache` for a temporary disk.

Use an unmodified [Ubuntu 26.04 amd64 cloud image](https://cloud-images.ubuntu.com/releases/resolute/release/) in qcow2 format. Verify the signed Ubuntu checksum list before choosing `image_sha256`. Supply a stock release archive, an independently reviewed stock **ELF** digest, and a reviewed `cmd/agent-outpost` executable and digest from the same source as this checkout. To reproduce the binary builds, use the [release flags](../../docs/testing.md#release-archives) for both commands.

```sh
bash tests/integration/recovery.sh "$image" "$image_sha256" \
  "$archive" "$stock_elf_sha256" "$agent" "$agent_elf_sha256"
```

The runner verifies the inputs and boots a new `outpost-it-` overlay with a read-only seed and no network device. It never connects to a running machine. Allow up to six minutes for two boots, the checks and shutdown. The network wait at boot can take two minutes. The runner removes the overlay on exit. On failure it keeps a private serial log in the cache. That log can contain guest identifiers. Share only scrubbed observations.

The guest exercises the stock installer’s activation fixtures. It interrupts a reviewed apply after account creation, retries with the stale plan ID and checks the new plan. It stops before package installation. The guest installs the agent binary and job helper as fixtures for the remaining checks. It forces one job over its memory limit, checks a surviving job by ID and compares host snapshots around root and developer `info` calls. A test service populates the T3 agent slice.

The guest changes and restores the helper, stops the survivor by ID, simulates a reboot request and reboots. A one-shot service checks for a new boot ID, an active user manager before login, a cleared request and an empty job list. The host requires success markers from both boots on a separate serial port. See [recovery results](../../docs/testing.md#recovery-results) for the scope of an observed pass.

## Restore onto a second guest

Use `restore.sh` for a synthetic backup whose reader needs a fresh machine. It boots two separate Ubuntu amd64 overlays with KVM, two CPUs, 4 GiB of RAM, a 24 GiB virtual disk each and only loopback. Only one guest runs at a time. Prepare a reviewed qcow2 cloud image and a trusted, uncompressed tar fixture with `scenario.sh` at its root. The fixture runs as root inside each guest. Include only disposable data, offline dependencies and the software under test. Never use real backups or credentials.

On Linux, as an unprivileged user, install QEMU, bsdtar, e2fsprogs and GNU coreutils ahead of time. Choose a private disk-backed `XDG_CACHE_HOME`. Supply the trusted SHA-256 for each input. The runner checks both before boot.

```sh
bash tests/integration/restore.sh "$IMAGE" "$IMAGE_SHA256" "$FIXTURE" "$FIXTURE_SHA256"
```

Each guest unpacks its own copy in `/fixture` and runs `bash scenario.sh PHASE /transfer`. Start the script with `set -euo pipefail` and `source /mnt/guard`. Refuse a missing marker, unexpected phase or occupied destination. Keep all services on loopback.

- For `backup`, write representative data through the application, run its backup and save the archive and expected checksums under `/transfer` (256 MiB ext4). Keep the expected application values in the reviewed fixture.
- For `restore`, the same transfer disk is read-only. Check the digest and prerequisites, restore to the new guest, start the application and verify the saved values through it. Exit nonzero if any check fails. A health endpoint alone cannot establish that the data came back.

Both phases must pass. The runner reports whole seconds for the script through unmount (`scenario_seconds`) and for boot through shutdown (`guest_seconds`). It removes its overlays, transfer disk and fixture copy and keeps a private boot log only on failure. A pass applies to the tested fixture. Record any untested remote storage, retention, sign-in and recovery credentials separately.

### Try a workspace checkpoint

From the checkout root, review the [fixture](fixtures/restore/scenario.sh) and [checkpoint helper](../../extensions/workspace/scripts/outpost-checkpoint). Set `IMAGE` and `IMAGE_SHA256` using the verified Ubuntu image from the [offline recovery test](#offline-recovery-on-linux). Run the following in Bash with GNU tar. The fixture needs Git and Python 3.11 or newer in the image.

```bash
(
  set -euo pipefail
  umask 077
  fixture=$(mktemp "${XDG_CACHE_HOME:-$HOME/.cache}/checkpoint.XXXXXXXX")
  trap 'rm -f -- "$fixture"' EXIT
  tar -cf "$fixture" -C tests/integration/fixtures/restore scenario.sh \
    -C "$PWD/extensions/workspace/scripts" outpost-checkpoint
  digest=$(sha256sum < "$fixture" | cut -d' ' -f1)
  bash tests/integration/restore.sh "$IMAGE" "$IMAGE_SHA256" "$fixture" "$digest"
)
```

The first guest saves a checkpoint as `dev`. The second checks the original commit, staged and unstaged content, one selected new file and the omission of another. The test stores the receipt beside the bundle to exercise the transfer. Keep the digest separately for a real checkpoint.

## Agent VPS on Linux

Run the same KVM runner with `--agent-vps` for [first installation](scenarios/13-agent-vps.sh) and [T3 Code](scenarios/14-t3code.sh). Use the verified Ubuntu image from the [offline test](#offline-recovery-on-linux) and a reviewed [agent build](../../docs/agent-vps.md#build-and-review). The second argument is required. Choose `preserve-rex` to reserve the Rex launcher with a foreign symlink. Choose `install-rex` only after accepting [Superlogical’s terms](https://www.superlogical.com/terms) and checking SSE4.2 support.

```sh
bash tests/integration/recovery.sh --agent-vps preserve-rex \
  "$image" "$image_sha256" "$agent" "$agent_elf_sha256"
```

Allow two virtual CPUs, 4 GiB of guest RAM and a sparse 20 GiB disk. The runner limits QEMU to 30 minutes. The guest uses outbound networking to install Ubuntu packages and download pinned tools. It has no host port forwards, host filesystems, operator keys or provider credentials. The test account and temporary SSH keys belong only to this guest.

1. Install the custom binary, check its digest and components, install the [coding box configuration](../../examples/personal/coding-box.toml) and apply the complete pending plan by ID. Verify the account, eligible key, unchanged apt sources, packages, Workbench, developer PATH and sudo denial. Run a second apply and require a clean plan.
2. Reboot. Before the first developer login, check the user manager and T3 service. Verify the boot ID changed and the SSH host key stayed the same. Connect as the developer again using the original disposable client key. Both connections use a separate loopback SSH daemon.
3. Disconnect the guest’s uplink. Use the installed T3 Code and Codex clients with a [loopback model fixture](guest/t3-model.py). Observe a running turn from a new client, check activity with and without a supervised job and stop only that job by ID. Restart the T3 service and require the same thread to finish on a new run. Review the process observation after completion separately from the thread result.

The host requires success markers for installation, repeat apply, reconnection and the T3 check. Keep failed boot logs private. [Recorded results](../../docs/testing.md#agent-vps-results)

## Isolation and local checks

The files in [fixtures](fixtures/) show sample Ubuntu APT output and the effective SSH settings for root. They are reference inputs. Record test results separately for each release archive.

Every named OrbStack operation checks the `outpost-it-` prefix. Operations on a running machine additionally require this invocation's creation record. The runner refuses to reuse an existing name and uses `--isolated --isolate-network -u ituser`. The first guest write sets the Linux sentinel. All scenarios require it before setup. A trap deletes the machine and lists any remaining integration machines. Unrelated machines are never selected.

OrbStack guests supply Ubuntu userland, apt and systemd. On Apple Silicon, arm64 uses the shared OrbStack kernel directly and amd64 userland runs under emulation. This suite supplies local userland coverage. Record full VM and provider checks separately with the archive digest.

```sh
bash tests/integration/test-release.sh
shellcheck -x packaging/install.sh tests/integration/*.sh tests/integration/guest/*.sh tests/integration/scenarios/*.sh
```

The release control compiles a tiny synthetic Go input in a temporary directory and compares two independent builds for both targets. It signs a fixture checksum list with a disposable key, verifies it, and rejects an altered list. It compares both payloads with separately compiled ELFs, checks the starter attribution and archive epoch, and verifies that a mismatched installer, license, notice or digest triggers the expected refusal on each target. Release integrity and vendor download integrity have separate checks. The Linux unit `TestToolPublication/mismatch` supplies a synthetic wrong download digest and requires the staging directory to be empty after refusal. [Release checker](check-release.py) · [Download unit controls](../../internal/system/download_linux_test.go)
