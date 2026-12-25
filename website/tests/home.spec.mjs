import { test, expect } from '@playwright/test';
import { openDist, origin } from '../scripts/lib/browser.mjs';
import { outpost, parts, partPath, pagePath } from '../src/data/handbook.ts';
import { prompts, places } from '../src/data/prompts.ts';
import { starbay } from '../src/data/site.ts';
import { files, pace, project } from '../src/lib/session.ts';

test.beforeEach(async ({ context }) => openDist(context));

async function demo(page) {
  await page.goto(origin + '/#session');
  const session = page.locator('#session');
  await expect(session.locator('astro-island')).not.toHaveAttribute('ssr');
  return session;
}

test('Rex keeps the same shell and test output while neither computer is connected', async ({ page }) => {
  await page.clock.install({ time: 0 });
  await page.clock.pauseAt(10_000);
  const session = await demo(page);
  const next = session.getByRole('button');
  const status = session.getByRole('status');
  const left = session.locator('.first .screen');
  const right = session.locator('.other .screen');
  const server = session.locator('.server');
  const counter = server.locator('.count');
  await expect(session.getByRole('radio', { name: 'With Rex' })).toBeChecked();
  await page.clock.fastForward(90_000);
  await expect(counter).toHaveCount(0);
  await expect(next).toHaveAccessibleName('Open session “work”');
  await next.click();
  await expect(server).toContainText('process 4127');
  await expect(server).toContainText(project);
  await expect(left).toHaveText('dev@server:~/projects/pantry$');
  await expect(right).toBeEmpty();
  await expect(next).toHaveAccessibleName('Run npm test');
  await next.click();
  await expect(counter).toHaveText('0 of 48 files passed');
  await page.clock.fastForward(6 * pace);
  await expect(left).toContainText('npm test');
  await expect(left.locator('.pass')).toHaveText(files.slice(4, 6).map(file => 'PASS ' + file));
  await expect(left.locator('.total')).toHaveText('6 of 48 files passed');
  await next.click();
  await expect(left).toBeEmpty();
  await expect(right).toBeEmpty();
  await expect(status).toContainText('Nobody is connected');
  const message = await status.textContent();
  await page.clock.fastForward(4 * pace);
  await expect(counter).toHaveText('10 of 48 files passed');
  await expect(status).toHaveText(message);
  await expect(next).toHaveAccessibleName('Open another computer');
  await next.click();
  await expect(next).toHaveAccessibleName('Return to “work”');
  await next.click();
  await expect(server).toContainText('process 4127');
  await expect(server).toContainText(project);
  await expect(status).toContainText('4 more files passed');
  await expect(left).toBeEmpty();
  await expect(right.locator('.prompt')).toHaveText('dev@server:~/projects/pantry$');
  await expect(right).toContainText('npm test');
  await expect(right.locator(':scope > .pass')).toHaveText(files.slice(4, 6).map(file => 'PASS ' + file));
  await expect(right.locator('.divider')).toHaveText('While you were away');
  await expect(right.locator('.away .pass')).toHaveText(files.slice(8, 10).map(file => 'PASS ' + file));
  await expect(right.locator('.total')).toHaveText('10 of 48 files passed');
  await page.clock.fastForward(90_000);
  await expect(counter).toHaveText('48 of 48 files passed');
  await expect(right.locator('.away .pass').last()).toHaveText('PASS ' + files[9]);
  await expect(next).toHaveAccessibleName('Start over');
  await next.click();
  await expect(counter).toHaveCount(0);
  await expect(next).toHaveAccessibleName('Open session “work”');
});

test('returning before the first result keeps the output live without a gap', async ({ page }) => {
  await page.clock.install({ time: 0 });
  await page.clock.pauseAt(10_000);
  const session = await demo(page);
  const next = session.getByRole('button');
  for (let step = 0; step < 5; step++) await next.click();
  const right = session.locator('.other .screen');
  await expect(session.getByRole('status')).toContainText('before the next file finished');
  await page.clock.fastForward(3 * pace);
  await expect(right.locator('.away')).toHaveCount(0);
  await expect(right.locator('.pass')).toHaveText(files.slice(1, 3).map(file => 'PASS ' + file));
  await expect(right.locator('.total')).toHaveText('3 of 48 files passed');
});

