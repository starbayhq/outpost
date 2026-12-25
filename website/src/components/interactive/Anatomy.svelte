<script lang="ts">
  import type { AnatomyPart, AnatomyProps } from './types';
  import Frame from './shared/Frame.svelte';
  import Rich from './shared/Rich.svelte';
  import Pager from './shared/Pager.svelte';
  import { stepKey } from './shared/keys';

  let { id, title, parts, lang, source, citation }: AnatomyProps & { citation?: string } = $props();
  const instance = $props.id();
  let current = $state(0);
  function hotspot(part: AnatomyPart): part is Required<AnatomyPart> {
    return part.id !== undefined && part.label !== undefined && part.body !== undefined;
  }
  const annotations = $derived(parts.filter(hotspot));
  const active = $derived(annotations[current]);

  function select(index: number) { current = index; }

  function navigate(event: KeyboardEvent) {
    if (event.target instanceof HTMLPreElement) return;
    const code = event.target instanceof Element && event.target.closest('code');
    stepKey(event, current, annotations.length, index => {
      select(index);
      if (code) code.querySelector<HTMLButtonElement>(`[data-number="${index + 1}"]`)?.focus();
    });
  }
</script>

{#snippet reading()}
  <figure>
    <pre><code data-language={lang}>{parts.map(part => part.text).join('')}</code></pre>
    {#if source && citation}<figcaption><a href={citation}>{source.file}</a></figcaption>{/if}
  </figure>
  <ol>
    {#each annotations as annotation (annotation.id)}
      <li><strong>{annotation.label}</strong><p><Rich text={annotation.body} /></p></li>
    {/each}
  </ol>
{/snippet}

<Frame {id} {title} {reading} onkeydown={navigate}>
  <div class="figure-split">
    <figure>
      <!-- svelte-ignore a11y_no_noninteractive_tabindex (Give keyboard readers access to horizontal scrolling.) -->
      <pre tabindex="0" aria-label="Annotated text"><code data-language={lang}>{#each parts as part}{#if hotspot(part)}{const index = $derived(annotations.indexOf(part))}{#each part.text.split('\n') as line, lineIndex}{#if lineIndex > 0}{'\n'}{/if}{#if line || lineIndex === 0}<button type="button" class="hotspot" data-number={lineIndex === 0 ? index + 1 : undefined}
        aria-current={index === current ? 'step' : undefined} aria-controls={`${instance}-detail`}
        aria-label={`Annotation ${index + 1}: ${part.label}`} tabindex={lineIndex === 0 ? 0 : -1}
        onclick={() => select(index)}>{line}</button>{/if}{/each}{:else}{part.text}{/if}{/each}</code></pre>
      {#if source && citation}<figcaption><a href={citation}>{source.file}</a></figcaption>{/if}
    </figure>
    {#if active}
      <div>
        <div class="figure-detail" id={`${instance}-detail`} aria-live="polite" aria-atomic="true">
          <h3><span class="n">{current + 1}</span> {active.label}</h3>
          <p><Rich text={active.body} /></p>
        </div>
        <Pager {current} count={annotations.length} {select} />
      </div>
    {/if}
  </div>
</Frame>

<style>
  figure { min-inline-size: 0; margin: 0; }
  pre {
    min-inline-size: 0;
    max-inline-size: 100%;
    margin: 0;
    overflow: auto;
    white-space: pre;
    padding: 0.75rem;
    border-radius: var(--corner);
    background: var(--starbay-surface);
    font-size: var(--text-label);
    line-height: 1.85;
  }
  figure > figcaption { margin-block-start: 0.5rem; padding: 0; border: 0; color: var(--starbay-secondary); font: 500 var(--text-detail)/1.4 var(--code); }
  .hotspot {
    padding: 0;
    border-radius: var(--corner-small);
    color: var(--starbay-text);
    font: inherit;
    white-space: inherit;
    text-align: start;
    text-decoration-color: color-mix(in oklab, var(--starbay-accent) 65%, var(--starbay-surface));
    text-underline-offset: .22em;
  }
  .hotspot[aria-current] { text-decoration-line: underline; }
  .hotspot:focus-visible { outline-offset: 0; }
  @media (hover: hover) {
    .hotspot:hover { text-decoration-line: underline; }
  }
  .hotspot[data-number]::after, .n {
    display: inline-grid;
    place-items: center;
    min-inline-size: 1rem;
    min-block-size: 1rem;
    border-radius: var(--corner-small);
    background: var(--starbay-background);
    color: var(--starbay-accent);
    font: 700 var(--text-detail)/1 var(--interface);
  }
  .hotspot[data-number]::after {
    content: attr(data-number);
    margin-inline: 0.25rem;
    vertical-align: text-top;
  }
  .hotspot[aria-current][data-number]::after { background: var(--starbay-accent); color: var(--starbay-background); }
  .n { padding: 0.25rem; background: var(--tint); }
  ol { padding-inline-start: 1.5rem; }
  li p { margin-block: 0.25rem 0.75rem; }
  @media (pointer: coarse) {
    pre { line-height: var(--control); }
    .hotspot { min-block-size: var(--control); min-inline-size: var(--control); }
  }
  @media print {
    pre { white-space: pre-wrap; overflow-wrap: anywhere; }
  }
</style>
