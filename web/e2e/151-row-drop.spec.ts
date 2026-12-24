import { expect, test, type APIResponse, type Locator, type Page } from '@playwright/test';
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

// The strip and the minimised row take each other's drags. A tab of the
// strip, or a tile's header, dropped on the row parks its pane exactly as
// `_` does; the row is drawn as the target while such a drag is on, also
// when it has no tabs of its own. A tab of the row dropped on the strip
// wakes its pane and makes it a tab where the mark stood, and opens no
// tile: the view, its focus and its arrangement stay. Each drop is the
// one request `_` or a click on the row's tab sends. A reader, who can
// neither park nor wake, finds neither row a target, and the hub refuses
// their mark whatever the page draws.

const ARRANGE = !!process.env.MX_ARRANGE;
const LOGS = `${HOST}/work/1.0`;
const RO = `${HOST}/work/0.1`;
const hdr = { 'X-Muxway-Client': 'e2e' };

const tile = (page: Page, a: string) => page.locator(`[data-testid="tile"][data-pane="${a}"]`);
const tab = (page: Page, a: string) => page.locator(`[data-testid="tab"][data-address="${a}"]`);
const chip = (page: Page, a: string) =>
  page.locator(`[data-testid="minimised-tab"][data-address="${a}"]`);
const row = (page: Page) => page.getByTestId('minimised');
const zone = (page: Page) => page.getByTestId('minimised-zone');
const box = async (l: Locator) => (await l.boundingBox())!;
const order = (page: Page) =>
  page
    .locator('[data-testid="tabs"] [data-testid="tab"]')
    .evaluateAll((els) => els.map((e) => e.getAttribute('data-address')));
const chips = (page: Page) =>
  page
    .getByTestId('minimised-tab')
    .evaluateAll((els) => els.map((e) => e.getAttribute('data-address')));

async function unlimited(call: () => Promise<APIResponse>): Promise<APIResponse> {
  let r = await call();
  for (let i = 0; r.status() === 429 && i < 10; i++) {
    await new Promise((f) => setTimeout(f, 500));
    r = await call();
  }
  return r;
}
type Listed = { address: string; pane_id: string; later?: boolean; later_at?: number };
async function listing(page: Page): Promise<Listed[]> {
  const r = await unlimited(() => page.request.get('/v1/panes', { headers: hdr }));
  // A page that never signed in lists nothing.
  return r.ok() ? (((await r.json()) as { panes?: Listed[] }).panes ?? []) : [];
}
const parked = async (page: Page) =>
  (await listing(page)).filter((p) => p.later).map((p) => p.address);
