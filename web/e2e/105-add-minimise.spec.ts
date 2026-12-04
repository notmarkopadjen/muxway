import { expect, test, type Page } from '@playwright/test';
import { atRest, control, here, HOST, RO_TOKEN, settled, SHELL0, shot, signIn } from './fixtures';

// The add menu after the tabs: + pane and + session, then the minimised
// panes, then every other readable pane by host and session; a pick is
// one more tile and asks the hub nothing. `_` on a header minimises a
// tile: its pane is parked for later and its tab goes to the row above
// the keys, painted from the listing.

const RO = `${HOST}/work/0.1`;
const LOGS = `${HOST}/work/1.0`;
const BOB = 'bob-desktop/work/0.0';

const tile = (page: Page, address: string) => page.locator(`[data-pane="${address}"]`);
const entry = (page: Page, address: string) =>
  page.locator(`[data-testid="add-pane"][data-address="${address}"]`);

// The panes parked for later, as the listing says.
async function parked(page: Page): Promise<string[]> {
  const r = await page.request.get('/v1/panes', { headers: { 'X-Muxway-Client': 'e2e' } });
  return ((await r.json()) as { panes: { address: string; later?: boolean }[] }).panes
    .filter((p) => p.later)
    .map((p) => p.address);
}

// The panes split off by the control server, killed after each test.
const made105: string[] = [];
test.afterEach(async ({ request }) => {
  for (const id of made105.splice(0).reverse())
    await control(request, '/kill-pane', { target: id });
});

// Every request that would make something on a host.
function countMaking(page: Page) {
  const made = { n: 0 };
  page.on('request', (r) => {
    if (r.method() === 'POST' && /\/v1\/(windows\/|hosts\/.*\/sessions)/.test(r.url())) made.n++;
  });
  return made;
}

