import { expect, test } from '@playwright/test';
import { atRest, control, HOST, openPane, settled, SHELL0, shot, signIn } from './fixtures';

// A tile never says *held* on silence, and never draws a pane out of
// readability: an ask still in flight is nobody holding the window,
// however long the answer takes, and a pane far bigger than its tile
// stops at half the chosen font and is clipped (issue #368).

const RO = `${HOST}/work/0.1`;

test('140 a tile whose ask has no answer yet is not held', async ({ page, request }, info) => {
  let slow = false;
  await page.route(/\/resize$/, async (route) => {
    if (slow) await new Promise((r) => setTimeout(r, 6000));
    await route.continue();
  });
  await signIn(page);
  await openPane(page, SHELL0);
  await settled(page);
  // The first fit lands, so the tile knows a size of its own: this is
  // the tile that used to turn held when a later ask went unanswered.
  await expect(page.getByTestId('syncing')).toHaveCount(0, { timeout: 15_000 });
  await expect(page.getByTestId('held')).toHaveCount(0);
  // The box changes and the answer is six seconds behind — a slow host,
  // or a hub that was away — which is past the three a tile once called
  // held.
  slow = true;
  await page.setViewportSize({ width: 900, height: 620 });
  await page.waitForTimeout(4000);
  // Nothing holds this window: the tile waits, and says nothing it
  // cannot stand behind. It used to read the new ask against the answer
  // to the one before and call that held, at once and for as long as
  // the answer took.
  await expect(page.getByTestId('held')).toHaveCount(0);
  await expect(page.locator('[data-testid="tile"][data-held]')).toHaveCount(0);
  // And it is still drawn at the chosen font, not scaled to a size the
  // host never refused.
  await expect(page.locator('[data-testid="tile"] [data-testid="screen"]')).not.toHaveAttribute(
    'data-font',
    /\d/,
  );
  await shot(page, info, '140-sync-no-answer');
  // The answer arrives: the tile settles, and nothing was ever held.
  slow = false;
  await expect.poll(() => page.getByTestId('syncing').count(), { timeout: 25_000 }).toBe(0);
  await expect(page.getByTestId('held')).toHaveCount(0);
  await page.setViewportSize({ width: 1200, height: 800 });
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('panes')).toBeVisible();
  await atRest(request, 'work:0');
});

test('140 a pane far bigger than its tile is drawn at the font floor and says it is clipped', async ({
  page,
  request,
}, info) => {
  await signIn(page);
  // A handset sizes the window to 500×300. The pane opened here cannot
  // be written, so nothing of this page sizes it: it is drawn scaled.
  await control(request, '/hold', { address: SHELL0, cols: '500', rows: '300', client: 'phone' });
  await openPane(page, RO);
  await settled(page);
  const chosen = await page.evaluate(() =>
    parseFloat(getComputedStyle(document.documentElement).getPropertyValue('--mx-screen-size')),
  );
  const screen = page.locator('[data-testid="tile"] [data-testid="screen"]');
  // Half the chosen font and no less: 300 rows in this box would be
  // under two pixels, and the old floor of 6 px let it get there.
  await expect
    .poll(async () => Number(await screen.getAttribute('data-font')), { timeout: 15_000 })
    .toBeGreaterThanOrEqual(chosen * 0.5);
  expect(Number(await screen.getAttribute('data-font'))).toBeLessThan(chosen * 0.5 + 0.1);
  // And the header says what that means: the pane is clipped.
  const size = page.locator('.mx-tile-head .mx-size[data-clipped]');
  await expect(size).toHaveCount(1);
  await expect(size).toHaveAttribute('title', /clipped/);
  await shot(page, info, '140-font-floor');
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('panes')).toBeVisible();
  await atRest(request, 'work:0');
});
