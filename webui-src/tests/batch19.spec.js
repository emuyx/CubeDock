import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- S1 player observation snapshot & S2 player history directory -----------

test('player snapshot shows device, connection kind and idle time', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await page.getByRole('tab', { name: '玩家与成员' }).click();
  const panel = page.getByRole('tabpanel');
  await expect(panel.getByText('玩家1-A')).toBeVisible({ timeout: 6000 });
  await expect(panel.getByText(/Android Pixel 8 · v1\.21\.130 · 连接 NAT 直连 · 空闲 3 秒/).first()).toBeVisible();
  expect(errors).toEqual([]);
});

test('player directory dialog searches by former name and IP prefix', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await page.getByRole('tab', { name: '玩家与成员' }).click();
  const panel = page.getByRole('tabpanel');
  await expect(panel.getByText('玩家1-A')).toBeVisible({ timeout: 6000 });

  await panel.getByRole('button', { name: '玩家档案', exact: true }).click();
  const dialog = page.getByRole('dialog', { name: '玩家档案' });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText('曾用名 老玩家A')).toBeVisible();
  await expect(dialog.getByText('来源 203.0.113.20')).toBeVisible();
  await expect(dialog.getByText('设备 a1b2c3d4e5f6')).toBeVisible();
  await expect(dialog.getByText('玩家2-A')).toBeVisible();

  const search = dialog.getByLabel('搜索 UID / 昵称 / 曾用名 / IP 前缀');
  await search.fill('老玩家');
  await dialog.getByRole('button', { name: '搜索', exact: true }).click();
  await expect(dialog.getByText('玩家1-A')).toBeVisible();
  await expect(dialog.getByText('玩家2-A')).toHaveCount(0);

  await search.fill('198.51.100');
  await dialog.getByRole('button', { name: '搜索', exact: true }).click();
  await expect(dialog.getByText('玩家2-A')).toBeVisible();
  await expect(dialog.getByText('玩家1-A')).toHaveCount(0);

  // Clearing asks for confirmation and empties the directory.
  await dialog.getByRole('button', { name: '清空档案' }).click();
  const confirmDialog = page.getByRole('dialog', { name: '清空玩家档案' });
  await expect(confirmDialog).toBeVisible();
  await confirmDialog.getByRole('button', { name: '清空', exact: true }).click();
  await expect(dialog.getByText('没有匹配的玩家档案。')).toBeVisible();
  expect(errors).toEqual([]);
});
