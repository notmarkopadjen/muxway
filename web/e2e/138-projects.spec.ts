import { expect, test, type Page } from '@playwright/test';
import { control, HOST, RO_TOKEN, settled, shot, signIn } from './fixtures';
import { colourOfPath } from '../src/term/colour';

// A pane takes its colour from the directory it runs in, and the pane
// list is organised by it: one group per directory inside a host, the
// heading in that directory's colour, the panes without one in a last
// group of their own. The colour follows the pane into the strip, the
// tile header and the window view, and the owner may pin a directory's
// colour by hand, which the hub keeps for every client. A writer is told
// a pane's directory wherever it lies, inside the host's preview roots or
// not (#481).

const ARRANGE = !!process.env.MX_ARRANGE;
const DOCS = (process.env.MX_PREVIEW ?? '') + '/docs';
const SIDE = process.env.MX_WORKTREE ?? '';
const SHELL0 = `${HOST}/work/0.0`;
const LOGS = `${HOST}/work/1.0`;
const hdr = { 'X-Muxway-Client': 'e2e' };

const groupOf = (page: Page, dir: string) =>
  page.locator(`[data-testid="project"][data-dir="${dir}"]`);
const looseOf = (page: Page) =>
  page.locator(`[data-testid="host-${HOST}"] [data-testid="project"]:not([data-dir])`);
const rowOf = (page: Page, address: string) =>
  page.locator(`[data-testid="pane-row"][data-address="${address}"]`);
const tabOf = (page: Page, address: string) =>
  page.locator(`[data-testid="tab"][data-address="${address}"]`);

// The panes of this hub, by pane id: a pane the control hook split is
// known by its id, and its address is what the listing gives it.
async function panes(page: Page): Promise<{ address: string; pane_id: string; cwd?: string }[]> {
  const r = await page.request.get('/v1/panes', { headers: hdr });
  return ((await r.json()) as { panes: { address: string; pane_id: string; cwd?: string }[] })
    .panes;
}
async function addressOf(page: Page, id: string): Promise<string> {
  return (await panes(page)).find((p) => p.pane_id === id)?.address ?? '';
}
async function cwdOf(page: Page, id: string): Promise<string> {
  return (await panes(page)).find((p) => p.pane_id === id)?.cwd ?? '';
}

async function clearColours(page: Page) {
  const r = await page.request.get('/v1/colours', { headers: hdr });
  const { rev } = (await r.json()) as { rev: number };
  await page.request.put('/v1/colours', { headers: hdr, data: { colours: {}, rev } });
}

