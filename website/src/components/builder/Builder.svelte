<script lang="ts">
  import type { Snippet } from 'svelte';
  import plan from '../../data/outpost/plan.json';
  import { type SettingPath, nameProblem, presetFor, presets, settings, toToml } from '../../lib/settings';
  import ConfigFile from './ConfigFile.svelte';
  import ConfigPlan from './ConfigPlan.svelte';

  let { starter, undo, children }: { starter: string; undo: string; children: Snippet } = $props();
  let developer = $state('dev');
  let on = $state({ ...presets[0].on });
  let expanded = $state(false);
  const preset = $derived(presetFor(on));
  const problem = $derived(nameProblem(developer));
  const toml = $derived(problem ? '' : toToml(starter, developer, on));
  // UFW is already installed in the simulated server. A present row adds no pending work.
  const rows = $derived(plan.rows.filter(row => !row.setting || on[row.setting as SettingPath]));
  const pending = $derived(rows.filter(row => row.state === 'pending').length);
  const planSummary = $derived(problem ? 'Check the developer name' : !on['machine.create_developer']
    ? 'Missing account stops the plan' : `${pending} pending changes`);

  function descriptions(path: SettingPath, hint: string) {
    if (path === 'baseline.ssh') return `config-access config-undo ${hint}`;
    if (path === 'baseline.firewall') return `config-access ${hint}`;
    if (path === 'docker.rootless' && !on[path]) return `${hint} config-linger`;
    return hint;
  }

  const firstAccess = settings.find(setting => setting.access);

  function reset() {
    developer = 'dev';
    on = { ...presets[0].on };
  }
</script>

