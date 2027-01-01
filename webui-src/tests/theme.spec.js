import { test, expect } from '@playwright/test';

test('system theme follows prefers-color-scheme in the browser', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.goto('/demo.html');
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');

  await page.emulateMedia({ colorScheme: 'light' });
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');

  await page.emulateMedia({ colorScheme: 'dark' });
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
});

test('native system theme wins over WebView prefers-color-scheme in app mode', async ({ page }) => {
  await page.addInitScript(() => {
    window.CubeDockNative = {
      systemTheme: () => 'light',
      setTheme: (background, light) => {
        window.__lastTheme = { background, light };
      },
    };
  });
  await page.emulateMedia({ colorScheme: 'dark' });
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await expect(page.locator('html')).toHaveAttribute('data-theme', 'light');
  await expect.poll(() => page.evaluate(() => window.__lastTheme?.light)).toBe(true);
  await expect.poll(() => page.evaluate(() => typeof window.cubedockSystemThemeChanged)).toBe('function');

  await page.evaluate(() => window.cubedockSystemThemeChanged(false));
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'dark');
  await expect.poll(() => page.evaluate(() => window.__lastTheme?.light)).toBe(false);
});
