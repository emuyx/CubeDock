import { test, expect } from '@playwright/test';
import { roomView } from '../src/roomView.js';

test('room view preserves account positions and excludes stale numbers', () => {
  const { activeRooms, stopped, online } = roomView({
    accounts: [{}, {}, { profile_id: 'a' }],
    rooms: [
      { phase: 'stopped' },
      { phase: 'starting', room_id: 100, profile_id: 'missing' },
      { phase: 'online', room_id: 200, profile_id: 'b' },
    ],
    config: {
      profiles: [
        { id: 'a', name: 'A' },
        { id: 'b', name: 'B' },
      ],
    },
  });
  expect(stopped.map(row => row.index)).toEqual([0]);
  expect(activeRooms.map(row => [row.index, row.roomId, row.profileName])).toEqual([
    [1, null, '方案未知'],
    [2, 200, 'B'],
  ]);
  expect(online).toBe(1);
});

for (const [width, app] of [
  [1440, false],
  [320, false],
  [390, true],
  [320, true],
]) {
  test('room sharing ' + width + (app ? ' app' : ' web'), async ({ page }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.goto('/demo.html' + (app ? '?app=1' : ''));
    await page.getByRole('button', { name: '启动全部房间' }).click();
    await expect(page.getByText('3 / 3 在线')).toBeVisible();
    await expect(page.getByText(/同一个世界/)).toHaveCount(0);
    await expect(page.getByText('账号仪表盘')).toHaveCount(0);
    await expect(page.getByText(/按方案选择/)).toBeVisible();
    if (width === 1440) {
      // Desktop master-detail: the QR action lives in the selected room's workbench.
      await expect(page.getByRole('button', { name: '分享房间二维码' })).toHaveCount(0);
      await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
      await expect(page.getByRole('button', { name: '分享房间二维码' })).toHaveCount(1);
    } else {
      await expect(page.getByRole('button', { name: '分享房间二维码' })).toHaveCount(3);
    }
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(1);
  });
}

test('edits during a pending save survive the refresh', async ({ page }) => {
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  const field = page.locator('input[value="默认配置"]').first();
  await expect(field).toBeVisible();
  const input = await field.elementHandle();
  await input.fill('修改一');
  await page.evaluate(() => {
    const original = window.fetch;
    window.fetch = async (...args) => {
      if (String(args[0]).endsWith('/config'))
        await new Promise(resolve => {
          window.releaseSave = resolve;
        });
      return original(...args);
    };
  });
  await page.getByRole('button', { name: '保存配置方案' }).click();
  await page.waitForFunction(() => !!window.releaseSave);
  await input.fill('修改二');
  await page.evaluate(() => window.releaseSave());
  await expect(page.getByText(/后续修改尚未保存/)).toBeVisible();
  await expect(page.locator('input[value="修改二"]')).toBeVisible();
  await expect(page.getByRole('button', { name: '保存配置方案' })).toBeEnabled();
});

test('a late status response cannot undo a newer refresh', async ({ page }) => {
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => {
    const original = window.fetch;
    let held = false;
    window.fetch = async (...args) => {
      if (held || !String(args[0]).endsWith('/status')) return original(...args);
      held = true;
      const response = await original(...args);
      await new Promise(resolve => {
        window.resumeStatus = resolve;
      });
      window.oldStatusReturned = true;
      return response;
    };
  });
  await page.getByRole('button', { name: '刷新', exact: true }).click();
  await page.waitForFunction(() => !!window.resumeStatus);
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.evaluate(() => window.resumeStatus());
  await page.waitForFunction(() => window.oldStatusReturned);
  await expect(page.getByRole('button', { name: '刷新', exact: true })).toBeEnabled();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
});
