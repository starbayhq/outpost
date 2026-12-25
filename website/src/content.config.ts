import { defineCollection } from 'astro:content';
import { glob } from 'astro/loaders';
import { z } from 'astro/zod';

/** The title, part, kind, effect and summary of a chapter are in src/data/handbook.ts. */
const chapters = defineCollection({
  loader: glob({ pattern: '*.mdx', base: './src/content/chapters' }),
  schema: z.strictObject({
    /** The files in Outpost's repository that the chapter describes. A folder ends with a slash. */
    sources: z.array(z.string()).min(1),
    /** The glossary terms this chapter introduces. */
    terms: z.array(z.strictObject({ id: z.string(), term: z.string(), definition: z.string() })).default([])
  })
});

export const collections = { chapters };
