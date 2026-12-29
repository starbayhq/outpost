# CLI and configuration

Use the Starbay Outpost CLI to inspect a server, review a plan and apply the changes you approve. Start with `starbay-outpost version --json` to identify the build. On a configured server, [`starbay-outpost info`](#info) summarizes tools, jobs and available resources. `starbay-outpost doctor` checks the host, `starbay-outpost plan` shows what would change and `starbay-outpost status` also reports checks and past attempts. See [Operations and recovery](operations.md) for what to do with the results.

[Commands](#commands) · [Reading JSON](#json-reports) · [Reviewing a plan](#plan-and-status) · [Confirming changes](#apply) · [Configuration](#configuration) · [Exit codes](#exit-codes)

## Commands

A custom build can [require a machine claim](build-on-outpost.md#bind-a-build-to-a-machine) before every command except help, version and compiled operation discovery.

The examples use the default command `starbay-outpost`. For a [custom build](build-on-outpost.md#choose-the-command-name), use the name shown by its `--help`. Configuration, secret and state paths stay the same.

| Command | Needs root | Changes the host | Prints |
| --- | --- | --- | --- |
| `version [--json]` | No | No | Release, configuration schema and extra components. [JSON](#version) also gives the target platform and status selectors |
| `info [--json]` | No. Use root or the developer for jobs | No | Tools, developer jobs, resource pressure and maintenance indicators |
| `init` | Yes, unless the file exists | Creates `/etc/outpost/config.toml` if absent | One result line |
| `init --print` | No | No | The starter configuration |
| `doctor` | No. Some checks need root | No | Nineteen findings on a supported host, plus pending packages with `--updates` |
| `plan` | No. Run as root or as the developer | No | Each resource with its state, then a count |
| `status [COMPONENT \| COMPONENT/NAME]` | Same as `plan` | No | Resource state, checks and last attempts across the machine, for one configured component or for one compiled script |
| `apply` | Yes | Yes | The plan, a prompt, the log path, progress and any next steps |
| `upgrade TOOL [--latest]` | No | No | The current launcher and the target release, or a refusal |
| `upgrade TOOL [--latest] --yes` | Yes | Installs a verified newer release and switches its launcher when needed | The plan for that tool, the log path and progress |
| `secret NAME` | Yes | Creates or rotates `/etc/outpost/secrets/NAME` | `Stored secret NAME.` on success |
| `operations [COMPONENT/NAME]` | No | No | Compiled operations or the details of one operation |
| `run COMPONENT/NAME` | Yes | Runs a named operation in a custom build and records its latest attempt | Child streams directly. Outpost reports on stderr |

`starbay-outpost --help` and `starbay-outpost COMMAND --help` print usage without touching the host. One command is allowed per invocation. Options may come before or after it.

| Option | Commands | Effect |
| --- | --- | --- |
| `--config PATH` | `info`, `doctor`, `plan`, `apply`, `status`, `secret`, `run`, `upgrade` | Read PATH instead of `/etc/outpost/config.toml`. `--config=PATH` also works |
| `--developer NAME` | `init` | Name the developer account in the starter |
| `--print` | `init` | Print the starter instead of writing it |
| `--json` | `version`, `info`, `doctor`, `plan`, `status`, `operations` | Print one [JSON report](#json-reports) on stdout |
| `--compact` | `doctor`, `plan`, `apply`, `status` | Hide passing checks and most present resources. Keep SSH key warnings. [Compact reports](#compact-reports) |
| `-i`, `--interactive` | `status` | [Browse, search and refresh](#interactive-status) a read-only report in a terminal |
| `--exit-code` | `plan`, `status` | Exit 10 for pending resources. Status also reports script attention with exit 10 |
| `--yes` | `apply`, `upgrade` | Confirm the apply plan without a prompt or execute the selected upgrade |
| `--expect-plan ID` | `apply --yes` | Refuse a different set of pending changes under the lock. Use the ID from the [reviewed plan](#apply) |
| `--files-only` | `apply` | Restrict the entire pending plan to [managed file publication](#apply). With `--yes`, requires `--expect-plan ID` |
| `--updates` | `doctor` | Count upgrade candidates in the local APT lists. No network request, refresh or installation |
| `--latest` | `upgrade` | Look up the latest stable release and SHA-256 from the tool’s publisher |
| `--allow-experimental-platform` | all | Accept Ubuntu 26.04 on arm64 |
| `--no-color` | all | Disable terminal colors. Setting `NO_COLOR` even to an empty value or using `TERM=dumb` has the same effect |
| `-h`, `--help` | all | Show usage |

An option given to a command it does not belong to exits 2. Outpost filters its own messages before it colors headings, state labels, plan totals, confirmation prompts and errors. It checks stdout and stderr separately. Redirected output and command logs stay plain. Setup and operation actions inherit the caller’s streams directly. [Output and redaction](security.md#command-log-and-output)

### Compact reports

Use `--compact` to focus on remaining work. Omit it for the full report, including preserved files, guard reasons and manual steps that appear on `present` rows.

- `doctor --compact` hides passing findings and the list of extra components. The summary still counts every check.
- `plan --compact` and `apply --compact` omit component headings and `present` rows except SSH key warnings. A new script gets a short description when every file for that script is absent. Partial installations and replacements keep their file details.
- `status --compact` shows SSH key warnings and `pending`, `waiting` and `attention` rows with their check results and operation history. A failed attempt stays visible even when the script also needs repair.
- `apply --compact` writes a dot before each change under its component name. Each setup action gets its own `Applying ID` line. Apply keeps the confirmation and command log path. It keeps the login reminder when the plan includes `account` or `baseline` work and account creation, SSH configuration or the firewall is enabled. Other first-login steps appear only in the full report.

Waiting rows remain visible in all three compact resource reports. The option leaves inspections, exit codes, command logging and script streams unchanged.

### Interactive status

Run `starbay-outpost status -i` to browse by component. To inspect just one component, start with `starbay-outpost status workbench -i`. A selection with one resource opens its details directly. The header shows the scope, access level (`root` or `limited view`) and time of the last inspection in UTC.

Type a shortcut and press Enter.

| Shortcut | Action |
| --- | --- |
| A number on the page | Open a component or see a resource’s full ID and details |
| Enter alone | Go back one level |
| `n`, `p` | Next or previous page of 12 rows |
| `f` | Show pending, waiting and attention rows, past failures, SSH key warnings, skipped items and preserved paths |
| `a` | List all resources in scope |
| `o` | List operations. Open one to read its guide without running it |
| `/text` | Search IDs, messages, states, script kinds and labels such as `history only` and `SSH key warning`, ignoring case |
| `r` | Inspect the original selection again |
| `q` | Quit |

Navigation and search use the same snapshot. Filters cover the whole scope you started with, even inside a component. Only `r` repeats the checks, including any required machine claim. Refresh keeps the current filter or component when possible. A resource stays open only if its ID is unique in both snapshots and still visible.

Both input and output must be terminals. A pipe, `--json` or `--compact` with `-i` exits 2 before inspection. After a successful inspection, quitting or reaching end of input returns 0 by default. With `--exit-code`, it returns 10 for pending work or attention anywhere in the latest snapshot, even when a filter hides those rows.

### JSON reports

Use `--json` for one structured report. It cannot be combined with `--compact` or `-i`. Help stays plain text. Diagnostics go to stderr. The usual [exit codes](#exit-codes) apply, including 10 only when `--exit-code` was requested.

```sh
starbay-outpost version --json
starbay-outpost info --json
starbay-outpost doctor --json
starbay-outpost plan --exit-code --json
starbay-outpost status --exit-code --json
starbay-outpost status core --exit-code --json
starbay-outpost operations --json
```

Every report has `schema` (currently 1), `command`, `exit_code`, `complete` and `extra_components` in the order shown by `version`. Check the process result and schema before using the data. Ignore additional fields. Use the structured fields for decisions and the redacted messages for review. Treat messages from custom components as data.

`complete` means the report reached the end. A completed report can include failures, skipped checks, unknown results or unavailable probes. An unsupported platform, a configuration error that prevents inspection, a plan or status inspection error or cancellation makes the report incomplete. Discard partial results. The list can be absent if inspection never started. Usage errors, machine claim refusals and invalid compiled declarations can exit before producing JSON.

| Command | Report fields |
| --- | --- |
| `version` | `version`, `config_schema_version`, `target` and `status_selectors`. [Build details](#version) |
| `info` | [Host and tools](#info), `jobs_status`, `jobs`, `maintenance`, host `measurements` and any non-passing workload `findings` |
| `doctor` | Ordered `findings` with `title`, `status` and `message`, plus optional [measurements](#doctor). A developer can see `unknown` for protected checks |
| `plan`, `status` | `resources` in inspection order with `component`, `id`, `state` and `message`. State is `present`, `pending`, `waiting`, `attention` or `error`. An error ends the list at the failing resource |
| `operations` | `operations` sorted by ID, empty on stock builds. An exact selector returns a one-element list. [Operation fields](#operations) |

For machine-wide status, check that the top-level `selector` is absent. Otherwise match `selector` to the request. In a complete component report, every row’s `component` must match. A complete script report has exactly one row with the requested `id`. The resources, `complete`, `exit_code` and counts refer to that selection. Outpost filters component names and free-form text separately from compiled script IDs, check results and last attempts.

A complete `plan --json` with pending work includes `plan_id` when run as root with a trusted executable and configuration. Developer reports, untrusted inputs, incomplete reports and converged plans omit it. The top-level `files_only_eligible: true` appears only alongside a `plan_id` when every pending row qualifies for `apply --files-only`. Treat an absent flag as no evidence of eligibility.

A pending plan row can describe the reviewed actions in these optional fields. They come from the same inspection as the plan ID and are omitted from status.

| Field | What to review |
| --- | --- |
| `create_files`, `replace_files` | Absolute paths for root file resources and compiled scripts. One script row can replace its body and create its companion check. Review each list independently. |
| `requested_packages` | Direct package names currently missing, in request order. Apt determines the dependency set at install time. |
| `may_run_setup` | True for a pending setup. Standard apply can run its body after publishing the files if the check is unmet. `--files-only` always blocks that action. |

Absent fields convey no approval. Empty lists are omitted. Outpost omits details it cannot report literally, including a path that needs redaction. These fields do not describe every effect of a resource. Review the IDs, descriptions, follow-up commands and any setup actions. Treat a pending `script_kind: "setup"` as conditional execution. A request limited to file replacements does not authorize a service restart.

A resource can have `waiting: true` for an unmet prerequisite (even when a failed attempt takes precedence as `attention`), `skipped: true` when an `Unless` guard prevented inspection, `preserved: true` for a foreign entry at a managed file, script or tool launcher path, or `replaces: true` when apply would replace an owned file or script. Other resource types can explain preservation or manual steps in the message. A `present` row alone gives no assurance of health.

On `baseline/firewall`, `firewall_configured: true` confirms UFW is configured as enabled with the [checked defaults](baseline.md#firewall). It describes configuration only. Consult `doctor` for live default policies and verify access separately.

On an existing developer account, `key_warning` can be `missing_or_empty` or `unavailable` if Outpost cannot confirm a nonempty default `authorized_keys`. The state stays `present`. Outpost never adds keys to an existing account. Test a second SSH login before closing your session, even when this field is absent. Other login methods and key contents are outside this check.

For a [Workbench tool](workbench.md), `installed_version` identifies the release named by a single verified managed launcher. It can differ from the setup pin. This check examines the path and ownership without running the tool or recomputing its digest. Treat an absent field as unknown.

Script rows include `script_kind` (`setup`, `check` or `operation`) and `as` (`root` or `developer`), even when a guard defers the script. The `check` field is `healthy`, `unhealthy` or `unavailable` when assessed. Plan assesses setup checks. Status also assesses standalone checks and operation probes. If a developer setup’s files match and its check is unavailable, Outpost schedules setup only when the developer is absent and account creation is enabled. Otherwise status reports attention. A successful inspection of operation history adds `last` to the status row. A healthy check and an unsuccessful attempt can appear together, even if the row is pending.

On a status row, `history_only: true` means a completed nonzero exit is the sole reason for `attention`. Outpost inspected the operation, found its files in place and passed any declared check. An operation without a check supplies no evidence of service health. A pending repair, preserved file, guard skip, unmet prerequisite, failed or unavailable check, or missing exit prevents the marker.

If an operation record changes while its check runs, status exits 1 with `complete: false`. Wait for the operation to finish and inspect again. Outpost never reruns the operation to get a report.

Only complete status reports include a top-level `summary`. It counts the returned resources once, without additional checks.

| Count | Meaning |
| --- | --- |
| `total` | Number of resource rows |
| `pending` | Rows in state `pending` |
| `current_attention` | Rows in state `attention` excluding history-only failures |
| `history_only` | Rows marked `history_only: true` |
| `waiting`, `skipped`, `preserved` | Rows with each flag set. These counts can overlap the states above |
| `key_warnings` | Rows with a `key_warning`. Omitted when zero. These rows remain `present` |

Add `pending` and `current_attention` for current findings. Report `history_only` separately. All three count toward exit 10 with `--exit-code`. Review `waiting`, `skipped` and `preserved` even on exit 0.

| Example `last` value | Meaning |
| --- | --- |
| `{}` | No recorded attempt |
| `{"started":"2026-01-01T12:00:00Z"}` | Incomplete attempt. The process might still be running |
| `{"started":"2026-01-01T12:00:00Z","exit_code":7}` | The most recent attempt recorded exit 7. Zero indicates success |

### version

`starbay-outpost version` and `starbay-outpost version --json` work offline. They validate compiled declarations without checking the machine claim, reading configuration or running probes. Use `doctor` to check the host.

The JSON report gives the release in `version`, the TOML schema in `config_schema_version` and the names of additional components in `extra_components`. Check `status_selectors` for the accepted forms, currently `["component","script"]`. The stock build understands both forms and has no compiled scripts.

The `target` object describes Outpost’s compiled platform checks. Its fields are `id` (`ubuntu`), `version_id` (`26.04`), `required_init` (`systemd` for changes), `stable_arch` (`amd64`) and `experimental_arch` (`arm64`). Verify the binary architecture and any narrower extension requirements separately. For example, the [T3 Code installer](../extensions/t3code/scripts/cli) requires x86-64.

For automation, require a complete `version` report and check the target, expected components and selector support before requesting a narrower report. A command name alone cannot identify a custom build.

### info

Run `starbay-outpost info` on a configured server to pick up work. Use `--json` for an agent handoff. It reads the selected configuration and checks any required machine claim. It skips package audits, service checks and extension script probes.

The report identifies the build (`version` and `extra_components`), host (`os`, `release`, `architecture`, `systemd_pid1`) and caller (`actor` is `root`, `developer` or `other`). `trusted_inputs` means the executable and configuration passed the ownership and permission checks.

Each `tools` entry names an enabled Workbench tool or a declared developer helper. An `installed` launcher or file matches Outpost’s inspection, with a `version` when the launcher identifies one. Check runtime prerequisites separately. Other states are `missing`, `drifted`, `preserved`, `skipped`, `waiting` and `unknown`. Inspect the owning component with `status` for details.

For a matching installed helper with trusted inputs, `capabilities` lists features declared by the build. No helper runs to discover features. An absent list means support is unknown. After verifying the file, use its `--help` if a feature you need is missing.

| Helper | Capabilities in the agent build |
| --- | --- |
| `outpost-job` | `json`, `check`, `memory-mib`, `expect-id` for wait, status and log, and `stop-expect-id` for cancellation by saved ID |
| `outpost-workspace` | `json`, `port`, `handoff` |
| `outpost-checkpoint` | `save`, `restore` |
| `outpost-browser` | `size`, `click`, `wait-for` |
| `outpost-desktop` | `browse`, `exec`, `screenshot` |

| `jobs_status` | How to read `jobs` |
| --- | --- |
| `available` | The developer’s active and retained jobs. Only `[]` confirms an empty list. Each row has `name`, `job_id` and `state`. |
| `not_configured` | `null`. This build and configuration declare no job helper. |
| `unavailable` | `null`. Check the installed helper, caller, trusted inputs and developer’s systemd user manager before launching more work. |

The text view shows up to eight jobs, with active jobs first, then failed jobs and completed successes. JSON keeps all rows. Where available, each row includes `duration_ms`, `peak_memory_bytes` and the [structured failure](extensions.md#resume-a-job). Missing measurements are unknown. A failed job with `failure.reason` of `oom-kill` lost a process to memory pressure. The host’s cumulative kill count alone cannot identify a job. Match the saved ID with `outpost-job status NAME --expect-id ID --json` before continuing. Jobs belong to the current boot. A missing record cannot establish the outcome of previous work.

Exit 0 means the snapshot completed. Check `jobs_status`, tool states and any findings even at exit 0. [Workload measurements](#doctor) cover the host. Run [`outpost-job limits`](extensions.md#check-session-limits) inside the intended session to see its own limits. Use `doctor` for a broader health check.

#### Before maintenance

Review `maintenance` before an update or reboot. Earlier builds may omit it. The report takes no lock and schedules nothing.

| Field | Meaning |
| --- | --- |
| `active_jobs` | Count of starting, running and stopping jobs across the full list. `null` unless `jobs_status` is `available`. Retained results do not count. |
| `t3_agent_slice` | `populated` or `empty` describes processes in the developer’s T3 agent cgroup. Missing or unreadable evidence gives `unknown`. A build without `t3code/service` reports `not_configured`. |
| `work` | `busy` if a job is active or the T3 slice is populated. Otherwise `unknown` if the job list or configured T3 observation is unavailable. `no_activity_observed` means the available checks found no activity. |
| `reboot_requested` | `true` or `false` from the same Ubuntu indicator as `doctor`. `null` if the check failed. This is independent of `work`. |

The [agent VPS test](testing.md#agent-vps-results) observed a populated T3 slice immediately after a turn completed. With no active job, the text report says `T3 agent processes present`. Check the thread in T3 before deciding whether it still needs time to finish.

T3 can also run without [agent scopes](https://github.com/pingdotgg/t3code/blob/v0.1.17/apps/server/src/process/agentScope.ts#L220-L249). An empty slice cannot rule out a turn waiting for input. Check T3 sessions, terminals and other services separately. Verify any unknowns and confirm the scope of an interruption with the owner. A quiet snapshot never authorizes a restart.

### init

`init` writes the starter as root:root `0644`, creating `/etc/outpost` (`0755`) when missing. It never replaces a file. If anything already exists at `/etc/outpost/config.toml`, including a link, it prints `Configuration already exists. Left it unchanged.` and exits 0. That check comes before the root check, and `--developer` is then ignored.

On Linux, `init` uses `--developer` first, then a non-root `SUDO_USER`, then the invoking account if unprivileged. As root without either override, it looks for a single user with UID 1000 to 59999, an existing home directory and a login shell. If there’s no unique match it picks `dev`. On other systems, `init --print` uses `dev` unless you pass `--developer` and assumes the account needs creating. The name must match `^[a-z_][a-z0-9_-]{0,31}$` and must not be `root`. An existing account with UID 0 is refused.

The starter sets `create_developer = true` only when the account does not exist, and always sets `path_block = true`, `codex = true`, `docker.rootless = true`, `baseline.ssh = true`, `baseline.firewall = true`, `baseline.tuning = true` and `baseline.tailscale = false`. Writing needs a supported platform with systemd and a root-owned `/etc/outpost` that is not group- or world-writable. `--print` skips these checks. It describes the machine running the command, so review the account and creation setting again for the target server. If the output filter would change the starter, the preview exits 2 with empty stdout and explains the refusal on stderr. Otherwise it prints the exact starter bytes.

### doctor

`doctor` shows a status, title and message on each line. Status is `pass`, `warn`, `fail`, `unknown` or `skip`. It exits 1 when any finding fails, otherwise 0. On an unsupported platform it reports only the platform finding and exits 3.

| Finding | What it checks |
| --- | --- |
| Platform | Ubuntu 26.04 and architecture. Arm64 is a warning |
| Systemd | PID 1 is systemd and `systemctl is-system-running` reports `running` |
| Configuration | The file parses and is root-owned along its path. Untrusted is a warning |
| Developer account | Existing developer has UID 1000 or higher, a login shell and a home they own, can enter and can write. A missing developer needs account creation enabled, a trusted `/home` reachable by the new account and an unused home path |
| Developer sudo | `sudo -n -l -U NAME` reports no sudo. Needs root |
| Root SSH | Effective `PermitRootLogin` and `PasswordAuthentication` for root. Needs root |
| Firewall | UFW installation, enablement and defaults. Outpost also checks the live IPv4 and IPv6 INPUT policies on supported nftables hosts. A pass requires both to be DROP. Verify individual rules and external access separately |
| Disk | Checks `/`, `/var`, `/home` and `/tmp`. Fails below 1 GiB available on `/` or `/var`. Warns below 1 GiB on `/home` or at 85% space or inode use on any of the four paths |
| Memory | `MemAvailable` of 512 MiB or more, else a warning |
| Swap | Warns when there is no active swap or no free swap |
| OOM kills | Warns when the kernel reports any out-of-memory kills since boot. Compare samples on the same boot to spot new kills |
| Memory pressure | Warns when the 60-second [Linux stall averages](https://docs.kernel.org/accounting/psi.html) reach 10% for some tasks or 1% for all active tasks |
| CPU pressure | Warns at 50% over 60 seconds for some tasks. Linux does not define full CPU pressure for the whole host |
| I/O pressure | Uses the same thresholds as memory pressure |
| File watches | Warns below 524288 inotify watches or 128 instances per user. These limits do not show current use |
| Failed units | Warns if the systemd system manager reports any failed units. Use `systemctl --failed` to identify them |
| Apt and dpkg | `dpkg --audit` reports nothing |
| Security updates | `unattended-upgrades` is installed and periodic, with an origin that covers the release’s security suite. Outpost recognizes `*` and `?` wildcards. Patterns with brackets, backslashes, or a component or site restriction cannot establish coverage on their own |
| Reboot | `/run/reboot-required` is absent |
| Pending updates | With `--updates`, counts upgradable package and architecture pairs across all origins in local APT lists. A nonzero count is a warning. Stale lists can miss updates |

These warning thresholds are Outpost defaults. A measurement describes the host. An individual job can reach a lower cgroup limit. A disk failure takes precedence over a warning, then an unknown reading. Paths can share a filesystem. Never add their capacities together.

`doctor --json` and `doctor --updates --json` include the findings above and an optional `measurements` object. Measured zero and false are explicit. Omitted values are unknown or were not requested. Older builds can omit whole checks.

| Field | Unit or value |
| --- | --- |
| `filesystems` | Per measured path, `available_bytes` and, where known, `used_percent` and `inodes_used_percent` |
| `online_cpus` | Online logical CPUs reported by the host. A session can have a lower CPU quota or a narrower affinity mask. |
| `mem_total_kib`, `mem_available_kib`, `swap_total_kib`, `swap_free_kib` | KiB |
| `oom_kills_since_boot`, `inotify_max_user_watches`, `inotify_max_user_instances` | Count |
| `cpu_some_avg60`, `memory_some_avg60`, `memory_full_avg60`, `io_some_avg60`, `io_full_avg60` | Percent |
| `failed_units`, `pending_updates` | Count. Pending updates require `--updates` |
| `ufw_enabled`, `ipv4_input_policy`, `ipv6_input_policy` | Boolean for UFW, `drop` or `accept` for each policy |

Missing indexes, an unindexed `apt` package or unexpected APT output give `unknown` for pending updates.

A missing default configuration is a `skip` with an `init` hint. Invalid content is a `fail` and the other checks still run. A missing or unreadable `--config` file exits 2.

### plan and status

Both inspect the machine against the configuration and show resource state. Status adds live script health and operation history in custom builds. Neither writes anything. Run them as root or as the developer. As another account the full report exits 1 when it cannot inspect the developer’s home.

Run `status` for the whole machine. Use `status COMPONENT` with an exact component name from the report headings, such as `status core` or `status workbench`. In a custom build, use the component name from `extra_components`. For example, the `usermanager` extension provides the component `user-manager`. For one setup, check or operation, use `status COMPONENT/NAME`. Copy the exact `id` from a row with `script_kind` in `status --json`. Both `plan` and `apply` always cover the full configuration.

Outpost inspects only the selected resources and their guards and probes. The usual machine claim, platform, configuration, trust and full catalog checks still apply. Unknown names, patterns and ordinary resource IDs exit 2 before host inspection. A component with no configured resources, such as `docker` when `docker.rootless` is off, exits 2 after configuration is loaded.

This excerpt comes from the [first plan](../internal/cli/testdata/fresh-cloud-plan.txt) on a [simulated amd64 server](../internal/cli/transcript_test.go). Your plan depends on the packages, files and accounts already on the machine.

```text
account
  pending  account/user-account:dev  Create dev with a private primary group, a locked password and /bin/bash. Copy plain root SSH keys into the new developer's default authorized_keys (1 ssh-ed25519). Test a second SSH login.
core
  pending  core/apt-packages:tools  Refresh apt lists and request missing packages: jq, ripgrep, fd-find, fzf, neovim, gcc, g++, make. Apt resolves dependencies and refuses any package removal.
  pending  core/symlink:/usr/local/bin/fd  Link /usr/local/bin/fd to /usr/bin/fdfind.
workbench
  pending  workbench/tool:mise  Install mise 2026.12.6 (amd64) in /opt/outpost/mise-2026.12.6 and link /usr/local/bin/mise.
           https://github.com/jdx/mise/releases/download/v2026.12.6/mise-v2026.12.6-linux-x64
           SHA-256 78c52668fc94bc7e4b82a902f9a192f80296edd7a04990c4ff4da47d174ccdef
…
  pending  workbench/home:projects  Create ~/projects after the developer account exists.
…
26 pending.
```

Only components with resources get a heading. Each resource entry shows its state, ID and message. A longer message continues on indented lines.

- `pending` means apply has a change to make, such as creating an absent item, adding the PATH block or updating a file owned by a custom component.
- `present` means apply will skip the item. The message can indicate a matching item, a preserved foreign entry or a manual step. A resource guard can also give a reason to skip, such as an absent secret. That resource alone leaves `status --exit-code` at 0.
- `warn` in a text resource report flags the existing developer account’s default SSH key file. The warning remains visible in compact output. It schedules no changes and leaves the exit code alone.
- `waiting` means a resource needs a separate prerequisite or manual review. Read the reason, supply the prerequisite and plan again. Waiting alone leaves both exit codes at 0 and schedules no work.
- `attention` in status means a script needs attention without a pending apply change.
- An inspection error prints the ID and message, stops the report and exits 1.

On a script row, `check=` describes the current probe and `last=` describes the most recent operation attempt. For example, `check=healthy` and `last=2026-01-01T12:00:00Z exit=1` mean the probe passed during this inspection and the previous operation returned 1. Check that operation’s report to interpret the code. Running `status` again leaves the record in place.

When a previous failure alone needs review, full and compact status label the row and split the totals. For example, the [personal starter’s disk space operation](../examples/personal/machines_test.go) can report a failed attempt even if its files match. Applying a clean plan would leave the record in place.

```text
  attention  workspace/space  history only  Show free space on the developer's home filesystem (operation, developer, 10s)  last=2026-01-01T12:00:00Z exit=1
Current findings  0    History only  1
```

Each resource counts once. A failed operation with a current problem counts under current findings and still shows its last attempt. Without history-only rows, status uses `N need attention.` for pending and attention rows together when a script needs attention. Otherwise pending work shows as `N pending.` A separate `N waiting.` line counts waiting rows. A failed or incomplete operation takes precedence over waiting and retains its guard reason. With no pending, waiting or attention rows, the report ends with `Nothing to change.` unless there’s a key warning. In that case Outpost asks you to test a second SSH login. Most resource IDs use the stable `component/type:key` form.

Compiled scripts use stable `component/name` IDs. Their status line can include live check results and the latest operation attempt. Plain `status` exits 0 when inspection succeeds. With `--exit-code`, unhealthy or unavailable checks and failed or incomplete attempts also return 10. Apply leaves the attempt record in place. A later successful `run` clears attention from the failed or incomplete attempt. A never-run operation alone needs no attention. Inspection errors take precedence and exit 1. `plan --exit-code` counts work for apply. [Script kinds](build-on-outpost.md#compiled-scripts)

### apply

For a noninteractive change, review `starbay-outpost plan --exit-code --json` in the authorized root session. Check the complete report and pending scope. Once authorized, use `starbay-outpost apply --yes --expect-plan ID` with that report’s 64 lowercase hexadecimal `plan_id`. A mismatch exits 1 before the command log or resource changes. Inspect again and compare the difference. Never retry by dropping the guard.

The ID covers the running binary, parsed configuration, machine name and system ID on bound builds, the ordered pending IDs, descriptions and replacement decisions, and a digest of any initial SSH key selection. The digest stays out of reports. Apply checks the selected keys again before account creation and the planned SSH ports before changing firewall rules. Other rows can change. The ID grants no access, has no expiry and cannot detect changes hidden behind the same description, such as a new package in a repository. Verify the target independently. Outpost still checks each resource before changing it.

For approval limited to files, review all `create_files` and `replace_files` and require `files_only_eligible: true` for automation. Use `starbay-outpost apply --files-only --yes --expect-plan ID` or `starbay-outpost apply --files-only` at a terminal. The ID binds the same full plan for both forms of noninteractive apply. Keep the restriction on the command. Never retry without it.

Outpost refuses the entire pending plan before publishing anything if a row needs work beyond plain `OwnedFile` changes and compiled script files. This excludes packages, baseline changes, developer files, validation commands, follow-ups and known unmet setup checks. A missing or changed companion check can be published and run. Setup bodies cannot run in this mode. Checks must be observational. A failed check stops further work, and earlier files remain installed. A running service may pick up a file immediately. Repeat plan and status even after a failure.

`apply` checks the platform and systemd (exit 3 on failure), root privileges (exit 1) and the installed executable and its parents (exit 1). It requires a readable configuration (exit 2), trusted ownership and permissions along its path (exit 1), and valid contents (exit 2). It then takes the lock (exit 4 when held), prints the plan and asks for confirmation when anything is pending.

After confirmation it opens the command log, prints `Command log: PATH`, and inspects each pending item again. Items that no longer need work print as `present`. An unmet `WaitFor` guard at recheck prints `waiting` and prevents the change. For each remaining change, apply prints `Applying ID`. Recheck errors and creation conflicts report the ID and reason and exit 1. Other resource failures also report the log path. A run with nothing pending still opens a log. A full, standard apply ends with the developer’s next steps when the plan includes `account`, `workbench`, `baseline` or `docker` work. Changes to `core` or a custom component print none. If a first apply stops early, the steps appear only after a later run that still has such work. File-only apply asks you to verify with plan and status. [Internals](architecture.md#engine)

Apply rechecks the reviewed action for each owned file, including a script body and its companion check separately. A new file change or a switch between creating and replacing a file requires a new plan. The explicit package request may shrink as packages become available. It cannot grow, even after `apt-get update`. Apt still resolves dependencies. If apply stops partway through, inspect the host again. Earlier changes can remain.

**Confirmation.** `--yes` confirms the printed plan without a prompt. Otherwise, when changes are pending, apply checks that standard input and output are both terminals. With a redirected stream, apply exits 1 before prompting. Its diagnostic keeps `--files-only` and the plan ID requirement when that mode was selected. The prompts `Apply these changes? [y/N]` and `Apply files only? [y/N]` accept `y` or `yes` in any case. Confirmation consumes only the answer through its newline. Later bytes stay on stdin for the setup action. Any other answer, an empty line or end of input declines and exits 1. By the confirmation check, apply holds the lock and may have created `/var/lib/outpost` and its lock file if they were absent. A missing terminal or a declined prompt leaves them in place and writes no command log.

Ctrl-C or `SIGTERM` cancels the running command with its foreground children, starts no further item and exits 1. A running `apt-get install`, `ufw` or `useradd` finishes first, because stopping it partway can leave unmet dependencies, a half-loaded firewall or a half-made account. That includes any package download still in progress. Outpost names the command it is waiting for and keeps the lock until it ends. A second Ctrl-C does not shorten the wait. The same applies when such a command passes its time limit. If it never ends, find the stuck process from another root session before you stop anything. Apply ignores `SIGHUP` and `SIGPIPE`. A child can still fail if it tries to read or write through a disconnected SSH session. Apply stops if it cannot write progress output. After a disconnect, inspect the host and the [command log](operations.md#logs-and-the-lock) before retrying. Wait for active work to finish. Get a fresh plan and review what remains.

A [custom binary](build-on-outpost.md) runs its extra components after the built-ins, with IDs prefixed by the component name. Full text reports from `version` and `doctor` end with `Extra components: NAME`. An empty, duplicate or built-in component name exits 2.

Outpost checks `Requires` on every command, including `version`. If a required component is missing or listed too late, Outpost names both components and exits 2 before inspecting the host. [Component order](build-on-outpost.md#component-order)

A compiled setup action inherits the caller’s stdin, stdout and stderr directly. Apply keeps its normal plan, confirmation and progress output. Check probes start with closed stdin and must stay silent. [Script actions and checks](build-on-outpost.md#compiled-scripts)

### upgrade

`starbay-outpost upgrade TOOL --latest` looks up the publisher’s stable release for the host architecture. Use `codex`, `gh`, `mise`, `rex` or `tree-sitter`. Codex requires `agents.codex = true`. Without `--latest`, the command targets the compiled version and checksum. Both previews skip the package download, lock and log. Only `--latest` requests metadata.

Add `--yes` as root to perform the upgrade. Each `--latest` invocation resolves the version, URL and SHA-256 once. If the publisher releases a new version between preview and confirmation, the confirmed command targets that new release. It prints its own plan, uses the apply trust checks and lock, and skips other resources and their probes. An up-to-date launcher stays in place. A failed lookup stops the command. The previous version directory remains available. [Verification and recovery](operations.md#upgrade-one-workbench-tool)

### secret

`starbay-outpost secret NAME [--config PATH]` accepts 1–63 lowercase ASCII letters, digits or hyphens, starting with a letter or digit. Secret names need no declaration in a component. It checks the platform and systemd, effective UID 0, the trusted installed executable and the trusted, valid configuration before reading standard input or writing anything.

Redirect a protected file, such as a root-owned file with mode `0600`, or pipe bytes from a process that provides them securely. Keep the value out of the command line and an echoing terminal. The command stores 1 byte to 1 MiB exactly as received, including trailing newlines and binary bytes.

```sh
starbay-outpost secret app-token < /root/app-token.input
```

The command creates missing trusted directories with mode `0755`, then publishes `/etc/outpost/secrets/NAME` atomically as root:root `0600`. Rotation replaces only a regular root:root file with one link. A foreign target or unsafe parent is refused. The command prints the name on success. It takes no apply lock and opens no command log. [File safety and logging](security.md#secret-storage)

Invalid or missing names, empty input and oversized input exit 2. Input read failures and unsafe or failed writes exit 1 with a generic error. The platform, executable and configuration checks use the same exit codes as `apply`. After supplying a secret used by a resource guard, run plan again to see which resources are now pending. The webapp reports secret readiness in status. [Webapp example](build-on-outpost.md#webapp-walkthrough)

### operations

Use `operations` to list what the binary declares or `operations COMPONENT/NAME` to inspect one operation. Both read the compiled catalog without loading configuration, evaluating guards, running probes or recording attempts. The catalog and `run --help` preserve exact operation IDs and filter free-text guidance separately. Use `status` for installation and health on the target host. An unknown ID, setup ID or check ID exits 2.

`operations --json` and `operations COMPONENT/NAME --json` expose the same fields for each operation.

| Fields | Meaning |
| --- | --- |
| `id`, `summary` | Qualified operation name and purpose |
| `as`, `timeout` | Child identity (`root` or `developer`) and Go duration such as `1m0s` |
| `effect` | Author’s description of the body as `read-only`, `changes`, `destructive` or `unknown` |
| `stdin`, `output`, `prerequisites`, `verify` | Author’s guidance on streams, prerequisites and verification. Missing guidance is `unknown` |
| `has_check` | Whether the operation declares a companion probe |
| `requires_root`, `records_attempt` | Both true. Invoking `run` requires a root session and records the attempt after preflight, even for a read-only body |

Review the operation and obtain authorization before invoking it. [Script author contract](build-on-outpost.md#compiled-scripts)

### run

Use the installed custom binary to invoke `run COMPONENT/NAME [--config PATH]`. Use `run --help` to list the compiled operations by ID, identity, timeout and summary on stderr. Use `run COMPONENT/NAME --help` to show just one. Help runs without configuration or host inspection, so use `status` to check installation, guards and the last attempt on this host. The selector must name a compiled operation. Extra arguments, passthrough flags, setup IDs and check IDs are usage errors. The request needs no terminal or confirmation. A timer can use the same command and fully qualified ID. The stock binary declares no operations.

`run` uses apply’s platform, systemd, root, executable and configuration checks, plus the shared nonblocking lock. It records the attempt under the lock and checks the installed script before launch. If the required body is missing, changed or occupied, it says to run apply first. Apply repairs eligible files and preserves a foreign occupant, which the operator must resolve. `run` never installs or repairs bodies.

The child receives stdin, stdout and stderr directly. `run` reserves stdout for the child and sends Outpost’s diagnostics and log location to stderr. Outpost does not capture, discard or redact these streams. Use only the input format documented for the operation. The private log records the fixed vector and start and exit metadata. [Script trust and streams](security.md#compiled-scripts)

After launch and successful bookkeeping, the return code is the direct child’s result. Cancellation or timeout returns 124. Outpost’s preflight codes can overlap child exit codes. A lock refusal exits 4 and leaves the prior attempt intact. A child exit 4 becomes a failed attempt in status. A final bookkeeping failure reports the operation result and recording error, exits 1 and can leave the attempt incomplete. Status reports `no exit recorded` for an incomplete attempt and cannot tell whether the process is still live. [Run lifecycle](architecture.md#compiled-script-lifecycle)

## Configuration

The file is strict TOML at schema version 1. Unknown keys, wrong types and invalid values are errors. Problems are reported together, with a suggestion for a likely typo. A very long list ends after 16 KiB with a note that more follow. Syntax errors report only the line number, never the input text.

| Key | Type | Default | Effect |
| --- | --- | --- | --- |
| `schema_version` | integer | required | Must be `1` |
| `machine.developer` | string | required | The non-root developer account. Must match `^[a-z_][a-z0-9_-]{0,31}$`, not `root`. An existing account needs UID 1000 or higher |
| `machine.create_developer` | `true` or `false` | `false` | Let apply create the account when it is missing. An existing account is never changed |
| `shell.path_block` | `true` or `false` | `false` | Let apply add the [PATH block](workbench.md#bash-path-block) to the top of `~/.bashrc` |
| `agents.codex` | `true` or `false` | `false` | Install Codex and seed `~/.codex/AGENTS.md` |
| `baseline.ssh` | `true` or `false` | `false` | Add one sshd drop-in to require root login by key and disable password logins and X11 forwarding. Needs a root login key. Apply checks the result and prints the undo. [Design](baseline.md#ssh) |
| `baseline.firewall` | `true` or `false` | `false` | Request UFW. Check settings, existing rules and SSH ports before activation. Preserve an enabled firewall and review any `waiting` row. [Firewall design](baseline.md#firewall) |
| `baseline.tuning` | `true` or `false` | `false` | Create a 4 GiB swap file, and set `vm.swappiness = 10` and six redirect settings. Existing swap is left alone. [Design](baseline.md#tuning) |
| `baseline.tailscale` | `true` or `false` | `false` | Add Tailscale’s signed apt source and install the package. Connecting the machine stays manual. [Design](baseline.md#tailscale) |
| `docker.rootless` | `true` or `false` | `false` | Mask the system Docker units, install Docker from its signed apt source and prepare rootless mode for the developer. [Design](baseline.md#docker) |

`init` writes `path_block`, `codex`, `docker.rootless` and the three baseline switches `ssh`, `firewall` and `tuning` as `true`, and `baseline.tailscale` as `false`. A file that omits a switch keeps it off. Custom builds use the same configuration keys. [`examples/minimal.toml`](../examples/minimal.toml) is a complete file.

## Files

| Path | Owner and mode | Written by |
| --- | --- | --- |
| `/etc/outpost/config.toml` | root:root `0644` | `init` |
| `/etc/outpost/secrets/NAME` | root:root `0600` | `secret NAME` |
| `/var/lib/outpost/` | root, `0755` | `apply`, `upgrade TOOL --yes` or `run` |
| `/var/lib/outpost/lock` | root:root `0600`, empty on creation | `apply`, `upgrade TOOL --yes` or `run` |
| `/var/lib/outpost/logs/apply-<UTC time>-<run id>.log` | root:root `0640` | `apply` after confirmation or when already converged, and `upgrade TOOL --yes` |
| `/var/lib/outpost/logs/run-<UTC time>-<run id>.log` | root:root `0640` | `run`, after preflight and locking |
| `/var/lib/outpost/scripts/COMPONENT/NAME` and `NAME.check` | root:root `0755` | `apply` in a custom build. [Compiled scripts](build-on-outpost.md#compiled-scripts) |
| `/var/lib/outpost/last-COMPONENT.NAME` | root:root `0644` | `run`, one record per operation |
| `/usr/local/bin/starbay-outpost` | link to `/opt/outpost/current/bin/starbay-outpost` | `install.sh` |

There is no state database. Each run inspects the machine as it is. Every other path is in the [host footprint](architecture.md#host-footprint).

## Exit codes

| Code | Meaning | Produced by |
| --- | --- | --- |
| 0 | Success | Any command that completes. `init` when the file exists. `plan` or `status` without `--exit-code`, or with no pending items and no status attention |
| 1 | Failure or refusal | A missing, unsafe or mismatched machine claim. A `fail` finding in `doctor`. An inspection error. `apply`, `upgrade TOOL --yes`, `secret` or `run` without root, a trusted executable or a trusted configuration. Missing confirmation, a decline or an interruption during apply. A failed command, conflict, launch or bookkeeping error. A secret input read error or unsafe or failed write. `init` without root or with an unsafe `/etc/outpost` |
| 2 | Invalid usage or configuration | Invalid compiled command or machine name. Unknown command or option, an option on the wrong command, a missing value. An invalid status selector or a selected component with no configured resources. A missing, unreadable or invalid configuration for `plan`, `status`, `apply`, `upgrade`, `secret` or `run`. An unknown or disabled Workbench tool. A missing or unreadable `--config` for `doctor`. An invalid developer, secret, component or operation name or declaration. A starter preview that would require redaction. Empty or oversized secret input |
| 3 | Unsupported platform | Platform outside Ubuntu 26.04 amd64 or opted-in arm64. For `init`, `apply`, `upgrade TOOL --yes`, `secret` and `run`, PID 1 must be systemd |
| 4 | Locked | Another apply, upgrade or run holds `/var/lib/outpost/lock` |
| 10 | Pending or needs attention | `plan --exit-code` found apply work. `status --exit-code` found apply work, unhealthy or unavailable script state, or a failed or incomplete attempt |
| Child result | Direct child exit code | `run` after dispatch and successful bookkeeping, including 124 for timeout or cancellation |
