<script lang="ts">
  import { tick } from 'svelte';
  import type { ExplorerProps, Region } from './types';
  import Frame from './shared/Frame.svelte';
  import Rich from './shared/Rich.svelte';
  import Button from './shared/Button.svelte';
  import Icon from './shared/Icon.svelte';

  let { id, title, root, relations = [], start }: ExplorerProps = $props();

  function paths(region: Region, ancestors: Region[], result: Map<string, Region[]>) {
    const trail = [...ancestors, region];
    result.set(region.id, trail);
    for (const child of region.children ?? []) paths(child, trail, result);
    return result;
  }

  const registry = $derived(paths(root, [], new Map()));
  let selected = $state<string>();
  let detailHeading: HTMLHeadingElement | undefined = $state();

  async function selectBox(region: string, event: MouseEvent) {
    selected = region;
    // Keyboard focus stays on the region, even when its description is below the fold.
    if (event.detail === 0) return;
    await tick();
    if (!detailHeading || getComputedStyle(detailHeading).getPropertyValue('--explorer-stacked').trim() !== '1') return;
    const { top, bottom } = detailHeading.getBoundingClientRect();
    const inset = Number.parseFloat(getComputedStyle(document.documentElement).scrollPaddingTop) || 0;
    if (top >= inset && bottom <= document.documentElement.clientHeight) return;
    const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)').matches;
    detailHeading.scrollIntoView({ block: 'center', behavior: reducedMotion ? 'instant' : 'smooth' });
  }
  const trail = $derived(registry.get(selected ?? start ?? root.id) ?? [root]);
  const current = $derived(trail[trail.length - 1]);
  const peers = $derived(relations.flatMap(({ from, to, label }) => {
    const peer = from === current.id ? to : to === current.id ? from : undefined;
    const region = peer === undefined ? undefined : registry.get(peer)?.at(-1);
    return region ? [{ region, label }] : [];
  }));
</script>

{#snippet heading(region: Region)}
  {#if region.kind}<span class="region-icon"><Icon name={region.kind} /></span>{/if}
  <span class="region-label">
    {#if region.tag}<small>{region.tag}</small>{/if}
    <strong>{region.label}</strong>
    {#if region.path}<code>{region.path}</code>{/if}
  </span>
{/snippet}

{#snippet branch(region: Region)}
  {const peer = $derived(peers.some(item => item.region.id === region.id))}
  <li data-layer={region.layer ?? ''} class={['region', {
    related: peer, active: region.id === current.id, muted: !peer && !trail.includes(region) && region.id !== current.id
  }]}>
    <button type="button" aria-current={region.id === current.id ? 'true' : undefined}
      onclick={event => selectBox(region.id, event)}>
      {@render heading(region)}
      {#if region.id === current.id}<span class="indicator">Selected</span>
      {:else if peer}<span class="indicator">Related</span>{/if}
    </button>
    {#if region.children?.length}
      <ul class={{ row: region.row }}>
        {#each region.children as child (child.id)}{@render branch(child)}{/each}
      </ul>
    {/if}
  </li>
{/snippet}

{#snippet readable(region: Region)}
  <li>
    <strong>{region.label}</strong>{region.tag ? ' · ' + region.tag : ''}
    {#if region.path} <code>{region.path}</code>{/if}
    {#if region.body}<p><Rich text={region.body} /></p>{/if}
    {#if region.children?.length}
      <ul>{#each region.children as child (child.id)}{@render readable(child)}{/each}</ul>
    {/if}
  </li>
{/snippet}

{#snippet reading()}
  <ul>{@render readable(root)}</ul>
  {#if relations.length}
    <ul aria-label="Relations">
      {#each relations as { from, to, label }}
        <li>{registry.get(from)?.at(-1)?.label ?? from} → {registry.get(to)?.at(-1)?.label ?? to} · {label}</li>
      {/each}
    </ul>
  {/if}
{/snippet}

<Frame {id} {title} {reading}>
  <div class="figure-split">
    <ul class="map" aria-label="Regions">{@render branch(root)}</ul>
    <div class="figure-detail">
      <div aria-live="polite" aria-atomic="true">
        {#if trail.length > 1}<p class="breadcrumb">{trail.slice(0, -1).map(region => region.label).join(' / ')}</p>{/if}
        <h3 class="detail-heading" bind:this={detailHeading}>{current.label}</h3>
        {#if current.body}<p><Rich text={current.body} /></p>{/if}
      </div>
      {#if peers.length}
        <h4>Talks to</h4>
        <ul class="relations">
          {#each peers as { region, label }}
            <li><Button onclick={() => selected = region.id}><span>{region.label}<small>{label}</small></span><Icon name="right" /></Button></li>
          {/each}
        </ul>
      {/if}
    </div>
  </div>
</Frame>

<style>
  ul { margin-block: 0; padding-inline-start: 1rem; }
  p { margin-block: 0.25rem 0.5rem; }
  .map, .map ul, .relations { list-style: none; padding: 0; min-inline-size: 0; }
  .map ul {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    padding: 0 0.5rem 0.5rem;
  }
  .map .row { flex-flow: row wrap; align-items: start; }
  .row > li { flex: 1 1 13rem; }
  .region {
    min-inline-size: 0;
    border: 1px solid var(--layer-line);
    border-radius: var(--corner);
    background: var(--layer-fill);
  }
  .region.muted {
    background: color-mix(in oklab, var(--layer-fill) 45%, var(--starbay-background));
    border-color: var(--starbay-border);
  }
  .region.related { border-style: dashed; border-color: var(--layer); }
  .region.active { outline: 2px solid var(--layer); outline-offset: -1px; }
  .region button {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    width: 100%;
    min-block-size: var(--control);
    border: 0;
    border-radius: var(--corner);
    padding: 0.5rem;
    background: transparent;
    color: var(--starbay-text);
    font: 500 var(--text-label)/1.3 var(--interface);
    text-align: start;
    overflow-wrap: anywhere;
    cursor: pointer;
  }
  .region button:hover { background: var(--starbay-background); }
  .region button:focus-visible { outline-offset: -2px; }
  .region-icon { color: var(--layer); }
  .region .indicator, .region-label small { color: color-mix(in srgb, var(--layer), var(--starbay-heading) 35%); }
  .region-label { flex: 1; min-inline-size: 0; }
  .region .region-label > code { color: var(--starbay-text); padding: 0; background: transparent; }
  .region-label code, small { display: block; color: var(--starbay-secondary); font-size: var(--text-detail); font-weight: 500; }
  .indicator { font: 600 var(--text-detail)/1.3 var(--interface); }
  @container (width < 32rem) {
    .map .row { flex-direction: column; align-items: stretch; }
    .row > li { flex-basis: auto; }
  }
  .detail-heading { --explorer-stacked: 1; }
  /* Match the shared frame's side-by-side breakpoint. */
  @container (width >= 48rem) { .detail-heading { --explorer-stacked: 0; } }
  .figure-detail .breadcrumb { margin: 0 0 0.5rem; color: var(--starbay-secondary); font: 550 var(--text-detail)/1.4 var(--interface); }
  h4 { margin: 1rem 0 0.5rem; font: 650 var(--text-detail)/1.4 var(--interface); }
  .relations { display: grid; gap: 0.5rem; }
  .relations :global(button) { width: 100%; justify-content: space-between; }
</style>
