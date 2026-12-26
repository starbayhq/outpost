# Recover unfinished Git work

Add `workspace.Checkpoint()` from `github.com/starbayhq/outpost/extensions/workspace` to a component in a custom Starbay Outpost build. The [agent build](../../docs/agent-vps.md) includes it. Run `outpost-checkpoint` as the developer with Core’s Git and Ubuntu’s Python 3.

## Save a trusted checkout

Pause all writers, including agents, builds and editors. Start at the root of one complete checkout with an existing commit. Review `git status --short --untracked-files=all` and the history. Use a private destination outside the checkout and Git storage with room for the history and scratch data.

```sh
outpost-checkpoint save "$HOME/feature.bundle" "new file.txt"
```

The example explicitly includes one new file. Omit that argument for tracked changes only. The helper prints the SHA-256 and counts of included and omitted untracked files. Save the digest independently and copy the bundle off the machine over a trusted route. Keep it private. It is an unencrypted file with mode `0600`. History, staged content and selected files may contain sensitive data.

- The Git bundle holds `HEAD` and its history, the staged tree and the working tree. A linked worktree works. No commit, stash, ref or index update is made in the source. Use a fresh destination each time.
- Selected files must be exact relative paths listed as untracked by Git. Ignored files, unselected new files, other branch tips, stashes, remotes, hooks, local configuration and external object stores such as Git LFS are outside this checkpoint. Git trees store file contents, symbolic links and executable bits. They exclude empty directories, permissions beyond the executable bit and timestamps.
- Finish any merge, rebase, cherry-pick, revert, patch application or bisect first. A clean index during one of these operations can hide commits outside `HEAD`. The helper refuses an in-progress operation. Use a full checkout without submodules, split indexes, intent-to-add, skip-worktree or assume-unchanged entries. The helper refuses unsupported index states. It detects some concurrent changes, but cannot freeze a live filesystem.

## Prove recovery

Work in a private location on the recovery machine. Set `expected` to the saved 64 lowercase hex digits. Use a new destination even when retrying a failed restore.

```sh
outpost-checkpoint restore "$HOME/feature.bundle" "$expected" "$HOME/recovered"
git -C "$HOME/recovered" status --short --untracked-files=all
git -C "$HOME/recovered" diff --cached --stat
git -C "$HOME/recovered" diff --stat
```

The command verifies the digest and reconstructs a detached checkout. Check `HEAD`, staged changes, unstaged edits and new files against your records. Verify the project with its normal checks before resuming. Reconnect remotes and create a branch deliberately. Leave the original and backup intact until recovery is verified. A failed restore can leave a partial destination. A worktree checkpoint covers one checkout only. Back up application state and other machine data separately.
