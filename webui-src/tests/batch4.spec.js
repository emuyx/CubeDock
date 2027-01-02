import { test, expect } from '@playwright/test';
import { eventsEqual, jsonEqual } from '../src/serverStore.js';
import { homeView } from '../src/roomView.js';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A2 store helpers -------------------------------------------------------

test('store equality helpers keep unchanged slices stable', () => {
  expect(jsonEqual({ a: 1, b: [1, 2] }, { a: 1, b: [1, 2] })).toBe(true);
  expect(jsonEqual({ a: 1 }, { a: 2 })).toBe(false);
  expect(jsonEqual(null, {})).toBe(false);
  expect(
    eventsEqual(
      [
        { seq: 1, message: 'a' },
        { seq: 2, message: 'b' },
      ],
      [
        { seq: 1, message: 'a' },
        { seq: 2, message: 'b' },
      ],
    ),
  ).toBe(true);
  expect(eventsEqual([{ seq: 1 }], [{ seq: 2 }])).toBe(false);
  expect(
    eventsEqual([{ time: '1', source: '系统', message: 'm' }], [{ time: '1', source: '系统', message: 'm' }]),
  ).toBe(true);
  expect(
    eventsEqual([{ time: '1', source: '系统', message: 'm' }], [{ time: '1', source: '系统', message: 'n' }]),
  ).toBe(false);
});

test('home view aggregates the summary fields for the store selector', () => {
  const view = homeView({
    accounts: [{}, {}],
    rooms: [
      { phase: 'online', room_id: 5 },
      { phase: 'retrying', retry_at: '2027-01-02T00:00:00Z' },
    ],
    events: [],
    config: { profiles: [] },
    phase: 'online',
    running: true,
    players: 2,
    connected_at: 't0',
    retry_at: '',
    last_error: '',
    error_stage: '',
    error_hint: '',
  });
  expect(view.running).toBe(true);
  expect(view.players).toBe(2);
  expect(view.online).toBe(1);
  expect(view.connectedAt).toBe('t0');
  expect(view.retryAt).toBe('');
  expect(view.phase).toBe('online');
});

// --- A2 connection banner and failure backoff --------------------------------

test('a status failure shows the connection banner and manual retry recovers', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => {
    window.__failStatus = true;
    const original = window.fetch;
    window.fetch = async (input, init) => {
      if (window.__failStatus && String(input).includes('/api/status')) {
        return new Response('服务器错误', { status: 500, headers: { 'Content-Type': 'text/plain' } });
      }
      return original(input, init);
    };
  });
  const banner = page.locator('.cd-connection-banner');
  await expect(banner).toBeVisible({ timeout: 6000 });
  await expect(banner).toContainText('连接中断，重试中…');
  await expect(banner).toContainText('服务器错误');
  // The cached dashboard stays usable while disconnected.
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();

  await page.evaluate(() => {
    window.__failStatus = false;
  });
  await banner.getByRole('button', { name: '立即重试' }).click();
  await expect(banner).toHaveCount(0);
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  expect(errors).toEqual([]);
});

test('failed polling backs off instead of retrying every two seconds', async ({ page }) => {
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => {
    window.__statusCalls = 0;
    const original = window.fetch;
    window.fetch = async (input, init) => {
      if (String(input).includes('/api/status')) {
        window.__statusCalls += 1;
        return new Response('服务器错误', { status: 500, headers: { 'Content-Type': 'text/plain' } });
      }
      return original(input, init);
    };
  });
  const banner = page.locator('.cd-connection-banner');
  await expect(banner).toBeVisible({ timeout: 6000 });
  const afterFirstFailure = await page.evaluate(() => window.__statusCalls);
  // One failure schedules the next retry 4 seconds later; a fixed 2-second
  // poll would have fired at least once within this window. The 1-second
  // margin below the retry delay keeps the check stable under load.
  await page.waitForTimeout(3000);
  expect(await page.evaluate(() => window.__statusCalls)).toBe(afterFirstFailure);
  await expect(banner).toBeVisible();
});
