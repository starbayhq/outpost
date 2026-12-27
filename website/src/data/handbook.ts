/**
 * The structure of the handbook: its parts, its chapters and the revision of Outpost it describes.
 *
 * Navigation, the table of contents, previous and next links, the Markdown edition and the link
 * checker all read this file. A chapter's text is in src/content/chapters/<slug>.mdx.
 * Slugs are addresses, so don't change one after it has been published.
 */

export const handbook = {
  title: 'Outpost’s Handbook',
  subtitle: 'See how your coding agent sets up your server and checks it for you. Follow along or run the commands yourself.',
  description:
    'Learn how your coding agent uses Starbay Outpost to set up and check your server, how to review a plan and how to run the commands yourself.'
} as const;

/** The revision of Outpost that every explanation, quote and source link was checked against. */
export const outpost = {
  version: '0.1.0-dev',
  checked: '2026-12-26',
  repo: 'https://github.com/starbayhq/outpost',
  /** Links to GitHub point at this commit, and `pnpm source:sync` copies it into .source/. */
  commit: '609aa3b805337e67888e30c371d809435176714f'
} as const;

/** One color for each place where something runs or is kept. See --layer-* in tokens.css. */
export const layers = {
  laptop: { label: 'Your computer', what: 'The laptop in front of you: SSH, a terminal and a Rex client' },
  agent: { label: 'Your agent', what: 'Codex, Claude Code or another coding agent you work with' },
  outpost: { label: 'Outpost', what: 'The starbay-outpost program: it plans, applies and checks' },
  root: { label: 'Root', what: 'What belongs to the system: packages, SSH, the firewall' },
  dev: { label: 'Developer', what: 'Your account on the server, with ~/projects and your tools' },
  rex: { label: 'Rex', what: 'The terminal server that keeps your shells running' },
  store: { label: 'State', what: 'Configuration, secrets, logs and records on the server’s disk' },
  outside: { label: 'Outside', what: 'Publishers, package repositories and the internet' }
} as const;
export type LayerName = keyof typeof layers;

/**
 * What following a page does to a machine. It stands at the top of every page, so that a person
 * or an agent knows it before the first command.
 */
export const effects = {
  read: { label: 'Nothing to run', what: 'An explanation. Any commands on the page only show how something looks.' },
  local: { label: 'Stays on your computer', what: 'The commands run on the computer in front of you and change no server.' },
  inspect: { label: 'Looks at a server', what: 'The commands read a server, and Outpost changes nothing on it. A custom build can add checks of its own, so read those first.' },
  change: { label: 'Changes a server', what: 'At least one command changes a server. The page says which.' },
  lookup: { label: 'For looking things up', what: 'A reference page. Every example says where it runs and whether it changes something.' }
} as const;
export type EffectName = keyof typeof effects;

export interface Part {
  id: string;
  /** Roman numeral. The reference pages have none. */
  numeral: string;
  title: string;
  blurb: string;
}

export interface Chapter {
  slug: string;
  part: Part['id'];
  title: string;
  /** One sentence for the table of contents, link previews and llms.txt. */
  summary: string;
  /**
   * A guide gets something done, step by step. An explanation answers how or why.
   * A reference page is for looking things up.
   */
  kind: 'guide' | 'explain' | 'reference';
  effect: EffectName;
}

export const parts: Part[] = [
  {
    id: 'start', numeral: 'I', title: 'Getting started',
    blurb: 'Choose a server, read the plan before anything happens, and log in to the machine you approved.'
  },
  {
    id: 'everyday', numeral: 'II', title: 'Everyday development',
    blurb: 'Your account, a shell that keeps running, and the editor, agents and containers around it.'
  },
  {
    id: 'operate', numeral: 'III', title: 'Operating a server',
    blurb: 'Check the machine, change its configuration, upgrade a tool and get out of trouble.'
  },
  {
    id: 'understand', numeral: 'IV', title: 'Understanding Outpost',
    blurb: 'How a plan is made, what your approval covers, who owns a file and where the trust ends.'
  },
  {
    id: 'build', numeral: 'V', title: 'Building on Outpost',
    blurb: 'Describe your own machine in Go, test it against a simulated server and install your build.'
  },
  {
    id: 'reference', numeral: '', title: 'Reference',
    blurb: 'Pages to look things up in. The commands, settings, versions and API come from Outpost’s source.'
  }
];

