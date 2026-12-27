/** What the handbook remembers and does in the browser. Every page also reads without it. */
import { markOptions } from './options';

const root = document.documentElement;
const keys = { depth: 'outpost.depth', read: 'outpost.read', last: 'outpost.last' };

function get(key: string) {
  try { return localStorage.getItem(key); } catch { return null; }
}
function set(key: string, value: string) {
  try { localStorage.setItem(key, value); } catch { /* It still works for this page. */ }
}

/* Deep dives: one switch opens or closes all of them. */
const depth = document.querySelector<HTMLInputElement>('input[data-depth]');
const dives = document.querySelectorAll<HTMLDetailsElement>('details[data-deep-dive]');
if (depth && !dives.length) depth.closest('label')!.hidden = true;
if (depth) {
  depth.checked = root.dataset.depth === 'deep';
  depth.addEventListener('change', () => {
    const value = depth.checked ? 'deep' : 'tour';
    root.dataset.depth = value;
    for (const dive of dives) dive.open = depth.checked;
    set(keys.depth, value);
  });
}
let wasOpen: boolean[] = [];
addEventListener('beforeprint', () => {
  wasOpen = [...dives].map(dive => dive.open);
  for (const dive of dives) dive.open = true;
});
addEventListener('afterprint', () => dives.forEach((dive, index) => { dive.open = wasOpen[index]; }));

/* Which chapters have been read to the end, and which one was open last. */
function readChapters(): string[] {
  try {
    const value: unknown = JSON.parse(get(keys.read) ?? '[]');
    return Array.isArray(value) ? value.filter(entry => typeof entry === 'string') : [];
  } catch { return []; }
}
const links = [...document.querySelectorAll<HTMLAnchorElement>('[data-chapter-link]')];
function markRead() {
  const read = new Set(readChapters());
  for (const link of links) {
    const mark = link.querySelector('.read');
    if (!read.has(link.dataset.chapterLink!)) mark?.remove();
    else if (!mark) {
      const sign = document.createElement('span');
      sign.className = 'read';
      sign.textContent = 'Read';
      link.append(sign);
    }
  }
}
markRead();
addEventListener('storage', event => { if (!event.key || event.key === keys.read) markRead(); });

const resume = document.querySelector<HTMLAnchorElement>('[data-continue]');
const last = links.find(link => link.dataset.chapterLink === get(keys.last));
if (resume && last) {
  resume.href = last.href;
  resume.querySelector('span')!.textContent = last.dataset.title!;
  resume.hidden = false;
}

const slug = document.querySelector<HTMLElement>('[data-chapter-slug]')?.dataset.chapterSlug;
if (slug) set(keys.last, slug);
const end = document.querySelector('[data-reading-end]');
if (slug && end) {
  const observer = new IntersectionObserver(entries => {
    if (!entries.some(entry => entry.isIntersecting)) return;
    observer.disconnect();
    const read = readChapters();
    if (!read.includes(slug)) set(keys.read, JSON.stringify([...read, slug]));
    markRead();
  });
  observer.observe(end);
}

/* Search. The index loads with the first search. */
interface Match { url: string; excerpt: string }
interface Result extends Match { meta: { title?: string }; sub_results?: (Match & { title: string })[] }
interface Pagefind { search(query: string): Promise<{ results: { data(): Promise<Result> }[] }> }

/** Pagefind returns HTML with <mark> around each hit. Keep the text, those marks and whole options. */
function excerpt(html: string) {
  const copy = (from: Node): (Node | string)[] => [...from.childNodes].map(node => {
    if (!(node instanceof HTMLElement && node.matches('mark, span.option'))) return node.textContent ?? '';
    const element = document.createElement(node.tagName);
    element.className = node.className;
    element.append(...copy(node));
    return element;
  });
  const fragment = document.createDocumentFragment();
  fragment.append(...copy(new DOMParser().parseFromString(markOptions(html), 'text/html').body));
  return fragment;
}

