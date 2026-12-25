import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { openDist, origin } from '../scripts/lib/browser.mjs';
import { presets, settings, toToml } from '../src/lib/settings.ts';

const facts = JSON.parse(await readFile(new URL('../src/data/outpost/facts.json', import.meta.url), 'utf8'));
const plan = JSON.parse(await readFile(new URL('../src/data/outpost/plan.json', import.meta.url), 'utf8'));
const home = '/#configure';
const chapter = '/handbook/configuration/';
test.beforeEach(async ({ context }) => openDist(context));

async function builder(page, path = home) {
  await page.goto(origin + path);
  const root = page.locator('.config-builder');
  await root.scrollIntoViewIfNeeded();
  await expect(root.locator('astro-island')).not.toHaveAttribute('ssr');
  return {
    root,
    developer: root.getByRole('textbox', { name: 'Developer name' }),
    preset: name => root.getByRole('button', { name, exact: true }),
    toggle: name => root.getByRole('switch', { name, exact: true }),
    preview: root.locator('#config-preview pre code'),
    copy: root.getByRole('button', { name: 'Copy TOML' }),
    download: root.getByRole('button', { name: 'Download config.toml' }),
    report: root.locator('#config-plan')
  };
}

test('the starter and all presets keep the chosen developer name', async ({ page }) => {
  const { root, developer, preset, preview, report, toggle } = await builder(page);
  const selected = root.getByRole('button', { pressed: true });
  await expect(selected).toHaveText('Starter');
  expect(await preview.textContent()).toBe(facts.starter);
  await expect(report).toContainText('26 pending changes');
  await developer.fill('dev_2');
  for (const [choice, count] of [['Terminal only', 17], ['Keep the host settings', 15], ['Starter with Tailscale', 29], ['Starter', 26]]) {
    await preset(choice).click();
    await expect(selected).toHaveText(choice);
    await expect(developer).toHaveValue('dev_2');
    const { on } = presets.find(item => item.label === choice);
    expect(await preview.textContent()).toBe(toToml(facts.starter, 'dev_2', on));
    await expect(report).toContainText(`${count} pending changes`);
  }
  await toggle('Codex CLI').click();
  await expect(selected).toHaveCount(0);
  await expect(root).toContainText('Custom settings');
  await toggle('Rootless Docker').click();
  await expect(selected).toHaveText('Terminal only');
  await expect(root.locator('.linger')).toContainText('loginctl enable-linger dev_2');
  await expect(preview.locator('.changed')).toHaveText(['developer = "dev_2"', 'codex = false', 'rootless = false']);
  await preset('Reset to starter').click();
  await expect(developer).toHaveValue('dev');
  await expect(preview.locator('.changed')).toHaveCount(0);
  expect(await preview.textContent()).toBe(facts.starter);
});

test('name errors stay connected to the field and prevent export', async ({ page }) => {
  const { root, developer, preset, preview, copy, download } = await builder(page, chapter);
  for (const [input, reason] of [
    ['', /Enter a name/], ['root', /other than “root”/], ['9dev', /Start with/], ['Dev', /Start with/],
    ['dev.example', /Use only/], ['dev ', /Use only/], ['dev"test', /Use only/], ['x'.repeat(33), /32 characters/]
  ]) {
    await developer.fill(input);
    await expect(developer).toHaveAttribute('aria-invalid', 'true');
    await expect(developer).toHaveAccessibleDescription(reason);
    await expect(copy).toBeDisabled();
    await expect(download).toBeDisabled();
    await expect(preview).toHaveCount(0);
  }
  await preset('Terminal only').click();
  await expect(developer).toHaveValue('x'.repeat(33));
  await expect(download).toBeDisabled();
  await expect(root.locator('.linger')).not.toContainText('enable-linger');
  for (const input of ['_', 'dev-2', 'x'.repeat(32)]) {
    await developer.fill(input);
    await expect(developer).toHaveAttribute('aria-invalid', 'false');
    await expect(copy).toBeEnabled();
    await expect(download).toBeEnabled();
    await expect(preview).toContainText(`developer = "${input}"`);
  }
});

