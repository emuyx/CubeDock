import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

test('demo console loads without uncaught errors', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');

  await expect(page.getByText('控制台导航')).toBeVisible();
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await expect(page.getByText('方块小助手').first()).toBeVisible();

  expect(errors).toEqual([]);
});

test('sidebar reaches every main page', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');

  const nav = label => page.getByRole('button', { name: label, exact: true }).first();
  // The sidebar is navigation only (no room list): 房间 / 配置方案 / 组件中心 /
  // 日志 / 诊断 / 全局设置.
  await expect(page.getByRole('complementary').getByRole('button')).toHaveCount(6);

  await nav('房间').click();
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();

  await nav('配置方案').click();
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();

  await nav('组件中心').click();
  await expect(page.getByRole('heading', { name: '组件中心' })).toBeVisible();

  await nav('日志').click();
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();

  await nav('诊断').click();
  await expect(page.getByText('运行诊断')).toBeVisible();

  await nav('全局设置').click();
  await expect(page.getByRole('button', { name: '保存设置' })).toBeVisible();

  // 常见问题 is a tab inside the settings page.
  await page.getByRole('tab', { name: '常见问题' }).click();
  await expect(page.getByRole('heading', { name: '常见问题' })).toBeVisible();

  expect(errors).toEqual([]);
});

test('starts and stops all demo rooms', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');

  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByRole('button', { name: /全部房间(在线|已启动)/ })).toBeVisible();
  await expect(page.getByRole('button', { name: '停止全部房间' })).toBeEnabled();

  await page.getByRole('button', { name: '停止全部房间' }).click();
  const confirm = page.getByRole('dialog');
  await expect(confirm).toBeVisible();
  await expect(confirm.getByText(/将停止 3 个运行中的房间/)).toBeVisible();
  await confirm.getByRole('button', { name: '停止全部房间' }).click();
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();

  expect(errors).toEqual([]);
});

test('account dashboard opens the social console', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');

  await page.getByText('方块小助手').first().click();
  await expect(page.getByText('方块小助手 的仪表盘')).toBeVisible();

  await page.getByRole('button', { name: '账号社交' }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  await expect(page.getByText('好友（4）')).toBeVisible();
  await expect(page.getByText('分组（2）')).toBeVisible();
  await expect(page.getByRole('tab', { name: '资料' })).toBeVisible();

  expect(errors).toEqual([]);
});

test('mobile shell shows bottom navigation and more page', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await expect(page.getByRole('navigation')).toBeVisible();
  await expect(page.getByRole('heading', { name: '房间' })).toBeVisible();
  await expect(page.getByRole('navigation').getByText('房间', { exact: true })).toBeVisible();
  await expect(page.getByRole('navigation').getByText('日志', { exact: true })).toBeVisible();
  await expect(page.getByText('CubeDock 方块码头 · 网易本地联机 → 你的服务器')).toHaveCount(0);

  await page.getByRole('button', { name: '更多', exact: true }).click();
  await expect(page.getByRole('heading', { name: '更多' })).toBeVisible();
  await expect(page.getByRole('button', { name: '配置方案', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: '全局设置', exact: true })).toBeVisible();

  await page.getByRole('button', { name: '配置方案', exact: true }).click();
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();

  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow).toBeLessThanOrEqual(1);
  expect(errors).toEqual([]);
});

test('tablet app mode uses a navigation rail', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 900, height: 800 });
  await page.goto('/demo.html?app=1');

  const nav = page.getByRole('navigation');
  await expect(nav).toBeVisible();
  const box = await nav.boundingBox();
  expect(box.width).toBeLessThan(120);
  expect(box.height).toBeGreaterThan(300);
  await expect(page.getByRole('button', { name: '更多', exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});

test('page switches slide both pages together', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');
  await page.getByRole('navigation').getByRole('button', { name: '日志', exact: true }).click();
  await page.waitForFunction(
    () => {
      const stage = document.querySelector('[data-testid="page-content"]');
      if (!stage?.hasAttribute('data-slide-active')) return false;
      const from = stage.querySelector('[data-slide-role="from"]');
      const to = stage.querySelector('[data-slide-role="to"]');
      return Boolean(
        from &&
        to &&
        getComputedStyle(from).transitionProperty.includes('transform') &&
        getComputedStyle(to).transitionProperty.includes('transform'),
      );
    },
    null,
    { timeout: 2000 },
  );
  const slide = await page.evaluate(() => {
    const stage = document.querySelector('[data-testid="page-content"]');
    const from = stage.querySelector('[data-slide-role="from"]');
    const to = stage.querySelector('[data-slide-role="to"]');
    return {
      from: from ? getComputedStyle(from).transform : '',
      to: to ? getComputedStyle(to).transform : '',
      transition: from ? getComputedStyle(from).transitionProperty : '',
    };
  });
  expect(slide.transition).toContain('transform');
  expect(slide.from).not.toBe(slide.to);
  await page.waitForFunction(
    () => !document.querySelector('[data-testid="page-content"]')?.hasAttribute('data-slide-active'),
    null,
    { timeout: 3000 },
  );
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();
});

