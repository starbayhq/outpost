<script lang="ts">
  import type { QuizProps } from './types';
  import Frame from './shared/Frame.svelte';
  import Rich from './shared/Rich.svelte';
  import Button from './shared/Button.svelte';
  import Icon from './shared/Icon.svelte';

  let { id, title = 'Check yourself', questions }: QuizProps = $props();
  let choices = $state<Record<number, number | undefined>>({});
  const instance = $props.id();
</script>

{#snippet reading()}
  <ol>
    {#each questions as question}
      <li>
        <strong><Rich text={question.q} /></strong>
        <ul>{#each question.options as option}<li>{option}</li>{/each}</ul>
        <details>
          <summary>Answer and explanation</summary>
          <p><strong>{question.options[question.answer]}</strong></p>
          <p><Rich text={question.why} /></p>
        </details>
      </li>
    {/each}
  </ol>
{/snippet}

<Frame {id} {title} {reading}>
  <ol class="questions">
    {#each questions as question, index}
      {const chosen = $derived(choices[index])}
      <li class="question" aria-labelledby={`${instance}-question-${index}`}>
        <h3 id={`${instance}-question-${index}`}><Rich text={question.q} /></h3>
        <div class="options" role="group" aria-labelledby={`${instance}-question-${index}`}>
          {#each question.options as option, optionIndex}
            {const result = $derived(chosen === undefined ? undefined : optionIndex === question.answer ? 'correct' : optionIndex === chosen ? 'wrong' : undefined)}
            <Button aria-pressed={chosen === undefined ? undefined : chosen === optionIndex} data-result={result}
              aria-disabled={chosen === undefined ? undefined : true}
              onclick={() => { if (choices[index] === undefined) choices[index] = optionIndex; }}>
              <span class="option-text">{option}</span>
              {#if result === 'correct'}<small><Icon name="yes" /> Correct</small>
              {:else if result === 'wrong'}<small class="incorrect"><Icon name="no" /> Incorrect</small>{/if}
            </Button>
          {/each}
        </div>
        <div aria-live="polite" aria-atomic="true">
          {#if chosen !== undefined}
            <p><strong>{chosen === question.answer ? 'Correct.' : `Correct answer: ${question.options[question.answer]}.`}</strong> <Rich text={question.why} /></p>
          {/if}
        </div>
        {#if chosen !== undefined}
          <Button variant="quiet" onclick={(event) => {
            event.currentTarget.closest('li')?.querySelector('button')?.focus();
            choices[index] = undefined;
          }}>Try again</Button>
        {/if}
      </li>
    {/each}
  </ol>
</Frame>

<style>
  .questions { display: grid; gap: 1rem; padding: 0; margin: 0; list-style: none; }
  .question { padding: 1rem; border: 1px solid var(--starbay-border); border-radius: var(--corner); background: var(--starbay-background); }
  h3 { margin: 0 0 0.75rem; font: 600 1.0625rem/1.4 var(--reading); }
  .options { display: grid; gap: 0.5rem; }
  .options :global(button) { justify-content: space-between; padding: 0.5rem 0.75rem; }
  .options :global(button[aria-disabled='true']) { cursor: default; }
  .options :global([data-result='wrong']) { border-color: var(--starbay-red); box-shadow: inset 0 -2px var(--starbay-red); background: var(--starbay-background); }
  .options :global([data-result='correct']) { border-color: var(--starbay-accent); background: var(--tint); }
  .option-text { min-inline-size: 0; }
  small { display: inline-flex; flex: none; white-space: nowrap; align-items: center; gap: 0.25rem; font-size: var(--text-detail); color: var(--starbay-accent); }
  small.incorrect { color: var(--starbay-red); }
  p, details { margin-block: 0.5rem; }
  summary { cursor: pointer; font-family: var(--interface); min-block-size: var(--control); }
  @container (width < 32rem) { .question { padding: 0.75rem; } }
  @media print { details::details-content { content-visibility: visible; } }
</style>
