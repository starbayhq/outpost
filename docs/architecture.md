# Architecture

Follow a command through the Go packages, check which account runs it and see what it can leave on the host. The code takes precedence if a guide disagrees. [CLI and configuration](cli.md) · [Security](security.md) · [Test layers](testing.md#test-layers)

## Overview

Starbay Outpost is one static Go binary, `starbay-outpost`, for Ubuntu Server 26.04. Changes require root. It inspects the host, prints a plan, and applies pending resources in a fixed order. Each run reads the live machine instead of a state database. Only the `internal/system` package touches the operating system. Everything above it works on two interfaces, `Facts` (read) and `System` (read and write), so the same code runs against the real host or an in-memory fake.

```text
cmd/starbay-outpost/main.go ─► outpost.Main(extra...)               entry point (outpost.go)
        │
internal/cli        parse ─► compose components ─► dispatch command
        │              │                │
        │        internal/doctor   config · trust · platform · output · apperr
        ▼
internal/engine     Inspect (plan, status, apply) · Apply and Run (shared lock and logs)
        │
internal/components account · core · workbench · baseline · docker, then custom components
        │
internal/resources  Resource: ID() · Inspect(Facts) · Apply(ctx, System)
        │
internal/system     Facts, System, command registries · real_linux / stub / fake
        │
host                files · getent · dpkg · apt-get · useradd · runuser · HTTPS
```

## Design rules

Each rule names the code that enforces it and the test that checks it.

| Rule | Enforced in | Proven by |
| --- | --- | --- |
| Stateless inspect and apply | `engine.Apply` re-inspects every pending resource before `Apply`. Each new apply plans from live state | `TestApplyFailureAndRetryFromLiveState`, `TestApplyAndStatelessRepeat` |
| Preserve foreign entries | `renameExclusive` uses `RENAME_NOREPLACE`, `SymlinkAtomic` refuses replacement, home writes use `dd conv=excl`, `installTool` refuses an existing directory, and apt uses `--no-remove` | `TestRenameExclusiveKeepsForeignDestination`, `TestLinkPreservesForeignEntries`, `TestWorkbenchPreservesForeignPaths`, `TestPackagesOnlyRequestMissingAndStopOnFailure` |
| Opted-in Bash PATH block | `homeItem.editPATH`, composed only when `shell.path_block` is true, uses `mv -T` only from a `.outpost-` stage onto `~/.bashrc` | `TestWorkbenchEditsBashrcAsDeveloper`, `TestWorkbenchSkipsUnsuitableBashrc`, `TestWorkbenchLeavesStageOnConcurrentBashrcEdit`, `TestDeveloperCommandPolicy` |
| Explicit owned-file updates | `RootFile` with `Replace` checks desired bytes and modes. `WriteFileAtomic` and `replaceChecked` protect the target | `TestOwnedFileInspectAndApply`, `TestApplyRefusesNewOwnedFileReplacement`, `TestApplyRefusesNewScriptFileReplacement`, `TestApplyRefusesMissingReplacementTarget`, `TestPlainRootFileRemainsCreateOnly`, `TestReplaceCheckedRevalidatesBeforeRename` |
| Root-only secret storage | `storeSecret` reads bounded stdin after trust checks and publishes through `WriteFileAtomic` without an apply lock or log | `TestSecretExactBytesAndRotation`, `TestSecretRejectsInvalidNamesAndGatesBeforeStdin`, `TestSecretRejectsBadInputWithoutLeaking`, `TestSecretRefusesUnsafeDestination` |
| One lock | `AcquireLock` takes a nonblocking `flock` on `/var/lib/outpost/lock`; `ErrLocked` maps to exit 4 | `TestApplyConfirmationAndLock`, `TestFlockContentionAndRelease`, scenario 09 |
| One plain command log | Apply opens the log after confirmation or convergence. `LogCommand` passes the vector to `output.CommandLog`. `QuoteCommand` quotes it once, masks the next quoted value after a recognized sensitive option or the rest of a `NAME=` argument, and applies `Redact` to the full line | `TestCommandLogQuotesArguments`, `TestCommandLogPreservesArgvAndRedactsPaths`, `TestApplyAndStatelessRepeat` |
| Fixed argument vectors, no shell | `run` uses `exec.CommandContext` with argv; `allowedQuery`, `allowedExecute`, `AllowsDeveloperQuery`, `AllowsDeveloperWrite` | `TestMutationCommandPolicy`, `TestDeveloperCommandPolicy`, `TestReadOnlyBoundary`, `TestCommandBoundaries` |
| Stock apply installs pinned Workbench tools without executing them as root | `installTool` uses `tar` or `gzip` to unpack archives, checks members with `Lstat` and links the tools. Vendor apt packages can run maintainer scripts as root | `TestToolPublication`, `TestMutationCommandPolicy` |
| Developer-home work runs as the developer | `homeItem` and `CreateAuthorizedKeys` use only `DevQuery` and `DevRun`, which wrap `runuser` | `TestDeveloperCommandPolicy`, `TestWorkbenchEditsBashrcAsDeveloper`, scenario 08 |
| Read-only commands stay read-only | The CLI passes `system.NewReadOnly(s)` to `doctor`, `plan`, `status` and `init --print`; it exposes no write method | `TestReadOnlyBoundary`, `TestReadOnlyCommandEntryPoints`, `TestDoctorConfigAtCommandBoundary`, scenarios 01, 06, 10 |
| Only `internal/system` touches the OS | AST scan of module-root Go files, `cmd/`, `internal/`, `extensions/` and `testsupport/` | `TestOnlySystemAccessesHost`, `TestBoundaryScannerControls` |

## Repository map

Repository files and directories

| Entry | Purpose |
| --- | --- |
| `outpost.go` | Public package `outpost`: `Main`, type aliases and constructors for Build on Outpost |
| `stock_ids_test.go` | `TestStockResourceIDs` pins every stock resource ID |
| `cmd/` | `cmd/starbay-outpost/main.go`, the stock entry point: `outpost.Main()` |
| `internal/` | All product packages, listed below |
| `examples/` | Stock starter configuration and the personal, Discourse and webapp modules |
| `packaging/` | Reproducible release builder, stock installer and custom binary installer |
| `testsupport/` | In-memory systems and CLI entry points for testing custom builds |
| `tests/integration/` | Harness for disposable guests and release checks, with its scenarios and fixtures |
| `.github/workflows/ci.yml` | CI jobs |
| `docs/` | [Product](product.md), [architecture](architecture.md), [code tour](code-tour.md), [CLI](cli.md), [security](security.md), [roadmap](roadmap.md), [testing](testing.md), [operations](operations.md), [decisions](decisions.md), [workbench pins](workbench.md), [host baseline](baseline.md) and [Build on Outpost](build-on-outpost.md) |
| `extensions/` | Optional Go packages that provide components or resources for custom builds |
| `branding/` | [Approved satellite artwork and checksums](../branding/README.md). The binary does not load these files. |
| `go.mod`, `go.sum` | Module `github.com/starbayhq/outpost`; one dependency, `github.com/BurntSushi/toml` v1.6.0 |
| `AGENTS.md`, `CONTRIBUTING.md`, `SECURITY.md` | Agent rules, contributor guide, vulnerability reporting |
| `README.md`, `LICENSE`, `THIRD-PARTY-NOTICES.md` | Overview, MIT license, the embedded LazyVim notice shipped in every archive |
| `.editorconfig`, `.gitignore` | Editor settings, ignored paths |

The packages below make up the stock binary, test support and release builder. [How to count a change](../CONTRIBUTING.md#run-the-checks)

| Package | Responsibility | Main files and key identifiers |
| --- | --- | --- |
| `outpost` | Public Build on Outpost API | `outpost.go` defines `Main`, `CommandName`, `Script`, `AptPackages`, `PinnedTool`, `DeveloperDir`, `DeveloperFile`, `RootFile`, `OwnedFile`, `SecretPath` and `Unless` |
| `cmd/starbay-outpost` | Stock binary | `main.go` |
| `internal/cli` | Arguments, composition, dispatch, confirmation, `init`, secret storage | `args.go` parses options. `cli.go` dispatches commands. `json.go` builds structured reports. `interactive.go` browses filtered status rows and refreshes the original selection. `operations.go` lists compiled operations. `compose.go` binds components and command permissions. `configured.go` loads configuration and routes plan, status, apply and run. `confirmation.go`, `init.go` and `secret.go` handle their respective inputs |
| `internal/engine` | Plan, status, apply and run | `plan.go` reports inspection results. `apply.go` applies confirmed work. `run.go` executes named operations. Both mutations use `acquireLock` and `openLog` |
| `internal/components` | Built-in registry and workbench resources | `registry.go` orders the components. `core.go`, `baseline.go`, `docker.go` and `workbench.go` compose them. `pins.go` holds `workbenchTools`, `pinned_tool.go` inspects launchers, `home.go` manages home items and the embedded `lazyvim/` seed, and `bashrc.go` handles the PATH edit |
| `internal/resources` | Resource interfaces, inspection and publication | `resource.go` defines `Resource`, `Component`, `Inspection`, `Describe`, `WithID`, `Unless` and `Vectors`. `rootfile.go` publishes files. `script.go` binds scripts, checks their health and reads their last attempts. `packages.go` implements `Packages`. `account.go`, `keys.go` and `symlink.go` handle accounts, initial keys and links |
| `internal/doctor` | Read-only health report | `doctor.go` combines access, health, package and firewall findings with machine-readable measurements |
| `internal/ufw` | UFW configuration | `config.go` shares trusted settings between doctor and baseline. Only activation needs the saved-rule and template checks |
| `internal/config` | Strict TOML schema 1 | `config.go`: `Config`, `Parse`, `Starter`, `DeveloperName`; `schema.go`: `Validate`, `Problems` |
| `internal/trust` | Ownership and mode checks on a resolved path | `trust.go`: `Check`, `Running` |
| `internal/platform` | Platform policy | `platform.go` reads identifiers, checks the supported release and architectures and requires systemd before changes |
| `internal/distro` | Compiled [Linux target](porting.md) | `ubuntu.go` supplies the release, GNU executable prefix, service and package names. `ubuntu/` holds the signed vendor source definitions |
| `internal/output` | Terminal reports, command logs and redaction | `output.go`: `Writer`, `CommandLog`; `redact.go`: `Redact`, `QuoteCommand` |
| `internal/apperr` | Exit codes | `errors.go`: `Error`, `New`, `Code` |
| `internal/paths` | Command name and shared host paths | `paths.go` defines `Command`, `Config`, `Secrets`, `StateDir`, `Scripts`, `Logs`, `ApplyLock` and `ValidName` |
| `internal/version` | Release identity | `Version`, `ConfigSchemaVersion` (1) |
| `internal/system` | The only host boundary | `system.go`, `host.go`, `real_linux.go`, `command_linux.go`, `write_linux.go`, `developer.go`, `developer_linux.go`, `download_linux.go`, `provision.go`, `apt.go`, `policy.go`, `audit.go`, `account.go`, `stub.go`, `terminal_*.go` |
| `internal/system/systemtest` | In-memory fake host (test helper) | `fake.go` records calls. `files.go` models nodes and files, `developer.go` models home operations, and `provision.go` models privileged commands, locks and logs. `ubuntu.go` and `workbench.go` supply host and tool fixtures |
| `testsupport` | Public fake and CLI test entry points | `fake.go` provides `New`, `Ubuntu`, `Workbench`, `Run` and `RunForMachine` |
| `packaging` | Reproducible release builder (`package main`) | `build-release.go` |

The [personal](../examples/personal/), [Discourse](../examples/discourse/) and [webapp](../examples/webapp/) examples are separate modules. Each resolves the public package through `replace github.com/starbayhq/outpost => ../..`.

## Package dependencies

Internal imports from `go list -f '{{.ImportPath}}: {{join .Imports " "}}' ./...`, identical for `GOOS=darwin` and `GOOS=linux` except that `internal/system` adds `internal/paths`, `net/http` and `os/exec` on Linux. The `internal/` prefix is omitted.

```text
cmd/starbay-outpost ─► outpost ─► cli, components, config, distro, paths, resources, system
cli        ─► apperr components config distro doctor engine output paths platform resources
              system trust version
doctor     ─► apperr config distro paths platform resources system trust ufw
engine     ─► apperr output paths resources system
components ─► config distro paths resources system ufw
ufw        ─► distro system
resources  ─► config output paths system
platform   ─► apperr distro paths system
trust      ─► system
output     ─► system
config     ─► version, github.com/BurntSushi/toml
system     ─► distro, paths (Linux only)
systemtest ─► distro paths system   testsupport ─► outpost cli components paths systemtest
paths      ─► distro
packaging  ─► version             apperr, distro, version ─► standard library only
```

The layering rule: imports point down the diagram. `system` imports only `distro` and `paths` from this module. `engine` does not know about components or configuration. `components` and `resources` never import `cli` or `engine`. Only `cli` and `outpost` see everything. Product code never imports `systemtest`.

## Platform and boundary

### The `System` interface

`Facts` is the read surface; `System` embeds it and adds writes (`system.go`).

| Group | Methods |
| --- | --- |
| Files | `ReadFile` (regular files, 8 MiB cap), `Stat`, `Lstat`, `Readlink`, `Resolve` |
| Identity | `Executable`, `LookupUser`, `LookupUID`, `Users`, `Euid` |
| Host | `OS`, `DiskUsage`, `Getenv`, `IsTerminal`, `Now` |
| Commands | `Query` (allow-listed reads), `DevQuery` (developer `test` and `cat`) |
| Writes (`System` only) | `MkdirAll`, `WriteFileAtomic`, `SymlinkAtomic`, `AcquireLock`, `NewLog` |
| Privileged actions (`System` only) | `ExecuteContext`, `DevRun`, `DevExecute`, `CreateAuthorizedKeys`, `InstallTool` |

Value types: `File` (mode, UID, GID, links), `User`, `Result` (code, stdout, stderr), `Tool` and `Asset`. Errors include `ErrReadOnly`, `ErrLocked`, `ErrUnsupported` and `ErrInspectionLimit`.

`WriteFileAtomic` either creates or replaces a file. Creating over an existing entry returns `fs.ErrExist`. Replacing a missing file returns `fs.ErrNotExist`.

### Implementations and build tags

| Implementation | Files | Build | Behaviour |
| --- | --- | --- | --- |
| `realSystem` | `real_linux.go`, `command_linux.go`, `write_linux.go`, `developer_linux.go`, `download_linux.go` | `linux` | The real host |
| `unsupported` | `stub.go` | `!linux` | Filesystem, account and command operations report `ErrUnsupported`. The embedded `host` supplies the OS, effective UID, clock, environment and terminal state. Platform-gated commands exit 3 |
| `host` | `host.go`, `terminal_darwin.go`, `terminal_other.go` | all | `OS`, `Now`, `Euid`, `Getenv`, `IsTerminal`, `InterruptContext` |
| `Fake` | `internal/system/systemtest/` | all | In-memory nodes, accounts, scripted commands and a call log |
| `readOnly` | `system.go` | all | Wraps `Facts`; refuses unlisted `Query` and `DevQuery` vectors |

Untagged files let the same tests run on macOS and Linux. They cover the command predicates in `policy.go` and `developer.go`, directory trust in `provision.go`, login shells in `account.go` and package queries in `apt.go`.

### Running commands

`run` in `command_linux.go` executes commands with these limits.

- **Argument vectors only.** `exec.CommandContext(program, argv[1:]...)` passes arguments directly. A bare program name resolves to `/usr/bin/<name>`, and `sshd` and `useradd` map to `/usr/sbin`. Developer commands name GNU coreutils as `/usr/bin/gnu<name>`. For a declared script, the kernel uses the interpreter in the verified file's shebang.
- **Environment.** `commandEnv`: `PATH=/usr/sbin:/usr/bin:/sbin:/bin`, `LANG` and `LC_ALL` set to `C.UTF-8`, `DEBIAN_FRONTEND=noninteractive`, `NEEDRESTART_MODE=l`. Working directory `/`. Nothing is inherited from the caller. Outpost sets its process umask to `022` at startup.
- **Root scripts.** For a compiled action or probe with `As: "root"`, `run` adds `OUTPOST_DEVELOPER` to the child's environment. `BindRootScript` carries the validated `machine.developer` in the call context. The execution identity stays root, so dispatch requires EUID 0, skips the account lookup and logs only `[path]`.
- **Timeouts.** A positive timeout is required. Queries and built-in home operations use `queryTimeout` (15 s). `DevExecute` takes a timeout from the resource. Owned-file follow-ups have 1 min each. `apt-get update` has 15 min, `apt-get install` 30 min and `useradd` 1 min. Tool download and unpack share `toolTimeout` (10 min). Timeout or cancellation returns result code 124, and `WaitDelay` is 1 s.
- **Cancellation.** Every command except a query runs in its own session, and cancellation sends `SIGKILL` to that process group. `apt-get install`, `ufw` and `useradd` get no signal, because they would stop partway. `stepMode` makes that choice. Outpost waits for these commands without a limit, and `WithWaitNotice` tells the operator which one is still running.
- **Output.** `limitedBuffer` caps stdout and stderr at 8 MiB each; overflow fails the call. `DevRun` and unpacking discard output.
- **Logging.** `execute` calls `LogCommand` before running. Queries are logged only after `WithQueryContext` attaches the apply log, which happens after confirmation.

`DevExecute` runs `/usr/sbin/runuser -u NAME -- /usr/bin/gnuenv -i -C HOME` followed by these assignments and the admitted vector. It passes no stdin payload. Cancellation covers the wrapper’s process group. Go waits for the direct child. This covers foreground children that stay in the group. [Developer execution rules](security.md#writes-in-the-developers-home)

```text
PATH=HOME/.local/bin:HOME/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin
LANG=C.UTF-8 LC_ALL=C.UTF-8 HOME=HOME USER=NAME XDG_RUNTIME_DIR=/run/user/UID
```

### Command registries

The read-only wrapper rejects unlisted `Query` and `DevQuery` vectors with code −1 and the `ErrReadOnly` diagnostic. The Linux executor returns `fs.ErrPermission` for unapproved write commands.

| Registry | Function | Admits |
| --- | --- | --- |
| Queries | `allowedQuery` | `dpkg --print-architecture`, `dpkg --audit`, `apt-config dump`, the fixed `AptPending`, `FailedUnits` and `FilterChains` vectors, `/usr/sbin/iptables-nft-save` and `/usr/sbin/ip6tables-nft-save` without arguments, `systemctl is-system-running`, `sshd -T -C user=root`, `dpkg-query -W -f PackageFormat NAME...`, `sudo -n -l -U NAME` |
| Executes | `allowedExecute` | the one `useradd` vector; `apt-get --error-on=any update`; `apt-get install -o DPkg::Lock::Timeout=300 --assume-yes --no-install-recommends --no-remove -- PKG...` |
| Developer reads | `AllowsDeveloperQuery` | `test -e/-L/-f/-d/-r/-w/-x/-s/-O PATH`, fixed parent and access expressions, `stat --printf=. PATH` and `cat -- PATH` inside the home |
| Developer writes | `AllowsDeveloperWrite` | `mkdir -p --`, `dd of=PATH conv=excl status=none` (only `dd` takes stdin), `chmod 0600/0644/0700/0755 --`, `mkdir -m 0700 --` to reserve `~/.ssh` or a private PATH stage, and `rmdir --` and `mv -T --` for the PATH edit |
| Invocation policy | `SetCommands` | Component query and root execute predicates, plus exact root and developer vectors declared on resources |

`allowedExecute` selects the `useradd` rule by program name and argument count. A three-package `apt-get install` also has 11 arguments and goes through the usual apt option and package-name checks. Names match `packageName` and `accountName`. Home paths must pass `homePath`: lexically normalized, absolute, inside a home that is not `/`, for a UID above 0. Three internal commands bypass the registries by construction: `getent -- passwd [KEY]` in `passwd`, and `tar` and `gzip` in `unpackTool`. `ExecuteContext`, `DevRun` and `DevExecute` also require EUID 0. `DevExecute` requires a current developer account with UID at least 1000 and rejects an empty program, a leading hyphen or an equals sign in the program string.

### Import and call bans

Outside `internal/system`, `TestOnlySystemAccessesHost` parses the module-root Go files and every Go file under `cmd/`, `internal/`, `extensions/` and `testsupport/`, and rejects imports of `os/exec`, `os/user`, `syscall`, `net` and `net/*` except `net/url` and `net/netip`; any `os.X` selector; and `filepath.Walk`, `WalkDir`, `Glob`, `EvalSymlinks` and `Abs`, including through aliases and dot imports. `outpost.go`, `internal/cli` and `cmd/` may use `os.Args`, `os.Stdin`, `os.Stdout`, `os.Stderr` and `os.Exit`. `TestBoundaryScannerControls` proves the scanner catches each form. `packaging/` is outside the scan: it is the release builder, a development tool that is not part of the product binary.

### Platform gate

`platform.Inspect` checks the kernel, then reads `ID` and `VERSION_ID` from `/etc/os-release` on Linux. Duplicate identifiers stop inspection. Only Ubuntu 26.04 proceeds to `system.Architecture` and `/proc/1/comm`. `Supported` accepts amd64, or arm64 with `--allow-experimental-platform`. For `apply`, `init`, `secret`, `run` and `upgrade TOOL --yes`, `RequireMutation` also requires systemd as PID 1. Either refusal exits 3 before any write.

`internal/system/apt.go` defines the dpkg and apt argument vectors used by both callers and command admission. Tool inspection, installation and upgrade use the same architecture query as the platform gate. Components take their ordered package lists from `internal/distro/ubuntu.go` and keep their own resource IDs, opt-ins and vendor source guards.

## Facts

Within one `plan` or `status`, `ReportFacts` reuses identical dpkg architecture and package queries and the `sshd` settings for root. For the selected components, Outpost also combines unguarded, unqualified package lists into a single query and reuses the validated results by name. If the combined response fails validation, each resource makes its normal request. A guard always runs before its resource is inspected. Outpost can reuse a negative home symlink check for the same account when the parent chain stays trusted and searchable. The cache excludes entries inside the developer's home. Identity checks, guards and probes still run. Apply uses live queries throughout. Interactive refresh starts a fresh report.

`MissingPackages` queries each distinct name once in a single batch per resource. It restores declaration order, including repetitions. If any name has an architecture qualifier it uses individual queries because dpkg can omit the architecture in its output. Each requested name needs one unambiguous result. On exit 1, only an explicit missing-package diagnostic accounts for an absent row.

| Fact | Source | Consumers |
| --- | --- | --- |
| Platform | `/etc/os-release`, `dpkg --print-architecture`, `/proc/1/comm` | `cli`, `doctor`, `pinnedTool`, `InstallTool` |
| Accounts | `getent -- passwd` | `Account`, `homeItem`, `init`, `doctor`, `DevQuery` identity check |
| Packages | `dpkg-query` via `MissingPackages` and `PackageStatus` | `Packages`, one shared doctor query for UFW, SSH and automatic updates, with individual fallback on errors |
| Root SSH policy | `sshd -T -C user=root` via `RootSSHSettings`, root only | `Account` key seeding, doctor |
| Root keys | `/root/.ssh/authorized_keys` and `authorized_keys2` | `rootKeys` |
| Developer home | `DevQuery` `test` and `cat` | `Account`, `homeItem`, doctor |
| Trust | `Resolve`, `Lstat` chain, `Executable` | `trust`, `TrustedDirectory` |
| Host health | `DiskStats`, `/proc/meminfo`, the `oom_kill` counter, CPU, memory and I/O pressure, inotify limits, the failed unit count, UFW settings and INPUT policies, opt-in local APT candidates, `dpkg --audit`, `apt-config dump`, `systemctl is-system-running`, `sudo -n -l -U`, `/run/reboot-required` | `doctor`. The swap resource also reads free space on `/` |
| Environment | `TERM`, `NO_COLOR`, `SUDO_USER`, terminal state, clock | `output`, `init`, `confirm`, log name |

## Resources

```go
type Resource interface {
	ID() string
	Inspect(system.Facts) (missing bool, message string, err error)
	Apply(context.Context, system.System) error
}
```

`Inspect` receives read-only facts. The engine uses `resources.Describe` to distinguish pending work from status-only attention. It rechecks pending resources before calling `Apply`. A `Component` has a name, optional `Requires`, ordered resources, and optional `Query` and `Execute` predicates (`resource.go`).

| Inspection result | Plan and status line | Apply | Exit code |
| --- | --- | --- | --- |
| `missing`, no error | `pending  ID  message` | Confirmed, re-inspected, applied in order | 10 with `--exit-code`, else 0 |
| Script health or last attempt needs attention in status | `attention  ID  message` | Status alone schedules no apply work | 10 with `--exit-code`, else 0 |
| `WaitFor` guard gives a reason | `waiting  ID  message` | Deferred until a new plan | 0 unless status needs attention |
| not missing, no error | `present  ID  message` | Skipped | 0 |
| error | `ID  message` if a message exists, then the error | Stops before confirmation; no log | 1 |

Preserved foreign entries, manual SSH steps and the manual PATH block are `present` with a message. `Unless` uses the same state when its guard returns a reason, such as a missing secret. That resource alone does not make `status --exit-code` return 10. A guard error stops inspection. A disabled switch removes the resource from the component.

| Type | File | ID | `Inspect` reads | `Apply` does | Refuses or asks for a manual step |
| --- | --- | --- | --- | --- | --- |
| `Account` | `internal/resources/account.go` | `account/user-account:<dev>` | `getent`; `/home` trust; proposed home; one developer `test` for a readable, nonempty key file; `rootKeys` | `useradd`, reread the account, then `CreateAuthorizedKeys` if keys qualify | Error: UID below 1000, lookup failure, absent without `create_developer`, occupied home. Manual: missing, empty or unreadable key file; ineligible root keys |
| `Packages` | `internal/resources/packages.go` | `core/apt-packages:tools` | One `dpkg-query` for the core list, shared with eligible lists in reports | `apt-get update`, recheck, install only the still-missing names | Error: incomplete dpkg state. An apt failure stops apply with up to four redacted diagnostic lines |
| `Packages` under `Unless` | `internal/resources/packages.go` | `baseline/apt-packages:tailscale`, `docker/apt-packages` | The vendor's source guard, then `dpkg-query` for its list | Refresh apt lists and install still-missing packages | `RootFile.SkipIfOccupied` gives the whole vendor group a reason to skip a conflicting source. [Vendor source rules](baseline.md#shared-rules) |
| `Symlink` | `internal/resources/symlink.go` | `core/symlink:/usr/local/bin/fd` | Trusted parent, `Lstat`, `Readlink` | Check that `/usr/bin/fdfind` exists, `SymlinkAtomic` | Any other entry is present and left alone |
| `RootFile` | `internal/resources/rootfile.go` | `root-file:<path>` | Trusted existing parent, `Lstat`, eligible content | Exclusive creation, root:root `0644` by default | An occupied destination stays in place. Refuse an invalid path, mode or desired size. Used by built-in and custom components |
| `OwnedFile` | `internal/resources/rootfile.go` through `outpost.OwnedFile` | `file:<path>` | Trusted parent chain, `Lstat`, mode and eligible content | Create missing parents, then create or replace the file and run declared follow-ups in order | Preserve foreign occupants. Refuse an unsafe parent or invalid path, mode or desired size |
| `pinnedTool` | `internal/components/pinned_tool.go` | `workbench/tool:<name>` | Architecture, launchers, managed targets, version directory | `InstallTool` | Error: partial launchers, unsafe target, version directory without launcher. All-foreign launchers: present |
| `homeItem` | `internal/components/home.go` and `bashrc.go` | `workbench/home:<path>` | Developer `test -L/-d/-e/-x` on each parent, then the target; `cat` for `.bashrc` | `mkdir -p`, `dd conv=excl`, LazyVim seed, or the PATH edit | A linked or non-directory parent: present, left unchanged. Unsuitable `.bashrc`: manual block |

`OwnedFile` uses `RootFile` with `Replace` enabled. Zero mode defaults to `0644`, and bits outside `0755` are refused. Desired content can be at most 8 MiB. An eligible existing file above that limit is pending replacement. An eligible file is regular, root:root and single-link. A file with matching bytes and mode is present. The plan shows `Create` or `Replace` for each pending owned file, with its path, mode and ordered follow-up vectors. A fresh creation uses exclusive publication. Before replacing a file, the writer rechecks the destination's identity and eligibility. If the file is gone by then, apply stops without creating it and asks for a new plan. [File safety](security.md#managed-files)

`WithID` wraps any resource with a new ID. It, `Unless` and `WaitFor` preserve optional command declarations.

## Components

`components.All(cfg)` returns the built-ins in apply order. The order matters: the account exists before home items are created, and packages exist before the `fd` link.

### Component registry

| Component | Source | Manages |
| --- | --- | --- |
| `account` | `internal/components/registry.go` | Opt-in developer account and initial SSH keys |
| `core` | `internal/components/core.go` | Required apt packages and the fd link |
| `workbench` | `internal/components/workbench.go` | Pinned tools, developer directories and seeds, and optional Bash PATH block |
| `baseline` | `internal/components/baseline.go` | Optional SSH drop-in, UFW setup, swap and sysctl tuning, and Tailscale apt source, update origin and package |
| `docker` | `internal/components/docker.go` | Optional rootless Docker: unit masks, `nf_tables` module, apt source, packages and developer linger |

`TestDocumentedComponentRegistryOrder` checks this table against `components.All`.

### Account and core

`account` holds one `Account` resource. `machine.developer` names it and `machine.create_developer` allows creation. Creation runs the one `useradd` vector in `allowedExecute`: a home under `/home`, `/bin/bash`, a private group, an empty supplementary group list and a locked password. Keys are seeded only in the same apply and only when `rootKeys` finds qualifying keys: root `PermitRootLogin` is `yes`, `prohibit-password` or `without-password`; `PubkeyAuthentication yes`; `AuthorizedKeysFile` names only the two stock root files; `/root/.ssh` and the files are root-owned and not group or world writable. `plainKey` accepts Ed25519, RSA, ECDSA and their security-key forms, decodes each blob strictly and drops comments. The plan shows only counts and types.

`core` holds `Packages` with `git`, `curl`, `ca-certificates`, `jq`, `unzip`, `ripgrep`, `fd-find`, `fzf`, `neovim`, `gcc`, `g++` and `make`, then `Symlink` from `/usr/local/bin/fd` to `/usr/bin/fdfind`. No configuration key changes it.

### Workbench

`workbench(cfg)` starts with a `pinnedTool` for each of mise, tree-sitter, gh and rex, then codex when `agents.codex` is true. The `homeItem` resources cover `~/projects`, `~/.local/bin`, `~/.config`, `~/.config/mise/config.toml` (Node 26.15.0) and `~/.config/nvim` (the embedded LazyVim starter). They also cover `~/.codex/AGENTS.md` when `agents.codex` is true and `~/.bashrc` when `shell.path_block` is true.

## Engine

By default, `engine.Inspect(facts, components, writer)` prints one heading per nonempty component and one entry per resource. A multiline message continues on indented lines. It stops at the first inspection error. Plan and status report waiting and pending counts separately, or `Nothing to change.` when neither applies and status needs no attention. Status also reports script health and the most recent operation attempt. When a script needs attention, the total counts both `attention` and `pending` entries. If any completed failures are the only reason for attention on their rows, status splits that total into current findings and history. Both groups still count toward exit 10 with `--exit-code`. [Plan and status](cli.md#plan-and-status)

Plain text, JSON and the interactive status browser share `engine.InspectRows`. It calls `resources.Describe` once per row, reports the state to the selected renderer and collects pending work. Script health, validated attempt records, guard skips and file decisions come directly from `Inspection`. An inspection error stops both renderers on the same row.

`engine.Apply(ctx, system, components, writer, confirm)`:

1. Check `/var/lib/outpost/logs` and its parents with `TrustedDirectory`, allowing missing parts. Create `/var/lib/outpost` (0755) if absent.
2. `AcquireLock("/var/lib/outpost/lock")`. A held lock returns `apperr.Locked` (exit 4) at once. There is no wait.
3. Inspect each resource on read-only facts. `resources.Describe` follows `WithID`, `Unless` and `WaitFor` wrappers. Each pending inspection keeps the planned action for each file and the direct package names alongside the description. A bound script's body and companion check share one row and have independent file actions. An inspection error stops apply.
4. Pass the pending rows to the confirmation callback, even for an empty plan. For `apply --yes --expect-plan ID`, compare the [reviewed plan](cli.md#apply) using the same inspection. Linux streams the running image through SHA-256 without loading it into memory. For `--files-only`, reject the whole plan unless every pending resource is an eligible owned file or bound script. No setup action is bound in that mode. Interactive confirmation only prompts for pending work. Revalidate the claim, executable trust and parsed configuration. A mismatch, decline or failure stops here.
5. Create the logs directory (0755) and `NewLog` at `logs/apply-<UTC yyyymmddThhmmssZ>-<RunID>.log`. Print its path. A converged run still opens a log.
6. Attach the log with `WithCommandLog` and `WithQueryContext`.
7. Check for cancellation and recheck each pending resource in order on live, read-only facts. An `Unless` guard can see files created by an earlier resource and skip its own change. For a skipped or satisfied item, print `present` and continue. A blocked `WaitFor` item prints `waiting` even in compact mode. Stop if a file action changes or the direct package request grows. Print `Applying ID` and check for cancellation before calling `Apply`. `ApplyPlanned` passes the review through the resource context to the file writer and package installer. The installer repeats its check after refreshing apt lists. A custom wrapper that exposes only the package description must preserve the exact request. Recheck errors and creation conflicts report the ID and reason. Other resource failures also name the log.
8. Close the log, release the lock, finish any wait notice, then end an open progress line. In this order blocked output cannot keep the lock after the last command ends, and the notice and the progress line never write at once.

With [compact reports](cli.md#compact-reports), inspection omits headings and most present rows. SSH key warnings stay visible. Those warnings and fresh script installations can supply shorter descriptions. The engine still checks each progress write before applying the resource. `Writer.EndProgress` finishes a group of dots when the component changes, before a setup action and when apply returns.

After a full apply report whose plan included `account`, `workbench`, `baseline` or `docker` work, `nextSteps` prints the developer's runtime, editor and Git setup. Enabled switches add instructions for Codex sign-in, rootless Docker setup, a fresh SSH login or Tailscale enrolment.

## CLI

`outpost.Main` passes `os.Args`, `system.New()`, the standard streams and the extras to `cli.Run`, and exits with its code. On Linux, `system.New()` sets the process umask to `022`. `Run` calls `InterruptContext` for `apply`, `run`, upgrades with `--yes` or `--latest` and, in builds with extra component factories, `plan` and `status`. The context cancels on SIGINT and SIGTERM. It ignores SIGHUP and SIGPIPE with `signal.Ignore`, and ignored signals stay ignored across exec. A dropped SSH session can prevent further progress output, and a child writing to a disconnected pipe can fail. `TestInterruptContextSurvivesHangup` and `TestInterruptContextCancelsOnInterruptAndTerminate` cover signal handling.

`Run` and `RunContext` parse the arguments and pass the result to `dispatch`. It holds the `invocation` mutex through command selection, execution and policy cleanup. Both `testsupport` entry points use `RunContext` to leave the test process’s signal handlers alone.

1. `parse` accepts one command (`version`, `init`, `doctor`, `plan`, `apply`, `status [COMPONENT | COMPONENT/NAME]`, `upgrade TOOL`, `secret NAME`, `operations [COMPONENT/NAME]`, `run COMPONENT/NAME`) and its options. An option on the wrong command is a usage error.
2. `dispatch` rejects an invalid `paths.Command` with exit 2. For custom builds, `operations`, `run` and scoped `status`, `compose` then validates component names, requirements, script declarations and any selector with a zero `Config` before the first host query.
3. For a [machine-bound entry point](build-on-outpost.md#bind-a-build-to-a-machine), validate the machine claim before host commands. Help, version and compiled operation discovery skip this step.
4. `output.New` checks the report and diagnostic streams separately. Only terminals get color. Help, `version`, `operations`, `--json`, `NO_COLOR`, `TERM=dumb` and `--no-color` disable it.
5. Dispatch:

| Command | Flow |
| --- | --- |
| `--help` or none | Print usage. For `run`, list compiled operations from the zero-configuration pass |
| `version` | Print the release, configuration schema and compiled extras. JSON adds the target platform and available status selectors |
| `init --print` | Generate the starter using read-only facts. Print the exact bytes or exit 2 if the output filter would alter them |
| `init` | `RequireMutation`; existing config: report and stop; require root; `starter` picks `--developer`, `SUDO_USER`, the caller, or the only login account with UID 1000–59999, else `dev`; `create_developer` is true only when the account is absent; `TrustedDirectory` on `/etc/outpost`; `MkdirAll` 0755; `WriteFileAtomic` 0644 without replace |
| `doctor` | `doctor.Run` on read-only facts. Nineteen standard findings, one more with `--updates`, plus any extra component names |
| `info` | `loadConfig` on read-only facts, compose with extras and inspect Workbench launchers and recognized helper files. Report capabilities declared for verified helpers. A verified job declaration permits one fixed developer query. Reuse doctor’s workload measurements and reboot check. Read the developer’s T3 agent `cgroup.events` when the build declares the service. No script probes or action bindings. |
| `plan`, `status` | `loadConfig` on read-only facts, compose with extras, install invocation policy, then `engine.InspectRows` directly for JSON or through `engine.Inspect` for text. Status also reports health and attempts. With an exact component name or script ID, validate the full catalog and keep its query policy for guards, then inspect only the selection |
| `apply` | `loadConfig` with trust checks; compose; `SetCommands`; `engine.Apply` with `confirm`; next steps |
| `upgrade TOOL` | `WorkbenchTool` selects an enabled stock tool. Only `--latest` requests release metadata. `WorkbenchUpgrade` builds a one-tool plan. Preview uses `engine.Inspect`. With `--yes`, `engine.Apply` revalidates the configuration under the lock and applies only that tool |
| `secret NAME` | Validate the name, then `loadConfig` with the apply gates. Read bounded stdin, create trusted parents and publish atomically as root:root `0600`. Print the name |
| `operations [COMPONENT/NAME]` | List or select operations from the validated zero-configuration catalog. No host queries or script calls |
| `run COMPONENT/NAME` | Resolve the compiled operation, load trusted configuration, bind its action, then call `engine.Run`. It takes the shared lock, checks the prior attempt, revalidates the configuration and opens the run log before dispatch |

`--yes` bypasses `confirm`. Otherwise stdin and stdout must both be terminals. The prompt is `Apply files only? [y/N]` in restricted mode and `Apply these changes? [y/N]` in ordinary mode. Both accept `y` or `yes`. Confirmation reads only through the answer's newline. A setup action inherits the remaining input. A cancelled context ends the wait.

For [JSON reports](cli.md#json-reports), the CLI selects public report fields and filters dynamic text before encoding. It never serializes complete declarations, file contents, probe streams or raw errors. `complete` records whether inspection finished, independently of individual findings and operation results. Diagnostic text stays on stderr. A complete status report includes counts over the selected rows. The interactive browser reuses those rows and counts for navigation. Refresh rechecks the machine claim and reloads the original selection. Opening an operation only shows its guide.

Outpost's report text passes through `output.Redact`, which masks private and public keys, URL credentials, authorization and cookie headers, bearer tokens, sensitive assignments and known token formats, and strips control characters except newlines and tabs. Setup and operation actions inherit the caller's stdin, stdout and stderr directly. Outpost does not capture, discard or redact these streams. Probes receive closed stdin and must stay silent. Only `run` reserves stdout for the action. `apply` retains its ordinary plan, confirmation and progress output. Outpost sends errors to stderr with the validated [compiled command name](build-on-outpost.md#choose-the-command-name) as the prefix. `apperr.Code` maps an `apperr.Error` to its code and anything else to 1. A launched operation returns its direct result after successful bookkeeping. [Exit code table](cli.md#exit-codes)

## Configuration and trust

The configuration lives at `/etc/outpost/config.toml`. `--config` selects another file for `doctor`, `plan`, `apply`, `status`, `upgrade`, `secret` and `run`. `config.Parse` decodes TOML into a map with the one dependency, then `Validate` walks it against `fields`. Unknown keys, wrong types, a missing `schema_version` or `machine.developer`, and schema versions other than 1 are all reported together as `Problems`, with a suggestion from `editDistance` when a key is close. Messages never echo values, and TOML syntax errors report only the line. `DeveloperName` requires `^[a-z_][a-z0-9_-]{0,31}$` and disallows `root`. `Starter` renders the template that `init` writes and `examples/minimal.toml` matches (`TestCheckedInExample`).

`apply`, `upgrade TOOL --yes`, `secret` and `run` require EUID 0 and trusted executable and configuration paths:

- `trust.Running` takes `Executable`, which must be the same file as `/proc/self/exe`, and checks it with `trust.Check`.
- `trust.Check` on the config path resolves symlinks, then requires every component from `/` to be root-owned with group and world write bits clear, with directories above a regular file. The command reads the canonical path.
- `TrustedDirectory` applies the same owner and mode test to state, tool and launcher directories before each write. `CheckWrite` verifies the caller, destination path and parent directories for both Linux and the test host.

Ordinary `plan` and `status` can use a developer-owned configuration. Running custom probes requires the additional executable, configuration and identity checks. `doctor` reports an untrusted config as `warn`.

## Privilege model

| Actor | What runs | How |
| --- | --- | --- |
| Root | `apply`, `upgrade TOOL --yes`, `init`, `secret`, `run`, writes under `/etc`, `/var/lib`, `/opt`, `/usr/local/bin`, `apt-get`, `useradd`, downloads, `tar`, `gzip`, declared root vectors | Commands use `run` with the fixed environment. Write methods check EUID 0 |
| Developer, from root | Every read and write in the developer home | `runuser -u <dev> -- /usr/bin/gnuenv -i PATH=... LANG=C.UTF-8 LC_ALL=C.UTF-8 HOME=<home> USER=<dev> /usr/bin/gnu<cmd> ...` |
| Developer, from root | Declared developer vectors | `DevExecute` uses the validated developer and the fixed environment and working directory above |
| Developer, own session | `doctor`, `plan`, `status` | `DevQuery` runs `/usr/bin/gnutest`, `/usr/bin/gnustat` or `/usr/bin/gnucat` directly when EUID equals the developer UID |
| Any non-root user | `version`, `operations`, `init --print`, `doctor`, `plan`, `status` | Root-only findings report unknown. Home checks for another account fail |

Before each developer command, `developer` rereads the account and requires it to match the `User` value exactly, with a valid name, a UID above 0 and a safe home. Apart from `useradd` creating a new home, root never writes into a home directly, so a link planted there cannot redirect a root write. Scenario 08 runs apply with `dac_override` removed from the bounding set to show the writes need only the developer's rights. Outpost never grants sudo; doctor reports sudo access as `warn`.

## Pinned tools

`workbenchTools` in `internal/components/pins.go` lists each tool's name, version and format (`raw`, `gz` or `tar.gz`). For each architecture it gives the URL, SHA-256 and mapping from launcher names to archive members. The table with sources and licences is in [workbench pins](workbench.md).

`pinnedTool.Apply` re-inspects and calls `InstallTool`, which:

1. Reads the architecture, requires EUID 0, and checks `/usr/local/bin` and `/opt/outpost` (missing allowed) with `TrustedDirectory`.
2. `missingLaunchers` validates names with `safeName`, members as lexically normalized local paths, and one launcher for non-archive formats. It refuses a partial launcher set. If all launchers exist and pass inspection, installation ends there. If all are missing, `installTool` requires `/opt/outpost/<name>-<version>` to be absent.
3. Creates `/opt/outpost` (0755) if absent and a `.outpost-*` stage inside it. The stage is removed when the function returns.
4. `download` accepts only HTTPS URLs without credentials and follows at most nine redirects under the same rule. It requires status 200, caps the body at 256 MiB, writes it with `O_EXCL` at 0600, and compares the streamed SHA-256 with the pin. A mismatch stops before unpacking.
5. `unpackTool` runs `tar -xzf FILE --no-same-owner --no-same-permissions -C TREE`, or `gzip -d -- FILE`, or nothing for `raw`. For a tar archive, `normalizeArchiveMember` checks the extracted tree. It rejects non-root owners, special mode bits, unexpected file types and regular files with multiple links. It sets 0755 on directories and executables and 0644 on other files.
6. Requires each launcher member to be an executable regular file, then publishes the tree with `renameExclusive` to `/opt/outpost/<name>-<version>`.
7. Creates each missing launcher link in `/usr/local/bin`. A failure names the published directory.

Explicit upgrades use the same verified download and exclusive directory publication. With `--latest`, `system.LatestTool` resolves one version and checksum for the host before taking the lock. It builds a fresh asset map for that invocation and leaves the setup pins unchanged. `InspectUpgrade` matches an existing launcher to this tool's versioned layout, compares three numeric release components and rejects a downgrade. `UpgradeTool` rechecks the planned release and switches the launcher with one rename. Previous directories stay in place. Ordinary apply remains create-only for tools. [Download checks](security.md#downloads)

## Host footprint

The stock installation, common state paths and developer files are listed below. A machine-bound build also reads `/etc/outpost-machine`. Only the operator creates that [claim](build-on-outpost.md#bind-a-build-to-a-machine). With umask `022`, entries marked `umask` yield `0755` directories and `0644` files.

| Path | Owner | Mode | Created by | When |
| --- | --- | --- | --- | --- |
| `/etc/outpost/` | root | 0755 | `init` | Absent config |
| `/etc/outpost/config.toml` | root:root | 0644 | `init` | Absent config |
| `/etc/outpost/secrets/` and `/etc/outpost/secrets/NAME` | root:root | 0755, 0600 | `secret NAME` | Valid stdin, trusted paths and an eligible destination |
| `/var/lib/outpost/` | root | 0755 | `acquireLock` | Apply or a named run after preflight, including apply that later declines |
| `/var/lib/outpost/lock` | root:root | 0600 | `AcquireLock` | Apply or a named run that passes preflight |
| `/var/lib/outpost/logs/` | root | 0755 | `openLog` | Confirmed or converged apply, or a named run after authorization |
| `/var/lib/outpost/logs/apply-*.log` | root:root | 0640 | `NewLog` | Confirmed or converged apply |
| `/var/lib/outpost/logs/run-*.log` | root:root | 0640 | `NewLog` | Named run after the lock and trust checks |
| `/var/lib/outpost/scripts/COMPONENT/NAME` and `NAME.check` | root:root | 0755 | Compiled script resource | Apply publishes or repairs the declared bodies |
| `/var/lib/outpost/last-COMPONENT.NAME` | root:root | 0644 | `run` | One latest attempt per operation |
| Account, group and `/home/<dev>` | system | `useradd` defaults | `Account` | `create_developer` and absent |
| `~/.ssh/`, `~/.ssh/authorized_keys` | developer | 0700, 0600 | `CreateAuthorizedKeys` | Same apply as `useradd`, eligible keys |
| Missing core packages | dpkg | dpkg | `Packages` | Missing |
| `/usr/local/bin/fd` → `/usr/bin/fdfind` | root | link | `Symlink` | Absent |
| `/opt/outpost/` | root | 0755 | `installTool` or `install.sh` | Absent |
| `/opt/outpost/.outpost-*/` | root | 0700 | `installTool` stage | Removed on return |
| `/opt/outpost/<name>-<version>/` | root | 0755 / 0644 | `installTool` | Tool missing |
| `/usr/local/bin/{mise,tree-sitter,gh,rex}` | root | link | `installTool` | Absent |
| `/usr/local/bin/codex` and its version directory | root | link, 0755 | `installTool` | `agents.codex` |
| `~/projects`, `~/.local/bin`, `~/.config` | developer | umask | `mkdir -p` | Absent |
| `~/.config/mise/config.toml` | developer | umask | `dd conv=excl` | Absent |
| `~/.config/nvim/` (11 files) | developer | umask | `seedLazyVim` | Absent |
| `~/.codex/AGENTS.md` | developer | umask | `dd conv=excl` | `agents.codex`, absent |
| `~/.bashrc` (new) | developer | umask | `dd conv=excl` | `shell.path_block`, absent |
| `~/.bashrc` (edited) | developer | 0600 | `editPATH` via `mv -T` | `shell.path_block`, suitable file |
| `~/.outpost-<id>/` | developer | 0700 | `editPATH` stage | Removed on success |
| `/opt/outpost/<version>/`, `/opt/outpost/current`, `/usr/local/bin/starbay-outpost` | root | 0755 / 0644, links | `install.sh` | Installer run |
| `/usr/local/bin/NAME`, `NAME.previous`, `.NAME.outpost.sha256` | root | 0755, 0600, 0600 | [`install-custom.sh`](build-on-outpost.md#install-a-custom-binary) | Owner-built binary, one prior build and a receipt |

The stock installer stages under `/opt/outpost/.install.*` and moves the `current` link to a newly installed version. The custom installer stages under `/usr/local/bin/.outpost.*` so it can publish each file by rename. Baseline switches add the paths listed in the baseline design. Custom builds can also manage explicit paths in their compiled resources. [Baseline design](baseline.md) · [Build on Outpost](build-on-outpost.md)

## Failure and recovery

Apply stops at the first resource error. It reports the ID and reason. An error from the resource's `Apply` method also names the log. Earlier creations stay. Later resources are untouched. The lock is released when the process exits. To recover, inspect the machine, fix the cause, and run `apply` again; it derives progress from what exists.

| Failure | What is left | What the next run does |
| --- | --- | --- |
| apt error or interrupted dpkg | Packages in whatever state dpkg left | `PackageStatus` errors on incomplete state; plan exits 1 with a `dpkg --audit` hint |
| Key seeding fails after `useradd` | The account and any directory or key file already created | Inspects the existing account. If the key file is missing, empty or cannot be inspected, Outpost gives manual instructions. It never retries seeding |
| Tool download or unpack | Nothing; the stage is removed | Installs again |
| Launcher link after publication | `/opt/outpost/<name>-<version>/` without a link | Inspection error asking the operator to remove that directory |
| `.bashrc` edit | The stage directory, named in the error | Prior stages are not examined or removed |
| LazyVim seed part-way | A partial `~/.config/nvim` | Treats it as present; remove it to reseed |
| Owned-file follow-up fails | The published file and any earlier successful actions | If the file still matches, plan reports it present. Fix the cause and run the reported failed and unrun vectors as root in order |
| Interrupt | The running command and its foreground children stop. A running `apt-get install`, `ufw` or `useradd` finishes first | Same as any failure |
| SSH session lost | Apply ignores SIGHUP. A child may fail on disconnected I/O, and apply stops if it cannot print progress. | Reconnect, check the lock and logs, then review a fresh plan. |

Recovery uses live-state inspection and manual steps for partial results. Apply keeps no rollback history or previous contents of replaced files. [Core and Workbench decisions](decisions.md#core-and-workbench)

## Build on Outpost

A separate module calls `outpost.Main(factories...)` with `func(Config) Component` values. Author guide and API: [Build on Outpost](build-on-outpost.md).

- **Composition.** `cli.compose` appends extras after the built-ins in argument order. It clones each resource list, binds script declarations with qualified names and prefixes other IDs with `WithID`. For example, `spool` becomes `webapp/spool`.
- **Local validation.** `outpost.ValidateConfig` parses bounded TOML and uses the same two passes through `compose` as the CLI. The configured pass must preserve component names and order. Both passes reject duplicate fixed file destinations, including guarded files, scripts and companion probes. Neither pass binds calls or installs command permissions.
- **Requirements.** Before appending an extra component, `compose` checks each name in `Requires` against the built-ins and the extras already appended. A missing or later component causes exit 2. A built-in counts even when its switches are off. [Component order](build-on-outpost.md#component-order)
- **Names.** An empty, duplicate or [invalid name](build-on-outpost.md#component-order) exits 2. Validation runs first with a zero `Config`, before the CLI reads through the supplied `System` interface, and again with the loaded configuration for `plan`, `status`, `apply` and `run`. `version` and `doctor` print `Extra components: ...`.
- **Author API.** `AptPackages`, `RootFile`, `DeveloperDir`, `DeveloperFile` and `PinnedTool` reuse stock resources. `OwnedFile(path, content, mode, then ...[]string)` adds explicit file replacement and follow-ups. `Unless(resource, guard)` can skip a resource with a reason. `WaitFor(resource, guard)` keeps a deferred prerequisite visible. The caller supplies a valid name to `SecretPath(name)`, which builds the path. The CLI validates the name passed to `secret NAME`. [Public API](build-on-outpost.md#public-api) · [Secret name rules](cli.md#secret)
- **Command admission.** `setCommandPolicy` collects root and developer vectors through `resources.Vectors`, clones each vector and compares it exactly during admission. `OwnedFile` declares its follow-ups as root vectors. Component `Query` and `Execute` predicates still apply to their respective surfaces. Developer declarations are admitted only on the `DevExecute` surface. `SetCommands` installs the policy for one invocation under the CLI mutex, and the CLI clears it on return. [Command admission](build-on-outpost.md#command-admission)

### Compiled script lifecycle

A script declaration composes into one ordered resource with a `component/name` ID. The compiled catalog supplies its role, purpose, identity, timeout and bodies. Setup declarations require a separate check. Operations can declare a check, and a check-only resource uses its main body as a probe. Apply publishes absent or drifted bodies as owned files. It runs setup only for known unmet state, rechecks after the action and stops on failure. Installing an operation or probe never runs an operation. [Author contract](build-on-outpost.md#compiled-scripts)

Owned-file inspection distinguishes exact matches from absent, drifted and occupied paths. Only an exact match may execute. Actions run through the selected identity's fixed vector. Custom inspection admits only a registered probe under the declared identity, with trusted executable and configuration checks. Status runs without the write lock, so it can observe a newer trusted publication between file inspection and probe execution. Stock inspection still uses `NewReadOnly`. A probe's 0 means healthy and 1 means known unmet. Unexpected exits, timeout and launch errors fail inspection. Check purity is the author's responsibility. [Security](security.md#compiled-scripts)

`run` shares apply's nonblocking lock and the trusted state and log tree. A known attempt writes start metadata and atomically records a start time with no exit before testing body readiness and dispatching. It logs the fixed vector before launch. The child inherits the raw streams while Outpost reports on stderr. Completion records the direct child's outcome and atomically replaces the started record. A launch refusal after the start record is a failed attempt. A failed final write may leave an incomplete attempt. The lock covers dispatch and bookkeeping.

The public last-attempt file `/var/lib/outpost/last-COMPONENT.NAME` contains one line with a UTC RFC 3339 start time and either `-` or a numeric result. Status reads it without taking the write lock. Atomic publication exposes a whole old or new record. Status compares file metadata, including the inode and nanosecond change time, before and after a probe. If the record changes, status stops with an incomplete report. Without a probe, status reads the latest record after inspecting guards and files. An incomplete record can represent a live invocation or a controller that stopped. These records hold only the most recent attempt and carry no power-loss durability guarantee. Status attention from health or an attempt is separate from pending apply work. Apply never reruns the operation to clear its status. [CLI exit behavior](cli.md#run)

## Build, packaging and release

`go run ./packaging/build-release.go [-out dist]` builds both Linux targets with `go build -a -mod=readonly -trimpath -buildvcs=false -ldflags='-buildid= -s -w'` and `CGO_ENABLED=0 GOAMD64=v1 GOARM64=v8.0 GOWORK=off GOFLAGS=`. The release omits the symbol table and DWARF data. It builds each target twice and fails if the archives differ. `SOURCE_DATE_EPOCH` sets every timestamp (default 0).

Each `starbay-outpost-<version>-linux-<arch>.tar.gz` is a PAX archive with fixed modes and no owner names: `LICENSE`, `THIRD-PARTY-NOTICES.md`, `VERSION`, `bin/starbay-outpost` (0755) and `install.sh` (0755). `SHA256SUMS` lists both archives in `sha256sum` format. Output is staged in `dist/.release-*` and renamed into place.

`packaging/install.sh` installs an unpacked, verified release offline. It requires root, Ubuntu 26.04, systemd as PID 1 and a matching ELF architecture read with `od` (never executed). It checks the exact archive layout, root ownership of every input and ancestor, and the trusted parents `/`, `/opt`, `/usr`, `/usr/local` and `/usr/local/bin`. It takes `flock` on `/opt`, refuses a foreign launcher or a differing installed version, stages under `/opt/outpost/.install.*`, and publishes with `mv -nT`. A default reinstall preserves an existing active selection. `--activate` selects an already-installed release after its contents match the verified unpacked source. `--dry-run` prints the planned steps. Exit codes are 1, 2 and 3. [Install and upgrade](operations.md#install-and-upgrade)

CI (`.github/workflows/ci.yml`, actions pinned by commit) runs five jobs. They cover `lint` (`gofmt -l`, `go vet` on the host and for Linux amd64 and arm64), `unit` (`go test` on Ubuntu and macOS), `build` (static Linux binaries), `example` (vet, test and static amd64 builds of `examples/webapp` under both command names) and `shellcheck`. The Linux unit job checks the installer fixture, extensions, artwork and a synthetic release. Building the production archives and running disposable guests are separate steps. See [testing and release](testing.md).

## Testing architecture

| Layer | Where | What it proves |
| --- | --- | --- |
| Unit tests on the fake | `*_test.go` beside each package | Behavior of every command, resource and finding without touching the host |
| Boundary and registry | `internal/system/*_test.go` | Import and call bans; read-only wrapper; exact command vectors; extension isolation |
| Linux system | `*_linux_test.go` in `internal/system` | Real `flock`, `renameExclusive`, command limits, and tool publication against a fixture HTTP transport in a temporary directory. Run by CI on Ubuntu |
| Document and ID sync | `registry_test.go`, `boundary_test.go`, `stock_ids_test.go` | This registry table, `examples/minimal.toml`, every stock ID |
| Web application example | `examples/webapp/main_test.go`, `lifecycle_test.go` | Public API through `testsupport`, including read-only plan and status, owned units and a secret-readiness check |
| Release control | `tests/integration/test-release.sh`, `check-release.py` | Reproducible archives and their layout, without running them |
| Integration | `tests/integration/run.sh` | Ten scenarios in four groups in disposable OrbStack guests |

`systemtest.Fake` records calls without file payloads in `Calls`. `Mutations` returns the write and privileged calls. `TestReadOnlyCommandEntryPoints` checks `doctor`, `plan` and `status` as root and as UID 1000. `TestPlatformAndInputFailuresBeforeWrites` covers refusals. `TestDeclaredVectorInvocation` covers wrapper traversal, exact matches, privilege separation and policy cleanup. Linux-specific tests cover real replacement checks and cancellation of foreground children. [Testing and release](testing.md)

On a guest, `tests/integration/guest/snapshot.sh` hashes packages, unit files, listening sockets, apt lists and cache, and file metadata and contents under `/etc`, `/opt`, `/usr/local`, the developer home, `/root/.ssh` and the state tree. Scenarios 01, 02 and 10 compare snapshots around read-only commands and refusals. On repeat apply, scenarios 06 and 08 allow only the new root-owned `0640` log named in the report and changes to the log directory size and timestamps. Existing logs must remain unchanged. Scenario 06 also checks that a removed developer key file stays absent. Each guest carries a sentinel that every guest script checks, and the runner deletes it afterwards. See the [integration README](../tests/integration/README.md).

## Where to make a change

- **Port to another Linux release.** Start with the [porting checklist](porting.md). The release, GNU utilities and vendor sources are compiled into the binary.
- **Add a core package.** Add the name to `CorePackages` in `internal/distro/ubuntu.go`. Update the lists in `components_test.go`, `internal/system/systemtest/workbench.go`, `examples/webapp/lifecycle_test.go` and scenario 04. Verify the package on both architectures. Update [CLI and configuration](cli.md).
- **Add or bump a pinned tool.** Edit `workbenchTools` in `internal/components/pins.go`. Take the URL and SHA-256 from upstream and check the archive member path. Update [workbench pins](workbench.md), scenario 04 and, for a new tool, `stock_ids_test.go`. Notices cover embedded content only, not downloads. A bump does not replace an installed older version: an existing root-owned launcher to a trusted managed executable counts as present.
- **Add a resource type.** Implement `Resource` in `internal/resources`, or privately in a component file. `Inspect` uses only `Facts`. Apply the resource only while its planned change is pending. Use a `<component>/<type>:<key>` ID. Add a `System` method in `internal/system` if no existing one fits. Test that inspection makes no `Mutations`.
- **Add a built-in component.** Add a file in `internal/components`, append it in `All` in `registry.go`, add a row to the [registry](#component-registry), and update `TestBuiltInOrderAndIDs` and `TestStockResourceIDs`.
- **Add a permitted command vector.** Edit the package vectors in `apt.go`, `allowedQuery` or `allowedExecute` in `policy.go`, or `AllowsDeveloperQuery` or `AllowsDeveloperWrite` in `developer.go`. Add accepted and refused cases to `TestMutationCommandPolicy`, `TestDeveloperCommandPolicy` or `TestReadOnlyBoundary`. Check program resolution in `command_linux.go`. Components can also admit optional commands with predicates or exact resource declarations.
- **Add a configuration key.** Requires the maintainer's approval. Add the switch to `Config` in `config.go` and map its key to the field in `fields` in `schema.go`. Edit `Starter` if `init` writes it. Regenerate `examples/minimal.toml`. Extend `config_test.go`, record the decision in [decisions](decisions.md) and document it in [CLI and configuration](cli.md).
- **Add a doctor check.** Write a function returning `Finding` in `internal/doctor` and add it to the list in `doctor.Run`. Admit any new query vector as above. Extend `doctor_test.go` and the finding count in [CLI and configuration](cli.md).

## Deliberately absent

Absent by design are a state database, journal, receipts, rollback, package removal, automatic tool upgrades, schema export, `--offline`, `--lock-timeout`, runtime plugins, hooks, template languages and automatic Claude Code installation. Stock SSH and firewall changes are opt-in, and custom owned files can converge on declared bytes and modes. [Decision log](decisions.md)
