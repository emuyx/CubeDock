import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

async function expectNoOverflow(page, label) {
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth), {
      message: `horizontal overflow on ${label}`,
    })
    .toBeLessThanOrEqual(1);
}

// --- A8: 320px layout sweep -------------------------------------------------

test('app pages do not overflow horizontally at 320px', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 320, height: 700 });
  await page.goto('/demo.html?app=1');
  await page.getByRole('button', { name: '启动全部房间' }).waitFor();
  await expectNoOverflow(page, 'home (stopped)');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await expectNoOverflow(page, 'home (online)');

  const nav = name => page.getByRole('navigation').getByRole('button', { name, exact: true });
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).first().click();
  await page.getByRole('heading', { name: '方块小助手' }).waitFor();
  await expectNoOverflow(page, 'dashboard overview');
  for (const label of ['玩家与成员', '资源包与诊断', '日志']) {
    await page.getByRole('tab', { name: label }).click();
    await expectNoOverflow(page, `dashboard ${label}`);
  }
  await page.getByRole('button', { name: '返回', exact: true }).click();

  await nav('日志').click();
  await page.getByPlaceholder('搜索日志').waitFor();
  await expectNoOverflow(page, 'console');

  await nav('更多').click();
  await page.getByRole('heading', { name: '更多' }).waitFor();
  await expectNoOverflow(page, 'more');
  const back = page.getByRole('button', { name: '返回', exact: true });
  for (const label of ['配置方案', '组件中心', '诊断', '全局设置']) {
    await page.getByRole('button', { name: label, exact: true }).click();
    await expectNoOverflow(page, `more -> ${label}`);
    if (label === '全局设置') {
      await page.getByRole('tab', { name: '常见问题' }).click();
      await expectNoOverflow(page, 'more -> 全局设置 -> 常见问题');
    }
    await back.click();
    await page.getByRole('heading', { name: '更多' }).waitFor();
  }
  expect(errors).toEqual([]);
});

test('browser pages do not overflow horizontally at 320px', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 320, height: 700 });
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).waitFor();
  await expectNoOverflow(page, 'home');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await expectNoOverflow(page, 'home (online)');

  const open = async name => {
    await page.getByRole('button', { name: '打开导航' }).click();
    await page.getByRole('dialog', { name: '导航菜单' }).getByRole('button', { name, exact: true }).click();
  };
  for (const label of ['房间', '配置方案', '组件中心', '日志', '诊断', '全局设置']) {
    await open(label);
    await expectNoOverflow(page, label);
  }
  await open('全局设置');
  await page.getByRole('tab', { name: '常见问题' }).click();
  await expectNoOverflow(page, '全局设置 -> 常见问题');
  await open('房间');
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).first().click();
  await page.getByRole('heading', { name: '方块小助手' }).waitFor();
  await expectNoOverflow(page, 'dashboard');
  expect(errors).toEqual([]);
});

// --- A8: the big room number is the tap-to-copy control --------------------

test('tapping the big room number copies the room id', async ({ page }) => {
  const errors = watchPageErrors(page);
  // Narrow screens use the room cards (desktop uses the master-detail workbench).
  await page.setViewportSize({ width: 390, height: 844 });
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: {
        writeText: async text => {
          window.__copied = text;
        },
      },
    });
  });
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();

  const home = page.getByTestId('page-content');
  const copyButton = home.getByRole('button', { name: '复制房间号', exact: true }).first();
  await expect(copyButton).toHaveText('600000');
  await copyButton.click();
  await expect.poll(() => page.evaluate(() => window.__copied)).toBe('600000');
  await expect(page.getByText('房间号已复制')).toBeVisible();
  // The QR action stays a separate button per running card.
  await expect(home.getByRole('button', { name: '分享房间二维码' })).toHaveCount(3);
  expect(errors).toEqual([]);
});
