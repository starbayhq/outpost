# Design decisions

Starbay Outpost follows the engineering decisions below. **Owner** marks a product choice made by the owner. **Reviewed** marks an approved design. **Adopted** marks an implementation choice that remains open to review.

## Product

| Decision | Status | Rationale |
|---|---|---|
| The name is Starbay Outpost | Owner | An outpost is a base away from home. The [satellite](../branding/README.md) represents the server where your work continues. |
| Ubuntu is the base | Owner | A stable, conventional cloud foundation |
| Ubuntu Server 26.04 LTS only in v1 | Adopted | One OS keeps testing honest |
| Single user, SSH first, any provider | Owner | It is a personal, persistent development machine |
| Work independently of Starbay Pilot | Adopted | You can run the CLI yourself or use any coding agent that can follow the [operator guide](../.agents/skills/starbay-outpost/SKILL.md). |
| MIT license for the code | Owner | Keep the copyright line in `LICENSE` and distribute the embedded starter’s [license and attribution](../THIRD-PARTY-NOTICES.md). |
| Use `starbay-outpost` for the CLI | Owner | The skill, release archive prefix and signature namespace use the same name. The repository is `starbayhq/outpost`, the Go module is `github.com/starbayhq/outpost` and the public package is `outpost`. The intended site is `outpost.starbayhq.com`. |
| Keep host paths independent of the executable name | Owner | Stock and custom builds share `/etc/outpost`, `/var/lib/outpost` and `/opt/outpost`. A different command name does not isolate the [files on a host](architecture.md#host-footprint). |
| Start on a fresh machine | Owner | Outpost has no migration step or compatibility aliases. Configuration, installation receipts and SSH drop-ins can coexist with another tool’s files. Do not infer ownership, migrate data or remove those files. Check the [effective SSH policy](baseline.md#ssh) before changing access. |
| Verify every release and custom build | Adopted | A stock release includes the notices. A custom installation requires a complete target report and a consistent receipt. Publish the backup and receipt before the command so a retry can recognize an interrupted update. |

## Core and Workbench

| Decision | Status | Rationale |
| --- | --- | --- |
| Offer JSON for inspection and operation discovery | Adopted | Agents can distinguish pending work, unavailable checks and incomplete attempts without parsing terminal prose. [Schema 1](cli.md#json-reports) covers `version`, `doctor`, `plan`, `status` and `operations`. Discovery avoids the attempt record created by `run`. |
| Bind access inputs to review | Adopted | Initial account creation commits to the normalized eligible SSH keys without exposing them. Firewall activation uses only the reviewed SSH ports. Both require a new plan on drift. |
| Check a reviewed plan under the apply lock | Adopted | A noninteractive agent can carry the pending scope from review to [apply](cli.md#apply) without a saved plan file or an open prompt. The ID detects drift. Authorization stays with the operator. |
| Limit file-only approval to a complete eligible plan | Adopted | A replacement can change a setup check. Keep probes available, leave the setup action unbound and stop on any other pending work. [Apply](cli.md#apply) |
| Keep package candidate checks opt-in | Adopted | `doctor --updates` consults local APT lists. Routine inspection avoids loading the package index. [Doctor](cli.md#doctor) |
| Offer compact terminal reports | Adopted | Keep full reports by default so operators can review preserved items and manual steps. The optional shorter report keeps replacements and failures visible and checks progress output before every change. [CLI](cli.md#compact-reports) |
| Upgrade one managed Workbench tool explicitly | Adopted | Ordinary apply keeps existing installations. `upgrade TOOL` previews the compiled pin and `--yes` switches a verified launcher under the existing lock. Keeping the old tree avoids overwriting running code. [CLI](cli.md#upgrade) |
| Resolve a newer release on request | Adopted | `upgrade TOOL --latest` uses fixed publisher metadata to pin a stable version and SHA-256 for one invocation. This keeps setup reproducible and lets the operator update an installed tool without shipping another Outpost binary. [Trust boundary](security.md#downloads) |
| Mask the whole value of a sensitive option | Reviewed | Mask the complete next quoted value, or everything after the `=` in one argument, including spaces, before applying the ordinary text filter to the line. Execution receives the original argument vector. [Command log and output](security.md#command-log-and-output) |
| Expose the component API in Go | Owner | Authors call `outpost.Main` with ordered component factories and use the constructors in [Build on Outpost](build-on-outpost.md). Local resource IDs are prefixed with the component name |
| Extensions own their command predicates | Owner | A custom build admits only the exact query and execute vectors its predicates accept, for one invocation. The stock binary stays closed to them |
| The installer may repoint its own `current` link | Reviewed | On upgrade `install.sh` replaces `/opt/outpost/current` after checking that it names an installed release. The link is the installer's own pointer, so the create-only rule for the operator's files does not cover it |
| Install owner-built binaries separately | Adopted | [The custom installer](build-on-outpost.md#install-a-custom-binary) takes one trusted digest and one binary on stdin. A receipt protects existing files and permits retry after an interrupted switch. The caller owns target identity, transport and any later apply |
| Developer commands call GNU coreutils by their `gnu` names | Adopted | Ubuntu 26.04 ships both GNU and Rust coreutils, and either can provide `mv` or `test`. `/usr/bin/gnu<name>` is always the GNU tool, so the fixed vectors behave the same on every host |
| Fix the umask at `022` | Reviewed | A restrictive mask left a tool directory unreadable to the developer. A fixed mask makes creation modes independent of the caller's shell |
| Print the exact starter or refuse the preview | Reviewed | Operators can redirect `init --print` into a configuration file. If redaction would alter that file, exit 2 with an explanation on stderr and leave stdout empty. [Starter configuration](cli.md#init) |
| Ignore hangup during apply | Reviewed | Apply ignores `SIGHUP` and `SIGPIPE`. Ctrl-C or `SIGTERM` cancels the run. A child can still fail on disconnected I/O. If progress output fails, apply stops. Reconnect and inspect the machine before retrying. |
| Count only root keys that sshd accepts alone | Adopted | The SSH baseline turns passwords off, so a key that `sshd` ignores must not count as a way in. An unknown setting, a revocation list or a user or group rule leaves SSH unchanged. [Key checks](security.md#initial-ssh-keys) |

See [architecture](architecture.md), [CLI](cli.md), and [workbench pins](workbench.md).

## Build on Outpost

| Decision | Status | Rationale |
| --- | --- | --- |
| Require one owner per declared file path | Adopted | Competing writers can alternate contents on successive applies. Reject duplicate declarations before inspection, including guarded files. A validated replacement checks a separate staged candidate before publishing compiled content. |
| Validate TOML and declarations without a host | Adopted | [ValidateConfig](build-on-outpost.md#validate-a-configuration-locally) lets machine repositories test their actual file and both factory passes without simulating a doctor report. The CLI and the test share catalog checks. |
| Bind custom builds to an existing machine claim | Adopted | [MainForMachine](build-on-outpost.md#bind-a-build-to-a-machine) checks the claim before built-ins, operations and secret input. A guard on an extra resource would cover only commands that inspect that resource. Claim creation stays with the provisioning owner. |
| Show unmet prerequisites separately | Adopted | [WaitFor](cli.md#plan-and-status) distinguishes a blocked resource from an optional skip without scheduling work outside the confirmed plan. Existing guards keep their reporting and exit codes. |
| Offer single-repository GitHub App access as a recipe | Adopted | [The recipe](recipes.md#github-app-access) keeps repository policy in each build and leaves credential handling out of the stock binary. The operator controls key installation, checkout approval and access verification separately. |
| Update dv only by explicit developer operation | Adopted | [discourse-dev/update-dv](recipes.md#dv-and-mise) follows [Outpost’s release metadata checks](security.md#downloads) and uses the reviewed mise verifier. It publishes a verified version directory exclusively and checks a temporary copy of the accepted configuration against the real installation and PATH offline. Rechecking the live pin and replacing it last keeps the previous selection usable until the switch. Retry accepts an inactive directory only after comparison with a fresh verified download. Real mise resolution and interruption still need a guest. |
| Install the pinned dv CLI independently of Docker | Adopted | [discourse-dev/dv](recipes.md#dv-and-mise) stages one [explicit tool request](https://github.com/jdx/mise/blob/v2026.12.6/src/cli/install.rs#L655-L687) because mise can reuse or [clear a version directory](https://github.com/jdx/mise/blob/v2026.12.6/src/backend/mod.rs#L3714-L3729). The GitHub backend [checks the pinned archive before extraction](https://github.com/jdx/mise/blob/v2026.12.6/src/backend/github.rs#L2771-L2882). Linux `renameat2` with `RENAME_NOREPLACE` publishes single-link files. A pending copy of the pin survives interruption until resolution succeeds, even with an existing shim. The probe uses the [Linux install layout](https://github.com/jdx/mise/blob/v2026.12.6/src/toolset/tool_version.rs#L824-L841), [tool directory name](https://github.com/jdx/mise/blob/v2026.12.6/src/backend/mod.rs#L10205-L10215) and [dv release layout and version fields](https://github.com/discourse/dv/blob/v1.0.116/.goreleaser.yml#L2-L27) to check the CLI without running mise. The developer controls both the pin and executable. Live verification needs a disposable guest. |
| Keep the user manager in an optional recipe | Adopted | [user-manager/enable](../recipes/usermanager) requires a local developer so the probe can read `/etc/passwd` without activating NSS services. Inspection rejects NSS-only accounts, requires Outpost’s name and [reverse UID lookup](https://github.com/systemd/systemd/blob/v259.5/src/login/logind-dbus.c#L1630-L1666) to agree with the local account and refuses an unreadable or nonregular linger entry. On [Ubuntu 26.04](https://packages.ubuntu.com/resolute/amd64/systemd), systemd 259.5 derives [linger from a marker](https://github.com/systemd/systemd/blob/v259.5/src/login/logind-user.c#L662-L682). Inspection checks that file and [lists units in memory](https://www.freedesktop.org/software/systemd/man/259/systemctl.html). Calling `loginctl show-user` can [activate logind](https://github.com/systemd/systemd/blob/v259.5/src/login/org.freedesktop.login1.service) and [fail before login](https://github.com/systemd/systemd/blob/v259.5/src/login/logind-dbus.c#L202-L205). Setup [enables linger](https://www.freedesktop.org/software/systemd/man/259/loginctl.html) for boot without login and starts [`user@UID.service`](https://www.freedesktop.org/software/systemd/man/259/user@.service.html) even when stock provisioning already seeded the marker. No-login and reboot checks still need a disposable guest. |
| Check component order in custom builds | Adopted | Extra components name their prerequisites in `Requires`. Authors can catch missing or misplaced components locally with `version` while keeping control of the order passed to `outpost.Main`. [Component order](build-on-outpost.md#component-order) |
| Select the CLI name at build time | Adopted | Custom builds default to `starbay-outpost`. A linker override lets an author keep the stock launcher and use a distinct name consistently in help, diagnostics and generated units. Configuration and state stay shared. [Command name](build-on-outpost.md#choose-the-command-name) |
| Let custom builds update their own files | Adopted | `OwnedFile` plans content and mode changes at an explicit path and protects foreign occupants. It publishes atomically and reports failed and unrun follow-ups for manual recovery. Stock `RootFile` stays create-only. [File resources](architecture.md#resources) |
| Recheck owned-file replacement for each pending row | Reviewed | Apply requires a fresh plan if a still-pending row first needs a replacement at recheck. A script body and its companion check share one row. Fresh creates use exclusive publication. [Managed files](security.md#managed-files) |
| Limit a reviewed change to its files and direct package names | Adopted | Refines the earlier per-row check. Keep the intended action for each path, including the body and check of one script. A replacement can never authorize a different write. Package requests can shrink as dependencies arrive. Recheck them after refreshing apt lists. [Apply](cli.md#apply) |
| Admit exact vectors separately for root and developer | Adopted | Compiled resources declare their vectors, including owned-file follow-ups. Declarations stay local to the invocation and survive resource wrappers. Developer execution uses the validated account, a fixed environment and an isolated foreground process group. Existing component predicates still apply. [Command admission](build-on-outpost.md#command-admission) |
| Store secrets through `secret NAME` | Adopted | Operators supply protected stdin through the standard CLI after trust checks. Outpost stores the exact bytes in a `0600` file without an apply lock or command log. Extension guards can treat the absence of a secret as a reason to skip. [Secret command](cli.md#secret) · [Webapp secret check](build-on-outpost.md#webapp-walkthrough) |
| Keep rootless Docker setup separate from resource limits | Adopted | The optional [rootless-docker recipe](recipes.md#rootless-docker) requires user-manager and stock Docker preparation. It plans context selection, installs only when the user unit and rootless context are absent and resumes from a recognized user unit. Missing cgroup controls need operator attention in status. Reinstalling Docker would not repair delegation. |
| Check the system unit before querying the user manager | Adopted | A stale socket can outlive the user manager. [Rootless Docker](recipes.md#rootless-docker) leaves setup pending so the manager step can run. The Docker socket can appear before the daemon is ready, so only setup waits for the verified unit’s start job. |
| Update packages through an optional recipe | Adopted | `doctor --updates` reports pending packages but Outpost had no operation to install them. [aptupdate](recipes.md#optional-resources) runs only on request and removes nothing, so a held-back package waits for the operator. A transient unit keeps dpkg running after a lost session or an expired deadline. |

## Compiled scripts and line accounting

| Decision | Status | Rationale |
| --- | --- | --- |
| Inspect one compiled script by exact ID | Adopted | A single [status](cli.md#plan-and-status) request can check an operation after a failure without running every probe. JSON marks the scope with `selector`. Catalog validation, plan and apply still cover the full build. |
| Require the same script catalog in both factory passes | Adopted | Matching IDs and declarations keep `run --help` consistent with the operations available after configuration loads. Authors can still skip optional work with a configuration-dependent `Unless` guard. [Compiled scripts](build-on-outpost.md#compiled-scripts) |
| Pass the configured developer name to root scripts | Adopted | A compiled action or probe that runs as root reads `machine.developer` from `OUTPOST_DEVELOPER`. The same body works across accounts and command names. The environment keeps the logged vector fixed and lets a probe run before account creation. [Compiled scripts](build-on-outpost.md#compiled-scripts) |
| Account for Go lines by requirement | Owner | Require a named requirement for every non-test line. Estimate, measure and report each piece, excluding embedded seeds, pin data and test helpers. Explain variances greater than 20%. The maintainer rejects unnecessary code at any size. Estimate the update path separately. [Counting rule](../CONTRIBUTING.md#run-the-checks) |
| Allow scripts declared in compiled extensions | Reviewed | Setup, operation and check declarations own fixed script files and use reviewed vectors. Checks are observational by author contract. Stock inspection retains its existing read-only boundary. [Build on Outpost](build-on-outpost.md#compiled-scripts) |
| Dispatch named operations through the installed custom binary | Reviewed | An operator or timer calls `run COMPONENT/NAME`. It shares apply's lock and trust gates, passes the child raw streams and stores one last-attempt record. [Run command](cli.md#run) |

## Host baseline

[Check the baseline](baseline.md#check-the-baseline) after changing any of these settings.

| Decision | Status | Rationale |
| --- | --- | --- |
| Print first-login steps only after account, Workbench, baseline or Docker work | Owner | They describe a new server. Repeating them after every extension change hides what the apply did. |
| Use conditional wording for the rootless Docker reminder | Adopted | The developer or a custom build may have completed setup already. The full apply report keeps the reminder tied to `docker.rootless` without probing the developer's Docker configuration. [Docker](baseline.md#docker) |
| Tailscale is an opt-in switch | Owner | The owner approved installing it. `baseline.tailscale` adds the vendor's signed apt source with its key inline, installs the package and lets stable updates install automatically. Outpost never enrols the machine, and `init` writes the switch as false because enrolment needs the owner's account |
| Include rootless Docker in the host baseline | Owner | Outpost masks the system units before installing the packages from the vendor’s signed apt source. It adds nobody to the `docker` group. The developer finishes rootless setup. |
| Use a signed apt source for each vendor | Reviewed | The Docker and Tailscale switches each authorize one source. Apt verifies the signed metadata with the embedded vendor key and checks each package digest. |
| New configurations turn the baseline on | Reviewed | The stock `init` enables SSH, firewall, tuning and rootless Docker. Tailscale starts off. Omitted switches default to false, so each change has an explicit entry in the configuration. |
| The baseline disables no services | Reviewed | ModemManager, udisks2 and multipathd stay as the image ships them. Disabling them saves little and can break a host that uses them |
| The Docker switch loads `nf_tables` | Adopted | The unprivileged rootless setup cannot load this kernel module. The Docker switch adds one modules-load file and one `modprobe` vector. |
| Baseline files are created, never edited | Reviewed | The sshd drop-in, the sysctl file, the swap unit, the apt sources and the linger file are new files at fixed paths. An occupied path is left alone. Swap uses a systemd unit because `/etc/fstab` already exists. The one exception is `ufw`, which rewrites its own rule and state files when the firewall switch enables it |
| Skip a vendor group when its apt source path is occupied | Reviewed | Check the declared source in the vendor's skip predicate. A differing file or another occupant stays intact, and every resource for that vendor reports the reason. Package installation uses the ordinary `Packages` resource. [Shared rules](baseline.md#shared-rules) |
| Share the Docker conflict check with extensions | Adopted | `outpost.DockerConflict` returns the same skip reason or inspection error as the built-in Docker resources. Extensions can check for conflicts without duplicating the rules. They check `Config.DockerRootless` separately. [Docker](baseline.md#docker) |

## Inspection and host support

| Decision | Reason |
| --- | --- |
| Keep one [compiled distribution profile](porting.md) and a separate platform gate | Release names, GNU command names, packages and signed vendor sources can move together. The operator cannot bypass the gate with a configuration value. |
| Offer exact component and script selections on status | A narrow question can skip unrelated probes. The full catalog still validates names, order and permissions. Apply always reviews the complete plan. |
| Make interactive browsing explicit and read-only | Navigation uses the last snapshot. Only a refresh runs inspection again. No pager, service, automatic polling or new module is required. |
| Add selector discovery and status counts to schema 1 | Agents can check the build offline and distinguish current work, deferred resources and old attempts without parsing prose. |
| Omit debug data from release archives | Smaller static binaries reduce transfer and disk use. Ordinary development builds retain symbols. |

## Implementation and safety

| Decision | Status | Rationale |
|---|---|---|
| The stock binary contains opinionated built-ins | Owner | Outpost curates one setup with an immutable built-in list and fixed order |
| Build on Outpost extends the stock tool at compile time | Owner | A separate Go module imports Outpost, appends its components after the immutable built-ins, and compiles its own binary. It uses the same plan, confirmation, logging, and ownership rules. Use Go to express the extra resources without a configuration mini-language. Runtime plugins, disk-loaded component definitions, hooks, and template or variable languages are outside scope. This adds a build step and a small supported public API |
| Components are Go files with typed resources | Adopted | One file per component and fixed order make the plan and ownership legible. The docs registry follows that order |
| Mandatory core follows the owner's setup | Owner | Keep a consistent terminal baseline. Verify the required apt set on both architectures before claiming availability |
| Use Rex for persistent terminals | Owner | Install the [verified Linux binary](workbench.md) and leave startup to the developer. A compatible client connects over SSH. The Linux CLI manages sessions but cannot attach interactively. Check [lingering](operations.md#reconnect-to-a-coding-session) before relying on a session across logout. |
| Bash PATH uses config consent and normal confirmation | Reviewed | Show the exact byte-zero block and target. Preserve other bytes and leave removal to the operator |
| Core and Workbench leave service PATH alone | Reviewed | No environment.d, user-manager, unit or restart changes. Future Outpost-managed units set their own absolute PATH |
| Seed only the verified LazyVim starter | Reviewed | Embed the licensed 11-blob tree only at an absent path. Verify networked startup, plugin revisions and parser loading on both architectures before editor acceptance |
| Treat the developer environment as opt-in | Reviewed | `shell.path_block` and `agents.codex` are false when omitted. A disabled switch leaves its resources out of the plan. |
| New configs enable Codex | Owner | `init` writes `agents.codex = true`. Omission still means false. Claude Code is a manual vendor setup |
| Ship one static Go executable per architecture | Owner | Operators can verify and transfer a single program. A custom build requires a compiler on the build computer. The server needs no Go toolchain. |
| Keep the standard library and one TOML parser | Adopted | Every external module can run with root privileges. New dependencies need maintainer approval and a decision here. |
| Limit OS access to `internal/system` | Adopted | Inspection uses a read-only wrapper. A recording fake exposes any unexpected writes in tests. |
| Execute commands as fixed argument vectors | Adopted | Arguments bypass shell parsing. Compiled scripts run from their installed files. |
| `apply` trusts only root-owned inputs: the configuration and its own executable | Adopted | A privileged run must not read anything a non-root user can change |
| Reject package removals | Adopted | Use `--no-remove` and request list-only restart reporting with `NEEDRESTART_MODE=l`. Package maintainer scripts still run as root. |
| Select the account creation rule by command name | Reviewed | A three-package apt install and the fixed `useradd` vector both have 11 arguments. Checking the program name lets the install use the same option and package checks as any other apt install. [Command registries](architecture.md#command-registries) |
| The configuration accepts only keys the release implements | Adopted | Reject unknown keys and give a close suggestion when available. New switches need approval and ship with their implementation. |
| Outpost can create the developer account, when asked | Owner | The operator opts into creation and reviews it in the plan. Existing accounts are preserved |
| Developer key seeding uses a closed eligibility policy | Adopted | Use effective sshd output and qualifying plain keys from trusted root files. [Key rules](security.md#initial-ssh-keys) |
| Developer key enrollment is one-time | Adopted | Keys are copied only in the apply that creates the account. The developer controls additions and revocations afterwards. Plan and status do not reconcile the file, and a failed seed becomes a manual step |
| Apply logs and lock live in the trusted state tree | Adopted | Use `/var/lib/outpost/logs/apply-<id>.log` at root:root 0640 and `/var/lib/outpost/lock` at root:root 0600. Apply checks the executable, configuration and state path before taking the lock. It inspects the resources under the lock and rechecks each pending item before applying it. |
| Separate root administration from daily development | Adopted | Outpost grants the developer no sudo access. Run coding agents in the developer account. |
| `/usr/local/bin/fd` links to `fdfind` as part of core | Adopted | Ubuntu installs `fd` under another name. It is one small managed file that exercises the ownership model. It is shown in the plan and never overwrites an existing file |
| arm64 is experimental and needs an explicit flag | Owner | Keep arm64 behind `--allow-experimental-platform` until it has passed its own provider and tool checks. |
| Releases are one tarball per architecture with a checksum list and an offline installer | Adopted | Nothing is fetched at install time, and releases sit side by side under `/opt/outpost/`. Signing is planned before the first public release. An apt repository remains an open question |
| Exit codes 0, 1, 2, 3, 4 and 10 as listed in the CLI contract | Adopted | Distinguishes "never going to work here" (3) and "try again later" (4) from an ordinary failure |
| Provisioning unit tests use a fake system | Adopted | A contributor can exercise provisioning with `go test` on a local machine. Separate system tests cover the host boundary. [Test layers](testing.md#test-layers) |
| Use disposable guests for integration tests | Adopted | The runner creates and deletes its own machines. Test SSH, firewall and reboot behavior with a recovery path. [Guest tests](../tests/integration/README.md) |
