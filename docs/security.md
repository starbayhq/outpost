# Security and trust

Starbay Outpost runs administrative tasks as root on a server you control. You review the plan and decide which changes to authorize. Use the developer account for day-to-day work. Outpost never grants that account sudo. To report a problem, follow the [security policy](../SECURITY.md).

## What it protects against

Outpost guards against untrusted inputs, changed downloads, redirection through the developer’s home, secret values in output and overlapping applies. Stock apply preserves existing files, with the opted-in Bash PATH block and UFW’s own rule and state writes as exceptions. Custom builds can update files their components own. The `secret` command can rotate a root-only secret file. On upgrade, `install.sh` replaces its own `/opt/outpost/current` link after checking that it names an installed release. [Managed files](#managed-files) · [Secret storage](#secret-storage)

## What it does not protect against

- A compromised root account, provider, console or build machine.
- An upstream release that was malicious when pinned. A matching checksum only confirms you received the pinned bytes.
- Packages from the configured apt sources. Apt verifies them with the host’s keys. The Docker and Tailscale switches each add the vendor’s source, and apt verifies those packages with the vendor key embedded in Outpost. A trusted signature does not guarantee the software is safe. Package maintainer scripts run as root, and Tailscale’s daemon runs as root.
- Tools and agents the developer runs. They can read what the developer can read.
- Network exposure beyond the configured policy. The operator reviews the opted-in SSH and firewall changes and verifies reachability after apply. [Host baseline](baseline.md) · [Operations](operations.md#apply-the-host-baseline)
- Code compiled into a custom binary. Its author controls which files it manages and which programs it authorizes. Review the code and its planned changes before running it as root. [Build on Outpost](build-on-outpost.md)
- Unsigned release archives. Verify each one against a checksum you trust.

## What runs as root

`init`, `apply`, `upgrade TOOL --yes`, `secret` and `run` require root to write. `info`, `doctor`, `plan` and `status` are read-only under the check author contract, and tests check framework writes with a recording fake. Programs use fixed argument vectors and a fixed environment. The default working directory is `/`. Declared developer commands start in the developer’s home. Captured stdout and stderr are limited to 8 MiB each.

| Program | Purpose | Time limit |
| --- | --- | --- |
| `/usr/sbin/useradd` | Create the developer | 1 minute |
| `/usr/bin/apt-get --error-on=any update` | Refresh package lists | 15 minutes |
| `/usr/bin/apt-get install -o DPkg::Lock::Timeout=300 --assume-yes --no-install-recommends --no-remove --` | Install missing packages | 30 minutes |
| `/usr/bin/tar`, `/usr/bin/gzip` | Unpack a verified download | 10 minutes with the download |
| `/usr/sbin/runuser` with the fixed home-operation vectors | Read or write as the developer through `DevQuery` or `DevRun` | 15 seconds |
| `/usr/sbin/runuser` with `/usr/bin/gnuenv -i -C HOME` and a declared vector | Custom builds can run a command as the developer through `DevExecute` | Positive timeout supplied by the resource |
| `/usr/sbin/modprobe nf_tables` | With `docker.rootless`, load the module the rootless setup needs | 1 minute |
| `/usr/sbin/sshd -T -C user=root` with the four planned settings as `-o` options | With `baseline.ssh`, check the projected settings before the drop-in is written. This is a query | 15 seconds |
| `/usr/bin/systemctl try-reload-or-restart ssh.service` | With `baseline.ssh`, load the new drop-in | 1 minute |
| `/usr/sbin/ufw allow PORT/tcp`, `/usr/sbin/ufw --force enable` | With `baseline.firewall`, allow the SSH ports, then turn the firewall on | 1 minute each |
| `/usr/sbin/mkswap --file --size 4G /swapfile` | With `baseline.tuning`, create the swap file | 5 minutes |
| `/usr/bin/systemctl enable --now swapfile.swap` | With `baseline.tuning`, turn the swap file on now and at boot | 1 minute |
| `/usr/sbin/sysctl -e -p /etc/sysctl.d/60-outpost.conf` | With `baseline.tuning`, load the kernel settings | 1 minute |

At its limit a command is stopped and reported as failed. `useradd`, `apt-get install` and `ufw` are reported as failed too, but Outpost [waits for them to finish](cli.md#apply) because stopping them partway could break the host.

Components reach the host through `internal/system`. Built-ins use fixed allowlists, component predicates and exact follow-up commands declared on files. `getent -- passwd`, `tar` and `gzip` are fixed vectors built inside `internal/system`. Custom builds can declare exact root and developer vectors on resources. Commands declared for root may use `ExecuteContext`. Those declared for the developer may use `DevExecute`. A developer declaration alone grants no root execution, and a root declaration alone grants no developer execution. Policy lasts for one plan, apply, status or run invocation, and a matching vector is still subject to the execution method’s privilege checks. [Command admission](build-on-outpost.md#command-admission)

`info` checks the verified executable and configuration before querying jobs. Only `JobHelper` or `AgentHelper` at the job path enables the fixed `/usr/local/bin/outpost-job list --json` query. A matching filename alone never enables execution. Outpost requires the exact compiled file and mode under trusted parents, a regular developer identity and a root or developer caller. It runs as that developer, with a 15-second limit. The helper author must keep that command observational.

The developer controls the user manager. Outpost displays validated job names, IDs and states, optional numeric measurements and known failure reasons with bounded exit codes or signals. It excludes command lines, logs and diagnostic text. Capability names come from the verified build. For [maintenance](cli.md#before-maintenance), Outpost reads the reboot indicator and, where configured, the developer’s T3 agent slice population. It reads no conversations. These observations never authorize a machine change or cancellation.

`doctor` measures fixed filesystem paths and reads host counters from `/proc/meminfo`, `/proc/vmstat`, `/proc/pressure/` and `/proc/sys/fs/inotify/`. It asks systemd for `NFailedUnits` without collecting unit names. These checks collect no command lines, kernel logs or project filenames. For enabled UFW with suitable defaults, a root inspection checks `/sys/module/nf_tables` before requesting `/usr/sbin/nft --json list chains`. If the `nft` executable is missing, Outpost queries `/usr/sbin/iptables-nft-save` and `/usr/sbin/ip6tables-nft-save` [without a table argument](https://manpages.debian.org/trixie/iptables/iptables-save.8.en.html) to avoid loading modules. This fallback reads bounded rule dumps in memory, which can include addresses and comments. Outpost reports only the two INPUT policies. Only `doctor --updates` asks APT for candidate packages. Its [fixed arguments](../internal/system/apt.go) disable locks and on-disk package caches.

## Trust checks

Before `apply`, `upgrade TOOL --yes`, `secret` or `run` can write, the command requires Ubuntu 26.04 from `/etc/os-release`, an amd64 or opted-in arm64 dpkg architecture, systemd as PID 1, and effective UID 0. The running executable must still be the same file the process started from. It and every parent directory must be root-owned with group and world write bits clear. The configuration must pass the same check after its links are resolved, and the command reads that resolved path. `secret` also completes these checks and validates the configuration before reading stdin. `doctor` only warns about an untrusted configuration.

The same ownership rule is checked before Outpost writes to `/var/lib/outpost`, `/opt/outpost`, `/usr/local/bin`, `/home` for a new account, and `/etc/outpost` for `init`. The Docker and Tailscale switches add `/etc/systemd/system`, `/etc/modules-load.d`, `/etc/apt/sources.list.d`, `/etc/apt/apt.conf.d` and `/var/lib/systemd/linger`.

## Machine claims

A build using [`outpost.MainForMachine`](build-on-outpost.md#bind-a-build-to-a-machine) checks the machine before command dispatch, with exceptions for help, version and compiled operation discovery. The directories `/` and `/etc` must be root:root `0755`. Both identity files must be regular, single-link, root:root files. The claim at `/etc/outpost-machine` requires `0644`. The system ID at `/etc/machine-id` accepts `0444` or `0644`. Outpost refuses links, malformed IDs, the all-zero ID and any mismatch. A valid ID has 32 lowercase hexadecimal digits and one LF.

Outpost remembers the initial ID for the invocation. It checks again after reading secret input and before storage, after confirming pending apply work, and under the lock before a named operation or pending tool upgrade. The check catches an accidental target mismatch. A privileged operator can change both files, and a cloned disk can carry both. Independently authenticate the SSH destination and pin the intended system ID before transferring a binary or secret.

## Managed files

Use `OwnedFile` for paths a custom component owns. It can create missing parent directories at `0755` under trusted ancestors. The destination must be a lexically normalized absolute path. A symlink, directory, non-root owner or group, or multiply linked file is preserved. A regular root:root file with one link is eligible for replacement when contents or mode differ. Reserve the path for that component and keep it separate from the installed Outpost binary. File metadata establishes eligibility for replacement. It cannot identify the program that created the file.

`ValidatedOwnedFile` requires a separate matching candidate under trusted parents and runs a fixed validator before publishing the compiled bytes. Use a read-only validator and keep other privileged writers away from both paths.

Publication uses a temporary file in the destination directory. The writer sets its root:root ownership and mode, syncs it, and renames it into place. Apply checks the planned action for each path again before publication. A script and its companion check share one row, but approval for one file cannot authorize a change to the other. An unplanned replacement or a missing replacement target requires a new plan. Fresh creates use exclusive publication. Replacement checks that the destination still names the same eligible file immediately before rename. File modes can use the bits in `0755`, and `OwnedFile` defaults to `0644`. Desired content is limited to 8 MiB. An eligible existing file above the inspection limit is treated as different and can be replaced. [File resource and recovery](architecture.md#resources)

## Secret storage

`secret NAME` stores the exact bytes from protected stdin at `/etc/outpost/secrets/NAME` as root:root `0600`. It uses the same trusted-parent and atomic publication checks. The file is protected by filesystem permissions. Use a protected input file or secure pipe, with the value kept out of command arguments and an echoing terminal. [Usage and exit codes](cli.md#secret)

The command takes no apply lock, opens no command log and runs no storage subprocess. The value stays out of diagnostics and call traces. An input read failure reports a generic message. Component authors should keep secret bytes out of `Inspect`, command vectors and diagnostics. The webapp probe checks file and parent metadata without reading the bytes. [Webapp example](build-on-outpost.md#webapp-walkthrough)

## Compiled scripts

Trust the custom binary and the code it compiles in. Apply installs the declared script and check bodies as root:root `0755` owned files under trusted parents. The child starts from a fixed absolute path using only the compiled vector. Outpost checks that the installed bytes and metadata match the declaration. An altered owned file needs apply. A foreign entry, including a symlink or a multiply linked file, is preserved and cannot run. Keep the existing access-change opt-ins and the restrictions on downloaded code when writing a script. [Script declarations](build-on-outpost.md#compiled-scripts)

Only compiled actions and probes that run as root receive `OUTPOST_DEVELOPER`. Outpost sets it from the validated `machine.developer` and ignores any caller value. The account may still be absent. Outpost leaves the variable unset for developer scripts, built-in commands, vectors admitted by a component’s `Execute` predicate and owned-file follow-ups.

Stock `info`, `doctor`, `plan` and `status` retain their read-only boundary. Custom probes receive closed stdin. The author must keep checks and their subprocesses observational, silent, bounded and noninteractive. The framework checks admission, trust and identity, and makes no framework writes during inspection. Those checks cannot prove the script’s behavior. Plan and status take no apply lock and write no attempts or logs.

[File-only apply](cli.md#apply) limits the entire pending set under the apply lock to plain replaceable owned files and bound compiled script files. It excludes custom wrappers, validations and follow-ups. The framework binds probes without binding setup actions. A newly installed companion probe can run with its declared privileges. Review the compiled code and the effect of each path. Services can observe new content immediately. The flag provides neither a sandbox nor a rollback.

Setup and operation actions inherit raw stdin, stdout and stderr from the caller. Outpost does not capture, discard or redact those streams. The script author controls prompts, trace messages, output and any processes it launches. Keep secret values and key text out of those streams and out of any timer journal. `run` sends Outpost’s messages to stderr and leaves stdout to the child. `apply` keeps its normal confirmation and progress output. The private run log records only start, the account lookup for a developer script, the fixed command vector and exit metadata. The public last-attempt file contains a timestamp and result. [Run lifecycle](architecture.md#compiled-script-lifecycle)

The timeout and cancellation cover foreground work. Outpost observes the direct child, so the script must wait for the subprocesses it starts and return the operation’s result. A process that escapes the group can outlive the child and the lock. A killed controller can leave a live child and an incomplete attempt. [Run command](cli.md#run)

## Downloads

The default upgrade and initial setup use the version and SHA-256 compiled into Outpost. An explicit `upgrade TOOL --latest` trusts [GitHub release metadata](https://docs.github.com/en/rest/releases/releases#get-the-latest-release) for Codex, GitHub CLI, mise and Tree-sitter, or [Superlogical’s stable release feed](https://blob.superlogical.com/api/releases/rex/stable) for Rex. Outpost fetches that metadata over HTTPS from a fixed endpoint with no redirects, a 30-second timeout and a 2 MiB limit. It accepts only a numeric stable version at least as new as the compiled pin. For the compiled version, both URL and digest must still match the pin.

The lookup must supply the exact package for this architecture at the expected URL with a SHA-256 digest. Outpost derives paths from its compiled layout. For Rex, the URL includes the release commit and the Linux archive name for the host architecture. Outpost checks the downloaded bytes against the digest. This check depends on the publisher’s metadata being trustworthy. It provides no independent signature or attestation verification.

Downloads use HTTPS only, with at most nine redirects that must stay on HTTPS. The response must be HTTP 200 and at most 256 MiB. Download and unpack share a 10-minute limit. The file is hashed as it is written into a new root-only directory, `/opt/outpost/.outpost-*`, and compared with the pinned SHA-256 before anything is unpacked. That directory is removed afterwards, on success or failure.

`tar` runs with `--no-same-owner --no-same-permissions`. Each unpacked entry must be a directory or a regular file with one link and no setuid, setgid or sticky bit. Links and devices are refused, and modes are reset to `0644` or `0755`. The tree moves to `/opt/outpost/<name>-<version>` only if that path is free, then the launchers are linked.

`upgrade TOOL --yes` only switches a single-link root:root symlink to the exact executable layout for that tool. The executable must be a single-link root:root regular file with mode `0755` under trusted directories. Outpost checks the current link and package against its plan and publishes a verified release in a new directory. It rechecks the link target and inode before renaming a temporary symlink over the old launcher. Other privileged writers must stay out of these directories during the switch.

Stock apply and upgrade verify and unpack pinned Workbench tools without executing them. The developer runs those tools with their own privileges. `mise install` and the first `nvim` launch fetch more code, also as the developer.

## Writes in the developer’s home

Outpost checks each path as the developer and rejects components longer than 255 bytes. It tests the home for a symlink first. Within a read-only report it may reuse that negative result for the same account after verifying the root-owned, searchable parent chain again. Checks below the home stay live. Each GNU `test` on a path step verifies a searchable parent directory and rejects a linked child before descent. The policy also admits two fixed same-path access checks for the GitHub App extension.

For a create-only leaf, a report may first try `stat --printf=. PATH` as the developer. Success establishes occupancy without following the final link or reading the contents. After ruling out a child symlink, one fixed `test` expression checks write and search access to the parent and absence of that direct child. A failed test cannot establish safe creation. The Bash PATH edit and apply always use the full checks. Each developer command rechecks the account.

Outpost never writes into the developer’s home directly. It runs fixed GNU coreutils commands as the developer through `/usr/sbin/runuser -u dev -- /usr/bin/gnuenv -i`, with a fixed environment and programs such as `/usr/bin/gnumkdir`. The other allowed commands include `test` with one flag, `cat --`, `mkdir -p --`, `chmod` to `0600`, `0644`, `0700` or `0755`, and `dd of=PATH conv=excl status=none` with content on standard input. The `.bashrc` edit also uses `mkdir -m 0700`, `rmdir` and `mv -T` on a private `~/.outpost-<run id>` stage. Every path must lie inside the home, and the account is looked up again before each command.

The kernel then applies the developer’s own permissions. A link the developer controls cannot redirect a write to a root-owned path, `conv=excl` refuses to overwrite, and new files belong to the developer from the start. When the developer runs `plan` or `status`, the same `test` and `cat` commands run under their own UID.

`DevExecute` requires EUID 0 and a validated account with UID at least 1000. It checks the developer against the current account record and admits only an exact declared vector with a nonempty program that contains no `=` and does not start with `-`. The fixed `runuser` and `gnuenv -i -C HOME` wrapper runs it in the developer’s home with a cleared environment. It sets a fixed `PATH`, locale, `HOME`, `USER` and `XDG_RUNTIME_DIR`. Timeout or cancellation kills the foreground process group. Root commands work the same way, except that [`apt-get install`, `ufw` and `useradd` always finish](cli.md#apply). Processes that start a detached session are outside that guarantee. [Execution internals](architecture.md#running-commands)

## Initial SSH keys

Apply checks the normalized key selection against the reviewed digest immediately before creating the account. Even a substitution with the same type and count requires a new plan. Apply copies keys only into an account it creates in the same run. It never adds keys to an existing account or on a later run. A key file the developer deletes stays deleted.

- The effective SSH settings for the root account from `sshd -T -C user=root` must show `PubkeyAuthentication yes` and `PermitRootLogin` `yes`, `prohibit-password` or `without-password`. `AuthenticationMethods` must accept a public key alone. Any `AllowUsers`, `DenyUsers`, `AllowGroups`, `DenyGroups` or `RevokedKeys` setting needs your review, so Outpost copies nothing.
- For `AuthorizedKeysFile`, Outpost accepts `.ssh/authorized_keys` or `.ssh/authorized_keys2`, each with at most one `/root/` or `%h/` prefix. The home directory of the root account must be root-owned with group and world write bits clear.
- Outpost copies only plain lines with a supported type and a valid key. It accepts LF and CRLF line endings and rejects carriage returns inside the encoded key. It skips lines with options such as `command=` or `from=`, drops comments and copies duplicates only once. It also skips the temporary keys that DigitalOcean’s agent adds for its web console, which end in `dotty_ssh`. The key’s algorithm must appear in `PubkeyAcceptedAlgorithms`. An RSA key needs a SHA-2 signature algorithm and at least `RequiredRSASize` bits. Supported types are `ssh-ed25519`, `ssh-rsa`, `ecdsa-sha2-nistp256`, `-nistp384`, `-nistp521`, `sk-ssh-ed25519@openssh.com` and `sk-ecdsa-sha2-nistp256@openssh.com`.
- Key seeding runs as the developer. A single `mkdir -m 0700` must create `~/.ssh` before Outpost writes `authorized_keys` exclusively and sets it to `0600`. If any entry already occupies `~/.ssh`, seeding stops with manual setup instructions and leaves the entry intact. The plan shows only counts per type.

## Command log and output

Each apply that passes confirmation, or has nothing to confirm, writes one log in `/var/lib/outpost/logs`. It has one line per command vector run after confirmation, queries included, quoted like `["apt-get" "--error-on=any" "update"]`. It never holds command output, exit status, standard input, file contents or downloaded bytes. The plan shows each download URL and SHA-256 separately.

Outpost filters logged command vectors and its own terminal messages. Script actions inherit raw streams. In report text, the filter masks recognized key text, URL user information, authorization and cookie headers, `Bearer` and `Basic` credentials, sensitive assignments and known token formats. Before matching credentials it removes terminal CSI sequences and control characters, retaining newlines, tabs and necessary word boundaries. Treat the filter as a safeguard and keep sensitive data out of report fields. For command logs, Outpost quotes the argument vector. After a recognized standalone sensitive option such as `--api-key`, it replaces the whole quoted value with `[redacted]`, even when the value contains spaces. In an argument that starts with a sensitive name and `=`, such as `--api-key=VALUE`, it replaces everything after the `=`. It then applies the text filter to the full line. TOML syntax errors report only a line number.

## The lock

Apply, confirmed tool upgrades and named runs share an exclusive, nonblocking `flock` on `/var/lib/outpost/lock`. Apply takes it before resource inspection. A competing apply, confirmed upgrade or run exits 4 immediately. The lock file must be a regular, single-link `root:root` file with mode `0600`. Outpost creates it with that ownership even when its effective group is different. The kernel releases the lock on process exit. The file stays in place. By the time apply asks for confirmation it has created `/var/lib/outpost` and the lock file if absent. Declining or lacking a terminal at that point leaves those in place without a log. The lock does not coordinate other apt users. `apt-get install` waits up to 300 seconds for dpkg.

## Supply chain

The [custom installer](build-on-outpost.md#install-a-custom-binary) runs `version` and `version --json` as root on the verified, owner-built executable. It requires a complete report for the supported [target](cli.md#version). Trust the build source, installer and expected digest independently of the upload. The digest detects changed bytes. It cannot establish authorship, the intended machine or the compiled command name. The operator verifies those separately. The installer locks `/opt` and `/usr/local/bin` and takes the Outpost operation lock if it exists. It rejects links, unexpected file modes and untrusted parent directories. It checks the [receipt](build-on-outpost.md#update-and-recover) before replacing the recorded command or its backup.

Dependencies are the Go standard library and `github.com/BurntSushi/toml` v1.6.0. Tool pins and their sources are in the [workbench pins](workbench.md). A test checks the Git blob ID of each embedded starter file. The release builder builds each target twice and requires byte-for-byte matches. [Verify the unsigned archives](testing.md#release-archives) against trusted checksums. CI actions are pinned by commit and have read-only repository access.
