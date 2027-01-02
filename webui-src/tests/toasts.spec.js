import { test, expect } from '@playwright/test';

test('error toast stays until dismissed and offers a copy button', async ({ page }) => {
  await page.goto('/demo.html');
  await page.evaluate(() => {
    const original = window.fetch;
    window.fetch = (url, init) => {
      if (String(url).includes('/api/start')) {
        return Promise.resolve(new Response('演示失败：无法启动', { status: 400 }));
      }
      return original(url, init);
    };
  });
  await page.getByRole('button', { name: '启动全部房间' }).click();

  const alert = page.locator('.cd-toast-stack').getByRole('alert').filter({ hasText: '演示失败：无法启动' });
  await expect(alert).toBeVisible();
  await expect(alert.getByRole('button', { name: '复制' })).toBeVisible();

  await page.waitForTimeout(4800);
  await expect(alert).toBeVisible();

  await alert.getByRole('button', { name: '关闭' }).click();
  await expect(alert).toHaveCount(0);
});
