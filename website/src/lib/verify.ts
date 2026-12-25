/**
 * Build-time checks that keep the handbook honest.
 *
 * Every citation and every quoted excerpt is compared with the read-only snapshot in
 * .source/outpost: Outpost at the commit in src/data/handbook.ts. A mismatch fails the
 * build and names the place. While you write, with `pnpm dev`, it only prints a warning.
 *
 * Runs on the server only: in .astro components, integrations and scripts.
 * Without .source/, for example in a fresh clone, these checks are skipped.
 */
import { existsSync, readFileSync, statSync } from 'node:fs';
import { resolve, sep } from 'node:path';
import { outpost } from '../data/handbook.ts';

export interface Citation {
  /** Path in Outpost's repository, such as internal/engine/plan.go. A folder ends with a slash. */
  file: string;
}

export const snapshot = resolve(process.cwd(), '.source/outpost');
export const sourceAvailable = existsSync(snapshot);

function check(run: () => void) {
  if (!sourceAvailable) return;
  if (process.env.NODE_ENV !== 'development') return run();
  try { run(); } catch (error) { console.warn((error as Error).message); }
}

/** The cited file in the snapshot, or an error that names the place. */
function cited({ file }: Citation, where: string) {
  if (file.startsWith('/') || file.split('/').includes('..')) {
    throw new Error(`${where}: cite a path inside the repository, not ${file}`);
  }
  const path = resolve(snapshot, file);
  const entry = path.startsWith(snapshot + sep) ? statSync(path, { throwIfNoEntry: false }) : undefined;
  if (!(file.endsWith('/') ? entry?.isDirectory() : entry?.isFile())) {
    throw new Error(`${where}: ${file} is not in the snapshot of Outpost`);
  }
  return path;
}

/** The cited file or folder exists. */
export const verifyCitation = (citation: Citation, where: string) => check(() => cited(citation, where));

const squeeze = (text: string) => text.replace(/\s+/g, '');
/** A line that stands for omitted code: "// …", "# …", "<!-- … -->", also with three dots. */
const elision = /^\s*(?:\/\/|#|\/\*|<!--|--|;)?\s*(?:…|\.\.\.)\s*(?:\*\/|-->)?\s*$/;

/**
 * The excerpt appears in the cited file. Whitespace is ignored, so an excerpt may be
 * wrapped and indented differently. Lines that hold only an ellipsis split it into pieces,
 * and each piece must appear in the file, in order.
 */
export const verifyExcerpt = (excerpt: Citation & { text: string }, where: string) => check(() => {
  const source = squeeze(readFileSync(cited(excerpt, where), 'utf8'));
  const pieces = [''];
  for (const line of excerpt.text.split('\n')) {
    if (elision.test(line)) pieces.push('');
    else pieces[pieces.length - 1] += squeeze(line);
  }
  let from = 0;
  for (const piece of pieces.filter(Boolean)) {
    const at = source.indexOf(piece, from);
    if (at < 0) {
      throw new Error(`${where}: this excerpt does not appear in ${excerpt.file}.\n`
        + `Quote the source exactly (only whitespace may differ). First piece that did not match:\n${piece.slice(0, 200)}`);
    }
    from = at + piece.length;
  }
});

/** The address of a file or folder on GitHub, at the pinned commit. */
export const sourceUrl = ({ file }: Citation) =>
  `${outpost.repo}/${!file || file.endsWith('/') ? 'tree' : 'blob'}/${outpost.commit}/${file}`;
