import {
  expect,
  test,
  type APIRequestContext,
  type APIResponse,
  type Locator,
  type Page,
} from '@playwright/test';
import {
  atRest,
  control,
  HOST,
  paneLoaded,
  RO_TOKEN,
  settled,
  SHELL0,
  shot,
  signIn,
} from './fixtures';

// A chip of the minimised row drags into the view as a tab of the strip
// does, and the drop wakes the pane as it places it: a tile's middle
// gives it that tile's place, an edge brings it in beside, a divider
// lays it across. The wake is one request, sent only when the pane is
// placed: a drop nothing takes, or one refused, leaves the pane parked.
// The tile never shows a pane still parked. A reader, who cannot wake a
// pane, cannot drag its chip, and the hub refuses their mark whatever
// the page draws.

const ARRANGE = !!process.env.MX_ARRANGE;
const LOGS = `${HOST}/work/1.0`;
const RO = `${HOST}/work/0.1`;
const hdr = { 'X-Muxway-Client': 'e2e' };

const tile = (page: Page, a: string) => page.locator(`[data-testid="tile"][data-pane="${a}"]`);
const tab = (page: Page, a: string) => page.locator(`[data-testid="tab"][data-address="${a}"]`);
const chip = (page: Page, a: string) =>
  page.locator(`[data-testid="minimised-tab"][data-address="${a}"]`);
const box = async (l: Locator) => (await l.boundingBox())!;
const placed = (cond: () => Promise<boolean>) => expect.poll(cond, { timeout: 5000 }).toBe(true);

// The hub holds every client to a rate, the page's polling included: a
// spec's own request is asked again on 429 rather than read as an answer.
async function unlimited(call: () => Promise<APIResponse>): Promise<APIResponse> {
  let r = await call();
  for (let i = 0; r.status() === 429 && i < 10; i++) {
    await new Promise((f) => setTimeout(f, 500));
    r = await call();
  }
  return r;
}
async function parked(page: Page): Promise<string[]> {
  const r = await unlimited(() => page.request.get('/v1/panes', { headers: hdr }));
  return ((await r.json()) as { panes: { address: string; later?: boolean }[] }).panes
    .filter((p) => p.later)
    .map((p) => p.address);
}
async function park(page: Page, address: string, later: boolean, status = 204) {
  const r = await unlimited(() =>
    page.request.post(`/v1/panes/${address}/later`, { headers: hdr, data: { later } }),
  );
  expect(r.status(), `${later ? 'park' : 'wake'} ${address}`).toBe(status);
}
// Parked from outside the page, and the chip in the row before the drag.
async function sleep(page: Page, address: string) {
  await park(page, address, true);
  await expect(chip(page, address)).toBeVisible({ timeout: 10_000 });
  await expect(tab(page, address)).toHaveCount(0);
}
// What the page sends that is not a read, a fit or the desk.
function writes(page: Page) {
  const sent: { url: string; body: string | null }[] = [];
  page.on('request', (r) => {
    const u = r.url();
    if (r.method() === 'GET' || !u.includes('/v1/')) return;
    if (u.includes('/resize') || u.includes('/desk')) return;
    sent.push({ url: new URL(u).pathname, body: r.postData() });
  });
  return sent;
}
// Whether the tile of a pane ever drew the later mark, from now on.
async function watchLater(page: Page, address: string) {
  await page.evaluate((a) => {
    const w = window as unknown as { mxSawLater?: boolean };
    w.mxSawLater = false;
    new MutationObserver(() => {
      if (
        document.querySelector(`[data-testid="tile"][data-pane="${a}"] [data-testid="pane-later"]`)
      )
        w.mxSawLater = true;
    }).observe(document.body, { childList: true, subtree: true, characterData: true });
  }, address);
}
const sawLater = (page: Page) =>
  page.evaluate(() => !!(window as unknown as { mxSawLater?: boolean }).mxSawLater);

test.afterEach(async ({ page }) => {
  // Whatever a failure left parked is woken for the next spec.
  for (const a of await parked(page)) await park(page, a, false);
});

