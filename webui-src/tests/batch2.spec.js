import { test, expect } from '@playwright/test';
import { api } from '../src/api.js';
import { roomView } from '../src/roomView.js';
import { PAGE_LABELS } from '../src/pages.js';
import { eventLevel } from '../src/util.js';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- C3: structured event levels -------------------------------------------

test('event level prefers the structured level and keeps the text fallback', () => {
  expect(eventLevel({ level: 'error', message: '普通消息' })).toBe('error');
  expect(eventLevel({ level: 'warn', message: '普通消息' })).toBe('warning');
  expect(eventLevel({ level: 'debug', message: '普通消息' })).toBe('debug');
  expect(eventLevel({ level: 'info', message: '连接失败' })).toBe('warning');
  expect(eventLevel({ level: 'info', message: '一切正常' })).toBe('info');
  expect(eventLevel('[DEBUG] 旧数据')).toBe('debug');
});

// --- D9 / C9: room view derived fields -------------------------------------

test('room view separates offline rooms and resolves effective room name and password', () => {
  const view = roomView({
    accounts: [{}, {}],
    rooms: [
      { phase: 'online', room_id: 111, profile_id: 'a', settings: { room_name: '在线新名', room_password: 'pass1' } },
      { phase: 'upstream_offline', room_id: 0, profile_id: 'a' },
    ],
    config: { profiles: [{ id: 'a', name: 'A', room_name: '方案房名', room_password: 'profile-pass' }] },
  });
  expect(view.online).toBe(1);
  expect(view.offline).toBe(1);
  expect(view.allOnline).toBe(false);
  expect(view.activeRooms[0].roomName).toBe('在线新名');
  expect(view.activeRooms[0].roomPassword).toBe('pass1');
  expect(view.activeRooms[1].roomName).toBe('方案房名');
  expect(view.activeRooms[1].roomPassword).toBe('profile-pass');
  expect(view.activeRooms[1].roomId).toBeNull();
});

// --- C4: structured API error codes ----------------------------------------

test('api carries structured error codes from failed responses', async () => {
  const originalFetch = globalThis.fetch;
  const originalWindow = globalThis.window;
  try {
    globalThis.window = { location: { pathname: '/login', search: '', replace() {} } };
    globalThis.fetch = async () =>
      new Response('获取 4399 验证码图片失败', { status: 400, headers: { 'X-Error-Code': 'captcha' } });
    await expect(api('session/4399-login', {})).rejects.toMatchObject({ code: 'captcha', status: 400 });
    globalThis.fetch = async () => new Response('请先登录管理页面', { status: 401 });
    await expect(api('status', undefined, 'GET')).rejects.toMatchObject({ code: 'unauthorized', status: 401 });
  } finally {
    globalThis.fetch = originalFetch;
    globalThis.window = originalWindow;
  }
});

// --- E8: shared page names --------------------------------------------------

test('page labels are shared across navigation', () => {
  expect(PAGE_LABELS.home).toBe('主页');
  expect(PAGE_LABELS.accounts).toBe('账号与房间');
  expect(PAGE_LABELS.console).toBe('控制台');
});

// --- C8: polling pauses while hidden, auto refresh persists ----------------

test('status polling pauses while hidden and resumes when visible', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => {
    window.__statusCalls = 0;
    const original = window.fetch;
    window.fetch = async (...args) => {
      if (String(args[0]).endsWith('/status')) window.__statusCalls += 1;
      return original(...args);
    };
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => window.__hidden === true });
    window.__hidden = true;
    document.dispatchEvent(new Event('visibilitychange'));
  });
  await page.waitForTimeout(300);
  const hiddenBaseline = await page.evaluate(() => window.__statusCalls);
  await page.waitForTimeout(2400);
  expect(await page.evaluate(() => window.__statusCalls)).toBe(hiddenBaseline);

  await page.evaluate(() => {
    window.__hidden = false;
    document.dispatchEvent(new Event('visibilitychange'));
  });
  await expect
    .poll(() => page.evaluate(() => window.__statusCalls), { timeout: 3000 })
    .toBeGreaterThan(hiddenBaseline);
  expect(errors).toEqual([]);
});

test('auto refresh off is persisted and still loads the status once', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.evaluate(() => localStorage.setItem('cubedock-auto-refresh', '0'));
  await page.reload();
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => {
    window.__statusCalls = 0;
    const original = window.fetch;
    window.fetch = async (...args) => {
      if (String(args[0]).endsWith('/status')) window.__statusCalls += 1;
      return original(...args);
    };
  });
  await page.waitForTimeout(2400);
  expect(await page.evaluate(() => window.__statusCalls)).toBe(0);

  await page.getByRole('button', { name: '刷新', exact: true }).click();
  await expect
    .poll(() => page.evaluate(() => window.__statusCalls), { timeout: 3000 })
    .toBeGreaterThan(0);
  expect(errors).toEqual([]);
});

