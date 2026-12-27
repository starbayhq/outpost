// Generate text from the same pages the reader sees. Each interactive figure already
// has a static reading view with every step, tab, table column and example.
import { readFile, writeFile } from 'node:fs/promises';
import type { AstroIntegration } from 'astro';
import { createDocument } from '@mixmark-io/domino';
import TurndownService from 'turndown';
import { chapters, effects, handbook, outpost, pagePath, parts, type Chapter } from '../src/data/handbook.ts';
import { upstream } from '../src/data/site.ts';
import { presets, settingPaths } from '../src/lib/settings.ts';
import { markdownPath } from '../src/lib/editions.ts';

const revision = `Outpost ${outpost.version} · [Commit \`${outpost.commit}\`](${outpost.repo}/commit/${outpost.commit})`;
const markdown = (slug: string) => markdownPath(pagePath(slug));

/** llms.txt: what Outpost is, the rules for an agent, and one line per page. */
function directory(base: URL, files: Map<string, string>) {
  const entry = (path: string, name: string, summary: string) =>
    `- [${name}](${new URL(path, base)}) (${Buffer.byteLength(files.get(path)!)} bytes) · ${summary}`;
  return [
    '# Starbay Outpost',
    '> Use Outpost to set up and check a development server for its owner. A configuration file describes the machine. A plan shows what would change. Apply asks before making those changes.',
    revision,
    'Outpost is pre-release. Build it from source with Go 1.27 or later. Start with a fresh Ubuntu Server 26.04 LTS machine on amd64.',
    '## Before you start',
    [
      '- Prepare and test on the person’s computer first. Ask before connecting to a server.',
      '- Keep the public checkout read-only for server work. Make approved changes from the owner’s private machine repository.',
      '- Installing Outpost and applying its plan need separate approvals. A request to set up a server grants neither.',
      `- Review root’s complete \`plan --exit-code --json\` report. Skip a clean plan. After [approval](${new URL(markdown('approval'), base)}), use \`apply --yes --expect-plan ID\` on the same server with the reviewed \`plan_id\`. Keep any \`--files-only\` restriction. Stop if the ID is missing or refused.`,
      `- Before downloading Rex, check SSE4.2 on amd64 and confirm the owner accepts [Superlogical’s license](${upstream.rexTerms}). Even \`rex ls\` can start a personal server.`,
      '- Before SSH or firewall changes, check console access, keep the root session open and test a second login afterwards.',
      '- `version`, `info`, `init --print`, `doctor`, `plan`, `status` and `operations` inspect. An `upgrade` without `--yes` is a preview.',
      '- `init` without `--print`, `apply`, `upgrade --yes`, `run` and `secret` can change the server. Outpost has no rollback.',
      '- Never ask for a key, token or password in chat. Show the person where to type it.',
      `- In a checkout, read [AGENTS.md](${outpost.repo}/blob/${outpost.commit}/AGENTS.md) and the [Outpost skill](${outpost.repo}/blob/${outpost.commit}/.agents/skills/starbay-outpost/SKILL.md).`
    ].join('\n'),
    '## Fetch one page',
    'Choose a task below and fetch the linked Markdown file directly. Sizes are uncompressed UTF-8. A fragment names a section within the file. A transcript shows a simulated server. A prompt is an example, never permission to act.',
    [
      entry(markdown('start-with-an-agent'), 'Start with a coding agent', 'What to prepare locally and where to stop.'),
      entry(markdown('agent-vps'), 'Agent VPS', 'Verify developer helpers, check a memory budget, start a job and find its result by ID.'),
      entry(markdown('commands'), 'Complete command reference', 'Every command and option in one file.'),
      entry(markdown('configuration'), 'Configuration', 'The starter file, settings and parser errors.'),
      entry(markdown('glossary'), 'Glossary', 'Definitions and links to the chapters that introduce them.'),
      entry(markdownPath('/handbook/'), handbook.title, 'Four reading paths and the table of contents.'),
      entry(markdownPath('/'), 'Product overview', 'Session and plan walkthroughs, prompts and examples.'),
      entry(markdownPath('/fonts/'), 'Typefaces', 'Fonts and licenses.'),
      entry('/llms-full.txt', 'All pages in one file', 'Use this only when you need the entire site.')
    ].join('\n'),
    ...parts.flatMap(part => [
      '## ' + part.title,
      chapters.filter(c => c.part === part.id).map(c => entry(markdown(c.slug), c.title, `${effects[c.effect].label}. ${c.summary}`)).join('\n')
    ])
  ].join('\n\n') + '\n';
}

