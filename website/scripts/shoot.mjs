#!/usr/bin/env node
// Take pictures of pages, to look at a change in light and dark, on a desktop and on a phone.
//
//   pnpm shoot / /handbook/rex-sessions/               the first screen of the built site
//   pnpm shoot /handbook/rex-sessions/ --full          the whole page
//   pnpm shoot /handbook/rex-sessions/ --at "#recap"   the screen around an element
//   pnpm shoot / --theme dark --device phone       one version instead of all four
//   pnpm shoot / --dev                             from `pnpm dev` instead of the last build
//
// The pictures are in shots/, named after the page, the device and the theme.
import { mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { parseArgs } from 'node:util';
import { chromium } from '@playwright/test';
import { openDist, origin } from './lib/browser.mjs';

const { values, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    theme: { type: 'string' }, device: { type: 'string' }, full: { type: 'boolean' }, at: { type: 'string' },
    click: { type: 'string', multiple: true }, deep: { type: 'boolean' }, dev: { type: 'boolean' },
    out: { type: 'string', default: 'shots' }, name: { type: 'string' }
  }
});
const devices = {
  desktop: { viewport: { width: 1440, height: 900 } },
  phone: { viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true }
};

await mkdir(values.out, { recursive: true });
const browser = await chromium.launch();
try {
  for (const device of values.device ? [values.device] : Object.keys(devices)) {
    for (const theme of values.theme ? [values.theme] : ['light', 'dark']) {
      const context = await browser.newContext({ ...devices[device], colorScheme: theme, reducedMotion: 'reduce' });
      if (!values.dev) await openDist(context);
      if (values.deep) await context.addInitScript(() => localStorage.setItem('outpost.depth', 'deep'));
      for (const path of positionals.length ? positionals : ['/']) {
        const page = await context.newPage();
        const problems = [];
        page.on('pageerror', error => problems.push(error.message));
        page.on('console', message => { if (message.type() === 'error') problems.push(message.text()); });
        await page.goto((values.dev ? 'http://127.0.0.1:4321' : origin) + path, { waitUntil: 'networkidle' });
        await page.evaluate(() => document.fonts.ready);
        for (const selector of values.click ?? []) await page.locator(selector).first().click();
        if (values.at) await page.locator(values.at).first().evaluate(element => element.scrollIntoView({ block: 'center' }));
        // Pictures further down load when they come near the screen.
        if (values.full) await page.evaluate(async () => {
          for (const image of document.images) image.loading = 'eager';
          await Promise.all([...document.images].filter(image => image.checkVisibility()).map(image => image.decode().catch(() => {})));
        });
        await page.waitForTimeout(300);
        const file = join(values.out, `${values.name ?? (path.replace(/^\/|\/$/g, '').replaceAll('/', '_') || 'home')}.${device}.${theme}.png`);
        await page.screenshot({ path: file, fullPage: values.full });
        console.log([file, ...problems].join('\n  '));
        if (problems.length) process.exitCode = 1;
        await page.close();
      }
      await context.close();
    }
  }
} finally {
  await browser.close();
}
