import { expect, test, type Page } from '@playwright/test';
import { atRest, control, here, HOST, paneLoaded, settled, shot, signIn } from './fixtures';
import { colourOfPath } from '../src/term/colour';

// A new pane takes its place empty and asks where in the tile. `+ pane`
// puts a tile into the view at once and nothing runs on the host; in its
// middle the tile lists *here*, the directories the host is working in
// and the ones this browser picked lately, each as a folder with its
// path, and home last and apart. A pick starts the pane there, in that
// tile; `Esc` takes the tile away and nothing was made. This spec took
// the place of spec 139, whose menu in front of the split is gone.

const ARRANGE = !!process.env.MX_ARRANGE;
const DOCS = (process.env.MX_PREVIEW ?? '') + '/docs';
const SIDE = process.env.MX_WORKTREE ?? '';
const HOME = process.env.MX_AGENT_HOME ?? '';
const SHELL0 = `${HOST}/work/0.0`;
const LOGS = `${HOST}/work/1.0`;
const hdr = { 'X-Muxway-Client': 'e2e' };

const dirRow = (page: Page, dir: string) =>
  page.locator(`[data-testid="empty-dir"][data-dir="${dir}"]`);

type Listed = { pane_id: string; address: string; cwd?: string; mode: string };
type Made = { pane: { address: string; pane_id: string; cwd?: string } };

async function listed(page: Page): Promise<Listed[]> {
  const r = await page.request.get('/v1/panes', { headers: hdr });
  return ((await r.json()) as { panes: Listed[] }).panes;
}

async function cwdOf(page: Page, id: string): Promise<string> {
  return (await listed(page)).find((p) => p.pane_id === id)?.cwd ?? '';
}

// What a split asked for, from the request the client sent.
type Asked = { dir?: string; home?: boolean; start?: string };
function asked(post: { postData: () => string | null }): Asked {
  return JSON.parse(post.postData() ?? '{}') as Asked;
}

const card = (page: Page, word: string) =>
  page.locator(`[data-testid="empty-start"][data-start="${word}"]`);

const isSplit = (r: { url: () => string; request: () => { method: () => string } }) =>
  r.url().includes('/v1/windows/') && r.request().method() === 'POST';
const madePost = (page: Page) => page.waitForResponse(isSplit);

// A pane the host makes carries the machine's own name as its title; the
// screenshots are of the test environment, so the spec renames it and a
// shot waits for the new name to be the one drawn.
async function named(page: Page) {
  await expect(page.getByTestId('tile').nth(1).locator('.mx-title').first()).toContainText(
    'test-pane',
    { timeout: 15_000 },
  );
}

// `+ pane` from the add menu.
async function addPane(page: Page) {
  await page.getByTestId('add').click();
  await page.getByTestId('add-split').click();
  await expect(page.getByTestId('empty-tile')).toBeVisible();
}

