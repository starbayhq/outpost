import { getCollection } from 'astro:content';
import { chapters, type Chapter } from '../data/handbook';
import { readingTime } from './words';

const entries = new Map((await getCollection('chapters')).map(entry => [entry.id, entry]));

/** The text of a chapter, or nothing while it is being written. */
export const chapterEntry = (slug: string) => entries.get(slug);

/** The contents and the chapter show the same reading time, so count it once. */
const minutes = new Map([...entries].map(([slug, entry]) => [slug, readingTime(entry.body ?? '')]));
export const chapterMinutes = (slug: string) => minutes.get(slug);

/** Every glossary term, from the chapter that introduces it. */
export const terms = new Map<string, { id: string; term: string; definition: string; chapter: Chapter }>();
for (const chapter of chapters) {
  for (const term of entries.get(chapter.slug)?.data.terms ?? []) {
    if (terms.has(term.id)) throw new Error(`Two chapters define the term "${term.id}": ${terms.get(term.id)!.chapter.slug} and ${chapter.slug}`);
    terms.set(term.id, { ...term, chapter });
  }
}
