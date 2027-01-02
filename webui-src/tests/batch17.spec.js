import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A6 part 2: dashboard switches drawer and embedded diagnostics ----------

test('dashboard switches live in the 房间设置 drawer', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  await expect(page.getByText(/在线保活：未开启/)).toBeVisible();

  await page.getByRole('button', { name: '房间设置', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: '房间设置' });
  await expect(drawer).toBeVisible();
  // Auto-friend is only available while the room is online.
  const autoFriend = drawer.getByLabel('自动向房间成员发送好友申请');
  await expect(autoFriend).toBeDisabled();
  await expect(drawer.getByText('自动好友邀请只在房间在线时可开启。')).toBeVisible();
  // Keep-online toggles from the drawer and updates the overview summary.
  const keepOnline = drawer.getByLabel('保持账号在线（聊天/Presence）');
  await expect(keepOnline).not.toBeChecked();
  await keepOnline.click();
  await expect(page.getByText('已开启账号在线保活')).toBeVisible();
  await drawer.getByRole('button', { name: '关闭' }).click();
  await expect(drawer).toHaveCount(0);
  await expect(page.getByText(/在线保活：已开启/)).toBeVisible();
  expect(errors).toEqual([]);
});

test('dashboard diagnostics reuses the shared panel for the account profile', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  await page.getByRole('tab', { name: '资源包与诊断' }).click();
  const panel = page.getByRole('tabpanel');
  await expect(panel.getByRole('button', { name: '开始检测' })).toBeVisible();
  await panel.getByRole('button', { name: '开始检测' }).click();
  // The embedded panel runs for this account's profile (默认配置).
  await expect(panel.getByText('服务器可达 · 默认配置')).toBeVisible();
  await expect(panel.getByText(/检测时间/)).toBeVisible();
  // The embedded run is not stored as the page-level run.
  await page.getByRole('button', { name: '诊断', exact: true }).first().click();
  await expect(page).toHaveURL(/#\/diagnostics$/);
  const content = page.getByTestId('page-content');
  await expect(content.getByText('还没有运行检测')).toBeVisible();
  expect(errors).toEqual([]);
});
