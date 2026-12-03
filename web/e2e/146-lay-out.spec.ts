import {
  expect,
  test,
  type APIRequestContext,
  type APIResponse,
  type Page,
} from '@playwright/test';
import { atRest, control, HOST, RO_TOKEN, settled, SHELL0, shot, signIn } from './fixtures';

// The arrangement button is always there (#380): with one tile, ▦ and l
// open the panes of the strip as tiles, arranged, the pane that was shown
// focused; the parked panes stay in their row and are not woken; past
// eight, the eight along the strip from the pane shown. With several
// tiles it cycles the arrangements as before. It is disabled with one
// tile only when the strip holds nothing else (the arrange environment,
// where every pane can be parked).

const ARRANGE = !!process.env.MX_ARRANGE;
const RO = `${HOST}/work/0.1`;
const LOGS = `${HOST}/work/1.0`;
const BOB = 'bob-desktop/work/0.0';
const hdr = { 'X-Muxway-Client': 'e2e' };

const tile = (page: Page, a: string) => page.locator(`[data-testid="tile"][data-pane="${a}"]`);
const rowOf = (page: Page, a: string) =>
  page.locator(`[data-testid="minimised-tab"][data-address="${a}"]`);
const tabs = (page: Page) =>
  page
    .locator('[data-testid="tabs"] [data-testid="tab"]')
    .evaluateAll((els) => els.map((e) => e.getAttribute('data-address') ?? ''));
const open = async (page: Page) =>
  ((await page.getByTestId('pane').getAttribute('data-panes')) ?? '').split(' ');

async function unlimited(call: () => Promise<APIResponse>): Promise<APIResponse> {
  let r = await call();
  for (let i = 0; r.status() === 429 && i < 10; i++) {
    await new Promise((f) => setTimeout(f, 500));
    r = await call();
  }
  return r;
}
async function parked(page: Page) {
  const r = await unlimited(() => page.request.get('/v1/panes', { headers: hdr }));
  // A test skipped before it signed in has no listing to read.
  const { panes } = (await r.json()) as { panes?: { address: string; later?: boolean }[] };
  return (panes ?? []).filter((p) => p.later).map((p) => p.address);
}
async function park(page: Page, address: string, later: boolean) {
  const r = await unlimited(() =>
    page.request.post(`/v1/panes/${address}/later`, { headers: hdr, data: { later } }),
  );
  expect(r.status(), `${later ? 'park' : 'wake'} ${address}`).toBe(204);
}
// What the page sends that is not a read or the desk, and what the hub
// answered it.
function writes(page: Page) {
  const sent: string[] = [];
  page.on('response', (r) => {
    const q = r.request();
    const u = q.url();
    if (q.method() === 'GET' || !u.includes('/v1/') || u.includes('/desk')) return;
    sent.push(`${q.method()} ${new URL(u).pathname} ${r.status()}`);
  });
  return sent;
}
async function alone(page: Page, address: string) {
  await page.goto(`/p/${address}`);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(tile(page, address)).toBeVisible();
  await settled(page);
}

const made: string[] = [];
async function splits(request: APIRequestContext, n: number) {
  for (let i = 0; i < n; i++) {
    made.push(await control(request, '/split', { target: 'work:1.0', dir: 'h' }));
    await control(request, '/select-layout', { target: 'work:1', layout: 'tiled' });
  }
}

test.afterEach(async ({ page, request }) => {
  for (const a of await parked(page)) await park(page, a, false);
  for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
  if (!ARRANGE) await atRest(request, 'work:0', 'work:1');
});

test('146 security: a reader’s ▦ opens only their strip, wakes nothing and writes nothing', async ({
  page,
  browser,
}, info) => {
  test.skip(ARRANGE, 'the main environment has the reader');
  await signIn(page);
  await park(page, LOGS, true);
  const reader = await browser.newContext({ ignoreHTTPSErrors: true });
  const page2 = await reader.newPage();
  await page2.setViewportSize({ width: 1400, height: 900 });
  await signIn(page2, RO_TOKEN);
  const sent = writes(page2);
  await alone(page2, SHELL0);
  await expect(rowOf(page2, LOGS)).toBeVisible({ timeout: 10_000 });
  const strip = await tabs(page2);
  expect(strip).toEqual([SHELL0, RO]);
  await page2.getByTestId('arrange').click();
  await expect(page2.getByTestId('pane')).toHaveAttribute('data-panes', strip.join(' '));
  await expect(page2.getByTestId('tile')).toHaveCount(2);
  // Nothing of another host, and the parked pane is still the row's.
  await expect(tile(page2, BOB)).toHaveCount(0);
  await expect(tile(page2, LOGS)).toHaveCount(0);
  await expect(rowOf(page2, LOGS)).toBeVisible();
  await expect(tile(page2, RO).locator('.mx-tile-head')).toContainText('read-only');
  await shot(page2, info, '146-reader');
  await page2.waitForTimeout(1500);
  // No wake, no input. The view asks a fit for the window its tiles
  // fill, as it does for anyone, and the hub refuses a reader's.
  for (const s of sent) expect(s).toMatch(/^POST \/v1\/panes\/[^ ]+\/resize 403$/);
  expect(await parked(page)).toEqual([LOGS]);
  await reader.close();
});

