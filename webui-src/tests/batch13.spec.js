import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A1: room-centric information architecture ------------------------------

test('desktop sidebar converges to six navigation entries and no room list', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  const sidebar = page.getByRole('complementary');
  for (const label of ['房间', '配置方案', '组件中心', '日志', '诊断', '全局设置']) {
    await expect(sidebar.getByRole('button', { name: label, exact: true })).toHaveCount(1);
  }
  await expect(sidebar.getByRole('button', { name: '主页', exact: true })).toHaveCount(0);
  await expect(sidebar.getByRole('button', { name: '账号与房间', exact: true })).toHaveCount(0);
  await expect(sidebar.getByRole('button', { name: '控制台', exact: true })).toHaveCount(0);
  await expect(sidebar.getByRole('button', { name: '常见问题', exact: true })).toHaveCount(0);
  await expect(sidebar.getByText('我的房间')).toHaveCount(0);
  await expect(sidebar.getByRole('button', { name: /打开 .* 的仪表盘/ })).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('desktop rooms page is a master-detail workbench', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto('/demo.html');
  const content = page.getByTestId('page-content');
  // Right column starts with a placeholder until a room is selected.
  await expect(content.getByText('在左侧选择一个房间查看工作台。')).toBeVisible();
  // The master list shows one row per account.
  await expect(content.getByRole('button', { name: /^打开 .* 的仪表盘$/ })).toHaveCount(3);

  await content.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(content.getByRole('heading', { name: '方块小助手 的仪表盘' })).toBeVisible();
  // The workbench is embedded: no back button, the room header stays.
  await expect(content.getByRole('button', { name: '返回', exact: true })).toHaveCount(0);
  await expect(content.getByText('本地联机房间')).toBeVisible();
  await expect(content.getByText('房间未启动')).toBeVisible();

  // Search narrows the master list.
  const search = content.getByPlaceholder('搜索游戏名 / 邮箱 / 房间号');
  await search.fill('矿工');
  await expect(content.getByRole('button', { name: /^打开 .* 的仪表盘$/ })).toHaveCount(1);
  await expect(content.getByRole('button', { name: '打开 矿工阿明 的仪表盘' })).toBeVisible();
  await search.fill('');
  await expect(content.getByRole('button', { name: /^打开 .* 的仪表盘$/ })).toHaveCount(3);
  // Filter chips and the visible/total counter stay on the master list.
  await content.getByRole('button', { name: '未运行', exact: true }).click();
  await expect(content.getByText('显示 3 / 3')).toBeVisible();
  expect(errors).toEqual([]);
});

test('account actions live in the workbench overview tab', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto('/demo.html');
  const content = page.getByTestId('page-content');
  await content.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(content.getByRole('heading', { name: '方块小助手 的仪表盘' })).toBeVisible();

  // The overview tab carries the account block: info + 更新登录 / 移除账号.
  await expect(content.getByText('网易账号', { exact: true })).toBeVisible();
  await expect(content.getByRole('button', { name: '更新登录' })).toBeVisible();
  await expect(content.getByRole('button', { name: '移除账号' })).toBeVisible();

  // 更新登录 opens the login dialog for this room.
  await content.getByRole('button', { name: '更新登录' }).click();
  const dialog = page.getByRole('dialog').filter({ hasText: '更新房间 1 的登录' });
  await expect(dialog).toBeVisible();
  await dialog.getByRole('button', { name: '关闭' }).click();
  await expect(dialog).toHaveCount(0);

  // Removing the selected account closes the workbench and keeps the list.
  await content.getByRole('button', { name: '移除账号' }).click();
  const confirm = page.getByRole('dialog', { name: '移除网易账号' });
  await confirm.getByRole('button', { name: '移除账号' }).click();
  await expect(page.getByText('账号已移除')).toBeVisible();
  await expect(page.getByText('账号列表已变化，已返回')).toBeVisible();
  await expect(content.getByText('方块小助手 的仪表盘')).toHaveCount(0);
  await expect(content.getByText('在左侧选择一个房间查看工作台。')).toBeVisible();
  await expect(content.getByRole('button', { name: /^打开 .* 的仪表盘$/ })).toHaveCount(2);
  expect(errors).toEqual([]);
});

test('mobile bottom navigation has rooms, logs and more', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');
  const nav = page.getByRole('navigation');
  await expect(nav.getByRole('button')).toHaveCount(3);
  await expect(nav.getByRole('button', { name: '房间', exact: true })).toBeVisible();
  await expect(nav.getByRole('button', { name: '日志', exact: true })).toBeVisible();
  await expect(nav.getByRole('button', { name: '更多', exact: true })).toBeVisible();
  // 常见问题 moved into the settings tabs (设置 → 常见问题).
  await nav.getByRole('button', { name: '更多', exact: true }).click();
  await page.getByRole('button', { name: '全局设置', exact: true }).click();
  await page.getByRole('tab', { name: '常见问题' }).click();
  await expect(page.getByText('开始之前，我需要准备什么？')).toBeVisible();
  expect(errors).toEqual([]);
});
