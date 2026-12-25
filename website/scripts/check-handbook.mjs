#!/usr/bin/env node
// Check the chapters before they are published: links, quotes, commands, structure and wording.
//
//   pnpm check:handbook                 every chapter
//   pnpm check:handbook approval        one or more chapters
//   pnpm check:handbook --quotes        only the quoted code, as every build does
//
// An error fails the check. A warning is something to look at.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { basename, join, resolve } from 'node:path';
import { parseArgs } from 'node:util';
import { parseFrontmatter } from 'astro/markdown';
import { MetaOptions } from 'astro-expressive-code';
import { chapters, chapterBySlug, outpost, pagePath, parts, paths } from '../src/data/handbook.ts';
import { places, prompts } from '../src/data/prompts.ts';
import { findings } from '../src/data/findings.ts';
import { fields } from '../src/data/report-fields.ts';
import { starbay } from '../src/data/site.ts';
import { settingPaths } from '../src/lib/settings.ts';
import { verifyCitation } from '../src/lib/verify.ts';
import { maskMdxData, prose, wordCount } from '../src/lib/words.ts';
import { commandProblem } from './lib/commands.mjs';
import { checkExcerpt } from './lib/excerpts.mjs';

const { values: { quotes }, positionals } = parseArgs({ allowPositionals: true, options: { quotes: { type: 'boolean' } } });
const folder = 'src/content/chapters';
const selected = new Set(positionals.map(name => basename(name, '.mdx')));
const read = file => JSON.parse(readFileSync(join('src/data/outpost', file), 'utf8'));
const [facts, api, transcripts] = [read('facts.json'), read('api.json'), read('transcripts/index.json')];
let errors = 0;
const error = (where, message) => { errors++; console.error(`${where}: error: ${message}`); };
const warn = (where, message) => console.error(`${where}: warning: ${message}`);

// A snapshot of a different revision can silently validate stale examples.
if (existsSync('.source')) {
  const commit = existsSync('.source/COMMIT') ? readFileSync('.source/COMMIT', 'utf8').trim() : 'nothing';
  if (commit !== outpost.commit) error('.source', `It holds ${commit}, and the handbook describes ${outpost.commit}. Run pnpm source:sync.`);
  if (!statSync('.source/outpost', { throwIfNoEntry: false })) error('.source', 'Run pnpm source:sync.');
}

/* Read every file first, because a chapter may use a term that another one defines. */
const documents = readdirSync(folder).filter(file => file.endsWith('.mdx')).sort().map(file => {
  const path = join(folder, file), raw = readFileSync(path, 'utf8');
  const { frontmatter, content } = parseFrontmatter(raw, { fileId: resolve(path) });
  return { path, slug: basename(path, '.mdx'), content, startLine: raw.slice(0, raw.length - content.length).split('\n').length, terms: frontmatter.terms ?? [], sources: frontmatter.sources ?? [] };
});
const definedBy = new Map();
const pages = new Set(['/', '/fonts/', '/handbook/', '/handbook/glossary/', '/llms.txt', '/llms-full.txt', ...chapters.map(chapter => pagePath(chapter.slug))]);
const sections = new Set([...parts, ...paths].map(part => part.id));

