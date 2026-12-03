import { expect, test, type Page } from '@playwright/test';
import { atRest, control, HOST, settled, SHELL0, shot, signIn } from './fixtures';

// tmux numbers a window's panes by place, so a pane killed in a window
// renumbers the ones after it. One kill closes one tile: the others
// follow their panes by id to the new addresses, whichever of their
// reads had come back when the listing did, and whether or not a tile
// had drawn a frame yet. What the page kept for an address says nothing
// about which pane a tile is for.

const BOB = 'bob-desktop/work/0.0';
const at = (i: number) => `${HOST}/work/1.${i}`;
// Every pane of the window, in the window's order: the tiles laid out as
// the window is move no pane of it.
const OPEN = [0, 1, 2, 3, 4, 5].map(at);

const tiles = (page: Page) => page.getByTestId('tile');
const tileOf = (page: Page, id: string) =>
  page.locator(`[data-testid="tile"][data-pane-id="${id}"]`);

// The window's panes as the listing has them: id by address.
async function listed(page: Page): Promise<Map<string, string>> {
  const r = await page.request.get('/v1/panes', { headers: { 'X-Muxway-Client': 'e2e' } });
  const { panes } = (await r.json()) as { panes: { address: string; pane_id: string }[] };
  return new Map(
    panes.filter((p) => p.address.startsWith(`${HOST}/work/1.`)).map((p) => [p.address, p.pane_id]),
  );
}

// The addresses whose read has answered with a frame since the call.
function frames(page: Page) {
  const seen = new Set<string>();
  page.on('response', (r) => {
    const m = /\/v1\/panes\/(.+)$/.exec(decodeURIComponent(new URL(r.url()).pathname));
    if (m && r.request().method() === 'GET' && r.status() === 200) seen.add(m[1]);
  });
  return seen;
}

// Holds the reads of the addresses given until the returned function is
// called; a read held is a frame the page does not have yet.
async function hold(page: Page, addresses: string[]) {
  let release = () => {};
  const gate = new Promise<void>((done) => (release = done));
  await page.route(
    (url) => addresses.some((a) => decodeURIComponent(url.pathname) === `/v1/panes/${a}`),
    async (route) => {
      await gate;
      await route.fallback().catch(() => undefined);
    },
  );
  return release;
}

const made: string[] = [];
test.beforeEach(async ({ request }) => {
  for (let i = 0; i < 5; i++) {
    made.push(await control(request, '/split', { target: 'work:1.0', dir: 'h' }));
    await control(request, '/select-layout', { target: 'work:1', layout: 'tiled' });
  }
});
test.afterEach(async ({ page, request }) => {
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.goto('/');
  for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
  await atRest(request, 'work:1');
});

// Eight tiles open, six of them the window's, each showing the pane the
// listing has at its address.
async function eight(page: Page) {
  await page.goto(`/p/${SHELL0},${BOB},${OPEN.join(',')}`);
  await expect(tiles(page)).toHaveCount(8);
  await settled(page);
  let before = new Map<string, string>();
  await expect(async () => {
    before = await listed(page);
    expect(before.size).toBe(6);
    for (const [a, id] of before)
      await expect(tileOf(page, id)).toHaveAttribute('data-pane', a, { timeout: 500 });
  }).toPass({ timeout: 15_000 });
  return before;
}

// Every pane the listing has in the window has its tile, at the address
// the listing gives it.
async function followed(page: Page) {
  await expect(async () => {
    const now = await listed(page);
    expect(now.size).toBe(5);
    for (const [a, id] of now)
      await expect(tileOf(page, id)).toHaveAttribute('data-pane', a, { timeout: 500 });
  }).toPass({ timeout: 12_000 });
  await expect(tiles(page)).toHaveCount(7);
}

test('142 a pane killed under eight tiles closes one: the others follow their panes by id, whatever the page had kept for their addresses', async ({
  page,
  request,
}, info) => {
  await signIn(page);
  const seen = frames(page);
  const before = await eight(page);
  await expect.poll(() => OPEN.every((a) => seen.has(a)), { timeout: 10_000 }).toBe(true);
  await shot(page, info, '142-before-kill');
  // The frames the page keeps for the window's addresses are from before
  // the kill: only the last address is read again, and finds no pane.
  const victim = before.get(at(1))!;
  const release = await hold(page, OPEN.slice(0, 5));
  await control(request, '/kill-pane', { target: victim });
  made.splice(made.indexOf(victim), 1);
  await followed(page);
  await expect(tileOf(page, victim)).toHaveCount(0);
  // The reads come back: every tile draws its own pane, and none leaves.
  seen.clear();
  release();
  await expect
    .poll(() => OPEN.slice(0, 5).every((a) => seen.has(a)), { timeout: 10_000 })
    .toBe(true);
  await followed(page);
  await expect(page.getByTestId('toast').filter({ hasText: 'is gone' })).toHaveCount(1);
  await expect(page.getByTestId('toast').filter({ hasText: `${at(1)} is gone` })).toHaveCount(1);
  await shot(page, info, '142-after-kill');
});

test('142 a tile that has drawn no frame yet follows its pane too', async ({ page, request }) => {
  await signIn(page);
  // The read of one address never answers: its tile knows its pane from
  // the listing alone.
  const release = await hold(page, [at(3)]);
  const seen = frames(page);
  const before = await eight(page);
  await expect
    .poll(() => OPEN.filter((a) => a !== at(3)).every((a) => seen.has(a)), { timeout: 10_000 })
    .toBe(true);
  expect(seen.has(at(3))).toBe(false);
  const victim = before.get(at(1))!;
  await control(request, '/kill-pane', { target: victim });
  made.splice(made.indexOf(victim), 1);
  await followed(page);
  await expect(tileOf(page, victim)).toHaveCount(0);
  await expect(page.getByTestId('toast').filter({ hasText: 'is gone' })).toHaveCount(1);
  release();
  await followed(page);
});
