# Testing and release

Start with `bash tests/check.sh` in a Starbay Outpost checkout. Cache the dependency with `go mod download` first. The checks run offline and simulate provisioning. The release controls build a synthetic program. Neither step installs Outpost on your computer.

To test a release on Ubuntu, use only a disposable guest created for that run. Record the archive digest and distinguish simulated changes, guest observations and checks you skipped.

## Test layers

| Layer | Run | Needs | Touches |
| --- | --- | --- | --- |
| Unit | `go test ./...` | Go 1.27, macOS or Linux | Provisioning runs against the fake in `internal/system/systemtest`. Boundary checks read source files. Signal tests use the test process and a child process |
| [Alternate profile](porting.md#test-the-profile-offline) | `go test -count=1 -run '^TestAlternateProfile$' ./packaging` | Go and cached dependencies | One test build with an overlaid profile and an in-memory host |
| Linux system | `go test ./...` on Linux | The suite runs unprivileged. Atomic root-owned file tests skip unless run as root | Temporary directories, child processes and a fixture HTTP transport |
| Examples | `go test ./...` inside each of `examples/personal`, `examples/webapp` and `examples/discourse` | Go | In-memory fixtures. The personal starter also checks its TOML and both builds' catalogs with `outpost.ValidateConfig` |
| Release controls | `bash tests/integration/test-release.sh` | Go 1.27, Bash, Python 3, `shasum`, `ssh-keygen` | A temporary directory |
| Custom installer | `python3 -IB tests/install_custom.py` | Linux amd64 or arm64, Go, Bash, Python 3 | Personal example in a temporary filesystem fixture. Covers updates, interrupted renames, recovery, lock contention and rejected inputs |
| Integration | `bash tests/integration/run.sh` | macOS, OrbStack, a reviewed release | Disposable guests only |
| [Recovery](../tests/integration/README.md#offline-recovery-on-linux) | `bash tests/integration/recovery.sh` with verified inputs | Linux amd64, KVM, a stock archive and agent binary | One disposable Ubuntu VM with no network device |
| [Fresh-host restore](../tests/integration/README.md#restore-onto-a-second-guest) | `bash tests/integration/restore.sh` with a verified image and synthetic fixture | Linux amd64, KVM, QEMU, bsdtar, e2fsprogs | Two offline Ubuntu guests with a read-only transfer disk on restore |
| [Agent VPS](../tests/integration/README.md#agent-vps-on-linux) | `bash tests/integration/recovery.sh --agent-vps` with verified inputs | Linux amd64, KVM, outbound downloads and an agent binary | One disposable Ubuntu VM, two SSH logins, a reboot and a local T3 turn |

`TestOnlySystemAccessesHost` enforces the system boundary. It parses the module-root Go files and the Go files under `cmd`, `internal`, `extensions` and `testsupport` outside the `internal/system` package. It fails on imports of `os/exec`, `os/user`, `syscall`, `net` and `net/` packages other than `net/url` and `net/netip`; on `filepath.Walk`, `WalkDir`, `Glob`, `EvalSymlinks` and `Abs`; and on any `os` member except `Args`, `Stdin`, `Stdout`, `Stderr` and `Exit` in the module-root package, `internal/cli` and `cmd`. `TestReadOnlyBoundary` checks that the read-only wrapper refuses mutation and unlisted commands. `TestReadOnlyCommandEntryPoints` runs `doctor`, `plan` and `status` against the recording fake. `TestStockResourceIDs` pins every stock resource ID.

## Check a dependent build

From a trusted machine repository that uses a local `replace` for Outpost, verify which checkout Go resolves before testing. Follow that repository's test instructions. These commands use cached dependencies and leave the module files alone.

```sh
export GOWORK=off GOPROXY=off GOTOOLCHAIN=local
go list -mod=readonly -m -f '{{.Dir}}' github.com/starbayhq/outpost
go vet -mod=readonly ./...
go test -mod=readonly -count=1 ./...
```

Compare the first path with the checkout you changed. A module cache path means the tests cover a pinned version. Outpost's own checks never search for private repositories. Use [the personal starter](../examples/personal/README.md#copy-and-test-locally) for a public example.

## Integration scenarios

Each group runs in its own new OrbStack guest, deleted afterwards. [Runner, isolation and assertions](../tests/integration/README.md)

Before any guest test that downloads Rex, review [Superlogical’s terms](https://www.superlogical.com/terms). Downloading Rex indicates acceptance. The guest checks the launcher. To verify [interactive reconnection](operations.md#reconnect-to-a-coding-session) separately, use a disposable session with developer lingering enabled.

1. Connect with Little Arms on Linux or Rex for Mac. In the session, change directories, set `marker=hello` and run `echo "$$ $PWD $marker"`. Wait for the output before closing the client.
2. Leave the shell running. Close the client and all developer SSH logins, then reconnect to the same host and session. Run the same `echo` command again. Check that the PID, directory and marker match and that you can still type.
3. To check work in progress, run `echo started && sleep 15 && echo finished` in the disposable session. Wait for `started`, disconnect before the delay ends and return after it expires. Look for `finished` on its own line. Exit only the disposable shell when done.

| Group | Scenario | Checks |
| --- | --- | --- |
| `fresh` | 01 read-only | `version`, `doctor`, `plan` and `status` leave the guest unchanged |
| | 02 config | `init` creates the starter once; config errors exit 2; `--exit-code` returns 10 |
| | 03 first apply | New account with only plain keys, core packages, nothing removed, sources unchanged |
| | 04 workbench | Tool layout and ownership, `rex version` as the developer, starter tree identity, home seeds |
| | 05 PATH | PATH block with mode `0600`, a second SSH login, sudo denied |
| | 06 repeat | Repeat apply preserves existing logs and adds only the reported log. A removed key file stays absent |
| `existing` | 07 preserve | An existing account, groups, keys, editor directory and foreign launchers survive |
| | 08 developer writes | Home writes work without root's override rights; a linked `.bashrc` gets guidance |
| `refusals` | 09 lock and conflict | A held lock exits 4; a missing account with creation off exits 1 |
| `platform` | 10 unsupported | On Ubuntu 24.04, `version` works. The installer and the five commands under test (`doctor`, `plan`, `status`, `init` and `apply`) exit 3 |
| `agents` | 11 agent tools | Opt in separately for jobs, shared memory budgets and task limits, out-of-memory failures, storage and inode pressure, job handoff across worktrees, cancellation by saved ID, listener evidence, Git recovery, concurrent WebKit checks, separate desktop pointers and a private viewer socket |

Local guests have limits. OrbStack guests share the host kernel; they are not full virtual machines or cloud servers. On Apple Silicon, amd64 guests run translated and their `tar` cannot unpack archives, so `fresh` and `existing` stop at an archive check. Use a disposable full amd64 VM for those cases if the archive check fails. Arm64 runs natively but is an experimental platform.

## Recovery results

On 2026-12-29 the [offline recovery test](../tests/integration/README.md#offline-recovery-on-linux) ran on [Ubuntu 26.04 cloud image 20261212](https://cloud-images.ubuntu.com/releases/resolute/release/), kernel `7.0.0-48-generic`, under QEMU 11.1.3 with KVM, two CPUs, 2 GiB of RAM and no network device. The image matched Ubuntu’s signed SHA-256 list. Go 1.27.5 built the following `0.1.0-dev` inputs with the [release flags](#release-archives). These results apply only to these bytes.

| Input | SHA-256 |
| --- | --- |
| Ubuntu amd64 qcow2 | `3deac6366b7ab3a2f0c60e96292362ec707ea245c8a5d3cbdff02f5afaa6f1c0` |
| Linux amd64 stock archive | `ddb8f82a404b1aa4fc488ca4d2d223eda7d6b01d4b74480fcaebd36ebf7b0b89` |
| Linux amd64 stock ELF | `ce77d9994cb439db6f8feb6675b32c14d231d14034c696a8b6f5285c0fdd0863` |
| Linux amd64 agent ELF | `ecedd1dc266b95113a151b60c648941638401c0c19ae9b0d1ab99dcee0bb2d4f` |

| Ubuntu amd64 check | Observed result |
| --- | --- |
| Stock installation and activation | Reinstall preserved the selected version. A changed binary failed activation with exit 1. Explicit activation recovered from a simulated interruption between publishing a directory and switching the launcher. Both versions used the same executable. |
| Stock `apply --yes --expect-plan` | SIGINT during the package step returned 1 with a cancellation message. Replaying the old ID returned 1. A fresh `plan --exit-code --json` returned 10 with the account present and packages pending. |
| Agent job failure | A job allocating 160 MiB under a 96 MiB limit failed. `outpost-job wait` returned 1. Root and developer `info --json` returned 0 with `oom-kill`, elapsed time, peak memory and one running job matching its saved ID. Host snapshots matched. |
| Agent helper replacement | Changing the helper suppressed its capabilities and made the job list unavailable. A test process in the T3 slice still produced `busy`. After restoring the helper, stopping the surviving job by ID left one retained result and zero active jobs. |
| Guest reboot | `info` reported a staged reboot request. After the boot ID changed, the developer’s user manager was active before login. Root `info --json` returned 0 with the request cleared and an available, empty job list. The missing T3 slice kept `work` at `unknown`. |

The runner exited 0 after guest shutdown. The temporary overlay and seed were removed. The VM used a test service in the T3 slice and enabled lingering directly in the fixture.

Experimental Linux arm64 passed repeat archive builds and an independent static ELF comparison for archive `5b14c2fddc2686a7527077d7908b7e89dbdc8d1859f460c197f8df9664057de6`. The agent cross-built. Neither arm64 executable ran in a guest.

The offline drill stops before package installation and uses a test process in the T3 slice. The [agent VPS rehearsal](#agent-vps-results) covers package installation and a running T3 server.

### Fresh-host checkpoint restore

On 2026-12-29 the [checkpoint fixture](../tests/integration/README.md#try-a-workspace-checkpoint) passed on two separate offline overlays of the Ubuntu amd64 image above. Backup took 13 seconds and restore took 14 seconds including boot and shutdown. The recovered checkout had the original detached HEAD, the staged and unstaged versions of the same file and only the selected untracked file. The transfer disk was read-only on the second guest. The tested `outpost-checkpoint` had SHA-256 `9627d5f7baa881192bdb605761e3d8933dc66014e54e56da9ab079bfadac3466`.

## Agent VPS results

On 2026-12-29 the [agent VPS rehearsal](../tests/integration/README.md#agent-vps-on-linux) exited 0 with `--agent-vps install-rex`. It used the Ubuntu amd64 image and QEMU version [listed above](#recovery-results), two virtual CPUs and 4 GiB of RAM. The `cmd/agent-outpost` executable built with Go 1.27.5 had SHA-256 `ecedd1dc266b95113a151b60c648941638401c0c19ae9b0d1ab99dcee0bb2d4f`. The runner removed the overlay and seed after shutdown.

| Check | Observed result |
| --- | --- |
| Fresh install | The custom installer verified the agent executable. The coding box plan returned 10. Apply with the reviewed ID returned 0. Ubuntu installed the packages without removing existing ones or changing apt sources. The developer ran `rex version` and got `rex 1.0.1`. |
| Access and convergence | Only the eligible key reached the new account. A separate SSH login confirmed the developer UID and PATH. Sudo was denied. Plan, status and repeat apply returned 0. Apply reported nothing to change. |
| After reboot | The developer’s user manager and T3 service were active before the developer logged in. The original test key worked against the same host key. Plan and status returned 0. |
| Reconnection | With the external interface down, T3 Code 0.1.17 and Codex 0.175.0 started a turn against the local model fixture. A new CLI process saw the same running turn after the launch client exited. With zero supervised jobs, `info` reported T3 agent processes. |
| Independent cancellation | A concurrent supervised job raised `active_jobs` to one. Stopping it by saved ID returned the count to zero. The original T3 run stayed active. |
| Service interruption | After the T3 service stopped and started, the same thread continued with a new run ID and completed with the fixture’s response. The agent slice was still populated immediately afterwards. This is why [maintenance activity](cli.md#before-maintenance) distinguishes processes from turns. |

The SSH daemon listened on guest loopback for both logins. The model fixture required no account. This run leaves the [provider and release checks](roadmap.md#before-the-first-release) open, including external SSH and firewall policy, client pairing, provider authentication, upgrades from a supported release and restoring owner data.

## Release archives

`go run ./packaging/build-release.go -out dist` builds static linux/amd64 and linux/arm64 binaries with `CGO_ENABLED=0`, `-trimpath`, no VCS stamp and `-ldflags='-buildid= -s -w'`. This removes the build ID, symbol table and DWARF data from release binaries. An ordinary `go build` retains debugging information. It builds each target twice and stops if the archives differ. Each `starbay-outpost-<version>-linux-<arch>.tar.gz` holds one directory with `LICENSE`, `THIRD-PARTY-NOTICES.md`, `VERSION`, `bin/starbay-outpost` and `install.sh`, owned by UID 0 with fixed modes. File times come from `SOURCE_DATE_EPOCH`, or 0. The builder publishes both archives and `SHA256SUMS` before printing the checksums to stdout. If that write fails, the command reports the error and the published files stay in place.

Verify an archive against a SHA-256 you trust, such as your own rebuild of the same source with the same Go version and `SOURCE_DATE_EPOCH`. `tests/integration/check-release.py` also checks the layout, modes, static ELF, installer bytes, license and notices. The release test signs the checksum list with a temporary Ed25519 key and verifies that a changed list fails. No official release key or install command is published.

For a private release, sign the reviewed manifest with a dedicated key using `ssh-keygen -Y sign -f "$key" -n starbay-outpost SHA256SUMS`. On the receiving side use an independently trusted allowed-signers file with principal `release`. Run `ssh-keygen -Y verify -f "$signers" -I release -n starbay-outpost -s SHA256SUMS.sig < SHA256SUMS` before `shasum -a 256 -c SHA256SUMS`. Stop on either failure.

## Continuous integration

The unit job also runs the CLI tests with the command name `ops-outpost`. The example job checks the webapp lifecycle and the built executable's help with the default `starbay-outpost` and the override `webapp-outpost`. [Build commands](build-on-outpost.md#choose-the-command-name)

CI checks formatting, vets the host and both Linux targets, runs Go tests on Ubuntu and macOS and builds static Linux binaries for amd64 and arm64. It vets and tests all three examples, copying the personal starter and Discourse outside the checkout first. It also builds the web app and Discourse examples. On Linux, CI runs all extension fixtures and the synthetic release controls, and verifies the approved artwork against [its checksums](../branding/SHA256SUMS). Use `bash tests/check.sh` for the local offline checks.

CI verifies the ShellCheck 0.12.0 archive against a pinned SHA-256 before running `tests/shellcheck.sh`. The same script checks tracked and non-ignored untracked `*.sh` files and files under `extensions/` with shell shebangs, including probes without a filename suffix. Use the same version locally to match CI on commands quoted for execution inside a guest. The offline checks print a skip when ShellCheck or the Git checkout is unavailable. Guest integration tests, production archives and the size count run separately.

Use the following command for the raw physical count, including new untracked Go files. It includes `outpost.go` and the release builder, and filters out Go tests, the example modules and the named test-helper directories. Report the raw count and identify each subtraction for the comparable product count. [Counting rule](../CONTRIBUTING.md#run-the-checks)

```sh
git ls-files -co --exclude-standard '*.go' | grep -v '_test\.go$' \
  | grep -Ev '^(examples|testsupport|internal/system/systemtest)/' \
  | while IFS= read -r file; do if test -f "$file"; then cat "$file"; fi; done | wc -l
```

Report product additions, removals and net change per named requirement. Attribute each changed line once so the piece totals match the comparable product delta. Count examples and fixtures separately, and exclude embedded seeds, pin data and test helpers from the product measurement. Explain any variance greater than 20% against a piece or total estimate, and explain any growth against a zero estimate. Every non-test line needs a named requirement. The maintainer rejects unnecessary code at any size. [Decision log](decisions.md#compiled-scripts-and-line-accounting)

Acceptance requires the scenarios in the roadmap to pass on each target using the exact archive identified by its SHA-256. Record the image, commands, exit codes and guest cleanup for each run. A result covers only the binary it names. Test each new build separately. [Roadmap](roadmap.md)
