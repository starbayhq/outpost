<script lang="ts">
  import Button from './Button.svelte';
  import Icon from './Icon.svelte';

  let { current, count, select }: { current: number; count: number; select: (index: number) => void } = $props();

  function move(index: number) {
    if (index >= 0 && index < count) select(index);
  }
</script>

<nav aria-label="Figure steps">
  <Button onclick={() => move(current - 1)} aria-disabled={current <= 0}><Icon name="left" /> Previous</Button>
  <span>{count ? current + 1 : 0} of {count}</span>
  <Button onclick={() => move(current + 1)} aria-disabled={current >= count - 1}>Next <Icon name="right" /></Button>
</nav>

<style>
  nav { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 0.5rem; margin-block-start: 1rem; }
  span { color: var(--starbay-secondary); font: 550 var(--text-detail)/1.3 var(--interface); font-variant-numeric: tabular-nums; }
</style>
