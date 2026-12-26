import { readdirSync, readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { openDist, origin } from '../scripts/lib/browser.mjs';

const read = name => readFileSync(new URL('../src/data/outpost/transcripts/' + name, import.meta.url), 'utf8').trimEnd();
const runs = JSON.parse(read('index.json'));
const question = read('apply-declined.txt').split('\n').at(-1);
const output = name => [read(name + '.txt'), runs[name].stderr?.trimEnd()].filter(Boolean).join('\n');

test.beforeEach(async ({ context }) => openDist(context));

async function openPlan(page) {
  await page.goto(origin + '/#plan');
  const root = page.locator('#plan');
  await root.scrollIntoViewIfNeeded();
  await expect(root.locator('astro-island')).not.toHaveAttribute('ssr');
  return root;
}

async function checkOutput(root, expected) {
  const summary = root.locator('summary:visible');
  await expect(summary).toContainText('shortened');
  await summary.press('Enter');
  const full = root.getByRole('region', { name: / output$/ });
  await expect(full).toBeVisible();
  expect(await full.textContent()).toBe(expected);
  expect(await full.evaluate(pre => pre.scrollWidth <= pre.clientWidth + 1)).toBe(true);
  await summary.press('Enter');
}

test('a tap that comes before the code still counts, once', async ({ context, page }) => {
  let arrive;
  const code = new Promise(resolve => { arrive = resolve; });
  await context.route('**/_astro/Build.*.js', async route => { await code; await route.fallback(); });
  await page.goto(origin + '/#plan');
  const title = page.locator('#plan .step.current h3');
  const button = page.getByRole('button', { name: 'Show the plan' });
  await button.click();
  await button.click();
  await expect(title).toHaveText('Inspect');
  arrive();
  await expect(title).toHaveText('Plan');
});

test('the demo is ready before it scrolls into view', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(origin);
  const island = page.locator('#plan astro-island');
  await expect(island).toHaveAttribute('ssr');
  await page.locator('#plan .walk').evaluate(walk => scrollBy({
    top: walk.getBoundingClientRect().top - innerHeight - 800, behavior: 'instant'
  }));
  await expect(island).not.toHaveAttribute('ssr');
  await expect(page.locator('#plan .walk')).not.toBeInViewport();
});

test('inspection, plan, approval, apply, verification and a second plan use the recorded output', async ({ page }) => {
  const root = await openPlan(page);
  const advance = name => root.getByRole('button', { name, exact: true }).press('Enter');
  const visible = part => root.locator(`[data-part="${part}"]:visible`);
  await expect(visible('solid')).toHaveCount(0);
  await expect(visible('outline')).toHaveCount(0);
  const excerpt = root.locator('.excerpt:visible');
  await expect(excerpt).toContainText(output('doctor').split('\n').at(-1));
  await expect(excerpt).toContainText('No active swap');
  await checkOutput(root, output('doctor'));
  await advance('Show the plan');
  await expect(visible('outline')).toHaveCount(5);
  await expect(visible('solid')).toHaveCount(0);
  await checkOutput(root, output('plan'));
  await advance('Review before applying');
  await expect(root.getByRole('group', { name: question })).toBeVisible();
  await checkOutput(root, read('apply-declined.txt'));
  await advance('Yes y');
  await expect(visible('solid')).toHaveCount(5);
  await expect(visible('lights')).toHaveCount(0);
  expect(await root.locator('svg').evaluate(el => el.getAnimations({ subtree: true }).length)).toBe(0);
  await expect(root.getByRole('status')).toContainText('new SSH login');
  await checkOutput(root, output('apply'));
  await advance('Verify');
  await expect(visible('lights')).toHaveCount(5);
  await expect(excerpt).toContainText('2 unknown');
  await expect(excerpt).toContainText(output('doctor-after').split('\n').at(-1));
  expect(output('doctor-after')).toMatch(/pass\s+Swap/);
  await checkOutput(root, output('doctor-after'));
  await advance('Run it again');
  await expect(root.locator('.excerpt:visible')).toContainText('Nothing to change.');
  await checkOutput(root, output('clean-plan'));
  await advance('Start over');
  await expect(visible('outline')).toHaveCount(0);
  await expect(visible('lights')).toHaveCount(0);
  await expect(root.getByRole('button', { name: 'Show the plan' })).toBeFocused();
});

