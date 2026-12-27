import { outpost } from './handbook.ts';

/**
 * Prompts to copy into a coding agent. The homepage and the handbook show the same ones.
 *
 * Each one says what to read, what to do and where to stop. None of them approves an
 * installation or a plan, and none asks for a key, a token or a password.
 */
export interface Prompt {
  id: string;
  /** The task, as a few words in a list. */
  task: string;
  text: string;
  /** What comes back, and where the agent waits for you. */
  stops: string;
  /** The same thing without an agent. */
  terminal: { where: Where; commands: string[]; note?: string };
  chapter: string;
}

/** The three places where a reader types something. */
export const places = {
  computer: 'On your computer',
  root: 'On the server, as root',
  dev: 'On the server, as dev'
} as const;
export type Where = keyof typeof places;

const docs = 'https://outpost.starbayhq.com';

export const prompts: Prompt[] = [
  {
    id: 'new-server', task: 'Prepare a new server', chapter: 'start-with-an-agent',
    text: `Prepare a fresh Ubuntu 26.04 server on amd64 for me with Starbay Outpost. I want supervised jobs and private previews.

Read ${docs}/llms.txt and follow AGENTS.md in a reviewed checkout of ${outpost.repo}. Use my private machine repository and keep its identity checks. If I don't have one, copy examples/personal into a new folder beside the checkout and follow its agent-amd64 instructions for cmd/agent-outpost. Keep the copy private.

Choose a new dev account, Codex and the Bash PATH block. Leave other settings alone. Test those choices on the simulated server and build locally. Tell me which files you tested, how I will log in, what changes for the shell, services and network, and what I still need to decide. Never show a key.

Don't connect to a server. Installing Outpost and applying its plan are two decisions, and I make each of them after I have seen what it does.`,
    stops: 'When the tests pass, you have a proposal, and no server has been touched. The installation and the plan stay your decisions.',
    terminal: {
      where: 'computer',
      commands: ['go build -o ./starbay-outpost ./cmd/starbay-outpost', './starbay-outpost init --print --developer dev', "go test -mod=readonly -count=1 -v -run '^TestAgentBuild$' ./cmd/agent-outpost"],
      note: 'In a checkout of Outpost. This prints the stock configuration, then tests the agent VPS on a simulated server. It installs nothing.'
    }
  },
  {
    id: 'review-configuration', task: 'Review a configuration', chapter: 'configuration',
    text: `Review this Starbay Outpost configuration before I use it: [path to config.toml]

Compare it with ${docs}/handbook/configuration.md. For every setting that is on, tell me what it changes on a fresh Ubuntu 26.04 server, what I still have to do myself and whether it can lock me out. Start with SSH and the firewall. Then list what is off, and what I miss without it.

Don't edit the file and don't connect to a server.`,
    stops: 'You get a list of consequences. The file stays as it is.',
    terminal: { where: 'root', commands: ['starbay-outpost plan --config candidate.toml'], note: 'A plan reads the server and changes nothing.' }
  },
  {
    id: 'inspect-machine', task: 'Inspect a server', chapter: 'check-your-server',
    text: `Tell me whether my server still matches its Outpost configuration. Use the starbay-outpost skill and the program that is installed there.

Find the server in my inventory before you connect. Stop if the installed build isn't the one you expect. Use only version, plan, status and operations, and read their JSON reports. Tell me about rows that are pending, waiting, skipped or preserved, and about everything you couldn't check.

Don't change anything. My question isn't permission to apply.`,
    stops: 'You get the differences. Fixing them is a new request.',
    terminal: { where: 'root', commands: ['starbay-outpost status', 'starbay-outpost plan --exit-code --json'] }
  },
  {
    id: 'check-health', task: 'Check its health', chapter: 'doctor',
    text: `Check the health of my Outpost server with the starbay-outpost skill. Run doctor with --updates and a full status, and read the JSON reports.

Tell me what needs attention today, what can wait and what you couldn't verify. Check for a pending reboot, failed services, firewall issues and security updates. Before I start another build, flag any storage pressure, memory shortages, kernel kills or limits on file watchers.

Only look. Don't restart, upgrade or apply anything.`,
    stops: 'You get a short report. Nothing is restarted.',
    terminal: { where: 'root', commands: ['starbay-outpost doctor --updates', 'starbay-outpost status'] }
  },
  {
    id: 'preview-upgrade', task: 'Preview an upgrade', chapter: 'upgrades',
    text: `Preview a Codex upgrade on my Outpost server. Compare three versions: the one that is installed, the one this build of Outpost pins and the latest stable release.

Show me the download address, the SHA-256 and what would change. Don't install anything.

If I agree, preview it once more right before the upgrade. The latest release can change in between.`,
    stops: 'You get a preview. The upgrade needs your yes and a second preview.',
    terminal: { where: 'dev', commands: ['starbay-outpost upgrade codex', 'starbay-outpost upgrade codex --latest'], note: 'Without --yes, an upgrade is only a preview.' }
  },
  {
    id: 'custom-build', task: 'Prepare a custom build', chapter: 'machine-repository',
    text: `Prepare a custom Outpost build for my machine. Start from examples/personal in ${outpost.repo} and keep the details of my machine in a private repository.

Make this part of every plan: [the packages, files and services you need]. Write a small component in Go with the public API, and give every setup a check that only reads. Test it against the simulated server: a plan, an apply, and a second plan with nothing left to do.

Build it for Linux on amd64 and show me the new rows in the plan. Don't connect to a server.`,
    stops: 'You get source, tests and a binary. You decide whether to install it.',
    terminal: {
      where: 'computer',
      commands: ['export GOWORK=off', 'go test -mod=readonly -count=1 ./...', 'CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -mod=readonly -trimpath -o build/dev/starbay-outpost ./machines/dev'],
      note: 'In your own copy of the personal starter.'
    }
  },
  {
    id: 'discourse', task: 'Set up Discourse development', chapter: 'discourse',
    text: `Prepare a development machine for Discourse from examples/discourse in ${outpost.repo}. Read its README first.

Build and test it on my computer. Tell me what it adds to the stock setup, how much memory and disk the server needs, and which steps I do myself afterwards.

Don't connect to a server and don't deploy it.`,
    stops: 'You get a tested build and a list of your own steps.',
    terminal: { where: 'computer', commands: ['go -C examples/discourse test -mod=readonly -count=1 ./...'], note: 'In a checkout of Outpost. The example’s README has the full build.' }
  }
];

export const promptById = (id: string) => prompts.find(prompt => prompt.id === id);
