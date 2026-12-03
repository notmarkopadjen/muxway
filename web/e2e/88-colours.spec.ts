import { expect, test, type Locator, type Page } from '@playwright/test';
import { control, HOST, settled, shot, signIn, SHELL0 } from './fixtures';

// A waiting pane is drawn in the theme's own ink in every theme, with no
// second hue, so no amber in the green theme. It is never a filled
// ground: its tab and its header glow in the ink, the name is the
// theme's brightest ink and the badge is the one filled chip. A tab of a
// pane in the view is a box, any other is bare and stepped back.

const LOGS = `${HOST}/work/1.0`;

async function colour(page: Page, css: string) {
  return page.evaluate((c) => {
    const d = document.createElement('div');
    d.style.color = c;
    document.body.append(d);
    const out = getComputedStyle(d).color;
    d.remove();
    return out;
  }, css);
}

// A waiting tab or header: not filled with the ink, glowing in it, its
// name the bright ink and its badge a chip of the ink on the ground.
async function glowing(page: Page, el: Locator, name: string) {
  const ink = await colour(page, 'var(--mx-ink)');
  const bg = await colour(page, 'var(--mx-bg)');
  const bright = await colour(page, 'var(--mx-ink-bright)');
  const got = await el.evaluate((e, n) => {
    const s = getComputedStyle(e);
    const badge = getComputedStyle(e.querySelector('.mx-badge')!);
    return {
      bg: s.backgroundColor,
      fg: s.color,
      shadow: s.boxShadow,
      name: getComputedStyle(e.querySelector(n)!).color,
      chip: badge.backgroundColor,
      chipInk: badge.color,
    };
  }, name);
  expect(got.bg).not.toBe(ink);
  expect(got.fg).toBe(ink);
  expect(got.shadow).toContain('inset');
  expect(got.name).toBe(bright);
  expect(got.chip).toBe(ink);
  expect(got.chipInk).toBe(bg);
}

test('88 a waiting tab and header glow in the theme ink, never filled, in every theme', async ({
  page,
  request,
}, info) => {
  await signIn(page);
  const pane = await control(request, '/pane-id', { target: 'work:0.0' });
  await control(request, '/notify', { pane, kind: 'question', text: 'which one?' });
  await page.goto(`/p/${SHELL0},${LOGS}`);
  await expect(page.getByTestId('tile')).toHaveCount(2);
  await settled(page);
  const tab = page.locator(`[data-testid="tab"][data-address="${SHELL0}"]`);
  const head = page.locator(`[data-pane="${SHELL0}"] .mx-tile-head`);
  await expect(tab).toHaveAttribute('data-state', 'waiting');
  // The waiting tab flashes its edge now and then and never dims. A tab
  // of a pane in the view is a box at full strength, focused or not; one
  // that is not in the view has no box and steps back. Nothing is bold.
  expect(await tab.evaluate((e) => getComputedStyle(e).animationName)).toBe('mx-tab-flash');
  expect(await tab.evaluate((e) => getComputedStyle(e).opacity)).toBe('1');
  expect(await tab.evaluate((e) => getComputedStyle(e).fontWeight)).toBe('400');
  const other = page.locator(`[data-testid="tab"][data-address="${LOGS}"]`);
  expect(await other.evaluate((e) => getComputedStyle(e).opacity)).toBe('1');
  expect(await other.evaluate((e) => getComputedStyle(e).animationName)).toBe('none');
  expect(await other.evaluate((e) => getComputedStyle(e).borderTopColor)).not.toBe(
    'rgba(0, 0, 0, 0)',
  );
  const away = page.locator(`[data-testid="tab"][data-address="${HOST}/work/0.1"]`);
  await expect(away).not.toHaveAttribute('data-open');
  expect(await away.evaluate((e) => getComputedStyle(e).opacity)).toBe('0.6');
  expect(await away.evaluate((e) => getComputedStyle(e).borderTopColor)).toBe('rgba(0, 0, 0, 0)');
  expect(await away.evaluate((e) => getComputedStyle(e).backgroundColor)).toBe('rgba(0, 0, 0, 0)');
  // The tiles start right under the header: no air above them.
  expect(await page.locator('.mx-main').evaluate((e) => getComputedStyle(e).paddingTop)).toBe(
    '0px',
  );
  for (const theme of ['amber', 'green', 'paper']) {
    await expect(page.locator('html')).toHaveAttribute(
      'data-theme',
      theme === 'amber' ? '' : theme,
    );
    await glowing(page, tab, '.mx-tab-name');
    await glowing(page, head, '.mx-title-name');
    // The tab's icon follows the theme.
    await expect(page.locator('link[rel="icon"]')).toHaveAttribute(
      'href',
      theme === 'amber' ? '/icon.svg' : `/icon-${theme}.svg`,
    );
    if (theme === 'green') {
      const amber = await colour(page, '#ffb000');
      expect(await tab.evaluate((e) => getComputedStyle(e).backgroundColor)).not.toBe(amber);
      await shot(page, info, '88-waiting-green');
    }
    await page.keyboard.press('t');
  }
  await control(request, '/notify', { pane, kind: 'working' });
});
