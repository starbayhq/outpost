// @ts-check
import { statSync } from 'node:fs';
import { relative, resolve, sep } from 'node:path';
import { verifyExcerpt } from '../../src/lib/verify.ts';

/** @param {import('astro-expressive-code').MetaOptions} meta @param {string} code @param {string} where */
export function checkExcerpt(meta, code, where) {
  const file = meta.getString('title');
  const source = meta.list('source');
  if (source.some(option => option.raw.trim() !== 'source')) {
    throw new Error(`${where}: write a bare source flag because line ranges are no longer used.`);
  }
  if (source.length) {
    if (!file) throw new Error(`${where}: quoted code needs title="path" and a bare source flag.`);
    verifyExcerpt({ file, text: code }, where);
  } else if (file) {
    const snapshot = resolve('.source/outpost');
    const target = resolve(snapshot, file);
    if (target.startsWith(snapshot + sep) && statSync(target, { throwIfNoEntry: false })?.isFile()) {
      throw new Error(`${where}: ${file} is in the snapshot and needs a bare source flag.`);
    }
  }
}

/** @param {string | undefined} file */
export function location(file) {
  return file ? relative(process.cwd(), file) : 'A code block';
}
