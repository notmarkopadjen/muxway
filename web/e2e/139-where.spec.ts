import { expect, test, type Page } from '@playwright/test';
import { atRest, control, HOST, paneLoaded, settled, shot, signIn } from './fixtures';
import { colourOfPath } from '../src/term/colour';

// Where a new pane starts. `+ pane` used to split straight away, and the
// new pane stood where the pane it was split from stood. Where the host
// offers more than one directory it asks first: the source's own, marked
// *here*, and the others, each in its directory's colour. A pick makes
// the pane there; `Esc` makes nothing; a window with one directory, or
// none, asks nothing at all.

const ARRANGE = !!process.env.MX_ARRANGE;
const DOCS = (process.env.MX_PREVIEW ?? '') + '/docs';
const SIDE = process.env.MX_WORKTREE ?? '';
const SHELL0 = `${HOST}/work/0.0`;
const hdr = { 'X-Muxway-Client': 'e2e' };

const whereRow = (page: Page, dir: string) =>
  page.locator(`[data-testid="where-dir"][data-dir="${dir}"]`);

type Listed = {
  pane_id: string;
  address: string;
  cwd?: string;
  mode: string;
  pane_active?: boolean;
};

async function listed(page: Page): Promise<Listed[]> {
  const r = await page.request.get('/v1/panes', { headers: hdr });
  return ((await r.json()) as { panes: Listed[] }).panes;
}

async function cwdOf(page: Page, id: string): Promise<string> {
  return (await listed(page)).find((p) => p.pane_id === id)?.cwd ?? '';
}

// The directory *here* names for a window: the pane a split starts from
// is the window's active writable pane, else its first writable one, and
// tmux makes the pane it just split the active one.
async function hereOf(page: Page, window: string): Promise<string> {
  const panes = (await listed(page)).filter(
    (p) => p.address.startsWith(`${window}.`) && p.mode === 'write',
  );
  return (panes.find((p) => p.pane_active) ?? panes[0])?.cwd ?? '';
}

// The directory a split asked for, from the request the client sent.
function askedDir(post: { postData: () => string | null }): string | undefined {
  return (JSON.parse(post.postData() ?? '{}') as { dir?: string }).dir;
}

const madePost = (page: Page) =>
  page.waitForResponse((r) => r.url().includes('/v1/windows/') && r.request().method() === 'POST');

