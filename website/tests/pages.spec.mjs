import { readdirSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { openDist, origin } from '../scripts/lib/browser.mjs';

test.beforeEach(async ({ context }) => openDist(context));

// Run in the browser so this sees the actual fonts, nested color schemes, tints
// and visibility rules. Composite translucent backgrounds before measuring.
function audit() {
  const problems = new Set();
  const visible = node => node.checkVisibility({ opacityProperty: true, visibilityProperty: true });
  const text = node => node?.textContent.trim();
  for (const landmark of ['body > header', 'main', 'body > footer', 'h1']) {
    if (document.querySelectorAll(landmark).length !== 1) problems.add('Expected one ' + landmark);
  }
  let level = 0;
  for (const node of document.querySelectorAll('h1,h2,h3,h4,h5,h6')) {
    if (!visible(node)) continue;
    const next = Number(node.tagName[1]);
    if (next > level + 1) problems.add('Skipped heading level at ' + text(node));
    level = next;
  }
  const colors = new Map();
  const canvas = document.createElement('canvas').getContext('2d', { willReadFrequently: true });
  function rgba(color) {
    if (!colors.has(color)) {
      canvas.clearRect(0, 0, 1, 1);
      canvas.fillStyle = color;
      canvas.fillRect(0, 0, 1, 1);
      colors.set(color, [...canvas.getImageData(0, 0, 1, 1).data]);
    }
    return colors.get(color);
  }
  function over(fg, bg) {
    return fg.slice(0, 3).map((v, i) => (v * fg[3] + bg[i] * (255 - fg[3])) / 255);
  }
  const backgrounds = new Map();
  function background(node) {
    if (!node) return [255, 255, 255];
    // The header is positioned over the sky, which belongs to the next sibling.
    if (node.matches('body > header.over')) return background(document.querySelector('main > section'));
    if (!backgrounds.has(node)) backgrounds.set(node, over(rgba(getComputedStyle(node).backgroundColor), background(node.parentElement)));
    return backgrounds.get(node);
  }
  function luminance(rgb) {
    const [r, g, b] = rgb.map(v => v / 255).map(v => v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4);
    return r * 0.2126 + g * 0.7152 + b * 0.0722;
  }
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const element = node.parentElement;
    if (!text(node) || !visible(element) || element.closest('svg, .visually-hidden, [aria-hidden="true"]')) continue;
    const bg = background(element);
    const fg = over(rgba(getComputedStyle(element).color), bg);
    const [low, high] = [luminance(bg), luminance(fg)].sort((a, b) => a - b);
    const ratio = (high + 0.05) / (low + 0.05);
    if (ratio < 4.5) problems.add(`Contrast ${ratio.toFixed(2)} for ${element.tagName} “${text(node).slice(0, 38)}”`);
  }
  return [...problems];
}

