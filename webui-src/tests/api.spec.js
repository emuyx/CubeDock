import { test, expect } from '@playwright/test';

test('api rejects with TimeoutError when a request stalls', async ({ page }) => {
  await page.goto('/demo.html');
  const result = await page.evaluate(async () => {
    const original = window.fetch;
    window.fetch = () => new Promise(() => {});
    try {
      const { api } = await import('/src/api.js');
      await api('status', undefined, 'GET', { timeout: 60 });
      return 'resolved';
    } catch (failure) {
      return { name: failure.name, message: failure.message };
    } finally {
      window.fetch = original;
    }
  });
  expect(result).toEqual({ name: 'TimeoutError', message: '请求超时，请稍后重试' });
});

test('start-all button shows a busy label while the request is pending', async ({ page }) => {
  await page.goto('/demo.html');
  await page.evaluate(() => {
    const original = window.fetch;
    window.fetch = (...args) => new Promise(resolve => setTimeout(() => resolve(original(...args)), 600));
  });
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByRole('button', { name: '正在启动…' })).toBeVisible();
  await expect(page.getByRole('button', { name: /全部房间(在线|已启动)/ })).toBeVisible({ timeout: 10000 });
});
