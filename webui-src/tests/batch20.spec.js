import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- S3: multi-target transfer menu editor on the 提示页面 tab ---------------

test('transfer target list is edited, reordered and warns while auto transfer is on', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  const home = page.getByTestId('page-content');
  await expect(home.getByRole('button', { name: '本机转服', exact: true })).toBeVisible();
  await home
    .getByRole('button', { name: /创造服/ })
    .first()
    .click();
  await home.getByRole('tab', { name: '提示页面' }).click();

  // The demo transfer profile has two targets, edited as a list.
  const first = home.getByTestId('transfer-target-1');
  const second = home.getByTestId('transfer-target-2');
  await expect(first.getByLabel('目标 1 名称')).toHaveValue('生存服');
  await expect(first.getByLabel('目标 1 地址 (IP:端口)')).toHaveValue('127.0.0.1:19136');
  await expect(second.getByLabel('目标 2 名称')).toHaveValue('创造服');
  await expect(second.getByLabel('目标 2 地址 (IP:端口)')).toHaveValue('127.0.0.1:19137');

  // Auto transfer is on by default: the menu is ignored, shown as a hint.
  await expect(home.getByText(/不会显示转服目标菜单/)).toBeVisible();

  // Add a target and move it to the top.
  await home.getByRole('button', { name: '添加转服目标' }).click();
  const third = home.getByTestId('transfer-target-3');
  await third.getByLabel('目标 3 名称').fill('测试服');
  await third.getByLabel('目标 3 地址 (IP:端口)').fill('127.0.0.1:19150');
  await third.getByRole('button', { name: '上移目标 3' }).click();
  await home.getByTestId('transfer-target-2').getByRole('button', { name: '上移目标 2' }).click();
  await expect(home.getByTestId('transfer-target-1').getByLabel('目标 1 名称')).toHaveValue('测试服');
  await expect(home.getByTestId('transfer-target-2').getByLabel('目标 2 名称')).toHaveValue('生存服');

  // Delete the moved target; the original two entries remain in order.
  await home.getByTestId('transfer-target-1').getByRole('button', { name: '删除目标 1' }).click();
  await expect(home.getByTestId('transfer-target-3')).toHaveCount(0);
  await expect(home.getByTestId('transfer-target-1').getByLabel('目标 1 名称')).toHaveValue('生存服');
  await expect(home.getByTestId('transfer-target-2').getByLabel('目标 2 名称')).toHaveValue('创造服');

  // Turning auto transfer off shows the menu: the hint disappears and the
  // edited draft saves through the schema-driven form.
  await home.getByLabel('自动转服（不显示提示页面）').click();
  await expect(home.getByText(/不会显示转服目标菜单/)).toHaveCount(0);
  await page.getByRole('button', { name: '保存配置方案' }).click();
  await expect(page.locator('.cd-toast-stack').getByText('设置已保存', { exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});
