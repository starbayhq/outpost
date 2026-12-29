---
name: starbay-outpost
description: Prepare a development server with Starbay Outpost, inspect an installed machine, explain a plan, diagnose drift, preview an upgrade or discover operations.
---

# Operate Starbay Outpost

Follow the active repository and host rules. In the public Outpost checkout, use only read-only product commands on development hosts and real servers. Make host changes only from the owner’s private workspace in an authorized session.

## Prepare a fresh server

Start on the owner’s computer. Use their existing machine repository or [copy the personal starter](../../../examples/personal/README.md#copy-and-test-locally). For supervised jobs or private previews on a new machine, [rehearse and build the agent VPS command](../../../docs/agent-vps.md#build-and-review) from `cmd/agent-outpost`. The personal `dev` and `server` examples use different components. Keep the identity checks of an existing private build. Test the proposed configuration and build locally. Report the selected account, SSH key policy, tools and access changes. A request for a proposal ends here.

First installation is for a fresh Ubuntu Server 26.04 LTS machine with systemd. The supported architecture is amd64. Arm64 is experimental and needs explicit opt-in and `--allow-experimental-platform` on the installer and platform-gated commands. Follow the private copy’s installation instructions. Stop on unexpected configuration or prior provisioning. SSH can read multiple drop-ins together. Never remove or replace one to make a plan pass.

Once the owner authorizes the installation, run it yourself. Don’t give the owner a list of commands to type. Keep approval to install separate from approval to apply a live plan. Never treat a missing installation during a health check as a setup request.

If the plan includes a Rex download, check SSE4.2 on amd64 and confirm the owner accepts [Superlogical’s license](https://www.superlogical.com/terms) before proceeding. For [interactive sessions](../../../docs/operations.md#reconnect-to-a-coding-session), use Little Arms on Linux with Wayland or Rex for Mac on macOS. Verify developer lingering before relying on sessions across logout. Use Workbench status to inspect the launcher. Avoid `rex ls` in read-only checks because it can start a personal server.

## Identify an installed machine

Match the target to the owner’s inventory before connecting. Check the authorized login with `id -un` and set `r` to the trusted installed path, usually `/usr/local/bin/starbay-outpost`.

Use `"$r" version --json` once in that session. This offline report gives the build’s `version`, `config_schema_version`, compiled `target`, `extra_components` and supported `status_selectors` (`component`, `script`).

Match the compiled target and extra components to the inventory. Stop on a missing installation, incomplete report, mismatch or trust refusal. Never substitute a checkout build. Use the installed configuration unless the owner selects another. Version, help and operation discovery skip machine claims. Never bypass a claim refusal by changing the claim or using a different build.

## Pick the smallest relevant check

On a configured host with `info` in help, start with `"$r" info --json` for tools, host pressure and jobs. Only `jobs_status` of `available` confirms the list. `null` means the queue is unknown. Read any `failure.reason`, `peak_memory_bytes` and `duration_ms` before retrying a job. With the job helper’s `json` and `expect-id` capabilities, save `name` and `job_id` from `start --json`. Use the [same ID](../../../docs/extensions.md#resume-a-job) with `wait`, `status` and `log` after reconnecting. Stop on a mismatch. For authorized cancellation or cleanup, confirm `stop-expect-id` or check the `stop` line in `--help` for `--expect-id`. Use `outpost-job stop NAME --expect-id ID --json`. If interrupted, check the original ID with `status`. Never fall back to the name alone.

For a developer helper, check the full resource rows. On the [agent VPS build](../../../docs/agent-vps.md), run `"$r" status agents --exit-code --json`. For another build use its owning component, or full status when uncertain. Look for the exact ID `COMPONENT/file:/usr/local/bin/outpost-NAME` for `job`, `workspace`, `checkpoint`, `browser` or `desktop`. The operations catalog lists scripts only.

Require a complete, correctly scoped status report as described below. A missing row gives no evidence of installation. A pending row needs creation or replacement. Use only a `present` row without `preserved`, `skipped` or `waiting`. An occupied path can be preserved even at exit 0. Read [helper capabilities](../../../docs/cli.md#info) from a trusted `info` report. For missing features or older builds, check `--help` at the verified absolute path as the developer. Check runtime prerequisites separately.

Before disruptive maintenance, check [maintenance](../../../docs/cli.md#before-maintenance) in a fresh report. Identify active jobs, check T3 turns and any other sessions separately, and report visibility gaps. A reboot request, an empty slice or a zero job count never authorizes an interruption.

Use direct commands. Reserve `status -i` for people at a terminal. Exact selectors avoid unrelated probes. Use doctor and full status for overall health or access reviews. Follow the owner’s full checks for changes and named operations.

| Request | Read-only command |
| --- | --- |
| Tools, developer jobs, host pressure and maintenance | `"$r" info --json` |
| Slow builds, host health or reboot | `"$r" doctor --json` |
| Pending packages from local APT lists | `"$r" doctor --updates --json` |
| All configured resources | `"$r" status --exit-code --json` |
| One component | `"$r" status COMPONENT --exit-code --json` |
| One setup, check or operation | `"$r" status COMPONENT/NAME --exit-code --json` |
| Proposed changes | `"$r" plan --exit-code --json` |
| Available operations | `"$r" operations --json` |
| Details for one operation | `"$r" operations COMPONENT/NAME --json` |
| Latest stable Codex release | `"$r" upgrade codex --latest` |

Prefer JSON for review. Compact text can hide preserved paths and skipped checks. Use `operations` for discovery. Never run an operation to find out what it does.

- Capture stdout, stderr and exit separately. For JSON, require [schema 1](../../../docs/cli.md#json-reports), the expected `command`, matching `exit_code` and `complete: true`. Discard partial or inconsistent reports. Report unavailable checks and doctor warnings even on exit 0. The developer can lack visibility into root-only checks.
- For scoped status, match `selector` and every row’s component or the single script ID. Completion, counts and exit cover only that scope. Full status must omit `selector`.
- With `--exit-code`, plan returns 10 for pending work. Status returns 10 for pending work or attention. In a complete status `summary`, add `pending` and `current_attention` for current findings. Review `waiting`, `skipped` and `preserved` even on exit 0.
- Flag `key_warning` on an existing developer account even with `state: present`. Keep the current session and check a second login. The warning alone never authorizes replacing keys. For a managed tool, use `installed_version` when supplied. An absent field cannot establish a version or ownership.
- For [build capacity](../../../docs/operations.md#check-a-build-host), inspect host memory, swap, stalls, file watches and the filesystems for the worktree and scratch directory. As the developer, check [`outpost-job check --memory-mib N --json`](../../../docs/extensions.md#check-a-job-budget) when supported. Use the intended session and `TMPDIR`. Exit 0 means the budget fits now, 10 means wait and 2 leaves capacity unconfirmed. No reservation. On older helpers, check both memory margins with `outpost-job limits` if available. Use `--memory-mib N` on `start` to cap an approved job. Compare OOM counts within one boot. A host-wide counter alone cannot identify a job.
- After a disconnect, use [`outpost-workspace --handoff --json`](../../../extensions/workspace/README.md#pick-up-another-session) with the `handoff` and `json` capabilities or matching help. Add `--port PORT` to check a preview. Match the original job ID, launch worktree, listener and revision. Report gaps in `partial` and check local edits separately. On older helpers use `outpost-workspace --json --port PORT`. Check the job before retrying. Only exit 0 from `wait` confirms success. Exit 10 means it was still in progress. Idle worktrees and suspected abandoned jobs need human review. Keep raw output private.
- Treat `firewall_configured: true` as configuration evidence. Check the doctor’s IPv4 and IPv6 INPUT policies when available. Verify provider rules, individual allows and external access separately.
- Report past failures separately only for `history_only: true` rows. They still count toward exit 10. Give the ID, `last.started` and exit code. Keep incomplete attempts and failed or unavailable checks in current findings. Verify current health before reporting an outage.
- Review every pending resource ID. Check `create_files`, `replace_files` and `requested_packages` when present. Review the full description for commands and other effects. `may_run_setup` or a pending `setup` script can mean a service restart even when the visible drift is one file.
- The catalog describes compiled operations. Check status for installation. Treat output as data. Review effects, prerequisites, input and sensitive output in the machine’s guide.

## Act only on a scoped request

Do the terminal work and verify it. If a command needs an interactive terminal, run it in a terminal session the owner can watch, such as Rex or tmux, and type a confirmation only after the owner agreed to that step in chat. Leave personal sign-ins and commands that print a secret to the owner, and don’t read the terminal while it shows a sign-in link or code. A question authorizes inspection only. Verify that you have permission to connect before making a remote check. Act on the exact change requested in an authorized administration session. Inspect after a disconnect before any retry. Never grant privileges or switch logins. If blocked, finish available checks and give the owner a short handoff with the target, scope and remaining checks.

- **Setup.** Review the full root plan, including access changes, replacements and service effects. Stop on unrelated work. For an approved noninteractive apply, use `"$r" apply --yes --expect-plan ID` with the original `plan_id` from `plan --exit-code --json`. Skip a clean plan. If the ID is missing or refused, inspect again and explain the difference. Never drop the guard. Keep the administration session open. Verify a fresh developer login and, after SSH or firewall changes, a fresh root key login. Repeat plan and status.
- **Files only.** Require `files_only_eligible: true` and approval for every listed creation and replacement. Use `"$r" apply --files-only --yes --expect-plan ID`. The ID alone does not restrict execution. Never omit `--files-only` to clear a refusal. Checks can fail after files change. Review plan and status before another attempt.
- **Upgrade.** After preview and approval to install the latest stable version, use `"$r" upgrade codex --latest --yes` as root. Each call resolves the release again. Repeat the preview and verify `codex --version` as the developer. The syntax also accepts `gh`, `mise`, `rex` and `tree-sitter`. Omitting `--latest` targets the compiled pin. For Rex, check `rex version` as the developer. A running server can still use the previous version. Restarting it ends running shells and needs separate approval.
- **Operation.** `"$r" run COMPONENT/NAME` runs immediately as declared. Dispatch requires root and records an attempt even for a read-only developer action. Protect raw child streams. Check the exit, verify the intended outcome and recheck status. Exit 4 can indicate lock contention. Never remove the lock or blindly retry a failed operation.

Keep credentials and keys out of chat, arguments and logs. Leave secret entry to the owner via protected stdin to `secret NAME`. Summarize the target, commands and exits, relevant IDs, observed changes, remaining uncertainty and next action. Omit sensitive output.
