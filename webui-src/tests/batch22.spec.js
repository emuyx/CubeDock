import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// Round-3 walkthrough follow-up: while a room is still starting the friend
// list endpoint answers 200 with available=false instead of a 400 that shows
// up as a red console error. The invite dialog must explain that and allow
// retrying instead of pretending the account has no friends.
test('invite dialog explains an unavailable social session', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.evaluate(() => {
    window.__friendsAvailable = false;
    const original = window.fetch;
    window.fetch = async (input, init) => {
      if (String(input).includes('/api/friends/list') && window.__friendsAvailable === false) {
        return new Response(JSON.stringify({ friends: [], available: false }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return original(input, init);
    };
  });
  await page.getByRole('button', { name: '仪表盘' }).first().click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  await page.getByRole('button', { name: '邀请好友进房' }).click();
  const dialog = page.getByRole('dialog').filter({ hasText: '邀请好友进房' });
  await expect(dialog.getByText('房间尚未就绪或社交会话不可用，请稍后重试')).toBeVisible();
  await expect(dialog.getByText('没有读取到好友，或该账号暂未添加好友。')).toHaveCount(0);

  await page.evaluate(() => {
    window.__friendsAvailable = true;
  });
  await dialog.getByRole('button', { name: '重试' }).click();
  await expect(dialog.getByText('红石阿岚')).toBeVisible();
  expect(errors).toEqual([]);
});
