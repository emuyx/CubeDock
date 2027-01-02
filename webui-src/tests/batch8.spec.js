import { test, expect } from '@playwright/test';
import { resolveGlassPreference } from '../src/appearance.js';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A7: auto glass heuristic ----------------------------------------------

test('auto glass resolves from device heuristics and reduced transparency', () => {
  const capable = {
    window: { matchMedia: () => ({ matches: false }) },
    navigator: { deviceMemory: 8, hardwareConcurrency: 8 },
  };
  const lowMemory = { window: capable.window, navigator: { deviceMemory: 2, hardwareConcurrency: 8 } };
  const lowCores = { window: capable.window, navigator: { deviceMemory: 8, hardwareConcurrency: 2 } };
  const midMemory = { window: capable.window, navigator: { deviceMemory: 4, hardwareConcurrency: 8 } };
  const midCores = { window: capable.window, navigator: { deviceMemory: 8, hardwareConcurrency: 4 } };
  const reduced = {
    window: { matchMedia: query => ({ matches: String(query).includes('reduced-transparency') }) },
    navigator: capable.navigator,
  };
  expect(resolveGlassPreference('auto', capable)).toBe('frosted');
  expect(resolveGlassPreference('auto', lowMemory)).toBe('off');
  expect(resolveGlassPreference('auto', lowCores)).toBe('off');
  // Mid-range devices get the lighter frosted tier.
  expect(resolveGlassPreference('auto', midMemory)).toBe('lite');
  expect(resolveGlassPreference('auto', midCores)).toBe('lite');
  expect(resolveGlassPreference('auto', reduced)).toBe('off');
  // Manual choices are never overridden by the heuristics.
  expect(resolveGlassPreference('liquid', lowMemory)).toBe('liquid');
  expect(resolveGlassPreference('lite', lowMemory)).toBe('lite');
  expect(resolveGlassPreference('off', capable)).toBe('off');
  expect(resolveGlassPreference('bogus', capable)).toBe('frosted');
});

// --- A7: single appearance entry in the top bar ------------------------------

test('appearance controls live in one dialog opened from the top bar', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '外观设置' })).toHaveCount(1);
  await expect(page.getByRole('button', { name: /切换.*主题/ })).toHaveCount(0);
  await expect(page.getByRole('button', { name: /星空背景/ })).toHaveCount(0);

  await page.getByRole('button', { name: '外观设置' }).click();
  const dialog = page.getByRole('dialog', { name: '外观设置' });
  await expect(dialog).toBeVisible();
  for (const label of ['深色', '浅色', '跟随系统', '自动', '轻量玻璃', '毛玻璃', '液体玻璃', '关闭']) {
    await expect(dialog.getByRole('button', { name: label, exact: true })).toBeVisible();
  }
  await dialog.getByRole('button', { name: '浅色', exact: true }).click();
  await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('light');
  await dialog.getByRole('button', { name: '深色', exact: true }).click();
  await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe('dark');
  await dialog.getByRole('button', { name: '完成' }).click();
  await expect(dialog).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('auto glass resolves to a concrete mode and manual overrides persist', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'deviceMemory', { configurable: true, get: () => 8 });
    Object.defineProperty(navigator, 'hardwareConcurrency', { configurable: true, get: () => 8 });
  });
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '外观设置' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.dataset.glass)).toBe('frosted');

  await page.getByRole('button', { name: '外观设置' }).click();
  const dialog = page.getByRole('dialog', { name: '外观设置' });
  await dialog.getByRole('button', { name: '液体玻璃', exact: true }).click();
  await expect.poll(() => page.evaluate(() => document.documentElement.dataset.glass)).toBe('liquid');
  await page.reload();
  await expect(page.getByRole('button', { name: '外观设置' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.dataset.glass)).toBe('liquid');
  expect(errors).toEqual([]);
});