test('each switch changes its line and the corresponding plan rows', async ({ page }) => {
  const { root, developer, preview, toggle, report } = await builder(page);
  const undo = plan.rows.find(row => row.id === 'baseline/ssh').message.split('Undo: ')[1];
  await expect(root.locator('#config-undo code')).toHaveText(undo);
  for (const name of ['Key-only SSH', 'Firewall']) {
    await expect(toggle(name)).toHaveAccessibleDescription(/provider’s console.*root session open.*second terminal/);
  }
  await expect(toggle('Key-only SSH')).toHaveAccessibleDescription(/try-reload-or-restart/);
  await root.getByRole('link', { name: /26 pending/ }).click();
  await expect(report.locator('summary code')).toHaveCount(27);
  for (const { path, label, off, note } of settings) {
    const control = toggle(label);
    const initial = presets[0].on[path];
    const on = { ...presets[0].on, [path]: !initial };
    await control.click();
    await expect(control).toBeChecked({ checked: !initial });
    await expect(control).toHaveAccessibleDescription(new RegExp((initial ? off : note).replaceAll('.', '\\.')));
    expect(await preview.textContent()).toBe(toToml(facts.starter, 'dev', on));
    await expect(preview.locator('.changed')).toHaveText(`${path.split('.')[1]} = ${!initial}`);
    if (path === 'machine.create_developer') {
      await expect(report.locator('pre')).toHaveText(plan.missingAccount);
      await expect(report.locator('summary')).toHaveCount(0);
    } else {
      const expected = plan.rows.filter(row => !row.setting || on[row.setting]);
      await expect(report).toContainText(`${expected.filter(row => row.state === 'pending').length} pending changes`);
      await expect(report.locator('summary code')).toHaveText(expected.map(row => row.id));
    }
    await control.click();
    await expect(control).toBeChecked({ checked: initial });
    await expect(control).toHaveAccessibleDescription(new RegExp((initial ? note : off).replaceAll('.', '\\.')));
  }
  await developer.fill('dev_2');
  await expect(report.locator('summary code').first()).toHaveText('account/user-account:dev_2');
  await expect(report.locator('summary code').last()).toHaveText('docker/linger:dev_2');
  await report.getByText('docker/mask:docker.service', { exact: true }).click();
  await expect(report.getByText(/Link .*docker.service to \/dev\/null/)).toBeVisible();
  await toggle('Create the account').click();
  await expect(report.locator('pre')).toHaveText(plan.missingAccount.replace(/\bdev\b/g, 'dev_2'));
});

test('clipboard and downloaded file match every preview byte, including the last newline', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', { value: { writeText: async value => { window.copied = value; } } });
  });
  const { root, developer, toggle, preview, copy, download } = await builder(page);
  await developer.fill('_dev-2');
  await toggle('Tailscale').click();
  const expected = await preview.textContent();
  expect(expected.endsWith('\n')).toBe(true);
  await copy.click();
  await expect(root.getByText('Copied', { exact: true })).toBeVisible();
  expect(await page.evaluate(() => window.copied)).toBe(expected);
  const file = page.waitForEvent('download');
  await download.click();
  const result = await file;
  expect(result.suggestedFilename()).toBe('config.toml');
  expect(result.url()).toMatch(/^blob:/);
  expect(await readFile(await result.path(), 'utf8')).toBe(expected);
});

test('when clipboard access fails the preview is selected for copying by hand', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', { value: undefined });
  });
  const { root, developer, copy, preview } = await builder(page);
  await developer.fill('dev_2');
  await copy.click();
  await expect(root.getByText(/Selected. Press Ctrl/)).toBeVisible();
  await expect(copy).toBeFocused();
  expect(await page.evaluate(() => getSelection().toString())).toBe(await preview.textContent());
});

