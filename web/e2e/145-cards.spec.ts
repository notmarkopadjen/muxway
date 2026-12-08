import {
  expect,
  test,
  type APIRequestContext,
  type APIResponse,
  type Locator,
  type Page,
} from '@playwright/test';
import { atRest, control, HOST, RO_TOKEN, settled, SHELL0, shot, signIn } from './fixtures';

// The status cards under the pane list: one card per status that has
// panes (waiting, working, sleeping, quiet), each an itemised list. A
// click on a card opens its panes as tiles in an even split, Shift adds
// them to the panes the desk holds, a row opens its pane alone; a card
// of more than eight opens the first eight and says so. The sleeping
// card wakes what it opens, where the token may: a reader gets the tile
// with its mark, sends nothing, and the hub refuses their wake.

const ARRANGE = !!process.env.MX_ARRANGE;
const RO = `${HOST}/work/0.1`;
const LOGS = `${HOST}/work/1.0`;
const BOB = 'bob-desktop/work/0.0';
const hdr = { 'X-Muxway-Client': 'e2e' };
const w1 = (i: number) => `${HOST}/work/1.${i}`;

const card = (page: Page, kind: string) =>
  page.locator(`[data-testid="card"][data-card="${kind}"]`);
const rows = (l: Locator) =>
  l.getByTestId('card-row').evaluateAll((els) => els.map((e) => e.getAttribute('data-address')));
const kinds = (page: Page) =>
  page.getByTestId('card').evaluateAll((els) => els.map((e) => e.getAttribute('data-card')));
const tile = (page: Page, a: string) => page.locator(`[data-testid="tile"][data-pane="${a}"]`);
const box = async (l: Locator) => (await l.boundingBox())!;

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
async function listing(page: Page) {
  const r = await unlimited(() => page.request.get('/v1/panes', { headers: hdr }));
  return (
    (await r.json()) as {
      panes: { address: string; pane_id: string; later?: boolean; attention?: { kind: string } }[];
    }
  ).panes;
}
const parked = async (page: Page) =>
  (await listing(page)).filter((p) => p.later).map((p) => p.address);
