<script lang="ts">
  import type { Snippet } from 'svelte';
  import type { HTMLButtonAttributes } from 'svelte/elements';

  let { children, variant = 'standard', ...attributes }: HTMLButtonAttributes & {
    children: Snippet;
    variant?: 'standard' | 'primary' | 'quiet';
  } = $props();
</script>

<button type="button" data-variant={variant} {...attributes}>{@render children()}</button>

<style>
  button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 0.5rem;
    min-block-size: var(--control);
    min-inline-size: var(--control);
    padding: 0.25rem 0.75rem;
    border: 1px solid var(--starbay-border);
    border-radius: var(--corner-small);
    background: var(--starbay-background);
    color: var(--starbay-text);
    font: 550 var(--text-label)/1.3 var(--interface);
    text-align: start;
    overflow-wrap: anywhere;
    cursor: pointer;
  }
  button:hover:enabled:not([aria-disabled='true']) { border-color: var(--starbay-accent); }
  button:disabled, button[aria-disabled='true'] { color: var(--starbay-secondary); cursor: default; }
  [data-variant='primary'] {
    background: var(--starbay-accent);
    border-color: var(--starbay-accent);
    color: var(--starbay-background);
  }
  [data-variant='quiet'] { background: transparent; border-color: transparent; }
  [aria-selected='true'], [aria-pressed='true'] {
    background: var(--tint);
    border-color: var(--starbay-accent);
    box-shadow: inset 0 -2px var(--starbay-accent);
  }
</style>
