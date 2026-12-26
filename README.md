<h1 align="center">
  <img src="branding/svg/cover.svg" width="100%" alt="Starbay Outpost. Your server. Always on. Beside the words, a satellite with two solar panels above the sunlit horizon.">
</h1>

<p align="center">
  <a href="https://outpost.starbayhq.com/">Website</a> &nbsp; ✦ &nbsp;
  <a href="https://outpost.starbayhq.com/handbook/">Outpost’s Handbook</a> &nbsp; ✦ &nbsp;
  <a href="#ask-an-agent">Ask an agent</a> &nbsp; ✦ &nbsp;
  <a href="#try-it">Try it</a> &nbsp; ✦ &nbsp;
  <a href="#quick-start">Quick start</a> &nbsp; ✦ &nbsp;
  <a href="#come-back-to-your-work">Come back to your work</a> &nbsp; ✦ &nbsp;
  <a href="#make-it-yours">Make it yours</a> &nbsp; ✦ &nbsp;
  <a href="#guides">Guides</a>
</p>

**Starbay Outpost** gives coding agents the tools to set up and operate an Ubuntu VPS on your behalf. You decide what the agent can change. It inspects the server, does the approved work and checks the result.

Your projects, tools and running jobs live on the server. Outpost is a single Go program with a command line and structured reports. You can run the same commands yourself. [Set up Rex](#come-back-to-your-work) to return to a shell after disconnecting. A reboot ends the shell.

## Ask an agent

Open this checkout in Codex or Claude Code. You can start before you rent a server.

> Prepare the amd64 agent VPS build with Codex, a new dev account, background jobs and private previews. Rehearse the setup and build it locally. Show me the login, shell, service and network changes. Stop before connecting to a server.

The agent follows [AGENTS.md](AGENTS.md) and keeps your machine details in a [private copy](examples/personal/README.md#copy-and-test-locally). If you proceed, its [operator instructions](examples/personal/AGENTS.md) separate approval to install from approval to apply the live plan. You handle sign-ins and first-time trust decisions. Keep credentials out of chat.

The [agent VPS build](docs/agent-vps.md) includes five developer commands and, on amd64, T3 Code on loopback. The [smaller personal examples](examples/personal/README.md) use different components. Once the agent build is installed, you can ask about a busy server.

> Find out which checkout is serving port 3000. Tell me whether there’s room to run the tests alongside it. Leave the current preview running.

The agent can [match a listening process to a job and checkout](extensions/workspace/README.md#pick-up-another-session) and [check a proposed memory budget](docs/extensions.md#check-a-job-budget) without starting more work.

Use the [operator skill](.agents/skills/starbay-outpost/SKILL.md) with the installed binary. Invoke it with `$starbay-outpost` in Codex or `/starbay-outpost` in Claude Code. [Use the skill from other projects](docs/workbench.md#publication-and-setup)

## Try it

```console
$ starbay-outpost version
Starbay Outpost 0.1.0-dev  (configuration schema 1)
$ starbay-outpost init --help
Usage: starbay-outpost init [--developer NAME] [--print]

Create /etc/outpost/config.toml. Use --print for a read-only preview.
```

Start in a reviewed checkout of `starbayhq/outpost` on Linux or macOS with Go 1.27 or newer. Outpost is in development. Build it from source.

1. **Look at the stock configuration.** The preview writes only to your terminal. On Linux it checks whether the chosen account already exists. On macOS it assumes a new account.

   ```sh
   go build -o ./starbay-outpost ./cmd/starbay-outpost
   ./starbay-outpost --help
   ./starbay-outpost version --json
   ./starbay-outpost init --print --developer dev
   ```

2. **Rehearse a setup in memory.** The [personal starter](examples/personal/README.md) includes a smaller [coding box configuration](examples/personal/coding-box.toml). It asks for a new `dev` account, Codex and a Bash PATH block. You can try it without a server, SSH key or administrator access.

   ```sh
   go -C examples/personal test -mod=readonly -count=1 -v -run '^TestCodingBox$' .
   ```

3. **Read the plan.** Look for the login key count, the exact PATH block and the checksum on each tool. The test applies the reviewed plan to a simulated Ubuntu server, then checks plan and status again. It also shows why a developer can see a clean plan while a service check still needs root.

<details>
<summary>What does the stock configuration enable?</summary>

The stock build has five components. The [starter written by init](examples/minimal.toml) selects more changes than the coding box. A switch you omit stays off.

| Component | What to review |
| --- | --- |
| Account | Outpost can create a missing developer account with a locked password and [eligible public keys](docs/security.md#initial-ssh-keys) from root. It grants no sudo and leaves existing accounts alone. |
| Core | Ubuntu packages include Git, curl, jq, ripgrep, fd, fzf, Neovim and build tools. |
| Workbench | Pinned mise, Tree-sitter CLI, GitHub CLI, Rex and optional Codex. Home files include a Node configuration for mise, the LazyVim starter and an optional Bash PATH block. |
| Baseline | The starter enables key-only SSH, UFW, swap and kernel tuning. Tailscale stays off. |
| Docker | The starter prepares rootless Docker. Review the system service masks and the developer steps after apply. |

</details>

## Quick start

For the stock build, start with a **fresh Ubuntu Server 26.04 LTS machine on amd64 with systemd**. Verify its SSH host key independently, use root SSH access by key and keep console or rescue access available. Outpost has no migration step. Multiple SSH drop-ins can take effect together, and writing a new file leaves earlier settings in place.

On amd64, [Rex requires SSE4.2](https://www.superlogical.com/rex/docs/linux/installation). The first approved apply on a fresh machine downloads Rex from Superlogical. Read the [Rex license](https://www.superlogical.com/terms) before approving that plan. Downloading Rex means you accept its terms.

<details>
<summary>Using arm64?</summary>

Arm64 is experimental. Use the arm64 archive and pass `--allow-experimental-platform` to the installer and [platform-gated commands](docs/architecture.md#platform-gate). The flag keeps the Ubuntu release and systemd requirements in force.

</details>

1. On your computer, build the stock archives. Save the printed SHA-256 digests. Replace `203.0.113.10` with your server’s address. Copy the archive to a new directory that only root can access.

   ```sh
   go run ./packaging/build-release.go -out dist
   ssh root@203.0.113.10 'mkdir -m 0700 /root/outpost-release' &&
   scp dist/starbay-outpost-0.1.0-dev-linux-amd64.tar.gz root@203.0.113.10:/root/outpost-release/
   ```

2. On the server as root, run `cd /root/outpost-release` and `sha256sum starbay-outpost-0.1.0-dev-linux-amd64.tar.gz`. Stop unless it matches the digest from your computer. Then unpack and preview the installation.

   ```sh
   tar -xzf starbay-outpost-0.1.0-dev-linux-amd64.tar.gz &&
   cd starbay-outpost-0.1.0-dev-linux-amd64 &&
   ./install.sh --dry-run
   ```

3. If the preview succeeds and the paths look right, run `./install.sh`. Check the build and create the configuration.

   ```sh
   starbay-outpost version
   starbay-outpost init --developer dev
   cat /etc/outpost/config.toml
   ```

4. Review the [settings](docs/cli.md#configuration). Turn off anything you don’t want. Run `starbay-outpost doctor`, resolve failures and read `starbay-outpost plan`. Check the account, key counts, SSH ports, firewall, packages and file changes. Apply has no automatic rollback.

5. When you’re ready, run `starbay-outpost apply` and confirm the plan it prints. Repeat `starbay-outpost plan` and `starbay-outpost status`. **Keep the root session open.** From another terminal, run `ssh dev@203.0.113.10 id -un` and check that it prints `dev`. If SSH or the firewall changed, verify a fresh root key login too. [Access checks and recovery](docs/operations.md#verify-developer-ssh-access)

## Come back to your work

Outpost installs the Rex server and CLI. Use [Little Arms](https://github.com/ryanrhughes/little-arms) on Omarchy or another Linux desktop with Wayland, or [Rex for Mac](https://www.superlogical.com/rex/docs/installation) on macOS. Both connect over SSH. An ordinary SSH login opens a separate shell.

Log in as the developer and follow the [first login steps](docs/operations.md#first-login-as-the-developer). Check `loginctl show-user "$USER" -p Linger` for `Linger=yes` so the session can survive your last logout. [If lingering is off](docs/operations.md#reconnect-to-a-coding-session), resolve that first. Create a session called `work` once.

```sh
rex new work --cwd "$HOME/projects"
```

On your computer, use the developer account and host you verified over SSH. Replace the example address below.

- **Linux with Wayland** — Run `REX_SERVER=ssh://dev@203.0.113.10 little-arms`. Press **Ctrl+Shift+K** and select `work`. Close the application window to disconnect. Run the same command to return.
- **macOS** — In Rex for Mac, choose **Add Remote Host…**, enter `ssh://dev@203.0.113.10` and select `work`. Use **Disconnect Host…** and **Connect Host…** to leave and return.

Leave the shell running when you disconnect. [Check that you’re back in the same shell](docs/operations.md#reconnect-to-a-coding-session).

| Ask | Or run on the server |
| --- | --- |
| “Which tools are installed, what’s running and how much room is left?” | [`starbay-outpost info`](docs/cli.md#info) |
| “Does the server need a reboot?” | `starbay-outpost doctor` |
| “What would change if I applied this configuration?” | `starbay-outpost plan --exit-code --json` |
| “Which tools and home files need attention?” | `starbay-outpost status workbench` |
| “Is there a newer Codex? Only show the proposed upgrade.” | `starbay-outpost upgrade codex --latest` with Codex enabled |
| “Which operations are compiled in?” | `starbay-outpost operations`. The stock list is empty. |

Run `starbay-outpost status -i` to [browse findings](docs/cli.md#interactive-status). Type `f` and press Enter for findings, `r` to refresh or `q` to quit. A clean plan can still leave a failed check or an earlier operation to investigate.

## Make it yours

Import `github.com/starbayhq/outpost` in a Go program and pass your components to `outpost.Main`. They run after the built-ins. [Build on Outpost](docs/build-on-outpost.md) walks through declaring files, services and scripts. An [extension](docs/extensions.md) is an optional Go package that supplies components or resources. Choose extensions at build time. The stock CLI uses only built-ins.

- [Agent VPS build](docs/agent-vps.md) combines supervised jobs, workspace diagnostics, private previews, temporary desktops and Git recovery. On amd64 it also runs T3 Code on loopback.
- [Personal starter](examples/personal/README.md) shares a workspace between two builds. The server build also checks a machine claim and starts the developer’s systemd manager.
- [Discourse](examples/discourse/README.md) adds the user manager, rootless Docker setup and the `dv` CLI.
- [Webapp](examples/webapp/) includes an echo operation and a separate check of secret file permissions. Supply secrets through protected standard input. A named `run` records an attempt, even for a read-only action.

## Guides

| I want to… | Start here |
| --- | --- |
| Understand the defaults | [Product and scope](docs/product.md) · [Workbench](docs/workbench.md) · [Host baseline](docs/baseline.md) |
| Operate or recover a machine | [Operations and recovery](docs/operations.md) · [CLI and configuration](docs/cli.md) |
| Automate a reviewed change | [Plan IDs and file-only approval](docs/cli.md#apply) · [JSON reports](docs/cli.md#json-reports) · [Trust model](docs/security.md) |
| Compile a custom build | [Go API](docs/build-on-outpost.md#public-api) · [Extensions](docs/extensions.md) · [Custom installer](docs/build-on-outpost.md#install-a-custom-binary) |
| Work on Outpost | [Code tour](docs/code-tour.md) · [Architecture](docs/architecture.md) · [Decisions](docs/decisions.md) · [Porting](docs/porting.md) |
| Work on the website or handbook | [Build and test the site](website/README.md) · [Write a chapter](website/AUTHORING.md) |
| Check release readiness | [Testing and release](docs/testing.md) · [Roadmap](docs/roadmap.md) · [Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md) |

## Starbay

Starbay is a home for independent, open-source projects for personal computing, developer productivity and AI. You can use Outpost on its own.

- **Starbay Deck** is a personal Linux workstation built on Omarchy.
- **Starbay Pilot** is an open-source, self-hosted AI workspace. **Eclipse** is its bundled theme.

## Credits and license

Omarchy inspired the choice of tools. [Rex](docs/workbench.md) provides the persistent terminal. The editor starts with [LazyVim’s starter](THIRD-PARTY-NOTICES.md).

Outpost’s code is available under the [MIT license](LICENSE). It doesn’t cover the Starbay names and logos. See the [third-party notices](THIRD-PARTY-NOTICES.md) and [artwork guide](branding/README.md).
