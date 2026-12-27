#!/usr/bin/env node
// Ask Outpost about itself: settings, help, versions, plans, reports and the Go API.
//
//   pnpm facts            write src/data/outpost/ from the snapshot in .source/outpost
//   pnpm facts --check    compare instead of writing, and test the configuration builder
//
// It needs Go and `pnpm source:sync`. The build needs neither, because the results are committed.
// Three Go tests (scripts/facts/) run in a scratch copy of the pinned source, on the simulated
// server that Outpost's own tests use. Nothing connects anywhere and nothing is installed.
import { spawnSync } from 'node:child_process';
import { copyFileSync, cpSync, existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync, chmodSync, lstatSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { outpost } from '../src/data/handbook.ts';
import { presets, settingPaths, settings, toToml } from '../src/lib/settings.ts';

const check = process.argv.includes('--check');
const source = resolve('.source/outpost');
const target = resolve('src/data/outpost');
const json = value => JSON.stringify(value, null, 2) + '\n';
const fail = message => { console.error(`facts: error: ${message}`); process.exit(1); };

const committed = existsSync(join(target, 'facts.json')) ? JSON.parse(readFileSync(join(target, 'facts.json'), 'utf8')) : undefined;
if (check) {
  if (committed?.commit !== outpost.commit) fail(`src/data/outpost describes ${committed?.commit ?? 'nothing'}, and the handbook pins ${outpost.commit}. Run pnpm facts.`);
  if (committed.version !== outpost.version) fail(`Outpost says it is ${committed.version}, and src/data/handbook.ts says ${outpost.version}.`);
}
const skip = !existsSync(source) ? 'there is no .source/outpost (pnpm source:sync)' : spawnSync('go', ['version']).status !== 0 ? 'Go is not installed' : undefined;
if (skip) {
  if (!check) fail(`${skip}.`);
  console.warn(`facts: warning: compared the commit only, because ${skip}.`);
  process.exit();
}
if (readFileSync('.source/COMMIT', 'utf8').trim() !== outpost.commit) fail('.source is not the pinned commit. Run pnpm source:sync.');

/* Every file the builder on the homepage can write: all settings, with short and long names. */
const names = ['dev', '_', 'a-b_9', 'x'.repeat(32)];
const cases = Array.from({ length: 1 << settingPaths.length }, (_, bits) => Object.fromEntries(settingPaths.map((path, index) => [path, !!(bits >> index & 1)])))
  .concat(presets.map(preset => preset.on))
  .flatMap(on => names.map(developer => ({ developer, on })));

const scratch = mkdtempSync(join(tmpdir(), 'outpost-facts-'));
const writable = path => {
  const entry = lstatSync(path);
  if (entry.isSymbolicLink()) return;
  chmodSync(path, entry.isDirectory() ? 0o755 : 0o644);
  if (entry.isDirectory()) for (const name of readdirSync(path)) writable(join(path, name));
};
const files = new Map();
try {
  const copy = join(scratch, 'outpost');
  const out = join(scratch, 'out');
  cpSync(source, copy, { recursive: true });
  writable(copy);
  mkdirSync(out);
  copyFileSync('scripts/facts/facts_test.go', join(copy, 'internal/cli/website_facts_test.go'));
  copyFileSync('scripts/facts/api_test.go', join(copy, 'internal/cli/website_api_test.go'));
  copyFileSync('scripts/facts/agent_test.go', join(copy, 'cmd/agent-outpost/website_agent_test.go'));

  const run = (env = {}) => {
    const result = spawnSync('go', ['test', '-mod=readonly', '-count=1', '-run', '^TestWebsite', './internal/cli', './cmd/agent-outpost'], {
      cwd: copy, encoding: 'utf8', env: { ...process.env, GOFLAGS: '', GOWORK: 'off', OUTPOST_FACTS_DIR: out, ...env }
    });
    if (result.status !== 0) fail(`go test:\n${result.stdout}${result.stderr}`);
  };
  const read = name => JSON.parse(readFileSync(join(out, name), 'utf8'));
  run();
  const facts = read('facts.json');
  const node = /with Node (\d+\.\d+\.\d+)/.exec(readFileSync(join(out, 'plans.json'), 'utf8'))?.[1];
  const go = /^go (\S+)$/m.exec(readFileSync(join(source, 'go.mod'), 'utf8'))?.[1];
  files.set('facts.json', json({ commit: outpost.commit, ...facts, node, go }));
  files.set('api.json', json(read('api.json')));

  /* 256 plans, as one list of rows with the setting that each row needs. */
  const plans = read('plans.json');
  const complete = Object.entries(plans).filter(([, plan]) => plan.complete);
  const stopped = Object.entries(plans).filter(([, plan]) => !plan.complete);
  const isOn = (key, path) => key[settingPaths.indexOf(path)] === '1';
  const needs = path => stopped.every(([key]) => !isOn(key, path)) && complete.every(([key]) => isOn(key, path));
  const required = settingPaths.filter(needs);
  if (required.join() !== 'machine.create_developer') fail(`On a fresh server the plan now depends on ${required.join(', ') || 'something else'}.`);
  const rows = [];
  for (const [, { rows: list }] of [...complete].sort(([a], [b]) => b.split('1').length - a.split('1').length)) {
    for (const row of list) if (!rows.some(known => known.id === row.id)) rows.push({ ...row });
  }
  for (const row of rows) {
    const present = new Set(complete.filter(([, plan]) => plan.rows.some(other => other.id === row.id)).map(([key]) => key));
    const setting = settingPaths.find(path => complete.every(([key]) => present.has(key) === isOn(key, path)) && path !== required[0]);
    if (!setting && present.size !== complete.length) fail(`${row.id} depends on more than one setting. Adapt the configuration builder.`);
    if (setting) row.setting = setting;
  }
  const expected = key => rows.filter(row => !row.setting || isOn(key, row.setting)).map(({ setting, ...row }) => row);
  for (const [key, plan] of complete) if (JSON.stringify(expected(key)) !== JSON.stringify(plan.rows)) fail(`The plan for ${key} is not the sum of its settings.`);
  const messages = new Set(stopped.map(([, plan]) => plan.stderr.trim()));
  if (messages.size !== 1) fail('A missing account stops the plan with different messages.');
  const everything = plans['1'.repeat(settingPaths.length)];
  files.set('plan.json', json({ rows, missingAccount: [...messages][0], next: everything.next.trimEnd() }));

  /* Transcripts, one file for each, and an index with the arguments and the exit codes. */
  const index = {};
  for (const [name, { stdout, ...rest }] of Object.entries({ ...read('transcripts.json'), ...read('agent.json') })) {
    index[name] = rest;
    files.set(`transcripts/${name}.txt`, stdout);
  }
  files.set('transcripts/index.json', json(index));

  /* The fixtures in Outpost's repository say the same. Its own tests keep them right. */
  const fixture = name => readFileSync(join(source, `internal/cli/testdata/fresh-cloud-${name}.txt`), 'utf8');
  for (const name of ['init', 'doctor', 'plan', 'clean-plan']) {
    if (files.get(`transcripts/${name}.txt`) !== fixture(name)) fail(`The ${name} transcript differs from the fixture in Outpost's repository.`);
  }

  /* The builder writes what `init` writes, and the real parser reads every other file it can write. */
  if (toToml(facts.starter, 'dev', presets[0].on) !== facts.starter) fail('The first preset is not the file that init writes.');
  const starter = Object.fromEntries(facts.settings.filter(entry => entry.type === 'boolean').map(entry => [entry.path, entry.starter]));
  if (JSON.stringify(starter) !== JSON.stringify(Object.fromEntries(settingPaths.map(path => [path, presets[0].on[path]])))) fail('The settings of the builder differ from the schema.');
  if (settings.length !== settingPaths.length) fail('A setting has no explanation in src/lib/settings.ts.');
  const list = join(scratch, 'cases.json');
  writeFileSync(list, json(cases.map(entry => ({ ...entry, toml: toToml(facts.starter, entry.developer, entry.on) }))));
  run({ OUTPOST_BUILDER_CASES: list });
  if (read('builder.json').cases !== cases.length) fail('The parser did not read every file from the builder.');
} finally {
  rmSync(scratch, { recursive: true, force: true });
}

if (check) {
  const differs = [...files].filter(([name, text]) => !existsSync(join(target, name)) || readFileSync(join(target, name), 'utf8') !== text).map(([name]) => name);
  const extra = readdirSync(join(target, 'transcripts')).map(name => `transcripts/${name}`).filter(name => !files.has(name));
  if (differs.length || extra.length) fail(`src/data/outpost is out of date: ${[...differs, ...extra].join(', ')}. Run pnpm facts.`);
  console.log(`facts: ${files.size} files match Outpost ${outpost.commit.slice(0, 7)}, and its parser accepted ${cases.length} configurations from the builder.`);
} else {
  rmSync(target, { recursive: true, force: true });
  mkdirSync(join(target, 'transcripts'), { recursive: true });
  for (const [name, text] of files) writeFileSync(join(target, name), text);
  console.log(`facts: wrote ${files.size} files to src/data/outpost, and Outpost's parser accepted ${cases.length} configurations from the builder.`);
}
