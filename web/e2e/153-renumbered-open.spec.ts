import { expect, test, type APIResponse, type Page } from '@playwright/test';
import { atRest, control, HOST, signIn } from './fixtures';

// A pane the host renumbered while the page was on the list. Two panes
// of a window, A and B, are each opened alone in turn and the view left
// for the list; then A ends, and tmux numbers B one place lower. What
// still names B's old place (the desk, the browser's history) opens a
// tile on an address nothing is numbered at any more. The page's
// listing is the one it held when it left the view, so the tile starts
// out knowing it is for B: it follows B to its new address, and never
// stands on the old one saying there is no such pane.

const ARRANGE = !!process.env.MX_ARRANGE;
const at = (i: number) => `${HOST}/work/1.${i}`;
const hdr = { 'X-Muxway-Client': 'e2e' };

const tiles = (page: Page) => page.getByTestId('tile');
const tileOf = (page: Page, id: string) =>
  page.locator(`[data-testid="tile"][data-pane-id="${id}"]`);
const row = (page: Page, a: string) =>
  page.locator(`[data-testid="pane-row"][data-address="${a}"]`).first();

async function unlimited(call: () => Promise<APIResponse>): Promise<APIResponse> {
  let r = await call();
  for (let i = 0; r.status() === 429 && i < 10; i++) {
    await new Promise((f) => setTimeout(f, 500));
    r = await call();
  }
  return r;
}
type Listed = { address: string; pane_id: string };
async function listed(page: Page): Promise<Listed[]> {
  const r = await unlimited(() => page.request.get('/v1/panes', { headers: hdr }));
  return ((await r.json()) as { panes: Listed[] }).panes;
}
const addressOf = async (page: Page, id: string) =>
  (await listed(page)).find((p) => p.pane_id === id)?.address;

// Window 1 is the logs pane, A at 1.1 and B at 1.2 for every test here.
const made: string[] = [];
test.beforeEach(async () => {
  test.skip(ARRANGE, 'the main environment');
});
test.afterEach(async ({ page, request }) => {
  await page.goto('/');
  for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
  await atRest(request, 'work:1');
});

// The list, reached the way a person does: the page is not loaded again,
// so it keeps the listing the view last had.
async function toList(page: Page) {
  await page.getByTestId('back').click();
  await expect(page.getByTestId('panes')).toBeVisible();
}

// A and B made and each opened alone from the list, B last; A ended with
// the page on the list, and B renumbered. Answers B's id.
async function renumberedUnderList(page: Page, request: Parameters<typeof control>[0]) {
  await page.setViewportSize({ width: 1400, height: 900 });
  await signIn(page);
  const a = await control(request, '/split', { target: 'work:1.0', dir: 'h' });
  made.push(a);
  const b = await control(request, '/split', { target: a, dir: 'v' });
  made.push(b);
  await expect.poll(() => addressOf(page, b), { timeout: 10_000 }).toBe(at(2));
  for (const [address, id] of [
    [at(1), a],
    [at(2), b],
  ]) {
    await expect(row(page, address)).toBeVisible({ timeout: 10_000 });
    await row(page, address).click();
    await expect(tileOf(page, id)).toHaveCount(1, { timeout: 10_000 });
    // Long enough for the desk to be written with the tile on it.
    await page.waitForTimeout(2000);
    await toList(page);
  }
  await control(request, '/kill-pane', { target: a });
  made.splice(made.indexOf(a), 1);
  await expect.poll(() => addressOf(page, b), { timeout: 10_000 }).toBe(at(1));
  // The list has caught up: B's row is at its new place.
  await expect(row(page, at(2))).toHaveCount(0, { timeout: 15_000 });
  await expect(row(page, at(1))).toBeVisible();
  return b;
}

// The view is B's, at its new address, and stays so: no tile stands on
// the old address, none says there is no such pane, and nothing is gone.
async function onB(page: Page, b: string) {
  await expect(page).toHaveURL(new RegExp(`/p/${at(1)}$`), { timeout: 15_000 });
  for (let i = 0; i < 5; i++) {
    await expect(tiles(page)).toHaveCount(1);
    await expect(tileOf(page, b)).toHaveCount(1);
    await expect(tileOf(page, b)).toHaveAttribute('data-pane', at(1));
    await expect(page.getByTestId('pane-error')).toHaveCount(0);
    await expect(page.getByTestId('input')).not.toHaveAttribute('placeholder', 'no pane');
    await page.waitForTimeout(1000);
  }
  await expect(page.getByTestId('toast').filter({ hasText: 'is gone' })).toHaveCount(0);
}

test('153 a desk naming a pane the host renumbered opens on that pane, where it is now', async ({
  page,
  request,
}) => {
  const b = await renumberedUnderList(page, request);
  // The desk was written with B at its old place.
  await expect(page.getByTestId('desk-row')).toBeVisible();
  await page.getByTestId('desk-row').click();
  await onB(page, b);
});

test('153 going back to a view of a pane the host renumbered opens on that pane, where it is now', async ({
  page,
  request,
}) => {
  const b = await renumberedUnderList(page, request);
  // The history's entry before the list is B's view at its old place.
  await page.goBack();
  await onB(page, b);
});

test('153 the row of a pane the host renumbered opens on that pane', async ({ page, request }) => {
  const b = await renumberedUnderList(page, request);
  await row(page, at(1)).click();
  await onB(page, b);
});
