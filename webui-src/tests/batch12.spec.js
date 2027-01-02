import { test, expect } from '@playwright/test';
import { ROOM_NAME_SUGGESTIONS } from '../src/roomPresets.js';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

async function openProfiles(page) {
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  const home = page.getByTestId('page-content');
  // Wait for the schema-driven template row (the schema has loaded).
  await expect(home.getByRole('button', { name: '本机转服', exact: true })).toBeVisible();
  // Scope field assertions to the profile editor form: the other slide pages
  // (e.g. global settings) stay mounted and share some field labels.
  const form = home.locator('form').filter({ has: page.getByRole('button', { name: '保存配置方案' }) });
  return { home, form };
}

// --- A4: connection and room tabs are rendered from the schema --------------

test('connection tab fields and advanced options come from the schema', async ({ page }) => {
  const errors = watchPageErrors(page);
  const { home, form } = await openProfiles(page);

  // Proxy profile: common connection fields plus the advanced section.
  await expect(form.getByLabel('方案名称')).toHaveValue('默认配置');
  await expect(form.getByLabel('启用 PROXY Protocol v2')).toBeVisible();
  await expect(form.getByLabel('房间协议版本')).toHaveValue('43');
  await expect(form.getByText('高级（一般不用改）')).toBeVisible();
  await expect(form.getByLabel('就绪广播间隔（秒）')).toHaveValue('0');
  await expect(form.getByLabel('掉线重试间隔（秒）')).toHaveValue('10');
  await expect(form.getByLabel('定时刷新房间（分钟）')).toHaveValue('0');
  await expect(form.locator('label', { hasText: '登录平台字节（实验）' })).toHaveCount(1);

  // The room tab no longer carries the advanced connection fields.
  await form.getByRole('tab', { name: '房间' }).click();
  await expect(form.getByLabel('掉线重试间隔（秒）')).toHaveCount(0);
  await expect(form.getByLabel('定时刷新房间（分钟）')).toHaveCount(0);
  await expect(form.getByLabel('登录平台字节（实验）')).toHaveCount(0);
  await expect(form.getByLabel('房间版本')).toBeVisible();

  // Transfer profile hides the proxy-only switch.
  await home
    .getByRole('button', { name: /创造服/ })
    .first()
    .click();
  await form.getByRole('tab', { name: '连接' }).click();
  await expect(form.getByLabel('服务器地址')).toHaveValue('127.0.0.1:19134');
  await expect(form.getByLabel('启用 PROXY Protocol v2')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('room tab custom editors update the draft with the right types', async ({ page }) => {
  const errors = watchPageErrors(page);
  const { form } = await openProfiles(page);
  await form.getByRole('tab', { name: '房间' }).click();

  // Room name autocomplete + random/reset buttons.
  const roomName = form.getByLabel('房间名称');
  await expect(roomName).toHaveValue('周末联机');
  await form.getByRole('button', { name: '复位为内置房间名' }).click();
  await expect(roomName).toHaveValue('来和我一起玩吧！');
  await expect(form.getByRole('button', { name: '复位为内置房间名' })).toBeDisabled();
  await form.getByRole('button', { name: '随机内置房间名' }).click();
  expect(ROOM_NAME_SUGGESTIONS).toContain(await roomName.inputValue());

  // Password strips non-digits and keeps six digits.
  const password = form.getByLabel('房间密码');
  await password.fill('12ab34');
  await expect(password).toHaveValue('1234');
  await password.fill('123456');
  await expect(password).toHaveValue('123456');

  // Privacy toggle group writes privacy and friends_only together.
  const privacy = form.getByRole('group', { name: '公开性' });
  await privacy.getByRole('button', { name: '好友可见' }).click();
  await expect(privacy.getByRole('button', { name: '好友可见' })).toHaveAttribute('aria-pressed', 'true');

  //「允许电脑版玩家进入」is the inverted disallow_pc switch.
  const allowPC = form.getByLabel('允许电脑版玩家进入（创建时生效）');
  await expect(allowPC).toBeChecked();
  await allowPC.click();
  await expect(allowPC).not.toBeChecked();

  // Game mode is a numeric select.
  await form.getByLabel('游戏模式').click();
  await page.getByRole('option', { name: '创造' }).click();
  await expect(form.getByLabel('游戏模式')).toContainText('创造');

  // Tags come from the schema options.
  await form.getByRole('button', { name: '生存', exact: true }).click();

  // The sliders keep their accessible names.
  await expect(form.getByRole('slider', { name: '房间总人数（含 CubeDock）' })).toBeVisible();
  await expect(form.getByRole('slider', { name: '准入等级' })).toBeVisible();

  // Capture the saved JSON to check the stored types.
  await page.evaluate(() => {
    const original = window.fetch;
    window.__savedConfig = null;
    window.fetch = async (...args) => {
      const [input, init] = args;
      if (String(input).endsWith('/config') && (init?.method || 'GET').toUpperCase() === 'POST') {
        window.__savedConfig = JSON.parse(init.body);
      }
      return original(...args);
    };
  });
  await page.getByRole('button', { name: '保存配置方案' }).click();
  await expect(page.getByText('设置已保存', { exact: true })).toBeVisible();
  const body = await page.evaluate(() => window.__savedConfig);
  const profile = body.config.profiles[0];
  expect(profile.game_type).toBe(1);
  expect(profile.privacy).toBe(1);
  expect(profile.friends_only).toBe(true);
  expect(profile.disallow_pc).toBe(true);
  expect(profile.room_password).toBe('123456');
  expect(profile.room_tags).toEqual([0]);
  expect(errors).toEqual([]);
});

test('schema validation errors show inline next to the field', async ({ page }) => {
  const errors = watchPageErrors(page);
  const { form } = await openProfiles(page);
  const name = form.getByLabel('方案名称');
  await name.fill('');
  // Leave the connection tab; saving from another tab switches back to the
  // field's tab.
  await form.getByRole('tab', { name: '房间' }).click();
  await page.getByRole('button', { name: '保存配置方案' }).click();
  await expect(form.getByRole('tab', { name: '连接' })).toHaveAttribute('aria-selected', 'true');
  await expect(form.locator('.cd-field-error')).toContainText('方案名称不能为空');
  await expect(page.locator('.cd-toast-stack').getByText('方案名称不能为空', { exact: true })).toBeVisible();

  // Editing the field clears its inline error.
  await name.fill('新名字');
  await expect(form.locator('.cd-field-error')).toHaveCount(0);

  // Number schema bounds are validated inline too.
  const protocol = form.getByLabel('房间协议版本');
  await protocol.fill('300');
  await page.getByRole('button', { name: '保存配置方案' }).click();
  await expect(form.locator('.cd-field-error')).toContainText('房间协议版本不能大于 255');
  await protocol.fill('43');
  await expect(form.locator('.cd-field-error')).toHaveCount(0);
  expect(errors).toEqual([]);
});
