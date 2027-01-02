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
  await page.getByRole('button', { name: '仪表盘' }).first().click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();

  const tabs = page.getByRole('tab');
  await expect(tabs.filter({ hasText: '概览' })).toHaveAttribute('aria-selected', 'true');
  await expect(tabs.filter({ hasText: '玩家与成员' })).toBeVisible();
  await expect(tabs.filter({ hasText: '资源包与诊断' })).toBeVisible();
  await expect(tabs.filter({ hasText: '日志' })).toBeVisible();
  // 概览 keeps the account controls.
  await expect(page.getByText('保持账号在线（聊天/Presence）')).toBeVisible();

  await tabs.filter({ hasText: '玩家与成员' }).click();
  const playersPanel = page.getByRole('tabpanel');
  await expect(playersPanel.getByText('房间玩家')).toBeVisible();
  await expect(playersPanel.getByText('玩家1-A')).toBeVisible({ timeout: 6000 });

  await tabs.filter({ hasText: '资源包与诊断' }).click();
  const diagnosticsPanel = page.getByRole('tabpanel');
  await expect(diagnosticsPanel.getByText('代理模式不使用本地资源包')).toBeVisible();
  await expect(diagnosticsPanel.getByText('运行诊断').or(diagnosticsPanel.getByRole('button', { name: '运行诊断' }))).toBeVisible();

  await tabs.filter({ hasText: '日志' }).click();
  const logPanel = page.getByRole('tabpanel');
  await expect(logPanel.getByPlaceholder('搜索日志')).toBeVisible();
  await expect(logPanel.getByText(/房间已上线/).first()).toBeVisible();
  // The embedded log tab reuses LogsPanel without its console command input.
  await expect(logPanel.getByPlaceholder('输入命令，help 查看帮助')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('the shared players dialog still opens from the sidebar', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.getByRole('complementary').getByRole('button', { name: '管理玩家' }).first().click();
  const dialog = page.getByRole('dialog', { name: /的玩家/ });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText('玩家1-A')).toBeVisible({ timeout: 6000 });
  await dialog.getByRole('tab', { name: /网易房间成员/ }).click();
  await expect(dialog.getByText(/当前没有网易房间成员|等待中的玩家/)).toBeVisible();
  expect(errors).toEqual([]);
});
