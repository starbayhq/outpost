/**
 * "Rich" strings: the small inline subset that figure data may use.
 *
 *   `code`   **strong**   *emphasis*   [link](/handbook/slug/)   [link](https://…)
 *
 * Everything else is shown as written. The result is HTML that is safe to insert.
 * Works on the server and in the browser.
 */
const escapes: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' };
export const escapeHtml = (text: string) => text.replace(/[&<>"']/g, char => escapes[char]);

const safeLink = /^(?:https?:\/\/|\/(?!\/)|#)/;

export function rich(text: string | undefined): string {
  if (!text) return '';
  // Code spans come out first so that nothing inside them is formatted.
  const code: string[] = [];
  let html = escapeHtml(text).replace(/`([^`\n]+)`/g, (_, inner: string) => {
    code.push(`<code>${inner}</code>`);
    return `\u0000${code.length - 1}\u0000`;
  });
  html = html
    .replace(/\[([^\]\n]+)\]\(([^)\s]+)\)/g, (whole, label: string, target: string) => {
      const url = target.replace(/&amp;/g, '&');
      if (!safeLink.test(url)) return whole;
      const external = /^https?:/.test(url);
      return `<a href="${escapeHtml(url)}"${external ? ' rel="noopener"' : ''}>${label}</a>`;
    })
    .replace(/\*\*([^*\n]+)\*\*/g, '<strong>$1</strong>')
    .replace(/(^|[^*\w])\*([^*\n]+)\*(?![*\w])/g, '$1<em>$2</em>');
  return html.replace(/\u0000(\d+)\u0000/g, (_, index: string) => code[Number(index)]);
}

/** Rich text with its markup removed, for aria-labels and search. */
export function plain(text: string | undefined): string {
  if (!text) return '';
  return text
    .replace(/`([^`\n]+)`/g, '$1')
    .replace(/\[([^\]\n]+)\]\([^)\s]+\)/g, '$1')
    .replace(/\*\*([^*\n]+)\*\*/g, '$1')
    .replace(/(^|[^*\w])\*([^*\n]+)\*(?![*\w])/g, '$1$2');
}
