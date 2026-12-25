/** Canonical HTML paths and their Markdown counterparts. Fragments belong to both editions. */
export const markdownPath = (page: string) =>
  page.replace(/^\/handbook\/([\w-]+)\/$/, '/handbook/$1.md').replace(/\/$/, '/index.md');
