import { expect, test } from '@playwright/test';
import { openDist, origin } from '../scripts/lib/browser.mjs';

const samples = [
  ['architecture', 'one-link', 'The engine closes the log'],
  ['what-outpost-does', 'where-work-runs', 'Reads the project'],
  ['what-outpost-does', 'first-choices', 'SSH opens a separate shell'],
  ['your-account-and-tools', 'developer-home', 'Install the selected runtime'],
  ['your-first-plan', 'account-row', 'The public keys'],
  ['recipes', 'choices', 'Request a fast-forward']
];

test.beforeEach(async ({ context }) => openDist(context));

async function ready(page, index) {
  const [slug, id] = samples[index];
  await page.goto(origin + '/handbook/' + slug + '/');
  const figure = page.locator('#' + id + ' .interactive');
  await figure.scrollIntoViewIfNeeded();
  await expect(figure.locator('xpath=ancestor::astro-island')).not.toHaveAttribute('ssr');
  return figure;
}

for (const mode of ['print', 'without JavaScript']) {
  test.describe(mode, () => {
    test.use({ javaScriptEnabled: mode === 'print', viewport: { width: 390, height: 844 } });
    test('all six figure types retain their full reading view', async ({ page }) => {
      if (mode === 'print') await page.emulateMedia({ media: 'print' });
      for (const [slug, id, text] of samples) {
        await page.goto(origin + '/handbook/' + slug + '/');
        const reading = page.locator('#' + id + ' .reading');
        await expect(reading).toBeVisible();
        await expect(page.locator('#' + id + ' .interactive')).toBeHidden();
        await expect(reading).toContainText(text);
        if (id === 'first-choices' && mode !== 'print') {
          await reading.locator('summary').first().click();
          await expect(reading.getByText(text)).toBeVisible();
        }
      }
    });
  });
}

test('walkthrough arrows change the step without leaving the chapter', async ({ page }) => {
  await page.emulateMedia({ reducedMotion: 'reduce' });
  const figure = await ready(page, 0);
  const next = figure.getByRole('button', { name: 'Next', exact: true });
  await next.press('Enter');
  await expect(figure.getByRole('heading')).toHaveText('The command checks its inputs');
  await next.press('ArrowRight');
  await expect(figure.getByRole('heading')).toHaveText('The engine takes over');
  expect(await figure.evaluate(node => node.getAnimations({ subtree: true }).length)).toBe(0);
  await expect(next).toHaveCSS('transition-duration', '0s');
  await page.setViewportSize({ width: 390, height: 844 });
  await figure.scrollIntoViewIfNeeded();
  await next.press('End');
  await expect(figure.locator('[aria-current=step]')).toBeInViewport();
  await expect(figure.getByRole('heading')).toHaveText('The shell gets control back');
  await next.press('Home');
  await expect(figure.getByRole('heading')).toHaveText('The shell starts Outpost');
  await expect(next).toBeFocused();
  await figure.locator('.diagram button').first().press('End');
  const last = figure.locator('.diagram button').last();
  await expect(last).toBeFocused();
  await expect(last).toBeInViewport();
});

test('keyboard selection keeps the region in view on a short screen', async ({ page }) => {
  await page.setViewportSize({ width: 720, height: 450 });
  const figure = await ready(page, 1);
  const region = figure.getByRole('button', { name: /Your computer/ }).first();
  await region.press('Space');
  await expect(region).toHaveAttribute('aria-current', 'true');
  await expect(region).toBeInViewport();
});

test('the explorer follows a relation, and the quiz explains and resets a choice', async ({ page }) => {
  const figure = await ready(page, 1);
  await figure.getByRole('button', { name: 'Test run', exact: true }).press('Enter');
  await figure.getByRole('button', { name: /Project files.*Reads the project/ }).press('Space');
  await expect(figure.locator('.detail-heading')).toHaveText('Project files');
  const quiz = await ready(page, 2);
  const question = quiz.locator('.question').first();
  const wrong = question.getByRole('button', { name: /^In the new SSH shell/ });
  await wrong.click();
  await expect(question.locator('[data-result=correct]')).toContainText('original Rex session');
  await expect(question.locator('[aria-live]')).toContainText('SSH opens a separate shell');
  await question.getByRole('button', { name: 'Try again' }).press('Enter');
  await expect(wrong).toBeFocused();
  await expect(question.locator('[data-result]')).toHaveCount(0);
});

test('a phone reader can open a file, follow an annotation and compare columns', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const tree = await ready(page, 3);
  const file = tree.getByRole('button', { name: 'mise/config.toml', exact: true });
  await file.press('Space');
  await expect(tree.getByRole('link', { name: 'Install the selected runtime' })).toBeVisible();
  const folder = tree.getByRole('button', { name: '.config/', exact: true });
  await folder.click();
  await expect(file).toBeHidden();
  await folder.press('Enter');
  await expect(file).toHaveAttribute('aria-expanded', 'true');

  const anatomy = await ready(page, 4);
  await anatomy.getByRole('button', { name: 'Annotation 2: The ID', exact: true }).click();
  await page.keyboard.press('ArrowRight');
  await expect(anatomy.getByRole('heading')).toContainText('The new login');
  await expect(anatomy.locator('.hotspot[aria-current][data-number]')).toBeFocused();
  const compare = await ready(page, 5);
  await expect(compare.getByRole('columnheader')).toHaveCount(2);
  await compare.getByRole('button', { name: 'Left to you' }).press('Enter');
  await expect(compare.getByRole('columnheader')).toHaveCount(3);
  await compare.getByRole('button', { name: 'Work with Git' }).press('Space');
  await expect(compare.getByRole('rowheader', { name: 'Git updates' })).toBeVisible();
  await expect(compare.getByRole('rowheader', { name: 'systemd' })).toBeHidden();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
});
