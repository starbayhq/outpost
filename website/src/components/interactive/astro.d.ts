// svelte-check uses TypeScript to resolve the registry's Astro imports.
declare module '*.astro' {
  const component: import('astro/runtime/server/index.js').AstroComponentFactory;
  export default component;
}
