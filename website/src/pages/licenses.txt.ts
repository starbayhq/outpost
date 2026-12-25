/** The notices that have to be published along with other people’s code in the site’s scripts. */
import { readFile } from 'node:fs/promises';
import type { APIRoute } from 'astro';

// Only packages with code that reaches the browser. The others run while the site is built.
const packages = [
  { name: 'Astro', folder: 'astro', license: 'LICENSE', use: 'Starts the interactive parts of a page.' },
  { name: 'Svelte', folder: 'svelte', license: 'LICENSE.md', use: 'Runs the interactive parts of a page.' },
  { name: 'Expressive Code', folder: 'astro-expressive-code', license: 'LICENSE', use: 'Copies code blocks.' },
  { name: 'Pagefind', folder: 'pagefind', license: 'LICENSE/LICENSE', use: 'Searches the handbook.' }
];

const introduction = `Code from other projects on the Starbay Outpost website

The website’s scripts contain code from the projects below. These are their notices.
The licenses of the typefaces are at /fonts/.
`;

// Read from the installed packages, so the notices match the versions in the build.
const notice = async ({ name, folder, license, use }: typeof packages[number]) => {
  const read = (file: string) => readFile(`node_modules/${folder}/${file}`, 'utf8');
  const { version }: { version: string } = JSON.parse(await read('package.json'));
  return `${'='.repeat(72)}\n${name} ${version}\n${use}\n\n${(await read(license)).trim()}\n`;
};

export const GET: APIRoute = async () => new Response(
  [introduction, ...await Promise.all(packages.map(notice))].join('\n'),
  { headers: { 'Content-Type': 'text/plain; charset=utf-8' } }
);
