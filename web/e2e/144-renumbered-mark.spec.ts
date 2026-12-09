import { expect, test, type APIResponse, type Page } from '@playwright/test';
import { atRest, control, HOST, RO_TOKEN, settled, SHELL0, shot, signIn } from './fixtures';

// A later mark is its pane's, not its address's. A pane of a window
// parked from outside the page, with other panes of that window open as
// tiles, has the page arrange the window, and the host renumbers it: the
// parked pane lands on an address a tile held a moment before. No tile
// closes for that and the pane is not woken: each tile is judged by its
// own pane, and a mark asked here stays with the pane it was asked for.

const ARRANGE = !!process.env.MX_ARRANGE;
const RO = `${HOST}/work/0.1`;
const at = (i: number) => `${HOST}/work/1.${i}`;
const hdr = { 'X-Muxway-Client': 'e2e' };

const tiles = (page: Page) => page.getByTestId('tile');
const tileOf = (page: Page, id: string) =>
  page.locator(`[data-testid="tile"][data-pane-id="${id}"]`);
const chips = (page: Page) => page.getByTestId('minimised-tab');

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
interface Listed {
  address: string;
  pane_id: string;
  later?: boolean;
}
// The host's panes as the listing has them.
async function listed(page: Page): Promise<Listed[]> {
  const r = await unlimited(() => page.request.get('/v1/panes', { headers: hdr }));
  return ((await r.json()) as { panes: Listed[] }).panes.filter((p) =>
    p.address.startsWith(`${HOST}/`),
  );
}
const addressOf = async (page: Page, id: string) =>
  (await listed(page)).find((p) => p.pane_id === id)?.address;
const parkedIds = async (page: Page) =>
  (await listed(page)).filter((p) => p.later).map((p) => p.pane_id);
async function park(page: Page, address: string, later: boolean) {
  const r = await unlimited(() =>
    page.request.post(`/v1/panes/${address}/later`, { headers: hdr, data: { later } }),
  );
  expect(r.status(), `${later ? 'park' : 'wake'} ${address}`).toBe(204);
}
// The marks the page sends, and every write of a page that may send none.
function sent(page: Page, all = false) {
  const out: string[] = [];
  page.on('request', (r) => {
    const path = new URL(r.url()).pathname;
    if (r.method() === 'GET' || !path.includes('/v1/')) return;
    if (all || path.endsWith('/later')) out.push(`${path} ${r.postData() ?? ''}`);
  });
  return out;
}
// The tiles are these panes, each one a tile, and stay so for a while:
// what a wrong pass does, it does a listing or two after the renumbering.
async function holds(page: Page, ids: string[]) {
  for (let i = 0; i < 6; i++) {
    await expect(tiles(page)).toHaveCount(ids.length);
    for (const id of ids) await expect(tileOf(page, id)).toHaveCount(1);
    await page.waitForTimeout(1000);
  }
}

// Window 1 is seven panes for every test here, split off the logs pane.
const made: string[] = [];
test.beforeEach(async ({ request }) => {
  test.skip(ARRANGE, 'the main environment');
  for (let i = 0; i < 6; i++) {
    made.push(await control(request, '/split', { target: 'work:1.0', dir: 'h' }));
    await control(request, '/select-layout', { target: 'work:1', layout: 'tiled' });
  }
});
test.afterEach(async ({ page, request }) => {
  await page.goto('/');
  for (const p of await listed(page)) if (p.later) await park(page, p.address, false);
  for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
  await atRest(request, 'work:0', 'work:1');
});

