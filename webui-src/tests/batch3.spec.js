import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- E2: dialogs and the navigation drawer expose accessible names ----------

test('dialogs are named by their titles', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');

  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.getByRole('button', { name: '停止全部房间' }).click();
  await expect(page.getByRole('dialog', { name: '停止全部房间' })).toBeVisible();
  await page.getByRole('dialog', { name: '停止全部房间' }).getByRole('button', { name: '取消' }).click();

  await page.getByText('方块小助手').first().click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  await page.getByRole('button', { name: '账号社交' }).click();
  await expect(page.getByRole('dialog', { name: '账号社交' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('the navigation drawer has an accessible name', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '打开导航' }).click();
  await expect(page.getByRole('dialog', { name: '导航菜单' })).toBeVisible();
  expect(errors).toEqual([]);
});

// --- E3: tabs keyboard navigation and tabpanel linkage ----------------------

test('tabs support arrow keys, roving tabindex and linked tab panels', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '全局设置', exact: true }).first().click();

  const tabs = page.getByRole('tab');
  const general = tabs.filter({ hasText: '常规' });
  const appearance = tabs.filter({ hasText: '外观' });
  const backup = tabs.filter({ hasText: '备份' });
  await expect(general).toHaveAttribute('aria-selected', 'true');
  await expect(general).toHaveAttribute('tabindex', '0');
  await expect(appearance).toHaveAttribute('tabindex', '-1');

  await general.focus();
  await page.keyboard.press('ArrowRight');
  await expect(appearance).toHaveAttribute('aria-selected', 'true');
  await expect(appearance).toBeFocused();
  await expect(appearance).toHaveAttribute('tabindex', '0');
  await expect(general).toHaveAttribute('tabindex', '-1');

  const panel = page.getByRole('tabpanel');
  await expect(panel).toBeVisible();
  const controls = await appearance.getAttribute('aria-controls');
  const tabId = await appearance.getAttribute('id');
  await expect(panel).toHaveAttribute('id', controls);
  await expect(panel).toHaveAttribute('aria-labelledby', tabId);

  await page.keyboard.press('End');
  await expect(backup).toBeFocused();
  await expect(backup).toHaveAttribute('aria-selected', 'true');
  await page.keyboard.press('Home');
  await expect(general).toBeFocused();
  await expect(general).toHaveAttribute('aria-selected', 'true');
  expect(errors).toEqual([]);
});

// --- E4: accessible names for copy buttons and sliders ----------------------

test('copy buttons and profile sliders expose accessible names', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();

  await page.getByRole('button', { name: '账号与房间', exact: true }).first().click();
  await expect(page.getByRole('heading', { name: '网易账号与房间' })).toBeVisible();
  await expect(page.getByRole('button', { name: '复制房间号', exact: true }).first()).toBeVisible();

  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  await page.getByRole('tab', { name: '房间' }).click();
  await expect(page.getByRole('slider', { name: '房间总人数（含 CubeDock）' })).toBeVisible();
  await expect(page.getByRole('slider', { name: '准入等级' })).toBeVisible();

  await page.getByRole('button', { name: '主页', exact: true }).first().click();
  await page.getByRole('button', { name: '仪表盘' }).first().click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  await expect(page.getByRole('button', { name: '复制房间号', exact: true }).first()).toBeVisible();
  expect(errors).toEqual([]);
});

// --- E6: account rows are keyboard reachable --------------------------------

test('the sidebar account row opens the dashboard with the keyboard', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  const sidebar = page.getByRole('complementary');
  const opener = sidebar.getByRole('button', { name: '打开 方块小助手 的仪表盘' });
  await expect(opener).toBeVisible();
  await opener.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  expect(errors).toEqual([]);
});

test('the mobile account card header opens the dashboard with the keyboard', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '打开导航' }).click();
  await page.getByRole('dialog', { name: '导航菜单' }).getByRole('button', { name: '账号与房间', exact: true }).click();
  await expect(page.getByRole('dialog', { name: '导航菜单' })).toHaveCount(0);
  await page.waitForFunction(
    () => !document.querySelector('[data-testid="page-content"]')?.hasAttribute('data-slide-active'),
  );
  const opener = page.getByRole('button', { name: '打开 方块小助手 的仪表盘' });
  await expect(opener).toBeVisible();
  await opener.focus();
  await page.keyboard.press('Enter');
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  expect(errors).toEqual([]);
});

// --- C6: dashboard closes when the account list changes ---------------------

test('an open dashboard closes when its account is removed by another client', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '仪表盘' }).first().click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  await page.waitForFunction(
    () => !document.querySelector('[data-testid="page-content"]')?.hasAttribute('data-slide-active'),
  );

  // Simulate another console/CLI removing the first account (index 0 is now a
  // different account: uid 10002 instead of 10001).
  await page.evaluate(async () => {
    const response = await window.fetch('/api/account/remove', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ index: 0 }),
    });
    if (!response.ok) throw new Error('remove failed');
  });
  await page.getByRole('button', { name: '刷新', exact: true }).click();
  await expect(page.getByText('账号列表已变化，已返回')).toBeVisible();
  await expect(page.getByText('方块小助手 的仪表盘')).toHaveCount(0);
  expect(errors).toEqual([]);
});
