import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- §2: console/privacy defaults on the global settings page ---------------

test('global settings expose the loopback-only console switch', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '全局设置', exact: true }).first().click();

  const lan = page.getByLabel('允许局域网访问控制台');
  await expect(lan).not.toBeChecked();
  await expect(page.getByText(/默认关闭：控制台只监听 127\.0\.0\.1/)).toBeVisible();

  await lan.click();
  await expect(lan).toBeChecked();
  await page.getByRole('button', { name: '保存设置' }).click();
  await expect(page.locator('.cd-toast-stack').getByText('设置已保存', { exact: true })).toBeVisible();

  // The shared config form keeps the saved value after navigating away.
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  await page.getByRole('button', { name: '全局设置', exact: true }).first().click();
  await expect(page.getByLabel('允许局域网访问控制台')).toBeChecked();
  expect(errors).toEqual([]);
});

test('backup options keep room password and PII off by default', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '全局设置', exact: true }).first().click();
  await page.getByRole('tab', { name: '备份' }).click();

  await expect(page.getByLabel('备份包含房间密码')).not.toBeChecked();
  await expect(page.getByLabel('备份包含账号邮箱与 UID（不脱敏）')).not.toBeChecked();
  await expect(page.getByText(/默认隐去账号邮箱、UID、头像与备注/)).toBeVisible();

  await page.getByLabel('备份包含账号邮箱与 UID（不脱敏）').click();
  await expect(page.getByLabel('备份包含账号邮箱与 UID（不脱敏）')).toBeChecked();
  expect(errors).toEqual([]);
});
