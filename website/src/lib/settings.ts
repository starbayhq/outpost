/**
 * The settings of config.toml, for the configuration builder and the reference page.
 *
 * What each one is called, whether `init` turns it on and which lines of a plan it adds are
 * facts from src/data/outpost/. This file holds the explanations. `pnpm facts --check` fails
 * when a setting is missing here, when the starter changes, or when Outpost's own parser
 * refuses a file that toToml() can write.
 */

export const settingPaths = [
  'machine.create_developer', 'shell.path_block', 'agents.codex',
  'baseline.ssh', 'baseline.firewall', 'baseline.tuning', 'baseline.tailscale',
  'docker.rootless'
] as const;
export type SettingPath = (typeof settingPaths)[number];
export type Switches = Record<SettingPath, boolean>;

export interface Setting {
  path: SettingPath;
  /** The name in the builder. */
  label: string;
  /** What apply does when it is on. */
  on: string;
  /** What to know before turning it on, or what it leaves to you. */
  note: string;
  /** What happens when it is off from the start. */
  off: string;
  /** It can lock you out. The builder says so and shows the way back first. */
  access?: true;
  /** The page of the handbook that explains it. */
  chapter: string;
}

export const settings: Setting[] = [
  {
    path: 'machine.create_developer', label: 'Create the account', chapter: 'your-account-and-tools',
    on: 'Creates a missing account with Bash and a locked password. Outpost gives it no sudo rights.',
    note: 'Only a new account gets root’s eligible public SSH keys.',
    off: 'The account must already exist or the plan stops.'
  },
  {
    path: 'shell.path_block', label: 'Bash PATH', chapter: 'your-account-and-tools',
    on: 'Adds local commands and mise tools to PATH at the top of ~/.bashrc.',
    note: 'Edited files get mode 0600. Outpost skips symbolic links.',
    off: 'You add ~/.local/bin and ~/.local/share/mise/shims to PATH yourself.'
  },
  {
    path: 'agents.codex', label: 'Codex CLI', chapter: 'coding-agents',
    on: 'Installs Codex and creates ~/.codex/AGENTS.md if missing.',
    note: 'You sign in as the developer.',
    off: 'Outpost skips Codex and its instructions file.'
  },
  {
    path: 'baseline.ssh', label: 'Key-only SSH', chapter: 'ssh-and-firewall', access: true,
    on: 'Disables password logins and X11 forwarding. Root logs in by key.',
    note: 'Without a usable root key, SSH stays as it is.',
    off: 'Outpost leaves your SSH settings alone.'
  },
  {
    path: 'baseline.firewall', label: 'Firewall', chapter: 'ssh-and-firewall', access: true,
    on: 'Allows the detected SSH ports, then enables UFW to block other incoming traffic by default.',
    note: 'If UFW is already configured as enabled, its rules stay as they are.',
    off: 'Outpost leaves your firewall alone.'
  },
  {
    path: 'baseline.tuning', label: 'Swap and kernel settings', chapter: 'configuration',
    on: 'Tunes swapping and network redirects.',
    note: 'Adds a 4 GiB swap file only if swap is inactive and the root filesystem has 8 GiB free.',
    off: 'Outpost leaves swap and these kernel settings alone.'
  },
  {
    path: 'baseline.tailscale', label: 'Tailscale', chapter: 'tailscale',
    on: 'Installs Tailscale from its signed package repository.',
    note: 'You join your network yourself.',
    off: 'Outpost skips Tailscale and its update settings.'
  },
  {
    path: 'docker.rootless', label: 'Rootless Docker', chapter: 'rootless-docker',
    on: 'Installs Docker with the system daemon disabled. Enables lingering so services can run after logout.',
    note: 'You finish setup as the developer.',
    off: 'Outpost skips Docker and leaves lingering as it is.'
  }
];

const only = (...paths: SettingPath[]) => Object.fromEntries(settingPaths.map(path => [path, paths.includes(path)])) as Switches;

export interface Preset {
  id: string;
  label: string;
  what: string;
  on: Switches;
}

/** The first one is the file that `starbay-outpost init` writes on a fresh server. */
export const presets: Preset[] = [
  {
    id: 'starter', label: 'Starter', what: 'Outpost’s defaults for a new account on a fresh server.',
    on: only('machine.create_developer', 'shell.path_block', 'agents.codex', 'baseline.ssh', 'baseline.firewall', 'baseline.tuning', 'docker.rootless')
  },
  {
    id: 'terminal', label: 'Terminal only', what: 'Keep the starter’s SSH, firewall and tuning settings. Skip Codex and Docker.',
    on: only('machine.create_developer', 'shell.path_block', 'baseline.ssh', 'baseline.firewall', 'baseline.tuning')
  },
  {
    id: 'host', label: 'Keep the host settings', what: 'Set up your account and tools. Skip Docker, SSH, firewall and tuning changes.',
    on: only('machine.create_developer', 'shell.path_block', 'agents.codex')
  },
  {
    id: 'private', label: 'Starter with Tailscale', what: 'Add Tailscale to the starter and join your network when you’re ready.',
    on: only(...settingPaths)
  }
];

export const presetFor = (on: Switches) => presets.find(preset => settingPaths.every(path => preset.on[path] === on[path]));

/** The rule from internal/config: ^[a-z_][a-z0-9_-]{0,31}$, and never root. */
export function nameProblem(name: string): string | undefined {
  if (!name) return 'Enter a name for the account.';
  if (name === 'root') return 'Choose a name other than “root” for daily work.';
  if (name.length > 32) return 'Use at most 32 characters.';
  if (!/^[a-z_]/.test(name)) return 'Start with a lowercase letter from a to z or an underscore.';
  if (!/^[a-z0-9_-]+$/.test(name)) return 'Use only a to z, digits, underscores and hyphens.';
}

/**
 * The starter file with another name and other switches. The comments come from Outpost,
 * so the result reads the same as a file that `init` wrote.
 */
export function toToml(starter: string, developer: string, on: Switches): string {
  let table = '';
  return starter.split('\n').map(line => {
    table = /^\[(\w+)\]$/.exec(line)?.[1] ?? table;
    const key = /^(\w+) = /.exec(line)?.[1];
    if (!key || !table) return line;
    if (key === 'developer') return `developer = "${developer}"`;
    const path = `${table}.${key}` as SettingPath;
    return path in on ? `${key} = ${on[path]}` : line;
  }).join('\n');
}
