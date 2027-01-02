import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A11: skip link, main landmark and aria-current --------------------------

test('skip link reveals on focus and jumps into the main content', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  const skip = page.getByRole('link', { name: '跳到主要内容' });
  // Hidden above the viewport until it receives keyboard focus.
  const before = await skip.boundingBox();
  expect(before.y).toBeLessThan(0);

  await page.keyboard.press('Tab');
  await expect(skip).toBeFocused();
  // The reveal transition slides it into view.
  await expect.poll(async () => (await skip.boundingBox())?.y ?? -1).toBeGreaterThanOrEqual(0);

  await page.keyboard.press('Enter');
  const main = page.getByRole('main');
  await expect(main).toBeFocused();
  // Sequential focus navigation continues inside the main region.
  await page.keyboard.press('Tab');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeFocused();
  expect(errors).toEqual([]);
});

test('navigation and the selected room expose aria-current', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  const sidebar = page.getByRole('complementary');
  const roomsNav = sidebar.getByRole('button', { name: '房间', exact: true });
  await expect(roomsNav).toHaveAttribute('aria-current', 'page');
  await sidebar.getByRole('button', { name: '配置方案', exact: true }).click();
  await expect(sidebar.getByRole('button', { name: '配置方案', exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(roomsNav).not.toHaveAttribute('aria-current', 'page');
  await roomsNav.click();
  await expect(roomsNav).toHaveAttribute('aria-current', 'page');
  // Selected room row in the master list.
  const row = page.getByRole('button', { name: '打开 方块小助手 的仪表盘' });
  await row.click();
  await expect(row).toHaveAttribute('aria-current', 'true');
  expect(errors).toEqual([]);
});

test('mobile bottom navigation marks the current tab', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');
  const nav = page.getByRole('navigation');
  await expect(nav.getByRole('button', { name: '房间', exact: true })).toHaveAttribute('aria-current', 'page');
  await nav.getByRole('button', { name: '日志', exact: true }).click();
  await expect(nav.getByRole('button', { name: '日志', exact: true })).toHaveAttribute('aria-current', 'page');
  await expect(nav.getByRole('button', { name: '房间', exact: true })).not.toHaveAttribute('aria-current', 'page');
  expect(errors).toEqual([]);
});
