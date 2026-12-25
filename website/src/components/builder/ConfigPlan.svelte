<script lang="ts">
  import { onMount } from 'svelte';
  import plan from '../../data/outpost/plan.json';
  import { settings, type SettingPath } from '../../lib/settings';

  let { developer, create, rows, planSummary, expanded = $bindable() }: {
    developer: string; create: boolean; rows: typeof plan.rows; planSummary: string; expanded: boolean;
  } = $props();
  const labels = new Map(settings.map(setting => [setting.path, setting.label]));

  // Keep the closed plan out of the HTML, but have its rows ready for the very next Tab.
  let ready = $state(false);
  onMount(() => { ready = true; });

  function settingLabel(row: typeof plan.rows[number]) {
    if (row.component === 'account') return labels.get('machine.create_developer');
    return row.setting ? labels.get(row.setting as SettingPath) : 'Always included';
  }

  // Rename the example account, keeping system paths such as /dev/null intact.
  function forAccount(text: string) {
    return text.replace(/\bdev\b(?!\/)/g, developer);
  }
</script>

<div class="plan" id="config-plan" tabindex="-1">
  {#if !developer}
    <p>Choose a valid developer name to see the example plan.</p>
  {:else if !create}
    <strong>The plan stops if the account is missing.</strong>
    <pre><code>{forAccount(plan.missingAccount)}</code></pre>
  {:else}
    <details bind:open={expanded}>
      <summary>
        <span><strong>{planSummary}</strong> on a fresh server</span>
        <span class="reveal">{expanded ? 'Hide plan' : 'View plan'}</span>
      </summary>
      {#if ready}
        <p>These rows come from Outpost’s tests on a simulated server. Open a row to read the message. Your plan depends on what’s already installed.</p>
        {#each rows as row (row.id)}
          <details class="row">
            <summary>
              <span>{settingLabel(row)}</span>
              <code>{forAccount(row.id)}</code>
              <span>{row.state}</span>
            </summary>
            <pre><code>{forAccount(row.message)}</code></pre>
          </details>
        {/each}
      {/if}
    </details>
  {/if}
</div>

<style>
  .plan { margin-top: 1.75rem; border-block: var(--line); padding-block: 0.5rem; }
  summary {
    display: flex;
    justify-content: space-between;
    align-items: center;
    min-height: 2.75rem;
    gap: 0.75rem;
    cursor: pointer;
    list-style: none;
  }
  summary::-webkit-details-marker { display: none; }
  .reveal { margin-left: auto; font-size: var(--text-label); font-weight: 600; }
  .reveal, summary::after, summary:hover { color: var(--starbay-accent); }
  summary::after { content: '+'; font-size: 1.2rem; }
  details[open] > summary::after { content: '−'; }
  .row { border-top: var(--line); font-size: var(--text-label); }
  .row summary { display: grid; grid-template-columns: 12rem 1fr 4rem 1rem; padding-block: 0.5rem; }
  .row summary span { color: var(--starbay-secondary); }
  .row summary code { background: none; padding: 0; font-size: var(--text-detail); }
  p { margin: 0.25rem 0 1rem; color: var(--starbay-secondary); font-size: var(--text-label); }
  p:only-child { margin: 0; }
  pre { margin: 0.5rem 0; padding: 0.875rem; white-space: pre-wrap; font-size: var(--text-detail); background: var(--starbay-surface); }
  @container (width < 43rem) {
    .row summary { grid-template-columns: 1fr auto auto; gap: 0.25rem 0.5rem; }
    .row summary code { grid-row: 2; grid-column: 1 / -1; }
    .reveal { display: none; }
  }
</style>
