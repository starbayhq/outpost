# Outpost extensions

An **extension** is an optional Go package compiled into a custom Starbay Outpost binary. It supplies components or resources. The stock CLI imports none.

Use the package name in Go and the component name in commands. For example, `github.com/starbayhq/outpost/extensions/usermanager` provides the `user-manager` component. Check it with `starbay-outpost status user-manager`. The same package provides `Jobs()`, a resource you can add to your own component. Its presence does not add a new component name.

Pass a component factory to `outpost.Main` or append a resource to a component’s `Resources` slice. Built-ins run first, then your components in order. Extensions use the existing configuration schema. They add no runtime plugins or hooks.

The [webapp example](../examples/webapp/) uses a timer verifier inside its own component. The [Discourse example](../examples/discourse/README.md) combines three components through the same [public API](build-on-outpost.md#public-api). Test your build [locally](build-on-outpost.md#validate-a-configuration-locally) before installing it.

## GitHub App access

The optional [GitHub App extension](../extensions/githubapp/) sets up one developer checkout with a public HTTPS origin and a separate private repository. The build supplies the App and repository names. The operator installs the key separately, reviews the checkout plan, then verifies access without pushing. The extension has offline tests. Live GitHub authentication with this public implementation remains unverified.

## Optional resources

Add resources to a component’s `Resources` slice. The [personal starter tests](../examples/personal/machines_test.go) demonstrate offline validation with a component named `optional`. The operation IDs below use that name. Check `operations` in your own build for the actual IDs.

- [usermanager](../extensions/usermanager/) provides `usermanager.Enable(cfg, "linger")` for a component that already owns the developer’s user manager setup. Place it after the account and before any user services. Pass the existing script name to preserve its ID. For a standalone component use `usermanager.Component` instead. Both validate the local account and linger marker, enable linger and start the manager.
- `usermanager.MemoryLimits(cfg, highMiB, maxMiB)` follows the local developer’s user manager setup. This optional root setup targets only `user-UID.slice` on cgroup v2. The plan shows the [memory limits](https://www.freedesktop.org/software/systemd/man/259/systemd.resource-control.html#MemoryHigh=). Set a positive throttle threshold and pass zero for the maximum to leave it alone. A higher maximum sets a hard limit that can cause the kernel to kill processes in that slice. Apply refuses a new maximum at or below current usage. [systemctl set-property](https://www.freedesktop.org/software/systemd/man/259/systemctl.html#set-property%20UNIT%20PROPERTY=VALUE%E2%80%A6) updates the running slice and saves the settings for future boots. The probe checks both the live values and the systemd control files. Review conflicting settings and UID changes manually before applying.
- [gitupdate](../extensions/gitupdate/) provides `gitupdate.Operation([]gitupdate.Checkout{{Dir: "app", Origin: "https://example.com/dev/app.git"}}, "projects/preview")`. A plain `Dir` is a checkout under `~/projects`. Use `FOLDER/NAME`, such as `work/app`, for one in another folder of the developer’s home. The developer operation `optional/update-repositories` checks exact HTTPS origins, skips local work and any selected home-relative exclusions, and only fast-forwards clean `main` branches. It rechecks eligibility after fetch.
- [aptupdate](../extensions/aptupdate/) provides `aptupdate.Operation()`. The root operation `optional/update-packages` refreshes the apt lists, then runs [`apt-get upgrade --with-new-pkgs`](https://manpages.ubuntu.com/manpages/resolute/man8/apt-get.8.html), which never removes a package. dpkg keeps the configuration files you changed. `needrestart` only lists services, but package scripts can still restart them. Apt runs in the transient unit `outpost-update-packages`, so it continues if your SSH session drops, you press Ctrl-C or the two-hour deadline passes. Outpost then records a failed attempt and releases its lock while the update may still run. Check `systemctl status outpost-update-packages` and its journal before you retry or change anything else. A second run is refused while that unit is active. Afterwards use `doctor --updates` to see what was held back and whether the host asks for a reboot. The extension has offline tests. A real upgrade still needs a disposable guest.
- [tailnet](../extensions/tailnet/) provides `tailnet.Names("example.ts.net")` for a server that joined Tailscale with `--accept-dns=false` and has to reach other machines or [Tailscale Services](https://tailscale.com/docs/features/tailscale-services) by name. Pass your tailnet’s own DNS name. The resource installs `/etc/systemd/dns-delegate.d/tailnet.dns-delegate` and restarts `systemd-resolved` after a change. Only names under that domain go to [Tailscale’s resolver](https://tailscale.com/docs/reference/quad100) at `100.100.100.100`. Every other name keeps the host’s DNS servers. It needs MagicDNS in the tailnet and systemd 258 or newer for [DNS delegates](https://www.freedesktop.org/software/systemd/man/latest/systemd.dns-delegate.html), which Ubuntu 26.04 has. Afterwards check one tailnet name and one public name with `resolvectl query`. The extension has offline tests. The same file contents resolved both kinds of names on an Ubuntu 26.04 server.
- [misepin](../extensions/misepin/) provides the `Go(version)`, `Lazygit(initial)` and `UpdateLazygit()` resources. `NodeCheck(required...)` returns probe text for a developer script’s `Check` field. Use Python 3.11+ and Workbench mise. Use one numeric pin per managed `conf.d/go.toml` or `conf.d/lazygit.toml`. Setup selects the declared Go version and preserves an existing lazygit pin. Explicit lazygit updates use mise’s latest stable version and refuse downgrades. Actions verify the installed program and staged resolution before switching. Checks verify that the developer PATH selects the expected Node, Go or lazygit shim and that it points to Workbench mise. Node and Go checks run the installed executable directly as the developer with a clean environment and compare its version with the pin. They never run mise or its shims. A missing shim needs setup. A conflicting shim or a higher-priority command in `~/.local/bin` needs review. Keep other writers away during updates.
- [t3code](../extensions/t3code/) provides `t3code.CLI()` for Linux amd64. It installs a checksum-verified standalone [T3 Code](https://t3.codes/docs/cli) release as the developer when `~/.local/bin/t3` is absent. Its probe checks the launcher and completed installation without executing them. The optional [user service](#t3-code-user-service) includes this resource.
- [systemd](../extensions/systemd/) provides `VerifyTimer(name, service, timer)` after matching `0644` owned files under `/etc/systemd/system`. Pass the unit stem and both file contents. The setup verifies digests and syntax, then checks both loaded paths and reload states in one systemd query. Stale definitions leave the setup pending. A failed query or a malformed reply for either unit is an error. It never enables or starts the timer. See the [webapp](../examples/webapp/main.go).
- `systemd.Service(name, port)` checks the named service and, for a nonzero port, HTTP 200 on loopback `/healthz`. `systemd.Backup(name, maxAge)` checks the timer, service result and age of `/var/lib/NAME/success`. Have the job update that marker only after verifying the backup. Missing, future or stale markers need attention. A restore still needs an independent drill. Both checks use the unit stem as the script ID and run as root during status.

## Agent build

The [agent build](agent-vps.md) selects a user manager, five developer commands and, on amd64, a T3 Code service. In a machine build, keep its existing components and choose the resources you use.

- [`workspace.Report()`](../extensions/workspace/README.md) installs `outpost-workspace`. Check a port, busy worktrees and suspected abandoned workers. Use [`--handoff`](../extensions/workspace/README.md#pick-up-another-session) to connect active job IDs with launch directories, Git revisions and listening processes. Check `partial` for gaps. It never stops a process or prunes a checkout.
- [`workspace.Checkpoint()`](../extensions/workspace/checkpoint.md) installs `outpost-checkpoint`. Save unfinished Git work without a new commit and restore to a fresh directory with an independently recorded digest.
- [`browser.WithDesktop()`](../extensions/browser/desktop.md) includes the headless helper and `outpost-desktop` for an interactive handoff over SSH. Pick this or `browser.Resources()`, once per component. A desktop needs a running user manager.

## Developer jobs

For a build with both jobs and [headless browser checks](#headless-browser-checks), import `github.com/starbayhq/outpost/extensions/usermanager` and `github.com/starbayhq/outpost/extensions/browser`. This example uses `user-manager` for linger and groups the two helpers under `checks`.

```go
outpost.Main(usermanager.Component, func(outpost.Config) outpost.Component {
    return outpost.Component{
        Name: "checks", Requires: []string{"user-manager"},
        Resources: append(browser.Resources(), usermanager.Jobs()),
    }
})
```

Add `usermanager.Jobs()` to a component’s `Resources` to install `/usr/local/bin/outpost-job`. It needs Python 3 and a running systemd user manager. Enable linger with `usermanager.Component` or `usermanager.Enable` so a job can continue after the last SSH session closes. Run the helper directly as the developer in the worktree. It refuses root.

```sh
outpost-job limits
outpost-job start checks --timeout 300 -- git diff --check
outpost-job list
outpost-job wait checks --timeout 30
outpost-job log checks
```

Use a unique name of up to 63 lowercase letters, digits and hyphens, starting with a letter or digit. Run a foreground command. [systemd-run](https://www.freedesktop.org/software/systemd/man/259/systemd-run.html) keeps the working directory, literal arguments, `PATH` and an explicit `TMPDIR`. The job gets the user manager’s environment and a private [`RUNTIME_DIRECTORY`](https://www.freedesktop.org/software/systemd/man/259/systemd.exec.html#RuntimeDirectory=) for small files and sockets. When launched from an agent in a systemd user slice, the job stays in that slice and shares its limits. A login outside the user manager uses the manager’s default slice. The runtime limit covers processes left in the job’s cgroup. Keep secrets out of names, arguments and output. Systemd records the command. Omit `--timeout` for 24 hours or pass 1 to 86400 seconds.

If a start fails, check `outpost-job list` and `outpost-job status NAME` before retrying. A missing command, missing interpreter or non-executable file can leave a failed job under that name. Review the failure and [match the attempt’s ID](#resume-a-job) before releasing the name.

The helper checks available space and inodes at launch, roughly four times a second while running and at exit. It checks `/`, the launch directory, the developer’s home, `/run/user/UID` and `TMPDIR` (default `/tmp`). Each filesystem needs 10% free up to 1 GiB, plus 10% of its inode pool up to 16,384 inodes where available. If a check fails, the helper refuses the start or asks systemd to terminate that job and its descendants. A watchdog covers a stalled monitor. Check `status` for the reason and inspect the files before restarting.

This is a sampled check. A fast writer can use the remaining space between checks. Other mounts, changes to paths inside a command and processes outside the job can escape observation. A different writer can trigger a stop on a shared filesystem. The helper never prunes project data.

For a large build, [check the job budget](#check-a-job-budget) first. To put a ceiling on one job, pass `--memory-mib N` before `--` with a positive whole number of MiB. This sets [`MemoryMax`](https://www.freedesktop.org/software/systemd/man/259/systemd.resource-control.html#MemoryMax=) for the job’s cgroup, including the supervisor. The command starts only after the helper verifies `memory.max` in that group. A tighter parent limit still applies. Swap settings stay unchanged. The kernel can kill processes that exceed the budget. Omitting the option adds no ceiling.

The next example requires Go and room for a 1 GiB job. Choose a budget that fits alongside other work. Keep temporary files on a filesystem with room until the job stops. Review its contents before cleanup.

```sh
scratch=$(mktemp -d "$HOME/.build-XXXXXXXX") || exit 1
TMPDIR="$scratch" /usr/local/bin/outpost-job check --memory-mib 1024 --json
```

After a `fits` result, start the approved job with the same budget and temporary directory.

```sh
/usr/local/bin/outpost-job start build-42 --memory-mib 1024 -- env TMPDIR="$scratch" go test ./...
```

Once `outpost-job wait build-42` reports `succeeded`, `failed` or `timeout`, check the peak before releasing the name. As the developer, run `/usr/bin/systemctl --user show outpost-job-build-42.service -p MemoryPeak -p MemoryMax`. Replace `build-42` with your job name. `MemoryPeak` shows peak usage in bytes including the supervisor. `MemoryMax` shows the job’s configured ceiling. Treat unavailable readings as unknown. Leave margin for the next build. A running service can already show `Result=success`, so use `wait` to confirm completion.

Use `wait NAME` when the next step depends on success. It returns 0 only for `succeeded`, 1 on job failure or job timeout, 2 on errors (including name reuse during the wait) and 3 for a missing job. Exit 10 means the job was still starting, running or stopping when checked. Wait again without starting a duplicate. The default wait is 30 seconds. Pass `--timeout SECONDS` from 1 to 86400 to change the wait. Allow up to one extra second for the final status check. This never changes the job’s deadline or stops it. A wait tracks the job present on the first check. Use the saved ID to guard that first check after reconnecting.

`list` and `status` show the job name and state. `status` exits 0 for running, starting, stopping or succeeded, 1 for failed or timeout, 3 for missing and 2 on error. For a failure, it reports the exit code, signal or an out-of-memory kill on stderr when systemd identifies one. `log` shows up to 100 recent stdout and stderr entries, capped at 64 KiB. Each start sets a fresh journal identifier so a reused name shows only the new run. It needs a readable [persistent user journal](https://www.freedesktop.org/software/systemd/man/259/journalctl.html). Wait for `succeeded` before treating the command as a pass. The foreground command must propagate any child failures. Names stay reserved until you cancel the job or clear its retained result. Jobs and results do not survive reboot.

### Resume a job

Check the installed helper’s `--help` for `--expect-id`. Run commands as the developer. Save the machine, job name and `job_id` from a successful start. A new job gets a new ID even if it uses the same name.

```sh
outpost-job start checks --timeout 300 --json -- git diff --check
```

After reconnecting, set `id` to the **saved** 32-character lowercase hexadecimal ID. Look up the original job before starting another copy.

```sh
outpost-job list --json
outpost-job wait checks --expect-id "$id" --timeout 30 --json
outpost-job status checks --expect-id "$id" --json
outpost-job log checks --expect-id "$id"
```

`start`, `list`, `status`, `wait` and ID-guarded `stop` accept `--json` and return `schema` 1, `command`, `complete` and `exit_code`. Check these against the request and process result. Usage or identity errors can occur before a report. Keep logs private.

| Result | How to continue |
| --- | --- |
| Start exits 0 | `state` is `started`. Save `name` and `job_id` and wait for the outcome. |
| Start exits 2 with `failure.reason` of `start-unconfirmed` | The manager may have retained a failed job. Use `attempted_job_id` with `status --expect-id` to check this attempt. Never assume the current holder of the name belongs to you. |
| List exits 0 | `jobs` contains active and retained rows. An empty list is `[]`. |
| Status or wait exits 1 | The job failed or timed out. Check `failure` before retrying. |
| Status, wait or stop exits 3 | `state` is `missing` and `job_id` is `null`. The outcome is unknown. |
| Wait exits 10 | The wait ended while the job was still in progress. Repeat with the same ID. |
| Wait exits 0 | The job succeeded. Verify the intended result. |
| Stop exits 0 | `state` is `stopped` for the saved `job_id`. `previous_state` records the state observed before the request. Only `wait` confirms a successful run. |
| Stop exits 2 or the connection drops | Check `status` with the saved ID. A `stop-unconfirmed` error can mean the request reached the manager. Retry only for the original job if still needed. |

List rows and individual status and wait reports contain `name`, `job_id`, `state` and, for observed jobs, `duration_ms`, `peak_memory_bytes` and `failure`. States are `starting`, `running`, `stopping`, `succeeded`, `failed` and `timeout`. Duration measures the supervisor’s monotonic lifetime. Peak memory includes the supervisor and job processes. An unavailable measurement is `null`. The peak of a running job can increase.

`failure` is `null` unless the job failed or timed out. Its `reason` can be `exit-code` (with `exit_code`), `signal` (with the signal number), `timeout`, `oom-kill`, `exec`, `memory`, `space`, `inodes`, `storage-unknown`, `watchdog` or `unknown`. `memory` means the requested limit could not be verified.

On exit 2, treat the observation as incomplete. A stale ID or reuse during a wait gives `id-mismatch` without returning the newer job. A guarded log request also refuses a mismatch. Never retry a mismatched request by dropping the ID.

### Cancel a job or release its result

Check that the **stop line** of `outpost-job --help` lists `--expect-id`. Some older helpers support the flag only for reading. Once you have permission to cancel the work or have finished reviewing the result, use the ID saved at launch.

```sh
outpost-job stop checks --expect-id "$id" --json
```

The helper checks the ID and uses `busctl --user` to address that specific systemd invocation. It waits for confirmation before reporting success. If the name changes hands, the replacement is left alone. `stop NAME` still selects whoever holds the name when the command begins. Agents should always supply the saved ID. If the installed helper lacks guarded stop, leave the job in place and coordinate with its owner.

### Check a job budget

As the developer, run `outpost-job check --memory-mib 2048` for a proposed 2 GiB job. Include the supervisor in your estimate. Use the intended shell, checkout and `TMPDIR`. The check starts nothing and reserves nothing. Rerun it if other work starts or finishes. On helpers without `check` in `--help`, inspect [session limits](#check-session-limits) and available host memory separately.

| Result | Exit | Decision |
| --- | --- | --- |
| `fits` | 0 | The request fits available host memory and both visible memory margins. At least three task slots are free and storage passes the job guard. Leave room for other work. |
| `wait` | 10 | Wait for capacity or reduce the workload. Inspect the shortage before deciding. |
| `unknown` | 2 | At least one required measurement failed. Check that reading and any other reported shortages before starting. |

Add `--json` for `schema: 1`, `command: "check"`, `complete`, `exit_code`, `result`, `requested_memory_mib`, `reasons`, `host_available_bytes` and the [session fields](#check-session-limits). Match the process exit. An unknown result has `complete: false`. Invalid input can also exit 2 without a decision.

Shortages use `host-memory` (Linux `MemAvailable`), `memory-high`, `memory-max`, `tasks`, `space` or `inodes`. Unknown readings use `host-memory-unknown`, `memory-high-unknown`, `memory-max-unknown`, `tasks-unknown` or `storage-unknown`. Check `storage` for the affected locations. CPU and open-file readings are informational.

During startup, `systemd-run`, the supervisor and the command can overlap. A build with many threads needs more slots. A login scope and the eventual job can also have different ceilings. Check pressure, other writers and the previous job’s peak before choosing concurrency. Only the `--memory-mib` option on `start` sets a job limit.

### Check session limits

Run `outpost-job limits` as the developer before choosing build concurrency. It checks the job’s storage requirements and reads process limits and the visible cgroup v2 hierarchy. It prints a JSON object. It starts no job. Check [host memory and swap](operations.md#check-a-build-host) separately. A login shell and a managed job can have different restrictions.

| Field | Meaning |
| --- | --- |
| `memory_high_margin_bytes` | Smallest margin to a threshold where the kernel can slow allocations for memory reclaim |
| `memory_max_margin_bytes` | Smallest margin to a hard memory limit |
| `tasks_margin` | Smallest remaining task count, including threads |
| `cpu_quota_cores` | Tightest CPU quota divided by its period. A value of 0.5 allows half a CPU on average |
| `affinity_cpus` | Number of CPUs in this process’s affinity mask |
| `open_files_soft` | This process’s soft file descriptor limit |
| `storage` | Job guard result for `root`, `work`, `home`, `runtime` and `temporary` |

Each margin subtracts usage at the same level as the limit, including sibling work there. A job’s hard limit can be lower than its parent’s throttle threshold. Check both memory margins and plan around the smaller known value. Zero means at or beyond the limit. `"max"` means no finite limit was visible. `null` means unknown. Shared usage and reclaimable file cache can change immediately. These values do not reserve capacity or predict a safe worker count.

Each storage result is `ok`, `space`, `inodes` or `unknown`. Only `ok` meets both reserves. Check from the intended working directory with the same temporary directory, for example `TMPDIR="$scratch" outpost-job limits`. A single mount can back several locations. Use `df -hT -- . "$HOME" "${TMPDIR:-/tmp}"` to check filesystem types. Large writes to `tmpfs` can consume the memory needed by a build.

To measure inside an approved job, use `outpost-job start sample --json -- /usr/local/bin/outpost-job limits` with an unused name. [Save the job ID](#resume-a-job), wait for success, read the log and release the result with that ID. The result describes that job at the time it ran. A future job can have a different budget.

## Headless browser checks

Append `browser.Resources()...` from [the WebKit package](../extensions/browser/) to a component without an existing `apt-packages` resource. It requests Ubuntu’s `python3-gi`, `gir1.2-webkit-6.0`, `xvfb`, `fonts-dejavu-core` and `fonts-liberation` and installs `/usr/local/bin/outpost-browser`. The fonts support generic CSS families and common substitutes for Arial and Times New Roman. Review the package footprint on small disks. Keep WebKit current through normal Ubuntu updates.

Use the helper as the developer with a trusted local application that is already listening on loopback. It runs [WebKitGTK](https://webkitgtk.org/reference/webkitgtk/2.52.0/migrating-to-webkitgtk-6.0.html) on a fresh [virtual display](https://manpages.ubuntu.com/manpages/resolute/man1/xvfb-run.1.html) with an ephemeral session. It starts no web server and changes no sandbox policy.

```sh
outpost-browser http://127.0.0.1:3000/
outpost-browser http://127.0.0.1:3000/ --size 390x844 --click '#menu' --wait-for 'nav.open'
```

Use an explicit port. The default viewport is 1280×720. The helper expects a successful HTTP response, can click a DOM element on that page, then waits for the selected element to occupy space, fonts to load and two animation frames. It prints the path to a private PNG in `/tmp` on success. Inspect it and remove it when done. An unreachable page, off-origin navigation, missing selector or 30-second rendering deadline fails the check. Use project tests for native pointer events, multi-page actions or other engines.

A click can change application data. Use disposable fixtures and only approved actions. Keep credentials out of URLs and selectors. The page can make network requests. Same-account jobs can read each other’s files. A fresh browser profile prevents accidental session reuse but does not isolate mutually untrusted projects.

## T3 Code user service

On Linux amd64, pass `usermanager.Component, t3code.Component` to `outpost.Main` for the standard `outpost-t3code.service` and its `iproute2` dependency. Use `t3code.Service` for a build with its own unit.

Review the [example unit](../extensions/t3code/editor.service) and embed your copy as a string named `unit`. Keep the foreground server on `127.0.0.1:3773` with `~/.t3` as its home and pairing details out of logs. The build supplies the unit stem, contents and restart policy. The host needs `ss` alongside Core’s `curl` and `jq`.

```go
outpost.Main(usermanager.Component, func(cfg outpost.Config) outpost.Component {
    return t3code.Service(cfg, "editor", unit)
})
```

The component installs `t3code/cli`, publishes the explicit `t3code/update` operation, seeds an absent `~/.config/systemd/user/editor.service` and enables and starts it through `t3code/service`. If another component calls `usermanager.Enable`, set the returned component’s `Requires` to include that component in place of `user-manager`.

The server can start listening before it publishes its runtime record. When the service is active and the record is absent, the service and version checks each allow up to three seconds for it to appear. An existing record is checked immediately. A stale PID still fails the service check even during startup.

The `t3code/service` probe checks the file digest, boot enablement, loaded path, drop-ins and reload state. The active unit’s main PID must match the runtime record and sole loopback listener. An anonymous session request must report an unauthenticated client. A stopped manager or inactive service leaves setup pending. An active service with an invalid runtime version, conflicting listener or failed readiness check stops inspection. Resolve the conflict or changed file manually. Outpost preserves existing developer files. When changing the unit, arrange downtime, disconnect clients, stop the old service and move the reviewed file aside before planning again.

`starbay-outpost status t3code/update` compares the verified launcher version with `serverVersion` in `~/.t3/userdata/server-runtime.json` without running T3 Code. A failed restart can leave the old server healthy. A version mismatch counts as current attention even then. It never schedules setup or a restart. Use `starbay-outpost status t3code` to check service health as well. Once the versions match, a previous nonzero update exit alone counts as history only.

Setup and update also run `t3 status --json` and refuse LAN access, T3 Connect or a second service installed by T3. Before updating, review [maintenance indicators](cli.md#before-maintenance) in `starbay-outpost info --json` and check open T3 Code turns. The updater does not wait for idle sessions. Run `starbay-outpost run t3code/update` from outside T3 Code only after approving a possible interruption. It uses the vendor’s stable updater and restarts only when the running version differs. Verify SSH access afterward. The extension has offline tests for setup, service checks and updates. It provides no rollback.

## Author contract

Give each package one job and its resources stable IDs. Script IDs determine installed paths and operation records. For a complete component, choose a unique component name and export `Component(cfg outpost.Config) outpost.Component` unless you need build-time options. A resource-only package leaves the component name to its caller. Use the standard library and Outpost’s public API, with `outpost.Facts` and `outpost.System` for host access.

Pin extensions and Outpost together with one `github.com/starbayhq/outpost` requirement. Use a local `replace` for a reviewed checkout. For distribution remove it and pin a reachable commit’s Go pseudo-version or a published tag. Expect API changes before 1.0 and retest upgrades.

**Compiled code has the privileges of the process.** Review Go, dependencies and [embedded scripts](security.md#compiled-scripts). Command and file checks provide no sandbox. Use fixed vectors. Run home and tool operations as the developer with `"$USER"` and `"$HOME"`. Scripts running as root receive `"$OUTPOST_DEVELOPER"` even before account creation. Never substitute root or embed secrets.

Declare identical scripts and requirements in both passes, first with zero `outpost.Config`, then with the configuration loaded for plan, status, apply and run. Test catalog equality. Put configuration-dependent decisions in `outpost.Unless` or `outpost.WaitFor` guards.

`Requires` checks order only. Disabled built-ins count. Inspect readiness separately.

| Condition | Result |
| --- | --- |
| Required switch off, permanent conflict or failed query | Return an inspection error. |
| Repairable absence, including a prerequisite an earlier row can supply | Keep setup pending. Apply revisits only pending rows after confirmation. |
| A separate prerequisite needs operator action | Return a reason from a `WaitFor` guard. The row stays visible as waiting until a new plan. |
| Optional work can be omitted | Return an `Unless` guard reason. The row counts as present. |

Probes and children must be silent, bounded, noninteractive and observational. Exit 0 for satisfied, 1 for known unmet. Other exits and execution failures stop inspection. Setup must pass its postcheck. Report health it cannot repair through a separate status check.

Use [testsupport](../testsupport/) to check order, IDs, identities and zero framework writes during plan and status. The fake misses subprocess writes. On a disposable guest compare files and metadata and watch for network and background activity with cold, warm and stale state.

## Discourse example

The [standalone module](../examples/discourse/) enables [stock preparation](baseline.md#docker) with `docker.rootless = true`. Its [entry point](../examples/discourse/main.go) adds `user-manager`, `rootless-docker` and `discourse-dev` in order. None takes extension options. See the [walkthrough](../examples/discourse/README.md) for the build, IDs, first login and recovery. The [composition tests](../examples/discourse/main_test.go) check the build against a fake host.

[`usermanager.Component`](../extensions/usermanager/) adds `user-manager/enable` after the account. It runs as root to enable linger if needed and start `user@UID.service` even when the stock Docker step already created the linger marker. A developer running status cannot run this root probe. Check it as root.

For just the dv CLI on top of the built-ins, pass [`discoursedev.Component`](../extensions/discoursedev/) alone to `outpost.Main`. It needs Workbench, Python 3.11 or newer at `/usr/bin/python3` and Linux exclusive rename support (`renameat2` with `RENAME_NOREPLACE`). Arrange Docker independently for container work.

### dv and mise

Stable [dv v1.0.116](https://github.com/discourse/dv/releases/tag/v1.0.116) ships under the [MIT license](https://github.com/discourse/dv/blob/v1.0.116/LICENSE). Both Linux entries in [checksums.txt](https://github.com/discourse/dv/releases/download/v1.0.116/checksums.txt) match [GitHub’s asset digests](https://github.com/discourse/dv/releases/expanded_assets/v1.0.116). Archive bytes and attestations remain unverified. Arm64 is experimental in Outpost.

| Archive | SHA-256 |
| --- | --- |
| `dv_1.0.116_linux_amd64.tar.gz` | `b9825e6792ad90bda5573076581a6b39de658dac6dabd247530683a89546169e` |
| `dv_1.0.116_linux_arm64.tar.gz` | `ab4db24c163f217f890af046fc415cba56687c448c358a42d30fb04afff69bd4` |

Outpost pins mise v2026.12.6. Its [GitHub backend](https://github.com/jdx/mise/blob/v2026.12.6/src/backend/github.rs#L3438-L3457) prefers the API digest and otherwise looks for a release checksum. Without an expected hash, mise can [generate one from the download](https://github.com/jdx/mise/blob/v2026.12.6/src/backend/mod.rs#L7535-L7542). A successful install alone cannot prove verification.

**Setup.** `discourse-dev/dv` starts at `github:discourse/dv@1.0.116`. Setup requires `/usr/local/bin/mise` to point to Workbench’s [v2026.12.6 binary](../internal/components/pins.go) with the reviewed SHA-256 for this architecture. Workbench can preserve another release. The extension stages just dv in an empty home with an explicit [asset name and checksum](https://github.com/jdx/mise/blob/v2026.12.6/docs/dev-tools/backends/github.md#L538-L551). It creates `~/.config/mise/conf.d/dv.toml` exclusively and keeps later managed pins. An interrupted installation stays pending until setup verifies the active pin, `mise which dv` and the shim on Outpost’s developer PATH.

**Explicit update.** After setup, use the custom binary’s `run discourse-dev/update-dv`. As the developer it checks the active installation and reviewed mise, then trusts [GitHub’s latest stable release metadata](security.md#downloads) for the exact Linux archive and SHA-256. An equal pin stays in place. Downgrades and changed digests for the same version fail. It checks the new executable, offline mise resolution and PATH before replacing the pin atomically. Live updates and interruption tests still need a disposable guest.

**Recovery.** Keep other writers out during the update. After interruption check `status` and the pin. The previous version directory stays available. Finish pending setup with `apply`, resolve conflicts manually and retry the operation. A retry checks any inactive candidate against a fresh verified download. Apply alone never requests a newer version.

**Configuration.** The stock Node seed and separate `conf.d/*.toml` files can coexist. Each additional file may contain a `[tools]` line and one distinct short tool name with a quoted three-part numeric version, such as `go = "1.27.5"`. The extension refuses links, duplicate tools, dv overrides and hooks. Resolve conflicts such as `~/.local/bin/dv` manually. Avoid [dv upgrade](https://github.com/discourse/dv/blob/v1.0.116/internal/cli/upgrade.go#L68-L125), which replaces the executable without checking the published digest.

**Inspection.** For an installed dv, the probe requires a regular `.mise.backend.toml` in the tool’s installs directory. It checks the executable hash recorded in the developer-owned pin and runs [`dv version`](https://github.com/discourse/dv/blob/v1.0.116/internal/cli/version.go) directly from `~/.local/share/mise/installs/github-discourse-dv/<version>/dv`. It sets `DV_SKIP_UPDATE_CHECK=1` to suppress [background requests and state writes](https://github.com/discourse/dv/blob/v1.0.116/internal/cli/update_check.go#L66-L130). It bypasses mise and shims because [config loading](https://github.com/jdx/mise/blob/v2026.12.6/src/config/mod.rs#L5384-L5388) can [write tracking entries](https://github.com/jdx/mise/blob/v2026.12.6/src/config/tracking.rs#L35-L49). The [local fixtures](../extensions/discoursedev/scripts_test.sh) exercise the scripts with simulated tools. Verify PATH in a fresh developer login.

### Rootless Docker

Pass [`usermanager.Component`](../extensions/usermanager/) then [`rootlessdocker.Component`](../extensions/rootlessdocker/) to `outpost.Main`. Set `docker.rootless = true`. Stock preparation can skip conflicts. This extension stops inspection on a disabled switch or a [stock conflict](baseline.md#docker) and reports the reason. Account creation, packages and the user manager can still be pending.

**Prerequisites.** Use a local developer with [linger](https://www.freedesktop.org/software/systemd/man/260/loginctl.html#enable-linger%20USER%E2%80%A6), a running user manager, a writable runtime directory and a working user bus. The developer probe checks [`newuidmap`, `newgidmap` and at least 65,536 subordinate UIDs and GIDs each](https://docs.docker.com/engine/security/rootless/#prerequisites). Probe exit 1 means unmet, 2 means a conflict or query failure and 3 means the operator must resolve the developer’s allocations in `/etc/subuid` and `/etc/subgid` manually. The extension never edits those files. Outpost reports a failed check as CLI exit 1 for probe exits 2 and 3.

[Docker’s Debian packaging](https://github.com/docker/docker-ce-packaging/blob/a6096dc7e15e97f55a60d53b0cccacaf72f766c2/deb/common/rules#L123-L126) supplies `dockerd-rootless-setuptool.sh` in `docker-ce-rootless-extras`. The [29.10.2 source](https://github.com/moby/moby/blob/docker-v29.10.2/contrib/dockerd-rootless-setuptool.sh#L55-L71) selects systemd only if `systemctl --user show-environment` succeeds. Otherwise it gives manual startup instructions. [Both paths](https://github.com/moby/moby/blob/docker-v29.10.2/contrib/dockerd-rootless-setuptool.sh#L334-L459) select `rootless` and reuse an existing context by name. Packaged bytes remain unchecked.

**Manager recovery.** Before querying the user manager, the probes list `user@UID.service` through the system manager. An absent or inactive manager leaves setup pending even if its sockets remain. Apply runs `user-manager/enable` first and checks Docker again. An absent bus socket also means unmet. A failed system query or a failed user bus query with an active manager is an inspection error.

**Setup.** `rootless-docker/setup` plans to enable and start the user service and select the `rootless` context. Outpost can run the developer probe only once its exact file and the account exist. Apply checks again before setup. The action uses `PATH=/usr/bin:/bin` and runs the packaged `dockerd-rootless-setuptool.sh install` without force only when the unit and context are absent and the systemd test passes. A manual fallback fails setup.

When the recognized, enabled Docker unit is `activating/start`, the probes report unmet whether or not its socket has appeared. Setup waits for the start job with `systemctl --user start docker.service` and rechecks the unit before continuing.

**Retry.** With the recognized unit, rerun apply to enable it persistently, start it or finish creating and selecting the context as needed. The extension accepts only the reviewed unit bytes for that PATH, with no drop-ins or socket activation. It refuses ambiguous state such as a socket beside a stopped unit, a context without the unit, malformed metadata or a conflicting endpoint. Selection can rewrite `~/.docker/config.json` only from the default context with no other settings except empty `auths`. The extension refuses to switch a custom selection. Resolve conflicts manually and keep other writers out during apply.

**Verification.** dv invokes the [Docker CLI](https://github.com/discourse/dv/blob/v1.0.116/internal/docker/docker.go#L76-L84) for containers. The setup check requires an enabled, running user service and the selected `rootless` endpoint `unix://$XDG_RUNTIME_DIR/docker.sock` before running plain `docker info` as the developer to verify rootless mode. Outpost uses a clean environment and the probe rejects [Docker overrides](https://github.com/docker/cli/blob/v29.10.2/cli/command/cli.go#L419-L480) and a shadowed CLI. Probes never request a service start or pull an image.

Status checks `rootless-docker/cgroup-driver` for the systemd driver and `rootless-docker/cgroup-v2` for version 2. An unmet check needs attention and schedules no reinstall. Docker can ignore [cgroup limits](https://docs.docker.com/engine/security/rootless/tips/#limiting-resources) without both. Delegation may cover only memory and process counts.

For a recovery test, use a disposable guest. Verify that the manager starts before login after a reboot, then check `docker info` in a fresh developer session. Review [the probe fixtures](../extensions/rootlessdocker/scripts_test.sh) for stopped or conflicting units.

### Developer choices

Leave images, containers, forwarding and pushes to the developer. Scope [GitHub App access](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-an-installation-access-token-for-a-github-app) to the required repositories and permissions. [PR lookups](https://github.com/discourse/dv/blob/v1.0.116/internal/cli/github_pr.go#L60-L85) can use environment tokens or GitHub CLI credentials. Review [environment defaults](https://github.com/discourse/dv/blob/v1.0.116/internal/config/config.go#L197-L205) and [copy rules](https://github.com/discourse/dv/blob/v1.0.116/internal/config/config.go#L533-L627) first. [Running an agent](https://github.com/discourse/dv/blob/v1.0.116/internal/cli/run_agent.go#L133-L137) can pass `GH_TOKEN` and copy host sign-ins into a container. Keep credentials on the host unless transfer is explicitly authorized.

Use a disposable clone for [dv extract](https://github.com/discourse/dv/blob/v1.0.116/internal/cli/extract.go#L168-L314). Check the container’s origin before cloning. Extraction can move aside a mismatched default clone, hard-reset tracked files, clean untracked files and reset branches. Keep valuable work elsewhere.