test('the keyboard reaches presets, switches, export and plan rows without losing focus', async ({ page }) => {
  const { root, developer, preset, toggle, copy, download, report } = await builder(page);
  await preset('Starter').focus();
  const key = key => page.keyboard.press(key);
  async function tab(target) {
    await key('Tab');
    await expect(target).toBeFocused();
  }
  const terminal = preset('Terminal only');
  await tab(terminal);
  await key('Enter');
  await expect(terminal).toBeFocused();
  await expect(terminal).toHaveAttribute('aria-pressed', 'true');
  await tab(preset('Keep the host settings'));
  await tab(preset('Starter with Tailscale'));
  await tab(preset('Reset to starter'));
  await key('Space');
  await tab(root.getByRole('link', { name: /26 pending/ }));
  await tab(developer);
  await key('End');
  await page.keyboard.type('_2');
  await key('Enter');
  await expect(developer).toBeFocused();
  for (const { label } of settings) {
    await tab(toggle(label));
    await key('Space');
    await expect(toggle(label)).toBeFocused();
    await key('Space');
  }
  await tab(copy);
  await tab(download);
  await tab(root.getByRole('link', { name: 'starbay-outpost plan' }));
  await tab(report.locator('summary').first());
  await key('Enter');
  await tab(report.locator('summary').nth(1));
  await key('Space');
  await expect(report.locator('pre').first()).toBeVisible();
});

for (const colorScheme of ['light', 'dark']) {
  test(`320 px in ${colorScheme} mode keeps the controls and file within each column`, async ({ page }) => {
    await page.emulateMedia({ colorScheme });
    await page.setViewportSize({ width: 320, height: 700 });
    for (const path of [home, chapter]) {
      const { root, developer, preview, report } = await builder(page, path);
      await developer.fill('x'.repeat(32));
      await root.getByRole('link', { name: 'View file' }).click();
      await expect(root.locator('#config-preview')).toBeFocused();
      await expect(preview).toContainText('x'.repeat(32));
      await report.locator('summary').first().click();
      await report.getByText('workbench/tool:rex', { exact: true }).click();
      const overflow = await root.evaluate(node => [node, ...node.querySelectorAll('pre, .toolbar, summary')].filter(el => el.scrollWidth > el.clientWidth + 1).map(el => el.outerHTML.slice(0, 80)));
      expect(overflow).toEqual([]);
      const heights = await root.locator('button:visible, input:visible, summary:visible').evaluateAll(nodes => nodes.map(el => el.getBoundingClientRect().height));
      expect(Math.min(...heights)).toBeGreaterThanOrEqual(44);
    }
  });
}

for (const [name, options] of [['without JavaScript', { javaScriptEnabled: false }], ['in print', {}]]) {
  test.describe(name, () => {
    test.use(options);
    test('both pages include the starter and one settings table', async ({ page }) => {
      if (name === 'in print') await page.emulateMedia({ media: 'print' });
      await page.setViewportSize({ width: 320, height: 700 });
      for (const path of [home, chapter]) {
        await page.goto(origin + path);
        const starter = page.locator('.config-builder .starter pre[data-language=toml] code');
        await expect(starter).toBeVisible();
        expect(await starter.textContent()).toBe(facts.starter);
        await expect(page.getByRole('switch', { name: 'Codex CLI' })).toHaveCount(0);
        const table = page.getByRole('region', { name: 'Settings', exact: true }).getByRole('table');
        await expect(table).toBeVisible();
        await expect(table.locator('tbody tr')).toHaveCount(facts.settings.length);
        if (name === 'without JavaScript' && path === home) {
          const key = table.getByText('machine.create_developer', { exact: true });
          expect((await key.boundingBox()).height).toBeLessThan(30);
        }
      }
    });
  });
}