export const chapters: Chapter[] = [
  // I · Getting started
  {
    slug: 'what-outpost-does', part: 'start', title: 'What Outpost does', kind: 'explain', effect: 'read',
    summary: 'What you get, what Outpost changes on a server, and which jobs stay yours.'
  },
  {
    slug: 'choose-a-server', part: 'start', title: 'Choose a server', kind: 'guide', effect: 'inspect',
    summary: 'Which system to order, how much memory and disk to take, and how to check the processor for Rex.'
  },
  {
    slug: 'prepare-ssh', part: 'start', title: 'Prepare your SSH connection', kind: 'guide', effect: 'inspect',
    summary: 'Get into the new server as root, check that it is the right machine, and know your way back in.'
  },
  {
    slug: 'start-with-an-agent', part: 'start', title: 'Start with your coding agent', kind: 'guide', effect: 'change',
    summary: 'Give Codex or Claude Code a prompt that prepares and tests your machine on your computer. You decide about the installation and the plan.'
  },
  {
    slug: 'try-it-locally', part: 'start', title: 'Try it on your computer', kind: 'guide', effect: 'local',
    summary: 'Build Outpost, print the starter configuration and test a machine without a server.'
  },
  {
    slug: 'install-from-source', part: 'start', title: 'Install from source', kind: 'guide', effect: 'change',
    summary: 'Build the release archive, copy it to the server, verify it there and install one program.'
  },
  {
    slug: 'your-first-plan', part: 'start', title: 'Read your first plan', kind: 'guide', effect: 'change',
    summary: 'Write the configuration, run the doctor and read every line of the plan before you agree to it.'
  },
  {
    slug: 'apply-and-verify', part: 'start', title: 'Apply and verify', kind: 'guide', effect: 'change',
    summary: 'Approve the plan, test a second login while root is still open, and finish the setup as the developer.'
  },

  // II · Everyday development
  {
    slug: 'your-account-and-tools', part: 'everyday', title: 'Your account and tools', kind: 'explain', effect: 'inspect',
    summary: 'The developer account, where projects live, and which tools are installed for you.'
  },
  {
    slug: 'rex-sessions', part: 'everyday', title: 'Keep a shell running with Rex', kind: 'guide', effect: 'change',
    summary: 'Start a named session, leave it running and check that the same shell is there when you return.'
  },
  {
    slug: 'little-arms', part: 'everyday', title: 'Little Arms on Linux', kind: 'guide', effect: 'change',
    summary: 'Open your Rex sessions in a native window on Omarchy and other Wayland desktops.'
  },
  {
    slug: 'rex-for-mac', part: 'everyday', title: 'Rex for Mac', kind: 'guide', effect: 'change',
    summary: 'Add the server as a remote host, open a session and come back to it after a disconnect.'
  },
  {
    slug: 'coding-agents', part: 'everyday', title: 'Coding agents on the server', kind: 'guide', effect: 'change',
    summary: 'Sign in to Codex as the developer, add another agent, and leave a long task running.'
  },
  {
    slug: 'neovim', part: 'everyday', title: 'Neovim and LazyVim', kind: 'guide', effect: 'change',
    summary: 'Start the editor for the first time, let it install its plugins and make the configuration yours.'
  },
  {
    slug: 'node-and-mise', part: 'everyday', title: 'Node and mise', kind: 'guide', effect: 'change',
    summary: 'Install the chosen Node version, give a project its own version and see which one runs.'
  },
  {
    slug: 'rootless-docker', part: 'everyday', title: 'Rootless Docker', kind: 'guide', effect: 'change',
    summary: 'Finish the setup as the developer, run a container, and know why no root daemon runs.'
  },
  {
    slug: 'private-previews', part: 'everyday', title: 'Private previews', kind: 'guide', effect: 'change',
    summary: 'Look at a development server in your own browser through SSH, without opening a public port.'
  },
  {
    slug: 'tailscale', part: 'everyday', title: 'Tailscale', kind: 'guide', effect: 'change',
    summary: 'Install the package with Outpost, join your network yourself and keep SSH as the way in.'
  },

  // III · Operating a server
  {
    slug: 'check-your-server', part: 'operate', title: 'Check your server', kind: 'guide', effect: 'inspect',
    summary: 'Compare the machine with its configuration, browse the result and use it in a script.'
  },
  {
    slug: 'doctor', part: 'operate', title: 'Read the doctor report', kind: 'guide', effect: 'inspect',
    summary: 'How to read the health checks, see what --updates adds and decide whether to start another build.'
  },
  {
    slug: 'change-the-configuration', part: 'operate', title: 'Change the configuration', kind: 'guide', effect: 'change',
    summary: 'Edit the file, read the new plan, and know what turning a setting off leaves behind.'
  },
  {
    slug: 'upgrades', part: 'operate', title: 'Upgrade tools', kind: 'guide', effect: 'change',
    summary: 'Preview one tool’s new version, switch to it, and keep the system packages current.'
  },
  {
    slug: 'secrets', part: 'operate', title: 'Store a secret', kind: 'guide', effect: 'change',
    summary: 'Put a token on the server without leaving it in your history, the plan or a log.'
  },
  {
    slug: 'ssh-and-firewall', part: 'operate', title: 'SSH and the firewall', kind: 'guide', effect: 'change',
    summary: 'Prepare a way back in, read what the two settings change, and open a port when you mean to.'
  },
  {
    slug: 'reboots', part: 'operate', title: 'Reboots and what comes back', kind: 'guide', effect: 'change',
    summary: 'Which services start again by themselves, which shells end, and how to prepare for a restart.'
  },
  {
    slug: 'backups', part: 'operate', title: 'Back up your work', kind: 'guide', effect: 'change',
    summary: 'What Outpost doesn’t save for you, what to copy off the machine and how to test a restore.'
  },
  {
    slug: 'troubleshooting', part: 'operate', title: 'When something looks wrong', kind: 'guide', effect: 'inspect',
    summary: 'Start from the symptom: a refusal, a missing command, a lost session or a login that fails.'
  },
  {
    slug: 'recovery', part: 'operate', title: 'Recover from a failed apply', kind: 'guide', effect: 'change',
    summary: 'After a failure, find where apply stopped, read its log and continue from the state the machine is in now.'
  },

  // IV · Understanding Outpost
  {
    slug: 'architecture', part: 'understand', title: 'How the pieces fit', kind: 'explain', effect: 'read',
    summary: 'One program, no background service. Follow a command from its arguments to the last check.'
  },
  {
    slug: 'components-and-resources', part: 'understand', title: 'Components and resources', kind: 'explain', effect: 'read',
    summary: 'What a line of the plan stands for, and why components always run in the same order.'
  },
  {
    slug: 'planning', part: 'understand', title: 'How a plan is made', kind: 'explain', effect: 'read',
    summary: 'How Outpost decides what can change now, what has to wait and what a second plan tells you.'
  },
  {
    slug: 'approval', part: 'understand', title: 'What you approve', kind: 'explain', effect: 'read',
    summary: 'What your yes covers, what makes a plan ID change, and what happens when the machine moves.'
  },
  {
    slug: 'file-ownership', part: 'understand', title: 'Who owns a file', kind: 'explain', effect: 'read',
    summary: 'Which files Outpost keeps in shape, which it writes once, and which it never touches again.'
  },
  {
    slug: 'read-only-inspection', part: 'understand', title: 'Looking without touching', kind: 'explain', effect: 'read',
    summary: 'How the inspection commands are kept from changing a host, and where that promise ends.'
  },
  {
    slug: 'downloads', part: 'understand', title: 'How downloads are verified', kind: 'explain', effect: 'read',
    summary: 'Pinned addresses, digests and signed repositories, and what a matching checksum doesn’t prove.'
  },
  {
    slug: 'security', part: 'understand', title: 'Security and trust', kind: 'explain', effect: 'read',
    summary: 'Who is trusted with what on the machine, and the risks Outpost leaves with you.'
  },
  {
    slug: 'compiled-extensions', part: 'understand', title: 'Why custom components are compiled', kind: 'explain', effect: 'read',
    summary: 'Your own setup becomes part of one tested program. See what that buys and what it costs.'
  },

  // V · Building on Outpost
  {
    slug: 'machine-repository', part: 'build', title: 'A repository for your machine', kind: 'guide', effect: 'local',
    summary: 'Copy the personal starter, name the machine and give your agent a place to work.'
  },
  {
    slug: 'write-a-component', part: 'build', title: 'Write a component', kind: 'guide', effect: 'local',
    summary: 'Add packages, a file and a check in Go, and see them as lines in a plan.'
  },
  {
    slug: 'scripts-and-operations', part: 'build', title: 'Scripts and operations', kind: 'guide', effect: 'local',
    summary: 'Run a setup step when its check fails, look at its health, and give a job a name you can run.'
  },
  {
    slug: 'test-with-a-fake-system', part: 'build', title: 'Test with a simulated server', kind: 'guide', effect: 'local',
    summary: 'Plan and apply your build in memory, and prove that inspection writes nothing.'
  },
  {
    slug: 'install-a-custom-build', part: 'build', title: 'Install your build', kind: 'guide', effect: 'change',
    summary: 'Compile for the server, verify the file there and give the machine its name.'
  },
  {
    slug: 'recipes', part: 'build', title: 'Outpost Extensions', kind: 'explain', effect: 'read',
    summary: 'Choose Go packages for jobs, private previews, user services, updates and checkouts.'
  },
  {
    slug: 'discourse', part: 'build', title: 'A machine for Discourse', kind: 'guide', effect: 'change',
    summary: 'Prepare a Discourse development environment, and see which steps still belong to you.'
  },
  {
    slug: 'web-application', part: 'build', title: 'A machine for a web application', kind: 'guide', effect: 'local',
    summary: 'Read a small example that deploys a service, checks it and keeps its secret out of the plan.'
  },
  {
    slug: 'agent-vps', part: 'build', title: 'A VPS for coding agents', kind: 'guide', effect: 'change',
    summary: 'Verify the five developer commands, set a memory limit for one job and check the result after reconnecting.'
  },

  // Reference
  {
    slug: 'commands', part: 'reference', title: 'Commands', kind: 'reference', effect: 'lookup',
    summary: 'Every command and option, who may run it, and whether it changes anything.'
  },
  {
    slug: 'configuration', part: 'reference', title: 'Configuration', kind: 'reference', effect: 'lookup',
    summary: 'Every setting in config.toml, its default, what it changes and what the parser refuses.'
  },
  {
    slug: 'json-reports', part: 'reference', title: 'JSON reports', kind: 'reference', effect: 'lookup',
    summary: 'The fields of every --json report, with examples and the states a row can have.'
  },
  {
    slug: 'exit-codes', part: 'reference', title: 'Exit codes', kind: 'reference', effect: 'lookup',
    summary: 'What each number means, and which commands can return it.'
  },
  {
    slug: 'files-and-directories', part: 'reference', title: 'Files and directories', kind: 'reference', effect: 'lookup',
    summary: 'Every path Outpost reads, creates or keeps in shape, with its owner and mode.'
  },
  {
    slug: 'tool-versions', part: 'reference', title: 'Tool versions', kind: 'reference', effect: 'lookup',
    summary: 'The pinned version, address and SHA-256 of each tool, and the packages that follow Ubuntu.'
  },
  {
    slug: 'platform-requirements', part: 'reference', title: 'Platform requirements', kind: 'reference', effect: 'lookup',
    summary: 'The system, processor, memory and accounts that Outpost and Rex need.'
  },
  {
    slug: 'go-api', part: 'reference', title: 'Go API', kind: 'reference', effect: 'lookup',
    summary: 'The public outpost package and its test helpers, generated from the source comments.'
  }
];