/* The outline in src/data/handbook.ts, and the words that belong to Outpost's own names */
if (!quotes && !selected.size) {
  for (const { slug } of chapters) if (!documents.some(document => document.slug === slug)) error('src/data/handbook.ts', `${slug} has no file in ${folder}.`);
  for (const path of paths) for (const slug of path.chapters) if (!chapterBySlug(slug)) error('src/data/handbook.ts', `The path “${path.title}” names ${slug}, which doesn’t exist.`);
  for (const prompt of prompts) {
    if (!chapterBySlug(prompt.chapter)) error('src/data/prompts.ts', `${prompt.id} belongs to ${prompt.chapter}, which doesn’t exist.`);
    for (const command of prompt.terminal.commands) {
      const problem = commandProblem(command, facts);
      if (problem?.error) error('src/data/prompts.ts', `${prompt.id}: ${problem.error}`);
    }
  }
  const compare = (file, names, words, group = '') => {
    for (const name of names) if (!words[name]) error(file, `There is no explanation for “${group}${name}”.`);
    for (const name of Object.keys(words)) if (!names.includes(name)) error(file, `Outpost ${outpost.version} doesn’t have “${group}${name}”.`);
  };
  for (const [name, list] of Object.entries(api.json)) compare('src/data/report-fields.ts', list.map(field => field.name), fields[name] ?? {}, `${name}.`);
  compare('src/data/findings.ts', facts.findings, findings);
  /* A reference page has to name everything there is. */
  const covers = (slug, names) => {
    const document = documents.find(entry => entry.slug === slug);
    for (const name of document ? names : []) if (!document.content.includes(name)) error(document.path, `This page has to mention ${name}.`);
  };
  const options = [...new Set(Object.values(facts.help).flatMap(text => text.match(/--[a-z][a-z-]*/g) ?? []))];
  covers('commands', [...Object.keys(facts.help).filter(Boolean).map(name => `name="${name}"`), ...options]);
  covers('files-and-directories', Object.values(facts.paths));
  covers('configuration', ['<Settings', '<Refusals', ...settingPaths.map(path => path.split('.')[0])]);
  covers('exit-codes', ['<ExitCodes']);
  covers('json-reports', Object.keys(api.json).map(name => `of="${name}"`));
  covers('tool-versions', ['<Tools', 'list="core"', 'list="docker"']);
}
for (const { path, slug, terms } of documents) for (const { id } of terms) {
  if (definedBy.has(id)) error(path, `The term “${id}” is already defined in ${definedBy.get(id)}.`);
  definedBy.set(id, slug);
}

/* Words Starbay doesn't use. The reasons are in AUTHORING.md. */
const words = [
  'powerful', 'seamless(?:ly)?', 'effortless(?:ly)?', 'blazing(?:ly)? fast', 'next-generation', 'revolutionary', 'magical(?:ly)?', 'delightful',
  'orchestrates?', 'empowers?', 'streamlines?', 'leverages?', 'reimagined?', 'cutting-edge', 'state-of-the-art', 'game-chang\\w+', 'supercharges?',
  'copilot', 'chatbot', 'AI-powered', 'delve', 'dive in', 'robust', 'comprehensive', 'crucial(?:ly)?', 'simply', 'obviously', 'of course',
  'under the hood', 'in other words', 'it’s worth noting', 'at its core', 'mission control', 'first-class', 'battle-tested', 'rock-solid', 'elegant(?:ly)?',
  'enterprise-grade', 'one-click', 'zero-config', 'hassle-free', 'peace of mind'
];
const avoid = new RegExp(String.raw`(?<![\p{L}\p{N}])(?:${words.join('|')})(?![\p{L}\p{N}])`, 'giu');
/* Names that must never appear: other spellings, the products Outpost replaced and private places. */
const wrong = /\b(?:Starbase|StarBay|StarbayHQ|herdr(?:-core)?)\b|\/home\/(?!dev\b)[a-z]\w*/g;
/* Addresses other than the ones that are reserved for examples */
const address = /\b(?!127\.|0\.0\.0\.0|203\.0\.113\.|192\.0\.2\.|198\.51\.100\.|255\.)(?:\d{1,3}\.){3}\d{1,3}\b/g;

const family = [['Starbay(?! (?:Outpost|Pilot|Logbook|Deck)\\b)', starbay.url], ...starbay.projects.filter(({ name }) => name !== 'Outpost').map(({ name, url }) => [name, url])];

