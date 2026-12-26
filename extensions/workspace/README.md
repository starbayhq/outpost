# Inspect a developer workspace

Add `workspace.Report()` from `github.com/starbayhq/outpost/extensions/workspace` to a component in a custom Starbay Outpost build. It installs `/usr/local/bin/outpost-workspace` as an owned file. The command uses Linux `/proc`, Python 3 at `/usr/bin/python3` and Core’s Git at `/usr/bin/git`. Run it as the developer. It refuses root and mismatched real and effective user IDs.

For unfinished work, [checkpoint and restore a checkout](checkpoint.md) with the separately selectable `workspace.Checkpoint()` resource.

Before starting another preview or build, check what already owns the port. The directory defaults to the current one. A subdirectory of any checkout works.

```sh
outpost-workspace
outpost-workspace --port 5173
outpost-workspace --json --port 3773 ~/projects/app
```

Match the one-based worktree numbers to the order of `git worktree list` in the same repository. The numbers can change as worktrees come and go. `selected` identifies the checkout containing the requested directory. For example, if the port belongs to a different worktree, check that session before choosing another port or reusing the preview.

## Read the evidence

- `listeners` shows listening TCP sockets for your user in the current network namespace. `--port` instead checks that port across users. Only your processes are inspected. Shared sockets can have several holders. A missing PID means the owner was unavailable. The innermost worktree containing the process’s working directory supplies its number. A missing number can mean another project. A listed port may conflict with a new bind. The report does not test the bind or contact the server.
- `bind` distinguishes `loopback-v4` (127.0.0.1), `loopback-v6` (::1), `loopback-other` (the rest of 127.0.0.0/8), `wildcard` (all interfaces for a family) and `other`. IPv4-mapped IPv6 sockets use the IPv4 classification. Match the address, port and worktree before reusing a preview. A wildcard can accept connections from outside the host. Check the service configuration and network rules separately.
- `workers` lists suspected abandoned development tools in this repository and gives the evidence for each. A removed working directory warrants review. Otherwise the process must be at least an hour old, have PID 1 as its parent, have no terminal and have lost both its process group and session leaders. This second check skips visible systemd services. A detached job can still be intentional. Check its owner and supervisor before acting.
- `worktrees` shows Git’s `locked` and `prunable` flags. A process with a working directory, executable or open file under a checkout counts toward `busy_pids`, including in a nested checkout. The helper excludes itself. `review` marks prunable metadata only for a linked, unselected, unlocked checkout with no observed activity and no reported gaps. Check for moved directories and disconnected storage. An idle checkout can contain valuable changes.
- `partial` lists evidence the command could not collect. Check it even on exit 0. Outside Git you still get listeners. Missing permissions, a disappearing process, missing TCP tables or a scan limit can leave gaps. When process details are missing, `unavailable_pids` lists the affected developer processes. Some hosts restrict access to the systemd user manager and its PAM helper. The report still shows Git flags and observed activity, and withholds review suggestions while any evidence is missing. An exited process waiting to be reaped counts as finished only when it has no other threads. This snapshot can miss activity in other accounts or namespaces. Never use an empty result as permission to remove anything.

The command reads Git’s NUL-delimited worktree list with a clean environment, hooks and optional locks disabled. It skips `git status` and file comparisons. It does not refresh the index, stop workers, prune records or write logs. Output omits paths, branches, lock notes, addresses, arguments and environment values. Only recognized executable names are shown. Others appear as `other`.

Git has five seconds, 1 MiB of output and 512 registrations. The scan covers up to 32,768 records per TCP table, 16,384 entries in `/proc` and 65,536 file descriptors in total. Invalid arguments, a missing directory or a refused identity exit nonzero without a report.