test('the six preview rows lead to the full SSH and firewall decision', async ({ page }) => {
  const root = await openPlan(page);
  const excerpt = root.locator('.step.current .excerpt');
  const rows = excerpt.locator('.line:has(.name)');
  await expect(excerpt.locator('[data-tone-of="good"]').first()).toHaveText('pass');
  await expect(excerpt.locator('[data-tone-of="warn"]')).toHaveText(['warn', 'warn']);
  await root.getByRole('button', { name: 'Show the plan' }).click();
  const ids = ['account/user-account:dev', 'workbench/tool:rex', 'workbench/tool:codex',
    'baseline/ssh', 'baseline/firewall', 'docker/linger:dev'];
  await expect(rows.locator('.name')).toHaveText(ids);
  await expect(rows.locator('[data-tone-of="todo"]')).toHaveCount(ids.length);
  const plan = read('plan.txt').split('\n');
  for (const [index, id] of ids.entries()) {
    const original = plan.find(line => line.includes(`  ${id}  `));
    const shown = await rows.nth(index).textContent();
    expect(shown.replace(/ …$/, '')).toBe(original.match(/^.*?\.(?= |$)/)[0]);
  }
  await expect(excerpt.locator('[data-tone-of="sum"]')).toHaveText(plan.at(-1));
  await root.getByRole('button', { name: 'Review before applying' }).click();
  await expect(rows.locator('.name')).toHaveText(['baseline/ssh', 'baseline/firewall']);
  for (const id of ['baseline/ssh', 'baseline/firewall']) {
    expect(await excerpt.textContent()).toContain(plan.find(line => line.includes(`  ${id}  `)));
  }
});

test('long output and both answers keep the action in place on wide screens', async ({ page }) => {
  for (const [width, height] of [[1440, 900], [820, 1180]]) {
    await page.setViewportSize({ width, height });
    const root = await openPlan(page);
    await page.evaluate(() => document.fonts.ready);
    const point = () => root.locator('.controls .button').last().evaluate(el => {
      const { right, bottom } = el.getBoundingClientRect();
      return [Math.round(right), Math.round(bottom)];
    });
    const start = await point();
    for (const name of ['Show the plan', 'Review before applying', 'No N', 'Review again', 'Yes y', 'Verify', 'Run it again', 'Start over']) {
      await root.getByRole('button', { name, exact: true }).click();
      expect(await point(), `${name} at ${width}px`).toEqual(start);
    }
  }
});

test('all drawings are well-formed SVG, including the suspended upper deck', async ({ page }) => {
  const art = new URL('../src/assets/art/', import.meta.url);
  for (const file of readdirSync(art, { recursive: true }).filter(file => file.endsWith('.svg'))) {
    const problem = await page.evaluate(xml => {
      const doc = new DOMParser().parseFromString(xml, 'image/svg+xml');
      return doc.querySelector('parsererror')?.textContent ?? doc.documentElement.localName;
    }, readFileSync(new URL(file, art), 'utf8'));
    expect(problem, file).toBe('svg');
  }
});

test('the answer keys work only at the question, which defaults to no', async ({ page }) => {
  const root = await openPlan(page);
  const button = name => root.getByRole('button', { name, exact: true });
  await button('Show the plan').click();
  await button('Review before applying').click();
  await expect(button('No N')).toBeFocused();
  await button('Back').press('y');
  await expect(button('No N')).toBeVisible();
  await button('Yes y').press('n');
  await expect(root.getByRole('status')).toContainText('none of the planned changes');
  await expect(root.locator('.excerpt:visible')).toContainText(runs['apply-declined'].stderr.trim());
  await expect(root.locator('[data-part="solid"]:visible')).toHaveCount(0);
  await checkOutput(root, output('apply-declined'));
  await button('Review again').press('Enter');
  await page.keyboard.press('Enter');
  await expect(button('Review again')).toBeFocused();
  await page.keyboard.press('Enter');
  await page.keyboard.press('y');
  await expect(button('Verify')).toBeFocused();
  await button('Back').click();
  await button('No N').click();
  await button('Back').click();
  await expect(button('Review before applying')).toBeVisible();
});

