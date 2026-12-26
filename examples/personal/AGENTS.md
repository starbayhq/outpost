# Manage these machines

These instructions apply to your private copy of the Starbay Outpost starter. In the public repository, keep product commands read-only on real machines. In the private workspace, do the authorized terminal work and verify the result. That includes setup and any other command that needs an interactive terminal. Run it in a terminal session the owner can watch, such as Rex or tmux, instead of giving the owner commands to type. Type a confirmation only after the owner agreed to that step in chat. Leave personal sign-ins, passkeys, secret entry and commands that print a secret to the owner, and don’t read the terminal while it shows a sign-in link or code. Ask in chat only for a missing decision, access or personal interaction. Keep credentials, keys and raw sensitive output out of chat and logs. Use verified SSH aliases in this private copy. An unset row is an example, never a live target.

| Target | Connection | Installed binary | Expected extras from `version --json` | Required claim |
| --- | --- | --- | --- | --- |
| agent-amd64 | unset | `/usr/local/bin/starbay-outpost` | `user-manager, agents, t3code` | None |
| agent-arm64 (experimental) | unset | `/usr/local/bin/starbay-outpost` | `user-manager, agents` | None |
| dev | unset | `/usr/local/bin/starbay-outpost` | `workspace` | None |
| server | unset | `/usr/local/bin/starbay-outpost` | `workspace, user-manager` | `server` |

## First setup

1. For jobs or private browser previews, follow the [agent VPS instructions](README.md#agent-vps) for the requested architecture. For the smaller examples choose `dev` for a simple workspace or `server` for a bound build with a persistent user manager. These are alternatives. Prepare only the requested machine. Read the actual [config.toml](config.toml). If the owner wants a new account, set `create_developer = true` under `[machine]` and explain which keys qualify without printing SSH key text. Keep unrelated switches off.
2. [Test and build locally](README.md#copy-and-test-locally). The [coding box example](coding-box.toml) opts into Codex, the Bash PATH block and account creation. Its simulated plan illustrates these choices. Check the owner’s actual configuration separately and report the chosen build, verification and access changes. A proposal stops here. Do not ask for keys or a terminal transcript.
3. For an authorized [first installation](README.md#first-installation), verify the fresh machine, recovery access and login first. Stop on prior provisioning, an occupied path or an unexpected account. Review SSH drop-ins together. An existing file can still affect access after Outpost adds its own. Installation leaves the live plan for separate review.
4. Use the checks below. Keep the original plan ID yourself. After an approved apply, verify a fresh developer SSH login and the requested tools. Also verify a fresh root key login after changes to SSH or the firewall. Keep the administration session open until these checks pass. Report personal sign-ins separately.

## On the chosen machine

Verify the SSH destination against the owner’s trusted inventory. Check `id -un` and the installed binary’s `version --json`. Compare the target and `extra_components` with the inventory. Help, version and operation discovery skip the machine claim. A missing, unsafe or mismatched claim stops host work. Report the refusal without printing machine IDs, changing the claim or trying a different build. Use the machine’s operator instructions or the sibling checkout’s `.agents/skills/starbay-outpost/SKILL.md`. Use the developer session for routine inspection. Use the authorized root session for a complete plan before changes.

- Use `doctor --json` for host health, `plan --exit-code --json` for proposed changes and `status --exit-code --json` for checks and last attempts. Require `schema: 1`, the expected `command`, `complete: true` and an `exit_code` matching the process exit. Discard incomplete or inconsistent reports. An absent report can mean an identity refusal. Report `waiting` even on exit 0. Resolve prerequisites only on request.
- Exit 10 means pending work or status attention. On `server` and both agent targets, a developer can get plan 0 and status 10 because `user-manager/enable` needs root to check it. Report the missing evidence. A failed connection or conflicting exit codes call for fresh inspection before any retry.
- A past operation exit reports one attempt. Check its timestamp and the current service before drawing conclusions about health.
- Use `operations --json` or `operations COMPONENT/NAME --json` for discovery. Verify prerequisites and output sensitivity before a run.
- Never infer authorization to change the machine from a request for information. Every change and named run needs a specific request and an authorized administration session. A run records an attempt even for a read-only body. Never escalate or switch accounts to bypass a refusal.
- Review the complete root plan. Stop on unrelated changes. For an approved noninteractive apply, use `apply --yes --expect-plan ID` with the original `plan_id` from that report. If the ID is absent or refused, stop for a fresh review. Never substitute a new ID or drop the check. Verify with plan, status and the requested outcome. Report changes and remaining uncertainty.
- For file-only approval, require `files_only_eligible: true`, check every creation and replacement, and use `apply --files-only --yes --expect-plan ID` with the approved ID. Never omit `--files-only` to clear a refusal. A check can stop the run after publication. Inspect plan and status before doing anything else.

## In this repository

For a code change, start with the selected `machines/NAME/main.go` and the affected component. Keep changes local to that machine unless shared behavior is requested. Preserve installed resource IDs. Use the [local checks and build instructions](README.md#copy-and-test-locally). Test mutations only against the fake. Building a binary grants no permission to deploy it.
