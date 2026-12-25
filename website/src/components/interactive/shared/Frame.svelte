<script lang="ts">
  import type { Snippet } from 'svelte';

  let { id, title, reading, children, onkeydown }: {
    id?: string;
    title: string;
    reading: Snippet;
    children: Snippet;
    onkeydown?: (event: KeyboardEvent) => void;
  } = $props();
  const instance = $props.id();
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions (Delegate keys from focused figure controls.) -->
<section {id} aria-labelledby={`${instance}-title`} data-keys={onkeydown ? 'arrows' : undefined} {onkeydown}>
  <header id={`${instance}-title`}>{title}</header>
  <div class="reading">{@render reading()}</div>
  <div class="interactive" data-pagefind-ignore>{@render children()}</div>
</section>

<style>
  section {
    container-type: inline-size;
    min-inline-size: 0;
    margin-block: 1rem;
    border: 1px solid var(--starbay-border);
    border-radius: var(--corner);
    color: var(--starbay-text);
    background: var(--starbay-background);
    font: normal 0.9375rem/1.55 var(--reading);
    overflow-wrap: anywhere;
  }
  header {
    padding: 0.75rem 1.5rem;
    border-block-end: 1px solid var(--starbay-border);
    color: var(--starbay-secondary);
    font: 650 var(--text-detail)/1.4 var(--interface);
  }
  .reading, .interactive { padding: 1.5rem; }
  .interactive { display: none; }
  /* Select the presentation before first paint, including while the island waits to hydrate. */
  @media screen and (scripting: enabled) {
    .reading { display: none; }
    .interactive { display: block; }
  }
  @media print {
    section { box-shadow: none; }
    .reading { display: block; }
    .interactive { display: none; }
  }
  @container (width < 32rem) {
    header, .reading, .interactive { padding: 0.75rem; }
  }
  section :global(:focus-visible) {
    outline: 2px solid var(--starbay-accent);
    outline-offset: 2px;
  }
  /* Interactive lists define their own rhythm inside a chapter’s prose. */
  section .interactive :global(li + li) { margin-block-start: 0; }
  section :global(h3), section :global(h4) { letter-spacing: 0; font-style: normal; }
  section :global(code), section :global(pre) { font-family: var(--code); }
  section :global(.figure-split) { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1rem; }
  @container (width >= 48rem) {
    section :global(.figure-split) {
      grid-template-columns: minmax(0, 3fr) minmax(0, 2fr);
      align-items: start;
    }
  }
  section :global(.figure-detail) {
    min-inline-size: 0;
    padding: 1rem;
    border: 1px solid var(--starbay-border);
    border-radius: var(--corner);
    background: var(--starbay-background);
  }
  section :global(.figure-detail h3) {
    margin: 0;
    color: var(--starbay-text);
    font: 600 1.0625rem/1.3 var(--interface);
  }
  section :global(.figure-detail p) { margin: 0.5rem 0 0; }
</style>