async function park(page: Page, address: string, later: boolean, status = 204) {
  const r = await unlimited(() =>
    page.request.post(`/v1/panes/${address}/later`, { headers: hdr, data: { later } }),
  );
  expect(r.status(), `${later ? 'park' : 'wake'} ${address}`).toBe(status);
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

// Panes split off window 1, each titled as a Claude pane at rest, so the
// lens has a harness to call quiet. Killed after each test, newest first.
const made: string[] = [];
async function harnesses(request: APIRequestContext, n: number) {
  for (let i = 0; i < n; i++) {
    const id = await control(request, '/split', { target: 'work:1.0', dir: 'h' });
    made.push(id);
    await control(request, '/select-layout', { target: 'work:1', layout: 'tiled' });
    await control(request, '/rename', { what: 'title', target: id, name: `✳ idle ${i + 1}` });
  }
}
const back = async (page: Page) => {
  await page.getByTestId('back').click();
  await expect(page.getByTestId('panes')).toBeVisible();
};

test.afterEach(async ({ page, request }) => {
  for (const a of await parked(page)) await park(page, a, false);
  for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
  for (const t of ['work:0.0', 'work:0.1']) {
    const pane = await control(request, '/pane-id', { target: t });
    await control(request, '/notify', { pane, kind: 'working', text: '' });
    await control(request, '/rename', { what: 'title', target: t, name: 'test-pane' });
  }
  await atRest(request, 'work:0', 'work:1');
});

test('145 security: a reader’s cards hold only their listing; their click on the sleeping card wakes nothing and sends nothing, and the hub refuses their wake', async ({
  page,
  browser,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await signIn(page);
  await park(page, LOGS, true);
  await expect(card(page, 'sleeping').getByTestId('card-row')).toHaveCount(1, { timeout: 10_000 });
  const reader = await browser.newContext({ ignoreHTTPSErrors: true });
  const page2 = await reader.newPage();
  await page2.setViewportSize({ width: 1400, height: 900 });
  await signIn(page2, RO_TOKEN);
  await expect.poll(() => rows(card(page2, 'sleeping')), { timeout: 10_000 }).toEqual([LOGS]);
  // Nothing in a card that the reader's own listing lacks: the other
  // host, which this token does not name, is in none.
  const mine = (await listing(page2)).map((p) => p.address);
  expect(mine).not.toContain(BOB);
  for (const a of await rows(page2.getByTestId('cards'))) expect(mine).toContain(a);
  await shot(page2, info, '145-reader');
  const sent = writes(page2);
  await card(page2, 'sleeping').getByTestId('card-open').click();
  await expect(page2.getByTestId('pane')).toHaveAttribute('data-panes', LOGS);
  // The tile is up with its mark: a reader's parked pane stays parked.
  await expect(tile(page2, LOGS).getByTestId('pane-later')).toBeVisible({ timeout: 10_000 });
  await page2.waitForTimeout(1500);
  expect(sent).toEqual([]);
  expect(await parked(page)).toEqual([LOGS]);
  await park(page2, LOGS, false, 403);
  expect(await parked(page)).toEqual([LOGS]);
  await reader.close();
});

test('145 the cards: one per status in reading order; a row opens its pane, a click the card’s panes in an even split, Shift adds to the desk, the sleeping card wakes', async ({
  page,
  request,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1400, height: 900 });
  await harnesses(request, 3);
  let quiet = [w1(1), w1(2), w1(3)];
  // A Claude pane with a question, and one whose turn runs.
  await control(request, '/rename', { what: 'title', target: 'work:0.0', name: '✳ building' });
  await control(request, '/rename', { what: 'title', target: 'work:0.1', name: '✳ reading' });
  const pane0 = await control(request, '/pane-id', { target: 'work:0.0' });
  const pane1 = await control(request, '/pane-id', { target: 'work:0.1' });
  await control(request, '/notify', { pane: pane0, kind: 'question', text: 'ship it?' });
  await control(request, '/notify', { pane: pane1, kind: 'working', text: '' });
  await signIn(page);
  await park(page, LOGS, true);
  const logsId = (await listing(page)).find((p) => p.address === LOGS)!.pane_id;
  // One of the three at rest ended a turn and its notice was looked at
  // (#411): it calls for nothing, so it stays in the quiet card.
  await control(request, '/notify', { pane: made[0], kind: 'done', text: '' });
  const ended = async () => (await listing(page)).find((p) => p.pane_id === made[0]);
  await expect.poll(async () => (await ended())?.attention?.kind, { timeout: 15_000 }).toBe('done');
  const looked = await page.request.post(`/v1/panes/${(await ended())!.address}/input`, {
    headers: { 'X-Muxway-Client': 'e2e' },
    data: { key: 'Down' },
  });
  expect(looked.ok(), 'the key is taken').toBe(true);
  const cards = page.getByTestId('cards');
  await expect
    .poll(() => kinds(page), { timeout: 15_000 })
    .toEqual(['waiting', 'working', 'sleeping', 'quiet']);
  // A view of some of window 1's panes lays the window out for its
  // tiles, and the host numbers the panes anew: back on the list the
  // cards are read again, and the three at rest are whichever addresses
  // the three hold now.
  const settledCards = async () => {
    await expect.poll(() => rows(card(page, 'waiting')), { timeout: 20_000 }).toEqual([SHELL0]);
    await expect.poll(() => rows(card(page, 'working')), { timeout: 20_000 }).toEqual([RO]);
    await expect
      .poll(async () => (await rows(card(page, 'quiet'))).length, { timeout: 20_000 })
      .toBe(3);
    for (const name of ['idle 1', 'idle 2', 'idle 3'])
      await expect(card(page, 'quiet')).toContainText(name);
    return (await rows(card(page, 'quiet'))) as string[];
  };
  expect(await settledCards()).toEqual(quiet);
  // The ended turn is one of the quiet three, with its check in the row.
  await expect(card(page, 'quiet').getByTestId('turn')).toHaveCount(1);
  await expect(card(page, 'waiting').getByTestId('turn')).toHaveCount(0);
  expect(await rows(card(page, 'sleeping'))).toEqual([LOGS]);
  // A plain shell is in no card.
  await expect(page.locator(`[data-testid="pane-row"][data-address="${BOB}"]`)).toBeVisible();
  expect(await rows(cards)).not.toContain(BOB);
  // The heading counts, a row carries its badge, its name and its host.
  await expect(card(page, 'quiet').getByTestId('card-open')).toContainText('quiet · 3');
  const asked = card(page, 'waiting').getByTestId('card-row');
  await expect(asked.getByTestId('badge')).toHaveAttribute('data-kind', 'question');
  await expect(asked).toContainText('building');
  await expect(asked).toContainText(HOST);
  await expect(card(page, 'working').getByTestId('working')).toBeVisible();
  await expect(card(page, 'sleeping').getByTestId('badge')).toHaveAttribute('data-kind', 'later');
  // Any toast of the question is out of the way before the screenshot.
  await expect(page.getByTestId('toast')).toHaveCount(0, { timeout: 15_000 });
  await card(page, 'quiet').scrollIntoViewIfNeeded();
  await shot(page, info, '145-cards');
  // The filter narrows the cards with the list.
  await page.getByTestId('filter').fill('work/1.');
  await expect.poll(() => kinds(page)).toEqual(['sleeping', 'quiet']);
  await page.getByTestId('filter').fill('');
  await expect.poll(() => kinds(page)).toHaveLength(4);
  const sent = writes(page);
  // A row opens that pane alone.
  await card(page, 'quiet')
    .locator(`[data-testid="card-row"][data-address="${w1(2)}"]`)
    .click();
  const pane = page.getByTestId('pane');
  await expect(pane).toHaveAttribute('data-panes', w1(2));
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await back(page);
  quiet = await settledCards();
  // The card: its three panes side by side, a third each.
  await card(page, 'quiet').getByTestId('card-open').click();
  await expect(pane).toHaveAttribute('data-panes', quiet.join(' '));
  await expect(pane).toHaveAttribute('data-layout', 'row');
  await expect(page.getByTestId('tile')).toHaveCount(3);
  await settled(page);
  const three = await Promise.all(quiet.map((a) => box(tile(page, a))));
  expect(new Set(three.map((b) => Math.round(b.y))).size).toBe(1);
  for (const b of three) expect(Math.abs(b.width - three[0].width)).toBeLessThan(4);
  expect(three[0].x).toBeLessThan(three[1].x);
  expect(three[1].x).toBeLessThan(three[2].x);
  await shot(page, info, '145-three');
  // Nothing was written: the click is a route, as a pick's is.
  expect(sent).toEqual([]);
  // The view is the owner's from here: the arrangement changes as in any.
  await page.keyboard.press('l');
  await expect(pane).toHaveAttribute('data-layout', 'column');
  // Shift adds to the desk: its two panes stay, the card's come in after,
  // in the even arrangement for five, a grid.
  await page.goto(`/p/${SHELL0},${RO}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect
    .poll(
      async () => {
        const r = await unlimited(() => page.request.get('/v1/desk', { headers: hdr }));
        return ((await r.json()) as { desk: { panes?: string[] } }).desk.panes;
      },
      { timeout: 10_000 },
    )
    .toEqual([SHELL0, RO]);
  await back(page);
  await expect(page.getByTestId('desk-row')).toContainText('2 panes', { timeout: 10_000 });
  quiet = await settledCards();
  await card(page, 'quiet')
    .getByTestId('card-open')
    .click({ modifiers: ['Shift'] });
  await expect(pane).toHaveAttribute('data-panes', [SHELL0, RO, ...quiet].join(' '));
  await expect(pane).toHaveAttribute('data-layout', 'grid');
  await expect(page.getByTestId('tile')).toHaveCount(5);
  await settled(page);
  await shot(page, info, '145-shift');
  expect(sent).toEqual([]);
  // The sleeping card wakes what it opens: one mark, and only the mark.
  await back(page);
  // The arrangement renumbered the window, and the grid's fit of window
  // 1 may land a moment after the view is left: the parked pane's
  // address is read once the host has held it still across two looks
  // and the page's card names it there too. Read earlier, the card and
  // the hub may agree on the address the pane had before the move, and
  // the wake lands on the pane numbered there next.
  let last = '';
  await expect
    .poll(
      async () => {
        const now = (await listing(page)).find((p) => p.pane_id === logsId);
        const shown = await rows(card(page, 'sleeping'));
        const still = !!now?.later && now.address === last;
        last = now?.address ?? '';
        return still && shown.length === 1 && shown[0] === last;
      },
      { timeout: 20_000, intervals: [1_200] },
    )
    .toBe(true);
  await expect(card(page, 'sleeping')).toContainText('logs');
  const [asleep] = (await rows(card(page, 'sleeping'))) as string[];
  expect(await parked(page)).toEqual([asleep]);
  await card(page, 'sleeping').getByTestId('card-open').click();
  await expect(pane).toHaveAttribute('data-panes', asleep);
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
  await expect(tile(page, asleep).getByTestId('pane-later')).toHaveCount(0);
  await expect(page.getByTestId('minimised')).toHaveCount(0);
  expect(sent).toEqual([{ url: `/v1/panes/${asleep}/later`, body: '{"later":false}' }]);
  // Back on the list the card is gone with its last pane.
  await back(page);
  await expect(card(page, 'sleeping')).toHaveCount(0, { timeout: 10_000 });
});

test('145 a card of more than eight says so, opens the first eight in a grid and names the rest', async ({
  page,
  request,
}, info) => {
  test.skip(ARRANGE, 'the main environment');
  await page.setViewportSize({ width: 1400, height: 900 });
  await harnesses(request, 9);
  const nine = Array.from({ length: 9 }, (_, i) => w1(i + 1));
  await signIn(page);
  await expect.poll(() => rows(card(page, 'quiet')), { timeout: 20_000 }).toEqual(nine);
  const open = card(page, 'quiet').getByTestId('card-open');
  await expect(open).toContainText('quiet · 9');
  await expect(card(page, 'quiet').getByTestId('card-over')).toHaveText('· opens the first 8');
  await open.click();
  const pane = page.getByTestId('pane');
  await expect(pane).toHaveAttribute('data-panes', nine.slice(0, 8).join(' '));
  await expect(pane).toHaveAttribute('data-layout', 'grid');
  await expect(page.getByTestId('tile')).toHaveCount(8);
  await expect(page.getByTestId('toast')).toContainText('8 of 9 open');
  await settled(page);
  // A grid of eight: two rows of four.
  const ys = await Promise.all(nine.slice(0, 8).map(async (a) => (await box(tile(page, a))).y));
  expect(new Set(ys.map(Math.round)).size).toBe(2);
  await shot(page, info, '145-eight');
});
