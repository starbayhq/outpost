/**
 * What Outpost really prints. `pnpm facts` runs the pinned source on Outpost's own simulated
 * server and writes every transcript to src/data/outpost/transcripts/.
 */
import index from '../data/outpost/transcripts/index.json';
import { outpost } from '../data/handbook';
import type { Where } from '../data/prompts';

const texts = import.meta.glob<string>('../data/outpost/transcripts/*.txt', { query: '?raw', import: 'default', eager: true });
export type TranscriptName = keyof typeof index;

export interface Transcript {
  command: string;
  where: Where;
  /** The exit code. */
  exit: number;
  lines: string[];
  errors: string[];
}

const split = (text: string) => text.replace(/\n$/, '').split('\n').filter((line, _at, all) => line || all.length > 1);

export function transcript(name: string): Transcript {
  const run = (index as Record<string, { args: string[]; user: string; exit: number; stderr?: string }>)[name];
  if (!run) throw new Error(`There is no transcript "${name}". See src/data/outpost/transcripts/index.json for Outpost ${outpost.version}.`);
  return {
    // The program was told not to use colors, because a file can't have any. Nobody types that.
    command: ['starbay-outpost', ...run.args.filter(argument => argument !== '--no-color')].join(' '),
    where: run.user === 'root' ? 'root' : 'dev',
    exit: run.exit,
    lines: split(texts[`../data/outpost/transcripts/${name}.txt`] ?? ''),
    errors: split(run.stderr ?? '')
  };
}

/** The words that say how something is, with the color each of them gets. */
const tones: Record<string, string> = {
  pending: 'todo', waiting: 'todo', attention: 'warn', failed: 'bad', fail: 'bad', warn: 'warn', unknown: 'warn',
  present: 'good', pass: 'good', skip: 'quiet', skipped: 'quiet', preserved: 'quiet', absent: 'quiet',
  installed: 'good', running: 'todo', succeeded: 'good'
};
export interface Piece { text: string; tone?: string }

/** Split a line of output into pieces, so that the state of a row can have a color. */
export function pieces(line: string): Piece[] {
  const row = /^( {2})([a-z]+)( {1,10})(\S.*)$/.exec(line);
  if (row && tones[row[2]]) return [{ text: row[1] }, { text: row[2], tone: tones[row[2]] }, { text: row[3] + row[4] }];
  if (/^[a-z][a-z-]*$/.test(line)) return [{ text: line, tone: 'name' }];
  if (/^\d+ (?:pending|need)|^Nothing to change\.|^Summary /.test(line)) return [{ text: line, tone: 'sum' }];
  return [{ text: line }];
}

/** "1-4,9" gives lines 1 to 4 and line 9. Whatever is left out in between becomes "…". */
export function pick(lines: string[], wanted: string, where: string) {
  const out: string[] = [];
  let last = 0;
  for (const range of wanted.split(',')) {
    const [from, to = from] = range.trim().split('-').map(Number);
    if (!(from > last && to >= from && to <= lines.length)) throw new Error(`${where}: lines="${wanted}" doesn’t fit a transcript of ${lines.length} lines.`);
    if (from > last + 1) out.push('…');
    out.push(...lines.slice(from - 1, to));
    last = to;
  }
  if (last < lines.length) out.push('…');
  return out;
}
