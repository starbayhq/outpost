import { expect, test } from '@playwright/test';
import { openDist, origin } from '../scripts/lib/browser.mjs';

const cover = `${origin}/handbook/`;
const chapter = `${cover}architecture/`;

test.beforeEach(async ({ context }) => openDist(context));

test('chapter navigation keeps the current chapter and reading state across layouts', async ({ page }) => {
  await page.goto(chapter);
  const active = page.getByRole('navigation', { name: 'Contents' }).locator('[aria-current="page"]');
  await expect(active).toBeInViewport();
  await expect(active).toHaveAccessibleName(/How the pieces fit$/);
  await page.locator('[data-reading-end]').scrollIntoViewIfNeeded();
  await expect(active).toHaveAccessibleName(/How the pieces fit Read/);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole('button', { name: 'Contents', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: 'Contents' });
  await expect(drawer.getByRole('link', { name: /How the pieces fit Read/ })).toBeInViewport();
  await page.keyboard.press('Escape');
  await expect(drawer).toBeHidden();
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(active).toBeInViewport();

  await page.goto(cover);
  await expect(page.getByRole('link', { name: 'Continue with How the pieces fit' })).toHaveAttribute('href', chapter);
  await expect(page.locator('[data-chapter-link] .read')).toHaveCount(1);
  await expect(page.locator('[data-chapter-link="architecture"] .read')).toHaveText('Read');
});

test('a short contents drawer opens with focus on the chapter in view', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto(cover + 'commands/');
  const opener = page.locator('[data-open-contents]');
  await opener.press('Enter');
  const current = page.locator('dialog[open] [aria-current="page"]');
  await expect(current).toBeFocused();
  await expect(current).toBeInViewport();
  await page.keyboard.press('Escape');
  await expect(opener).toBeFocused();
});

test('the deep dive switch remembers the reading depth across page loads', async ({ page }) => {
  await page.goto(`${cover}architecture/`);
  const depth = page.getByRole('checkbox', { name: 'Open the deep dives' });
  const dive = page.locator('[data-deep-dive]').first();
  await expect(dive).not.toHaveAttribute('open');
  await depth.check();
  await expect(dive).toHaveAttribute('open');
  await page.reload();
  await expect(depth).toBeChecked();
  await expect(dive).toHaveAttribute('open');
  await depth.uncheck();
  await expect(dive).not.toHaveAttribute('open');
  await page.reload();
  await expect(depth).not.toBeChecked();
  await expect(dive).not.toHaveAttribute('open');
});

test('arrow keys follow chapter links and stay in the search field while it is open', async ({ page }) => {
  await page.goto(chapter);
  const next = await page.locator('[data-chapter-nav="next"]').evaluate(link => link.href);
  await page.keyboard.press('Control+k');
  const field = page.getByRole('searchbox');
  await expect(field).toBeFocused();
  await field.press('ArrowRight');
  await expect(page).toHaveURL(chapter);
  await expect(field).toBeFocused();
  await page.keyboard.press('Escape');
  await page.keyboard.press('ArrowRight');
  await page.waitForURL(next);
  await page.keyboard.press('ArrowLeft');
  await expect(page).toHaveURL(chapter);
});

test('a glossary link goes to the definition and leads back to its chapter', async ({ page }) => {
  await page.goto(cover + 'what-outpost-does/');
  const term = page.locator('.term[href$="#rex"]').first();
  await term.focus();
  await expect(term.getByRole('tooltip')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(term.getByRole('tooltip')).toBeHidden();
  await expect(term).toBeFocused();
  await page.keyboard.press('Tab');
  await page.keyboard.press('Shift+Tab');
  await expect(term.getByRole('tooltip')).toBeVisible();
  await term.press('Enter');
  await expect(page.locator('#rex dt')).toBeInViewport();
  await page.locator('#rex a').click();
  await expect(page).toHaveURL(cover + 'rex-sessions/');
});

test('copy keeps the exact command and the unformatted prompt', async ({ context, page }) => {
  await context.grantPermissions(['clipboard-read', 'clipboard-write']);
  await page.goto(cover + 'ssh-and-firewall/');
  const frame = page.locator('.frame[data-changes]').first();
  await expect(frame.locator('.header')).toContainText('Changes the server');
  await frame.locator('.copy button').click();
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(await frame.locator('code').textContent());
  await page.goto(cover + 'start-with-an-agent/');
  const prompt = page.locator('figure.prompt').first();
  await prompt.getByRole('button', { name: 'Copy the prompt' }).click();
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(await prompt.locator('code').textContent());
});

test.describe('Without JavaScript', () => {
  test.use({ javaScriptEnabled: false, viewport: { width: 390, height: 844 } });
  test('chapters, deep dives and the mobile contents link still work', async ({ page }) => {
    await page.goto(chapter);
    await expect(page.locator('[data-open-search]:visible')).toHaveCount(0);
    const dive = page.locator('[data-deep-dive]').first();
    await dive.locator('summary').press('Enter');
    await expect(dive.locator('.dive')).toBeVisible();
    await page.getByRole('link', { name: 'Contents', exact: true }).click();
    await expect(page.locator('#contents')).toBeInViewport();
    await page.locator('[data-chapter-link="commands"]').click();
    await expect(page.locator('.help').first()).toContainText('starbay-outpost');
  });
});