test('mobile swipe follows the finger and holds mid-slide', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  const client = await page.context().newCDPSession(page);
  await client.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 1 });
  await client.send('Input.dispatchTouchEvent', {
    type: 'touchStart',
    touchPoints: [{ x: 300, y: 400, id: 1 }],
  });
  await client.send('Input.dispatchTouchEvent', {
    type: 'touchMove',
    touchPoints: [{ x: 200, y: 400, id: 1 }],
  });
  await page.waitForFunction(
    () => {
      const stage = document.querySelector('[data-testid="page-content"]');
      const from = stage?.querySelector('[data-slide-role="from"]');
      const to = stage?.querySelector('[data-slide-role="to"]');
      return Boolean(stage?.hasAttribute('data-slide-active') && from?.style.transform && to?.style.transform);
    },
    null,
    { timeout: 2000 },
  );
  const read = () =>
    page.evaluate(() => {
      const stage = document.querySelector('[data-testid="page-content"]');
      const from = stage.querySelector('[data-slide-role="from"]');
      const to = stage.querySelector('[data-slide-role="to"]');
      return {
        from: from ? from.style.transform : '',
        to: to ? to.style.transform : '',
        transition: from ? getComputedStyle(from).transitionProperty : '',
      };
    });
  await page.waitForTimeout(140);
  const first = await read();
  await page.waitForTimeout(220);
  const second = await read();
  expect(first.transition).not.toContain('transform');
  expect(first.from).toBe(second.from);
  expect(first.to).toBe(second.to);
  expect(first.from).not.toBe('translate3d(0px, 0, 0)');
  await client.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
  await page.waitForFunction(
    () => !document.querySelector('[data-testid="page-content"]')?.hasAttribute('data-slide-active'),
    null,
    { timeout: 3000 },
  );
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();
  expect(errors).toEqual([]);
});

test('home exposes account dashboard shortcuts', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await expect(page.getByText('0 / 3 在线')).toBeVisible();
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(page.getByRole('heading', { name: '方块小助手' })).toBeVisible();
  await expect(page.getByRole('button', { name: '返回' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('logs do not auto-focus an input on entry', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await page.getByRole('navigation').getByRole('button', { name: '日志', exact: true }).click();
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();
  const focused = await page.evaluate(() => document.activeElement?.tagName || '');
  expect(['INPUT', 'TEXTAREA']).not.toContain(focused);
  expect(errors).toEqual([]);
});

test('account login opens as a bottom sheet on phones', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await page.getByRole('navigation').getByRole('button', { name: '房间', exact: true }).click();
  await page.getByRole('button', { name: '添加网易账号' }).click();
  await expect(page.getByRole('dialog')).toBeVisible();
  const paper = page.locator('.cd-dialog-paper');
  const box = await paper.boundingBox();
  expect(box.y).toBeGreaterThan(0);
  expect(box.height).toBeLessThan(844);
  expect(errors).toEqual([]);
});

test('mobile account dashboard uses the app bar title', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await page.getByRole('navigation').getByRole('button', { name: '房间', exact: true }).click();
  await page.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).first().click();

  await expect(page.getByRole('heading', { name: '方块小助手' })).toBeVisible();
  await expect(page.getByText('方块小助手 的仪表盘')).toHaveCount(0);
  await expect(page.getByRole('button', { name: '返回' })).toBeVisible();

  await page.getByRole('button', { name: '返回' }).click();
  await expect(page.getByRole('heading', { name: '房间', exact: true })).toBeVisible();
  expect(errors).toEqual([]);
});