test('105 the add menu: + pane, + session, then the other panes by host and session; a pick is one more tile; eight open, a pick replaces', async ({
  page,
  request,
}, info) => {
  await signIn(page);
  await page.goto(`/p/${LOGS},${SHELL0}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await settled(page);
  const made = countMaking(page);
  // The + key opens it, Esc closes it.
  await page.keyboard.press('+');
  await expect(page.getByTestId('add-menu')).toBeVisible();
  await expect(page.getByTestId('add-split')).toBeEnabled();
  await expect(page.getByTestId('add-split')).toContainText('+ pane');
  await expect(page.getByTestId('add-session')).toBeEnabled();
  await expect(page.getByTestId('add-session')).toContainText('+ session');
  await expect(page.getByTestId('add-minimised')).toHaveCount(0);
  await expect(page.getByTestId('add-full')).toHaveCount(0);
  const groups = page.getByTestId('add-group');
  await expect(groups).toHaveCount(2);
  await expect(groups.nth(0)).toContainText(`${HOST} · work`);
  await expect(groups.nth(1)).toContainText('bob-desktop · work');
  await expect(page.getByTestId('add-pane')).toHaveCount(2);
  await expect(entry(page, RO)).toContainText(RO);
  await expect(entry(page, BOB)).toBeVisible();
  await shot(page, info, '105-add-menu');
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('add-menu')).toHaveCount(0);
  // + pane asks the hub once; the new pane is one more tile, focused.
  // An empty tile asks where first (spec 150) and *here* is its first
  // row.
  await page.getByTestId('add').click();
  await page.getByTestId('add-split').click();
  const [res] = await Promise.all([
    page.waitForResponse(
      (r) => r.url().includes('/v1/windows/') && r.request().method() === 'POST',
    ),
    here(page).dblclick(),
  ]);
  expect(res.status()).toBe(201);
  const split = ((await res.json()) as { pane: { address: string; pane_id: string } }).pane;
  expect(split.address).toMatch(new RegExp(`^${HOST}/work/1\\.1$`));
  await control(request, '/rename', { what: 'title', target: split.pane_id, name: 'test-pane' });
  await expect(page.getByTestId('tile')).toHaveCount(3);
  await expect(tile(page, split.address)).toHaveAttribute('data-focused', '');
  expect(made.n).toBe(1);
  // A pick is one more tile, focused, and the hub is not asked.
  await page.getByTestId('add').click();
  await expect(entry(page, split.address)).toHaveCount(0);
  await entry(page, RO).click();
  await expect(page.getByTestId('tile')).toHaveCount(4);
  await expect(tile(page, RO)).toHaveAttribute('data-focused', '');
  await expect(page).toHaveURL(
    new RegExp(`/p/${LOGS},${SHELL0},${split.address},${RO}$`.replace(/\//g, '\\/')),
  );
  expect(made.n).toBe(1);
  // Eight open: the menu says so, and a pick takes the focused tile's place.
  for (let i = 0; i < 4; i++) {
    made105.push(await control(request, '/split', { target: 'work:1.0', dir: 'h' }));
    await control(request, '/select-layout', { target: 'work:1', layout: 'tiled' });
  }
  const more = Array.from({ length: 4 }, (_, i) => `${HOST}/work/1.${i + 2}`);
  await expect(page.locator(`[data-testid="tab"][data-address="${more[3]}"]`)).toBeVisible({
    timeout: 10_000,
  });
  await page.goto(`/p/${LOGS},${SHELL0},${split.address},${RO},${more.join(',')}`);
  await expect(page.getByTestId('tile')).toHaveCount(8);
  await settled(page);
  const focused = (await page
    .locator('[data-testid="tile"][data-focused]')
    .getAttribute('data-pane'))!;
  await page.getByTestId('add').click();
  await expect(page.getByTestId('add-full')).toContainText('eight open: a pick replaces');
  await expect(page.getByTestId('add-pane')).toHaveCount(1);
  await shot(page, info, '105-add-menu-full');
  // + pane with eight open: the empty tile that asks where (spec 150)
  // stands in the focused tile's place, and `Esc` gives the place back.
  await page.getByTestId('add-split').click();
  await expect(page.getByTestId('empty-tile')).toHaveAttribute('data-focused', '');
  await expect(page.getByTestId('tile')).toHaveCount(7);
  await expect(tile(page, focused)).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('empty-tile')).toHaveCount(0);
  await expect(page.getByTestId('tile')).toHaveCount(8);
  await expect(tile(page, focused)).toHaveAttribute('data-focused', '');
  await page.getByTestId('add').click();
  await entry(page, BOB).click();
  await expect(page.getByTestId('tile')).toHaveCount(8);
  await expect(tile(page, BOB)).toHaveAttribute('data-focused', '');
  await expect(tile(page, focused)).toHaveCount(0);
  expect(made.n).toBe(1);
  // Leave the window as the other specs expect it.
  await control(request, '/kill-pane', { target: split.pane_id });
  await expect(page.getByTestId('tile')).toHaveCount(7, { timeout: 8000 });
  await page.goto('/');
  await atRest(request, 'work:1');
});

test('105 minimise: _ parks the pane and takes the tile to the row above the keys, painted from the listing; a click or the menu wakes it and brings it back', async ({
  page,
  request,
}, info) => {
  const logsId = await control(request, '/pane-id', { target: 'work:1.0' });
  await signIn(page);
  await page.goto(`/p/${SHELL0},${LOGS}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await settled(page);
  await tile(page, LOGS).getByTestId('minimise').click();
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(page).toHaveURL(new RegExp(`/p/${SHELL0}$`.replace(/\//g, '\\/')));
  const row = page.getByTestId('minimised');
  await expect(row).toBeVisible();
  const minimised = page.locator(`[data-testid="minimised-tab"][data-address="${LOGS}"]`);
  await expect(minimised).toHaveCount(1);
  await expect(page.locator(`[data-testid="tab"][data-address="${LOGS}"]`)).toHaveCount(0);
  // The last tile's button is on too: spec 131 has what it does.
  await expect(tile(page, SHELL0).getByTestId('minimise')).toBeEnabled();
  // The pane is parked on the host; the row's tab has the moon, and what
  // waits underneath when a notification comes, which does not call.
  await expect(minimised).toHaveAttribute('data-state', 'later');
  await expect.poll(() => parked(page), { timeout: 5000 }).toContain(LOGS);
  await control(request, '/notify', { pane: logsId, kind: 'question', text: 'ship it?' });
  await expect(minimised.getByTestId('under-later')).toContainText('?', { timeout: 10_000 });
  await expect(page.getByTestId('toast')).toHaveCount(0);
  await shot(page, info, '105-minimised');
  // The add menu lists it under minimised.
  await page.keyboard.press('+');
  await expect(page.getByTestId('add-minimised')).toHaveCount(1);
  await expect(page.getByTestId('add-minimised')).toHaveAttribute('data-address', LOGS);
  await expect(page.getByTestId('add-pane')).toHaveCount(2);
  await page.keyboard.press('Escape');
  // A click on its tab wakes the pane and brings the tile back, focused;
  // the strip has it again, awake.
  await minimised.click();
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect(tile(page, LOGS)).toHaveAttribute('data-focused', '');
  await expect(row).toHaveCount(0);
  await expect(page.locator(`[data-testid="tab"][data-address="${LOGS}"]`)).toHaveAttribute(
    'data-open',
    '',
  );
  await expect.poll(() => parked(page), { timeout: 5000 }).not.toContain(LOGS);
  // The - key minimises the focused tile; the menu's entry brings it back.
  await page.keyboard.press('-');
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(minimised).toHaveCount(1);
  await page.keyboard.press('+');
  await page.getByTestId('add-minimised').click();
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect(row).toHaveCount(0);
  // Answer the question, so the pane is quiet for the next spec, and
  // leave the view, so the windows are given back to the host.
  await page.getByTestId('input').fill('y');
  await page.getByTestId('input').press('Enter');
  await expect(tile(page, LOGS).locator('.mx-tile-head')).not.toHaveAttribute('data-state', /./, {
    timeout: 10_000,
  });
  // Nothing is parked before the page is left, so the next spec finds
  // nothing minimised.
  await expect.poll(() => parked(page), { timeout: 5000 }).toEqual([]);
  await page.goto('/');
  await expect(page.getByTestId('panes')).toBeVisible();
  await atRest(request, 'work:0', 'work:1');
});

test('105 security: a read-only account has + pane and + session dimmed with the reason; the other panes are still listed', async ({
  page,
}) => {
  await signIn(page, RO_TOKEN);
  await page.goto(`/p/${SHELL0}`);
  await expect(page.getByTestId('readonly')).toBeVisible();
  await settled(page);
  const made = countMaking(page);
  await page.getByTestId('add').click();
  await expect(page.getByTestId('add-split')).toBeDisabled();
  await expect(page.getByTestId('add-split')).toContainText('read only');
  await expect(page.getByTestId('add-session')).toBeDisabled();
  await expect(page.getByTestId('add-session')).toContainText('no sessions here');
  await expect(page.getByTestId('add-pane')).toHaveCount(2);
  await expect(entry(page, RO)).toBeVisible();
  await expect(entry(page, LOGS)).toBeVisible();
  await entry(page, LOGS).click();
  await expect(page.getByTestId('tile')).toHaveCount(2);
  expect(made.n).toBe(0);
});

test('105 + pane beside a pane with neighbours: the open tiles follow their panes by id when tmux renumbers them', async ({
  page,
  request,
}) => {
  const listing = async () => {
    const r = await page.request.get('/v1/panes', { headers: { 'X-Muxway-Client': 'web' } });
    return ((await r.json()) as { panes: { address: string; pane_id: string }[] }).panes;
  };
  await signIn(page);
  await page.goto(`/p/${SHELL0},${RO}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await settled(page);
  const before = await listing();
  const ids = [SHELL0, RO].map((a) => before.find((p) => p.address === a)!.pane_id);
  await page.getByTestId('add').click();
  await page.getByTestId('add-split').click();
  const [res] = await Promise.all([
    page.waitForResponse(
      (r) => r.url().includes('/v1/windows/') && r.request().method() === 'POST',
    ),
    here(page).dblclick(),
  ]);
  expect(res.status()).toBe(201);
  const split = ((await res.json()) as { pane: { address: string; pane_id: string } }).pane;
  await control(request, '/rename', { what: 'title', target: split.pane_id, name: 'test-pane' });
  // Three tiles, none named twice: the two that were open are still the
  // same panes, wherever tmux numbered them now.
  await expect(page.getByTestId('tile')).toHaveCount(3, { timeout: 8000 });
  await expect(page.getByText('a pane named twice')).toHaveCount(0);
  const after = await listing();
  const open = (await page.getByTestId('pane').getAttribute('data-panes'))!.split(' ');
  const openIds = open.map((a) => after.find((p) => p.address === a)?.pane_id);
  expect(openIds).toEqual([...ids, split.pane_id]);
  await expect(tile(page, split.address)).toHaveAttribute('data-focused', '');
  await page.goto('/');
  await control(request, '/kill-pane', { target: split.pane_id });
  await atRest(request, 'work:0');
});