test('keyboard only, plain SSH loses the foreground job and opens a fresh shell', async ({ page }) => {
  const session = await demo(page);
  const next = session.getByRole('button');
  const server = session.locator('.server');
  await session.getByRole('radio', { name: 'With Rex' }).press('ArrowRight');
  await expect(session.getByRole('radio', { name: 'Plain SSH' })).toBeChecked();
  await page.keyboard.press('Tab');
  for (const label of ['Log in over SSH', 'Run npm test', 'Close the laptop']) {
    await expect(next).toBeFocused();
    await expect(next).toHaveAccessibleName(label);
    await page.keyboard.press('Space');
  }
  await expect(session.locator('.first .screen')).toBeEmpty();
  await expect(server).toContainText('Process 4127 ended');
  await expect(server).toContainText('Test run stopped');
  await page.keyboard.press('Enter');
  await expect(next).toHaveAccessibleName('Log in again');
  await page.keyboard.press('Enter');
  await expect(server).toContainText('process 5832');
  await expect(session.locator('.other .screen')).toHaveText('dev@server:~$');
  await expect(session.locator('.away, .pass, .count')).toHaveCount(0);
  await expect(server).not.toContainText(project);
  await expect(session.getByRole('status')).toContainText('home folder');
  await page.keyboard.press('Shift+Tab');
  await page.keyboard.press('ArrowLeft');
  await expect(next).toHaveAccessibleName('Open session “work”');
});

test('changing modes clears the run and a second run can finish while away', async ({ page }) => {
  await page.clock.install({ time: 0 });
  await page.clock.pauseAt(10_000);
  const session = await demo(page);
  const next = session.getByRole('button');
  await session.getByRole('radio', { name: 'Plain SSH' }).click();
  await next.click();
  await next.click();
  await page.clock.fastForward(3 * pace);
  await session.getByRole('radio', { name: 'With Rex' }).click();
  await expect(session.locator('.count')).toHaveCount(0);
  await page.keyboard.press('Tab');
  await expect(next).toBeFocused();
  for (const name of ['Open session “work”', 'Run npm test', 'Close the laptop']) {
    await expect(next).toHaveAccessibleName(name);
    await page.keyboard.press('Enter');
  }
  await page.clock.fastForward(80_000);
  await expect(next).toHaveAccessibleName('Open another computer');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await expect(session.getByRole('status')).toContainText('48 more files passed');
  await expect(session.locator('.other .away')).toContainText(files.at(-1));
});

for (const [width, height] of [[1440, 900], [820, 1180], [390, 844], [320, 720]]) {
  test(`both session modes keep the action in place at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height });
    await page.clock.install({ time: 0 });
    await page.clock.pauseAt(10_000);
    const session = await demo(page);
    await page.evaluate(() => document.fonts.ready);
    const next = session.getByRole('button');
    const position = () => next.evaluate(el => el.getBoundingClientRect().top + window.scrollY);
    const initial = await position();
    const steps = ['Open', 'Run', 'Leave', 'Come back', 'Pick up'];
    for (const mode of ['With Rex', 'Plain SSH']) {
      await session.getByRole('radio', { name: mode }).check();
      for (const step of steps) {
        await next.click();
        // Include long filenames on both sides of the disconnect.
        if (step === 'Run') await page.clock.fastForward(6 * pace);
        if (step === 'Leave') await page.clock.fastForward(39 * pace);
        await expect(session.locator('[aria-current="step"]')).toHaveText(step);
        expect(await position()).toBeCloseTo(initial, 0);
        expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(width);
        if (width < 800) {
          const current = session.locator('.device:visible');
          await expect(current).toHaveCount(1);
          await expect(current).toContainText(['Come back', 'Pick up'].includes(step) ? 'Other computer' : 'Your laptop');
          expect((await current.boundingBox()).y).toBeLessThan((await session.locator('.server').boundingBox()).y);
        }
      }
    }
  });
}

async function copy(page, id, text) {
  const button = page.locator(`[data-copy="${id}"]`);
  await button.click();
  await expect(button).toHaveText('Copied');
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(text);
}

test('the hero leads to both local setup paths and every handbook part', async ({ page, context }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin });
  await page.goto(origin);
  await page.locator('.hero').getByRole('link', { name: 'Set up a server' }).click();
  await expect(page).toHaveURL(origin + '/#start');
  const start = page.locator('#start');
  await expect(start.locator('h2')).toBeInViewport();
  await expect(start.getByRole('heading', { name: 'In a terminal' })).toBeInViewport();
  const [setup] = prompts;
  await copy(page, 'prompt-new-server', setup.text);
  await copy(page, 'get-source', [
    `git clone ${outpost.repo}.git starbay-outpost`, 'cd starbay-outpost', `git switch --detach ${outpost.commit}`
  ].join(' &&\n'));
  const [build, preview, test] = setup.terminal.commands;
  await copy(page, 'try-outpost', [build, './starbay-outpost version', preview, test].join(' &&\n'));
  for (const slug of [setup.chapter, 'try-it-locally']) {
    await expect(start.locator(`a[href="${pagePath(slug)}"]`)).toBeVisible();
  }
  for (const part of parts) {
    const link = start.getByRole('link', { name: part.title, exact: true });
    await expect(link).toHaveAttribute('href', partPath(part));
    await expect(link.locator('svg')).toBeVisible();
  }
  await start.getByRole('link', { name: parts[0].title, exact: true }).click();
  await expect(page.locator('#' + parts[0].id)).toBeInViewport();
});

test('every task copies the shared prompt and the matching terminal commands', async ({ context, page }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write'], { origin });
  await page.goto(origin + '/#ask');
  const ask = page.locator('#ask');
  for (const { id, task, terminal, stops, chapter, text } of prompts.slice(1)) {
    await ask.locator('label').filter({ hasText: task }).click();
    const current = ask.getByRole('article');
    await expect(current).toHaveCount(1);
    await expect(current).toContainText(stops);
    await expect(current).toContainText(places[terminal.where]);
    await expect(current.getByRole('link')).toHaveAttribute('href', pagePath(chapter));
    await copy(page, 'prompt-' + id, text);
    await copy(page, 'command-' + id, terminal.commands.join('\n'));
  }
});

test('the Go example points to its exact lines in the documented revision', async ({ page }) => {
  await page.goto(origin + '/#extend');
  const example = page.locator('#extend');
  const file = 'examples/personal/machines/dev/main.go';
  await expect(example.getByRole('link', { name: file })).toHaveAttribute(
    'href', `${outpost.repo}/blob/${outpost.commit}/${file}#L1-L10`
  );
  await expect(example.locator('figcaption + .expressive-code')).toContainText('outpost.Main(workspace.Component)');
  await expect(example.locator('.label + pre')).toContainText('pending  workspace/dev-dir:projects/scratch');
});

