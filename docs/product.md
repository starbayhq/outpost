# Product and scope

Starbay Outpost helps one developer turn a fresh Ubuntu server into an always-on development machine. The server holds the repositories, tools and running jobs. Connect from a local macOS or Linux machine over SSH. To return to the same shell after disconnecting, [set up a Rex session](operations.md#reconnect-to-a-coding-session). Interactive access needs a compatible Rex client.

## Who it is for

Outpost is for a developer who is comfortable with SSH and owns a VPS or spare server. The goal is to go from a fresh machine to a familiar working environment without days of manual setup. The same machine can host background jobs, optional AI agents and a few private services. After reconnecting you can inspect those jobs and resume your terminal session. Keep your own backups. Outpost has no built-in restore command.

## Product boundaries

The operator creates the machine, supplies SSH keys and retains provider console or rescue access. Outpost configures that host and checks its health on demand. It sends no telemetry and needs no resident process, cloud credentials or provider API. You can use it without Starbay Pilot or any other agent.

The first target is Ubuntu Server 26.04 LTS on amd64. Installation and host changes require systemd as PID 1. [Rex](workbench.md) requires SSE4.2 on amd64. Arm64 is experimental and requires `--allow-experimental-platform` for the installer and commands that check the platform. Other platforms are outside v1. [Platform gate](architecture.md#platform-gate) · [Roadmap](roadmap.md)

## Intended workflow

You can [ask an agent](../README.md#ask-an-agent) to prepare a private build before you rent a machine. It uses the [personal starter](../examples/personal/README.md), tests your choices locally and shows what it proposes. With verified access and approval to install, the agent can then inspect the live root plan. It keeps the plan ID for [approved changes](cli.md#apply) and checks the result. Personal sign-ins and first-time trust decisions stay with you.

For a stock installation from the terminal, follow these steps.

1. Provision Ubuntu, retain rescue access and log in as root over SSH. Keep that session open until the developer login is verified.
2. Build the release archives from a local checkout. Verify the checksum of the archive for your server's architecture before running its offline installer. [Quick start](../README.md#quick-start)
3. Run `init` to prepare the TOML configuration. On a root-only host it selects `dev` by default and sets `machine.create_developer = true` for the missing account. Review that setting before proceeding.
4. Run `plan` and review the developer setup, tools and proposed changes to SSH, the firewall and other host settings. Run `apply` as root and confirm the plan. If opted in, it creates the missing account and seeds qualifying plain public keys from root's configured files. It grants no sudo.
5. In a second terminal, verify that you can log in as the developer. If apply changed SSH or the firewall, also test a fresh root key login before closing the original session. Run `doctor` as root for the SSH and sudo checks, then start work in the persistent terminal as the developer.
6. Monitor disk and host health. The installer can switch between installed versions. An upgrade from a supported release still needs testing. Backup and restore are planned. [Roadmap](roadmap.md)

## Opinions

Use the [configuration reference](cli.md#configuration) to choose what to enable. The [test matrix](testing.md#test-layers) explains which checks run locally and which need a disposable server.

1. **Separate administration from daily work.** Use root for provisioning and a developer account for projects. Outpost grants no sudo and preserves an existing account's privileges.
2. **Keys only.** Outpost copies qualifying plain public keys only when it creates the developer account. The SSH switch requires a qualifying root key before installing its drop-in to disable password logins.
3. **SSH is the public entry point.** The firewall switch allows the detected SSH ports before enabling UFW. Its default incoming policy drops traffic that no rule allows. Bind private services to loopback and reach them through an SSH tunnel or a private network.
4. **Choose when to join a private network.** The Tailscale switch installs the package and allows its stable updates through unattended upgrades. The operator enrols the machine. The join command apply prints declines Tailscale DNS and advertised subnet routes and leaves Tailscale SSH off. Public SSH stays as the recovery path.
5. **A simple firewall.** Leave an enabled UFW firewall and its rules alone. Skip activation when the configured incoming policy differs from `DROP` or no SSH port can be found. Outpost does not install fail2ban.
6. **Security updates are Ubuntu's.** `doctor` checks whether unattended security updates are configured and whether the host has requested a reboot. Rebooting stays with the operator.
7. **Verify downloads.** Pin versions and SHA-256 digests for direct Workbench downloads. Keep those tools in root-owned directories. Apt verifies packages against signed repository metadata.
8. **Keep what is already there.** Seed only free paths. The built-ins preserve existing configuration files except for the opted-in Bash PATH edit and UFW's own rule and state writes.
9. **Rootless containers.** Mask the system Docker and containerd units before installing the packages. The developer finishes the rootless setup. Outpost adds nobody to the `docker` group.
10. **Agents work as the developer.** The configuration written by `init` enables Codex. The developer signs in manually. Claude Code uses the vendor setup.
11. **Inspect, plan, approve and log.** With `--exit-code`, `plan` and `status` return 10 for pending changes. Status also counts script checks and operation attempts that need attention. Apply logs the commands it runs after you approve pending changes.
12. **Name the next human step.** Show the exact command to run.
13. **Start small.** The tuning switch adds a 4 GiB swap file when no swap is active, the swap paths are free and `/` has at least 8 GiB available. Its sysctl file sets swappiness to 10.
14. **Terminal first.** Use Bash, Neovim with the LazyVim starter, ripgrep (`rg`), fd, fzf, jq, Git and Rex. The developer runs a personal Rex server on demand.
15. **Show the evidence.** State the limits and when behavior was last verified.

## What v1 must prove

- A documented path from a fresh VM to a working non-root SSH shell on disposable DigitalOcean and Hetzner instances.
- An unchanged configuration can be reapplied without unexpected changes. Interrupted work can be recovered without reinstalling the OS.
- Existing keys and unmanaged files are preserved. The default setup opens no new public listeners.
- With lingering enabled, the same Rex shell and its running jobs survive the last developer logout. Confirm this by reconnecting from a client. After a reboot, expect only services configured to restart.
- At least one documented end-to-end restore onto a fresh host passes before migration support is claimed.

## Design influences and non-goals

Omarchy informs the curated defaults and NixOS informs the explicit configuration. Outpost focuses on the developer's machine itself. Coder and DevPod are reference points for workspaces, and Coolify is a reference point for deployment. These references carry no feature-parity commitment.

Desktop and dashboard interfaces, Kubernetes, a platform-as-a-service, fleet management, multi-tenancy, provider-specific provisioning, and OS replacement are outside v1. Normal development does not require containers or model hosting. Whole system rollback is outside the project's guarantees.
