#!/usr/bin/env node
// Put a read-only copy of Outpost, at the commit in src/data/handbook.ts, into .source/outpost.
//
//   pnpm source:sync                        from the checkout around website/, or from GitHub
//                                           when its history doesn't reach back to that commit
//   OUTPOST_REPO=/path/to/outpost pnpm source:sync
//
// The checkout is only read: `git archive` takes the pinned commit, so newer or uncommitted
// changes to Outpost never end up in the handbook. The build itself needs none of this.
import { spawnSync } from 'node:child_process';
import { chmod, mkdir, mkdtemp, readdir, rename, rm, writeFile } from 'node:fs/promises';
import { existsSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { outpost } from '../src/data/handbook.ts';

const source = resolve('.source');

function run(command, args, options = {}) {
  const result = spawnSync(command, args, { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'], ...options });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`${command} ${args[0]}: ${result.stderr.trim()}`);
  return result.stdout;
}

/** Folders and files lose their write permission, so that nobody edits the snapshot by mistake. */
async function permissions(folder, writable, top = false) {
  if (writable) await chmod(folder, 0o755);
  for (const entry of await readdir(folder, { withFileTypes: true })) {
    const path = join(folder, entry.name);
    if (entry.isDirectory()) await permissions(path, writable);
    if (entry.isFile()) await chmod(path, writable ? 0o644 : 0o444);
  }
  // macOS needs a writable top folder to rename it.
  if (!writable && !top) await chmod(folder, 0o555);
}

const hasCommit = path => spawnSync('git', ['-C', path, 'cat-file', '-e', `${outpost.commit}^{commit}`], { stdio: 'ignore' }).status === 0;

/** The checkout around this folder, if it has the pinned commit. An explicit path has to work. */
function checkout() {
  if (process.env.OUTPOST_REPO) {
    const path = resolve(process.env.OUTPOST_REPO);
    if (!hasCommit(path)) throw new Error(`OUTPOST_REPO (${path}) has no commit ${outpost.commit}. Fetch it there first.`);
    return path;
  }
  const parent = resolve('..');
  return hasCommit(parent) ? parent : undefined;
}

/** The pinned commit from the public repository, without the reader's Git settings or credentials. */
function fetchCommit(folder) {
  const env = { ...process.env, GIT_CONFIG_GLOBAL: '/dev/null', GIT_CONFIG_SYSTEM: '/dev/null', GIT_TERMINAL_PROMPT: '0' };
  run('git', ['init', '--quiet', '--bare', folder], { env });
  run('git', ['-C', folder, 'fetch', '--quiet', '--depth', '1', `${outpost.repo}.git`, outpost.commit], { env });
  return folder;
}

const staging = await mkdtemp(resolve('.source-sync-'));
try {
  const local = checkout();
  if (!local) console.log(`This checkout doesn’t have ${outpost.commit.slice(0, 7)}. Fetching it from ${outpost.repo}.`);
  const repo = local ?? fetchCommit(join(staging, 'repo.git'));
  const next = join(staging, 'next');
  const archive = join(staging, 'outpost.tar');
  await mkdir(join(next, 'outpost'), { recursive: true });
  // The handbook describes Outpost, so its own source stays out of the snapshot.
  run('git', ['-C', repo, 'archive', '--format=tar', '-o', archive, outpost.commit, '--', '.', ':(exclude)website']);
  run('tar', ['-xf', archive, '-C', join(next, 'outpost')]);
  await writeFile(join(next, 'COMMIT'), `${outpost.commit}\n`);
  await permissions(next, false, true);

  const previous = join(staging, 'previous');
  const replaced = existsSync(source);
  if (replaced) await rename(source, previous);
  try {
    await rename(next, source);
  } catch (error) {
    if (replaced) await rename(previous, source);
    throw error;
  }
  console.log(`.source/outpost is Outpost ${outpost.version} at ${outpost.commit}.`);
} finally {
  await permissions(staging, true);
  await rm(staging, { recursive: true, force: true });
}