test('the five components show exactly the starter rows on a phone', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const root = await openPlan(page);
  await root.getByRole('button', { name: 'Show the plan' }).click();
  const resources = JSON.parse(read('plan-json.txt')).resources;
  const dialog = root.getByRole('dialog');
  for (const name of ['account', 'core', 'workbench', 'baseline', 'docker']) {
    const rows = resources.filter(row => row.component === name);
    const count = rows.filter(row => row.state === 'pending').length;
    const module = root.getByRole('button', { name: new RegExp(`^${name}, .+, ${count} changes?$`) });
    await module.press('Enter');
    await expect(dialog).toHaveAccessibleName(name);
    await expect(dialog.locator('.row')).toHaveCount(rows.length);
    for (const [index, row] of rows.entries()) {
      const result = dialog.locator('.row').nth(index);
      await expect(result).toContainText(row.id);
      expect(await result.locator('pre').textContent()).toBe(row.message);
    }
    expect(await dialog.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
    await page.keyboard.press('Escape');
    await expect(module).toBeFocused();
  }
  const picture = root.locator('svg');
  const box = await picture.boundingBox();
  await picture.click({ position: { x: box.width / 2, y: box.height * 0.6 }, force: true });
  await expect(dialog).toHaveAccessibleName('account');
  await dialog.getByRole('button', { name: 'Close' }).click();
  await root.getByRole('button', { name: 'Review before applying' }).click();
  await page.keyboard.press('y');
  await root.getByRole('button', { name: 'Verify' }).click();
  await expect(picture).toBeInViewport({ ratio: 1 });
  await expect(root.getByRole('button', { name: 'Run it again' })).toBeInViewport({ ratio: 1 });
  await root.getByRole('button', { name: 'Run it again' }).click();
  await root.getByRole('button', { name: 'Start over' }).click();
  await page.setViewportSize({ width: 320, height: 700 });
  await root.getByRole('button', { name: 'Show the plan' }).click();
  expect(await root.locator('[aria-haspopup="dialog"]').evaluateAll(buttons =>
    buttons.every(button => button.scrollWidth <= button.clientWidth)
  )).toBe(true);
  await checkOutput(root, output('plan'));
  expect(await root.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
});

test('only approval builds the five modules in order, once', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'no-preference' });
  const root = await openPlan(page);
  const drawing = root.locator('svg');
  await root.getByRole('button', { name: 'Show the plan' }).click();
  await root.getByRole('button', { name: 'Review before applying' }).click();
  expect(await drawing.evaluate(el => el.getAnimations({ subtree: true }).length)).toBe(0);
  await page.keyboard.press('y');
  const order = await drawing.evaluate(el => el.getAnimations({ subtree: true }).map(animation => {
    const { delay, iterations } = animation.effect.getTiming();
    const name = animation.effect.target.parentElement.parentElement.dataset.part;
    animation.finish();
    return { name, delay, iterations };
  }).sort((a, b) => a.delay - b.delay));
  expect(order.map(item => item.name)).toEqual(['account', 'core', 'workbench', 'baseline', 'docker']);
  expect(order.every((item, i) => item.iterations === 1 && (!i || item.delay > order[i - 1].delay))).toBe(true);
  await root.getByRole('button', { name: 'Verify' }).click();
  await root.getByRole('button', { name: 'Back' }).click();
  expect(await drawing.evaluate(el => el.getAnimations({ subtree: true }).length)).toBe(0);
});

test.describe('without JavaScript', () => {
  test.use({ javaScriptEnabled: false, viewport: { width: 390, height: 844 } });
  test('the built base and all steps are readable, including both answers', async ({ page }) => {
    await page.goto(origin + '/#plan');
    const root = page.locator('#plan');
    await expect(root.locator('[data-part="lights"]:visible')).toHaveCount(5);
    await expect(root.getByRole('button')).toHaveCount(0);
    const records = root.locator('details');
    const expected = ['doctor', 'plan', 'apply-declined', 'apply-declined', 'apply', 'doctor-after', 'clean-plan'];
    await expect(records).toHaveCount(expected.length);
    for (const [index, name] of expected.entries()) {
      const record = records.nth(index);
      await record.locator('summary').press('Enter');
      await expect(record.locator('pre')).toBeVisible();
      expect(await record.locator('pre').textContent()).toBe(index === 2 ? read('apply-declined.txt') : output(name));
    }
    expect(await root.evaluate(el => el.scrollWidth <= el.clientWidth)).toBe(true);
  });
});