test('Starbay and its other projects link to their own sites', async ({ page }) => {
  await page.goto(origin);
  for (const { name, url, what } of [starbay, ...starbay.projects]) {
    const here = name === 'Outpost';
    await expect(page.getByRole('link', { name: `${name} ${here ? 'You are here' : what}`, exact: true })).toHaveAttribute('href', here ? '/' : url);
  }
});

async function readingVersion(page) {
  const session = page.locator('#session');
  await expect(session.getByRole('button')).toHaveCount(0);
  await expect(session.getByRole('listitem')).toHaveCount(5);
  await expect(session.getByRole('list')).toContainText('process 4127');
  await expect(session.getByText(/With plain SSH/)).toBeVisible();
  for (const prompt of prompts) await expect(page.locator('#prompt-' + prompt.id)).toBeVisible();
  await expect(page.locator('#try-outpost')).toContainText('init --print');
  await expect(page.locator('#ask [data-copy]:visible, #start [data-copy]:visible')).toHaveCount(0);
}

test('print includes the whole story and every task, even after hydration', async ({ page }) => {
  await demo(page);
  await page.emulateMedia({ media: 'print' });
  await readingVersion(page);
});

test.describe('without scripting', () => {
  test.use({ javaScriptEnabled: false, viewport: { width: 320, height: 640 } });
  test('the session, all prompts and both paths are readable at 320px', async ({ page }) => {
    await page.goto(origin);
    await readingVersion(page);
    await page.locator('.hero a[href="#start"]').click();
    await expect(page.locator('#start h2')).toBeInViewport();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);
  });
});

for (const colorScheme of ['light', 'dark']) {
  test(`the full page stays local and fits at 320px in ${colorScheme} mode`, async ({ page }) => {
    const requests = [];
    page.on('request', request => {
      if (new URL(request.url()).origin !== origin) requests.push(request.url());
    });
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 320, height: 720 });
    const session = await demo(page);
    await session.getByRole('button').click();
    await session.getByRole('button').click();
    for (const id of ['session', 'plan', 'ask', 'configure', 'yours', 'extend', 'start']) {
      await page.locator('#' + id).scrollIntoViewIfNeeded();
    }
    await page.locator('#start .jump a[href="#start-terminal"]').click();
    await expect(page.locator('#start-terminal h3')).toBeInViewport();
    await page.evaluate(() => document.fonts.ready);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);
    expect(requests).toEqual([]);
  });
}