function pageText(doc: Document, page: URL, chapter?: Chapter) {
  const prose = doc.querySelector<HTMLElement>(chapter ? 'article .prose' : 'main');
  if (!prose) throw new Error(`Missing page text for ${page.pathname}`);
  const sources = [...doc.querySelectorAll('.sources li')].map(item => `- [${item.textContent.trim()}](${item.querySelector('a')!.getAttribute('href')})`);
  const title = chapter?.title ?? prose.querySelector('h1')!.textContent.trim();
  prose.querySelector('h1')?.remove();
  const md = new TurndownService({ headingStyle: 'atx', bulletListMarker: '-', codeBlockStyle: 'fenced' });
  // Go documentation uses placeholders like <path> that Markdown would read as HTML.
  const escape = md.escape.bind(md);
  md.escape = text => escape(text).replaceAll('<', '\\<');
  for (const node of prose.querySelectorAll('script, style, link, template, .interactive, .definition, .mark, .copy, .sr-only, fieldset[hidden], #plan .visually-hidden, #plan .excerpt, #plan .short, #plan .art .drawing, #plan header .label, #plan .controls, dialog, .part .number, .part li .label, [aria-hidden="true"], button, [data-continue]')) node.remove();
  // Turndown escapes a hyphen at the start of a piece of text, so join the pieces again.
  for (const option of Array.from(prose.querySelectorAll('.option'))) option.replaceWith(option.textContent);
  prose.normalize();
  for (const link of prose.querySelectorAll('.actions a + a, .jump a + a, .links a + a, .contents-heading a + a, nav[aria-label="Where things run"] span, nav[aria-label="Where things run"] code')) {
    link.parentNode!.insertBefore(doc.createTextNode(' · '), link);
  }
  if (page.pathname === '/fonts/') {
    for (const use of prose.querySelectorAll('li > span')) use.textContent = ' · ' + use.textContent + ' · ';
  }
  for (const diagram of prose.querySelectorAll('svg[aria-label]')) diagram.replaceWith(diagram.getAttribute('aria-label')!);
  for (const node of prose.querySelectorAll('.exit, .change, .lane small, .table-shell small')) node.textContent = ' · ' + node.textContent;
  for (const caption of prose.querySelectorAll('figure.output figcaption')) caption.textContent = 'Simulated output · ' + caption.textContent;
  for (const prompt of prose.querySelectorAll('blockquote[id^="prompt-"]')) {
    const pre = doc.createElement('pre');
    pre.textContent = prompt.textContent;
    prompt.replaceWith(pre);
  }
  for (const starter of prose.querySelectorAll('.config-builder .starter')) {
    const list = doc.createElement('ul');
    for (const preset of presets) {
      const item = doc.createElement('li');
      item.textContent = `${preset.label}. ${preset.what} Enabled settings: `;
      const code = doc.createElement('code');
      code.textContent = settingPaths.filter(path => preset.on[path]).join(', ');
      item.appendChild(code);
      item.appendChild(doc.createTextNode('.'));
      list.appendChild(item);
    }
    starter.appendChild(list);
  }
  for (const label of prose.querySelectorAll('summary .label')) label.textContent += ' · ';
  for (const node of prose.querySelectorAll('[data-tone]')) node.replaceWith(node.getAttribute('aria-label') + ' · ');
  for (const a of prose.querySelectorAll('a[href]')) {
    const url = new URL(a.getAttribute('href')!, page);
    if (url.origin === page.origin) url.pathname = markdownPath(url.pathname);
    a.setAttribute('href', url.href);
    a.removeAttribute('title');
  }

  // Expressive Code draws one div per line, including blank lines.
  for (const pre of Array.from(prose.querySelectorAll('pre'))) {
    let code = pre.querySelector('code');
    if (!code) {
      code = doc.createElement('code');
      code.textContent = pre.textContent;
      pre.textContent = '';
      pre.appendChild(code);
    }
    const lines = [...code.querySelectorAll('.ec-line .code')];
    if (lines.length) code.textContent = lines.map(line => line.textContent === '\n' ? '' : line.textContent).join('\n');
    code.className = 'language-' + (pre.getAttribute('data-language') || code.getAttribute('data-language') || ((pre.closest('#start, #ask') && code.id) || pre.classList.contains('command') ? 'bash' : 'text'));
  }

  // Share repeated citations within a chapter. Prefix labels so they also work
  // when the whole book is read as a single Markdown document.
  const refs = new Map<string, string>();
  md.addRule('source', {
    filter: node => node.matches('a.source'),
    replacement(label, node) {
      const href = node.getAttribute('href')!;
      if (!refs.has(href)) refs.set(href, `${chapter?.slug ?? 'overview'}-${refs.size + 1}`);
      return `[${label}][${refs.get(href)}]`;
    }
  });
  md.addRule('lesson', {
    filter: node => node.matches('.lesson > .label'),
    replacement: text => `\n\n## ${text.trim()}\n\n`
  });
  md.addRule('title', {
    filter: node => node.matches('astro-island section > header, summary, .callout .label, .callout .heading, .access > .label'),
    replacement: text => `\n\n**${text}**\n\n`
  });
  md.addRule('anchor', {
    filter: node => node.matches('section[id], #start-agent, #start-terminal, #ask article[id]'),
    replacement: (text, node) => `\n\n<a id="${node.id}"></a>\n\n${text.trim()}\n\n`
  });
  md.addRule('map', {
    filter: node => node.matches('nav[aria-label="Where things run"] > a'),
    replacement: (text, node) => `\n- [${text}](${node.getAttribute('href')})\n`
  });
  md.addRule('caption', { filter: 'figcaption', replacement: text => `\n\n${text.trim()}\n\n` });
  md.addRule('kbd', { filter: 'kbd', replacement: text => '`' + text + '`' });
  md.addRule('inlinePre', {
    filter: node => node.matches('table pre'),
    replacement: (_, node) => ' `' + node.textContent.trim().replaceAll('\n', '\\n') + '`'
  });
  for (const table of Array.from(prose.querySelectorAll('table'))) {
    if (table.querySelector('pre')) {
      const note = doc.createElement('p');
      note.innerHTML = 'In the examples below, <code>\\n</code> stands for a line break.';
      table.parentNode!.insertBefore(note, table);
    }
  }
  // Keep the header and every row together, including grouped comparisons.
  md.addRule('sections', { filter: ['thead', 'tbody'], replacement: text => text });
  md.addRule('cell', {
    filter: ['th', 'td'],
    replacement: text => ' ' + text.trim().replace(/\s*\n\s*/g, ' · ').replaceAll('|', '\\|') + ' |'
  });
  md.addRule('row', {
    filter: 'tr',
    replacement(text, row) {
      const columns = row.closest('table')!.querySelector('thead tr')!.children.length;
      const line = '|' + (row.id ? ` <a id="${row.id}"></a>` : '') + text.trimEnd() + ' |'.repeat(columns - row.children.length);
      return line + (row.parentElement?.tagName === 'THEAD' ? '\n|' + ' --- |'.repeat(columns) : '') + '\n';
    }
  });
  const body = md.turndown(prose).replace(/^ +$/gm, '');
  const definitions = [...refs].map(([href, id]) => `[${id}]: ${href}`);
  return [
    '# ' + title,
    ...(chapter ? [chapter.summary, `${effects[chapter.effect].label}. ${effects[chapter.effect].what}`] : []),
    `${revision} · [All pages](${new URL('/llms.txt', page)})`,
    body, ...(sources.length ? ['## In the source', sources.join('\n')] : []), definitions.join('\n')
  ].join('\n\n').trimEnd() + '\n';
}