// Opens the tiles and answers the pane id of each, in route order, and
// the logs pane's, read from the listing first: opening some of a
// window's panes arranges the window, which may renumber it at once, and
// the tiles are then found by pane, not by the address they opened at.
async function open(page: Page, route: string[], as = page) {
  const before = await listed(page);
  const idOf = (a: string) => before.find((p) => p.address === a)!.pane_id;
  const ids = route.map(idOf);
  await as.goto(`/p/${route.join(',')}`);
  await expect(tiles(as)).toHaveCount(route.length);
  await settled(as);
  for (const id of ids) await expect(tileOf(as, id)).toHaveCount(1, { timeout: 10_000 });
  return { ids, logs: idOf(at(0)) };
}
// The logs pane parked from outside before any tile is open: the fit the
// first tiles make of the window's awake panes then numbers it onto an
// address of theirs, in the very listing that first shows them.
async function parkLogs(page: Page) {
  await park(page, at(0), true);
  await expect.poll(async () => (await parkedIds(page)).length, { timeout: 10_000 }).toBe(1);
}
const renumbered = (page: Page, id: string) =>
  expect.poll(() => addressOf(page, id), { timeout: 15_000 }).not.toBe(at(0));

test('144 security: a reader’s tiles follow a renumbering and their page writes nothing', async ({
  page,
  browser,
}, info) => {
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  const route = [1, 2, 3, 4, 5, 6].map(at);
  await parkLogs(page);
  const reader = await browser.newContext({ ignoreHTTPSErrors: true });
  const page2 = await reader.newPage();
  await page2.setViewportSize({ width: 1400, height: 900 });
  await signIn(page2, RO_TOKEN);
  // The reader's tiles first, on the window as it was; the writer's
  // then arrange it under them.
  const writes = sent(page2, true);
  const { ids, logs } = await open(page, route, page2);
  await open(page, route);
  await renumbered(page, logs);
  await holds(page2, ids);
  await expect(chips(page2)).toHaveCount(1);
  expect(await parkedIds(page)).toEqual([logs]);
  expect(writes).toEqual([]);
  await shot(page2, info, '144-reader');
  await reader.close();
});

for (const n of [6, 5]) {
  test(`144 a parked pane renumbered under ${n} tiles of its window closes none of them and stays parked`, async ({
    page,
  }, info) => {
    await page.setViewportSize({ width: 1400, height: 900 });
    await signIn(page);
    // The other window's tiles last: the window's panes not open take
    // their places (#475), so the parked pane is numbered after the
    // tiles, onto an address one of them held.
    const route = [...Array.from({ length: n }, (_, i) => at(i + 1)), SHELL0, RO];
    await parkLogs(page);
    const marks = sent(page);
    const { ids, logs } = await open(page, route);
    await renumbered(page, logs);
    await holds(page, ids);
    // Parked still, in the row and not on the strip, and nothing asked.
    expect(await parkedIds(page)).toEqual([logs]);
    await expect(chips(page)).toHaveCount(1);
    const now = (await addressOf(page, logs))!;
    await expect(chips(page)).toHaveAttribute('data-address', now);
    await expect(page.locator(`[data-testid="tab"][data-address="${now}"]`)).toHaveCount(0);
    expect(marks).toEqual([]);
    await shot(page, info, `144-renumbered-${n}`);
  });
}

test('144 a tile minimised here parks that pane and no other, wherever the host numbers it', async ({
  page,
}, info) => {
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  const route = [0, 1, 2, 3, 4, 5, 6].map(at);
  const { ids } = await open(page, route);
  const marks = sent(page);
  // The second tile: the panes after it are the ones a renumbering moves.
  const gone = ids[1];
  const rest = ids.filter((id) => id !== gone);
  await tileOf(page, gone).getByTestId('minimise').click();
  await expect.poll(() => parkedIds(page), { timeout: 10_000 }).toEqual([gone]);
  await holds(page, rest);
  expect(await parkedIds(page)).toEqual([gone]);
  await expect(chips(page)).toHaveCount(1);
  const now = (await addressOf(page, gone))!;
  await expect(chips(page)).toHaveAttribute('data-address', now);
  expect(marks).toHaveLength(1);
  expect(marks[0]).toContain('{"later":true}');
  await shot(page, info, '144-minimised');
});
