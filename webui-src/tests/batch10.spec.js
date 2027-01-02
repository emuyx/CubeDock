import { test, expect } from '@playwright/test';
import { validateProfile } from '../src/profileSchema.js';
import { ROOM_TAGS } from '../src/roomPresets.js';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- §1.12: official lobby tag labels ---------------------------------------

test('lobby tag labels match the official client wording', () => {
  // 官方客户端「游戏内设置→多人游戏→世界标签」第 7 项为「对抗」（2027-01-01 抓包截图）。
  expect(ROOM_TAGS).toEqual(['生存', '创造', '冒险', '模拟', '动作', '建筑', '对抗', '休闲']);
});

// --- A4: schema-driven validation -------------------------------------------

test('profile validation uses the schema bounds', () => {
  const schema = {
    fields: [
      { key: 'name', label: '方案名称', type: 'text', required: true, max_length: 4 },
      { key: 'max_players', label: '房间总人数（含 CubeDock）', type: 'number', min: 2, max: 10 },
      { key: 'room_tags', label: '大厅标签', type: 'tags', max: 2 },
      { key: 'auto_transfer', label: '自动转服', type: 'switch' },
    ],
  };
  expect(validateProfile({ name: '方案', max_players: 10, room_tags: [1], auto_transfer: true }, schema)).toEqual([]);
  expect(validateProfile({ name: '', max_players: 10 }, schema)).toEqual(['方案名称不能为空']);
  expect(validateProfile({ name: '超过四个字', max_players: 10 }, schema)).toEqual(['方案名称最多 4 个字符']);
  expect(validateProfile({ name: '方案', max_players: 11 }, schema)).toEqual(['房间总人数（含 CubeDock）不能大于 10']);
  expect(validateProfile({ name: '方案', max_players: 'x' }, schema)).toEqual(['房间总人数（含 CubeDock）应为整数']);
  expect(validateProfile({ name: '方案', max_players: 10, room_tags: [1, 2, 3] }, schema)).toEqual([
    '大厅标签最多选择 2 个',
  ]);
  expect(validateProfile(null, schema)).toEqual([]);
});

// --- A4: templates and pre-save validation in the profile editor ------------

test('profile templates come from the server schema and apply to the draft', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  const home = page.getByTestId('page-content');
  await expect(home.getByRole('button', { name: '本机转服', exact: true })).toBeVisible();
  await home.getByRole('button', { name: '本机转服', exact: true }).click();
  await expect(page.getByText('已套用模板「本机转服」')).toBeVisible();
  await expect(home.getByText('转服模式（先进中转房间）')).toBeVisible();
  // The template also fills the target server address of the connection tab.
  await expect(home.locator('input[value="127.0.0.1:19134"]').first()).toBeVisible();
  // The limbo host/port live on the 提示页面 tab (schema group limbo).
  await home.getByRole('tab', { name: '提示页面' }).click();
  await expect(home.locator('input[value="127.0.0.1"]').first()).toBeVisible();
  await expect(home.locator('input[value="19133"]').first()).toBeVisible();
  expect(errors).toEqual([]);
});

test('profile validation blocks an empty name before saving', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  const home = page.getByTestId('page-content');
  // Wait for the schema-driven template row (the schema has loaded).
  await expect(home.getByRole('button', { name: '本机转服', exact: true })).toBeVisible();

  const name = home.getByLabel('方案名称');
  await expect(name).toHaveValue('默认配置');
  await name.fill('');
  await page.getByRole('button', { name: '保存配置方案' }).click();
  const toastStack = page.locator('.cd-toast-stack');
  await expect(toastStack.getByText('方案名称不能为空', { exact: true })).toBeVisible();
  await expect(toastStack.getByText('设置已保存', { exact: true })).toHaveCount(0);

  await name.fill('新名字');
  await page.getByRole('button', { name: '保存配置方案' }).click();
  await expect(toastStack.getByText('设置已保存', { exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});