function glossaryText(doc: Document, base: URL) {
  const definitions = [...doc.querySelectorAll('main dl > div')].map(term => {
    const link = term.querySelector('dd a')!;
    const url = new URL(markdownPath(link.getAttribute('href')!), base);
    link.remove();
    return `<a id="${term.id}"></a>\n\n## ${term.querySelector('dt')!.textContent}\n\n${term.querySelector('dd')!.textContent.trim()} [${link.textContent}](${url})`;
  });
  if (!definitions.length) throw new Error('Missing glossary entries');
  return ['# Glossary', `${revision} · [Handbook](${new URL(markdownPath('/handbook/'), base)}) · [All pages](${new URL('/llms.txt', base)})`, ...definitions].join('\n\n') + '\n';
}

async function exportDocs(dir: URL, base: URL) {
  const load = async (page: string) => createDocument(await readFile(new URL(page.slice(1) + 'index.html', dir), 'utf8'));
  const files = new Map<string, string>();
  for (const path of ['/', '/handbook/']) files.set(markdownPath(path), pageText(await load(path), new URL(path, base)));
  for (const chapter of chapters) {
    const path = pagePath(chapter.slug);
    files.set(markdownPath(path), pageText(await load(path), new URL(path, base), chapter));
  }
  files.set(markdown('glossary'), glossaryText(await load(pagePath('glossary')), base));
  files.set(markdownPath('/fonts/'), pageText(await load('/fonts/'), new URL('/fonts/', base)));
  files.set('/llms-full.txt', [...files.values()].join('\n---\n\n'));
  files.set('/llms.txt', directory(base, files));
  for (const [path, text] of files) await writeFile(new URL(path.slice(1), dir), text);
}

export default function agentDocs(): AstroIntegration {
  let base: URL, out: URL;
  return {
    name: 'outpost-agent-docs',
    hooks: {
      'astro:config:done': ({ config }) => {
        if (!config.site) throw new Error('Set Astro’s site URL to build absolute handbook links');
        base = new URL(config.site);
        out = config.outDir;
      },
      'astro:server:setup': ({ server }) => {
        // As with Pagefind, serve the last build in development.
        server.middlewares.use(async (request, response, next) => {
          const path = request.url?.split('?')[0] ?? '';
          if (!/^\/(llms(-full)?\.txt|(?:handbook\/|fonts\/)?[a-z0-9-]+\.md)$/.test(path)) return next();
          const text = await readFile(new URL(path.slice(1), out), 'utf8').catch(() => null);
          if (!text) return next();
          const local = server.resolvedUrls?.local[0];
          response.setHeader('Content-Type', path.endsWith('.md') ? 'text/markdown; charset=utf-8' : 'text/plain; charset=utf-8');
          response.end(local ? text.replaceAll(base.origin, new URL(local).origin) : text);
        });
      },
      'astro:build:done': async ({ dir, logger }) => {
        await exportDocs(dir, base);
        logger.info(`Wrote ${chapters.length + 4} pages as Markdown, llms.txt and llms-full.txt`);
      }
    }
  };
}