test('143 security: a reader’s chip does not drag, a forced drag sends nothing, and the hub refuses their wake', async ({
  page,
  browser,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await signIn(page);
  await page.goto(`/p/${SHELL0}`);
  await paneLoaded(page);
  await sleep(page, LOGS);
  const reader = await browser.newContext({ ignoreHTTPSErrors: true });
  const page2 = await reader.newPage();
  await page2.setViewportSize({ width: 1400, height: 900 });
  await signIn(page2, RO_TOKEN);
  await page2.goto(`/p/${SHELL0}`);
  await expect(page2.getByTestId('tile')).toHaveCount(1);
  const c = chip(page2, LOGS);
  await expect(c).toBeVisible({ timeout: 10_000 });
  await expect(c).toHaveAttribute('draggable', 'false');
  await expect(c).toHaveAttribute('title', /needs a writable pane/);
  await shot(page2, info, '143-reader');
  const sent = writes(page2);
  const target = await box(tile(page2, SHELL0));
  await c.dragTo(tile(page2, SHELL0), {
    targetPosition: { x: target.width * 0.9, y: target.height / 2 },
  });
  await page2.waitForTimeout(800);
  await expect(page2.getByTestId('tile')).toHaveCount(1);
  await expect(c).toBeVisible();
  expect(sent).toEqual([]);
  // Their own request, past the page: refused, the pane still parked.
  await park(page2, LOGS, false, 403);
  expect(await parked(page)).toEqual([LOGS]);
  await reader.close();
  await park(page, LOGS, false);
});

test('143 a chip dropped on a tile’s edge, its middle or a divider wakes the pane there, with one request; a drop nothing takes leaves it parked', async ({
  page,
  request,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  await page.goto(`/p/${SHELL0}`);
  await paneLoaded(page);
  await settled(page);
  const pane = page.getByTestId('pane');
  await sleep(page, LOGS);
  const c = chip(page, LOGS);
  await expect(c).toHaveAttribute('draggable', 'true');
  await expect(c).toHaveAttribute(
    'title',
    /a drag onto a tile or a divider wakes it there, onto the strip wakes it as a tab/,
  );
  const sent = writes(page);
  // Where nothing takes it, the keys: still parked, nothing sent. (The
  // strip takes it since spec 151: woken, a tab, no tile.)
  await c.dragTo(page.getByTestId('input'));
  await page.waitForTimeout(500);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(c).toBeVisible();
  expect(sent).toEqual([]);
  expect(await parked(page)).toEqual([LOGS]);
  // The right part of the lone tile: two columns, the pane on the right,
  // focused and awake, and the tile never drew it parked.
  await watchLater(page, LOGS);
  const target = await box(tile(page, SHELL0));
  await c.dragTo(tile(page, SHELL0), {
    targetPosition: { x: target.width * 0.9, y: target.height / 2 },
  });
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect(pane).toHaveAttribute('data-panes', `${SHELL0} ${LOGS}`);
  await expect(pane).toHaveAttribute('data-layout', 'custom');
  await expect(tile(page, LOGS)).toHaveAttribute('data-focused', '');
  await expect(c).toHaveCount(0);
  await placed(async () => {
    const a = await box(tile(page, SHELL0));
    const b = await box(tile(page, LOGS));
    return b.x > a.x + a.width / 2 && Math.abs(a.y - b.y) < 4;
  });
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
  await expect(tab(page, LOGS)).toBeVisible({ timeout: 10_000 });
  await expect(tile(page, LOGS).getByTestId('pane-later')).toHaveCount(0);
  expect(await sawLater(page)).toBe(false);
  // One request, and only the mark in it.
  expect(sent).toEqual([{ url: `/v1/panes/${LOGS}/later`, body: '{"later":false}' }]);
  await shot(page, info, '143-chip-edge');
  // The middle of a tile: the pane takes its place, the count unchanged.
  await page.goto(`/p/${SHELL0},${RO}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await settled(page);
  await sleep(page, LOGS);
  sent.length = 0;
  await chip(page, LOGS).dragTo(tile(page, RO));
  await expect(pane).toHaveAttribute('data-panes', `${SHELL0} ${LOGS}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect(tile(page, LOGS)).toHaveAttribute('data-focused', '');
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
  await expect(tile(page, LOGS).getByTestId('pane-later')).toHaveCount(0);
  expect(sent.filter((s) => s.url.endsWith('/later'))).toHaveLength(1);
  await shot(page, info, '143-chip-middle');
  // A divider: the pane is laid across that split, on the pointer's half.
  await page.goto(`/p/${SHELL0},${RO}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await settled(page);
  await sleep(page, LOGS);
  sent.length = 0;
  const divider = page.getByTestId('divider').first();
  const d = await box(divider);
  await chip(page, LOGS).hover();
  await page.mouse.down();
  // Two moves: the first starts the drag, the second is over the divider.
  await divider.hover({ position: { x: d.width / 2, y: d.height * 0.2 }, force: true });
  await divider.hover({ position: { x: d.width / 2, y: d.height * 0.2 + 4 }, force: true });
  await expect(page.getByTestId('across')).toBeVisible();
  await page.mouse.up();
  await expect(page.getByTestId('tile')).toHaveCount(3);
  await expect(pane).toHaveAttribute('data-panes', `${SHELL0} ${RO} ${LOGS}`);
  await expect(tile(page, LOGS)).toHaveAttribute('data-focused', '');
  await expect
    .poll(
      async () => {
        const area = await box(page.locator('.mx-area'));
        const a = await box(tile(page, SHELL0));
        const l = await box(tile(page, LOGS));
        return (l.y < a.y && l.width > area.width - 12) ||
          (l.x > a.x && l.height > area.height - 12)
          ? 'across'
          : JSON.stringify({ area, a, l });
      },
      { timeout: 5000 },
    )
    .toBe('across');
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
  expect(sent.filter((s) => s.url.endsWith('/later'))).toHaveLength(1);
  await shot(page, info, '143-chip-across');
  await page.goto('/');
  await expect(page.getByTestId('panes')).toBeVisible();
  await atRest(request, 'work:0', 'work:1');
});

// The panes split off are killed after the test, newest first.
const made: string[] = [];
async function split(request: APIRequestContext, target: string, n: number) {
  for (let i = 0; i < n; i++) {
    made.push(await control(request, '/split', { target, dir: 'h' }));
    await control(request, '/select-layout', { target: target.split('.')[0], layout: 'tiled' });
  }
}

test('143 eight open: a chip on a divider is refused and stays parked; on a tile’s edge it takes the tile’s place, awake', async ({
  page,
  request,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1400, height: 900 });
  // Window 0 is given back as it was found: the splits re-tile it.
  const before = await control(request, '/layout', { target: 'work:0' });
  try {
    // Eight panes of window 0, and the logs pane alone in its window
    // parked: no fit of the tiles touches the parked pane's window.
    await split(request, 'work:0.0', 6);
    await signIn(page);
    await expect(
      page.locator(`[data-testid="pane-row"][data-address="${HOST}/work/0.7"]`),
    ).toBeVisible({ timeout: 10_000 });
    const eight = Array.from({ length: 8 }, (_, i) => `${HOST}/work/0.${i}`);
    await page.goto(`/p/${eight.join(',')}`);
    await expect(page.getByTestId('tile')).toHaveCount(8);
    await settled(page);
    await park(page, LOGS, true);
    const one = page.getByTestId('minimised-tab');
    await expect(one).toHaveCount(1, { timeout: 10_000 });
    await expect(one).toHaveAttribute('draggable', 'true');
    await expect.poll(async () => (await parked(page)).length, { timeout: 5000 }).toBe(1);
    await settled(page);
    const sent = writes(page);
    const divider = page.getByTestId('divider').first();
    const d = await box(divider);
    await one.hover();
    await page.mouse.down();
    await divider.hover({ position: { x: d.width / 2, y: d.height * 0.2 }, force: true });
    await divider.hover({ position: { x: d.width / 2, y: d.height * 0.2 + 4 }, force: true });
    await expect(page.getByTestId('across')).toBeVisible();
    await page.mouse.up();
    await expect(page.getByTestId('toast').filter({ hasText: 'up to 8 panes' })).toBeVisible();
    await expect(page.getByTestId('tile')).toHaveCount(8);
    await expect(one).toHaveCount(1);
    expect(sent).toEqual([]);
    expect(await parked(page)).toHaveLength(1);
    // An edge is the middle now: the pane takes that tile's place.
    const target = await box(tile(page, SHELL0));
    await one.dragTo(tile(page, SHELL0), {
      targetPosition: { x: target.width * 0.9, y: target.height / 2 },
    });
    await expect(page.getByTestId('tile')).toHaveCount(8);
    await expect(tile(page, SHELL0)).toHaveCount(0);
    await expect(one).toHaveCount(0);
    await expect(page.locator('[data-testid="tile"][data-focused]')).toHaveAttribute(
      'data-pane',
      LOGS,
    );
    await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
    expect(sent).toHaveLength(1);
    expect(sent[0].url).toBe(`/v1/panes/${LOGS}/later`);
    expect(sent[0].body).toBe('{"later":false}');
    await shot(page, info, '143-chip-eight');
    await page.goto('/');
    await expect(page.getByTestId('panes')).toBeVisible();
  } finally {
    for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
    await control(request, '/select-layout', { target: 'work:0', layout: before });
  }
  await atRest(request, 'work:0', 'work:1');
  await expect
    .poll(() => control(request, '/layout', { target: 'work:0' }), { timeout: 10_000 })
    .toBe(before);
});