<div class="interactive" data-pagefind-ignore>
  <p class="privacy">This builder runs in your browser and never saves or sends your choices.</p>
  <div class="presets">
    <div role="group" aria-label="Configuration presets">
      {#each presets as choice (choice.id)}
        <button type="button" aria-pressed={preset === choice} onclick={() => on = { ...choice.on }}>
          {choice.label}
        </button>
      {/each}
    </div>
    <div class="actions">
      <button type="button" class="reset" onclick={reset}>Reset to starter</button>
      <a href="#config-preview">View file</a>
    </div>
  </div>
  <div class="description">
    <p>{preset?.what ?? 'Custom settings. Choose Starter to restore the switches and keep the name.'}</p>
    <a href={problem ? '#config-developer' : '#config-plan'} onclick={() => expanded = !problem}>{planSummary} <span aria-hidden="true">↓</span></a>
    <span class="visually-hidden" role="status" aria-atomic="true">{problem ?? `${preset?.label ?? 'Custom settings'}. ${planSummary}.`}</span>
  </div>

  <div class="columns">
    <form aria-label="Configuration settings" autocomplete="off" onsubmit={(event) => event.preventDefault()}>
      <div class="name">
        <label for="config-developer">Developer name</label>
        <input id="config-developer" type="text" required bind:value={developer}
          aria-invalid={!!problem} aria-describedby="config-error"
          autocapitalize="off" spellcheck="false" autocomplete="off" />
      </div>
      <p id="config-error">{problem ?? ''}</p>

      {#each settings as setting (setting.path)}
        {const hint = $derived('config-' + setting.path)}
        {#if setting === firstAccess}
          <div class="recovery">
            <strong>Keep a way back in</strong>
            <p id="config-access">Make sure you can use your provider’s console without SSH. Keep the root session open until you’ve tested a new login from a second terminal.</p>
            <div id="config-undo">
              <p>To undo the SSH change, check that this run created the file and that nobody has changed it since. Then run this as root. It changes the server.</p>
              <code>{undo}</code>
            </div>
          </div>
        {/if}
        <label class="setting">
          <span id={hint + '-label'}>{setting.label}</span>
          <input type="checkbox" role="switch" bind:checked={on[setting.path]}
            aria-labelledby={hint + '-label'}
            aria-describedby={descriptions(setting.path, hint)} />
          <span class="hint" id={hint}>
            {#if on[setting.path]}
              {setting.on} {setting.note}
            {:else}
              {setting.off}
              {#if setting.path === 'baseline.tailscale'}Turn it on to install the package. You join your network yourself.{/if}
            {/if}
          </span>
        </label>
        {#if setting.path === 'docker.rootless' && !on[setting.path]}
          <p class="linger" id="config-linger">Without lingering, Rex shells can end at the last logout.
            {#if !problem}To enable it on the server, run <code>loginctl enable-linger {developer}</code> as root.{/if}
          </p>
        {/if}
      {/each}
      <p class="history">Turning a switch off leaves earlier changes in place.</p>
    </form>
    <div class="document">
      <ConfigFile {starter} {toml} />
      <a href="#config-developer">Back to settings</a>
      {@render children()}
    </div>
  </div>
  <ConfigPlan bind:expanded developer={problem ? '' : developer} {rows} {planSummary} create={on['machine.create_developer']} />
</div>

<style>
  .interactive { font: 450 1rem/1.5 var(--interface); }
  p { margin: 0; }
  button, a { min-height: 2.75rem; font-size: 0.9375rem; font-weight: 600; }
  button:hover { color: var(--starbay-accent); }
  .presets, .description, .name {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 0.25rem 1rem;
  }
  .privacy { margin-bottom: 0.75rem; color: var(--starbay-secondary); font-size: 0.9375rem; }
  .presets { border-bottom: var(--line); }
  .presets [role=group] { display: flex; gap: 1.75rem; }
  .presets button { padding: 0; }
  .presets [aria-pressed] { margin-bottom: -1px; border-bottom: 2px solid transparent; }
  .presets [aria-pressed=true] { color: var(--starbay-accent); border-bottom-color: currentColor; }
  .reset, .description, .history { color: var(--starbay-secondary); font-size: 0.9375rem; }
  .description { margin: 0.125rem 0 1rem; }
  .history { margin-top: 1rem; }
  .description a { flex: none; gap: 0.25rem; }
  a { display: inline-flex; align-items: center; }
  .actions a, .document > a { display: none; }
  .columns { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.05fr); gap: clamp(2rem, 5cqi, 3.5rem); }
  form, .document { min-width: 0; }
  label, strong { font-weight: 650; color: var(--starbay-heading); }
  .name { padding-bottom: 0.75rem; }
  input[type=text] {
    width: 52%;
    min-width: 0;
    min-height: 2.75rem;
    padding: 0.5rem 0.75rem;
    border: 1px solid var(--starbay-secondary);
    border-radius: var(--corner-small);
    background: var(--starbay-background);
    font: 450 1rem/1.5 var(--code);
  }
  input[aria-invalid=true] { border-color: var(--starbay-red); }
  #config-error:not(:empty) { margin: 0 0 0.75rem; color: var(--starbay-red); font-size: 0.9375rem; }
  .setting {
    display: grid;
    grid-template-columns: 1fr 2.75rem;
    column-gap: 0.75rem;
    align-items: center;
    padding-block: 0.75rem;
    border-top: var(--line);
    cursor: pointer;
  }
  .setting:hover > span:first-child { color: var(--starbay-accent); }
  .hint, .recovery, .linger { font: 450 0.9375rem/1.45 var(--interface); color: var(--starbay-secondary); }
  .hint { margin-top: 0.2rem; }
  .setting input {
    grid-column: 2;
    grid-row: 1 / 3;
    display: grid;
    place-items: center;
    width: 2.75rem;
    height: 2.75rem;
    margin: 0;
    appearance: none;
    cursor: pointer;
  }
  .setting input::before, .setting input::after { content: ''; grid-area: 1 / 1; }
  .setting input::before {
    width: 2.5rem;
    height: 1.5rem;
    border-radius: 1rem;
    border: 1px solid var(--starbay-secondary);
  }
  .setting input::after {
    width: 1rem;
    height: 1rem;
    border-radius: 50%;
    background: var(--starbay-secondary);
    transform: translateX(-0.5rem);
  }
  .setting input:checked::before { background: var(--starbay-accent); border-color: var(--starbay-accent); }
  .setting input:checked::after { background: var(--starbay-background); transform: translateX(0.5rem); }
  @media (forced-colors: active) {
    .setting input { appearance: auto; }
    .setting input::before, .setting input::after { content: none; }
  }
  @media (prefers-reduced-motion: no-preference) {
    .setting input::after { transition: transform 120ms; }
  }
  .recovery, .linger {
    border-left: 2px solid var(--starbay-accent);
    padding-left: 1rem;
    margin-block: 1rem 1.5rem;
    color: var(--starbay-text);
  }
  .recovery strong { font-size: 1rem; }
  .recovery p { margin-block: 0.35rem 0.5rem; }
  .recovery code { display: block; padding: 0; background: none; font-size: var(--text-detail); }
  .linger { margin-block: 0 1rem; }
  @container (width < 46rem) {
    .columns { grid-template-columns: minmax(0, 1fr); gap: 1.25rem; }
    .description { flex-wrap: wrap; margin-bottom: 0.75rem; }
    .actions a, .document > a { display: inline-flex; }
    .presets { flex-wrap: wrap; border: none; }
    .actions { display: flex; width: 100%; align-items: center; justify-content: space-between; }
    .presets [role=group] { gap: 1rem; }
    .presets [aria-pressed] { font-size: var(--text-label); }
  }
  @container (width < 40rem) {
    .presets [role=group] { display: grid; width: 100%; grid-template-columns: repeat(2, 1fr); gap: 0.5rem; }
    .presets [aria-pressed] { padding-inline: 0.25rem; border: var(--line); border-radius: var(--corner-small); }
    .presets [aria-pressed=true] { border-color: currentColor; border-bottom-width: 3px; background: var(--tint); }
    .description { margin-top: 0; gap: 0; }
  }
  @container (width < 20rem) {
    .name { flex-wrap: wrap; }
    input[type=text] { width: 100%; }
    .presets [aria-pressed] { padding-block: 0.25rem; line-height: 1.35; }
  }
</style>
