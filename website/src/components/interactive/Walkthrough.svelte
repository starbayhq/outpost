<script lang="ts">
  import type { Step, WalkthroughProps } from './types';
  import Frame from './shared/Frame.svelte';
  import Rich from './shared/Rich.svelte';
  import Tabs from './shared/Tabs.svelte';
  import Pager from './shared/Pager.svelte';
  import { stepKey } from './shared/keys';

  let { id, title, lanes, steps = [], scenarios, sources = {} }: WalkthroughProps & {
    sources?: Record<string, string>;
  } = $props();
  const instance = $props.id();
  let scenario = $state(0);
  let current = $state(0);
  let diagram: HTMLOListElement | undefined = $state();
  const sequence = $derived(scenarios?.[scenario]?.steps ?? steps);
  const active = $derived(sequence[current]);
  const names = $derived(new Map(lanes.map((lane, index) => [lane.id, { ...lane, column: index + 1 }])));

  function select(index: number) {
    current = index;
    if (diagram?.contains(document.activeElement)) diagram.children[index]?.querySelector('button')?.focus();
  }
  function switchScenario(index: number) { scenario = index; current = 0; }

  $effect(() => {
    const row = diagram?.children[current] as HTMLElement | undefined;
    if (!diagram || !row) return;
    const gutter = diagram.firstElementChild instanceof HTMLElement ? diagram.firstElementChild.offsetTop : 0;
    const top = row.offsetTop - gutter;
    if (top < diagram.scrollTop) diagram.scrollTop = top;
    const bottom = row.offsetTop + row.offsetHeight + gutter;
    if (bottom > diagram.scrollTop + diagram.clientHeight) diagram.scrollTop = bottom - diagram.clientHeight;
  });
</script>

