<script lang="ts">
  import { tick, type Snippet } from 'svelte';

  interface Line {
    text: string;
    indent?: string;
    tone?: string;
    name?: string;
    message?: string;
  }
  interface Step {
    title: string;
    note: string;
    command: string;
    excerpt: Line[];
    output: Line[];
    changes: boolean;
  }
  interface Group {
    name: string;
    subject: string;
    count: number;
    rows: { id: string; state: string; message: string }[];
  }
  let { steps, groups, prompt, children }: {
    steps: Step[]; groups: Group[]; prompt: string; children: Snippet;
  } = $props();

  const inspect = 0, plan = 1, approve = 2, apply = 3, verify = 4, again = 5, declined = 6;
  const readingOrder = $derived([inspect, plan, approve, declined, apply, verify, again]
    .map(index => ({ index, step: steps[index] })));
  let current = $state(inspect);
  let selected = $state<Group>();
  let dialog: HTMLDialogElement;
  let art: HTMLDivElement;
  let controls: HTMLDivElement;
  let stepsArea: HTMLDivElement;
  let back = $state<HTMLButtonElement>();
  let next = $state<HTMLButtonElement>();
  let no = $state<HTMLButtonElement>();
  let expanded = $state(false);
  let building = $state(false);
  const view = $derived(current === inspect ? 'empty' : current === apply ? 'built'
    : current === verify || current === again ? 'lit' : 'planned');
  const number = $derived((current === declined ? approve : current) + 1);
  const action = $derived(['Show the plan', 'Review before applying', '', 'Verify', 'Run it again', 'Start over', 'Review again'][current]);

  async function go(to: number, backwards = false) {
    building = current === approve && to === apply;
    current = to;
    expanded = false;
    await tick();
    const target = current === approve ? no : backwards && current !== inspect ? back : next;
    // If even the transcript and buttons alone exceed the phone screen, start at the
    // heading so that the reader sees the proposed changes before making a decision.
    if (stepsArea.offsetHeight > innerHeight - 16) {
      const heading = stepsArea.querySelector<HTMLElement>('.current h3');
      heading?.focus({ preventScroll: true });
      heading?.scrollIntoView({ block: 'start' });
      return;
    }
    target?.focus({ preventScroll: true });

    // Keep the drawing and controls together when there is room.
    const top = art.getBoundingClientRect().top - 16;
    const bottom = controls.getBoundingClientRect().bottom + 16 - innerHeight;
    if (bottom > 0) window.scrollBy(0, bottom);
    else if (top < 0) window.scrollBy(0, Math.max(top, bottom));
  }

  function answer(event: KeyboardEvent) {
    if (event.altKey || event.ctrlKey || event.metaKey || event.repeat || event.isComposing) return;
    const key = event.key.toLowerCase();
    if (key === 'y' || key === 'n') {
      event.preventDefault();
      go(key === 'y' ? apply : declined);
    }
  }

  async function choose(group: Group) {
    selected = group;
    await tick();
    dialog.showModal();
    dialog.scrollTop = 0;
  }
</script>

