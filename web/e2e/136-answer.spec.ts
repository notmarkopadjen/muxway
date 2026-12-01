import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { atRest, control, HOST, RO_TOKEN, settled, SHELL0, shot, signIn } from './fixtures';

// An answer belongs to its ask. A tile measures its box by the cell of
// the font the person chose, so a font changed under an open view is a
// fit of its own; with two fits in flight the answer to the one that was
// overtaken is dropped, or the tile would read the difference as a size
// the host kept (*held*) and stay drawn scaled for good. Zoom out of a
// pane opened alone leaves the window's parked panes parked.

const LOGS = `${HOST}/work/1.0`;
const hdr = { 'X-Muxway-Client': 'e2e' };

const made: string[] = [];
async function split(request: APIRequestContext, target: string, dir: 'h' | 'v') {
  const id = await control(request, '/split', { target, dir });
  made.push(id);
  return id;
}
async function park(page: Page, address: string, later: boolean) {
  const r = await page.request.post(`/v1/panes/${address}/later`, {
    headers: hdr,
    data: { later },
  });
  expect(r.status(), `${later ? 'park' : 'wake'} ${address}`).toBe(204);
}

test.afterEach(async ({ page, request }) => {
  await page.goto('/');
  for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
  await atRest(request, 'work:0', 'work:1');
});

// Every resize the page sends, as it sends it.
function watchResizes(page: Page): { address: string; cols?: number; rows?: number }[] {
  const out: { address: string; cols?: number; rows?: number }[] = [];
  page.on('request', (r) => {
    const m = r.url().match(/\/v1\/panes\/(.+)\/resize$/);
    if (m && r.method() === 'POST')
      out.push({ address: decodeURIComponent(m[1]), ...JSON.parse(r.postData() ?? '{}') });
  });
  return out;
}

// The size a tile's header shows, and the font its screen draws at.
const sizeOf = async (page: Page, a: string) => {
  const t = (await page.locator(`[data-pane="${a}"] .mx-tile-head .mx-size`).textContent()) ?? '';
  const m = /(\d+)×(\d+)/.exec(t);
  return m ? `${m[1]}x${m[2]}` : '';
};
const fontOf = (page: Page, a: string) =>
  page
    .locator(`[data-pane="${a}"] .mx-screen`)
    .first()
    .evaluate((el) => getComputedStyle(el).fontSize);
const chosenFont = (page: Page) =>
  page.evaluate(() =>
    getComputedStyle(document.documentElement).getPropertyValue('--mx-screen-size').trim(),
  );
// The font button in the help panel: one press is the next size up.
async function nextFont(page: Page) {
  const was = await chosenFont(page);
  await page.keyboard.press('?');
  await expect(page.getByTestId('help')).toBeVisible();
  await page.getByTestId('font').click();
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('help')).toHaveCount(0);
  await expect.poll(() => chosenFont(page)).not.toBe(was);
  return was;
}

test('136 security: a reader changing the font sends no fit', async ({ page, request }) => {
  // A read-only token may size nothing: the font is the person's own
  // business, and a cell of another size must not turn into a resize.
  const before = await control(request, '/window-size', { target: 'work:0' });
  const resizes = watchResizes(page);
  await signIn(page, RO_TOKEN);
  await page.goto(`/p/${SHELL0}`);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await settled(page);
  await nextFont(page);
  await page.waitForTimeout(1500);
  expect(resizes).toEqual([]);
  expect(await control(request, '/window-size', { target: 'work:0' })).toBe(before);
});

test('136 an answer overtaken by a newer ask is dropped: the tile is not held and draws at the chosen font', async ({
  page,
  request,
}, info) => {
  // The first fit's answer is held back until the second has been sent
  // and answered, which is what two cells half a second apart do on a
  // slow page: the box measured at the font the page opened with, then
  // at the one the person chose.
  let first = true;
  await page.route(/\/v1\/panes\/.+\/resize$/, async (route) => {
    if (!first) return route.continue();
    first = false;
    const ask = JSON.parse(route.request().postData() ?? '{}');
    const got = await page.request.get(`/v1/panes/${LOGS}`, { headers: hdr });
    const pane = ((await got.json()) as { pane: Record<string, unknown> }).pane;
    // The answer to this ask: the pane at the size it gave it, kept back
    // until the next ask has been sent and answered.
    await new Promise((f) => setTimeout(f, 2500));
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ pane: { ...pane, width: ask.cols, height: ask.rows } }),
    });
  });
  const resizes = watchResizes(page);
  await signIn(page);
  await page.goto(`/p/${LOGS}`);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  // The first fit is on its way before the font changes, or the font
  // change would carry the only ask there is and nothing is overtaken.
  await expect.poll(() => resizes.length, { timeout: 10_000 }).toBeGreaterThanOrEqual(1);
  await nextFont(page);
  // Both fits went out: the box at the first cell, then at the second.
  await expect.poll(() => resizes.length, { timeout: 10_000 }).toBeGreaterThanOrEqual(2);
  const last = resizes[resizes.length - 1];
  expect(resizes[0].cols).not.toBe(last.cols);
  // The late answer to the first ask says the pane as it was. It is not
  // taken: the tile is not held, nothing is drawn scaled, and the host
  // has the size asked last.
  await page.waitForTimeout(3500);
  await expect(page.locator('[data-testid="tile"][data-held]')).toHaveCount(0);
  await expect(page.getByTestId('held')).toHaveCount(0);
  expect(
    await page.locator(`[data-pane="${LOGS}"] .mx-screen`).getAttribute('data-font'),
  ).toBeNull();
  expect(await fontOf(page, LOGS)).toBe(await chosenFont(page));
  await expect
    .poll(() => control(request, '/window-size', { target: 'work:1' }), { timeout: 10_000 })
    .toBe(`${last.cols}x${last.rows}`);
  await expect
    .poll(() => sizeOf(page, LOGS), { timeout: 10_000 })
    .toBe(`${last.cols}x${last.rows}`);
  await shot(page, info, '136-font-changed');
});