test('all pages fit the viewport and have named controls, landmarks and readable text in both themes', async ({ context, page }) => {
  test.setTimeout(180_000);
  await context.addInitScript(() => localStorage.setItem('outpost.depth', 'deep'));
  const paths = readdirSync('dist', { recursive: true }).filter(file => file.endsWith('.html')).map(file => '/' + file.replace(/index\.html$/, ''));
  const problems = new Set();
  page.on('pageerror', error => problems.add(page.url() + ': ' + error.message));
  page.on('request', request => {
    if (new URL(request.url()).origin !== origin) problems.add('External request ' + request.url());
  });
  page.on('response', response => {
    if (response.status() >= 400) problems.add('Failed to load ' + response.url());
  });
  for (const path of paths) {
    await page.goto(origin + path);
    await page.evaluate(() => document.fonts.ready);
    // Visible text inside a status region need not give its button a name.
    const tree = await page.locator('body').ariaSnapshot();
    for (const [, role] of tree.matchAll(/^ *- (button|link|combobox|checkbox|radio|slider|switch|textbox|searchbox|spinbutton)(?! ")(?= |:|$)/gm)) {
      problems.add(path + ' unnamed ' + role);
    }
    for (const colorScheme of ['light', 'dark']) {
      await page.emulateMedia({ colorScheme });
      for (const problem of await page.evaluate(audit)) problems.add(`${path} ${colorScheme} ${problem}`);
    }
    for (const width of [320, 390, 820, 1024, 1440]) {
      await page.setViewportSize({ width, height: width < 500 ? 844 : width === 820 ? 1180 : 900 });
      const overflow = await page.evaluate(() => {
        const issues = [];
        if (document.documentElement.scrollWidth > innerWidth) issues.push('page');
        for (const pre of document.querySelectorAll('.output pre, .help, .api pre, .prompt pre, .expressive-code pre')) {
          if (pre.scrollWidth > pre.clientWidth + 1) issues.push(pre.textContent.slice(0, 50));
        }
        return issues;
      });
      for (const item of overflow) problems.add(`${path} overflows at ${width}px in ${item}`);
    }
  }
  expect([...problems]).toEqual([]);
});

test('the missing page is a real 404 with a route back', async ({ page }) => {
  expect((await page.goto(origin + '/handbook/missing-page/')).status()).toBe(404);
  await expect(page.getByRole('heading', { level: 1 })).toContainText('doesn’t exist');
  await expect(page.locator('meta[name=robots]')).toHaveAttribute('content', 'noindex');
  await page.locator('main a[href="/handbook/"]').click();
  await expect(page).toHaveURL(origin + '/handbook/');
});

test('the home link keeps the approved name at every width and the theme follows the reader', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto(origin + '/');
  for (const width of [320, 360, 390, 820, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    const logo = page.locator('header .home img:visible');
    await expect(logo).toHaveCount(1);
    await expect(logo).toBeInViewport({ ratio: 1 });
    await expect(logo).toHaveAttribute('src', '/brand/logo-with-name-dark.svg');
  }
  await page.getByRole('button', { name: 'Switch to the dark theme' }).click();
  await page.locator('header nav a[href="/handbook/"]').click();
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await expect(page.locator('meta[name=theme-color][media=all]')).toHaveAttribute('content', '#11191b');
  await page.getByRole('button', { name: 'Switch to the light theme' }).click();
  await expect(page.locator('html')).not.toHaveAttribute('data-theme');
  await expect(page.locator('footer .fleet a').filter({ hasText: 'Starbay' })).toHaveAttribute('href', 'https://www.starbayhq.com');
  for (const name of ['Pilot', 'Deck']) await expect(page.locator('footer .fleet a').filter({ hasText: name })).toHaveAttribute('href', `https://${name.toLowerCase()}.starbayhq.com`);
});

test('reference rows keep short names whole on narrow screens', async ({ page }) => {
  for (const slug of ['tool-versions', 'configuration', 'files-and-directories', 'json-reports']) {
    await page.goto(origin + '/handbook/' + slug + '/');
    await page.evaluate(() => document.fonts.ready);
    for (const width of [320, 390]) {
      await page.setViewportSize({ width, height: 844 });
      const split = await page.evaluate(() => {
        const issues = [];
        for (const region of document.querySelectorAll('.scroll')) {
          if (region.scrollWidth > region.clientWidth) issues.push(region.getAttribute('aria-label'));
          for (const cell of region.querySelectorAll('td code, [aria-label="Pinned tools"] td:nth-child(2)')) {
            if (!/^[a-z\d._-]{1,26}$/i.test(cell.textContent)) continue;
            const range = document.createRange();
            range.selectNodeContents(cell);
            if (range.getClientRects().length > 1) issues.push(cell.textContent);
          }
        }
        return issues;
      });
      expect(split, `${slug} at ${width}px`).toEqual([]);
    }
  }
});

// Runs in the browser. Options such as --json that take up more than one line.
function cutOptions() {
  const found = [];
  const range = document.createRange();
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    for (const match of node.data.matchAll(/(?<![\w./-])--?[A-Za-z][\w-]*/g)) {
      range.setStart(node, match.index);
      range.setEnd(node, match.index + match[0].length);
      if (new Set([...range.getClientRects()].map(line => line.top)).size > 1) found.push(match[0]);
    }
  }
  return found;
}

test('a line break never cuts an option in two, also in search results', async ({ context, page }) => {
  await context.addInitScript(() => localStorage.setItem('outpost.depth', 'deep'));
  const cut = new Set();
  for (const file of readdirSync('dist', { recursive: true }).filter(file => file.endsWith('.html'))) {
    await page.goto(origin + '/' + file.replace(/index\.html$/, ''));
    await page.evaluate(() => document.fonts.ready);
    for (const width of [320, 390, 1440]) {
      await page.setViewportSize({ width, height: 844 });
      for (const option of await page.evaluate(cutOptions)) cut.add(`${file} at ${width}px: ${option}`);
    }
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(origin + '/handbook/');
  await page.keyboard.press('Control+k');
  for (const word of ['json', 'exit-code', 'yes']) {
    await page.getByRole('searchbox').fill(word);
    await expect(page.locator('[data-matches] mark', { hasText: '--' + word }).first()).toBeVisible();
    for (const option of await page.evaluate(cutOptions)) cut.add(`search for ${word}: ${option}`);
  }
  expect([...cut]).toEqual([]);
});

test('printed tables and command output fit a narrow page without clipping', async ({ page }) => {
  await page.emulateMedia({ media: 'print' });
  await page.setViewportSize({ width: 660, height: 940 });
  for (const slug of ['configuration', 'tool-versions', 'json-reports', 'commands', 'your-first-plan']) {
    await page.goto(origin + '/handbook/' + slug + '/');
    await page.evaluate(() => document.fonts.ready);
    const clipped = await page.locator('td, pre').evaluateAll(nodes => nodes
      .filter(node => node.scrollWidth > node.clientWidth + 1 || node.scrollHeight > node.clientHeight + 1)
      .map(node => node.textContent.slice(0, 48)));
    expect(clipped, slug).toEqual([]);
  }
});
