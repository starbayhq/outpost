# Product and scope

Starbay Outpost gives coding agents a command line and structured reports to set up and operate one developer’s Ubuntu server on their behalf. Projects, tools and jobs stay on that server when the owner disconnects.

## Who it is for

The owner describes the outcome and decides what may change. The agent checks the target and its own permissions, runs the authorized work, verifies the result and reports what is still running or unverified. Personal sign-ins, trust decisions and approval of changes stay with the owner.

The owner can use the same commands directly over SSH from macOS or Linux. [Set up a Rex session](operations.md#reconnect-to-a-coding-session) to return to the same shell with a compatible client. Keep independent backups. An optional [Git checkpoint](../extensions/workspace/checkpoint.md) covers selected work in one checkout. It cannot restore the whole server.

## Product boundaries

The operator creates the machine, supplies SSH keys and retains provider console or rescue access. Outpost configures that host and checks its health on demand. It sends no telemetry and needs no resident process, cloud credentials or provider API. You can use it without Starbay Pilot or any other agent.

The first target is Ubuntu Server 26.04 LTS on amd64. Installation and host changes require systemd as PID 1. [Rex](workbench.md) requires SSE4.2 on amd64. Arm64 is experimental and requires `--allow-experimental-platform` for the installer and commands that check the platform. Other platforms are outside v1. [Platform gate](architecture.md#platform-gate) · [Roadmap](roadmap.md)

## Intended workflow

You can [ask an agent](../README.md#ask-an-agent) to prepare a private build before you rent a machine. It keeps machine details in a private repository, tests your choices locally and shows what it proposes. Choose the [agent VPS build](agent-vps.md) for supervised jobs and previews. The [personal starter](../examples/personal/README.md) also has two smaller examples. With verified access and approval to install, the agent can then inspect the live root plan. It keeps the plan ID for [approved changes](cli.md#apply) and checks the result. Personal sign-ins and first-time trust decisions stay with you.

For day-to-day work, the agent checks the installed build and relevant `status --json` rows before using a helper. On the [agent VPS build](agent-vps.md), it can identify which checkout owns a preview port, supervise a test job across a disconnect and check the result. It leaves other sessions alone. If someone needs to take over a window, the agent pauses input and waits for control to return.

For a stock installation from the terminal, follow these steps.

1. Provision Ubuntu, retain rescue access and log in as root over SSH. Keep that session open until the developer login is verified.
2. Build the release archives from a local checkout. Verify the checksum of the archive for your server's architecture before running its offline installer. [Quick start](../README.md#quick-start)
3. Run `init` to prepare the TOML configuration. On a root-only host it selects `dev` by default and sets `machine.create_developer = true` for the missing account. Review that setting before proceeding.
4. Run `plan` and review the developer setup, tools and proposed changes to SSH, the firewall and other host settings. Run `apply` as root and confirm the plan. If opted in, it creates the missing account and seeds qualifying plain public keys from root's configured files. It grants no sudo.
5. In a second terminal, verify that you can log in as the developer. If apply changed SSH or the firewall, also test a fresh root key login before closing the original session. Run `doctor` as root for the SSH and sudo checks, then start work in the persistent terminal as the developer.
6. Monitor disk and host health. The installer can switch between installed versions. An upgrade from a supported release still needs testing. Whole-machine backup and restore are planned. [Roadmap](roadmap.md)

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
12. **Ask only when needed.** Complete the authorized checks and explain any decision, access or personal interaction still required.
13. **Start small.** The tuning switch adds a 4 GiB swap file when no swap is active, the swap paths are free and `/` has at least 8 GiB available. Its sysctl file sets swappiness to 10.
14. **Use the same tools for agents and people.** Agents can use direct commands and JSON reports without a terminal. For interactive work, use Bash, Neovim with the LazyVim starter and a personal Rex server on demand.
15. **Show the evidence.** State the limits and when behavior was last verified.

## What v1 must prove

- A documented path from a fresh VM to a working non-root SSH shell on disposable DigitalOcean and Hetzner instances.
- A fresh agent can tell which helpers are installed, continue a job after reconnecting and verify the result without taking over another session.
- An unchanged configuration can be reapplied without unexpected changes. Interrupted work can be recovered without reinstalling the OS.
- Existing keys and unmanaged files are preserved. The default setup opens no new public listeners.
- With lingering enabled, the same Rex shell and its running jobs survive the last developer logout. Confirm this by reconnecting from a client. After a reboot, expect only services configured to restart.
- At least one documented end-to-end restore onto a fresh host passes before migration support is claimed.

## Design influences and non-goals

Omarchy informs the curated defaults and NixOS informs the explicit configuration. Outpost focuses on the developer's machine itself. Coder and DevPod are reference points for workspaces, and Coolify is a reference point for deployment. These references carry no feature-parity commitment.

The optional [agent build](agent-vps.md) can run a temporary desktop for one developer to share a local application with an agent. Outpost’s own desktop or dashboard interface, Kubernetes, a platform-as-a-service, fleet management, multi-tenancy, provider-specific provisioning, and OS replacement are outside v1. Normal development does not require containers or model hosting. Whole system rollback is outside the project's guarantees.
