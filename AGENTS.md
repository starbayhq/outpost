# Repository guidelines

Starbay Outpost lets coding agents prepare and operate one developer’s Ubuntu server on their behalf. Verify the target and the scope of the request, do the authorized work, check the outcome and report remaining decisions. The owner can use the same CLI directly. Outpost works independently of Starbay Pilot.

## Start with the task

Use only read-only product commands on the development host and real servers while working in this checkout. The same rule covers examples, even when their instructions describe changes an owner can authorize from a separate private repository.

- **Prepare a new machine.** Work on the owner’s computer. Reuse their machine repository if one exists. Otherwise [copy the personal starter](examples/personal/README.md#copy-and-test-locally) into a new sibling directory and read its `AGENTS.md`. For a new [agent VPS](docs/agent-vps.md) with supervised jobs or browser helpers, choose `cmd/agent-outpost` and the matching architecture. Keep an existing private build’s identity checks. Do the local configuration, tests and build yourself. Summarize the proposed account, tools, access changes and remaining decisions in chat. Preparation needs no SSH or credentials. Keep all machine details outside this checkout.
- **Inspect an installed machine.** Use its operator instructions or the [starbay-outpost skill](.agents/skills/starbay-outpost/SKILL.md). Verify the target and login, then check the installed binary’s `version --json` and expected extra components. Use only the relevant read-only reports. Discover with `operations` or `run --help`. Even an operation described as read-only records an attempt when run.
- **Install or change a machine.** Follow the owner’s separate [operator instructions](examples/personal/AGENTS.md) in their private workspace. Check the authorized scope and session. A request for a proposal ends before installation. Never infer permission to apply from approval to install.
- **Change Outpost itself.** Check `git status -sb` for concurrent work. Use the [code tour and focused checks](docs/code-tour.md#focused-checks) to find the relevant packages. For a routine server question consult just the operator instructions and any relevant [CLI](docs/cli.md) or [operations](docs/operations.md) section.
- **Change the website or handbook.** Follow the [website’s agent guide](website/AGENTS.md) and run its checks from `website/`. The site describes one published commit of Outpost, builds separately and stays out of the Go module and release archives.

## Engineering guides

Follow the [architecture](docs/architecture.md), [CLI and configuration contract](docs/cli.md) and [security rules](docs/security.md). Check the [roadmap](docs/roadmap.md) for scope and the [decision log](docs/decisions.md) for rationale. Add a row when you deviate.

Run `bash tests/check.sh` for the [offline checks](CONTRIBUTING.md#run-the-checks), including the separate example modules. See [test layers and dependent builds](docs/testing.md) for coverage.

## Working in this repository

- **This repository is public. No personal data.** No real names, email addresses, IP addresses, private hostnames or domains, SSH key fingerprints, account or vault item names, or personal usernames. In examples, use `dev` for the developer account, `example.com` for a domain and addresses from `203.0.113.0/24`. The owner’s name appears only in the copyright line in `LICENSE` and in the existing public website credits. Do not repeat it anywhere else.
- The repository is `starbayhq/outpost`. Use `starbay-outpost` for the checkout directory, stock command and operator skill. The public Go package is `outpost`.
- **Never commit, push or tag.** The owner creates commits. Leave your work in the working tree and report what you changed.
- **Stay in your assigned scope.** Several agents work in this tree at once. Edit only the files your assignment names. If you need a change elsewhere, say so in your report.
- **The tool is written in Go and builds as one static binary per architecture** (`CGO_ENABLED=0`). The module is `github.com/starbayhq/outpost`. Dependencies are the standard library plus one TOML parser. Do not add another module without the maintainer’s approval. Each one is third-party code that runs as root on someone’s server.
- **Count Go lines by requirement.** There is no fixed line cap. Every non-test Go line must be needed by a named requirement. Prefer removing code to adding it. Estimate and report additions, removals and net change per requirement with every change, excluding embedded seeds, pin data and test helpers. [Counting rule](CONTRIBUTING.md#run-the-checks)
- **Only `internal/system` touches the operating system.** `TestOnlySystemAccessesHost` checks the module-root Go files, `cmd/`, `internal/`, `extensions/` and `testsupport/`. The release builder in `packaging/` is outside the product binary and the scan. Outside the `internal/system` package, the scan bans imports of `os/exec`, `os/user`, `syscall`, `net` and all `net/` packages except `net/netip` and `net/url`. It also bans `filepath.Walk`, `WalkDir`, `Glob`, `EvalSymlinks` and `Abs`. The only allowed `os` members are `Args`, `Stdin`, `Stdout`, `Stderr` and `Exit`, and only in the module-root package, `internal/cli` and `cmd/`. Pass commands as argument vectors without shell parsing. A declared script runs from its installed file.
- **Extensions are optional.** The stock binary must have no direct or indirect dependency on `extensions/`. Extension Go files may import only the standard library and Outpost’s public package. Tests may also import `testsupport`. Check script catalogs in both factory passes. Run `bash extensions/usermanager/scripts_test.sh` and ShellCheck the shell scripts, including bodies and probes without a filename suffix.
- **The code must build and its unit tests must pass on macOS and Linux.** Linux-only code sits behind build tags. `go vet` must also pass with `GOOS=linux`.
- **Read-only commands stay read-only.** `version`, `init --print`, `operations`, `doctor`, `plan` and `status` must not change the host, and tests must prove it. In a custom build, the author must keep script checks observational.
- **Never run a mutating product command on the local development machine or on a real server.** Provisioning unit tests use the fake system. Run integration scenarios only in disposable guests created for the test and deleted afterwards. The local runner checks both the `outpost-it-` prefix and that it created the guest. Do not install tools globally. Use Go 1.27 or newer.
- **Do not invent facts.** Verify package names, upstream URLs, versions and checksums against the real thing. If you could not verify something, say so.
- **Review dependencies monthly.** On the first development or maintenance task each month that allows dependency changes, check the [Workbench pins](docs/workbench.md), extension downloads and Go dependencies against upstream stable releases. Refresh compatible pins, verify downloads and checksums for every affected architecture, update fixtures and guides together and run the relevant checks. Record the review date, scope and any deferrals in the relevant guide, even when nothing changed. Respect licence terms and intentional holds. This is source maintenance only. Keep inspections and offline checks independent of release lookups.
- **Keep tests, docs and code in step.** A command is documented as available only when a test proves it. Mark everything else as planned. Report only results for the build you checked. Include skipped checks and unverified scenarios.
- Go code is formatted with `gofmt` and passes `go vet ./...` and `go test ./...`. Shell scripts pass ShellCheck.
- **Opinionated built-ins.** Extensions are optional Go packages compiled into a custom build. An extension’s scripts are compiled into its binary, installed as owned files and run as fixed vectors. No runtime plugins, and no scripts or hooks read from configuration. Each new configuration switch requires the maintainer’s approval and ships with its implementation. See the [decision log](docs/decisions.md).

## What the tool may do

- Reject an unsupported platform before any change. First installations target fresh machines only. Never remove or migrate existing machine state. Different SSH drop-ins can apply together, so review the existing files and effective settings before approving SSH changes.
- Never change SSH, the firewall, DNS, shell startup files, sudoers or group membership unless that exact change is opted into, shown in the plan and confirmed. The built-ins have switches for SSH, the firewall and the developer’s Bash PATH block, and none for DNS, sudoers or group membership. Creating the developer account needs `machine.create_developer`. That step never modifies an existing account and never grants sudo.
- Built-ins create absent items and preserve existing ones. Their only edits to existing configuration files are the opted-in, planned developer Bash PATH block and, with the firewall switch, the rule and state files that `ufw` rewrites itself. An extension may declare files it owns. Outpost plans replacement when a regular root:root file with one link at that path differs in content or mode. Run developer home operations and extension developer commands as the developer. From root, use `runuser` with fixed vectors.
- Never remove a package or delete data as a side effect.
- No pipe-to-shell installs. Pin and verify anything Outpost downloads directly. Never run a directly downloaded program as root. Each vendor apt source needs its own switch and carries a signing key embedded in Outpost. Apt verifies the signed repository metadata and package checksums. Package maintainer scripts run as root, as does the Tailscale daemon. Outpost adds at most one apt source per such switch and never edits an existing one.
- Keep secrets and operator SSH key text out of configuration examples, logs, output and Git. The `secret NAME` command takes the value only on standard input and stores it as root:root `0600` under `/etc/outpost/secrets`.
- Never claim a dry run, a rollback or a backup worked unless a test validated it.

## Writing

Docs and CLI text are direct, calm and technically literate. Short sentences. Say what a thing does, then why. Use “Starbay Outpost” on first mention and “Outpost” thereafter. Keep product names out of Unix terms such as `root:root` and rootless Docker. Never claim full security, zero maintenance or a finished release.

Use one vocabulary. Name a thing by what it is, such as “the host baseline” or “compiled scripts”. Keep milestone names and review rounds out of the guides. Use the approved [artwork](branding/README.md) unchanged.

Do not hard-wrap prose in Markdown. Write one line per paragraph or list item and let the reader’s editor wrap it. Tables and code blocks keep their own lines.

## Reporting

When you finish an assignment, report what changed, the files touched, the tests you ran and their results, what remains unverified and any decision the owner should confirm.

## Commit messages

Write every commit as `type(scope): summary`.

- **Type:** `feat`, `fix`, `docs`, `test`, `perf`, `refactor` or `chore`, for the main purpose of the change.
- **Scope:** the subject the change is about, in lowercase and usually one word. Common ones here are `cli`, `doctor`, `workbench`, `extensions`, `usermanager`, `workspace`, `browser`, `t3code`, `agents` and `website`. Reuse one before adding another. Don’t use file names or issue numbers.
- Leave the scope out only when the change covers the whole repo or no single subject fits.
- **Summary:** start with a lowercase imperative verb, such as `add`, `fix` or `remove`. Be specific and concise. Keep the case of names and acronyms, and don’t end with a period.
- When the reason isn’t obvious, explain it in a body after a blank line.

Examples:

- `feat(usermanager): stop jobs by their saved run ID`
- `fix(doctor): verify Ubuntu security update origins`
- `test(browser): confirm the desktop loads a second page`
- `docs(website): explain how to resume a job`
