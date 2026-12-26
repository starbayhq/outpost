# Roadmap

Starbay Outpost is at `0.1.0-dev`. Build it from a reviewed checkout. There is no published release, signing key or hosted installer.

## Working today

- The [stock CLI](cli.md) checks a host, plans changes and applies an approved plan. It can create a developer account, install the [Workbench tools](workbench.md) and configure the [host baseline](baseline.md).
- The [personal starter](../examples/personal/README.md) shows how to prepare and test a build without a server. The [operator skill](../.agents/skills/starbay-outpost/SKILL.md) explains how to inspect an installation and ask for approval.
- [Custom builds](build-on-outpost.md) add components and compiled scripts after the five built-ins. [Extensions](extensions.md) are optional. The [agent build](agent-vps.md) combines persistent developer jobs, workspace checks, private previews, temporary desktops and recovery for unfinished Git work.
- Ubuntu Server 26.04 LTS on amd64 with systemd is the target for a fresh installation. Arm64 remains experimental. There is no migration path from another provisioning tool.

## Before the first release

A passing local suite covers simulated provisioning and release packaging. Each target still needs its own [disposable guest checks](testing.md#integration-scenarios) against the exact archive. Record the image, architecture, archive digest, commands, exit codes and guest cleanup. Keep credentials and machine identifiers out of public reports.

1. Verify the path from a fresh image to a working developer login on both target providers in the [product criteria](product.md#what-v1-must-prove). Check preservation, interruption and repeat apply. Run the amd64 cases in a full VM.
2. Exercise SSH and firewall changes with rescue access, multiple SSH ports and an already enabled firewall. Check tuning with active swap, Docker with missing subordinate IDs, Tailscale enrollment and reboot behavior. Verify sign-ins and the editor’s first startup separately.
3. Test the webapp, Discourse and GitHub App examples where they need real services or vendor access. Include failed checks, recovery, raw child streams and a reboot. Keep personal credentials outside the fixtures.
4. Verify release installation and activation, interruption recovery and health before and after an update. Document downgrade limits. Test upgrades from a supported release when one exists.
5. Verify a backup by restoring representative data onto a fresh host. Record retention, independent access to recovery credentials and integrity checks before offering scheduled backups.
6. Publish the test matrix and a private [security reporting channel](../SECURITY.md). Sign and verify release artifacts before publishing an installation command.

## Later

Possible additions include an optional service that listens on loopback, tunnel access and adapters for Starbay Pilot and ZenNotes. Check packaging, licensing, authentication and access scope before choosing an adapter. Additional providers, sandboxing and migration support have no release commitment.
