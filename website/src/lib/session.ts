/** A simulated run shared by the session demonstration and the end of the page. */
export const project = '~/projects/pantry';
export const command = 'npm test';

export const files = (
  'shelves labels barcodes units expiry-dates shopping-list recipes search import export reminders sharing '
  + 'categories photos settings login stock history undo print offline currency suppliers receipts batch-edit '
  + 'freezer leftovers budget calendar nutrition allergens favorites tags filters sorting archive restore api '
  + 'webhooks rate-limits permissions invitations time-zones translations accessibility migrations cache smoke'
).split(' ').map(name => `test/${name}.test.ts`);

export const pace = 1200;
let started: number | undefined;

export function startRun() {
  started = Date.now();
}

export function resetRun() {
  started = undefined;
}

/** Count from the reader’s click, even if the browser suspended the timer in a hidden tab. */
export function finished(now = Date.now()) {
  if (started === undefined) return 0;
  return Math.max(0, Math.min(files.length, Math.floor((now - started) / pace)));
}

/** "9 seconds", "2 minutes": how long something lasted. */
export function span(milliseconds: number) {
  const seconds = Math.max(1, Math.round(milliseconds / 1000));
  const [count, unit] = seconds < 90 ? [seconds, 'second'] : [Math.round(seconds / 60), 'minute'];
  return `${count} ${unit}${count === 1 ? '' : 's'}`;
}
