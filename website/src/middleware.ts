import { defineMiddleware } from 'astro:middleware';
import { markOptions } from './lib/options';

/** Every page passes through here once, in `pnpm dev` and while the site is built. */
export const onRequest = defineMiddleware(async (_context, next) => {
  const response = await next();
  if (!response.headers.get('Content-Type')?.startsWith('text/html')) return response;
  return new Response(markOptions(await response.text()), response);
});
