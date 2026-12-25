import { chapterNumber, type Chapter } from '../data/handbook.ts';
import { sourceUrl } from './verify.ts';

/** The address of a file or folder listed under "In the source". */
export const chapterSource = (path: string) => sourceUrl({ file: path });

export function chapterLabel(chapter: Chapter) {
  const number = chapterNumber(chapter.slug);
  return number ? `Chapter ${number}` : 'Reference';
}
