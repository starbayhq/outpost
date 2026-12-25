import { expect, test } from '@playwright/test';
import { openDist, origin } from '../scripts/lib/browser.mjs';
import { site, starbay } from '../src/data/site.ts';

test('the handbook cover and a chapter share the site artwork with their own page details', async ({ context, page }) => {
  await openDist(context);
  const image = `${origin}/social-preview.png`;

  for (const path of ['/', '/handbook/', '/handbook/architecture/']) {
    const url = origin + path;
    const chapter = path === '/handbook/architecture/';
    await page.goto(url);
    const title = path === '/' ? 'Starbay Outpost · Your server. Always on.' : chapter ? 'How the pieces fit · Outpost’s Handbook' : 'Outpost’s Handbook · Starbay Outpost';
    await expect(page).toHaveTitle(title);
    for (const [scheme, color] of Object.entries(chapter ? { light: '#fff8e9', dark: '#1e282b' } : { light: '#30504c', dark: '#11191b' })) {
      await expect(page.locator(`meta[name=theme-color][data-scheme=${scheme}]`)).toHaveAttribute('content', color);
    }
    await expect(page.locator('link[rel=manifest]')).toHaveAttribute('href', '/site.webmanifest');
    await expect(page.locator('meta[name="twitter:image"]')).toHaveAttribute('content', image);
    const description = await page.locator('meta[name="description"]').getAttribute('content');
    expect(description).toBeTruthy();
    if (chapter) await expect(page.locator('.opening .summary')).toHaveText(description);
    await expect(page.locator('link[rel="canonical"]')).toHaveAttribute('href', url);
    for (const [key, value] of Object.entries({
      url, title, description, image, type: chapter ? 'article' : 'website',
      site_name: 'Starbay Outpost', 'image:width': '1280', 'image:height': '640'
    })) {
      await expect(page.locator(`meta[property="og:${key}"]`)).toHaveAttribute('content', value);
    }
    await expect(page.locator('meta[property="og:image:alt"]')).toHaveAttribute('content', /Starbay Outpost/);
    await expect(page.locator('meta[name="twitter:card"]')).toHaveAttribute('content', 'summary_large_image');
  }

  const size = await page.evaluate(async src => {
    const picture = new Image();
    picture.src = src;
    await picture.decode();
    return [picture.naturalWidth, picture.naturalHeight];
  }, image);
  expect(size).toEqual([1280, 640]);
});

test('the footer says who makes Outpost, and shows where you are', async ({ context, page }) => {
  await openDist(context);
  await page.goto(origin);
  const { maker } = site, footer = page.locator('footer');
  await expect(footer.getByRole('link', { name: maker.name })).toHaveAttribute('href', maker.website);
  await expect(footer.locator('.fleet a').first()).toHaveAttribute('href', starbay.url);
  await expect(footer.locator('.fleet strong')).toHaveText(['Starbay', 'Pilot', 'Outpost', 'Logbook', 'Deck']);
  await expect(footer.locator('.fleet a').filter({ hasText: 'You are here' })).toHaveText(/Outpost/);
  await expect(page.locator('meta[name="author"]')).toHaveAttribute('content', maker.name);
  const facts = JSON.parse(await page.locator('script[type="application/ld+json"]').textContent());
  expect(facts.author).toMatchObject({ name: maker.name, url: maker.website });
});

test('the footer fits every width, also with large text', async ({ context, page }) => {
  await openDist(context);
  await page.goto(origin);
  const footer = page.locator('footer');
  for (const width of [320, 390, 768, 1024, 1440]) {
    await page.setViewportSize({ width, height: 900 });
    for (const size of ['100%', '200%']) {
      await page.addStyleTag({ content: `html { font-size: ${size}; }` });
      expect(await footer.evaluate(element => [element, ...element.querySelectorAll('*')].filter(({ scrollWidth, clientWidth }) => clientWidth && scrollWidth > clientWidth + 1).map(({ textContent }) => textContent)), `${width}px, text at ${size}`).toEqual([]);
    }
  }
});
