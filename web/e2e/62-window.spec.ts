import { expect, test } from '@playwright/test';
import { atRest, control, HOST, RO_TOKEN, settled, shot, signIn, TOKEN } from './fixtures';

test('62 the window view mirrors the host layout', async ({ page, request }, info) => {
  await signIn(page);
  await page.goto(`/w/${HOST}/work/0`);
  await expect(page.getByTestId('window')).toBeVisible();
  await expect(page.getByTestId('cell')).toHaveCount(2);
  // The boxes are measured below: not while the screen still powers on.
  await settled(page);
  // The window follows this box, and the view mirrors what the host then
  // has. The host settles its own layout a moment after the size lands:
  // the layout compared is one read twice the same.
  let layout = await control(request, '/layout', { target: 'work:0' });
  await expect
    .poll(async () => {
      const again = await control(request, '/layout', { target: 'work:0' });
      const same = again === layout;
      layout = again;
      return same;
    })
    .toBe(true);
  await expect(page.getByTestId('window')).toHaveAttribute('data-layout', layout);
  // Expected fractions from the host's own sizes, along the split's axis.
  const m = /([{[])(\d+)x(\d+),\d+,\d+,\d+,(\d+)x(\d+)/.exec(layout)!;
  const horizontal = m[1] === '{';
  const a = Number(horizontal ? m[2] : m[3]);
  const b = Number(horizontal ? m[4] : m[5]);
  const slots = page.locator('.mx-slot');
  const f0 = Number(await slots.nth(0).getAttribute('data-fraction'));
  const f1 = Number(await slots.nth(1).getAttribute('data-fraction'));
  expect(Math.abs(f0 - a / (a + b))).toBeLessThan(0.02);
  expect(Math.abs(f1 - b / (a + b))).toBeLessThan(0.02);
  const b0 = (await slots.nth(0).boundingBox())!;
  const b1 = (await slots.nth(1).boundingBox())!;
  const s0 = horizontal ? b0.width : b0.height;
  const s1 = horizontal ? b1.width : b1.height;
  expect(Math.abs(s0 / (s0 + s1) - a / (a + b))).toBeLessThan(0.03);
  // The host follows this box, so no cell is scaled: each is drawn at the
  // font the person chose (a scaled one carries data-font, these do not).
  const chosen = await page.evaluate(() =>
    getComputedStyle(document.documentElement).getPropertyValue('--mx-screen-size').trim(),
  );
  for (const screen of await page.getByTestId('cell-screen').all()) {
    expect(await screen.getAttribute('data-font')).toBeNull();
    expect(await screen.evaluate((el) => getComputedStyle(el).fontSize)).toBe(chosen);
  }
  await expect(page.locator('[data-testid="tab"][data-focused]')).toHaveAttribute(
    'data-address',
    `${HOST}/work/0.0`,
  );
  await shot(page, info, '62-window');
});

// The host's panes move only with the write grant on all of them: a
// read-only account, and a writer in a window with a read-only pane
// (work:0.1), both find the arrangement off and l sending nothing.
for (const [who, token] of [
  ['a read-only account', RO_TOKEN],
  ['a writer in a window with a read-only pane', undefined],
] as const) {
  test(`62 security: ${who}: the arrangement is off and l sends nothing`, async ({
    page,
    request,
  }) => {
    // The shape: the writer's fit sizes the window, the arrangement would
    // turn it.
    const shape = async () =>
      (await control(request, '/layout', { target: 'work:0' })).includes('{') ? 'row' : 'column';
    const before = await shape();
    await signIn(page, token);
    await page.goto(`/w/${HOST}/work/0`);
    await expect(page.getByTestId('cell')).toHaveCount(2);
    await expect(page.getByTestId('arrange')).toBeDisabled();
    await page.keyboard.press('l');
    await page.waitForTimeout(1500);
    expect(await shape()).toBe(before);
    await page.goto('/');
  });
}

// The pane the arrangement test splits off, removed after it whether it
// passed or not: a failure that left the split behind gave every spec
// after it one pane more than it expects (#419).
let split = '';
test.afterEach(async ({ page, request }) => {
  if (!split) return;
  const id = split;
  split = '';
  await page.goto('/').catch(() => {});
  await control(request, '/kill-pane', { target: id });
  await atRest(request, 'work:1');
});

test('62 l and ▦ lay the window out the next preset way on the host; with fit off the size stays', async ({
  page,
  request,
}, info) => {
  // Window 1 split below: two writable panes, stacked.
  split = await control(request, '/split', { target: 'work:1.0', dir: 'v' });
  const layout = () => control(request, '/layout', { target: 'work:1' });
  const shape = async () => ((await layout()).includes('{') ? 'row' : 'column');
  // The host and the page are read in one poll: the shape once the page
  // draws the layout the host has at that moment, and until then what
  // each of them says, which is then the failure's message. Two reads
  // apart compared the page with a layout the host had a request later
  // (#419).
  const agreed = async () => {
    const host = await layout();
    const drawn = await page.getByTestId('window').getAttribute('data-layout');
    if (host !== drawn) return `host ${host}, page ${drawn}`;
    return host.includes('{') ? 'row' : 'column';
  };
  const arranged = (want: 'row' | 'column') => expect.poll(agreed, { timeout: 16_000 }).toBe(want);
  await signIn(page);
  await expect(page.getByTestId('pane-row').filter({ hasText: `${HOST}/work/1.1` })).toBeVisible({
    timeout: 10_000,
  });
  await page.goto(`/w/${HOST}/work/1`);
  await expect(page.getByTestId('cell')).toHaveCount(2);
  await settled(page);
  await atRest(request, 'work:1');
  expect(await shape()).toBe('column');
  // The presets cycle from the first: row, then column.
  await page.keyboard.press('l');
  await arranged('row');
  const row = await layout();
  await page.waitForTimeout(1100);
  await page.getByTestId('arrange').click();
  await arranged('column');
  // A fit measured while the window was a row, arriving now: a fit never
  // moves panes, so the host takes its size, drops its layout and says
  // so, and the window stays a column on the host and on the page (#419).
  const [cols, rows] = (await control(request, '/window-size', { target: 'work:1' })).split('x');
  const stale = await request.post(`/v1/panes/${HOST}/work/1.0/resize`, {
    headers: { Authorization: `Bearer ${TOKEN}`, 'Content-Type': 'application/json' },
    data: { cols: Number(cols), rows: Number(rows), scope: 'window', layout: row },
  });
  expect(stale.status()).toBe(200);
  expect((await stale.json()).layout_dropped).toBe(true);
  expect(await shape()).toBe('column');
  await arranged('column');
  await shot(page, info, '62-arranged');
  await page.waitForTimeout(1100);
  await page.keyboard.press('l');
  await expect.poll(shape, { timeout: 8000 }).toBe('row');
});
