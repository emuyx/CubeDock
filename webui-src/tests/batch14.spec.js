import { test, expect } from '@playwright/test';

function watchPageErrors(page) {
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

// --- A9: incremental events -------------------------------------------------

test('status polls carry an events_since cursor and new events still appear', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.evaluate(() => {
    window.__statusUrls = [];
    const original = window.fetch;
    window.fetch = async (...args) => {
      if (String(args[0]).includes('/api/status')) window.__statusUrls.push(String(args[0]));
      return original(...args);
    };
  });
  // Trigger new events and a refresh; the poll now sends the last seen seq.
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await expect.poll(() => page.evaluate(() => window.__statusUrls.length)).toBeGreaterThan(0);
  const urls = await page.evaluate(() => window.__statusUrls);
  expect(urls.every(url => url.includes('events_since='))).toBe(true);
  expect(Number(urls[0].split('events_since=')[1])).toBeGreaterThanOrEqual(2);
  // Incrementally merged events still show up on the logs page.
  await page.getByRole('button', { name: '日志', exact: true }).first().click();
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();
  const content = page.getByTestId('page-content');
  await expect(content.getByText('房间已上线，玩家可以加入了。').first()).toBeVisible();
  expect(errors).toEqual([]);
});

// --- A9: logs filters, highlight, per-line copy and clear --------------------

test('logs page filters by room and level, highlights, copies a line and clears', async ({ page }) => {
  const errors = watchPageErrors(page);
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
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  await page.getByRole('button', { name: '启动全部房间' }).click();
  await expect(page.getByText('3 / 3 在线')).toBeVisible();
  await page.getByRole('button', { name: '日志', exact: true }).first().click();
  await expect(page.getByPlaceholder('搜索日志')).toBeVisible();
  const content = page.getByTestId('page-content');

  // Room filter: only room 1's events (plus system events) remain.
  await content.getByLabel('房间', { exact: true }).click();
  await page.getByRole('option', { name: '房间 1 · 方块小助手' }).click();
  await expect(content.getByText(/正在启动/)).toHaveCount(1);
  await expect(content.getByText('房间已上线，玩家可以加入了。')).toHaveCount(1);
  // 仅系统 keeps system events only.
  await content.getByLabel('房间', { exact: true }).click();
  await page.getByRole('option', { name: '仅系统' }).click();
  await expect(content.getByText('演示数据已载入；所有操作只在当前页面生效。')).toBeVisible();
  await expect(content.getByText('房间已上线，玩家可以加入了。')).toHaveCount(0);
  await content.getByLabel('房间', { exact: true }).click();
  await page.getByRole('option', { name: '房间 1 · 方块小助手' }).click();

  // Level filter: demo has no error events, so 错误 shows the empty state.
  await content.getByRole('button', { name: '错误', exact: true }).click();
  await expect(content.getByText('暂无匹配日志')).toBeVisible();
  await content.getByRole('button', { name: '全部', exact: true }).click();
  await expect(content.getByText(/正在启动/)).toHaveCount(1);

  // Search highlights the match.
  await content.getByPlaceholder('搜索日志').fill('上线');
  await expect(content.locator('mark.cd-log-highlight')).toHaveCount(1);
  await expect(content.locator('mark.cd-log-highlight')).toHaveText('上线');

  // Copy one line to the clipboard.
  await content.getByRole('button', { name: '复制此行' }).first().click();
  await expect.poll(() => page.evaluate(() => window.__copied)).toContain('[房间 1] 房间已上线，玩家可以加入了。');
  await expect(page.getByText('日志行已复制')).toBeVisible();
  await content.getByPlaceholder('搜索日志').fill('');

  // Clear the view: old events hide, new events still appear, 恢复 restores.
  await content.getByRole('button', { name: '清屏' }).click();
  await expect(content.getByText('已清屏（只显示之后的新日志）')).toBeVisible();
  await expect(content.getByText(/正在启动/)).toHaveCount(0);
  // A new server event (stopping the rooms) is still delivered incrementally.
  await page.evaluate(() =>
    window.fetch('/api/stop', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: '{}',
    }),
  );
  await expect(content.getByText('房间已停止。')).toHaveCount(1);
  await content.getByRole('button', { name: '恢复', exact: true }).click();
  await expect(content.getByText(/正在启动/)).toHaveCount(1);
  expect(errors).toEqual([]);
});

// --- A9: diagnostics keeps the last result and links to the fix --------------

test('diagnostics keeps the last result and links warnings to their page', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '启动全部房间' })).toBeVisible();
  // Simulate a warning on the accounts check.
  await page.evaluate(() => {
    const original = window.fetch;
    window.fetch = async (input, init) => {
      const response = await original(input, init);
      if (!String(input).includes('/api/diagnostics')) return response;
      const data = await response.json();
      data.checks = data.checks.map(check =>
        check.id === 'accounts'
          ? {
              ...check,
              status: 'warn',
              detail: '3 个账号，1 个登录已过期',
              hint: '在「房间」工作台的「概览」更新过期账号的登录',
            }
          : check,
      );
      return new Response(JSON.stringify(data), { status: 200, headers: { 'Content-Type': 'application/json' } });
    };
  });
  await page.getByRole('button', { name: '诊断', exact: true }).first().click();
  await page.getByRole('button', { name: '开始检测' }).click();
  const content = page.getByTestId('page-content');
  await expect(content.getByText('3 个账号，1 个登录已过期')).toBeVisible();
  await expect(content.getByText(/检测时间/)).toBeVisible();
  // Reload: the previous result and time are restored from localStorage.
  await page.reload();
  await expect(content.getByText('3 个账号，1 个登录已过期')).toBeVisible();
  await expect(content.getByText(/检测时间/)).toBeVisible();
  // The warning check offers a shortcut to the rooms page.
  await content.getByRole('button', { name: '去房间页' }).click();
  await expect(page).toHaveURL(/#\/rooms$/);
  expect(errors).toEqual([]);
});

// --- A9: component center 已装载 view ----------------------------------------

test('component center lists the components loaded by the profiles', async ({ page }) => {
  const errors = watchPageErrors(page);
  await page.goto('/demo.html');
  await expect(page.getByRole('button', { name: '组件中心', exact: true }).first()).toBeVisible();
  await page.getByRole('button', { name: '组件中心', exact: true }).first().click();
  const content = page.getByTestId('page-content');
  await expect(content.getByRole('heading', { name: '组件中心' })).toBeVisible();
  await content.getByRole('tab', { name: /已装载（1）/ }).click();
  await expect(content.getByText('已装载 1 个组件')).toBeVisible();
  await expect(content.getByText('经典材质')).toBeVisible();
  await expect(content.getByText('已加入：默认配置')).toBeVisible();
  expect(errors).toEqual([]);
});
