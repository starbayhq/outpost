# Porting Starbay Outpost to another Linux release

Outpost targets Ubuntu Server 26.04 on amd64. Arm64 on that release requires `--allow-experimental-platform`. Run `starbay-outpost version --json` anywhere to see the compiled `target`. Run `doctor --json` on the intended machine to check its actual platform.

A nearby target with apt, dpkg, GNU coreutils and systemd can reuse the CLI, TOML schema, resource engine, plan confirmation, command log and script catalog. A different package manager also needs a new package implementation. A system without systemd needs changes to service operations, timers, user sessions, the host baseline and several optional extensions.

## Start with the target data

| Area | Where to work | What to verify |
| --- | --- | --- |
| Distribution and release | [Compiled profile](../internal/distro/ubuntu.go) and [gate](../internal/platform/platform.go) | Exact `ID` and `VERSION_ID`, package architecture and PID 1. Unknown or ambiguous releases must stop before package queries. |
| Package manager | [Command vectors and output parsing](../internal/system/apt.go), [package resource](../internal/resources/packages.go) and [health checks](../internal/doctor/apt.go) | Installed, absent, held, incomplete and ambiguous package states. Check local APT candidate output and the missing-index case. Preserve the refresh and no-removal guarantees. |
| Accounts and home | [Host lookups](../internal/system/real_linux.go), [developer commands](../internal/system/developer.go), [Linux execution](../internal/system/developer_linux.go) and [paths](../internal/paths/paths.go) | NSS, account creation, absolute program paths, `runuser`, a clean environment and GNU semantics for file publication. Check the `fd` launcher and reboot indicator. |
| Access and services | [Baseline](../internal/components/baseline.go) and [Docker preparation](../internal/components/docker.go) | OpenSSH configuration and service name, [UFW settings and rule templates](../internal/ufw/config.go), both [nftables INPUT policies](../internal/doctor/firewall.go) with and without the `nft` executable, systemd failed unit counts, memory PSI, swap, sysctl, service masks, linger, cgroups and the available kernel modules. |
| Vendor packages | [Source definitions](../internal/distro/ubuntu/) and [source tests](../internal/distro/ubuntu_test.go) | Validate each vendor's distribution, suite, signing key and package names independently. Keep each repository behind its own reviewed opt-in. |
| Installation | [Stock installer](../packaging/install.sh), [custom installer](../packaging/install-custom.sh) and [target tests](../packaging/target_test.go) | Each standalone installer must check the target before installing or running the payload. Review any private bootstrap gate too. |
| Extensions | [Build on Outpost](build-on-outpost.md#public-api) and [extensions](extensions.md) | Use `outpost.GNUCoreutilsPackage` and `outpost.WithGNUCoreutils` when a script requires the GNU implementation. Check pinned releases, architecture support, service names and paths of every selected extension. |

The profile supplies data at build time. Only [the system boundary](architecture.md#platform-and-boundary) reads the host or runs commands on behalf of Go code. Keep command construction and admission together. Retain the live identity checks before developer commands and the separate permission checks before writes.

## Test the profile offline

Run `go test -count=1 -run '^TestAlternateProfile$' ./packaging` at the module root. The [overlay](../packaging/testdata/profile.json) replaces only the production profile with a [fictitious target](../packaging/testdata/distro_test.go). The [test](../packaging/testdata/profile_test.go) checks version and help, refuses the Ubuntu fixture, then runs doctor and reviews a JSON plan on an in-memory host. No privileged access or network connection is needed with the Go dependencies cached.

The test changes the observed SSH port list and checks that `apply --yes --expect-plan` refuses the stale plan. With the reviewed ports restored, it checks the alternate package names and apt directories, the target of `/usr/local/bin/fd`, the SSH service reload and the UFW commands that allow the reviewed port before enabling the firewall. Both vendor switches are on. A second plan and status must report no pending work.

The fixture uses placeholder sources. An actual port needs verified source definitions and fresh guest tests.

## Prove the port in disposable guests

1. Record a normal build's refusal on the candidate system, including both installers. Compare [snapshots](../tests/integration/guest/snapshot.sh) around refusal tests and read-only reports.
2. Build an isolated test version with the candidate target data. Go's `-overlay` can substitute a profile during development while keeping the checkout and ordinary builds unchanged. Use the real guest release file and package database.
3. Start with account creation and core tools. Keep SSH, firewall, tuning, Docker and Tailscale disabled. Review the full plan in a disposable guest, apply that exact plan, then verify a clean second plan. Check root and developer views, the installed tools, preserved files, package removals and the apt sources.
4. Verify existing-account and conflict handling, stale-plan refusals, lock contention and unsupported releases. Exercise enabled services, vendor sources, kernel settings, access recovery and reboot separately. Use the [test matrix](testing.md) before changing the support policy.

Only the Ubuntu profile ships with Outpost. A new target also needs installer checks, service recovery exercises, upgrade tests and a verified migration procedure before release.
