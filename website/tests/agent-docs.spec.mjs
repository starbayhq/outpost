import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { createDocument } from '@mixmark-io/domino';
import { origin } from '../scripts/lib/browser.mjs';
import { commandProblem } from '../scripts/lib/commands.mjs';
import { chapters, outpost, pagePath } from '../src/data/handbook.ts';
import { prompts } from '../src/data/prompts.ts';
import { presets, settingPaths } from '../src/lib/settings.ts';
import { markdownPath } from '../src/lib/editions.ts';

const read = path => readFileSync('dist' + path, 'utf8');
const markdown = slug => read(markdownPath(pagePath(slug)));
const facts = JSON.parse(readFileSync('src/data/outpost/facts.json', 'utf8'));

test('the directory advertises the pinned editions and their exact sizes', () => {
  const directory = read('/llms.txt');
  const full = read('/llms-full.txt');
  expect(directory).toContain(outpost.commit);
  expect(directory).toContain(outpost.version);
  expect(directory).toContain(`(${origin}/llms-full.txt) (${Buffer.byteLength(full)} bytes)`);
  for (const path of ['/', '/fonts/', '/handbook/', pagePath('glossary'), ...chapters.map(c => pagePath(c.slug))]) {
    const file = markdownPath(path);
    const page = read(file);
    const html = createDocument(read(path + 'index.html'));
    expect(html.querySelector('link[rel="describedby"]')?.getAttribute('href')).toBe('/llms.txt');
    expect(html.querySelector('link[rel="alternate"][type="text/markdown"]')?.getAttribute('href')).toBe(file);
    expect(directory).toContain(`(${origin}${file}) (${Buffer.byteLength(page)} bytes)`);
    expect(page, file).toContain(outpost.commit);
    expect(full.includes(page), file).toBe(true);
    for (const node of html.querySelectorAll('main a[href]')) {
      if (node.closest('.interactive, dialog, .no-print, .neighbors, .opening, noscript')) continue;
      const url = new URL(node.getAttribute('href'), origin + path);
      if (url.origin !== origin || url.pathname === '/llms-full.txt') continue;
      url.pathname = markdownPath(url.pathname);
      expect(page.includes(url.href), file + ' lost ' + url.href).toBe(true);
    }
  }
  expect(full.match(/<\/?(?:Lede|Term|Source|DeepDive|Figure|Walkthrough|Quiz|astro-island)\b|^export const |\]\(\/handbook\//m)?.[0]).toBeUndefined();
});

test('command text, default settings and presets agree with the pinned source', () => {
  const commands = markdown('commands');
  for (const [name, help] of Object.entries(facts.help)) {
    expect(commands).toContain((name ? help.split('\nShared options')[0] : help).trim());
    if (name) expect(commands).toContain('## ' + name + '\n');
  }
  for (const doc of [markdown('configuration'), read('/index.md')]) {
    expect(doc).toContain(facts.starter.trim());
    for (const { path } of facts.settings) expect(doc).toContain(path);
    for (const { label, on } of presets) {
      const entry = doc.split('\n').find(line => line.includes(label + '.') && line.includes('Enabled settings'));
      expect(entry, label).toContain('`' + settingPaths.filter(path => on[path]).join(', ') + '`');
    }
  }
  expect(markdown('configuration')).toContain('`\\n` stands for a line break');
  for (const placeholder of ['relative', 'path', 'name']) expect(markdown('go-api')).toContain(`:\\<${placeholder}>`);
});

test('command checks distinguish usage from prose and inspect each invocation', () => {
  for (const example of [
    'starbay-outpost apply --json',
    'if starbay-outpost plan --yes; then',
    'starbay-outpost version && ./starbay-outpost init --bad-option',
    'starbay-outpost init --developer "dev" --bad-option',
    'starbay-outpost status --interactive --json',
    'starbay-outpost apply --expect-plan ID'
  ]) expect(commandProblem(example, facts)?.error, example).toBeTruthy();
  expect(commandProblem('starbay-outpost --json status', facts)).toEqual({ changes: false });
  expect(commandProblem('starbay-outpost version && starbay-outpost upgrade codex --yes', facts)).toEqual({ changes: true });
  expect(commandProblem('starbay-outpost apply --files-only --yes --expect-plan=ID', facts)).toEqual({ changes: true });
  expect(commandProblem('go build -o ./starbay-outpost ./cmd/starbay-outpost', facts)).toBeUndefined();
});

test('code, transcripts and prompts retain line breaks, location and change labels', () => {
  for (const { slug, title } of chapters) {
    const page = markdown(slug);
    const article = createDocument(read(pagePath(slug) + 'index.html')).querySelector('article');
    expect(page.split('\n')[0]).toBe('# ' + title);
    for (const block of article.querySelectorAll('.frame, .output, .prompt')) {
      const code = block.querySelector('pre code');
      const lines = [...code.querySelectorAll('.ec-line .code')];
      const expected = lines.length ? lines.map(line => line.textContent === '\n' ? '' : line.textContent).join('\n') : code.textContent.trimEnd();
      const lang = block.querySelector('pre').getAttribute('data-language') || 'text';
      const fences = [...page.matchAll(/^([ \t]*)```(\w+)\n([\s\S]*?)\n^\1```/gm)];
      const match = fences.find(([, indent, language, content]) => language === lang &&
        content.split('\n').map(line => line.slice(indent.length)).join('\n') === expected);
      expect(!!match, slug + ' lost ' + expected.slice(0, 60)).toBe(true);
      const place = block.querySelector('.where, [data-where] .title');
      if (place) expect(page).toContain(place.textContent);
    }
    expect(page.match(/ · Changes the server\n/g)?.length ?? 0, slug).toBe(article.querySelectorAll('.frame[data-changes]').length);
  }
});

test('agents can find the published imports, job outcome and capacity checks', () => {
  expect(read('/llms-full.txt')).not.toContain('github.com/starbayhq/outpost/recipes/');
  expect(markdown('go-api')).toContain('github.com/starbayhq/outpost/extensions/usermanager');
  const extensions = markdown('recipes');
  for (const text of ['usermanager.Jobs()', 'workspace.Report()', 'workspace.Checkpoint()', 't3code.Component', 'browser.WithDesktop()', 'tailnet.Names("example.ts.net")']) {
    expect(extensions).toContain(text);
  }
  const guide = markdown('agent-vps');
  expect(markdown('try-it-locally').replace(/\\\n\s+/g, '')).toContain(prompts[0].terminal.commands[2]);
  for (const text of [
    'cmd/agent-outpost', 'status agents --exit-code --json', 'agents/file:/usr/local/bin/outpost-job',
    'starbay-outpost info --json', '/usr/local/bin/outpost-job check --memory-mib 1024',
    '/usr/local/bin/outpost-job limits', 'memory_high_margin_bytes', 'memory_max_margin_bytes',
    '/usr/local/bin/outpost-job start whitespace --timeout 300 --memory-mib 1024 --json -- git diff --check',
    'memory.max', 'job_id', 'attempted_job_id', '/usr/local/bin/outpost-job wait whitespace --expect-id "$id" --timeout 30',
    'succeeded', '/usr/local/bin/outpost-workspace --handoff --json', 'peak_memory_bytes',
    '/usr/local/bin/outpost-job status whitespace --expect-id "$id" --json', '/usr/local/bin/outpost-job log whitespace --expect-id "$id"',
    '/usr/local/bin/outpost-job stop whitespace --expect-id "$id" --json'
  ]) expect(guide).toContain(text);
  expect(guide).toMatch(/\| 10 \| Still starting, running or stopping/);
  expect(guide).toMatch(/\| `wait` \| 10 \|/);
  // Without the ID, these commands reach whichever job has the name now. A new shell doesn't have it.
  for (const [block] of guide.matchAll(/```bash\n[\s\S]*?```/g)) if (block.includes('"$id"')) expect(block).toContain('```bash\nid=SAVED_JOB_ID\n');
  for (const line of guide.split('\n').filter(line => /^\/usr\/local\/bin\/outpost-job (?:wait|status|log|stop) /.test(line))) expect(line).toContain('--expect-id "$id"');
  expect(markdown('json-reports')).toMatch(/\| `unavailable` \| `null`\. /);
  for (const [slug, action] of [
    ['agent-vps', 'job start'], ['agent-vps', 'job stop'], ['private-previews', 'browser'],
    ['backups', 'checkpoint save'], ['backups', 'checkpoint restore']
  ]) {
    const commands = markdown(slug).split('On the server, as dev · Changes the server\n\n```bash\n').slice(1).map(text => text.split('```')[0]);
    expect(commands.some(text => text.includes('/usr/local/bin/outpost-' + action)), action).toBe(true);
  }
  expect(markdown('private-previews').replace(/\\\n\s+/g, '')).toContain('/usr/local/bin/outpost-workspace --handoff --json --port 5173');
  expect(markdown('private-previews')).toContain('/usr/local/bin/outpost-browser http://127.0.0.1:5173/');
  expect(markdown('your-first-plan')).toMatch(/unknown\s+Security updates/);
  expect(markdown('files-and-directories')).toContain('/proc/sys/fs/inotify/max_user_watches');
  for (const title of facts.findings) expect(markdown('doctor')).toContain(title);
});

test('the overview and every type of diagram have readable equivalents', () => {
  const home = read('/index.md');
  for (const prompt of prompts) expect(home.includes(prompt.text), 'Missing or changed prompt ' + prompt.id).toBe(true);
  for (const phrase of ['process 4127', 'Apply these changes? [y/N]', 'If you say no', 'Keep a way back in']) expect(home).toContain(phrase);
  expect(markdown('start-with-an-agent')).toContain(prompts[0].text);
  expect(markdown('ssh-and-firewall')).toContain('**Keep a way back in**');
  expect(markdown('architecture')).toContain('The shell gets control back');
  expect(markdown('architecture')).toContain('Deep dive · ');
  expect(markdown('what-outpost-does')).toContain('Test run → Project files');
  expect(markdown('what-outpost-does')).toContain('Answer and explanation');
  expect(markdown('your-first-plan')).toContain('The public keys');
  expect(markdown('your-account-and-tools')).toContain('mise/config.toml');
  expect(markdown('recipes')).toMatch(/\| Feature \| At apply \| Left to you \|/);
  expect(markdown('recipes')).toContain('Request a fast-forward');
});
