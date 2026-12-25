#!/usr/bin/env node
// Audit the files that would be published. No server, checkout or network needed.
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { isIP } from 'node:net';
import { createDocument } from '@mixmark-io/domino';
import { chapters, outpost, pagePath } from '../src/data/handbook.ts';
import { starbay } from '../src/data/site.ts';
import { markdownPath } from '../src/lib/editions.ts';
import { origin } from './lib/browser.mjs';

if (!existsSync('dist/index.html')) {
  console.error('Missing dist/index.html. Run pnpm build first.');
  process.exit(1);
}
const files = new Set(readdirSync('dist', { recursive: true, withFileTypes: true })
  .filter(entry => entry.isFile()).map(entry => '/' + relative('dist', join(entry.parentPath, entry.name))));
const read = path => readFileSync('dist' + path, 'utf8');
const errors = new Set();
const error = (path, what) => errors.add(path + ' · ' + what);
const pages = new Set();
const anchors = new Map();
const fragments = [];
let links = 0;

function check(from, address, asset = false) {
  if (!address?.trim()) return error(from, 'Empty URL');
  if (asset && address.startsWith('data:')) return;
  let target, path, hash;
  try {
    target = new URL(address, origin + from);
    path = decodeURIComponent(target.pathname);
    hash = decodeURIComponent(target.hash.slice(1));
  } catch { return error(from, 'Malformed URL'); }
  if (target.origin !== origin) {
    if (asset || !['http:', 'https:'].includes(target.protocol)) error(from, 'Unexpected request to ' + target.origin);
    if (target.href.startsWith(outpost.repo + '/')) {
      const [, kind, revision] = target.href.slice(outpost.repo.length).split('/');
      if (['blob', 'tree', 'commit'].includes(kind) && revision !== outpost.commit) error(from, 'Outpost source link is not pinned to ' + outpost.commit);
    }
    return;
  }
  links++;
  if (!files.has(path.endsWith('/') ? path + 'index.html' : path)) return error(from, 'Missing ' + path);
  if (hash) fragments.push([from, path.replace(/\/index\.html$/, '/'), hash]);
}