test('146 one tile: ▦ lays out the strip, the pane shown focused, the parked pane left in its row; again cycles; the count’s last arrangement comes back; l does the same', async ({
  page,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  await park(page, LOGS, true);
  await alone(page, RO);
  await expect(rowOf(page, LOGS)).toBeVisible({ timeout: 10_000 });
  const strip = await tabs(page);
  expect(strip).toContain(SHELL0);
  expect(strip).toContain(BOB);
  expect(strip).not.toContain(LOGS);
  const n = strip.length;
  const arrange = page.getByTestId('arrange');
  const pane = page.getByTestId('pane');
  await expect(arrange).toBeEnabled();
  await expect(arrange).toHaveAttribute('title', `lay out the strip's ${n} panes (l)`);
  await expect(page.getByTestId('equal')).toBeDisabled();
  await shot(page, info, '146-one-tile');
  const sent = writes(page);
  await arrange.click();
  await expect(pane).toHaveAttribute('data-panes', strip.join(' '));
  await expect(page.getByTestId('tile')).toHaveCount(n);
  await expect(pane).toHaveAttribute('data-layout', n >= 4 ? 'grid' : 'row');
  await expect(tile(page, RO)).toHaveAttribute('data-focused', '');
  await expect(tile(page, LOGS)).toHaveCount(0);
  await expect(rowOf(page, LOGS)).toBeVisible();
  await settled(page);
  await shot(page, info, '146-laid-out');
  expect(sent.filter((s) => s.includes('/later'))).toEqual([]);
  expect(await parked(page)).toEqual([LOGS]);
  // With several tiles the button is what it was: the next arrangement.
  const first = await pane.getAttribute('data-layout');
  await expect(arrange).toHaveAttribute('title', /^next arrangement \(l\)/);
  await arrange.click();
  await expect(pane).not.toHaveAttribute('data-layout', first!);
  const second = (await pane.getAttribute('data-layout'))!;
  await arrange.click();
  await expect(pane).not.toHaveAttribute('data-layout', second);
  const chosen = (await pane.getAttribute('data-layout'))!;
  expect(chosen).not.toBe(first);
  // Zoomed in, the button brings the strip back in the arrangement the
  // view last had for that many tiles.
  await page.keyboard.press('z');
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(tile(page, RO)).toBeVisible();
  await settled(page);
  await arrange.click();
  await expect(page.getByTestId('tile')).toHaveCount(n);
  await expect(pane).toHaveAttribute('data-layout', chosen);
  await expect(tile(page, RO)).toHaveAttribute('data-focused', '');
  // The key is the button.
  await settled(page);
  await page.keyboard.press('z');
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await settled(page);
  await page.keyboard.press('l');
  await expect(pane).toHaveAttribute('data-panes', strip.join(' '));
  await expect(pane).toHaveAttribute('data-layout', chosen);
  await page.keyboard.press('l');
  await expect(pane).not.toHaveAttribute('data-layout', chosen);
});

test('146 more than eight in the strip: the eight along it from the pane shown, the rest stay tabs', async ({
  page,
  request,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1600, height: 1000 });
  await splits(request, 6);
  await signIn(page);
  await expect(page.getByTestId('pane-row')).not.toHaveCount(0);
  await alone(page, BOB);
  await expect.poll(async () => (await tabs(page)).length, { timeout: 15_000 }).toBeGreaterThan(8);
  const strip = await tabs(page);
  const at = strip.indexOf(BOB);
  const taken = new Set(Array.from({ length: 8 }, (_, i) => strip[(at + i) % strip.length]));
  const want = strip.filter((a) => taken.has(a));
  const left = strip.filter((a) => !taken.has(a));
  expect(left.length).toBe(strip.length - 8);
  await expect(page.getByTestId('arrange')).toHaveAttribute(
    'title',
    "lay out the strip's 8 panes (l)",
  );
  await page.getByTestId('arrange').click();
  await expect(page.getByTestId('tile')).toHaveCount(8);
  // The host numbers a window's panes anew once the view lays it out, so
  // the tiles of window 1 are counted, the others named.
  const now = await open(page);
  const w1 = (a: string) => a.startsWith(`${HOST}/work/1.`);
  expect(now.filter((a) => !w1(a))).toEqual(want.filter((a) => !w1(a)));
  expect(now.filter(w1).length).toBe(want.filter(w1).length);
  await expect(page.getByTestId('pane')).toHaveAttribute('data-layout', 'grid');
  await expect(tile(page, BOB)).toHaveAttribute('data-focused', '');
  expect((await tabs(page)).length).toBe(strip.length);
  await settled(page);
  await shot(page, info, '146-eight-of-many');
});

test('146 arrange: nothing else in the strip, ▦ is off and says why; the window’s panes woken, it opens them', async ({
  page,
}, info) => {
  test.skip(!ARRANGE, 'the arrange environment, where every pane can be parked');
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  const all = [0, 1, 2].map((i) => `${HOST}/work/0.${i}`);
  await park(page, all[1], true);
  await park(page, all[2], true);
  await alone(page, all[0]);
  await expect(page.getByTestId('minimised-tab')).toHaveCount(2, { timeout: 10_000 });
  expect(await tabs(page)).toEqual([all[0]]);
  const arrange = page.getByTestId('arrange');
  await expect(arrange).toBeDisabled();
  await expect(arrange).toHaveAttribute('title', 'no other pane in the strip to lay out');
  await page.keyboard.press('l');
  await page.waitForTimeout(500);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await shot(page, info, '146-nothing-else');
  await park(page, all[1], false);
  await park(page, all[2], false);
  await expect.poll(async () => (await tabs(page)).length, { timeout: 10_000 }).toBe(3);
  await expect(arrange).toBeEnabled();
  await arrange.click();
  await expect(page.getByTestId('tile')).toHaveCount(3);
  await expect(tile(page, all[0])).toHaveAttribute('data-focused', '');
});