{#snippet transcript(lines: Line[])}
  {#each lines as line, at}{#if at}{'\n'}{/if}<span class={['line', { continued: line.indent }]}>
    {#if line.indent}<span class="indent">{line.indent}</span>{/if}<span data-tone-of={line.tone}>
      {#if line.tone === 'sum'}
        {#each line.text.split('  ') as count, i}{#if i}{'  '}{/if}<span>{count}</span>{/each}
      {:else}
        {line.text}
      {/if}
    </span>{#if line.name}<span class="name">{line.name}</span><span class="message">{line.message}</span>{/if}
  </span>{/each}
{/snippet}

<div class="walk">
  <div class="art">
    <div class={['drawing', { building }]} data-state={view} bind:this={art}>
      {@render children()}
    </div>
    <div class="under">
      <p class="safety"><strong>Keep a way back in.</strong> Before changing SSH or the firewall, make sure you can log in through your provider’s console without SSH. Keep the root session open until a new login works from a second terminal.</p>
      {#if current !== inspect}
        <div class="key" role="group" aria-label="Explore the first plan">
          {#each groups as group}
            <button type="button" aria-haspopup="dialog" onclick={() => choose(group)}
              aria-label={`${group.name}, ${group.subject}, ${group.count} ${group.count === 1 ? 'change' : 'changes'}`}>
              {group.name} <span>{group.count}</span>
            </button>
          {/each}
        </div>
        <div class="label caption">Select a component to read the original plan.</div>
      {/if}
    </div>
  </div>

  <div class="steps" bind:this={stepsArea}>
    <div class="visually-hidden" role="status" aria-atomic="true">
      Step {number} of 6. {steps[current].title}. {steps[current].note}
    </div>

    {#each readingOrder as { index, step }}
      <div class={['step', { current: current === index }]}>
        <header>
          <h3 tabindex="-1">{step.title}</h3>
          {#if index !== declined}<span class="label">Step {index + 1} of 6</span>{/if}
        </header>
        <p>{step.note}</p>
        <div class="terminal">
          <div class="label">On the server, as root{step.changes ? ' · Makes changes' : ''}</div>
          <pre class="command">{step.command}</pre>
          <pre class="excerpt">{@render transcript(step.excerpt)}</pre>
          <details open={current === index && expanded} ontoggle={event => {
            if (current === index) expanded = event.currentTarget.open;
          }}>
            <summary>
              Full output<span class="short">(shortened above)</span>
            </summary>
            <!-- svelte-ignore a11y_no_noninteractive_tabindex (Make the scrollable output keyboard accessible.) -->
            <pre class="full" tabindex="0" role="region" aria-label={step.title + ' output'}>{@render transcript(step.output)}</pre>
          </details>
        </div>
      </div>
    {/each}
    <div class="controls" bind:this={controls}>
      {#if current !== inspect}
        <button type="button" class="back" bind:this={back}
          onclick={() => go(current === declined ? plan : current - 1, true)}>Back</button>
      {/if}
      {#if current === approve}
        <fieldset>
          <legend>{prompt}</legend>
          <button type="button" class="button" aria-keyshortcuts="n" onclick={() => go(declined)}
            onkeydown={answer} bind:this={no}>No <kbd>N</kbd></button>
          <button type="button" class="button" aria-keyshortcuts="y" onclick={() => go(apply)}
            onkeydown={answer}>Yes <kbd>y</kbd></button>
        </fieldset>
      {:else}
        <button type="button" class="button main" bind:this={next}
          onclick={() => go(current === declined ? approve : current === again ? inspect : current + 1)}>{action}</button>
      {/if}
    </div>
  </div>
</div>

<dialog bind:this={dialog} aria-labelledby={selected ? 'group-title' : undefined}>
  {#if selected}
    <header>
      <h3 id="group-title">{selected.name}</h3>
      <button type="button" class="button" onclick={() => dialog.close()}>Close</button>
    </header>
    <p>First plan · {selected.count} {selected.count === 1 ? 'change' : 'changes'}</p>
    {#each selected.rows as row}
      <div class="row">
        <div><span>{row.state}</span> {row.id}</div>
        <pre>{row.message}</pre>
      </div>
    {/each}
  {/if}
</dialog>

<style>
  .walk { margin-block-start: 0.875rem; }
  .art { container-type: inline-size; }
  .art, .under { display: flex; flex-direction: column; }
  .drawing :global(svg) { display: block; width: 100%; border-radius: var(--corner); }
  .drawing :global([data-part='outline']) { display: none; stroke-dasharray: 10 7; }
  .caption { display: none; text-align: center; margin-block-start: 0.5rem; }
  .safety { order: -1; margin-block: 0 1rem; font: 400 1rem/1.6 var(--reading); }
  header { display: flex; align-items: baseline; justify-content: space-between; gap: 0.75rem; }
  h3 { font: 560 1.625rem/1.25 var(--display); }
  .step { margin-block-start: 1.5rem; }
  .step p { margin-block: 0.625rem 1rem; font-size: 1rem; line-height: 1.6; }
  .controls, .key, .excerpt, .short { display: none; }
  .terminal { background: var(--starbay-surface); padding: 1rem 1.125rem 0.25rem; border-radius: var(--corner); }
  pre { white-space: pre-wrap; overflow-wrap: anywhere; margin: 0; font: 400 0.875rem/1.45 var(--code); }
  .command { font-weight: 600; color: var(--starbay-heading); margin-block: 0.25rem 0.625rem; }
  .line {
    display: inline-block;
    width: 100%;
    vertical-align: top;
    padding-inline-start: 2ch;
    text-indent: -2ch;
  }
  .name, [data-tone-of='name'], [data-tone-of='sum'] { color: var(--starbay-heading); font-weight: 650; }
  [data-tone-of='sum'] > span { white-space: pre; }
  [data-tone-of='good'] { color: var(--starbay-green); }
  [data-tone-of='todo'] { color: var(--starbay-accent); }
  [data-tone-of='warn'] { color: var(--starbay-gold); }
  [data-tone-of='bad'] { color: var(--starbay-red); }
  [data-tone-of='quiet'] { color: var(--starbay-secondary); }
  .line:has(.message) {
    display: inline-grid;
    grid-template-columns: max-content minmax(0, 1fr);
    padding-inline-start: 0;
    text-indent: 0;
    padding-block-end: 0.35em;
  }
  .line:has(.message) > [data-tone-of] { white-space: pre; }
  .message { grid-column: 1 / -1; padding-inline-start: 5ch; text-indent: -1ch; }
  /* A wrapped URL or setup script needs less than eleven spaces on a narrow screen. */
  .line.continued { padding-inline-start: 6ch; }
  .indent { font-size: 0; white-space: pre; }
  .full:focus-visible { outline-offset: -2px; }
  summary { cursor: pointer; color: var(--starbay-sea); font: 550 var(--text-label)/1.5 var(--interface); padding-block: 0.75rem; }
  summary:hover { color: var(--starbay-accent); }
  .full { max-height: 42svh; overflow: auto; margin-block: 0.25rem 1rem; padding-inline-end: 0.5rem; }
  .button, .back { min-height: 2.75rem; font: 560 1rem/1.4 var(--interface); padding-inline: 1rem; }
  .back { color: var(--starbay-sea); padding-inline-start: 0; }
  .back:hover { color: var(--starbay-accent); }
  fieldset { margin: 0; padding: 0; border: 0; min-width: 0; display: flex; justify-content: end; gap: 0.625rem; }
  legend { padding: 0; margin-block-end: 0.75rem; font: 550 0.875rem/1.55 var(--code); }
  fieldset .button { border-color: var(--starbay-secondary); }
  kbd { font-size: 0.875rem; color: var(--starbay-secondary); }

  dialog { width: min(41rem, 100% - 2rem); max-height: 80svh; overscroll-behavior: contain; }
  dialog header { position: sticky; top: -1.5rem; align-items: center; margin-block-start: -1.5rem; padding-block: 1.25rem 0.75rem; background: var(--starbay-background); }
  dialog p { font: 500 1rem/1.5 var(--interface); }
  .row { padding-block: 1rem; border-block-start: var(--line); }
  .row div { margin-block-end: 0.375rem; overflow-wrap: anywhere; font: 600 0.875rem/1.55 var(--code); }
  .row span { color: var(--starbay-accent); }

  @media screen and (scripting: enabled) {
    .walk { display: grid; grid-template-columns: minmax(0, 1fr); gap: 1.75rem clamp(1.75rem, 4vw, 3rem); }
    .under { display: contents; }
    .caption { display: block; }
    .step { margin-block: 0; }
    .step:not(.current) { display: none; }
    .controls { display: flex; gap: 0.5rem; align-items: end; justify-content: space-between; margin-block-start: 1rem; }
    .controls .main { margin-inline-start: auto; }
    .excerpt { display: block; }
    details:not([open]) .short { display: inline; margin-inline-start: 0.25em; }
    .terminal:has([open]) .excerpt { display: none; }
    .key { display: grid; grid-template-columns: 17% 22% 22% 20% 19%; font: 560 clamp(0.8125rem, 3.8cqi, 1rem)/1.35 var(--interface); }
    .key button { white-space: nowrap; position: relative; padding: 0.625rem 0; color: var(--starbay-sea); border-block-end: var(--line); }
    .key span { display: block; color: var(--starbay-secondary); font-variant-numeric: tabular-nums; }
    /* The label and its part of the drawing are a single target. */
    .key button::before { content: ''; position: absolute; inset: -29cqi 0 100%; }
    .key button:nth-child(3)::before { top: -40cqi; }
    .key button:focus-visible { outline-offset: -1px; }
    .key button:is(:hover, :focus-visible) { color: var(--starbay-accent); border-color: currentColor; }
    .drawing[data-state='empty'] :global([data-part='solid']),
    .drawing[data-state='planned'] :global([data-part='solid']),
    .drawing:not([data-state='lit']) :global([data-part='lights']) { display: none; }
    .drawing[data-state='planned'] :global([data-part='outline']) { display: inline; }
  }
  @container (width < 21rem) {
    .key { grid-template-columns: 19% 25% 20% 19% 17%; }
  }
  @media (width < 23rem) {
    .terminal { padding-inline: 0.75rem; }
    .controls .button { padding-inline: 0.75rem; }
    .step p { margin-block: 0.5rem; }
    .steps pre { font-size: var(--text-detail); }
  }
  @media screen and (scripting: enabled) and (width >= 48rem) {
    /* The transcript can grow to its full height without moving the controls. */
    .walk { grid-template-columns: minmax(0, 1fr) minmax(0, 1.09fr); grid-template-rows: auto auto 1fr; row-gap: 0; }
    .art { grid-area: 1 / 1; }
    .under { display: flex; min-height: 16rem; }
    .safety { order: 1; margin-block: auto; padding-block: 1rem; }
    .steps { display: contents; }
    .step { grid-area: 1 / 2 / 4 / 3; }
    .controls { grid-area: 2 / 1; margin: 0; border-block-start: var(--line); padding-block-start: 1rem; min-height: 6rem; }
    .controls .main { min-width: 13.5rem; }
    .terminal pre { font-size: var(--text-detail); }
    @container (width < 25rem) {
      .under { min-height: 18rem; }
    }
  }
  @media screen and (scripting: enabled) and (width >= 66rem) {
    .controls { min-height: 0; }
    fieldset legend { float: left; margin: 0 0.75rem 0 0; line-height: 2.75rem; }
  }
  @media screen and (scripting: enabled) and (prefers-reduced-motion: no-preference) {
    .building :global([data-part='solid']) { animation: assemble 220ms ease-out var(--delay, 0ms) both; }
    .building :global([data-part='core']) { --delay: 180ms; }
    .building :global([data-part='workbench']) { --delay: 360ms; }
    .building :global([data-part='baseline']) { --delay: 540ms; }
    .building :global([data-part='docker']) { --delay: 720ms; }
    @keyframes assemble { from { opacity: 0; } to { opacity: 1; } }
  }
</style>
