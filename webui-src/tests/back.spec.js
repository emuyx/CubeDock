import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

test('android back closes the app menu before navigating', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');
  await expect(page.getByRole('heading', { name: '主页' })).toBeVisible();

  await page.getByRole('button', { name: '更多操作' }).click();
  await expect(page.getByRole('menu')).toBeVisible();

  const handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(true);
  await expect(page.getByRole('menu')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: '主页' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('android back closes a help popover without leaving the page', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();

  await page.getByRole('button', { name: '查看说明' }).first().click();
  await expect(page.locator('.cd-popover-paper')).toHaveCount(1);

  const handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(true);
  await expect(page.locator('.cd-popover-paper')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('android back closes a dialog and stays on the page', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '账号与房间', exact: true }).first().click();
  await expect(page.getByRole('heading', { name: '网易账号与房间' })).toBeVisible();
  await page.getByRole('button', { name: '添加网易账号' }).click();
  await expect(page.getByRole('dialog')).toBeVisible();

  const handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(true);
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: '网易账号与房间' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('android back returns false on the home page without overlays', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');
  await expect(page.getByRole('heading', { name: '主页' })).toBeVisible();
  const handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(false);
});
