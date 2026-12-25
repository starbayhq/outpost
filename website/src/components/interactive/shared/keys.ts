export function stepKey(event: KeyboardEvent, current: number, count: number, select: (index: number) => void) {
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  const steps: Record<string, number> = { ArrowLeft: current - 1, ArrowRight: current + 1, Home: 0, End: count - 1 };
  if (!Object.hasOwn(steps, event.key) || !count) return;
  event.preventDefault();
  event.stopPropagation();
  select(Math.max(0, Math.min(count - 1, steps[event.key])));
}
