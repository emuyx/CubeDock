import { test, expect } from '@playwright/test';
import { roomView } from '../src/roomView.js';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

test('room view carries the profile name for stopped accounts', () => {
  const view = roomView({
    accounts: [{ profile_id: 'a' }],
    rooms: [{ phase: 'stopped' }],
    config: { profiles: [{ id: 'a', name: 'A 方案' }] },
  });
  expect(view.stopped[0].profileName).toBe('A 方案');
});

test('the unified home shows one card per account with direct start and stop', async ({ page }) => {
  const errors = watchPageErrors(page);
  // Narrow screens keep the room card grid (desktop uses master-detail).
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html');
  await expect(page.getByText('0 / 3 在线')).toBeVisible();
  await expect(page.getByText('启动房间后，可在下方复制房间号。')).toBeVisible();

  // One 启动 button per stopped account card.
  const starts = page.getByRole('button', { name: '启动', exact: true });
  await expect(starts).toHaveCount(3);
  await starts.first().click();
  await expect(page.getByText('1 / 3 在线')).toBeVisible();
  await expect(page.getByText('按方案选择下方房间号，在「本地联机」中搜索。')).toBeVisible();
  await expect(page.getByRole('button', { name: '复制房间号', exact: true }).first()).toBeVisible();
  await expect(page.getByRole('button', { name: '分享房间二维码' })).toHaveCount(1);

  await page.getByRole('button', { name: '停止', exact: true }).first().click();
  await expect(page.getByText('0 / 3 在线')).toBeVisible();
  await expect(page.getByRole('button', { name: '启动', exact: true })).toHaveCount(3);
  expect(errors).toEqual([]);
});

test('abnormal rooms are pinned first on the home cards with their error hint', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => {
    const original = window.fetch;
    window.fetch = async (input, init) => {
      const response = await original(input, init);
      if (!String(input).includes('/api/status')) return response;
      const data = await response.json();
      if (data.rooms && data.rooms[1]) {
        data.rooms[1] = {
          ...data.rooms[1],
          phase: 'retrying',
          last_error: '模拟错误：上游不可达',
          error_stage: 'upstream',
          error_hint: '请检查后端服务器',
          retry_at: new Date(Date.now() + 5000).toISOString(),
          room_id: 0,
          connected_at: '',
        };
        data.phase = 'retrying';
      }
      return new Response(JSON.stringify(data), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });
    };
  });
  await page.getByRole('button', { name: '刷新', exact: true }).click();

  const home = page.getByTestId('page-content');
  await expect(home.getByText('异常 1')).toBeVisible();
  await expect(home.getByText('重试 1')).toBeVisible();
  await expect(home.getByText(/模拟错误：上游不可达/)).toBeVisible();
  await expect(home.getByText(/建议：请检查后端服务器/)).toBeVisible();

  // 矿工阿明 (account 1) is pinned before 方块小助手 (account 0): on the same
  // grid row that means to its left, otherwise above it.
  const retrying = home.getByText('矿工阿明').first();
  const stopped = home.getByText('方块小助手').first();
  const [retryBox, stoppedBox] = [await retrying.boundingBox(), await stopped.boundingBox()];
  const sameRow = Math.abs(retryBox.y - stoppedBox.y) < 1;
  expect(sameRow ? retryBox.x < stoppedBox.x : retryBox.y < stoppedBox.y).toBe(true);
  expect(errors).toEqual([]);
});