test('136 the font changed under an open view fits the panes again', async ({ page, request }) => {
  // Two tiles, each the only open one of its window: a bigger font means
  // fewer columns and rows in the same box, and both windows are told.
  const resizes = watchResizes(page);
  await signIn(page);
  await page.goto(`/p/${SHELL0},${LOGS}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await settled(page);
  await expect.poll(() => sizeOf(page, LOGS), { timeout: 10_000 }).toMatch(/^\d+x\d+$/);
  const was = { shell: await sizeOf(page, SHELL0), logs: await sizeOf(page, LOGS) };
  const sent = resizes.length;
  await nextFont(page);
  // Each window is sized again, and at the new cell: fewer cells, since
  // the font went up, and the host and the header agree.
  await expect.poll(() => resizes.length, { timeout: 10_000 }).toBeGreaterThan(sent);
  await expect.poll(() => sizeOf(page, SHELL0), { timeout: 15_000 }).not.toBe(was.shell);
  await expect.poll(() => sizeOf(page, LOGS), { timeout: 15_000 }).not.toBe(was.logs);
  const cols = (s: string) => Number(s.split('x')[0]);
  expect(cols(await sizeOf(page, SHELL0))).toBeLessThan(cols(was.shell));
  // The header says the size the pane has, so the two are read together.
  await expect
    .poll(
      async () =>
        `${await sizeOf(page, LOGS)} / ${await control(request, '/window-size', { target: 'work:1' })}`,
      { timeout: 15_000 },
    )
    .toMatch(/^(\d+x\d+) \/ \1$/);
  // Nothing is held and nothing is drawn scaled: the panes have the
  // cells their boxes hold at the font now chosen.
  await expect(page.locator('[data-testid="tile"][data-held]')).toHaveCount(0);
  expect(await fontOf(page, LOGS)).toBe(await chosenFont(page));
});

test('136 zoom out leaves the window’s parked panes parked', async ({ page, request }, info) => {
  // A window of three writable panes, one of them parked for later.
  await split(request, 'work:1.0', 'h');
  await split(request, 'work:1.0', 'v');
  const parked = `${HOST}/work/1.2`;
  await signIn(page);
  await expect(page.getByTestId('pane-row').filter({ hasText: parked })).toBeVisible({
    timeout: 10_000,
  });
  await park(page, parked, true);
  await page.goto(`/p/${LOGS}`);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await settled(page);
  // Zoom out: the window's awake panes side by side, the parked one left
  // in the row above the keys, with no tile and no tab of its own.
  await page.getByTestId('zoom').click();
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect(page).toHaveURL(new RegExp(`/p/${LOGS},${HOST}/work/1.1$`.replace(/\//g, '\\/')));
  await expect(page.locator(`[data-pane="${parked}"]`)).toHaveCount(0);
  await expect(page.locator(`[data-testid="tab"][data-address="${parked}"]`)).toHaveCount(0);
  await expect(
    page.locator(`[data-testid="minimised-tab"][data-address="${parked}"]`),
  ).toBeVisible();
  await shot(page, info, '136-zoom-skips-parked');
  // With the window's other panes all parked there is nothing to open
  // beside it: zoom goes to the window view instead.
  await page.keyboard.press('z');
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await park(page, `${HOST}/work/1.1`, true);
  await expect(
    page.locator(`[data-testid="minimised-tab"][data-address="${HOST}/work/1.1"]`),
  ).toBeVisible({ timeout: 10_000 });
  await page.getByTestId('zoom').click();
  await expect(page).toHaveURL(new RegExp(`/w/${HOST}/work/1$`));
  // Awake again, for the specs that follow.
  await page.goto('/');
  await park(page, `${HOST}/work/1.1`, false);
  await park(page, parked, false);
});
