import { test, expect } from '@playwright/test';
import { parseLocation, routeToHash } from '../src/hashRoute.js';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A3 hash route helpers --------------------------------------------------

test('hash route helpers parse pages and dashboards', () => {
  expect(parseLocation('')).toEqual({ page: 'home', accountIndex: null });
  expect(parseLocation('#/')).toEqual({ page: 'home', accountIndex: null });
  expect(parseLocation('#/profiles')).toEqual({ page: 'profiles', accountIndex: null });
  expect(parseLocation('#/accounts')).toEqual({ page: 'accounts', accountIndex: null });
  expect(parseLocation('#/accounts/2')).toEqual({ page: 'accounts', accountIndex: 1 });
  expect(parseLocation('#/accounts/1/extra')).toEqual({ page: 'accounts', accountIndex: 0 });
  expect(parseLocation('#/accounts/abc')).toEqual({ page: 'accounts', accountIndex: null });
  expect(parseLocation('#/accounts/0')).toEqual({ page: 'accounts', accountIndex: null });
  expect(parseLocation('#/nope')).toEqual({ page: 'home', accountIndex: null });
  expect(routeToHash({ page: 'profiles', accountIndex: null })).toBe('#/profiles');
  expect(routeToHash({ page: 'home', accountIndex: null })).toBe('#/home');
  expect(routeToHash({ page: 'profiles', accountIndex: 1 })).toBe('#/accounts/2');
  expect(routeToHash({ page: 'bogus', accountIndex: null })).toBe('#/home');
});

// --- A3 URL sync, deep links, history navigation ----------------------------

test('navigation updates the URL hash and reload keeps the page', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page).toHaveURL(/#\/home$/);
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  await expect(page).toHaveURL(/#\/profiles$/);
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  await expect(page).toHaveURL(/#\/profiles$/);
  expect(errors).toEqual([]);
});

test('deep link to an account dashboard opens it directly', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html#/accounts/2');
  await expect(page.getByText('矿工阿明 的仪表盘')).toBeVisible();
  await expect(page).toHaveURL(/#\/accounts\/2$/);
  // Closing a deep-linked dashboard falls back to the accounts page.
  await page.getByRole('button', { name: '返回' }).click();
  await expect(page.getByRole('heading', { name: '网易账号与房间' })).toBeVisible();
  await expect(page).toHaveURL(/#\/accounts$/);
  expect(errors).toEqual([]);
});

test('browser back and forward follow in-app navigation', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page).toHaveURL(/#\/home$/);
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  await page.getByRole('button', { name: '控制台', exact: true }).first().click();
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();
  await expect(page).toHaveURL(/#\/console$/);

  await page.goBack();
  await expect(page).toHaveURL(/#\/profiles$/);
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  await page.goBack();
  await expect(page).toHaveURL(/#\/home$/);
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
  await expect(page).toHaveURL(/#\/home$/);
  await page.getByRole('navigation').getByRole('button', { name: '账号与房间', exact: true }).click();
  await expect(page).toHaveURL(/#\/accounts$/);
  await expect(page.getByRole('heading', { name: '账号与房间', exact: true })).toBeVisible();

  let handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(true);
  await expect(page).toHaveURL(/#\/home$/);
  await expect(page.getByRole('heading', { name: '主页' })).toBeVisible();

  // Open a dashboard from a home card, then go back to the home page.
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(page).toHaveURL(/#\/accounts\/1$/);
  await expect(page.getByRole('heading', { name: '方块小助手' })).toBeVisible();
  handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(true);
  await expect(page).toHaveURL(/#\/home$/);
  await expect(page.getByRole('heading', { name: '主页' })).toBeVisible();
  // No in-app history left: back is not consumed and the WebView may close.
  handled = await page.evaluate(() => window.cubedockHandleBack());
  expect(handled).toBe(false);
  expect(errors).toEqual([]);
});