export const paths = [
  {
    id: 'agent', title: 'With a coding agent',
    blurb: 'Your agent builds and tests your setup. You approve installation and the plan separately.',
    chapters: ['what-outpost-does', 'choose-a-server', 'prepare-ssh', 'start-with-an-agent', 'your-first-plan', 'apply-and-verify', 'agent-vps', 'rex-sessions']
  },
  {
    id: 'terminal', title: 'In a terminal',
    blurb: 'Every step by hand, from the build to the second login.',
    chapters: ['choose-a-server', 'prepare-ssh', 'try-it-locally', 'install-from-source', 'your-first-plan', 'apply-and-verify', 'rex-sessions']
  },
  {
    id: 'look-after', title: 'Look after a server',
    blurb: 'For a machine that is already running.',
    chapters: ['check-your-server', 'doctor', 'upgrades', 'reboots', 'backups', 'troubleshooting', 'recovery']
  },
  {
    id: 'your-own', title: 'Build your own',
    blurb: 'Describe a machine in Go and test it before it exists.',
    chapters: ['compiled-extensions', 'machine-repository', 'write-a-component', 'scripts-and-operations', 'test-with-a-fake-system', 'install-a-custom-build', 'recipes']
  }
] as const;

/** The address of a chapter or another page of the handbook. */
export const pagePath = (slug: string) => `/handbook/${slug}/`;
/** A part is a section of the handbook's front page. */
export const partPath = (part: Part) => `/handbook/#${part.id}`;

export const partById = (id: string) => parts.find(part => part.id === id);
export const chapterBySlug = (slug: string) => chapters.find(chapter => chapter.slug === slug);
/** Chapters count from 1. Reference pages have no number. */
export const chapterNumber = (slug: string) => {
  const index = chapters.filter(chapter => chapter.part !== 'reference').findIndex(chapter => chapter.slug === slug);
  return index < 0 ? undefined : index + 1;
};
