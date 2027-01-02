import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

test('the account dashboard is a tabbed workbench', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();

  const tabs = page.getByRole('tab');
  await expect(tabs.filter({ hasText: '概览' })).toHaveAttribute('aria-selected', 'true');
  await expect(tabs.filter({ hasText: '玩家与成员' })).toBeVisible();
  await expect(tabs.filter({ hasText: '资源包与诊断' })).toBeVisible();
  await expect(tabs.filter({ hasText: '日志' })).toBeVisible();
  // 概览 keeps the account controls; the keep-online / auto-friend switches
  // now live in the 房间设置 drawer.
  await expect(page.getByText('账号与房间开关')).toBeVisible();
  await page.getByRole('button', { name: '房间设置', exact: true }).click();
  const drawer = page.getByRole('dialog', { name: '房间设置' });
  await expect(drawer.getByText('保持账号在线（聊天/Presence）')).toBeVisible();
  await expect(drawer.getByText('自动向房间成员发送好友申请')).toBeVisible();
  await drawer.getByRole('button', { name: '关闭' }).click();
  await expect(drawer).toHaveCount(0);

  await tabs.filter({ hasText: '玩家与成员' }).click();
  const playersPanel = page.getByRole('tabpanel');
  await expect(playersPanel.getByText('房间玩家')).toBeVisible();
  await expect(playersPanel.getByText('玩家1-A')).toBeVisible({ timeout: 6000 });

  await tabs.filter({ hasText: '资源包与诊断' }).click();
  const diagnosticsPanel = page.getByRole('tabpanel');
  await expect(diagnosticsPanel.getByText('代理模式不使用本地资源包')).toBeVisible();
  // The tab reuses the shared DiagnosticsPanel embedded for this profile.
  await expect(diagnosticsPanel.getByText('运行诊断')).toBeVisible();
  await expect(diagnosticsPanel.getByRole('button', { name: '开始检测' })).toBeVisible();

  await tabs.filter({ hasText: '日志' }).click();
  const logPanel = page.getByRole('tabpanel');
  await expect(logPanel.getByPlaceholder('搜索日志')).toBeVisible();
  await expect(logPanel.getByText(/房间已上线/).first()).toBeVisible();
  // The embedded log tab reuses LogsPanel without its console command input.
  await expect(logPanel.getByPlaceholder('输入命令，help 查看帮助')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('the room workbench keeps the players view after the sidebar list is gone', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  // The sidebar is navigation only: the per-room players dialog is gone.
  await expect(page.getByRole('complementary').getByRole('button', { name: '管理玩家' })).toHaveCount(0);
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await page.getByRole('tab', { name: '玩家与成员' }).click();
  const playersPanel = page.getByRole('tabpanel');
  await expect(playersPanel.getByText('玩家1-A')).toBeVisible({ timeout: 6000 });
  await playersPanel.getByRole('tab', { name: /网易房间成员/ }).click();
  await expect(playersPanel.getByText(/当前没有网易房间成员|等待中的玩家/)).toBeVisible();
  expect(errors).toEqual([]);
});
