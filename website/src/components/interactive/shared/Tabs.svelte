<script lang="ts">
  import Button from './Button.svelte';

  let { tabs, selected, base, label, select }: {
    tabs: { id: string; label: string }[];
    selected: number;
    base: string;
    label: string;
    select: (index: number) => void;
  } = $props();

  function navigate(event: KeyboardEvent) {
    const offsets: Record<string, number> = { ArrowRight: 1, ArrowLeft: -1 };
    let next = selected;
    if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = tabs.length - 1;
    else if (event.key in offsets) next = (next + offsets[event.key] + tabs.length) % tabs.length;
    else return;
    event.preventDefault();
    event.stopPropagation();
    select(next);
    document.getElementById(`${base}-tab-${next}`)?.focus();
  }
</script>

<div role="tablist" aria-label={label}>
  {#each tabs as tab, index (tab.id)}
    <Button id={`${base}-tab-${index}`} role="tab" aria-controls={`${base}-panel`}
      aria-selected={index === selected} tabindex={index === selected ? 0 : -1}
      onclick={() => select(index)} onkeydown={navigate}>{tab.label}</Button>
  {/each}
</div>

<style>
  div { display: flex; flex-wrap: wrap; gap: 0.5rem; margin-block-end: 1rem; }
</style>
