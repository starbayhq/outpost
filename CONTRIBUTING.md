# Contributing

To work on Starbay Outpost, start with the [code tour](docs/code-tour.md), [architecture](docs/architecture.md), [CLI and configuration contract](docs/cli.md), and [security rules](docs/security.md). Check the [roadmap](docs/roadmap.md) for scope.

## Run the checks

Use Go 1.27 or newer, Bash, shasum and Python 3. With Go dependencies cached, one offline command checks formatting, vets and tests the root module and all three examples, tests a custom command name, vets both Linux targets and verifies the approved artwork against its checksums. In a Git checkout it runs ShellCheck when available. Linux also runs all extension fixtures with Python 3.11 or newer and needs `git`, `jq`, `openssl` and `python3` in `/usr/bin`.

```sh
bash tests/check.sh
```

Use Go for component and CLI tests against the in-memory host. Check command arguments and exit codes in Bash with fake commands. Reuse Python’s standard library for structured fixtures such as release archives. Run [the relevant checks](docs/testing.md#test-layers) before review.

`gofmt -l .` should print nothing. Use `bash tests/shellcheck.sh` to lint scripts alone, including new extension bodies and probes before staging. CI requires ShellCheck, builds for Linux amd64 and arm64 and runs unit tests on macOS and Linux. Run integration tests only through [the runner](tests/integration/README.md), which creates and deletes its own guests. Never run `apply` on this machine or a real server.

For changes to the public API or CLI, also [check a dependent build](docs/testing.md#check-a-dependent-build) when you have one. Keep its configuration, fixtures and results outside this checkout.

Estimate and report non-test Go lines for each named requirement across Core, Workbench, Build on Outpost and packaging. The command counts physical lines in tracked and non-ignored untracked Go files, including `outpost.go` and the release builder. It excludes Go tests, the example modules and the test-helper directories.

```sh
git ls-files -co --exclude-standard '*.go' | grep -v '_test\.go$' \
  | grep -Ev '^(examples|testsupport|internal/system/systemtest)/' \
  | while IFS= read -r file; do if test -f "$file"; then cat "$file"; fi; done | wc -l
```

Report the raw count and each subtraction. Exclude embedded seeds, pin data and test helpers from the comparable product count. Count examples and fixtures separately. Attribute each added or removed product line once and compare the net change with the estimate for each piece and for the total. Explain variances greater than 20% and any growth against a zero estimate. Prefer removing unnecessary code. The fixed line cap was retired on 2026-12-10. [Decision](docs/decisions.md#compiled-scripts-and-line-accounting)

### Website

The homepage and handbook live in `website/`, with their own lockfile and [checks](website/README.md#run-locally). `tests/check.sh` doesn’t cover them. Read [how to write a chapter](website/AUTHORING.md) before you edit the handbook.

## Repository rules

The project owner makes commits and tags.

- Use the Go standard library and one TOML parser. Adding a module needs the maintainer's approval and a decision log entry.
- Put OS interactions in `internal/system`. Use fixed argument vectors. A custom build can execute scripts compiled into its binary after apply installs them as owned files. Keep runtime input out of shell source. [System boundary](docs/architecture.md#platform-and-boundary) · [Compiled scripts](docs/build-on-outpost.md#compiled-scripts)
- Build and test on macOS and Linux. Keep Linux-only code behind build tags. Do not install tools globally.
- Keep `version`, `init --print`, `operations`, `doctor`, `plan` and `status` read-only. Test the absence of mutations with the recording fake.
- Keep real servers and the development host out of mutating tests. Tear down each disposable integration machine after the run.
- Keep personal data and secrets out of the repository. Use `dev`, `example.com`, and addresses from `203.0.113.0/24` in examples.
- Update tests and docs with code changes. Describe a command as available only when a test proves it works. Verify upstream names, versions and checksums before use.

## Components

Add one Go file in `internal/components`, colocate embedded files, and add tests and a [registry row](docs/architecture.md#component-registry). Keep its order in sync with `components.All(cfg)` and use stable `<component>/<type>:<key>` IDs.

## Writing style

Use short, direct sentences. Say what a command or change does, then why. Report actual results and mark planned work clearly. Avoid hype and unsupported guarantees.
