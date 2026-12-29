# Operations and recovery

Start with a fresh Ubuntu Server 26.04 LTS machine on amd64. Starbay Outpost uses a root session for administration and a separate developer login for your work. Keep console or rescue access available until you’ve tested both logins.

[First install](#install-and-upgrade) · [First login](#first-login-as-the-developer) · [Reconnect](#reconnect-to-a-coding-session) · [Check status](#check-status) · [Recover from a failure](#failure-recovery)

## Host sizing

Use these figures as starting estimates. Measure disk, memory and CPU under your workload before settling on a size.

| Workload | vCPU | RAM | Disk |
| --- | --- | --- | --- |
| Terminal and coding tools | 2 | 4 GB | 40–80 GB |
| Containers, several agents and databases | 4 | 8–16 GB | 80–160 GB |

Local model inference and large builds can need substantially different hardware. Optional services have their own resource needs.

## Install and upgrade

Choose one installation path. If you built your own Go module, use the [custom installer](build-on-outpost.md#install-a-custom-binary). For the stock release archive, follow the [quick start](../README.md#quick-start). A fresh install requires an unused launcher path. Stop if another provisioning tool already manages the host. In particular, SSH can read several differently named drop-ins together. Outpost leaves those other files in place.

1. Verify the archive against the trusted SHA-256 from the reviewed Ubuntu build. The installer reads the ELF architecture without running the binary. This alone cannot establish which distribution or release the binary targets.
2. Unpack the archive in a root-controlled directory. The files and every parent directory must be root-owned with no write access for group or others. That rules out `/tmp`.
3. On the server as root, run `./install.sh --dry-run` from the unpacked archive and check the paths. Run `./install.sh` only after you approve the installation. This installs the command. You review the configuration and approve the live plan separately.

The installer requires Ubuntu 26.04, systemd as PID 1 and the correct binary architecture. Arm64 is experimental and needs `--allow-experimental-platform` for the installer and [platform-gated commands](architecture.md#platform-gate). The installer exits 3 on an unsupported platform, 2 for an unknown option or an empty or non-absolute source in `--activate=...`, and 1 for other refusals.

The installer copies the release to `/opt/outpost/<version>`, points `/opt/outpost/current` at it and links `/usr/local/bin/starbay-outpost` to `/opt/outpost/current/bin/starbay-outpost`. It refuses a different entry at that path.

To upgrade Outpost, verify and run the newer release’s installer the same way. It adds the new version, checks that `current` names an installed release with the expected layout, including its notices, and replaces that link with `mv -Tf`. Earlier version directories stay. Reinstalling an identical version preserves an existing active selection. The installer refuses a differing version directory. Installed tools keep their versions. [Bumping a pin](workbench.md#bump-a-pin)

To select an installed version, independently verify its archive. Preview the selection with `./install.sh --dry-run --activate` from the unpacked archive. With approval, run `./install.sh --activate` as root. You can also use `./install.sh --activate=/absolute/source` from a verified installer, where `/absolute/source` is the verified, unpacked release to select. In both cases the installed copy must match exactly. This can finish a switch interrupted after the new version directory was published. It also lets you select an earlier release. Check `starbay-outpost version` afterward.

## First run

In the root session on the new server, check the installed build and preview the configuration.

```sh
starbay-outpost version --json
starbay-outpost init --print --developer dev
```

Choose the account you want. With approval, run `starbay-outpost init --developer dev` to create the file. Read `/etc/outpost/config.toml` and adjust the [switches](cli.md#configuration) before continuing. In particular, review the SSH, firewall and Bash changes. Run `starbay-outpost doctor` and resolve any `fail` finding. Review warnings and unknowns too.

Run `starbay-outpost plan` and [read each proposed change](cli.md#plan-and-status). If `workbench/tool:rex` is pending, check [Rex’s CPU requirements](https://www.superlogical.com/rex/docs/linux/installation) and review [Superlogical’s license](https://www.superlogical.com/terms). The download during apply counts as acceptance.

Apply has no rollback. Only when you approve the work, run `starbay-outpost apply` and confirm the plan it shows. For automation, [bind approval to the reviewed plan ID](cli.md#apply). Save the log path and repeat plan and status. [Verify the developer login](#verify-developer-ssh-access) before closing your original session. If you changed SSH or the firewall, verify a second root login by key as well.

## First login as the developer

Start a fresh developer login after apply. If you opted into the Bash PATH block, this loads it. Run the first checks in your home directory.

1. `mise install` installs Node 26.15.0, as `~/.config/mise/config.toml` selects. Check the version with `mise exec -- node --version`. This works even with the PATH block off. With it on, a new Bash login also finds `node` directly. If Outpost preserved an existing mise configuration, check which runtimes it selects first.
2. If Outpost created the LazyVim starter, open it with `nvim`. The first launch downloads plugins and builds parsers. Allow network access and let it finish before quitting. Use `:checkhealth` to investigate problems.
3. `git config --global --edit` sets the name and email for your commits.
4. With `agents.codex = true`, check `command -v codex` and `codex --version` before signing in yourself with `codex login`. Keep login links and codes out of chat.
5. If Outpost prepared Docker and rootless setup is still needed, run `dockerd-rootless-setuptool.sh install` as the developer. A preserved vendor configuration needs its own review.

The managed launchers for `gh`, `tree-sitter`, `rex` and optional `codex` live in `/usr/local/bin`. Claude Code has a separate [vendor setup](https://code.claude.com/docs/en/setup).

### Reconnect to a coding session

Outpost installs the Rex executable. You run a personal server as the developer and connect from a desktop client over [SSH](https://www.superlogical.com/rex/docs/linux/remote-access). This uses your existing login and opens no additional network port. The Linux `rex` CLI manages sessions but has no interactive attach command.

In a fresh developer login, check the executable and whether systemd keeps your user manager running after you log out.

```sh
command -v rex
rex version
loginctl show-user "$USER" -p Linger
```

Expect `/usr/local/bin/rex` for the managed copy and `Linger=yes`. Without lingering, the last logout can remove the socket and end your sessions. Outpost’s rootless Docker preparation normally creates the linger marker. If lingering is off, ask the operator to review the change. With approval, the operator can run [`loginctl enable-linger dev`](https://manpages.ubuntu.com/manpages/resolute/man1/loginctl.1.html) as root for the chosen account. Recheck the result as the developer.

To start work, run `rex ls` as the developer. It can start your personal Rex server. If you don’t already have a session called `work`, create one in your projects directory.

```sh
rex new work --cwd "$HOME/projects"
```

**On Linux with Wayland**, use [Little Arms](https://github.com/ryanrhughes/little-arms), an independent Rex client available on Omarchy. On your desktop, replace `dev@example.com` with the same account and host you verified in OpenSSH. Confirm that the host key is trusted and your SSH key works without a password prompt. Stop if the host key changes.

```sh
REX_SERVER=ssh://dev@example.com little-arms
```

The `REX_SERVER` setting selects the remote server for this launch. Without it, Little Arms normally opens your local server. Press **Ctrl+Shift+K**, choose `work` and press **Enter**. Close the application window to disconnect. Run the same command and select `work` to return.

To keep the server in the app, save it once on each desktop that has Rex installed. Little Arms and the `rex` command share this list. The check should report `reachable`.

```sh
rex hosts add my-server ssh://dev@example.com
rex hosts check my-server
```

**On macOS**, open [Rex for Mac](https://www.superlogical.com/rex/docs/reference/mac-actions), choose **Add Remote Host…** and enter `ssh://dev@example.com` with your verified account and host. Select `work`. Choose **Disconnect Host…** when you leave. Choose **Connect Host…** and select the same session when you return.

**Check the connection.** Inside `work`, run `echo $$` and `pwd`. Wait for the output, then disconnect without exiting the shell or closing its pane. Reconnect and repeat both commands. The shell PID and working directory should match. Restarting the server or rebooting the machine ends the running shell, even if Rex restores the layout.

## Daily workflow

Use separate SSH logins for administration and daily work. Log in as root to install Outpost and run `apply`. Connect from macOS or Linux as the non-root developer for code, terminals and agents. Outpost grants the developer no sudo. Keep provider console or rescue access. When `apply` creates the developer, verify that login from a second terminal before closing the root session. The optional Tailscale switch installs the package and leaves enrollment to you. Keep public SSH for recovery. [Tailscale setup](baseline.md#tailscale)

For jobs that should resume after reboot, configure systemd or another verified process manager. Commit source to version control and push it to a remote you control, or include uncommitted work in backups. Use SSH local forwarding for private web services.

Monitor disk space and security updates, including whether the host needs a reboot. Schedule reboots and OS maintenance explicitly. A custom build can add an [operation that updates packages](extensions.md#optional-resources). See the [security rules](security.md) before changing access or network policy.

### Check a build host

As the developer, verify the installed build, the current worktree and the tool versions visible in the shell that runs the build. For a task that will outlast a connection, use [Rex](#reconnect-to-a-coding-session) for interactive work or the optional [job helper](extensions.md#developer-jobs) for a foreground command. For parallel tasks, use a distinct worktree, private scratch directory and loopback port per task. Shared Git history and caches still belong to the same account.

Use [`starbay-outpost info --json`](cli.md#info) for the developer’s current jobs and host pressure. Check the [original job ID](extensions.md#resume-a-job) after reconnecting. Run `starbay-outpost doctor --json` before and after a heavy task. Read the [measurements](cli.md#doctor) with the findings.

When supported, use [`outpost-job check --memory-mib 2048 --json`](extensions.md#check-a-job-budget) in the intended session for a 2 GiB job. A `fits` result reserves nothing. [`outpost-job limits`](extensions.md#check-session-limits) shows memory margins, CPU and task constraints and the open-file limit. Otherwise check the live shell’s `ulimit -Sn` for open files. Check `df -h . "${TMPDIR:-/tmp}"` for the actual build paths. Run `df -i` on those paths if file creation fails despite available space. A custom worktree mount or job-specific scratch directory can differ from the paths in the report.

| Symptom | Check first |
| --- | --- |
| Slow builds | Check CPU and I/O stalls. Try fewer parallel workers and compare another sample after a minute |
| A build disappears | Compare OOM counts on the same boot. A rise means a kernel kill occurred somewhere on the host. Check the job result and any user slice memory limits |
| A file watcher stops | Compare inotify limits. Exclude generated directories and find duplicate dev servers before asking for higher limits |
| A preview is unavailable | Use [`outpost-workspace --handoff --port 3000`](../extensions/workspace/README.md#pick-up-another-session) with the expected port. Check for partial results and compare the job ID and checkout. On older helpers, check `outpost-job list` and `outpost-workspace --port 3000` |
| The connection drops during cancellation | [Check the original job](extensions.md#cancel-a-job-or-release-its-result) with `outpost-job status NAME --expect-id ID --json`. Leave any replacement alone. A missing job cannot confirm the work succeeded. |
| A job stops for storage | Inspect free bytes and inodes in the working, home, runtime and temporary directories. [The guard](extensions.md#developer-jobs) samples shared filesystems. Check other writers before retrying |
| A local app needs review | Use a [browser check](extensions.md#headless-browser-checks) for one page or a [private desktop](../extensions/browser/desktop.md) for live control. Pause agent input and screenshots during handoff |

These helpers are optional. The [agent build](agent-vps.md) includes them. Before a rebuild, recover unfinished work with a [Git checkpoint](../extensions/workspace/checkpoint.md) and verify the restored checkout separately.

For a support request, report the build, command exit, relevant findings and measured changes. Keep raw reports private. Avoid paths that identify projects, service output, keys, environment variables and process arguments. Confirm which tests ran, which jobs are still running and who will stop them.

## Check status

Check the installed build with `starbay-outpost version`. In a terminal, run `starbay-outpost status -i`, type `f` and press Enter to see findings. Open a row by number or search with `/mise`. Press Enter on an empty line to go back. Use `r` to refresh and `q` to quit. [All shortcuts](cli.md#interactive-status)

To check just the tools and home files, start with `starbay-outpost status workbench -i`. Now `r` checks only Workbench. If you opened Workbench from the full report, `r` checks the whole machine.

For automation, check `starbay-outpost version --json` for the expected build and supported [status selectors](cli.md#version). Use `starbay-outpost status workbench --exit-code --json` for that component or omit `workbench` for all configured resources. Check `complete` and the scope before reading the [summary](cli.md#json-reports). Exit 10 can mean a previous operation failed even when the current checks pass. Review unmet prerequisites even on exit 0.

## Inspect a named operation

Use the installed binary in the developer session. Check `version` for the expected extra components. The stock build has no named operations. In the [webapp example](build-on-outpost.md#webapp-walkthrough), the following commands show the list, one declaration and the complete machine-readable catalog.

```sh
webapp-outpost operations
webapp-outpost operations webapp/echo
webapp-outpost operations --json
```

Discovery reads the compiled declarations without loading configuration, evaluating guards, invoking scripts or recording an attempt.

On the target, `webapp-outpost status webapp/echo -i` opens the operation guide and its status. For a structured report, use `webapp-outpost status webapp/echo --exit-code --json`. Check that `complete` is true and both `selector` and the one resource ID are `webapp/echo`. If the operation declares a probe, read `check` separately from `last`. A healthy probe can coexist with a failed attempt.

Read the body effect, execution identity, input and output notes, prerequisites and verification steps. Treat `unknown` as unresolved and check the component guide or source. The author supplies these notes. A `read-only` effect applies to the script body alone.

Every [run](cli.md#run) requires a root caller, even when the script runs as the developer. Once it passes preflight and takes the lock, Outpost logs the run and records the attempt before checking the installed script. The child receives the original streams. Get authorization for the exact operation and protect any sensitive streams before invoking it. Afterward, check the exit code and verify the result as documented. A failed or incomplete attempt can leave partial changes. Inspect the current state before retrying.

## Upgrade one Workbench tool

With Codex enabled, preview the newest stable release without changing the installation. Omit `--latest` here and when confirming to target the compiled pin instead.

```sh
starbay-outpost upgrade codex --latest
```

Each `--latest` lookup resolves the release again. Proceed only if the authorization covers the latest release at execution time. In the root session, confirm the upgrade separately.

```sh
starbay-outpost upgrade codex --latest --yes
```

Check `command -v codex` and `codex --version` in the developer session. A user installation earlier on PATH can hide `/usr/local/bin/codex`. An ordinary apply preserves existing tools. The [upgrade command](cli.md#upgrade) accepts one enabled Workbench tool and leaves the previous release on disk.

For Rex, preview with `starbay-outpost upgrade rex --latest`. A confirmed upgrade switches the launcher and leaves any personal server running. As the developer, compare `rex version` with `rex server status` for an active session. The [running server can still use the earlier version](https://www.superlogical.com/rex/docs/linux/upgrading). Save work and arrange downtime before any restart.

If an upgrade fails, inspect the launcher with `readlink /usr/local/bin/codex` before retrying. A failed download or checksum leaves the old link in place. An interruption after publication can leave a new directory with no launcher. Confirm that it is unused and move it aside before retrying. Outpost refuses to reuse an occupied directory, replace a foreign link or downgrade a newer release.

### Restore the previous Codex launcher

If the new executable has a regression, use the two exact paths printed by the completed upgrade. Set `previous` to its source and `current` to its destination. Inspect both with `namei -l`. Proceed only with the original trusted release trees under `/opt/outpost`, owned by root and writable only by root. Check the older executable’s version as the developer. This manual switch affects new invocations and leaves both trees in place.

In a root Bash session, substitute the actual paths before running this example.

```bash
previous=/opt/outpost/codex-0.175.0/bin/codex
current=/opt/outpost/codex-0.177.3/bin/codex
(
  set -eu
  flock -n 9
  cd /usr/local/bin
  test "$(readlink codex)" = "$current"
  test "$(realpath -e "$previous")" = "$previous"
  test "$(stat -c '%u:%g:%a:%h' "$previous")" = 0:0:755:1
  stage=$(mktemp -d .codex-switch.XXXXXXXX)
  ln -s "$previous" "$stage/codex"
  mv -T "$stage/codex" codex
  rmdir "$stage"
) 9</var/lib/outpost/lock
```

Check `codex --version` as the developer afterwards. To return to the retained newer release, verify the same paths and swap the assignments. The switch leaves application data and running processes alone.

## Verify developer SSH access

Keep the current root session and rescue access open. The [account check](architecture.md#account-and-core) gives a manual SSH setup step when it cannot seed a new account or confirm that an existing account’s default key file is nonempty. That file check alone does not establish that sshd uses the file or that the intended key works.

Try a second login first. If that fails and you have approval to add a key, check where sshd actually reads keys.

1. From the root session, identify the intended developer’s effective sshd settings for the second connection. Use the actual user, source address and host context. If the effective file source is nonstandard, confirm its expanded path, ownership and access policy before editing. If the path is unknown, resolve it first. For command-only access, use the administrator’s existing key enrollment process. Writing to the standard file only helps when sshd reads it.
2. Choose the public key for the client you intend to use. From the root session, add only that public key to the confirmed developer source. Preserve all existing entries and restrictions. For the standard developer-owned path, create `.ssh` with mode 0700 when needed and keep `authorized_keys` at 0600. Stop if the path traverses a symlink or ownership is unexpected. For a nonstandard source, retain the ownership and modes its access policy requires.
3. In a second client terminal, run `ssh -o IdentitiesOnly=yes -i KEY dev@example.com`, replacing `KEY` with the local private-key path and using the configured account, host and port. Check the account with `id -un` in that session. Close the original root session only after the developer login works. If it fails, keep root open and review the effective developer settings and the chosen key source.

## Apply the host baseline

- `baseline.ssh` checks the current root SSH settings and requires a qualifying root key before changing the policy. It adds an sshd drop-in with `PermitRootLogin prohibit-password`, `PasswordAuthentication no`, `KbdInteractiveAuthentication no` and `X11Forwarding no`. [SSH design](baseline.md#ssh)
- `baseline.firewall` checks defaults, saved rules and SSH ports before enabling UFW. It preserves an enabled firewall. Resolve a `waiting` result before continuing, even if the command exited successfully. [Firewall design](baseline.md#firewall)
- `baseline.tuning` creates and enables a 4 GiB swap file when swap is absent and the host meets the space and path checks. It sets `vm.swappiness` to `10` and turns off six IPv4 and IPv6 redirect settings. [Tuning design](baseline.md#tuning)

Before applying SSH or firewall changes, review the plan and keep the current root session and provider console or rescue access open. After apply, test a fresh root key login from a second terminal before closing the original session. Test SSH and any services you mean to expose from outside the host over each address family you use. Check that private listeners and published container ports remain inaccessible from outside.

### Undo the SSH change

To undo the SSH change from the retained root session, first verify that `/etc/ssh/sshd_config.d/10-outpost.conf` is the drop-in created by this apply. With approval, use the undo command printed in the plan.

```sh
rm /etc/ssh/sshd_config.d/10-outpost.conf && systemctl try-reload-or-restart ssh
```

Check the effective SSH policy and test another fresh key login. Removing this one drop-in leaves all other SSH configuration in place. With `baseline.ssh` still on and its prerequisites met, the next plan proposes creating the drop-in again. Turn the switch off before the next apply if you want to keep the restored policy.

## Reboot and verify

Check [`info --json` before maintenance](cli.md#before-maintenance). Save the IDs of running jobs, review their output with the developer and arrange for work to finish or be saved. Check active T3 turns, terminals and other services separately. A job ID cannot recover a result after a reboot.

Schedule the reboot yourself and keep console or rescue access available. A pending kernel upgrade can take effect on reboot. Running terminal sessions and manually started listeners end at reboot. Restart any listeners you still need and verify their exposure from outside the host.

After reboot, use a fresh SSH session to run `starbay-outpost status --exit-code`, `starbay-outpost doctor` and `systemctl --failed`. Check the active SSH and UFW policies, swap and sysctl settings. If you enabled rootless Docker, check the developer’s Docker context and service. If you installed Tailscale, verify the intended network state. Inspect any failures before starting another apply.

## Backups

Outpost has no built-in backup or migration command. You’re responsible for copies of the configuration, tool versions, projects, uncommitted work, application and volume data, and any agent state you want to keep. Keep necessary credentials in a separately controlled, encrypted backup.

Use application-consistent exports or dumps. A blind copy of a live database can miss writes. Encrypt off-host backups, protect the repository credentials and recovery key, and define retention. Test a restore on a fresh, isolated machine. Check ownership, integrity and service behavior before trusting a backup. Confirm retention and get approval before pruning any data.

A configuration rebuild recreates the environment. Application data needs a separate restore. [Roadmap](roadmap.md)

## Failure recovery

Keep an independent SSH session and console or rescue access before network changes. Read the [security limits](security.md#what-it-does-not-protect-against) first.

### Logs and the lock

Each apply that reaches the log step prints `Command log: PATH`, even when nothing is pending. Logs are root:root `0640` files in `/var/lib/outpost/logs`, named by UTC start time. `ls -t /var/lib/outpost/logs` lists the newest first. A log lists the commands apply ran, one per line, without their output. The terminal shows the error. Apply keeps every log. Delete old ones by hand. [Log contents](security.md#command-log-and-output)

`/var/lib/outpost/lock` is an empty file. Leave it in place. Deleting it while apply runs would let a second apply start. The lock is released when the apply, confirmed upgrade or named run holding it exits.

### When a command stops

| Exit | Message includes | What to do |
| --- | --- | --- |
| 2 | `Cannot read the configuration` | Run `starbay-outpost init`, or pass a readable `--config` path |
| 2 | A key name, such as `machine.developer:` | Fix every listed key, then run the command again |
| 3 | `Unsupported platform` | Nothing changed. Use Ubuntu 26.04 on amd64 with systemd, or add `--allow-experimental-platform` on arm64 |
| 4 | `Another apply, upgrade or run holds the lock` | Wait for the command holding the lock to finish, then retry |
| 1 | `apply requires the root administration session` | Run apply as root |
| 1 | `apply requires an installed executable` | Install with `install.sh`. Do not run apply from a checkout, `go run` or a home directory |
| 1 | `untrusted configuration:` | The message names a path. Make it `root:root` and remove group and world write access |
| 1 | `confirmation requires a terminal` | Use an interactive SSH session or [review and approve a plan ID](cli.md#apply). Keep `--files-only` for a files-only request |
| 1 | `developer account NAME is missing` | Create the account, or set `machine.create_developer = true` |
| 1 | `the proposed home is occupied` | `/home/NAME` exists without the account. Move it aside or choose another name |
| 1 | `apt-get update failed`, `apt-get install failed` | Read the `E:` lines. Fix the source, network or lock, then run again |
| 1 | `cannot establish installed state` | Repair what `dpkg --audit` reports |
| 1 | `incomplete or unsafe managed installation at DIR` | Inspect the directory and launcher. Move aside only a confirmed incomplete installation, then review a fresh plan |
| 1 | `~/.bashrc edit stopped` | As the developer, check `~/.bashrc`, then remove the named staging directory |

A failed finding makes `doctor` exit 1 and report what needs attention. All codes are in the [CLI reference](cli.md#exit-codes).

### Run apply again

Each apply inspects the machine, shows finished items as `present` and retries pending work. Fix the cause, run `plan`, then `apply`. If a package step was interrupted, check the Apt and dpkg finding in `doctor` first.

If Outpost keeps waiting for `apt-get`, `ufw` or `useradd`, open another root session. Look at the process tree with `ps -ef --forest`, and for packages at `/var/log/apt/term.log` and `/var/log/dpkg.log`. Leave the lock file in place. After an interrupted account creation, check the account and its `authorized_keys` separately, because Outpost may have stopped before it copied the keys.

Some partial changes need manual recovery. A partly seeded `~/.config/nvim` counts as present. Inspect it and move it aside before applying again to reseed it. If key seeding failed after account creation, add the key by hand as the plan describes. Keep the original SSH session open until developer access is verified. If an owned file was published before a follow-up failed, fix the cause and run the reported remaining commands as root in order. [Failure table](architecture.md#failure-and-recovery)

To select an earlier installed Outpost version, use the activation steps under [Install and upgrade](#install-and-upgrade). Package downgrades and whole-machine rollback can be unsafe. Database schema reversals and replacing current data with older snapshots must never happen silently. Verify the recovery procedure and its data impact before relying on it.

## Remove by hand

There is no remove command. This manual checklist covers the stock program and tools. Review it before deleting anything. The project’s automated tests do not exercise removal. Back up your work and verify access through a separate session. Stop any jobs or timers that use the files. Leave the lock in place until all commands have finished.

Review SSH, firewall rules, tuning, Docker, Tailscale and any custom resources separately. Removing the binary leaves those changes in place. Use the developer login for home files and root for system files. Skip any step you haven’t authorized.

1. **Developer home.** As the developer, delete the lines from `# >>> outpost PATH >>>` to `# <<< outpost PATH <<<` in `~/.bashrc`. Remove `~/.codex/AGENTS.md`, `~/.config/mise/config.toml` and `~/.config/nvim` only if you have not made them your own. `~/projects` holds your work.
2. **Tools.** Save your work and close Rex sessions before removing Rex. Check that each launcher points into `/opt/outpost`, then remove the links and directories. Leave out `codex` if it was not installed.

   ```sh
   ls -l /usr/local/bin/mise /usr/local/bin/tree-sitter /usr/local/bin/gh /usr/local/bin/rex /usr/local/bin/codex
   rm /usr/local/bin/mise /usr/local/bin/tree-sitter /usr/local/bin/gh /usr/local/bin/rex /usr/local/bin/codex
   rm -r /opt/outpost/mise-2026.12.6 /opt/outpost/tree-sitter-0.27.2 /opt/outpost/gh-2.106.1 \
     /opt/outpost/rex-1.0.1 /opt/outpost/codex-0.175.0
   ```

3. **fd link.** If `readlink /usr/local/bin/fd` prints `/usr/bin/fdfind`, run `rm /usr/local/bin/fd`.
4. **Packages.** `grep -h '"apt-get" "install"' /var/lib/outpost/logs/*.log` shows the packages apply requested. Apt may have added dependencies. Remove only what nothing else needs, with `apt-get remove NAME`.
5. **Account.** `userdel dev` removes the account and keeps `/home/dev`. **`userdel --remove dev` also deletes `/home/dev`, including repositories and uncommitted work.** Back it up first. `getent group dev` shows a leftover group.
6. **Configuration and state.** Review `/etc/outpost` and `/var/lib/outpost`. They can hold secrets, scripts and operation records as well as configuration and logs. Remove them only if all builds using them have been retired and the contents can be discarded.
7. **Outpost.** Check that `readlink /usr/local/bin/starbay-outpost` prints `/opt/outpost/current/bin/starbay-outpost`, then run `rm /usr/local/bin/starbay-outpost`. Remove `/opt/outpost/current` and each version directory, such as `/opt/outpost/<version>`, then `rmdir /opt/outpost`.

## What Outpost leaves to you

You choose whether to enable the SSH, firewall and tuning switches and verify access after apply. Tailscale enrollment and rootless Docker setup in the developer login are manual. You manage security updates and reboots, backups, disk space, runtimes beyond the seeded Node, sign-ins, Git identity, package upgrades, and removal of old releases and logs. `doctor` reports the host checks it knows. [Roadmap](roadmap.md)
