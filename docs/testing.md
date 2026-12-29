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
| Linux amd64 stock archive | `b5893ef18cc7316f239f1c027bdb0dae96dc12067473654e7b4bab0a21b27530` |
| Linux amd64 stock ELF | `c1ebe4370bb0684a28d65d0eb085957867975445b32f688a9b985ccb18f476df` |
| Linux amd64 agent ELF | `a95cb239b4ada46dcaed74d603d480280451501073310d7b76c5b8d82f4bc36a` |

| Ubuntu amd64 check | Observed result |
| --- | --- |
| Stock installation and activation | Reinstall preserved the selected version. A changed binary failed activation with exit 1. Explicit activation recovered from a simulated interruption between publishing a directory and switching the launcher. Both versions used the same executable. |
| Stock `apply --yes --expect-plan` | SIGINT during the package step returned 1 with a cancellation message. Replaying the old ID returned 1. A fresh `plan --exit-code --json` returned 10 with the account present and packages pending. |
| Agent job failure | A job allocating 160 MiB under a 96 MiB limit failed. `outpost-job wait` returned 1. Root and developer `info --json` returned 0 with `oom-kill`, elapsed time, peak memory and one running job matching its saved ID. Host snapshots matched. |
| Agent helper replacement | Changing the helper suppressed its capabilities and made the job list unavailable. A test process in the T3 slice still produced `busy`. After restoring the helper, stopping the surviving job by ID left one retained result and zero active jobs. |
| Guest reboot | `info` reported a staged reboot request. After the boot ID changed, the developer’s user manager was active before login. Root `info --json` returned 0 with the request cleared and an available, empty job list. The missing T3 slice kept `work` at `unknown`. |

The runner exited 0 after guest shutdown. The temporary overlay and seed were removed. The VM used a test service in the T3 slice and enabled lingering directly in the fixture.

Experimental Linux arm64 passed repeat archive builds and an independent static ELF comparison for archive `0daf6ec0001dee0f21e7e1b6cf35fd12795f987e82fe529763350873871715f3`. The agent cross-built. Neither arm64 executable ran in a guest.

These checks leave the [provider and release checks](roadmap.md#before-the-first-release) open. They cover no live T3 session, package installation, remote access change, upgrade from an earlier supported release or restore of owner data.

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
