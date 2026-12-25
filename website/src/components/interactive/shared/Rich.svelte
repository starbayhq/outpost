<script lang="ts">
  import { rich } from '../../../lib/rich';
  let { text }: { text?: string } = $props();
</script>

<span>{@html rich(text)}</span>

<style>
  span :global(code) { font-family: var(--code); font-size: 0.84em; }
</style>