{#snippet detail(step: Step)}
  <h3><Rich text={step.title} /></h3>
  <p><Rich text={step.body} /></p>
  {#if step.code}
    {const { text, file, lang } = $derived(step.code)}
    {const url = $derived(file ? sources[file] : undefined)}
    <figure class="excerpt">
      <pre><code data-language={lang}>{text}</code></pre>
      {#if file}
        <figcaption>
          {#if url}<a href={url}>{file}</a>
          {:else}{file}{/if}
        </figcaption>
      {/if}
    </figure>
  {/if}
  {#if step.note}<p class="note">{step.note}</p>{/if}
{/snippet}

{#snippet list(items: Step[])}
  <ol class="sequence-reading">
    {#each items as step}
      <li>
        <p class="route">{names.get(step.from)?.label ?? step.from} → {names.get(step.to)?.label ?? step.to} · {step.label}</p>
        {@render detail(step)}
      </li>
    {/each}
  </ol>
{/snippet}

{#snippet reading()}
  <ul class="lanes reading-lanes" style:--lanes={Math.max(1, lanes.length)} aria-label="Lanes">
    {#each lanes as lane (lane.id)}
      <li class="lane" data-layer={lane.layer} title={[lane.label, lane.sub].filter(Boolean).join(' · ')}>
        <strong>{lane.label}</strong>
        {#if lane.sub}<small>{lane.sub}</small>{/if}
      </li>
    {/each}
  </ul>
  {#if scenarios?.length}
    {#each scenarios as story (story.id)}
      <h3>{story.label}</h3>
      {@render list(story.steps)}
    {/each}
  {:else}
    {@render list(steps)}
  {/if}
{/snippet}

<Frame {id} {title} {reading} onkeydown={event => stepKey(event, current, sequence.length, select)}>
  {#if scenarios?.length}
    <Tabs tabs={scenarios} selected={scenario} base={instance} label="Scenarios" select={switchScenario} />
  {/if}
  <div role={scenarios?.length ? 'tabpanel' : undefined} id={`${instance}-panel`}
    aria-labelledby={scenarios?.length ? `${instance}-tab-${scenario}` : undefined}>
    <div class="figure-split">
      <div class="plate" style:--lanes={Math.max(1, lanes.length)}>
        <div class="lanes">
          {#each lanes as lane (lane.id)}
            <div class="lane" data-layer={lane.layer} title={[lane.label, lane.sub].filter(Boolean).join(' · ')}>
              <strong>{lane.label}</strong>
              {#if lane.sub}<small>{lane.sub}</small>{/if}
            </div>
          {/each}
        </div>
        <ol class="diagram" aria-label="Sequence diagram" bind:this={diagram}>
          {#each sequence as step, index}
            {const from = $derived(names.get(step.from)?.column ?? 1)}
            {const to = $derived(names.get(step.to)?.column ?? 1)}
            {const start = $derived(Math.min(from, to))}
            {const end = $derived(Math.max(from, to) + 1)}
            <li>
              <button type="button" data-kind={from === to ? 'self' : step.kind ?? 'call'}
                style:--hop-columns={`${start} / ${end}`}
                class={{ 'last-lane': from === lanes.length, past: index < current, future: index > current }}
                aria-current={index === current ? 'step' : undefined}
                aria-label={`Step ${index + 1}: ${names.get(step.from)?.label ?? step.from} to ${names.get(step.to)?.label ?? step.to}, ${step.label}`}
                onclick={() => select(index)}>
                <span class="hop-label" title={step.label}>{step.label}</span>
                <span class={['track', { reverse: from > to }]}
                  style:--inset={`${50 / (Math.abs(from - to) + 1)}%`} aria-hidden="true"><span class="shaft"></span></span>
              </button>
            </li>
          {/each}
        </ol>
      </div>
      <div>
        <div class="figure-detail" aria-live="polite" aria-atomic="true">
          {#if active}
            <p class="route">{names.get(active.from)?.label ?? active.from} → {names.get(active.to)?.label ?? active.to}</p>
            {@render detail(active)}
          {/if}
        </div>
        <Pager {current} count={sequence.length} {select} />
      </div>
    </div>
  </div>
</Frame>

<style>
  .plate { min-inline-size: 0; font-family: var(--interface); }
  .lanes { display: grid; grid-template-columns: repeat(var(--lanes), minmax(0, 1fr)); gap: 0.25rem; }
  .lane {
    display: flex;
    flex-direction: column;
    justify-content: center;
    min-block-size: var(--control);
    min-inline-size: 0;
    padding: 0.25rem;
    border: 1px solid var(--layer-line);
    border-radius: var(--corner-small);
    color: var(--layer);
    background: var(--layer-fill);
    font-size: var(--text-detail);
    line-height: 1.25;
    text-align: center;
  }
  .lane :is(strong, small) { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  small { font-size: inherit; font-family: var(--code); color: var(--starbay-secondary); }
  .diagram {
    position: relative;
    --hop-height: max(2.5rem, var(--control));
    margin: 0;
    padding: 0.25rem 0;
    list-style: none;
    scrollbar-width: thin;
  }
  .diagram button {
    position: relative;
    display: grid;
    grid-template-columns: repeat(var(--lanes), minmax(0, 1fr));
    justify-items: stretch;
    inline-size: 100%;
    min-block-size: var(--hop-height);
    padding: 0.25rem 0;
    border: 0;
    background: repeating-linear-gradient(90deg, transparent 0 calc(50% - 1px), var(--starbay-border) 50% calc(50% + 1px), transparent calc(50% + 1px) 100%) 0 0 / calc(100% / var(--lanes)) 100%;
    color: var(--starbay-secondary);
    cursor: pointer;
    font: 500 var(--text-detail)/1.25 var(--code);
  }
  .diagram button:focus-visible { outline-offset: -2px; }
  .diagram button:hover, .diagram button[aria-current] { background-color: var(--tint); }
  .diagram button[aria-current] { color: var(--starbay-accent); font-weight: 750; }
  .diagram button.past { color: var(--starbay-secondary); }
  .diagram button.future { color: var(--starbay-secondary); }
  .hop-label, .track { grid-column: var(--hop-columns); }
  .hop-label {
    grid-row: 1;
    justify-self: center;
    max-inline-size: 100%;
    padding-inline: 0.25rem;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    background: var(--starbay-background);
  }
  [aria-current] .hop-label { background: color-mix(in srgb, var(--starbay-accent) 10%, var(--starbay-background)); }
  .track { grid-row: 2; position: relative; display: block; block-size: 0.75rem; }
  .shaft {
    position: absolute;
    inset-inline: 0;
    inset-block-start: 50%;
    block-size: 0;
    border-block-start: 1px solid currentColor;
  }
  /* Each end meets the midpoint of its lane, regardless of the span. */
  .track { margin-inline: var(--inset); }
  [aria-current] .shaft { border-block-start-width: 2px; }
  .future .shaft { opacity: .52; }
  [data-kind='reply'] .shaft { border-block-start-style: dashed; }
  .shaft::after {
    content: '';
    position: absolute;
    inset-inline-end: 0;
    inset-block-start: 0;
    inline-size: 0.5rem;
    block-size: 0.5rem;
    border-block-start: 1px solid currentColor;
    border-inline-end: 1px solid currentColor;
    transform: translateY(-55%) rotate(45deg);
  }
  .reverse .shaft::after { inset-inline: 0 auto; transform: translateY(-55%) rotate(-135deg); }
  [data-kind='event'] .shaft::after { background: currentColor; scale: .72; }
  [data-kind='store'] .shaft::after {
    border: 2px double currentColor;
    border-radius: 50%;
    background: var(--starbay-background);
    transform: translateY(-55%);
  }
  [data-kind='self'] .hop-label { position: relative; inset-inline-start: 22%; }
  [data-kind='self'] .track { margin-inline: 50% 0; }
  [data-kind='self'].last-lane .hop-label { inset-inline-start: -22%; }
  [data-kind='self'].last-lane .track { margin-inline: 0 50%; transform: scaleX(-1); }
  [data-kind='self'] .shaft {
    inset: 0 12% 0 0;
    block-size: auto;
    border: 1px solid currentColor;
    border-inline-start: 0;
    border-radius: 0 var(--corner-small) var(--corner-small) 0;
  }
  [data-kind='self'] .shaft::after {
    inset: auto auto 0 0;
    transform: translateY(54%) rotate(-135deg);
  }
  .excerpt { margin: 0.75rem 0 0; }
  pre {
    overflow: auto;
    margin: 0;
    padding: 0.75rem;
    border-radius: var(--corner-small);
    background: var(--starbay-surface);
    font-size: 0.84em;
  }
  .excerpt > figcaption, .note, .route {
    color: var(--starbay-secondary);
    font: 500 var(--text-detail)/1.45 var(--interface);
  }
  .excerpt > figcaption { margin-block-start: 0.25rem; padding: 0; border: 0; }
  .figure-detail .route { margin: 0 0 0.5rem; color: var(--starbay-accent); }
  .reading-lanes { list-style: none; margin: 0 0 1rem; padding: 0; font-family: var(--interface); }
  .sequence-reading { padding-inline-start: 1.5rem; margin: 0; }
  .sequence-reading li { margin-block-end: 1rem; break-inside: avoid; }
  .sequence-reading h3, .sequence-reading p { margin: 0.5rem 0; }
  @media print {
    pre { white-space: pre-wrap; overflow-wrap: anywhere; }
  }
  @container (width < 32rem) {
    .diagram {
      max-block-size: calc(3 * var(--hop-height) + 2 * 0.25rem);
      overflow: auto;
    }
    .reading-lanes { grid-template-columns: repeat(auto-fit, minmax(5rem, 1fr)); }
    .lane { padding-inline: 0; border-radius: var(--corner); }
    .lane strong { white-space: normal; }
    .figure-split { gap: 0.75rem; }
  }
  /* Four names side by side on the smallest phones. */
  @container (width < 18rem) { .lane { font-size: 0.75rem; } }
</style>
