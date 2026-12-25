<script lang="ts">
  import type { Snippet } from 'svelte';
  import { command, files, finished, pace, project, resetRun, span, startRun } from '../../lib/session';

  let { children }: { children: Snippet } = $props();
  let rex = $state(true);
  let step = $state(0);
  let count = $state(0);
  let left = 0;
  let before = $state(0);
  const steps = ['Open', 'Run', 'Leave', 'Come back', 'Pick up'];
  let result = $state('');
  let output = $state<string[]>([]);
  const laptop = $derived(step === 1 || step === 2);
  const returned = $derived(step === 5);
  const ended = $derived(!rex && step >= 3);
  const running = $derived(step >= 2 && !ended);
  // Keep the lines on either side of a gap together. If there was no gap, keep showing live results.
  const recent = $derived(files.slice(0, output.length ? before : count).slice(-2));
  const actions = $derived([
    rex ? 'Open session “work”' : 'Log in over SSH',
    `Run ${command}`, 'Close the laptop', 'Open another computer',
    rex ? 'Return to “work”' : 'Log in again', 'Start over'
  ]);

  const caption = $derived([
    rex ? 'Your shell is waiting in a Rex session called “work”.' : 'Try the same test run in an ordinary SSH login.',
    rex ? 'You’re on the server as dev, in the pantry project. Your shell is process 4127.'
      : 'You logged in as dev and changed to the pantry project. Your shell is process 4127.',
    'The tests run on the server. See what happens when you disconnect.',
    rex ? 'Nobody is connected. The shell stays open and Rex keeps the test output.' : result,
    rex ? 'Open your Rex client on the other computer. Choose the same session.' : 'Connect to the same server from the other computer.',
    rex ? result : 'This is a new shell in your home folder. Your files are still there, but the old shell is gone.'
  ][step]);

  function restart() {
    step = 0;
    count = 0;
    before = 0;
    result = '';
    output = [];
    resetRun();
  }

  function advance() {
    if (returned) return restart();
    step++;
    if (step === 2) startRun();
    if (step === 3) {
      left = Date.now();
      before = finished(left);
      count = before;
      if (!rex) {
        result = before === files.length
          ? 'The tests finished before you left. Closing the connection ended the shell.'
          : 'The connection closed. In this example the shell and its foreground test run ended with it.';
        resetRun();
      }
    }
    if (returned && rex) {
      const now = Date.now();
      count = finished(now);
      const extra = count - before;
      result = 'Same shell, process 4127. Same folder. ' + (extra > 0
        ? `${extra} more ${extra === 1 ? 'file passed' : 'files passed'} in the ${span(now - left)} you were away.`
        : count === files.length ? 'The tests had already finished when you left.' : 'You got back before the next file finished.');
      output = files.slice(Math.max(before, count - 2), count);
    }
  }

  // Only test progress updates on the clock.
  $effect(() => {
    if (!running) return;
    const timer = window.setInterval(() => {
      count = finished();
      if (count === files.length) clearInterval(timer);
    }, pace);
    return () => clearInterval(timer);
  });
</script>

