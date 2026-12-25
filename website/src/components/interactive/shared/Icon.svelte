<script lang="ts">
  const shapes = {
    machine: 'M2 3h20v13H2z M8 21h8m-4-5v5',
    process: 'M3 4h18v16H3z M7 9l3 3-3 3m6 0h4',
    folder: 'M2 6h8l2 3h10v11H2z',
    file: 'M5 2h9l5 5v15H5z M14 2v6h5M8 12h8m-8 4h8',
    service: 'M3 4h18v6H3z M3 14h18v6H3z M7 7h2m-2 10h2',
    network: 'M12 2a10 10 0 1 0 0 20 10 10 0 0 0 0-20z M2 12h20M12 2c5 5 5 15 0 20-5-5-5-15 0-20',
    container: 'M12 2l10 5v10l-10 5-10-5V7z M2 7l10 5 10-5m-10 5v10',
    person: 'M12 3a4 4 0 1 0 0 8 4 4 0 0 0 0-8z M4 21a8 8 0 0 1 16 0',
    left: 'm15 5-7 7 7 7',
    right: 'm9 5 7 7-7 7',
    down: 'm5 9 7 7 7-7',
    yes: 'm4 12 5 5L20 6',
    no: 'm6 6 12 12M18 6 6 18',
    partial: 'M5 12h14',
    warn: 'M12 3 2 21h20z M12 9v5m0 3v1',
    play: 'm8 4 13 8-13 8z',
    pause: 'M9 5v14m6-14v14',
    restart: 'M4 11a8 8 0 1 1 2 7M4 4v7h7',
  };
  let { name }: { name: keyof typeof shapes } = $props();
</script>

<svg viewBox="0 0 24 24" aria-hidden="true" fill="none" stroke="currentColor"
  stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d={shapes[name]} /></svg>

<style>
  svg { inline-size: 1rem; block-size: 1rem; flex: none; }
</style>
