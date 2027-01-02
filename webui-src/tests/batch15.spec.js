import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A10: first-run checklist on the rooms page ------------------------------

test('first-run checklist tracks setup steps, remembers collapse and hides when complete', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  const content = page.getByTestId('page-content');
  await expect(content.getByText('入门检查清单')).toBeVisible();
  // Demo: profile and accounts are ready; preflight and start remain.
  await expect(content.getByText('2 / 4 已完成')).toBeVisible();
  await expect(content.getByRole('button', { name: '去预检' })).toBeVisible();
  await expect(content.getByRole('button', { name: '启动房间' })).toBeVisible();

  // Collapsing hides the steps and is remembered across reloads.
  await content.getByRole('button', { name: '收起' }).click();
  await expect(content.getByText('配置连接方案')).toHaveCount(0);
  await page.reload();
  await expect(content.getByText('入门检查清单')).toBeVisible();
  await expect(content.getByRole('button', { name: '展开' })).toBeVisible();
  await expect(content.getByText('配置连接方案')).toHaveCount(0);
  await content.getByRole('button', { name: '展开' }).click();
  await expect(content.getByText('配置连接方案')).toBeVisible();

  // Running diagnostics ticks the preflight step.
  await content.getByRole('button', { name: '去预检' }).click();
  await expect(page).toHaveURL(/#\/diagnostics$/);
  await page.getByRole('button', { name: '开始检测' }).click();
  await expect(content.getByText(/检测时间/)).toBeVisible();
  await page.getByRole('button', { name: '房间', exact: true }).first().click();
  await expect(page).toHaveURL(/#\/rooms$/);
  await expect(content.getByText('3 / 4 已完成')).toBeVisible();

  // Starting from the checklist completes the last step and hides the card.
  await content.getByRole('button', { name: '启动房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await expect(content.getByText('入门检查清单')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('diagnostics page no longer hosts the setup wizard entry', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '诊断', exact: true }).first().click();
  await expect(page).toHaveURL(/#\/diagnostics$/);
  const content = page.getByTestId('page-content');
  await expect(content.getByText('还没有运行检测')).toBeVisible();
  await expect(content.getByRole('button', { name: '开始检测' })).toBeVisible();
  // The wizard shortcut lives in the rooms checklist, not on the diagnostics page.
  await expect(content.getByRole('button', { name: /重新打开首次设置/ })).toHaveCount(0);
  expect(errors).toEqual([]);
});