// Do not echo secrets or private addresses into CI logs.
function scan(path, text) {
  for (const [kind, pattern] of [
    ['obsolete product name', /starbase|herdr/i],
    ['wrong brand capitalization', /StarBay/],
    ['private path', /\/(?:home\/(?!dev\b(?!-|\.\w))|Users\/|tmp\/(?:claude-|codex-))[\w.-]+|[A-Z]:\\+Users\\+|file:\/\//i],
    ['email address', /[\w.+-]+@[\w.-]+\.[a-z]{2,}\b/i],
    ['key or fingerprint', /BEGIN [\w ]*PRIVATE KEY|\b(?:ssh-(?:rsa|ed25519)|ecdsa-sha2-\S+)\s+[A-Za-z0-9+/]{30,}|SHA256:[\w+/]{40,}|\b(?:gh[pousr]_|github_pat_|sk-|AKIA)[\w-]{16,}/],
    ['credentials in URL', /https?:\/\/[^\s/]+:[^\s/]+@/]
  ]) {
    const index = text.search(pattern);
    if (index >= 0) error(path, kind + ' near line ' + text.slice(0, index).split('\n').length);
  }
  for (const [ip] of text.matchAll(/\b(?:\d{1,3}\.){3}\d{1,3}\b|(?<![\w:])(?:[\da-f]{0,4}:){2,7}[\da-f]{1,4}(?![\w:])/gi)) {
    if (isIP(ip) && !/^(?:127\.0\.0\.1$|203\.0\.113\.|192\.0\.2\.|198\.51\.100\.|0\.0\.0\.0$|::1$|2001:db8:)/i.test(ip)) error(path, 'Non-example IP address');
  }
}

function css(path, source) {
  for (const [, url] of source.matchAll(/(?:url\(\s*|@import\s+(?!url\())["']?([^"'\s)]+)/gi)) {
    if (!url.startsWith('#')) check(path, url, true);
  }
}

// External links in the text of a Svelte component are fine. Only follow request
// sites, imports and assignments to properties that load assets.
function script(path, source) {
  for (const [, url] of source.matchAll(/(?:\b(?:fetch|import|Worker|SharedWorker|WebSocket|EventSource|sendBeacon|importScripts|Request)\s*\(\s*|\b(?:import|from)\s*|\.src\s*=\s*|\.open\(\s*["'](?:GET|POST|PUT|DELETE|PATCH|HEAD)["']\s*,\s*)["'`]([^"'`\s$]+)["'`]/gi)) {
    if (/^(?:[./]|https?:|wss?:)/.test(url)) check(path, url, true);
  }
}

// Check each mention, not just the presence of links elsewhere in the footer.
const family = new Map([starbay, ...starbay.projects].map(project => [project.name, project.url]));
function brands(path, parent) {
  for (const node of Array.from(parent.childNodes)) {
    if (node.nodeType === 1 && !node.matches('script, style, pre, code, svg, template')) brands(path, node);
    if (node.nodeType !== 3) continue;
    for (const [name] of node.textContent.matchAll(/\b(?:Starbay(?!\s+Outpost\b)|Pilot|Logbook|Deck)\b/g)) {
      const url = family.get(name);
      if (parent.closest('a')?.getAttribute('href') !== url) error(path, `Link “${name}” to ${url}`);
    }
  }
}

function html(path, text) {
  const doc = createDocument(text);
  const one = selector => {
    const nodes = doc.querySelectorAll(selector);
    if (nodes.length !== 1) error(path, `Expected one ${selector}, found ${nodes.length}`);
    return nodes[0];
  };
  const ids = new Set();
  for (const node of doc.querySelectorAll('[id]')) {
    if (ids.has(node.id)) error(path, 'Duplicate id #' + node.id);
    ids.add(node.id);
  }
  anchors.set(path, ids);
  if (!one('h1')?.textContent.trim()) error(path, 'Missing heading');
  if (!one('head title')?.textContent.trim()) error(path, 'Missing title');
  if (!one('meta[name="description"]')?.content?.trim()) error(path, 'Missing description');
  if (!doc.querySelector('a[href="/"]')) error(path, 'No link home');
  if (path === '/404.html') {
    if (!doc.querySelector('meta[name="robots"][content="noindex"]')) error(path, 'The error page must be noindex');
  } else {
    pages.add(path);
    if (one('link[rel="canonical"]')?.getAttribute('href') !== origin + path) error(path, 'Wrong canonical URL');
    if (one('link[rel="alternate"][type="text/markdown"]')?.getAttribute('href') !== markdownPath(path)) error(path, 'Wrong Markdown link');
  }
  for (const img of Array.from(doc.querySelectorAll('img'))) if (!img.hasAttribute('alt')) error(path, 'Missing alt text on ' + img.getAttribute('src'));
  for (const node of doc.querySelectorAll('[href]')) check(path, node.getAttribute('href'), !node.matches('a, area'));
  for (const attr of ['src', 'poster', 'action', 'formaction', 'component-url', 'renderer-url', 'xlink:href', 'ping']) {
    for (const node of doc.querySelectorAll('[' + attr.replace(':', '\\:') + ']')) check(path, node.getAttribute(attr), true);
  }
  for (const node of doc.querySelectorAll('object[data]')) check(path, node.getAttribute('data'), true);
  for (const node of doc.querySelectorAll('[srcset]')) {
    for (const item of node.getAttribute('srcset').split(',')) check(path, item.trim().split(/\s+/)[0], true);
  }
  for (const node of doc.querySelectorAll('meta[property="og:image"], meta[name="twitter:image"]')) check(path, node.content, true);
  for (const node of Array.from(doc.querySelectorAll('style'))) css(path, node.textContent);
  for (const node of doc.querySelectorAll('[style]')) css(path, node.getAttribute('style'));
  for (const node of doc.querySelectorAll('script:not([src])')) script(path, node.textContent);
  brands(path, doc.body);
  scan(path, doc.body.textContent);
  if (/\bhc\b/.test(doc.body.textContent)) error(path, 'Obsolete CLI name');
}

function markdown(path, text) {
  if (!text.includes(outpost.commit)) error(path, 'Missing pinned revision');
  const prose = text.replace(/^([ \t]*)```[^\n]*\n[\s\S]*?^\1```[ \t]*$/gm, '');
  const ids = new Set([...prose.matchAll(/<a id="([^"]+)"/g)].map(match => match[1]));
  for (const [, title] of prose.matchAll(/^#+ (.+)$/gm)) ids.add(title.toLowerCase().replace(/[^\p{L}\p{N} _-]/gu, '').replaceAll(' ', '-'));
  anchors.set(path, ids);
  for (const [, url] of prose.matchAll(/(?:\]\(|^\[[^\]]+\]:\s+)([^\s)]+)/gm)) {
    if (!/^https?:\/\//.test(url)) error(path, 'Markdown links must use absolute URLs');
    check(path, url);
    const target = URL.parse(url, origin + path);
    if (target?.origin === origin && /(?:\/|\.html)$/.test(target.pathname)) error(path, 'Link to HTML instead of Markdown: ' + url);
  }
  if (/\bhc\b/.test(text)) error(path, 'Obsolete CLI name');
}

for (const file of files) {
  if (!/\.(?:html|svg|xml|webmanifest|json|css|m?js|md|txt|map)$/.test(file) && !['/_headers', '/_redirects'].includes(file)) continue;
  const text = read(file);
  const path = file.replace(/\/index\.html$/, '/');
  scan(path, text);
  if (file.endsWith('.html')) html(path, text);
  if (file.endsWith('.css')) css(path, text);
  if (/\.m?js$/.test(file)) script(path, text);
  if (file.endsWith('.md') || file.startsWith('/llms')) markdown(path, text);
  if (file.endsWith('.webmanifest')) {
    try {
      const manifest = JSON.parse(text);
      check(file, manifest.start_url, true);
      for (const icon of manifest.icons) check(file, icon.src, true);
    } catch { error(path, 'Invalid manifest or missing icons'); }
  }
}
for (const [from, path, id] of fragments) {
  if (!anchors.get(path)?.has(id)) error(from, `Missing target ${path}#${id}`);
}

const required = path => {
  if (files.has(path)) return read(path);
  error(path, 'Missing file');
  return '';
};
required('/404.html');
const search = '/handbook/pagefind/';
for (const file of ['pagefind.js', 'pagefind-worker.js', 'wasm.en.pagefind']) {
  if (!files.has(search + file)) error(search + file, 'Missing search asset');
}
try {
  const { en } = JSON.parse(required(search + 'pagefind-entry.json')).languages;
  const fragments = [...files].filter(file => file.startsWith(search + 'fragment/'));
  if (en.page_count !== chapters.length + 1 || fragments.length !== en.page_count) error(search, 'Incomplete English search index');
  if (!files.has(search + 'pagefind.' + en.hash + '.pf_meta') || ![...files].some(file => file.startsWith(search + 'index/'))) error(search, 'Missing search data');
} catch { error(search, 'Invalid English search index'); }
const sitemap = [...required('/sitemap.xml').matchAll(/<loc>([^<]+)<\/loc>/g)].map(match => match[1]);
if (!required('/robots.txt').includes('Sitemap: ' + origin + '/sitemap.xml')) error('/robots.txt', 'Missing sitemap');
if (new Set(sitemap).size !== sitemap.length) error('/sitemap.xml', 'Duplicate URL');
for (const url of sitemap) if (!url.startsWith(origin) || !pages.has(url.slice(origin.length))) error('/sitemap.xml', 'Unexpected ' + url);
const readingOrder = ['/', '/handbook/', ...chapters.map(c => pagePath(c.slug)), pagePath('glossary'), '/fonts/'];
for (const path of readingOrder) {
  if (!pages.has(path)) error(path, 'Missing HTML page');
}
const index = required('/llms.txt');
const full = required('/llms-full.txt');
const editions = readingOrder.map(path => required(markdownPath(path)));
if (editions.join('\n---\n\n') !== full) error('/llms-full.txt', 'Expected each Markdown page once, in reading order, separated by a horizontal rule');
const listed = new Set();
for (const [, url, size] of index.matchAll(/\]\(([^)]+)\) \((\d+) bytes\)/g)) {
  const path = url.slice(origin.length);
  if (!url.startsWith(origin + '/') || !files.has(path)) error('/llms.txt', 'Expected a local document URL');
  else if (Buffer.byteLength(read(path)) !== Number(size)) error('/llms.txt', 'Stale size for ' + path);
  listed.add(path);
}
if (!listed.has('/llms-full.txt')) error('/llms.txt', 'Missing full edition or size');
for (const page of pages) {
  if (!sitemap.includes(origin + page)) error('/sitemap.xml', 'Missing ' + page);
  const path = markdownPath(page);
  const text = required(path);
  if (!text.startsWith('# ')) error(path, 'Missing Markdown title');
  if (!listed.has(path)) error('/llms.txt', 'Missing page or size for ' + path);
  if (!full.includes(text)) error('/llms-full.txt', 'Incomplete page ' + path);
}
const commands = required('/handbook/commands.md');
const { help } = JSON.parse(readFileSync('src/data/outpost/facts.json', 'utf8'));
for (const [name, text] of Object.entries(help)) {
  if (!commands.includes(text.split('\nShared options\n')[0].trim())) error('/handbook/commands.md', 'Missing help for ' + (name || 'the command list'));
}
if (errors.size) {
  for (const message of errors) console.error(message);
  console.error(`${errors.size} problems in dist`);
  process.exitCode = 1;
} else console.log(`Checked ${pages.size} pages, their Markdown editions, ${links} local references and ${files.size} files in dist.`);
