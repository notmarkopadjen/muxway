import { expect, test, type Page } from '@playwright/test';
import { HOST, SHELL0, settled, shot, signIn } from './fixtures';

// A desk per person: two people on one hub, each in their own browser,
// open their own tiles; neither view follows the other's, and each one's
// desk comes back for them alone. Alice's second device follows her.

const ALICE = process.env.MX_ALICE_TOKEN ?? '';
const ALICE2 = process.env.MX_ALICE2_TOKEN ?? '';
const BOB = process.env.MX_BOB_TOKEN ?? '';
const LOGS = `${HOST}/work/1.0`;

async function deskPanes(page: Page) {
  const r = await page.request.get('/v1/desk', { headers: { 'X-Muxway-Client': 'e2e' } });
  return ((await r.json()) as { desk: { panes?: string[] } }).desk.panes ?? [];
}

test('152 two people on one hub keep their own desks: neither view follows the other', async ({
  page,
  browser,
}, info) => {
  test.skip(!ALICE || !BOB, 'the people tokens are set by the UI environment');
  // Alice, in this browser: the first shell.
  await signIn(page, ALICE);
  await page.goto(`/p/${SHELL0}`);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await settled(page);
  await expect.poll(() => deskPanes(page), { timeout: 5000 }).toEqual([SHELL0]);
  await shot(page, info, '152-alice-tiles');
  // Bob, in his own browser: the logs.
  const bobCtx = await browser.newContext({ ignoreHTTPSErrors: true });
  const bob = await bobCtx.newPage();
  await signIn(bob, BOB);
  // His first desk is empty: the list, not Alice's tiles.
  expect(await deskPanes(bob)).toEqual([]);
  await bob.goto(`/p/${LOGS}`);
  await expect(bob.getByTestId('tile')).toHaveCount(1);
  await settled(bob);
  await expect.poll(() => deskPanes(bob), { timeout: 5000 }).toEqual([LOGS]);
  await shot(bob, info, '152-bob-tiles');
  // Alice's view stays on her shell, untouched for longer than a desk
  // takes to follow; her desk is still hers.
  await page.waitForTimeout(3000);
  await expect(page.getByTestId('tile')).toHaveCount(1);
  await expect(page.getByTestId('tile')).toHaveAttribute('data-pane', SHELL0);
  expect(await deskPanes(page)).toEqual([SHELL0]);
  await shot(page, info, '152-alice-after-bob');
  // Each one's list offers their own desk, written by them, and D opens it.
  for (const [who, pane, by] of [
    [page, SHELL0, 'alice-browser'],
    [bob, LOGS, 'bob-browser'],
  ] as const) {
    await who.goto('/');
    await expect(who.getByTestId('desk-row')).toContainText('1 pane');
    await expect(who.getByTestId('desk-row')).toContainText(by);
    await who.keyboard.press('D');
    await expect(who.getByTestId('tile')).toHaveAttribute('data-pane', pane, { timeout: 10_000 });
  }
  // Alice's second device has her desk, and only hers.
  if (ALICE2) {
    const ctx2 = await browser.newContext({ ignoreHTTPSErrors: true });
    const phone = await ctx2.newPage();
    await signIn(phone, ALICE2);
    await expect(phone.getByTestId('desk-row')).toContainText('alice-browser');
    await phone.keyboard.press('D');
    await expect(phone.getByTestId('tile')).toHaveAttribute('data-pane', SHELL0, {
      timeout: 10_000,
    });
    await shot(phone, info, '152-alice-phone');
    await ctx2.close();
  }
  await bobCtx.close();
});
