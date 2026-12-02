import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { paneLoaded, settled, SHELL0, shot, signIn } from './fixtures';
import { addressOf, closeMade, otherPane, say } from './talk';

// The agents environment (see 109), where panes can talk. A talk group
// pulls its tabs together on the strip, and the pull is drawn only: the
// owner's stored order is never rewritten by it, and nothing moves under
// a pointer that holds a tab, so the pane that was pressed is the pane
// that is dropped. The keys that walk the strip walk it as it is drawn.
// The specs before this one leave the window's own panes as they please,
// so each test splits two fresh panes: with the first pane's tab that is
// three at least, and the fresh one further along talks to the first.
test.skip(!process.env.MX_AGENTS, 'needs the agents environment');

test.afterEach(async ({ request }) => closeMade(request));

const tab = (page: Page, a: string) => page.locator(`[data-testid="tab"][data-address="${a}"]`);
const tile = (page: Page, a: string) => page.locator(`[data-testid="tile"][data-pane="${a}"]`);
const order = (page: Page) =>
  page
    .locator('[data-testid="tabs"] [data-testid="tab"]')
    .evaluateAll((els) => els.map((e) => e.getAttribute('data-address')!));
const stored = (page: Page) => page.evaluate(() => localStorage.getItem('mx-tab-order'));

// Two fresh panes and the first pane open; the fresh one whose tab is
// further along the strip is the one that talks.
async function talker(request: APIRequestContext, page: Page) {
  const made = [await otherPane(request), await otherPane(request)];
  await signIn(page);
  await page.goto(`/p/${SHELL0}`);
  await paneLoaded(page);
  await settled(page);
  const at = async (id: string) => (await order(page)).indexOf(await addressOf(request, id));
  await expect
    .poll(async () => Math.min(await at(made[0].id), await at(made[1].id)), { timeout: 10_000 })
    .toBeGreaterThan(0);
  const far = (await at(made[0].id)) > (await at(made[1].id)) ? made[0] : made[1];
  return { id: far.id, address: await addressOf(request, far.id) };
}

test('141 a group forming under a pressed tab moves nothing: the pane pressed is the pane dropped, and the stored order is the owner’s', async ({
  page,
  request,
}, info) => {
  await page.setViewportSize({ width: 1400, height: 900 });
  const { id: last, address: LAST } = await talker(request, page);
  const before = await order(page);
  // The tab next to the first one is the one pressed; the last tab is
  // further along, and a group with the first pane will pull it here.
  const pressed = before[1];
  expect(before[0]).toBe(SHELL0);
  expect(before.indexOf(LAST)).toBeGreaterThan(1);
  expect(pressed).not.toBe(LAST);
  const kept = await stored(page);
  // Every write of the desk carries the order: it must stay the owner's.
  const orders: string[] = [];
  page.on('request', (r) => {
    if (r.method() === 'GET' || !r.url().includes('/desk')) return;
    try {
      const body = r.postDataJSON() as { order?: string[] } | null;
      if (body?.order) orders.push(JSON.stringify(body.order));
    } catch {
      /* not JSON: not the desk's order */
    }
  });
  // Press the tab and hold it there.
  const box = (await tab(page, pressed).boundingBox())!;
  const at = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
  await page.mouse.move(at.x, at.y);
  await page.mouse.down();
  // The last pane writes to the first: a group forms while the tab is held.
  await say(request, SHELL0, last, { key: 'C-l' });
  await expect(tile(page, SHELL0)).toHaveAttribute('data-group', '', { timeout: 10_000 });
  await page.waitForTimeout(300);
  // Held: the strip is as it was when the tab was pressed.
  expect(await order(page)).toEqual(before);
  await shot(page, info, '141-held');
  // Now the drag: onto the right part of the open tile.
  const target = (await tile(page, SHELL0).boundingBox())!;
  const to = { x: target.x + target.width * 0.9, y: target.y + target.height / 2 };
  await page.mouse.move(at.x + 6, at.y + 6, { steps: 3 });
  await page.mouse.move(to.x, to.y, { steps: 12 });
  await page.mouse.up();
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await expect(page.getByTestId('pane')).toHaveAttribute('data-panes', `${SHELL0} ${pressed}`);
  // Let go, the strip draws the group: the last tab beside the first, in one frame.
  const group = page.getByTestId('tab-group');
  await expect(group).toHaveCount(1);
  await expect(group.getByTestId('tab')).toHaveCount(2);
  await expect.poll(async () => (await order(page)).slice(0, 2)).toEqual([SHELL0, LAST]);
  await shot(page, info, '141-dropped');
  // Drawn, not stored: the owner's order is what it was, in the browser
  // and in every write of the desk.
  await page.waitForTimeout(1500);
  expect(await stored(page)).toBe(kept);
  const pulled = JSON.stringify([SHELL0, LAST]).slice(0, -1);
  expect(orders.filter((o) => o.startsWith(pulled))).toEqual([]);
});

test('141 the keys walk the strip as it is drawn: ] takes the pulled neighbour, } moves the tab past it', async ({
  page,
  request,
}, info) => {
  const { id: last, address: LAST } = await talker(request, page);
  await say(request, SHELL0, last, { key: 'C-l' });
  const group = page.getByTestId('tab-group');
  await expect(group).toHaveCount(1, { timeout: 10_000 });
  const drawn = await order(page);
  expect(drawn.slice(0, 2)).toEqual([SHELL0, LAST]);
  const third = drawn[2];
  // ] in a single tile: the drawn neighbour, the pulled tab.
  await page.keyboard.press(']');
  await expect(tab(page, LAST)).toHaveAttribute('data-focused', '');
  await page.keyboard.press('[');
  await expect(tab(page, SHELL0)).toHaveAttribute('data-focused', '');
  // } on the group's last tab takes it one place along what is drawn:
  // past the tab after the frame, and out of the frame.
  await page.keyboard.press(']');
  await page.keyboard.press('}');
  await expect.poll(async () => (await order(page)).slice(0, 3)).toEqual([SHELL0, third, LAST]);
  // Apart, each member keeps a frame of its own.
  await expect(page.getByTestId('tab-group')).toHaveCount(2);
  await shot(page, info, '141-stepped-out');
  // { brings it back beside its group: one frame again.
  await page.keyboard.press('{');
  await expect.poll(async () => (await order(page)).slice(0, 3)).toEqual([SHELL0, LAST, third]);
  await expect(page.getByTestId('tab-group')).toHaveCount(1);
});