// --- D4: failed start shows rollback guidance with a log shortcut ----------

test('a failed start-all shows rollback guidance with a log shortcut', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => {
    const original = window.fetch;
    window.fetch = async (input, init) => {
      if (String(input).endsWith('/api/start')) {
        return new Response('上游服务器不可达', {
          status: 400,
          headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        });
      }
      return original(input, init);
    };
  });
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('上游服务器不可达（已回滚本次启动的房间，详情见控制台日志）').first()).toBeVisible();
  await page.getByRole('button', { name: '查看日志' }).click();
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();
  expect(errors).toEqual([]);
});

// --- D6: bulk import keeps only failed lines for the next run --------------

test('bulk import retries only the failed lines', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '账号与房间', exact: true }).first().click();
  await page.evaluate(() => {
    window.__importCalls = [];
    window.__failLineB = true;
    const original = window.fetch;
    window.fetch = async (input, init) => {
      if (String(input).endsWith('/api/session/import')) {
        const body = JSON.parse((init && init.body) || '{}');
        window.__importCalls.push(body.sauth);
        if (body.sauth === 'line-B' && window.__failLineB) {
          return new Response('该会话无效', { status: 400, headers: { 'Content-Type': 'text/plain' } });
        }
      }
      return original(input, init);
    };
  });
  await page.getByRole('button', { name: '批量导入' }).click();
  const dialog = page.getByRole('dialog').filter({ hasText: '批量导入账号' });
  const textarea = dialog.locator('textarea');
  await textarea.fill('line-A\nline-B\nline-C');
  await dialog.getByRole('button', { name: '开始导入' }).click();
  await expect(dialog.getByText(/只会重试剩余的 1 条/)).toBeVisible();
  await expect(textarea).toHaveValue('line-B');
  expect(await page.evaluate(() => window.__importCalls)).toEqual(['line-A', 'line-B', 'line-C']);

  await page.evaluate(() => {
    window.__failLineB = false;
  });
  await dialog.getByRole('button', { name: '开始导入' }).click();
  await expect(dialog.getByRole('button', { name: '开始导入' })).toBeEnabled();
  await expect
    .poll(() => page.evaluate(() => window.__importCalls.length))
    .toBe(4);
  expect(await page.evaluate(() => window.__importCalls)).toEqual(['line-A', 'line-B', 'line-C', 'line-B']);
  expect(errors).toEqual([]);
});

// --- D7: invite dialog shows an error with retry instead of empty state -----

test('invite friends dialog shows an error with retry instead of an empty state', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.evaluate(() => {
    window.__failFriendList = true;
    const original = window.fetch;
    window.fetch = async (input, init) => {
      if (window.__failFriendList && String(input).includes('/api/friends/list')) {
        return new Response('读取好友列表失败：网络超时', {
          status: 400,
          headers: { 'Content-Type': 'text/plain; charset=utf-8' },
        });
      }
      return original(input, init);
    };
  });
  await page.getByRole('button', { name: '仪表盘' }).first().click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();
  await page.getByRole('button', { name: '邀请好友进房' }).click();
  const dialog = page.getByRole('dialog').filter({ hasText: '邀请好友进房' });
  await expect(dialog.getByText('读取好友列表失败：网络超时')).toBeVisible();
  await expect(dialog.getByText('没有读取到好友，或该账号暂未添加好友。')).toHaveCount(0);

  await page.evaluate(() => {
    window.__failFriendList = false;
  });
  await dialog.getByRole('button', { name: '重试' }).click();
  await expect(dialog.getByText('红石阿岚')).toBeVisible();
  await expect(dialog.getByText('读取好友列表失败：网络超时')).toHaveCount(0);
  expect(errors).toEqual([]);
});

// --- E5: explicit sheet presentation in the browser -------------------------

test('dialog presentation sheet opens as a bottom sheet in the browser', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '打开导航' }).click();
  await page.getByRole('button', { name: '账号与房间', exact: true }).click();
  await page.getByRole('button', { name: '添加网易账号' }).click();
  const paper = page.locator('.cd-dialog-paper-sheet');
  await expect(paper).toBeVisible();
  // Wait for the slide-up animation to finish before measuring.
  await page.waitForTimeout(500);
  const box = await paper.boundingBox();
  expect(box.y).toBeGreaterThan(100);
  expect(box.y + box.height).toBeGreaterThanOrEqual(840);
  expect(box.y + box.height).toBeLessThanOrEqual(846);
  expect(errors).toEqual([]);
});