async function park(page: Page, address: string, later: boolean, status = 204) {
  const r = await unlimited(() =>
    page.request.post(`/v1/panes/${address}/later`, { headers: hdr, data: { later } }),
  );
  expect(r.status(), `${later ? 'park' : 'wake'} ${address}`).toBe(status);
}
async function sleep(page: Page, address: string) {
  await park(page, address, true);
  await expect(chip(page, address)).toBeVisible({ timeout: 10_000 });
  await expect(tab(page, address)).toHaveCount(0);
}
// The host keeps a parking's time in whole seconds, and the row puts two
// panes parked within one second by address: a spec that reads the row's
// order parks the next pane only once the second of this one has passed.
async function parkedBefore(page: Page, address: string) {
  const at = (await listing(page)).find((p) => p.address === address)?.later_at ?? 0;
  expect(at, `${address} is parked`).toBeGreaterThan(0);
  await expect.poll(() => Math.floor(Date.now() / 1000), { timeout: 5000 }).toBeGreaterThan(at);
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
// A drag held over a target: the press, a first move that starts the
// drag and a second that is over the target. The caller looks, then lets go.
async function hold(page: Page, from: Locator, over: () => Locator) {
  await from.hover();
  await page.mouse.down();
  const b = await box(from);
  await page.mouse.move(b.x + b.width / 2 + 6, b.y + b.height / 2 + 30, { steps: 3 });
  await page.mouse.move(b.x + b.width / 2 + 12, b.y + b.height / 2 + 60, { steps: 3 });
  const t = over();
  if (await t.count()) {
    await t.hover({ force: true });
    await t.hover({ force: true, position: { x: 30, y: 6 } });
  }
}
// Neither a mark on a tab nor the zone outlives its drag.
async function nothingDrawn(page: Page) {
  await expect(page.locator('[data-testid="tab"][data-drop]')).toHaveCount(0);
  await expect(zone(page)).toHaveCount(0);
  await expect(page.locator('[data-testid="tab"][data-dragging]')).toHaveCount(0);
}

// The pane a test made wait, cleared whatever became of the test.
let waiting = '';
test.afterEach(async ({ page, request }) => {
  for (const a of await parked(page)) await park(page, a, false);
  if (waiting) await control(request, '/notify', { pane: waiting, kind: 'working', text: '' });
  waiting = '';
});

test('151 security: a reader finds neither row a target, a forced drag sends nothing, and the hub refuses their mark both ways', async ({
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
  await expect(c).toHaveAttribute('title', /onto the strip needs a writable pane/);
  await expect(tab(page2, SHELL0)).toHaveAttribute('title', /parking it by a drag needs/);
  const sent = writes(page2);
  const before = await order(page2);
  // A tab held over the row: no zone is drawn, and the drop does nothing.
  await hold(page2, tab(page2, SHELL0), () => row(page2));
  await expect(zone(page2)).toHaveCount(0);
  await expect(row(page2)).not.toHaveAttribute('data-dropping', '');
  await shot(page2, info, '151-reader');
  await page2.mouse.up();
  // The chip forced onto the strip: nothing either.
  await c.dragTo(tab(page2, SHELL0), { force: true });
  await page2.waitForTimeout(800);
  await expect(page2.getByTestId('tile')).toHaveCount(1);
  await expect(c).toBeVisible();
  expect(await order(page2)).toEqual(before);
  expect(sent).toEqual([]);
  // Their own requests, past the page: refused, the marks unchanged.
  await park(page2, LOGS, false, 403);
  await park(page2, SHELL0, true, 403);
  expect(await parked(page)).toEqual([LOGS]);
  await reader.close();
  await park(page, LOGS, false);
});

test('151 security: a drop no drag of this page stands behind does nothing, and a host that does not park is no target', async ({
  page,
}) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  await page.goto(`/p/${SHELL0}`);
  await paneLoaded(page);
  await settled(page);
  await sleep(page, LOGS);
  const sent = writes(page);
  const before = await order(page);
  // A drop event carrying an address, on each row, with no drag begun here.
  for (const [target, address] of [
    ['[data-testid="minimised"]', SHELL0],
    ['[data-testid="tabs"]', LOGS],
    [`[data-testid="tab"][data-address="${SHELL0}"]`, LOGS],
  ]) {
    await page.evaluate(
      ([sel, a]) => {
        const dt = new DataTransfer();
        dt.setData('text/plain', a);
        dt.setData('application/json', JSON.stringify({ address: a }));
        const el = document.querySelector(sel)!;
        for (const type of ['dragenter', 'dragover', 'drop'])
          el.dispatchEvent(
            new DragEvent(type, { bubbles: true, cancelable: true, dataTransfer: dt }),
          );
      },
      [target, address],
    );
  }
  await page.waitForTimeout(800);
  expect(sent).toEqual([]);
  expect(await parked(page)).toEqual([LOGS]);
  expect(await order(page)).toEqual(before);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await park(page, LOGS, false);
  await expect(tab(page, LOGS)).toBeVisible({ timeout: 10_000 });
  // The same page told its hosts' agents do not park: no zone for a tab.
  await page.route('**/v1/hosts', async (route) => {
    const r = await route.fetch();
    const body = (await r.json()) as { hosts?: Record<string, unknown>[] };
    for (const h of body.hosts ?? []) delete h.later;
    await route.fulfill({ response: r, json: body });
  });
  await page.reload();
  await paneLoaded(page);
  await settled(page);
  await expect(tab(page, LOGS)).toHaveAttribute('title', /parking it by a drag needs/);
  await hold(page, tab(page, LOGS), () => row(page));
  await expect(zone(page)).toHaveCount(0);
  await expect(row(page)).toHaveCount(0);
  await page.mouse.up();
  await page.waitForTimeout(500);
  expect(sent).toEqual([]);
  expect(await parked(page)).toEqual([]);
});

test('151 a tab dropped on the row parks its pane, the empty row is a target laid over the view; a tab of the row dropped on the strip wakes it as a tab at the mark and opens no tile', async ({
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
  const logs = (await listing(page)).find((p) => p.address === LOGS)!;
  // The pane waits: it is parked all the same, with no question.
  waiting = logs.pane_id;
  await control(request, '/notify', { pane: logs.pane_id, kind: 'permission', text: 'run make?' });
  await expect(tab(page, LOGS)).toHaveAttribute('data-state', 'waiting', { timeout: 10_000 });
  await expect(tab(page, LOGS)).toHaveAttribute('title', /onto the minimised row to park it/);
  await expect(row(page)).toHaveCount(0);
  const sent = writes(page);
  // The empty row: drawn while the tab is dragged, over the tiles' lower
  // edge, and no tile changes its size.
  const tileBefore = await box(tile(page, SHELL0));
  await hold(page, tab(page, LOGS), () => zone(page));
  await expect(zone(page)).toBeVisible();
  await expect(zone(page)).toContainText('park for later');
  await expect(row(page)).toHaveAttribute('data-dropping', '');
  await expect(row(page)).toHaveAttribute('data-over', '');
  expect(await box(tile(page, SHELL0))).toEqual(tileBefore);
  const z = await box(row(page));
  // Over the lower edge of the tile, above the input line.
  expect(z.y).toBeLessThan(tileBefore.y + tileBefore.height);
  expect(z.y).toBeGreaterThan(tileBefore.y + tileBefore.height / 2);
  expect(z.y + z.height).toBeLessThanOrEqual((await box(page.getByTestId('input'))).y + 1);
  await shot(page, info, '151-empty-row');
  // Let go off every target first: the zone goes with the drag.
  await page.getByTestId('input').hover({ force: true });
  await page.mouse.up();
  await nothingDrawn(page);
  await expect(row(page)).toHaveCount(0);
  expect(sent).toEqual([]);
  // Now the drop: parked, the tab gone, the row's one tab, the tile as it was.
  await hold(page, tab(page, LOGS), () => zone(page));
  await expect(zone(page)).toBeVisible();
  await page.mouse.up();
  await expect(chip(page, LOGS)).toBeVisible({ timeout: 10_000 });
  await expect(tab(page, LOGS)).toHaveCount(0);
  await expect(chip(page, LOGS).getByTestId('under-later')).toContainText('!');
  await expect(pane).toHaveAttribute('data-panes', SHELL0);
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([LOGS]);
  await nothingDrawn(page);
  expect(sent).toEqual([{ url: `/v1/panes/${LOGS}/later`, body: '{"later":true}' }]);
  await shot(page, info, '151-park-tab');
  await control(request, '/notify', { pane: logs.pane_id, kind: 'working', text: '' });
  // Row → strip. The mark on the left half of the last tab: the pane
  // lands before it, not at the end; no tile opens and the focus stays.
  sent.length = 0;
  const before = (await order(page)) as string[];
  const last = before[before.length - 1];
  const lb = await box(tab(page, last));
  const c = chip(page, LOGS);
  await c.hover();
  await page.mouse.down();
  await tab(page, last).hover({ force: true, position: { x: 3, y: lb.height / 2 } });
  await tab(page, last).hover({ force: true, position: { x: 5, y: lb.height / 2 } });
  await expect(tab(page, last)).toHaveAttribute('data-drop', 'before');
  await shot(page, info, '151-wake-mark');
  await page.mouse.up();
  const want = [...before.slice(0, -1), LOGS, last];
  await expect.poll(() => order(page), { timeout: 10_000 }).toEqual(want);
  await expect(c).toHaveCount(0);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(pane).toHaveAttribute('data-panes', SHELL0);
  await expect(tile(page, SHELL0)).toHaveAttribute('data-focused', '');
  await expect(tab(page, LOGS)).not.toHaveAttribute('data-open', '');
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
  await nothingDrawn(page);
  expect(sent).toEqual([{ url: `/v1/panes/${LOGS}/later`, body: '{"later":false}' }]);
  await shot(page, info, '151-wake-tab');
  // The place holds across a reload.
  await page.reload();
  await paneLoaded(page);
  await settled(page);
  await expect.poll(() => order(page), { timeout: 10_000 }).toEqual(want);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  // The space after the last tab: the pane is the last tab.
  await sleep(page, LOGS);
  sent.length = 0;
  const strip = await box(page.getByTestId('tabs'));
  const end = await box(tab(page, last));
  const room = strip.x + strip.width - (end.x + end.width);
  await chip(page, LOGS).hover();
  await page.mouse.down();
  if (room > 12) {
    await page.mouse.move(end.x + end.width + room / 2, end.y + end.height / 2, { steps: 4 });
    await page.mouse.move(end.x + end.width + room / 2 + 2, end.y + end.height / 2, { steps: 2 });
  } else {
    await tab(page, last).hover({ force: true, position: { x: end.width - 4, y: 4 } });
    await tab(page, last).hover({ force: true, position: { x: end.width - 3, y: 5 } });
  }
  await expect(tab(page, last)).toHaveAttribute('data-drop', 'after');
  await page.mouse.up();
  await expect.poll(async () => (await order(page)).at(-1), { timeout: 10_000 }).toBe(LOGS);
  await expect(pane).toHaveAttribute('data-panes', SHELL0);
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
  expect(sent.filter((s) => s.url.endsWith('/later'))).toHaveLength(1);
  // A click on the row's tab still wakes and opens (specs 118, 131, 143).
  await sleep(page, LOGS);
  await chip(page, LOGS).click();
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect(tile(page, LOGS)).toHaveAttribute('data-focused', '');
  await page.goto('/');
  await expect(page.getByTestId('panes')).toBeVisible();
  await atRest(request, 'work:0', 'work:1');
});

test('151 a tile’s tab or header dropped on the row parks it as _ does: the other tile fills the view, and the last tile makes way', async ({
  page,
  request,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  await page.goto(`/p/${SHELL0},${LOGS}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await settled(page);
  const pane = page.getByTestId('pane');
  const sent = writes(page);
  // The tab of one of two tiles.
  await hold(page, tab(page, LOGS), () => zone(page));
  await expect(zone(page)).toBeVisible();
  await page.mouse.up();
  await expect(chip(page, LOGS)).toBeVisible({ timeout: 10_000 });
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(pane).toHaveAttribute('data-panes', SHELL0);
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([LOGS]);
  expect(sent).toEqual([{ url: `/v1/panes/${LOGS}/later`, body: '{"later":true}' }]);
  await nothingDrawn(page);
  // Back as a tile, and now its header: the row has no tab of its own.
  await chip(page, LOGS).click();
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
  await settled(page);
  sent.length = 0;
  await hold(page, tile(page, LOGS).locator('.mx-tile-head'), () => zone(page));
  await expect(zone(page)).toBeVisible();
  await shot(page, info, '151-park-header');
  await page.mouse.up();
  await expect(chip(page, LOGS)).toBeVisible({ timeout: 10_000 });
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(pane).toHaveAttribute('data-panes', SHELL0);
  expect(sent).toEqual([{ url: `/v1/panes/${LOGS}/later`, body: '{"later":true}' }]);
  // The last tile: what _ on it does. The next awake pane of the strip
  // takes the tile; the parked one is the row's.
  await parkedBefore(page, LOGS);
  sent.length = 0;
  await hold(page, tab(page, SHELL0), () => row(page));
  await expect(zone(page)).toBeVisible();
  await page.mouse.up();
  await expect(chip(page, SHELL0)).toBeVisible({ timeout: 10_000 });
  await expect(tile(page, SHELL0)).toHaveCount(0);
  await expect
    .poll(async () => (await parked(page)).sort(), { timeout: 5000 })
    .toEqual([SHELL0, LOGS].sort());
  // The row is oldest parking first: the pane parked last is its last tab.
  expect(await chips(page)).toEqual([LOGS, SHELL0]);
  expect(sent).toEqual([{ url: `/v1/panes/${SHELL0}/later`, body: '{"later":true}' }]);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(tile(page, RO)).toBeVisible();
  await park(page, SHELL0, false);
  await park(page, LOGS, false);
  await page.goto('/');
  await expect(page.getByTestId('panes')).toBeVisible();
  await atRest(request, 'work:0', 'work:1');
});

test('151 the hub refuses the wake: a toast, the pane back in the row, no tab', async ({
  page,
}) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  await page.goto(`/p/${SHELL0}`);
  await paneLoaded(page);
  await settled(page);
  await sleep(page, LOGS);
  // The grant went between the listing and the drop: the hub says 403.
  await page.route(`**/v1/panes/${LOGS}/later`, (route) =>
    route.request().method() === 'POST'
      ? route.fulfill({
          status: 403,
          contentType: 'application/json',
          body: JSON.stringify({ error: { code: 'forbidden', message: 'no write grant' } }),
        })
      : route.continue(),
  );
  await chip(page, LOGS).dragTo(tab(page, SHELL0));
  await expect(page.getByTestId('toast').filter({ hasText: LOGS })).toBeVisible();
  await expect(chip(page, LOGS)).toBeVisible({ timeout: 10_000 });
  await expect(tab(page, LOGS)).toHaveCount(0);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  expect(await parked(page)).toEqual([LOGS]);
  await page.unroute(`**/v1/panes/${LOGS}/later`);
  await park(page, LOGS, false);
});
