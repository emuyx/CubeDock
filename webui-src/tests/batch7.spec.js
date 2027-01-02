import { test, expect } from '@playwright/test';
import { parseLocation, routeToHash } from '../src/hashRoute.js';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A3 hash route helpers --------------------------------------------------

test('hash route helpers parse pages and room workbenches', () => {
  expect(parseLocation('')).toEqual({ page: 'rooms', accountIndex: null });
  expect(parseLocation('#/')).toEqual({ page: 'rooms', accountIndex: null });
  expect(parseLocation('#/profiles')).toEqual({ page: 'profiles', accountIndex: null });
  expect(parseLocation('#/rooms')).toEqual({ page: 'rooms', accountIndex: null });
  expect(parseLocation('#/rooms/2')).toEqual({ page: 'rooms', accountIndex: 1 });
  expect(parseLocation('#/rooms/0')).toEqual({ page: 'rooms', accountIndex: null });
  // Legacy links (#/home, #/accounts, #/faq) keep working.
  expect(parseLocation('#/home')).toEqual({ page: 'rooms', accountIndex: null });
  expect(parseLocation('#/accounts')).toEqual({ page: 'rooms', accountIndex: null });
  expect(parseLocation('#/accounts/2')).toEqual({ page: 'rooms', accountIndex: 1 });
  expect(parseLocation('#/accounts/1/extra')).toEqual({ page: 'rooms', accountIndex: 0 });
  expect(parseLocation('#/accounts/abc')).toEqual({ page: 'rooms', accountIndex: null });
  expect(parseLocation('#/faq')).toEqual({ page: 'settings', accountIndex: null });
  expect(parseLocation('#/nope')).toEqual({ page: 'rooms', accountIndex: null });
  expect(routeToHash({ page: 'profiles', accountIndex: null })).toBe('#/profiles');
  expect(routeToHash({ page: 'rooms', accountIndex: null })).toBe('#/rooms');
  expect(routeToHash({ page: 'rooms', accountIndex: 1 })).toBe('#/rooms/2');
  expect(routeToHash({ page: 'bogus', accountIndex: null })).toBe('#/rooms');
});

// --- A3 URL sync, deep links, history navigation ----------------------------

test('navigation updates the URL hash and reload keeps the page', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page).toHaveURL(/#\/rooms$/);
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  await expect(page).toHaveURL(/#\/profiles$/);
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  await expect(page).toHaveURL(/#\/profiles$/);
  expect(errors).toEqual([]);
});

test('deep link to a room workbench opens it directly', async ({ page }) => {
  const errors = watchPageErrors(page);
  // A legacy #/accounts/2 link lands on the rooms workbench and normalises
  // to the canonical #/rooms/2 URL.
  await page.goto('/demo.html#/accounts/2');
  await expect(page.getByText('矿工阿明 的仪表盘')).toBeVisible();
  await expect(page).toHaveURL(/#\/rooms\/2$/);
  // Selecting another room updates the URL in place.
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  await expect(page).toHaveURL(/#\/rooms\/1$/);
  expect(errors).toEqual([]);
});

test('browser back and forward follow in-app navigation', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page).toHaveURL(/#\/rooms$/);
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  await page.getByRole('button', { name: '日志', exact: true }).first().click();
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();
  await expect(page).toHaveURL(/#\/console$/);

  await page.goBack();
  await expect(page).toHaveURL(/#\/profiles$/);
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL(/#\/rooms$/);
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.goForward();
  await expect(page).toHaveURL(/#\/profiles$/);
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('android back navigates history before leaving the app', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');
  await expect(page).toHaveURL(/#\/rooms$/);
  await page.getByRole('navigation').getByRole('button', { name: '日志', exact: true }).click();
  await expect(page).toHaveURL(/#\/console$/);
  await expect(page.getByRole('heading', { name: '日志', exact: true })).toBeVisible();
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();

  let handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(true);
  await expect(page).toHaveURL(/#\/rooms$/);
  await expect(page.getByRole('heading', { name: '房间' })).toBeVisible();

  // Open a room from a card, then go back to the rooms list.
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(page).toHaveURL(/#\/rooms\/1$/);
  await expect(page.getByRole('heading', { name: '方块小助手' })).toBeVisible();
  handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(true);
  await expect(page).toHaveURL(/#\/rooms$/);
  await expect(page.getByRole('heading', { name: '房间' })).toBeVisible();
  // No in-app history left: back is not consumed and the WebView may close.
  handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(false);
  expect(errors).toEqual([]);
});