test.describe(() => {
  test.skip(ARRANGE, 'the main environment');

  // Every pane this spec makes is killed, newest first, and the windows
  // it touched are given back to tmux. The kills are checked against the
  // listing: a pane left behind would be the next spec's puzzle, not
  // this one's.
  const made: string[] = [];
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
  });

  test('139 + pane asks where, and the new pane starts in the directory picked', async ({
    page,
    request,
  }, info) => {
    // A second directory on this host: one more pane in the first
    // window, sent to the side worktree.
    made.push(await control(request, '/split', { target: 'work:0.0', dir: 'h' }));
    await signIn(page);
    await control(request, '/send', { target: made[0], text: `cd ${SIDE} && clear` });
    await expect.poll(() => cwdOf(page, made[0]), { timeout: 20_000 }).toBe(SIDE);
    await page.goto('/');
    await settled(page);

    const row = page.locator(`[data-testid="new-pane"][data-window="${HOST}/work/0"]`);
    await expect(row).toHaveAttribute('data-asks', '');
    await row.click();
    const list = page.getByTestId('where');
    await expect(list).toBeVisible();
    // Where the pane being split stands first, marked *here*; the host's
    // other directory after it, each drawn in its own colour.
    const here = await hereOf(page, `${HOST}/work/0`);
    const other = here === SIDE ? DOCS : SIDE;
    const rows = list.getByTestId('where-dir');
    await expect(rows).toHaveCount(2);
    await expect(rows.first()).toHaveAttribute('data-dir', here);
    await expect(rows.first()).toHaveAttribute('data-here', '');
    await expect(rows.first()).toContainText('here');
    await expect(rows.nth(1)).toHaveAttribute('data-dir', other);
    await expect(rows.nth(1).getByTestId('colour-mark')).toHaveAttribute(
      'data-colour',
      colourOfPath(other),
    );
    await shot(page, info, '139-where');

    // `Esc` makes nothing: the list goes and no pane is made.
    const before = await page.getByTestId('pane-row').count();
    await page.keyboard.press('Escape');
    await expect(list).toHaveCount(0);
    await expect(page.getByTestId('pane-row')).toHaveCount(before);

    // A pick carries the directory, and the pane starts there.
    await row.click();
    const [res] = await Promise.all([madePost(page), whereRow(page, other).click()]);
    expect(res.status()).toBe(201);
    expect(askedDir(res.request())).toBe(other);
    const pane = ((await res.json()) as { pane: { address: string; pane_id: string } }).pane;
    made.push(pane.pane_id);
    await paneLoaded(page);
    await expect.poll(() => cwdOf(page, pane.pane_id), { timeout: 20_000 }).toBe(other);
    await shot(page, info, '139-picked');
  });

  test('139 the add menu asks the same question, by click or by number; a window with one directory asks nothing', async ({
    page,
    request,
  }, info) => {
    made.push(await control(request, '/split', { target: 'work:0.0', dir: 'h' }));
    await signIn(page);
    await control(request, '/send', { target: made[0], text: `cd ${SIDE} && clear` });
    await expect.poll(() => cwdOf(page, made[0]), { timeout: 20_000 }).toBe(SIDE);

    // The add menu of a pane standing in docs: + pane asks where, and
    // the row's number picks.
    await page.goto(`/p/${SHELL0}`);
    await paneLoaded(page);
    await page.getByTestId('add').click();
    const split = page.getByTestId('add-split');
    await expect(split).toHaveAttribute('data-asks', '');
    await split.click();
    const rows = page.getByTestId('where').getByTestId('where-dir');
    await expect(rows).toHaveCount(2);
    await shot(page, info, '139-add-menu');
    const [res] = await Promise.all([madePost(page), page.keyboard.press('2')]);
    expect(res.status()).toBe(201);
    expect(askedDir(res.request())).toBe(SIDE);
    const pane = ((await res.json()) as { pane: { address: string; pane_id: string } }).pane;
    made.push(pane.pane_id);
    await expect.poll(() => cwdOf(page, pane.pane_id), { timeout: 20_000 }).toBe(SIDE);

    // The directories are the host's, not the window's: the second
    // window's own pane stands outside the roots and has none of its
    // own, and the row still offers *here* and the two it knows.
    await page.goto('/');
    await settled(page);
    const second = page.locator(`[data-testid="new-pane"][data-window="${HOST}/work/1"]`);
    await expect(second).toHaveAttribute('data-asks', '');
    await second.click();
    const stands = page.getByTestId('where').getByTestId('where-dir').first();
    await expect(stands).toHaveAttribute('data-here', '');
    await expect(stands).toHaveAttribute('data-dir', '');
    await expect(stands).toContainText('where it stands');
    await page.keyboard.press('Escape');

    // With nothing but *here* to offer the question is not asked: the
    // panes that stand in the side worktree go, and the row splits
    // straight away, in the directory the source pane stands in.
    for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
    const row = page.locator(`[data-testid="new-pane"][data-window="${HOST}/work/0"]`);
    await expect(row).not.toHaveAttribute('data-asks', '', { timeout: 20_000 });
    await page.waitForTimeout(2100);
    const [res2] = await Promise.all([madePost(page), row.click()]);
    expect(res2.status()).toBe(201);
    expect(askedDir(res2.request())).toBeUndefined();
    await expect(page.getByTestId('where')).toHaveCount(0);
    const plain = ((await res2.json()) as { pane: { pane_id: string } }).pane;
    made.push(plain.pane_id);
    await expect.poll(() => cwdOf(page, plain.pane_id), { timeout: 20_000 }).toBe(DOCS);
  });
});
