<script lang="ts">
  import { rich } from '../../../lib/rich';
  import { markOptions } from '../../../lib/options';
  let { text }: { text?: string } = $props();
</script>

<span>{@html markOptions(rich(text))}</span>

<style>
  span :global(code) { font-family: var(--code); font-size: 0.84em; }
</style>