<div class="reading">{@render children()}</div>
<div class="interactive" data-pagefind-ignore>
  <fieldset>
    <legend class="visually-hidden">How to connect</legend>
    {#each [true, false] as withRex}
      <label>
        <input type="radio" name="connection" value={withRex} bind:group={rex} onchange={restart} />
        {withRex ? 'With Rex' : 'Plain SSH'}
      </label>
    {/each}
  </fieldset>

  <ol class="steps" aria-label="Session steps">
    {#each steps as label, index}
      <li aria-current={step === index + 1 ? 'step' : undefined}>{label}</li>
    {/each}
  </ol>

  {#snippet passes(lines: string[])}
    {#each lines as file}
      {const split = $derived(file.lastIndexOf('/') + 1)}
      <div class="pass">PASS <span class="path">{file.slice(0, split)}</span>{file.slice(split)}</div>
    {/each}
  {/snippet}

  {#snippet computer(first: boolean)}
    {const connected = $derived(first ? laptop : returned)}
    {const ready = $derived(first ? step === 0 : step === 4)}
    <div class={['device', first ? 'first' : 'other', { connected, current: first === (step < 4) }]}>
      <div class="title">
        <b>{first ? 'Your laptop' : 'Other computer'}</b>
        <span>{connected ? 'Connected' : ready ? 'Ready' : first ? 'Closed' : 'Offline'}</span>
      </div>
      <div class="screen">
        {#if connected}
          <div class="prompt">dev@server:<wbr />{ended ? '~' : project}$</div>
          {#if running}
            <div class="command">{command}</div>
            {@render passes(recent)}
            {#if returned && output.length}
              <div class="away">
                <div class="divider">While you were away</div>
                {@render passes(output)}
              </div>
            {/if}
            <div class="total">{count} of {files.length} files passed</div>
          {/if}
        {:else if ready}
          <div class="prompt">dev@{first ? 'laptop' : 'desktop'}:~$</div>
        {/if}
      </div>
    </div>
  {/snippet}

  <div class="diagram">
    {@render computer(true)}
    <div class="server">
      <div class="title"><b>Your server</b></div>
      <div class="tree">
        <div>{rex ? 'Rex server' : 'SSH server'}</div>
        {#if rex}
          <div class="branch">Session <strong>work</strong></div>
        {/if}
        {#if rex || laptop || returned}
          <div class={['branch', { inset: rex }]}>
            bash <span>· process {ended ? '5832' : '4127'}</span>
            <div>{ended ? '~' : project}</div>
            {#if running}
              <div class={['branch', { active: count < files.length }]}>{command}{count < files.length ? '' : ' finished'}</div>
            {/if}
          </div>
        {:else}
          <div class="branch">{ended ? 'Process 4127 ended' : 'Waiting for login'}</div>
        {/if}
      </div>
      {#if running}
        <div class={['count', { active: count < files.length }]}>{count} of {files.length} files passed</div>
      {:else if ended && !returned}
        <div class="count">{count === files.length ? 'Tests finished' : 'Test run stopped'}</div>
      {/if}
    </div>
    {@render computer(false)}
  </div>
  <div class="advance">
    <div role="status" aria-atomic="true">{caption}</div>
    <button class="button main" type="button" onclick={advance}>{actions[step]}</button>
  </div>
</div>

<style>
  .interactive { display: none; }
  @media screen and (scripting: enabled) {
    .reading { display: none; }
    .interactive { display: block; font: 500 1rem/1.45 var(--interface); }
  }
  fieldset {
    display: flex;
    gap: 1.5rem;
    margin: 0;
    padding: 0;
    border: none;
    border-block-end: var(--line);
    min-width: 0;
  }
  label {
    display: flex;
    gap: 0.5rem;
    align-items: center;
    min-height: 2.75rem;
    border-block-end: 2px solid transparent;
    cursor: pointer;
  }
  label:has(:checked) { color: var(--starbay-heading); border-color: currentColor; }
  input { width: 1rem; height: 1rem; margin: 0; accent-color: var(--starbay-text); }
  label:has(:focus-visible) { outline: 2px solid var(--starbay-accent); outline-offset: 2px; }

  .steps {
    display: flex;
    align-items: center;
    margin: 1rem auto 1.625rem;
    padding: 0;
    max-width: 37rem;
    color: var(--starbay-secondary);
    font-size: 0.9375rem;
    list-style: none;
  }
  li { display: flex; align-items: center; white-space: nowrap; }
  li + li { flex: 1 0 auto; }
  li + li::before { content: ''; flex: 1; border-block-start: var(--line); margin-inline: 0.75rem; }
  [aria-current] { color: var(--starbay-heading); font-weight: 700; }

  .diagram {
    display: grid;
    grid-template-columns: 30% 1fr 30%;
    column-gap: 1rem;
    padding-block-end: 1.75rem;
  }
  .title {
    display: flex;
    align-items: baseline;
    justify-content: space-between;
    gap: 0.25rem;
    margin-block-end: 0.625rem;
    color: var(--starbay-secondary);
    font-size: 0.9375rem;
  }
  b { color: var(--starbay-heading); font-size: 1.125rem; font-weight: 630; }
  .connected .title span, .active { color: var(--starbay-accent); }
  .device { container-type: inline-size; }
  .screen {
    /* Room for the prompt, the last two results on each side of the break and the total. */
    min-height: 15.5rem;
    padding: 1rem;
    border: var(--line);
    border-radius: var(--corner);
    background: var(--starbay-surface);
    font: 450 0.875rem/1.55 var(--code);
    overflow-wrap: anywhere;
  }
  .prompt, .total { color: var(--starbay-secondary); }
  .connected .prompt { color: var(--starbay-heading); }
  .prompt:last-child::after {
    content: '';
    display: inline-block;
    width: 0.55em;
    height: 1em;
    margin-inline-start: 0.5em;
    vertical-align: -0.125em;
    background: var(--starbay-secondary);
  }
  .command { margin-block-end: 0.5rem; font-weight: 600; }
  .divider {
    margin-block: 0.625rem 0.25rem;
    padding-block-start: 0.5rem;
    border-block-start: var(--line);
    color: var(--starbay-secondary);
    font: 550 var(--text-label)/1.4 var(--interface);
  }
  .total { margin-block-start: 0.5rem; }
  @container (width < 18rem) {
    .screen { padding: 0.75rem 0.5rem; min-height: 16.5rem; }
    .title { font-size: var(--text-label); }
    b { font-size: 1rem; }
  }
  @container (width < 17.5rem) {
    .path { display: none; }
    .pass { letter-spacing: -0.025em; }
  }

  .server { min-width: 0; }
  .server .title { justify-content: center; }
  .tree, .count { font: 500 clamp(1rem, 1.9vw, 1.125rem)/1.8 var(--code); }
  .tree {
    width: fit-content;
    min-width: min(100%, 26ch);
    margin: 1.25rem auto 0;
    overflow-wrap: anywhere;
  }
  .tree span { color: var(--starbay-secondary); }
  .branch { position: relative; margin-inline-start: 0.5em; padding-inline-start: 1.5em; }
  .branch::before {
    content: '';
    position: absolute;
    inset: -0.2em auto auto 0;
    width: 1em;
    height: 1.1em;
    border-inline-start: 1px solid var(--starbay-secondary);
    border-block-end: 1px solid var(--starbay-secondary);
  }
  .inset { margin-inline-start: 2.5em; }
  .count { margin-block-start: 0.75rem; text-align: center; font-weight: 600; }
  .advance {
    display: grid;
    grid-template-columns: 1fr 14rem;
    align-items: center;
    gap: 1rem 2rem;
    border-block: var(--line);
    padding-block: 1.25rem;
    font: 400 1rem/1.6 var(--reading);
  }
  [role='status'] { align-content: center; min-height: 2lh; max-width: 37rem; }
  .button { min-height: 2.75rem; font-size: 1rem; }
  @media (width >= 50rem) {
    fieldset { justify-content: end; margin-block-start: -2.125rem; padding-block-end: 0.375rem; }
  }
  @media (50rem <= width < 58rem) {
    .diagram { grid-template-columns: 31% 1fr 31%; column-gap: 0.625rem; }
    .tree { min-width: 0; }
    .branch { padding-inline-start: 1.125em; }
    .branch::before { width: 0.75em; }
    .inset { margin-inline-start: 2em; }
  }
  @media (width < 50rem) {
    .diagram { grid-template-columns: minmax(0, 1fr); gap: 1rem; padding-block-end: 0.75rem; }
    .device:not(.current) { display: none; }
    .current { grid-row: 1; }
    fieldset { margin-block-start: 0.5rem; }
    .steps { margin-block: 0.875rem 1rem; font-size: var(--text-label); }
    li + li::before { margin-inline: 0.375rem; }
    .screen { min-height: 13.5rem; padding: 0.75rem; line-height: 1.45; }
    .divider { margin-block: 0.375rem 0.125rem; padding-block-start: 0.375rem; }
    .command { margin-block-end: 0.25rem; }
    .total { margin-block-start: 0.25rem; }
    .server { min-height: 12.25rem; }
    .server .title { margin: 0; }
    .tree, .count { font-size: 1rem; line-height: 1.55; }
    .tree { margin-block-start: 0.5rem; }
    .count { margin-block-start: 0.375rem; }
    .advance { grid-template-columns: 1fr; gap: 0.625rem; padding-block: 0.75rem; }
    [role='status'] { min-height: 3lh; line-height: 1.45; }
  }
  @media (width < 24rem) {
    [role='status'] { min-height: 4lh; }
    li + li::before { margin-inline: 0.1875rem; }
  }
</style>
