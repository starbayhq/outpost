# Host baseline, private access and containers

Starbay Outpost can change how you log in, which ports accept connections and how the server uses memory. You choose these settings in `/etc/outpost/config.toml`. Review the plan on the server before you confirm any changes.

**Start on a fresh Ubuntu Server 26.04 machine.** Keep your root session and console or rescue access open. When you change SSH or the firewall, test a new connection with the key you intend to use before closing the original session. [Access checks and recovery](operations.md#apply-the-host-baseline)

## Switches

| Key | When omitted | `init` writes | What apply does |
| --- | --- | --- | --- |
| `baseline.ssh` | `false` | `true` | Require root login by key and disable password logins and X11 forwarding in one sshd drop-in |
| `baseline.firewall` | `false` | `true` | Allow the detected SSH ports, then enable `ufw` with a default deny policy for incoming traffic. Existing allow rules still apply |
| `baseline.tuning` | `false` | `true` | Create a 4 GiB swap file and a small sysctl file |
| `baseline.tailscale` | `false` | `false` | Add Tailscale’s signed apt source and install `tailscale`. You connect the machine yourself |
| `docker.rootless` | `false` | `true` | Mask the system Docker units, install Docker from its signed apt source, and prepare rootless mode for the developer |

Omitting a switch keeps it off. The [starter configuration](../examples/minimal.toml) explicitly enables four switches and leaves Tailscale off. When you turn off a switch, Outpost omits those resources from the next plan. It leaves any changes already made in place. The `baseline` and `docker` components follow `workbench`, in that order. Account creation and any eligible initial key seeding come first.

## Shared rules

- **Keep existing files.** Outpost creates missing configuration files with exclusive writes at mode `0644`. It leaves existing entries alone, even if their contents differ. The swap file has a separate creation step. [Tuning](#tuning)
- **Check for vendor conflicts.** Outpost checks for an existing Docker or Tailscale setup and inspects the apt source path each switch would create. A conflicting entry at that path or a recognized setup makes the whole vendor group report `present`. Read the reason to see which work Outpost skipped.
- **Review failed commands.** A failed follow-up stops apply. Once its file exists, Outpost skips that step on later runs. Review the recovery instructions in the error before proceeding.
- **No removal.** Outpost never deletes what it created. The plan prints the undo command for the SSH change.
- **Inspection.** `plan` and `status` show each configured baseline resource. Enabling a switch leaves the set of `doctor` findings unchanged. Those findings include root SSH policy, firewall state, automatic security updates and the reboot flag.

## SSH

Check `/etc/ssh/sshd_config.d/` before enabling this switch. Files with different names can both take effect. Outpost leaves other drop-ins in place. If another tool manages SSH policy, stop and review the effective settings before proceeding.

- **Inspect.** If `/etc/ssh/sshd_config.d/10-outpost.conf` is absent, Outpost checks the current settings and keys. `PermitRootLogin` must allow key access, public-key authentication must be on, and a trusted root key file must contain a plain key that `sshd` accepts on its own. A key with a refused algorithm, a second login step, a `RevokedKeys` list or an `AllowUsers` rule could leave no way in once passwords are off. Outpost repeats the check on the proposed settings before it writes the file. The check cannot cover every `Match` rule or PAM decision, so a second login test is still required. Outpost uses the [initial key checks](security.md#initial-ssh-keys). If they fail, the resource reports present with the reason and leaves SSH unchanged. This preserves a host policy that already forbids root logins. The switch requires a qualifying root key even when an existing developer already has sudo. If the drop-in directory is missing, Outpost leaves SSH unchanged.
- **Apply.** Outpost [checks the proposed settings](#command-vectors) with `sshd`. The query must exit 0 and report public-key logins enabled. Outpost then creates the drop-in with `PermitRootLogin prohibit-password`, `PasswordAuthentication no`, `KbdInteractiveAuthentication no` and `X11Forwarding no` on separate lines. It reloads SSH with `systemctl try-reload-or-restart ssh.service`. The stock unit validates the configuration before it reloads, and an inactive service stays inactive.
- **Verify.** An earlier setting can override the drop-in. After a successful reload, Outpost runs `sshd -T -C user=root`. All four settings must match and `PubkeyAuthentication` must be `yes`. Outpost accepts both `prohibit-password` and `without-password` for `PermitRootLogin`. This checks the configuration for root. A new login still needs a separate test.
- **Review.** When run as root, `plan`, `status` and `apply` repeat this check if the existing drop-in matches. A failed query, a missing setting or a mismatch stops inspection with an error. A developer sees a reminder to verify as root. Outpost leaves other entries at the path alone and never rewrites the file or retries the reload.
- **Recovery.** The plan tells the operator to keep the session open and test a new login from a second terminal. It prints `rm /etc/ssh/sshd_config.d/10-outpost.conf && systemctl try-reload-or-restart ssh` to undo the change. If reload or verification fails just after creating the file, apply stops and prints the same undo command.

## Firewall

- **Inspect.** Outpost checks for leftover settings, rule files and hooks before installing a missing `ufw` package. It reads trusted, root-owned settings directly without running `ufw status`. It leaves an enabled firewall alone. When Outpost cannot establish the prerequisites for activation, look for a `waiting` row even in compact output. Waiting alone can exit 0.
- **Review.** Outpost requires `DEFAULT_INPUT_POLICY=DROP`, `IPV6=yes`, outbound `ACCEPT`, `MANAGE_BUILTINS=no`, and restrictive forward and application defaults. For a disabled firewall it compares the before and after rules and init hooks to [UFW’s packaged templates](../internal/ufw/config.go). Only plain inbound TCP allows for reviewed SSH ports qualify as saved user rules. After them Outpost accepts only the logging and rate limit lines that UFW 0.36.2 writes. Source restrictions, unrelated rules, unexpected formats and unreadable files require manual review. Never reset a custom firewall to clear the finding.
- **Apply.** Review every port from `sshd -T -C user=root` and the server port from `SSH_CONNECTION` when set. Explicit listener ports must agree with the configured ports. Outpost rechecks the list, settings and saved rules before each `ufw allow PORT/tcp` and before `ufw --force enable`. Each completed rule must be saved for both address families. Outpost checks the resulting configuration. A failure can leave earlier allows in place. Ctrl-C lets a running `ufw` command finish, because stopping it can leave the firewall half loaded. Keep the current session and console access open, then test a separate SSH login.
- **Verify.** `firewall_configured: true` confirms enablement and the checked settings. As root, `doctor` can verify the IPv4 and IPv6 `filter` table INPUT policies using `nft --json list chains` when `nf_tables` is loaded. Without the `nft` executable it reads both [live iptables-nft policies](security.md) instead. Missing or ambiguous evidence gives `unknown`. A [base chain policy](https://wiki.netfilter.org/wiki-nftables/index.php/Configuring_chains) describes the default verdict. Inspect individual allows, provider rules, other network managers and external reachability separately.
- **Test access.** Check every port in the plan. A port published by rootless Docker uses an ordinary listener. Verify from another machine that SSH and any intended public services are reachable, and that private services stay private. Check both address families when available.

## Tuning

- **Swap checks.** Any active entry under the header in `/proc/swaps` means present. Otherwise `/swapfile` and `/etc/systemd/system/swapfile.swap` must both be absent and `/` must have 8 GiB free. An occupied path or too little space is reported as present with the reason.
- **Swap creation.** Outpost runs `mkswap --file --size 4G /swapfile`. The file is opened nonexclusively. Apply re-inspects immediately before the command, leaving a race only with another root process. Outpost creates the unit file with `[Swap]`, `What=/swapfile`, `[Install]` and `WantedBy=swap.target`. It runs `systemctl enable --now swapfile.swap`. The unit lets swap start at boot without editing `/etc/fstab`.
- **Sysctl.** Outpost creates `/etc/sysctl.d/60-outpost.conf` with `vm.swappiness = 10`. It sets `accept_redirects` and `send_redirects` to zero under `net.ipv4.conf.all` and `net.ipv4.conf.default`, and `accept_redirects` to zero under `net.ipv6.conf.all` and `net.ipv6.conf.default`. It loads only this file with `sysctl -e -p`. The `-e` skips keys a host does not have.

## Tailscale

- **Inspect.** While Outpost’s source file is absent, an installed `tailscale` package or the vendor’s own `/etc/apt/sources.list.d/tailscale.list` causes Outpost to report the group as present and leave it alone. Two sources for one repository with different keys would break every `apt-get update`.
- **Apply.** Outpost creates `/etc/apt/sources.list.d/outpost-tailscale.sources`, a deb822 file for `https://pkgs.tailscale.com/stable/ubuntu`, suite `resolute`, component `main`, with the vendor’s public key inline in `Signed-By`. It creates `/etc/apt/apt.conf.d/52outpost-tailscale` with exactly `Unattended-Upgrade::Origins-Pattern { "site=pkgs.tailscale.com"; };` so unattended upgrades can include this stable source when configured. It then installs `tailscale` through apt.
- **Report.** Outpost leaves network enrollment to you. The next step for the operator is `tailscale up --accept-dns=false --accept-routes=false --ssh=false`. The server then can’t look up names in the tailnet. A custom build can add only those with the [tailnet extension](extensions.md#optional-resources). Public SSH stays as the recovery path. The vendor’s daemon runs as root and listens on UDP port 41641.

## Docker

Outpost prepares Docker for rootless use. It masks the system services before installing the vendor packages to prevent a root daemon from starting.

- **Inspect.** Outpost leaves Docker alone if any of the three unit paths holds something other than its mask. If a mask is missing, it also checks for `/usr/bin/docker`, `/usr/bin/containerd`, and the vendor’s `docker.list` or `docker.sources` under `/etc/apt/sources.list.d`. Finding any of them makes the whole component report present.
- **Apply.** Outpost performs these steps in order.
  1. It links `/etc/systemd/system/docker.service`, `docker.socket` and `containerd.service` to `/dev/null`.
  2. It creates `/etc/modules-load.d/outpost-docker.conf` with `nf_tables`, then runs `modprobe nf_tables`. The rootless setup tool refuses to run without that module, and an unprivileged user cannot load it.
  3. It creates `/etc/apt/sources.list.d/outpost-docker.sources` for `https://download.docker.com/linux/ubuntu`, suite `resolute`, component `stable`, with the vendor’s key inline.
  4. It installs `docker-ce`, `docker-ce-cli`, `containerd.io`, `docker-buildx-plugin`, `docker-compose-plugin`, `docker-ce-rootless-extras`, `uidmap` and `slirp4netns`. After refreshing the apt lists and before requesting packages, Outpost verifies that all three mask links still point to `/dev/null`. A missing or changed mask stops the install.
  5. It creates the empty file `/var/lib/systemd/linger/<developer>`, so the developer’s services keep running after logout and start at boot.
- **Report.** With `docker.rootless = true`, the full apply report reminds the developer to finish setup in their own login. If preparation succeeded and rootless setup is still needed, run `dockerd-rootless-setuptool.sh install`. Review any skipped vendor setup first. The stock build neither checks the developer’s rootless setup nor runs the installer. The compact report omits this reminder.
- **Limits.** Outpost adds nobody to the `docker` group. An existing account without a subordinate ID range needs one first. `useradd` adds it for new accounts. Docker packages are not added to automatic updates. CPU set and block I/O limits are not delegated to rootless containers, and Outpost does not change that.

## Command vectors

Outpost checks the projected SSH settings with this query.

```sh
sshd -T -C user=root -o PermitRootLogin=prohibit-password -o PasswordAuthentication=no -o KbdInteractiveAuthentication=no -o X11Forwarding=no
```

The switches admit these command vectors.

- `systemctl try-reload-or-restart ssh.service`
- `ufw allow PORT/tcp`, with PORT a decimal from 1 to 65535, and `ufw --force enable`
- `mkswap --file --size 4G /swapfile` and `systemctl enable --now swapfile.swap`
- `sysctl -e -p /etc/sysctl.d/60-outpost.conf`
- `modprobe nf_tables`

`ufw`, `mkswap`, `sysctl` and `modprobe` live in `/usr/sbin` and are called by absolute path. The sysctl and modules-load files declare their own follow-up commands. The baseline component uses predicates for the other optional commands. Only enabled switches contribute to the [command policy](build-on-outpost.md#command-admission). Package steps reuse `dpkg-query`, `apt-get --error-on=any update` and the existing install vector.

## Check the baseline

Use `starbay-outpost status baseline` if at least one `baseline` switch is on and `starbay-outpost status docker` if you selected Docker. Inspect any skipped or preserved entries even on exit 0. Run `starbay-outpost doctor` as root for the effective root SSH settings and live firewall checks. Verify service behavior separately after a [reboot](operations.md#reboot-and-verify).

The [baseline tests](../internal/components/baseline_test.go) use an in-memory host. The [testing guide](testing.md) explains which checks need a disposable guest.

## References

1. [Canonical Resolute cloud images](https://cloud-images.ubuntu.com/releases/resolute/release/)
2. [SSH inspection and policy checks](../internal/components/baseline.go)
3. [Live firewall policy checks](../internal/doctor/firewall.go)
4. [util-linux mkswap source](https://github.com/util-linux/util-linux/blob/v2.41.3/disk-utils/mkswap.c)
5. [procps sysctl manual](https://manpages.ubuntu.com/manpages/resolute/man8/sysctl.8.html)
6. [Tailscale stable source](https://pkgs.tailscale.com/stable/ubuntu/resolute.tailscale-keyring.list) and [public key](https://pkgs.tailscale.com/stable/ubuntu/resolute.asc)
7. [Docker signed Resolute archive](https://download.docker.com/linux/ubuntu/dists/resolute/InRelease) and [public key](https://download.docker.com/linux/ubuntu/gpg)
8. [Docker rootless mode](https://docs.docker.com/engine/security/rootless/)
