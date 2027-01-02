import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A7 remainder: 1024 desktop breakpoint and lite glass tier ----------------

test('desktop layout starts at the 1024px breakpoint', async ({ page }) => {
  const errors = watchPageErrors(page);
  // 1000px: no sidebar, drawer navigation and the rooms page keeps its cards.
  await page.setViewportSize({ width: 1000, height: 800 });
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '打开导航' })).toBeVisible();
  await expect(page.getByRole('complementary')).toHaveCount(0);
  await expect(page.getByRole('button', { name: '仪表盘' }).first()).toBeVisible();
  // 1024px: sidebar and the master-detail workbench.
  await page.setViewportSize({ width: 1024, height: 800 });
  await expect(page.getByRole('complementary')).toBeVisible();
  await expect(page.getByRole('button', { name: '打开导航' })).toHaveCount(0);
  await expect(page.getByRole('button', { name: '打开 方块小助手 的仪表盘' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('middle-range devices default to the lite glass tier', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'deviceMemory', { configurable: true, get: () => 4 });
    Object.defineProperty(navigator, 'hardwareConcurrency', { configurable: true, get: () => 8 });
  });
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '外观设置' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.dataset.glass)).toBe('lite');
  // A manual choice overrides the heuristics.
  await page.getByRole('button', { name: '外观设置' }).click();
  const dialog = page.getByRole('dialog', { name: '外观设置' });
  await expect(dialog.getByRole('button', { name: '轻量玻璃', exact: true })).toBeVisible();
  await dialog.getByRole('button', { name: '毛玻璃', exact: true }).click();
  await expect.poll(() => page.evaluate(() => document.documentElement.dataset.glass)).toBe('frosted');
  expect(errors).toEqual([]);
});

// --- A2 leftovers: shared mutation helper -------------------------------------

test('failed room actions show an inline error and a toast', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  // Fail the single-room start for the first account.
  await page.evaluate(() => {
    const original = window.fetch;
    window.fetch = async (input, init) => {
      if (String(input).endsWith('/api/room/start')) {
        return new Response('该房间已被占用', { status: 400, headers: { 'Content-Type': 'text/plain' } });
      }
      return original(input, init);
    };
  });
  await page.setViewportSize({ width: 390, height: 844 });
  // 390px browser width uses the room cards with per-room 启动 buttons.
  const start = page.getByRole('button', { name: '启动', exact: true }).first();
  await start.click();
  await expect(page.getByText('该房间已被占用').first()).toBeVisible();
  await expect(page.locator('.cd-toast-stack').getByText('该房间已被占用', { exact: true })).toBeVisible();
  // Dismissing the inline alert clears it; the busy label is gone again.
  await page.getByRole('button', { name: '关闭' }).first().click();
  await expect(page.getByRole('button', { name: '启动', exact: true }).first()).toBeEnabled();
  expect(errors).toEqual([]);
});