test('mobile sub pages show a back button to 更多', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await page.getByRole('navigation').getByRole('button', { name: '更多', exact: true }).click();
  await page.getByRole('button', { name: '配置方案', exact: true }).click();
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();

  await page.getByRole('banner').getByRole('button', { name: '返回' }).click();
  await expect(page.getByRole('heading', { name: '更多' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('mobile settings exposes battery optimization status', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await page.getByRole('navigation').getByRole('button', { name: '更多', exact: true }).click();
  await page.getByRole('button', { name: '全局设置', exact: true }).click();
  await expect(page.getByText('后台运行与电池优化')).toBeVisible();
  await expect(page.getByRole('button', { name: '去开启后台运行' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('mobile component center dialogs fit 390px', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/demo.html?app=1');

  await page.getByRole('navigation').getByRole('button', { name: '更多', exact: true }).click();
  await page.getByRole('button', { name: '组件中心', exact: true }).click();
  await expect(page.getByRole('heading', { name: '组件中心', level: 5 })).toBeVisible();

  await page.getByRole('tab', { name: /已拥有/ }).click();
  await expect(page.getByText('经典材质').first()).toBeVisible();
  await page.getByText('经典材质').first().click();

  const detail = page.getByRole('dialog').filter({ has: page.getByRole('button', { name: '加入配置方案' }) });
  await expect(detail).toBeVisible();
  await expect(detail.getByText('经典材质').first()).toBeVisible();

  await detail.getByRole('button', { name: '加入配置方案' }).click();
  const picker = page.getByRole('dialog').filter({ hasText: '选择配置方案' });
  await expect(picker).toBeVisible();

  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow).toBeLessThanOrEqual(1);

  await picker.getByRole('button', { name: '取消' }).click();
  await expect(picker).toHaveCount(0);
  await detail.getByRole('button', { name: '关闭' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('desktop page switches slide vertically as one plane', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto('/demo.html');
  await page.getByRole('button', { name: '配置方案', exact: true }).first().click();
  await page.waitForFunction(
    () => {
      const stage = document.querySelector('[data-testid="page-content"]');
      if (!stage?.hasAttribute('data-slide-active')) return false;
      const from = stage.querySelector('[data-slide-role="from"]');
      const to = stage.querySelector('[data-slide-role="to"]');
      if (!from || !to) return false;
      if (!getComputedStyle(from).transitionProperty.includes('transform')) return false;
      const translateY = el => {
        const matrix = getComputedStyle(el).transform.match(/matrix\(([^)]+)\)/);
        return matrix ? Math.abs(Number(matrix[1].split(',')[5])) : 0;
      };
      return translateY(from) > 0.5 && translateY(to) > 0.5;
    },
    null,
    { timeout: 2000 },
  );
  const transforms = await page.evaluate(() => {
    const stage = document.querySelector('[data-testid="page-content"]');
    const from = stage.querySelector('[data-slide-role="from"]');
    const to = stage.querySelector('[data-slide-role="to"]');
    return [from ? getComputedStyle(from).transform : '', to ? getComputedStyle(to).transform : ''];
  });
  expect(transforms[0]).not.toBe(transforms[1]);
  for (const value of transforms) {
    const matrix = value.match(/matrix\(([^)]+)\)/);
    expect(matrix).not.toBeNull();
    if (matrix) {
      const parts = matrix[1].split(',').map(Number);
      expect(Math.abs(parts[5])).toBeGreaterThan(0.5);
      expect(Math.abs(parts[4])).toBeLessThan(0.5);
    }
  }
  await page.waitForFunction(
    () => !document.querySelector('[data-testid="page-content"]')?.hasAttribute('data-slide-active'),
    null,
    { timeout: 3000 },
  );
  await expect(page.getByRole('heading', { name: '配置方案' })).toBeVisible();
  expect(errors).toEqual([]);
});

test('desktop selects rooms in the master-detail workbench', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto('/demo.html');
  const list = page.getByTestId('page-content');
  await list.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await expect(page.getByRole('heading', { name: '方块小助手' })).toBeVisible();
  await expect(page).toHaveURL(/#\/rooms\/1$/);
  // Selecting another room swaps the workbench in place.
  await list.getByRole('button', { name: '打开 矿工阿明 的仪表盘' }).click();
  await expect(page.getByRole('heading', { name: '矿工阿明' })).toBeVisible();
  await expect(page).toHaveURL(/#\/rooms\/2$/);
  // Rapidly switch again.
  await list.getByRole('button', { name: '打开 方块小助手 的仪表盘' }).click();
  await list.getByRole('button', { name: '打开 建筑大师 的仪表盘' }).click();
  await expect(page.getByRole('heading', { name: '建筑大师' })).toBeVisible();
  expect(errors).toEqual([]);
});
