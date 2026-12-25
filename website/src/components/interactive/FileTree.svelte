<script lang="ts">
  import type { FileTreeProps, TreeNode } from './types';
  import Frame from './shared/Frame.svelte';
  import Rich from './shared/Rich.svelte';
  import Icon from './shared/Icon.svelte';

  let { id, title, root }: FileTreeProps = $props();
  const instance = $props.id();
  let folders = $state<Record<string, boolean>>({});
  let bodies = $state<Record<string, boolean>>({});
  const directory = (node: TreeNode) => node.kind === 'dir' || (node.kind === undefined && node.children !== undefined);
</script>

{#snippet name(node: TreeNode)}
  <span class="name-text">
    <span class="dot" data-layer={node.layer} aria-hidden="true"></span>
    <code data-layer={node.layer}>{node.name}</code>
  </span>
{/snippet}

{#snippet list(nodes: TreeNode[], parent: string, interactive: boolean, depth = 0)}
  <ul class={{ branch: parent !== '' }}>
    {#each nodes as node, index}
      {const key = $derived(`${parent}-${index}`)}
      {const hasChildren = $derived(!!node.children?.length)}
      {const canFold = $derived(directory(node) && hasChildren)}
      {const open = $derived(folders[key] ?? node.open ?? false)}
      {const childId = $derived(`${instance}-children${key}`)}
      {const bodyId = $derived(`${instance}-body${key}`)}
      <li>
        <div class={['node', { 'open-branch': hasChildren && (!interactive || !canFold || open) }]}>
          <div class="line" style:--depth={depth}>
            <div class="entry">
              {#if interactive && canFold && !node.body}
                <button type="button" class="folder" aria-expanded={open} aria-controls={childId}
                  onclick={() => folders[key] = !open}>
                  <span class="chevron"><Icon name={open ? 'down' : 'right'} /></span>
                  {@render name(node)}
                </button>
              {:else}
                {#if interactive && canFold}
                  <button type="button" class="chevron" aria-label={`Contents of ${node.name}`} aria-expanded={open} aria-controls={childId}
                    onclick={() => folders[key] = !open}><Icon name={open ? 'down' : 'right'} /></button>
                {/if}
                {#if interactive && node.body}
                  <button type="button" class="name" aria-expanded={!!bodies[key]} aria-controls={bodyId}
                    onclick={() => bodies[key] = !bodies[key]}>{@render name(node)}</button>
                {:else}
                  <span class="name">{@render name(node)}</span>
                {/if}
              {/if}
            </div>
            {#if node.note}<span class="note">{node.note}</span>{/if}
          </div>
          {#if node.body}
            <div class="body" id={interactive ? bodyId : undefined} hidden={interactive && !bodies[key]}>
              <Rich text={node.body} />
            </div>
          {/if}
        </div>
        {#if node.children?.length}
          <div id={interactive ? childId : undefined} hidden={interactive && canFold && !open}>
            {@render list(node.children, key, interactive, depth + 1)}
          </div>
        {/if}
      </li>
    {/each}
  </ul>
{/snippet}

{#snippet reading()}{@render list(root, '', false)}{/snippet}

<Frame {id} {title} {reading}>
  {@render list(root, '', true)}
</Frame>

<style>
  ul {
    --tree-gutter: max(2.25rem, var(--control));
    --tree-axis: calc(var(--tree-gutter) / 2);
    --tree-indent: 1.5rem;
    --tree-guide: calc(var(--tree-axis) - var(--tree-indent));
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .branch { padding-inline-start: var(--tree-indent); }
  .branch > li, .node { position: relative; }
  .branch > li::before, .open-branch::after {
    content: '';
    position: absolute;
    pointer-events: none;
    inset-block: 0;
    inset-inline-start: var(--tree-guide);
    border-inline-start: 1px solid var(--starbay-border);
  }
  .branch > li:last-child::before { block-size: var(--tree-axis); }
  .branch > li::after {
    content: '';
    position: absolute;
    pointer-events: none;
    inset-block-start: var(--tree-axis);
    inset-inline-start: var(--tree-guide);
    inline-size: calc(var(--tree-indent) - 0.5rem);
    border-block-start: 1px solid var(--starbay-border);
  }
  .open-branch::after {
    inset-block-start: calc(var(--tree-axis) + 0.75rem);
    inset-inline-start: var(--tree-axis);
  }
  .line {
    display: grid;
    --indent: calc(var(--depth) * var(--tree-indent));
    grid-template-columns: max(4rem, calc(42cqi - var(--indent))) minmax(0, 1fr);
    align-items: start;
    gap: 0.75rem;
    border-block-end: 1px solid var(--starbay-border);
  }
  .entry, .folder {
    display: grid;
    grid-template-columns: var(--tree-gutter) minmax(0, 1fr);
    min-inline-size: 0;
  }
  .folder { grid-column: 1 / -1; }
  .name, .name-text { grid-column: 2; min-inline-size: 0; }
  .name-text {
    display: flex;
    align-items: center;
    gap: 0.5rem;
    min-block-size: var(--tree-gutter);
    padding: 0.25rem;
    text-align: start;
    font: 550 var(--text-label)/1.4 var(--code);
  }
  button {
    border: 0;
    border-radius: var(--corner-small);
    padding: 0;
    color: var(--starbay-text);
    background: transparent;
    cursor: pointer;
  }
  button:hover, button[aria-expanded='true'].name { background: var(--tint); }
  .chevron { grid-column: 1; align-self: start; min-block-size: var(--tree-gutter); display: grid; place-items: center; }
  .dot { inline-size: 0.5rem; block-size: 0.5rem; border-radius: 50%; flex: none; }
  .dot[data-layer] { background: var(--layer); }
  .entry code[data-layer] { color: var(--layer); }
  .entry code { padding: 0; background: transparent; font-size: inherit; }
  .note { align-self: center; color: var(--starbay-secondary); font: 450 var(--text-label)/1.4 var(--interface); }
  .body { margin-inline-start: var(--tree-gutter); padding: 0.5rem 0.75rem; background: var(--starbay-background); border-inline-start: 2px solid var(--starbay-accent); }
  @container (width < 32rem) {
    .line { grid-template-columns: minmax(0, 1fr); gap: 0; }
    .note { padding: 0 0.5rem 0.5rem calc(var(--tree-gutter) + 0.25rem + 2 * 0.5rem); }
  }
</style>