const blank = text => text.replace(/[^\n]/g, ' ');
const attributes = text => Object.fromEntries([...text.matchAll(/([\w-]+)\s*=\s*(?:\{\s*)?(?:"([^"]*)"|'([^']*)')/g)].map(match => [match[1], match[2] ?? match[3]]));

for (const { path, slug, content, startLine, sources } of documents) {
  if (selected.size && !selected.has(slug)) continue;
  const lines = content.split(/\r?\n/);
  const report = (where, run) => { try { run(); } catch (problem) { error(where, problem.message.replace(`${where}: `, '')); } };

  /* Quoted code and commands */
  const outside = [...lines];
  let fence;
  for (const [index, line] of lines.entries()) {
    if (fence) {
      outside[index] = blank(line);
      if (line.trim().length >= fence.marker.length && [...line.trim()].every(char => char === fence.marker[0])) {
        const where = `${path}:${startLine + fence.index}`, code = lines.slice(fence.index + 1, index).join('\n'), meta = new MetaOptions(fence.meta);
        report(where, () => checkExcerpt(meta, code, where));
        if (!quotes && /^(?:bash|sh|shell|console)$/.test(fence.lang) && !meta.getBoolean('source')) {
          const place = meta.getString('where'), changes = meta.getBoolean('changes');
          if (!Object.hasOwn(places, place ?? '')) error(where, `Say where these commands run: where="${Object.keys(places).join('", "')}".`);
          const commands = code.split('\n');
          for (let offset = 0; offset < commands.length; offset++) {
            let text = commands[offset];
            while (text.endsWith('\\') && offset + 1 < commands.length) text = text.slice(0, -1) + commands[++offset];
            const at = `${path}:${startLine + fence.index + 1 + offset}`, problem = commandProblem(text, facts);
            if (/^\s*\$ /.test(text)) error(at, 'Write the command without a $.');
            if (problem?.error) error(at, problem.error);
            if (problem?.changes && place !== 'computer' && !changes) error(at, `This changes the server, so the block needs the flag “changes”.`);
          }
        }
        fence = undefined;
      }
      continue;
    }
    const opening = /^[ \t]*(`{3,}|~{3,})\s*(\S*)[ \t]*(.*)$/.exec(line);
    if (opening) {
      fence = { marker: opening[1], lang: opening[2], meta: opening[3], index };
      outside[index] = blank(line);
    }
  }
  if (fence) error(`${path}:${startLine + fence.index}`, 'This code block is never closed.');
  if (quotes) continue;

  // Hide comments and inline code, and keep every character in its place for the line numbers.
  const markdown = outside.join('\n').replace(/\{\/\*[\s\S]*?\*\/\}|<!--[\s\S]*?-->/g, blank);
  const visible = markdown.replace(/(`+)[^\n]*?\1/g, blank);
  const at = index => `${path}:${startLine + visible.slice(0, index).split('\n').length - 1}`;

  /* Citations, terms, transcripts, prompts and links */
  if (sources.length < 1 || sources.length > 9) error(path, 'The front matter needs one to nine sources.');
  for (const file of sources) report(path, () => verifyCitation({ file }, path));
  const tags = (name, run) => { for (const match of visible.matchAll(new RegExp(`<${name}\\b((?:"[^"]*"|'[^']*'|[^"'<>])*)>`, 'g'))) run(attributes(match[1]), at(match.index)); };
  tags('Source', ({ file, ...rest }, where) => {
    if (!file || Object.keys(rest).some(key => key !== 'label')) error(where, '<Source> takes a file and an optional label.');
    else report(where, () => verifyCitation({ file }, where));
  });
  tags('Term', ({ id }, where) => { if (!definedBy.has(id)) (selected.size ? warn : error)(where, `No chapter defines the term “${id}”.`); });
  tags('Transcript', ({ name }, where) => { if (!Object.hasOwn(transcripts, name ?? '')) error(where, `There is no transcript “${name}”.`); });
  tags('Prompt', ({ id }, where) => { if (!prompts.some(prompt => prompt.id === id)) error(where, `There is no prompt “${id}”.`); });
  for (const match of markdown.matchAll(/\]\(\s*<?(\/(?!\/)[^\s>)]+)|\bhref\s*=\s*(?:\{\s*)?["'](\/(?!\/)[^"'\s]+)/gm)) {
    const [page, hash] = (match[1] ?? match[2]).split('#');
    if (!pages.has(page)) error(at(match.index), `There is no page ${page}. Addresses start with / and end with /.`);
    if (page === '/handbook/' && hash && !sections.has(hash)) error(at(match.index), `The front page has no section #${hash}.`);
  }
  /* Commands inside figures and sentences: at least the command and its options have to exist. */
  for (const match of markdown.matchAll(/`([^`\n]+)`/g)) {
    const example = match[1];
    const short = /\s--?\w/.test(example) && Object.hasOwn(facts.help, example.split(' ')[0]);
    if (!short && !example.includes('starbay-outpost ')) continue;
    const problem = commandProblem(short ? 'starbay-outpost ' + example : example, facts, true);
    if (problem?.error) error(at(match.index), problem.error);
  }

  /* The family: a page that names Starbay, Pilot or Deck links the name to its site. */
  for (const [name, url] of family) {
    const mention = new RegExp(`(?<!\\[)\\b${name}\\b`).exec(visible);
    if (mention && !content.includes(url)) error(at(mention.index), `Link “${mention[0]}” to ${url}.`);
  }

  /* Structure and length */
  const chapter = chapterBySlug(slug);
  if (!chapter) { error(path, 'No chapter in src/data/handbook.ts has this name.'); continue; }
  const order = { guide: ['Lede', 'Before', 'Check', 'Recap'], explain: ['Lede', 'Learn', 'Recap', 'Quiz'], reference: ['Lede'] }[chapter.kind];
  const text = maskMdxData(markdown);
  let last = -1;
  for (const tag of order) {
    const index = text.search(new RegExp(`<${tag}(?=[\\s/>])`));
    if (index < 0) error(path, `<${tag}> is missing.`);
    else if (index < last) error(at(index), `<${tag}> is out of order.`);
    else last = index;
  }
  if (/baseline\.(?:ssh|firewall)|ufw (?:allow|enable|delete)/.test(content) && chapter.kind === 'guide' && /where="root" changes/.test(content) && !/<Access\b/.test(text)) warn(path, 'This guide touches SSH or the firewall. Should <Access /> stand before the change?');
  for (const heading of text.matchAll(/^ {0,3}#\s+.+/gm)) error(at(heading.index), 'The page has its title already. Start with ##.');
  let deep = 0;
  const tour = wordCount(text.replace(/<DeepDive\b[^>]*>([\s\S]*?)<\/DeepDive>/g, (_, inside) => { deep += wordCount(inside); return ''; }));
  console.log(`${path}: ${tour} words, ${deep} more in deep dives`);
  const [low, high] = { guide: [400, 1400], explain: [700, 1600], reference: [0, Infinity] }[chapter.kind];
  if (tour < low || tour > high) warn(path, `The main text of this kind should have ${low} to ${high} words.`);
  if (deep > 1300) warn(path, 'The deep dives should have at most 1,300 words.');

  /* Wording. Figure data counts too, because people read it. */
  const copy = prose(text);
  for (const match of visible.matchAll(avoid)) warn(at(match.index), `Avoid “${match[0]}”.`);
  for (const match of content.matchAll(wrong)) error(`${path}:${startLine + content.slice(0, match.index).split('\n').length - 1}`, `“${match[0]}” doesn’t belong here.`);
  for (const match of content.matchAll(address)) error(`${path}:${startLine + content.slice(0, match.index).split('\n').length - 1}`, `Use 203.0.113.10 instead of ${match[0]}.`);
  for (const match of visible.matchAll(/—|(?<=\s)–(?=\s)/g)) error(at(match.index), 'Use a comma, a colon or two sentences instead of a dash.');
  for (const match of copy.matchAll(/(?<=\p{L})'(?=\p{L})|(?<=\s)"(?=\p{L})/gu)) warn(at(match.index), 'Use curly quotes in text.');
}
if (!existsSync('.source')) warn('.source', 'There is no snapshot of Outpost, so quotes and citations were not checked. Run pnpm source:sync.');
console.log(errors ? `${errors} ${errors === 1 ? 'error' : 'errors'}` : 'No errors');
if (errors) process.exitCode = 1;
