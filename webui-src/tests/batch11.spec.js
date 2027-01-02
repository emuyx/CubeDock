import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

test('limbo and packs tabs are rendered from the schema', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  const home = page.getByTestId('page-content');
  // Wait for the schema-driven template row, then pick the transfer profile.
  await expect(home.getByRole('button', { name: '本机转服', exact: true })).toBeVisible();
  await home
    .getByRole('button', { name: /创造服/ })
    .first()
    .click();

  await home.getByRole('tab', { name: '提示页面' }).click();
  await expect(home.getByLabel('自动转服（不显示提示页面）')).toBeVisible();
  await expect(home.getByLabel('提示页面标题')).toHaveValue('CubeDock Limbo');
  await expect(home.getByLabel('提示页面内容')).toHaveValue('点击下方按钮进入服务器。');
  await expect(home.getByLabel('按钮文字')).toHaveValue('进入服务器');
  // The limbo address uses the custom split host/port editor.
  await expect(home.getByLabel('中转房间监听地址')).toHaveValue('127.0.0.1');
  await expect(home.getByLabel('中转房间端口')).toHaveValue('19135');

  // Editing a schema-rendered field writes to the shared draft.
  await home.getByLabel('提示页面标题').fill('新标题');
  await expect(home.getByText('方案有未保存的修改。')).toBeVisible();
  await expect(home.getByLabel('提示页面标题')).toHaveValue('新标题');

  await home.getByRole('tab', { name: '资源包' }).click();
  await expect(home.getByLabel('资源包目录')).toHaveValue('演示/packs/creative');
  await expect(home.getByLabel('自动拉取后端资源包')).toBeVisible();
  await expect(home.getByRole('button', { name: '从服务器拉取' })).toBeVisible();
  expect(errors).toEqual([]);
});