test.describe(() => {
  test.skip(ARRANGE, 'the main environment');

  // Every pane this spec makes is killed, newest first, and the windows
  // it touched are given back to tmux. The kills are checked against the
  // listing: a pane left behind would be the next spec's puzzle, not
  // this one's.
  // The window is also left laid out as it was found: closing panes
  // gives their room to one neighbour, and the next spec would start
  // from a lopsided window.
  const made: string[] = [];
  let layout = '';
  test.beforeEach(async ({ request }) => {
    layout = (await control(request, '/layout', { target: 'work:0' })).trim();
  });
  test.afterEach(async ({ page, request }) => {
    await page.goto('/');
    const killed = made.splice(0).reverse();
    for (const id of killed) await control(request, '/kill-pane', { target: id });
    await expect
      .poll(
        async () => {
          const ids = (await listed(page)).map((p) => p.pane_id);
          const left = killed.filter((id) => ids.includes(id));
          for (const id of left) await control(request, '/kill-pane', { target: id });
          return left.length;
        },
        { timeout: 20_000 },
      )
      .toBe(0);
    await atRest(request, 'work:0', 'work:1');
    await expect
      .poll(
        async () => {
          await control(request, '/select-layout', { target: 'work:0', layout });
          return (await control(request, '/layout', { target: 'work:0' })).trim();
        },
        { timeout: 15_000 },
      )
      .toBe(layout);
  });

  test('150 + pane puts an empty tile in the view that asks where; a pick starts the pane there, Esc makes nothing', async ({
    page,
    request,
  }, info) => {
    // A second directory on this host: one more pane in the first
    // window, sent to the side worktree.
    made.push(await control(request, '/split', { target: 'work:0.0', dir: 'h' }));
    await signIn(page);
    await control(request, '/send', { target: made[0], text: `cd ${SIDE} && clear` });
    await expect.poll(() => cwdOf(page, made[0]), { timeout: 20_000 }).toBe(SIDE);
    await page.goto(`/p/${SHELL0}`);
    await paneLoaded(page);
    let posts = 0;
    page.on('request', (r) => {
      if (r.url().includes('/v1/windows/') && r.method() === 'POST') posts++;
    });
    const before = (await listed(page)).length;

    // The tile takes its place at once, with the focus, beside the pane
    // that was open; nothing is asked of the host and nothing is made.
    await addPane(page);
    const empty = page.getByTestId('empty-tile');
    await expect(empty).toHaveAttribute('data-focused', '');
    await expect(empty).toContainText('new pane');
    await expect(empty).toContainText(HOST);
    await expect(page.getByTestId('tile')).toHaveCount(1);
    await expect(page.locator('[data-testid="tile"][data-focused]')).toHaveCount(0);
    const tileBox = (await page.getByTestId('tile').boundingBox())!;
    const emptyBox = (await empty.boundingBox())!;
    expect(Math.abs(emptyBox.width - tileBox.width)).toBeLessThan(4);
    expect(emptyBox.x).toBeGreaterThan(tileBox.x);
    // The line under the view is nobody's while the tile asks.
    await expect(page.getByTestId('input')).toHaveAttribute('placeholder', /new pane/);
    expect(posts).toBe(0);
    expect((await listed(page)).length).toBe(before);

    // *Here* first, the host's other directories in their own colours,
    // home last and never as a path. The logs window stands outside the
    // host's roots and is listed with its directory all the same (#481).
    const logsDir = (await listed(page)).find((p) => p.address === LOGS)?.cwd ?? '';
    expect(logsDir, 'the logs pane has its directory').not.toBe('');
    const rows = empty.getByTestId('empty-dir');
    await expect(rows).toHaveCount(3);
    await expect(rows.first()).toHaveAttribute('data-dir', DOCS);
    await expect(rows.first()).toHaveAttribute('data-here', '');
    await expect(rows.first()).toContainText('here');
    await expect(rows.nth(1)).toHaveAttribute('data-dir', SIDE);
    await expect(rows.nth(1).getByTestId('colour-mark')).toHaveAttribute(
      'data-colour',
      colourOfPath(SIDE),
    );
    await expect(rows.nth(2)).toHaveAttribute('data-dir', logsDir);
    const home = empty.getByTestId('empty-home');
    await expect(home).toHaveCount(1);
    await expect(home).toContainText('home');
    await expect(empty).not.toContainText(HOME);
    await expect(home).not.toHaveAttribute('title', new RegExp(HOME));
    // The list stands in the middle of the tile, across and down, and
    // home under the directories.
    const body = (await empty.locator('.mx-empty-body').boundingBox())!;
    const list = (await empty.locator('.mx-empty-pick').boundingBox())!;
    expect(Math.abs(list.x + list.width / 2 - (body.x + body.width / 2))).toBeLessThan(3);
    expect(Math.abs(list.y + list.height / 2 - (body.y + body.height / 2))).toBeLessThan(3);
    // In a tile this narrow the cards are a row of squares over the list.
    const squares = (await empty.getByTestId('empty-starters').boundingBox())!;
    expect(squares.y + squares.height).toBeLessThanOrEqual((await rows.first().boundingBox())!.y);
    expect(squares.x + squares.width).toBeLessThanOrEqual(body.x + body.width);
    expect((await home.boundingBox())!.y).toBeGreaterThan((await rows.nth(1).boundingBox())!.y);
    await shot(page, info, '150-empty-tile');

    // A click on the pane beside it moves the focus and the tile stays;
    // a click on the tile takes the focus back.
    await page.getByTestId('tile').locator('.mx-tile-head').click();
    await expect(page.locator('[data-testid="tile"][data-focused]')).toHaveCount(1);
    await expect(empty).toBeVisible();
    await expect(empty).not.toHaveAttribute('data-focused', '');
    await empty.locator('.mx-empty-body').click({ position: { x: 5, y: 5 } });
    await expect(empty).toHaveAttribute('data-focused', '');

    // `Esc` takes the tile away: no request, no pane.
    await page.keyboard.press('Escape');
    await expect(empty).toHaveCount(0);
    await expect(page.getByTestId('tile')).toHaveCount(1);
    expect(posts).toBe(0);
    expect((await listed(page)).length).toBe(before);

    // A row's number starts the pane there, and the tile is that pane.
    await addPane(page);
    const [res] = await Promise.all([madePost(page), page.keyboard.press('2')]);
    expect(res.status()).toBe(201);
    expect(asked(res.request())).toEqual({ direction: expect.any(String), dir: SIDE });
    const { pane } = (await res.json()) as Made;
    made.push(pane.pane_id);
    await control(request, '/rename', { what: 'title', target: pane.pane_id, name: 'test-pane' });
    await expect(empty).toHaveCount(0);
    await expect(page.getByTestId('tile')).toHaveCount(2);
    await expect(page.getByTestId('tile').nth(1)).toHaveAttribute('data-pane', pane.address);
    await expect(page.getByTestId('tile').nth(1)).toHaveAttribute('data-focused', '');
    await expect.poll(() => cwdOf(page, pane.pane_id), { timeout: 20_000 }).toBe(SIDE);
    expect(await control(request, '/path', { target: pane.pane_id })).toBe(SIDE);
    await named(page);
    await shot(page, info, '150-picked');

    // A refusal is said under the list and the tile stays, so another
    // pick is one key away: the host makes one pane per two seconds.
    await page.route('**/v1/windows/**', (route) =>
      route.request().method() === 'POST'
        ? route.fulfill({
            status: 429,
            contentType: 'application/json',
            body: JSON.stringify({ error: 'rate_limited' }),
          })
        : route.continue(),
    );
    await addPane(page);
    await page.keyboard.press('1');
    await expect(empty.getByTestId('empty-refused')).toHaveText('rate limited');
    await expect(empty).toBeVisible();
    await expect(page.getByTestId('tile')).toHaveCount(2);
    await shot(page, info, '150-refused');
    await page.unroute('**/v1/windows/**');
    await page.keyboard.press('Escape');
    await expect(empty).toHaveCount(0);

    // A directory outside the host's roots is offered, as the listing
    // named it, and the host refuses it: the tile says so, stays, and
    // offers that directory no more; *here* and the rest stay (#481).
    await page.waitForTimeout(2100);
    await addPane(page);
    await expect(dirRow(page, logsDir)).toBeVisible();
    const [bad] = await Promise.all([madePost(page), dirRow(page, logsDir).click()]);
    expect(bad.status()).toBe(400);
    expect(asked(bad.request())).toEqual({ direction: expect.any(String), dir: logsDir });
    await expect(empty.getByTestId('empty-refused')).toHaveText('bad input');
    await expect(empty).toBeVisible();
    await expect(dirRow(page, logsDir)).toHaveCount(0);
    await expect(dirRow(page, SIDE)).toBeVisible();
    await expect(empty.getByTestId('empty-dir').first()).toHaveAttribute('data-here', '');
    await expect(page.getByTestId('tile')).toHaveCount(2);
    await shot(page, info, '150-outside');
    await page.keyboard.press('Escape');
    await expect(empty).toHaveCount(0);

    // Used lately: the panes that stood in the side worktree go, the
    // listing names it no more, and the tile still offers it, because
    // this browser started a pane there.
    for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
    await expect
      .poll(async () => (await listed(page)).some((p) => p.cwd === SIDE), { timeout: 20_000 })
      .toBe(false);
    await page.goto(`/p/${SHELL0}`);
    await paneLoaded(page);
    await addPane(page);
    await expect(dirRow(page, SIDE)).toBeVisible();
    await expect(dirRow(page, SIDE)).not.toHaveAttribute('data-here', '');

    // `0` is home: the request says the word and no path, the pane
    // stands in the agent's home, and neither the request nor its answer
    // tells the client where that is; the listing then tells the pane's
    // writer, as it tells them of any pane (#481).
    await page.waitForTimeout(2100);
    const [res2] = await Promise.all([madePost(page), page.keyboard.press('0')]);
    expect(res2.status()).toBe(201);
    expect(asked(res2.request())).toEqual({ direction: expect.any(String), home: true });
    const homed = (await res2.json()) as Made;
    made.push(homed.pane.pane_id);
    await control(request, '/rename', {
      what: 'title',
      target: homed.pane.pane_id,
      name: 'test-pane',
    });
    expect(homed.pane.cwd).toBeUndefined();
    expect(JSON.stringify(homed)).not.toContain(HOME);
    await expect(page.getByTestId('tile')).toHaveCount(2);
    await expect
      .poll(() => control(request, '/path', { target: homed.pane.pane_id }), { timeout: 20_000 })
      .toBe(HOME);
    await expect.poll(() => cwdOf(page, homed.pane.pane_id), { timeout: 20_000 }).toBe(HOME);
    await named(page);
    await shot(page, info, '150-home');
  });

  test('150 from the pane list the empty tile opens alone; Esc goes back to the list, a pick opens the new pane alone', async ({
    page,
  }, info) => {
    await signIn(page);
    await settled(page);
    const row = page.locator(`[data-testid="new-pane"][data-window="${HOST}/work/0"]`);
    await expect(page.getByTestId('pane-row').first()).toBeVisible();
    const before = await page.getByTestId('pane-row').count();
    await row.click();
    const empty = page.getByTestId('empty-tile');
    await expect(empty).toBeVisible();
    await expect(empty).toHaveAttribute('data-focused', '');
    await expect(page.getByTestId('tile')).toHaveCount(0);
    await expect(empty.getByTestId('empty-dir').first()).toHaveAttribute('data-here', '');
    await expect(empty.getByTestId('empty-home')).toHaveCount(1);
    await shot(page, info, '150-from-list');

    // `Esc`: the list again, and nothing was made.
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('panes')).toBeVisible();
    await expect(page.getByTestId('pane-row')).toHaveCount(before);

    // The arrows walk the rows and `Enter` picks the one they stand on:
    // down from *here* and up again is *here*.
    await row.click();
    await expect(empty).toBeVisible();
    await page.keyboard.press('ArrowDown');
    await expect(empty.locator('[data-cursor]')).not.toHaveAttribute('data-here', '');
    await page.keyboard.press('ArrowUp');
    await expect(empty.locator('[data-cursor]')).toHaveAttribute('data-here', '');
    const [res] = await Promise.all([madePost(page), page.keyboard.press('Enter')]);
    expect(res.status()).toBe(201);
    const { pane } = (await res.json()) as Made;
    made.push(pane.pane_id);
    await paneLoaded(page);
    await expect(empty).toHaveCount(0);
    await expect(page.getByTestId('pane')).toHaveAttribute('data-panes', pane.address);
    await expect(here(page)).toHaveCount(0);
  });

  test('150 the tile says what the pane begins with: a card for a shell and for each AI CLI, one chosen and remembered; a pick of a row starts it there', async ({
    page,
    request,
  }, info) => {
    // Three panes are made here, two seconds apart at the least.
    test.setTimeout(120_000);
    made.push(await control(request, '/split', { target: 'work:0.0', dir: 'h' }));
    await signIn(page);
    await control(request, '/send', { target: made[0], text: `cd ${SIDE} && clear` });
    await expect.poll(() => cwdOf(page, made[0]), { timeout: 20_000 }).toBe(SIDE);
    // A window wide enough for the cards beside the list.
    await page.setViewportSize({ width: 1600, height: 1000 });
    await page.goto(`/p/${SHELL0}`);
    await paneLoaded(page);
    let posts = 0;
    page.on('request', (r) => {
      if (r.url().includes('/v1/windows/') && r.method() === 'POST') posts++;
    });
    await addPane(page);
    const empty = page.getByTestId('empty-tile');

    // A shell first, then the six CLIs in the list's order; the two the
    // host has are live and carry their key, the rest are dead. The
    // shell is the one chosen until another is.
    const cards = empty.getByTestId('empty-start');
    await expect(cards).toHaveCount(7);
    expect(await cards.evaluateAll((els) => els.map((e) => e.getAttribute('data-start')))).toEqual([
      '',
      'claude',
      'codex',
      'agy',
      'gemini',
      'copilot',
      'opencode',
    ]);
    for (const word of ['', 'claude', 'codex']) await expect(card(page, word)).toBeEnabled();
    for (const word of ['agy', 'gemini', 'copilot', 'opencode']) {
      await expect(card(page, word)).toBeDisabled();
      await expect(card(page, word)).toHaveAttribute('data-off', '');
      await expect(card(page, word)).toHaveAttribute('title', /not installed/);
    }
    await expect(card(page, 'claude').locator('.mx-mark-claude')).toBeVisible();
    await expect(card(page, 'claude')).toContainText('c');
    await expect(empty.locator('[data-testid="empty-start"][data-on]')).toHaveCount(1);
    await expect(card(page, '')).toHaveAttribute('data-on', '');
    // The cards stand to the left of the list, and the pair in the
    // middle of the tile.
    const list = (await empty.locator('.mx-empty-list').boundingBox())!;
    const what = (await empty.getByTestId('empty-starters').boundingBox())!;
    expect(what.x + what.width).toBeLessThan(list.x);
    const body = (await empty.locator('.mx-empty-body').boundingBox())!;
    const pick = (await empty.locator('.mx-empty-pick').boundingBox())!;
    expect(Math.abs(pick.x + pick.width / 2 - (body.x + body.width / 2))).toBeLessThan(3);
    expect(Math.abs(pick.y + pick.height / 2 - (body.y + body.height / 2))).toBeLessThan(3);

    // A click on a card chooses it and makes nothing; so does its
    // letter. A dead card, its letter and a letter of no card do
    // nothing at all.
    await card(page, 'claude').click();
    await expect(card(page, 'claude')).toHaveAttribute('data-on', '');
    await expect(card(page, '')).not.toHaveAttribute('data-on', '');
    await page.keyboard.press('x');
    await expect(card(page, 'codex')).toHaveAttribute('data-on', '');
    await card(page, 'gemini').click({ force: true });
    await page.keyboard.press('g');
    await page.keyboard.press('z');
    await expect(card(page, 'codex')).toHaveAttribute('data-on', '');
    await page.keyboard.press('s');
    await expect(card(page, '')).toHaveAttribute('data-on', '');
    await page.keyboard.press('c');
    await expect(card(page, 'claude')).toHaveAttribute('data-on', '');
    await expect(empty).toBeVisible();
    expect(posts).toBe(0);
    await shot(page, info, '150-starters');

    // One click on a row starts the chosen CLI there: the request names
    // the word and the directory, and the stand-in says where it runs.
    const [res] = await Promise.all([madePost(page), dirRow(page, SIDE).click()]);
    expect(res.status()).toBe(201);
    expect(asked(res.request())).toEqual({
      direction: expect.any(String),
      dir: SIDE,
      start: 'claude',
    });
    const { pane } = (await res.json()) as Made;
    made.push(pane.pane_id);
    await control(request, '/rename', { what: 'title', target: pane.pane_id, name: 'test-pane' });
    await expect(empty).toHaveCount(0);
    await expect(page.getByTestId('tile').nth(1)).toHaveAttribute('data-pane', pane.address);
    await expect
      .poll(
        async () =>
          (await control(request, '/capture', { target: pane.pane_id })).replace(/\n/g, ''),
        { timeout: 20_000 },
      )
      .toContain(`stand-in claude at ${SIDE}`);
    await named(page);
    await shot(page, info, '150-started');

    // The choice is the browser's to keep: the next tile opens with
    // Claude chosen, after a reload too, and a row's number starts it.
    // The pick came inside the hub's two seconds for a pane, and the
    // tile waited that out instead of saying so.
    await page.reload();
    await paneLoaded(page);
    await addPane(page);
    await expect(card(page, 'claude')).toHaveAttribute('data-on', '');
    const [res2] = await Promise.all([
      page.waitForResponse((r) => isSplit(r) && r.status() === 201),
      page.keyboard.press('0'),
    ]);
    expect(asked(res2.request())).toEqual({
      direction: expect.any(String),
      home: true,
      start: 'claude',
    });
    const second = (await res2.json()) as Made;
    made.push(second.pane.pane_id);
    await expect(empty).toHaveCount(0);
    await expect
      .poll(
        async () =>
          (await control(request, '/capture', { target: second.pane.pane_id })).replace(/\n/g, ''),
        { timeout: 20_000 },
      )
      .toContain(`stand-in claude at ${HOME}`);

    // The shell's card asks for no CLI.
    await page.waitForTimeout(2100);
    await addPane(page);
    await page.keyboard.press('s');
    const [res3] = await Promise.all([madePost(page), page.keyboard.press('Enter')]);
    expect(res3.status()).toBe(201);
    expect(asked(res3.request()).start).toBeUndefined();
    made.push(((await res3.json()) as Made).pane.pane_id);
  });
});