test.describe(() => {
  test.skip(ARRANGE, 'the main environment');

  test('138 the pane list is grouped by directory, inside a host, the panes without one in a group of their own', async ({
    page,
    request,
  }, info) => {
    // Three more panes in the first window, which take its directory;
    // two of them then move to the side worktree, so one window is drawn
    // under two groups and neither group is a group of one.
    const made: string[] = [];
    try {
      for (let i = 0; i < 3; i++)
        made.push(await control(request, '/split', { target: 'work:0.0', dir: 'h' }));
      await signIn(page);
      await clearColours(page);
      // A pane tmux splits off starts where the session did, not where
      // the pane it came from is, so each is sent to its directory.
      await control(request, '/send', { target: made[0], text: `cd ${DOCS} && clear` });
      for (const id of made.slice(1))
        await control(request, '/send', { target: id, text: `cd ${SIDE} && clear` });
      await expect.poll(() => cwdOf(page, made[0]), { timeout: 20_000 }).toBe(DOCS);
      for (const id of made.slice(1))
        await expect.poll(() => cwdOf(page, id), { timeout: 20_000 }).toBe(SIDE);
      const stays = await addressOf(page, made[0]);
      const moved = await addressOf(page, made[1]);
      expect(stays, 'the split panes are listed').not.toBe('');
      await page.goto('/');
      await settled(page);

      const docs = groupOf(page, DOCS);
      const side = groupOf(page, SIDE);
      await expect(docs).toHaveCount(1, { timeout: 15_000 });
      await expect(side).toHaveCount(1);
      // Each heading carries its own directory's colour. (Whether these
      // two run directories fall on two entries is the table's business:
      // one path in twelve shares another's, which the unit tests cover
      // with fixed paths.)
      await expect(docs.getByTestId('colour-mark')).toHaveAttribute(
        'data-colour',
        colourOfPath(DOCS),
      );
      await expect(side.getByTestId('colour-mark')).toHaveAttribute(
        'data-colour',
        colourOfPath(SIDE),
      );
      // The panes are under the directory they run in.
      await expect(docs.locator(`[data-address="${SHELL0}"]`)).toHaveCount(1);
      await expect(docs.locator(`[data-address="${stays}"]`)).toHaveCount(1);
      await expect(side.locator(`[data-address="${moved}"]`)).toHaveCount(1);
      await expect(docs.locator(`[data-address="${moved}"]`)).toHaveCount(0);
      // One window drawn under both groups, each with its own panes:
      // the panes of these two groups are all of the first window.
      const first = /^▦ 0:/;
      await expect(docs.getByTestId('window-row').filter({ hasText: first })).toHaveCount(1);
      await expect(side.getByTestId('window-row').filter({ hasText: first })).toHaveCount(1);
      // `+ pane` belongs to the window, not to a directory: it is
      // offered once, under the first group that holds the window.
      await expect(
        page.locator(`[data-testid="new-pane"][data-window="${HOST}/work/0"]`),
      ).toHaveCount(1);
      // The panes with no directory — a pane you may not type in — in
      // one last group of their own, which says so and has no colour.
      const loose = looseOf(page);
      await expect(loose).toHaveCount(1);
      await expect(loose).toContainText('no directory');
      await expect(loose.getByTestId('colour-mark')).toHaveCount(0);
      await expect(loose.getByTestId('pane-row')).toHaveCount(1);
      // The logs window stands outside the host's roots: its writer is
      // told its directory all the same (#481), so it has a group and a
      // colour like any other.
      const logsDir = (await panes(page)).find((p) => p.address === LOGS)?.cwd ?? '';
      expect(logsDir, 'the logs pane has its directory').not.toBe('');
      expect(logsDir.startsWith(DOCS)).toBe(false);
      const logs = groupOf(page, logsDir);
      await expect(logs.locator(`[data-address="${LOGS}"]`)).toHaveCount(1);
      await expect(logs.getByTestId('colour-mark')).toHaveAttribute(
        'data-colour',
        colourOfPath(logsDir),
      );
      await expect(loose.locator(`[data-address="${LOGS}"]`)).toHaveCount(0);
      // A directory is the list's first level: what it holds, the
      // session line with it, stands a step in from its heading.
      const headX = (await docs.getByTestId('project-path').boundingBox())!.x;
      const markX = (await docs.getByTestId('colour-mark').boundingBox())!.x;
      const sessX = (await docs.locator('.mx-session').first().boundingBox())!.x;
      expect(sessX, 'the session line is under its directory').toBeGreaterThan(markX + 4);
      expect(headX).toBeGreaterThan(markX);
      // A row under a window carries its directory's mark, the heading's
      // own, in the heading's colour; a row with no directory keeps the
      // faint tree bar.
      const before = (row: ReturnType<typeof rowOf>) =>
        row.evaluate((el) => {
          const c = getComputedStyle(el, '::before');
          return { content: c.content, color: c.color };
        });
      const headInk = await docs
        .getByTestId('colour-mark')
        .evaluate((el) => getComputedStyle(el).color);
      expect(await before(rowOf(page, SHELL0))).toEqual({ content: '"▌"', color: headInk });
      expect((await before(loose.getByTestId('pane-row'))).content).toBe('"│"');
      // The grouping is inside a host: a second host has its own groups.
      await expect(
        page.locator('[data-testid="host-bob-desktop"] [data-testid="project"]'),
      ).toHaveCount(1);
      await shot(page, info, '138-groups');

      // A group of one is a row with its heading inline.
      await control(request, '/kill-pane', { target: made[2] });
      made.pop();
      await expect
        .poll(() => side.locator('[data-testid="pane-row"]').count(), { timeout: 20_000 })
        .toBe(1);
      await expect(side.locator('.mx-project-one')).toHaveCount(1);
      await expect(side.getByTestId('window-row')).toHaveCount(0);
      // Its mark is the heading's, drawn once: the row adds none.
      await expect(side.getByTestId('project-body')).toHaveCount(0);
      expect(
        await side
          .getByTestId('pane-row')
          .evaluate((el) => getComputedStyle(el, '::before').content),
      ).toBe('none');
      await shot(page, info, '138-inline');
    } finally {
      for (const id of made.reverse()) await control(request, '/kill-pane', { target: id });
    }
  });

  test('138 one pane carries one colour in the list, the strip, the tile header and the window view', async ({
    page,
    request,
  }, info) => {
    const mark = colourOfPath(DOCS);
    const id = await control(request, '/pane-id', { target: 'work:0.0' });
    await signIn(page);
    await clearColours(page);
    await page.goto('/');
    await expect(rowOf(page, SHELL0)).toHaveAttribute('data-colour', mark, { timeout: 15_000 });
    await shot(page, info, '138-list');
    await rowOf(page, SHELL0).click();
    await expect(page.getByTestId('pane')).toBeVisible();
    // The strip draws the mark rather than writing it, so a tab's text
    // is still its pane's name.
    await expect(tabOf(page, SHELL0)).toHaveAttribute('data-colour', mark);
    await expect(tabOf(page, SHELL0)).toHaveText('bash · test-pane');
    await expect(page.locator(`[data-pane="${SHELL0}"] .mx-tile-head`)).toHaveAttribute(
      'data-colour',
      mark,
    );
    await shot(page, info, '138-tile');
    // The window view's cell header carries the same entry.
    await page.goto(`/w/${HOST}/work/0`);
    await expect(page.getByTestId('cell').first()).toBeVisible({ timeout: 15_000 });
    await expect(page.locator(`[data-pane="${id}"] .mx-cell-head`)).toHaveAttribute(
      'data-colour',
      mark,
    );
    await shot(page, info, '138-window');
    // The three themes, so the table is read on each of them.
    await page.goto('/');
    await expect(rowOf(page, SHELL0)).toBeVisible({ timeout: 15_000 });
    await shot(page, info, '138-amber');
    await page.keyboard.press('t');
    await shot(page, info, '138-green');
    await page.keyboard.press('t');
    await shot(page, info, '138-paper');
    await page.keyboard.press('t');
  });

  test('138 a colour pinned by hand holds and follows the person; a reader draws by it and cannot pin', async ({
    page,
    browser,
  }, info) => {
    await signIn(page);
    await clearColours(page);
    await page.goto('/');
    const docs = groupOf(page, DOCS);
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute(
      'data-colour',
      colourOfPath(DOCS),
      { timeout: 15_000 },
    );
    // The pick hangs on the heading's mark.
    await docs.getByTestId('project-mark').click();
    await expect(page.getByTestId('colour-pick')).toBeVisible();
    await shot(page, info, '138-pick');
    await page.getByTestId('colour-mint').click();
    await expect(page.getByTestId('colour-pick')).toHaveCount(0);
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute('data-colour', 'mint');
    await expect(rowOf(page, SHELL0)).toHaveAttribute('data-colour', 'mint');
    // It is the hub's, so it holds over a reload and reaches another client.
    await page.reload();
    await settled(page);
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute('data-colour', 'mint', {
      timeout: 15_000,
    });
    // A pane is read-only for this principal, so the hub tells it no
    // directory at all: no group, no colour, and the row keeps the ink
    // it has. The map itself is refused it, the pin with it.
    const reader = await browser.newContext({ ignoreHTTPSErrors: true });
    const page2 = await reader.newPage();
    await signIn(page2, RO_TOKEN);
    await expect(rowOf(page2, SHELL0)).toBeVisible({ timeout: 15_000 });
    await expect(rowOf(page2, SHELL0)).not.toHaveAttribute('data-colour', /./);
    await expect(page2.locator('[data-testid="project"][data-dir]')).toHaveCount(0);
    await expect(page2.getByTestId('project-mark')).toHaveCount(0);
    const read = await page2.request.get('/v1/colours', { headers: hdr });
    expect(read.status()).toBe(403);
    expect(await read.text()).not.toContain('mint');
    const refused = await page2.request.put('/v1/colours', {
      headers: hdr,
      data: { colours: { [DOCS]: 'cyan' }, rev: 1 },
    });
    expect(refused.status()).toBe(403);
    await shot(page2, info, '138-reader');
    await reader.close();
    // No colour takes the mark away; as the path says puts the formula back.
    await docs.getByTestId('project-mark').click();
    await page.getByTestId('colour-none').click();
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute('data-colour', 'none');
    await expect(rowOf(page, SHELL0)).not.toHaveAttribute('data-colour', /./);
    await docs.getByTestId('project-mark').click();
    await page.getByTestId('colour-formula').click();
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute(
      'data-colour',
      colourOfPath(DOCS),
    );
    await clearColours(page);
  });
});
