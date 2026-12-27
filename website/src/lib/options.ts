/**
 * Browsers may end a line after any hyphen. On a phone, that can leave "--" on one line and
 * "json" on the next, which reads like a different command. Mark every option in a piece of
 * HTML, so that the style sheet can keep it in one piece. The text itself stays the same.
 */
const option = /(^|[^\w./-])(-{1,2}[A-Za-z][\w-]*|--(?![\w-]))/g;

// Leave alone the tags, the elements without text to read, and what Svelte draws again.
const parts = /<(astro-island|script|style|svg|title)\b[^]*?<\/\1>|<!--[^]*?-->|<(?:"[^"]*"|'[^']*'|[^'">])*>|[^<]+/g;

export const markOptions = (html: string) => html.replace(parts, part =>
  part.startsWith('<') ? part : part.replace(option, '$1<span class="option">$2</span>'));
