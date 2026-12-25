/** The license of each typeface, which has to be published along with the font files. */
import type { APIRoute } from 'astro';

const files = import.meta.glob<string>('../../assets/fonts/*/LICENSE', { query: '?raw', import: 'default', eager: true });

export const getStaticPaths = () => Object.entries(files).map(([path, text]) => ({
  params: { family: path.split('/').at(-2) }, props: { text }
}));

export const GET: APIRoute = ({ props }) => new Response(props.text, { headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
