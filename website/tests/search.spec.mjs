import { expect, test } from '@playwright/test';
import { openDist, origin } from '../scripts/lib/browser.mjs';

test.beforeEach(async ({ context, page }) => {
  await openDist(context);
  await page.goto(origin + '/handbook/');
});

test('search works from the keyboard, opens a result and returns focus', async ({ page }) => {
  const button = page.getByRole('button', { name: 'Search', exact: true });
  await button.press('Enter');
  const dialog = page.getByRole('dialog', { name: 'Search the handbook' });
  const field = dialog.getByRole('searchbox');
  await expect(field).toBeFocused();
  await expect(dialog.getByRole('link', { name: 'Glossary' })).toBeVisible();
  await field.press('ArrowDown');
  await expect(dialog.getByRole('link').first()).toBeFocused();
  await page.keyboard.press('ArrowUp');
  await expect(field).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(button).toBeFocused();
  await page.keyboard.press('/');
  await field.fill('zzzzzznomatch');
  await expect(dialog.getByRole('status')).toContainText('No matches');
  await field.fill('Little Arms');
  const result = dialog.getByRole('link', { name: 'Little Arms on Linux', exact: true });
  await expect(result).toHaveAttribute('href', '/handbook/little-arms/');
  await expect(dialog.locator('mark').first()).toBeVisible();
  await result.press('Enter');
  await page.waitForURL(origin + '/handbook/little-arms/');
  await page.keyboard.press('/');
  await expect(field).toBeFocused();
  await field.fill('lingering');
  await expect(dialog.locator('.found').first()).toBeVisible();
  const href = await dialog.locator('.found').first().getAttribute('href');
  await field.press('Enter');
  await expect(page).toHaveURL(origin + href);
  await expect(dialog).toBeHidden();
});

test('search stays useful when the index is missing', async ({ page }) => {
  await page.route('**/pagefind/pagefind.js', route => route.abort());
  await page.keyboard.press('/');
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('searchbox').fill('config');
  await expect(dialog.getByRole('status')).toContainText('Search didn’t load');
  await dialog.getByRole('link', { name: 'Commands' }).click();
  await expect(page).toHaveURL(origin + '/handbook/commands/');
});

test('on a phone the drawer hands focus to search', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(origin + '/handbook/choose-a-server/');
  await page.locator('[data-open-contents]').click();
  await page.locator('dialog[open] [data-open-search]').click();
  await expect(page.getByRole('searchbox')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.locator('dialog[open]')).toHaveCount(0);
});
