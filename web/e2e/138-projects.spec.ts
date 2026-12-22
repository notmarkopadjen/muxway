import { expect, test, type Page } from '@playwright/test';
import { control, HOST, RO_TOKEN, settled, shot, signIn } from './fixtures';
import { colourOfPath } from '../src/term/colour';
import { shortPath } from '../src/term/projects';

// A pane takes its colour from the directory it runs in, and its row of
// the pane list says that directory: the mark and the path, in the
// directory's colour. The list is not grouped by directory (decided by
// the owner on 2026-12-22): a host's rows stand under their session and
// window, in the listing's order. The colour follows the pane into the strip, the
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

const hostOf = (page: Page) => page.getByTestId(`host-${HOST}`);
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

  test('138 every row of the pane list says its directory, and the list is not grouped by it', async ({
    page,
    request,
  }, info) => {
    // Two more panes in the first window, which take its directory; one
    // of them then moves to the side worktree, so one window holds the
    // panes of two directories, and one directory has two rows.
    const made: string[] = [];
    try {
      for (let i = 0; i < 2; i++)
        made.push(await control(request, '/split', { target: 'work:0.0', dir: 'h' }));
      await signIn(page);
      await clearColours(page);
      // A pane tmux splits off starts where the session did, not where
      // the pane it came from is, so each is sent to its directory.
      await control(request, '/send', { target: made[0], text: `cd ${DOCS} && clear` });
      await control(request, '/send', { target: made[1], text: `cd ${SIDE} && clear` });
      await expect.poll(() => cwdOf(page, made[0]), { timeout: 20_000 }).toBe(DOCS);
      await expect.poll(() => cwdOf(page, made[1]), { timeout: 20_000 }).toBe(SIDE);
      const stays = await addressOf(page, made[0]);
      const moved = await addressOf(page, made[1]);
      expect(stays, 'the split panes are listed').not.toBe('');
      await page.goto('/');
      await settled(page);
      const host = hostOf(page);
      await expect(rowOf(page, moved)).toBeVisible({ timeout: 15_000 });

      // No headings, no groups: a window is drawn once, with one
      // `+ pane`, whatever directories its panes stand in.
      await expect(page.getByTestId('project')).toHaveCount(0);
      await expect(page.getByTestId('project-path')).toHaveCount(0);
      await expect(host).not.toContainText('no directory');
      await expect(host.getByTestId('window-row').filter({ hasText: /^▦ 0:/ })).toHaveCount(1);
      await expect(
        page.locator(`[data-testid="new-pane"][data-window="${HOST}/work/0"]`),
      ).toHaveCount(1);

      // Each row says its own directory: the mark and the path, both in
      // the directory's colour; two rows of one directory say the same.
      const ink = (l: ReturnType<typeof rowOf>) => l.evaluate((el) => getComputedStyle(el).color);
      for (const [address, dir] of [
        [SHELL0, DOCS],
        [stays, DOCS],
        [moved, SIDE],
      ]) {
        const row = rowOf(page, address);
        await expect(row.getByTestId('colour-mark')).toHaveAttribute(
          'data-colour',
          colourOfPath(dir),
        );
        // (the narrow screen's last segment is in the row too, not drawn here)
        await expect(row.locator('.mx-row-path-long')).toHaveText(shortPath(dir));
        await expect(row.locator('.mx-row-path-short')).toBeHidden();
        await expect(row.getByTestId('row-path')).toHaveAttribute('title', dir);
        expect(await ink(row.getByTestId('row-path'))).toBe(
          await ink(row.getByTestId('colour-mark')),
        );
      }
      // The rows of a window keep the listing's order: the two of one
      // directory are not pulled together around the third.
      const order = await host
        .getByTestId('pane-row')
        .evaluateAll((els) => els.map((el) => el.getAttribute('data-address')));
      const listed = (await panes(page)).map((p) => p.address).filter((a) => order.includes(a));
      expect(order).toEqual(listed);
      // The paths stand in one column, so the names do too.
      const x = async (address: string) =>
        (await rowOf(page, address).getByTestId('pick').boundingBox())!.x;
      expect(await x(moved)).toBe(await x(SHELL0));

      // A pane with no directory — one you may not type in — is a row
      // like the others, with the faint bar, no mark and no path.
      const bare = host.locator('[data-testid="pane-row"]:not([data-colour])');
      await expect(bare).toHaveCount(1);
      await expect(bare.getByTestId('colour-mark')).toHaveCount(0);
      await expect(bare.getByTestId('row-path')).toHaveText('');
      await expect(bare.locator('.mx-row-bar')).toHaveText('│');
      // The logs window stands outside the host's roots: its writer is
      // told its directory all the same (#481), so its row says it.
      const logsDir = (await panes(page)).find((p) => p.address === LOGS)?.cwd ?? '';
      expect(logsDir, 'the logs pane has its directory').not.toBe('');
      expect(logsDir.startsWith(DOCS)).toBe(false);
      await expect(rowOf(page, LOGS).locator('.mx-row-path-long')).toHaveText(shortPath(logsDir));
      await expect(rowOf(page, LOGS).getByTestId('colour-mark')).toHaveAttribute(
        'data-colour',
        colourOfPath(logsDir),
      );
      await shot(page, info, '138-rows');

      // The filter reads the directory: the side worktree's path leaves
      // its row and no other.
      await page.getByTestId('filter').fill(SIDE);
      await expect(host.getByTestId('pane-row')).toHaveCount(1);
      await expect(rowOf(page, moved)).toBeVisible();
      await shot(page, info, '138-filter');
      await page.getByTestId('filter').fill('');
      await expect(rowOf(page, SHELL0)).toBeVisible();

      // A directory's name is the host's text, never the page's markup:
      // one that reads as a tag is drawn as it is written.
      const odd = `${SIDE}/<i>markup`;
      await control(request, '/send', {
        target: made[1],
        text: `mkdir -p '${odd}' && cd '${odd}' && clear`,
      });
      await expect.poll(() => cwdOf(page, made[1]), { timeout: 20_000 }).toBe(odd);
      const oddPath = rowOf(page, moved).getByTestId('row-path');
      await expect(oddPath).toContainText('<i>markup', { timeout: 15_000 });
      await expect(oddPath.locator('i')).toHaveCount(0);
      await shot(page, info, '138-markup');
      await control(request, '/send', {
        target: made[1],
        text: `cd '${SIDE}' && rmdir '${odd}' && clear`,
      });
      await expect.poll(() => cwdOf(page, made[1]), { timeout: 20_000 }).toBe(SIDE);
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
    const docs = rowOf(page, SHELL0);
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute(
      'data-colour',
      colourOfPath(DOCS),
      { timeout: 15_000 },
    );
    // The pick hangs on a row's mark, and is the directory's: it names
    // the path, and every row of that directory takes the pin.
    await docs.getByTestId('row-mark').click();
    await expect(page.getByTestId('colour-pick')).toBeVisible();
    await expect(page.getByTestId('colour-pick')).toContainText(DOCS);
    // The mark is not the row: the click opened no pane.
    await expect(page.getByTestId('pane')).toHaveCount(0);
    await shot(page, info, '138-pick');
    await page.getByTestId('colour-mint').click();
    await expect(page.getByTestId('colour-pick')).toHaveCount(0);
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute('data-colour', 'mint');
    await expect(rowOf(page, SHELL0)).toHaveAttribute('data-colour', 'mint');
    const same = (await panes(page)).filter((p) => p.cwd === DOCS).map((p) => p.address);
    for (const address of same)
      await expect(rowOf(page, address)).toHaveAttribute('data-colour', 'mint');
    // It is the hub's, so it holds over a reload and reaches another client.
    await page.reload();
    await settled(page);
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute('data-colour', 'mint', {
      timeout: 15_000,
    });
    // A pane is read-only for this principal, so the hub tells it no
    // directory at all: no path, no colour, no mark, and the row keeps
    // the ink it has. The map itself is refused it, the pin with it.
    const reader = await browser.newContext({ ignoreHTTPSErrors: true });
    const page2 = await reader.newPage();
    await signIn(page2, RO_TOKEN);
    await expect(rowOf(page2, SHELL0)).toBeVisible({ timeout: 15_000 });
    await expect(rowOf(page2, SHELL0)).not.toHaveAttribute('data-colour', /./);
    await expect(page2.getByTestId('row-mark')).toHaveCount(0);
    await expect(page2.getByTestId('colour-mark')).toHaveCount(0);
    for (const path of await page2.getByTestId('row-path').all()) await expect(path).toHaveText('');
    await expect(page2.getByTestId('host-' + HOST)).not.toContainText(shortPath(DOCS));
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
    await docs.getByTestId('row-mark').click();
    await page.getByTestId('colour-none').click();
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute('data-colour', 'none');
    await expect(rowOf(page, SHELL0)).not.toHaveAttribute('data-colour', /./);
    await docs.getByTestId('row-mark').click();
    await page.getByTestId('colour-formula').click();
    await expect(docs.getByTestId('colour-mark')).toHaveAttribute(
      'data-colour',
      colourOfPath(DOCS),
    );
    await clearColours(page);
  });
});
