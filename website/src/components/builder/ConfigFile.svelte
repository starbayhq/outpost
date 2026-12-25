<script lang="ts">
  import { onDestroy } from 'svelte';

  let { starter, toml }: { starter: string; toml: string } = $props();
  const original = $derived(starter.split('\n'));
  const lines = $derived(toml.split('\n'));
  const changed = $derived(lines.filter((line, i) => line !== original[i]).length);
  let code = $state<HTMLElement>();
  let feedback = $state<{ file: string; message: string }>();
  let timer: number;

  function showFeedback(message: string) {
    feedback = { file: toml, message };
    window.clearTimeout(timer);
    timer = window.setTimeout(() => feedback = undefined, 3000);
  }

  onDestroy(() => clearTimeout(timer));

  async function copy() {
    const text = toml;
    try {
      await navigator.clipboard.writeText(text);
      if (text === toml) showFeedback('Copied');
    } catch {
      if (text !== toml || !code) return;
      window.getSelection()?.selectAllChildren(code);
      showFeedback('Selected. Press Ctrl+C or ⌘C to copy.');
    }
  }

  function download() {
    const url = URL.createObjectURL(new Blob([toml], { type: 'application/toml' }));
    const link = document.createElement('a');
    link.href = url;
    link.download = 'config.toml';
    link.click();
    window.setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
</script>

{#snippet highlight(line: string, index: number)}
  {#if line.startsWith('#')}
    <span class="comment">{line}</span>
  {:else if line.startsWith('[')}
    <b>{line}</b>
  {:else if line}
    {const split = $derived(line.indexOf(' = ') + 3)}
    <span class={{ changed: line !== original[index] }}>{line.slice(0, split)}<span class="value">{line.slice(split)}</span></span>
  {/if}
{/snippet}

<div class="file" id="config-preview" role="region" aria-label="Configuration file" tabindex="-1">
  <div class="toolbar">
    <strong>config.toml</strong>
    <button type="button" aria-label="Copy TOML" onclick={copy} disabled={!toml}>
      <svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M9 9h11v11H9zM5 15H4V4h11v1" /></svg>
      Copy
    </button>
    <button type="button" aria-label="Download config.toml" onclick={download} disabled={!toml}>
      <svg width="16" height="16" viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v12m-5-5 5 5 5-5M4 15v5h16v-5" /></svg>
      Download
    </button>
  </div>
  <div class="feedback" role="status">{feedback?.file === toml ? feedback.message : ''}</div>
  {#if !toml}
    <p class="invalid"><a href="#config-developer">Check the developer name</a> to preview, copy or download your file.</p>
  {:else}
    <!-- A break outside the selection keeps the final newline in Chromium’s manual copy. -->
    <pre data-language="toml"><code bind:this={code}>{#each lines as line, i}{#if i > 0}{'\n'}{/if}{@render highlight(line, i)}{/each}</code><br aria-hidden="true" /></pre>
    <p class={['legend', { marked: changed > 0 }]}>
      {changed === 0 ? 'Matches the starter file.' : `${changed} ${changed === 1 ? 'line differs' : 'lines differ'} from the starter.`}
    </p>
  {/if}
</div>

<style>
  .file {
    container-type: inline-size;
    position: relative;
    border-radius: var(--corner);
    border: var(--line);
    background: var(--starbay-surface);
    min-width: 0;
    align-self: start;
  }
  .toolbar {
    display: flex;
    align-items: center;
    min-height: 3.5rem;
    padding: 0.25rem 0.75rem 0.25rem 1.25rem;
    border-bottom: var(--line);
    font-size: var(--text-label);
  }
  .toolbar strong { margin-right: auto; color: var(--starbay-heading); font: 600 1em/1.5 var(--code); }
  button {
    display: flex;
    gap: 0.4rem;
    align-items: center;
    min-height: 2.75rem;
    padding: 0 0.6rem;
    border-radius: var(--corner-small);
    font-weight: 600;
  }
  button:hover:enabled { color: var(--starbay-accent); background: var(--tint); }
  button:disabled { color: var(--starbay-secondary); cursor: not-allowed; }
  svg { stroke: currentColor; stroke-width: 1.75; stroke-linejoin: round; stroke-linecap: round; fill: none; }
  .feedback, .legend, .invalid { margin: 0; padding: 0.7rem 1.25rem; font-size: var(--text-label); }
  .feedback:not(:empty) {
    position: absolute;
    inset-inline-end: 0.75rem;
    padding: 0.35rem 0.75rem;
    background: var(--starbay-raised);
    border: var(--line);
    border-radius: var(--corner-small);
    color: var(--starbay-accent);
    font-weight: 600;
  }
  .feedback:empty { padding: 0; }
  .invalid { padding-block: 1.5rem; }
  pre {
    margin: 0;
    padding: 1.2rem 1.25rem 0;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    font: 450 var(--text-label)/1.48 var(--code);
  }
  pre code { font: inherit; }
  .comment, .legend { color: var(--starbay-secondary); }
  b { color: var(--starbay-heading); font-weight: 700; }
  .value { color: var(--starbay-accent); }
  .changed, .marked {
    border-inline-start: 3px solid var(--starbay-accent);
    padding-inline-start: 0.5rem;
    margin-inline-start: calc(-0.5rem - 3px);
    font-weight: 700;
  }
  .changed { background: var(--tint); box-decoration-break: clone; }
  .legend { margin: 0 1.25rem 1.2rem; padding: 0; }
  .marked { margin-left: calc(0.75rem - 3px); padding-left: 0.5rem; color: var(--starbay-text); }
  @container (width < 22rem) {
    .toolbar { padding: 0.125rem 0.375rem 0.125rem 0.875rem; }
    button { padding-inline: 0.5rem; }
    svg { display: none; }
    pre { padding-inline: 0.875rem; font-size: var(--text-detail); }
  }
</style>