const search = document.querySelector<HTMLDialogElement>('[data-search-dialog]')!;
const field = search.querySelector('input')!;
const searchStatus = search.querySelector<HTMLElement>('[role="status"]')!;
const suggestions = search.querySelector<HTMLElement>('[data-suggestions]')!;
const results = search.querySelector<HTMLElement>('[data-matches]')!;
const hint = searchStatus.textContent;
let pagefind: Promise<Pagefind> | undefined;
let latest = 0;
let timer: ReturnType<typeof setTimeout>;

for (const button of document.querySelectorAll('[data-open-search]')) button.addEventListener('click', openSearch);
function openSearch() {
  document.querySelector<HTMLDialogElement>('[data-contents-drawer][open]')?.close();
  search.showModal();
  field.focus();
  field.select();
}
search.addEventListener('click', event => {
  if (event.target === search || (event.target instanceof Element && event.target.closest('a'))) search.close();
});
search.addEventListener('keydown', event => {
  if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
  const links = [...(suggestions.hidden ? results : suggestions).querySelectorAll('a')];
  if (!links.length) return;
  event.preventDefault();
  const current = links.findIndex(link => link === document.activeElement);
  const next = event.key === 'ArrowDown' ? current + 1 : current === -1 ? links.length - 1 : current - 1;
  (links[next] ?? field).focus();
});
search.querySelector('form')!.addEventListener('submit', event => {
  // Enter opens the first result instead of closing the dialog.
  if (event.submitter && document.activeElement !== field) return;
  event.preventDefault();
  results.querySelector('a')?.click();
});
field.addEventListener('input', () => {
  const query = field.value.trim();
  const current = ++latest;
  clearTimeout(timer);
  results.replaceChildren();
  suggestions.hidden = !!query;
  searchStatus.textContent = query ? 'Searching…' : hint;
  if (!query) return;
  timer = setTimeout(async () => {
    try {
      const address = '/handbook/pagefind/pagefind.js';
      pagefind ??= import(/* @vite-ignore */ address) as Promise<Pagefind>;
      const found = (await (await pagefind).search(query)).results;
      const pages = await Promise.all(found.slice(0, 10).map(result => result.data()));
      if (current !== latest) return;
      suggestions.hidden = found.length > 0;
      searchStatus.textContent = found.length
        ? `${found.length > pages.length ? 'First ' + pages.length + ' of ' : ''}${found.length} ${found.length === 1 ? 'page' : 'pages'}`
        : 'No matches. Try a shorter word or open one of these pages.';
      results.replaceChildren(...pages.map(page => {
        const section = document.createElement('section');
        const title = document.createElement('a');
        title.className = 'found';
        title.href = page.url;
        title.textContent = page.meta.title || page.url;
        section.append(title);
        for (const match of (page.sub_results?.length ? page.sub_results : [{ ...page, title: '' }]).slice(0, 2)) {
          const link = document.createElement('a');
          link.href = match.url;
          link.append(excerpt(match.excerpt));
          section.append(link);
        }
        return section;
      }));
    } catch {
      pagefind = undefined;
      if (current !== latest) return;
      suggestions.hidden = false;
      searchStatus.textContent = import.meta.env.DEV
        ? 'The local search index is unavailable. Run pnpm build and reload this page.'
        : 'Search didn’t load. Try again or open one of these pages.';
    }
  }, 120);
});

/* Keys: / or Ctrl+K searches, the arrows go to the chapter before or after. */
addEventListener('keydown', event => {
  const { target, key } = event;
  if (event.defaultPrevented || event.repeat || event.isComposing || event.altKey || event.shiftKey) return;
  if (!(target instanceof Element) || document.querySelector('dialog[open]')) return;
  if (target.closest('input:not([type="checkbox"]), textarea, select, [contenteditable], [data-keys]')) return;
  const command = event.metaKey || event.ctrlKey;
  if (command ? key.toLowerCase() === 'k' : key === '/') {
    event.preventDefault();
    openSearch();
  } else if (!command && !target.closest('pre, .scroll, [role="tablist"]') && (key === 'ArrowLeft' || key === 'ArrowRight')) {
    document.querySelector<HTMLAnchorElement>(`[data-chapter-nav="${key === 'ArrowLeft' ? 'prev' : 'next'}"]`)?.click();
  }
});
