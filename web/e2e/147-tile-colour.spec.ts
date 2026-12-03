import { expect, test, type Locator, type Page } from '@playwright/test';
import { control, HOST, settled, SHELL0, shot, signIn } from './fixtures';

// A tile shows its directory's colour (#405): beside the rule at the
// header's left, the header's ground is tinted and the screen carries a
// glow of the colour inside its edges, the middle left the theme's
// ground. A pane without a directory is drawn as before, a pin moves the
// colour and `none` takes it away, a waiting header keeps its tint and
// glows (its screen in the ink while it waits, #411), a working pane steps back, and
// the window view's cells are drawn the same way.

const ARRANGE = !!process.env.MX_ARRANGE;
const DOCS = (process.env.MX_PREVIEW ?? '') + '/docs';
const RO = `${HOST}/work/0.1`;
const hdr = { 'X-Muxway-Client': 'e2e' };

async function pin(page: Page, colours: Record<string, string>) {
  const r = await page.request.get('/v1/colours', { headers: hdr });
  const { rev } = (await r.json()) as { rev: number };
  const w = await page.request.put('/v1/colours', { headers: hdr, data: { colours, rev } });
  expect(w.ok(), 'the pin is kept').toBe(true);
}

// A computed colour as [r, g, b, a], channels 0..1, from either way the
// browser writes one.
function parse(colour: string): number[] {
  const srgb = /color\(srgb ([\d.e-]+) ([\d.e-]+) ([\d.e-]+)(?: \/ ([\d.e-]+))?\)/.exec(colour);
  if (srgb) return [+srgb[1], +srgb[2], +srgb[3], srgb[4] === undefined ? 1 : +srgb[4]];
  const rgb = /rgba?\(([\d.]+), ([\d.]+), ([\d.]+)(?:, ([\d.]+))?\)/.exec(colour);
  if (rgb) return [+rgb[1] / 255, +rgb[2] / 255, +rgb[3] / 255, rgb[4] === undefined ? 1 : +rgb[4]];
  throw new Error(`not a colour: ${colour}`);
}
// The directory's glow: the last layer of a screen's shadow, after the
// theme's own. Its colour and its blur.
async function glow(screen: Locator) {
  const shadow = await screen.evaluate((e) => getComputedStyle(e).boxShadow);
  const inset = shadow
    .split(/,(?![^(]*\))/)
    .filter((s) => s.includes('inset'))
    .pop();
  expect(inset, `an inset in "${shadow}"`).toBeTruthy();
  return { colour: parse(inset!), blur: /\) 0px 0px (\d+)px/.exec(inset!)?.[1] };
}
// The header's tint: the first stop of its layer, or nothing.
async function tint(head: Locator) {
  const image = await head.evaluate((e) => getComputedStyle(e).backgroundImage);
  return image === 'none' ? null : parse(image);
}
// A palette entry as the page's theme has it.
async function entry(page: Page, name: string) {
  const hex = await page.evaluate(
    (n) => getComputedStyle(document.documentElement).getPropertyValue(`--mx-dir-${n}`).trim(),
    name,
  );
  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255);
}
function near(got: number[], want: number[]) {
  for (let i = 0; i < 3; i++) expect(Math.abs(got[i] - want[i])).toBeLessThan(0.01);
}

test.describe(() => {
  test.skip(ARRANGE, 'the main environment');

  test.afterEach(async ({ page, request }) => {
    await pin(page, {});
    const pane = await control(request, '/pane-id', { target: 'work:0.0' });
    await control(request, '/notify', { pane, kind: 'working', text: '' });
    await control(request, '/rename', { what: 'title', target: 'work:0.0', name: 'test-pane' });
  });

  test('147 security: a pane whose directory the token was not given is drawn without tint or glow', async ({
    page,
  }) => {
    await signIn(page);
    await pin(page, { [DOCS]: 'green' });
    await page.goto(`/p/${SHELL0},${RO}`);
    await expect(page.getByTestId('tile')).toHaveCount(2);
    await settled(page);
    const plain = page.locator(`[data-testid="tile"][data-pane="${RO}"]`);
    await expect(plain.locator('.mx-tile-head')).toHaveAttribute('data-mode', 'read');
    await expect(plain.locator('.mx-tile-head')).not.toHaveAttribute('data-colour');
    expect((await glow(plain.locator('.mx-screen'))).colour[3]).toBe(0);
    expect((await tint(plain.locator('.mx-tile-head')))?.[3] ?? 0).toBe(0);
  });

  test('147 a tile shows its directory’s colour: the screen glows at its edges, the header is tinted; a pin moves it, none takes it away, a waiting header keeps its tint, a working pane steps back', async ({
    page,
    request,
  }, info) => {
    await page.setViewportSize({ width: 1400, height: 900 });
    await signIn(page);
    await pin(page, { [DOCS]: 'green' });
    await page.goto(`/p/${SHELL0},${RO}`);
    await expect(page.getByTestId('tile')).toHaveCount(2);
    await settled(page);
    const tile = page.locator(`[data-testid="tile"][data-pane="${SHELL0}"]`);
    const head = tile.locator('.mx-tile-head');
    const screen = tile.locator('.mx-screen');
    await expect(head).toHaveAttribute('data-colour', 'green');
    const green = await entry(page, 'green');
    let g = await glow(screen);
    near(g.colour, green);
    expect(g.colour[3]).toBeCloseTo(0.3, 2);
    expect(g.blur).toBe('35');
    let t = await tint(head);
    near(t!, green);
    expect(t![3]).toBeCloseTo(0.34, 2);
    // The rule at the header's left is still there, and the screen's own
    // ground is the theme's.
    near(parse(await head.evaluate((e) => getComputedStyle(e).borderLeftColor)), green);
    expect(parse(await screen.evaluate((e) => getComputedStyle(e).backgroundColor))).toEqual([
      0, 0, 0, 1,
    ]);
    await shot(page, info, '147-tile-colour');
    // The paper theme: the same, in its own palette.
    await page.keyboard.press('t');
    await page.keyboard.press('t');
    await expect(page.locator('html')).toHaveAttribute('data-theme', 'paper');
    const paper = await entry(page, 'green');
    expect(paper).not.toEqual(green);
    near((await glow(screen)).colour, paper);
    near((await tint(head))!, paper);
    await shot(page, info, '147-tile-colour-paper');
    await page.keyboard.press('t');
    await expect(page.locator('html')).toHaveAttribute('data-theme', '');
    // Another pin, and the colour follows.
    await pin(page, { [DOCS]: 'pink' });
    await expect(head).toHaveAttribute('data-colour', 'pink', { timeout: 15_000 });
    near((await glow(screen)).colour, await entry(page, 'pink'));
    // A waiting header keeps its tint and glows. Among several tiles the
    // screen's glow is the ink's while it waits (#411), and the directory's
    // again once it is answered.
    const pane = await control(request, '/pane-id', { target: 'work:0.0' });
    await control(request, '/notify', { pane, kind: 'question', text: 'which one?' });
    await expect(head).toHaveAttribute('data-state', 'waiting', { timeout: 10_000 });
    expect((await tint(head))![3]).toBeCloseTo(0.34, 2);
    expect(await head.evaluate((e) => getComputedStyle(e).boxShadow)).toContain('inset');
    g = await glow(screen);
    expect(g.colour[3]).toBeCloseTo(0.38, 2);
    expect(g.blur).toBe('60');
    await control(request, '/notify', { pane, kind: 'working', text: '' });
    await expect(head).not.toHaveAttribute('data-state', 'waiting', { timeout: 10_000 });
    near((await glow(screen)).colour, await entry(page, 'pink'));
    // A working pane steps back: a fainter header and a fainter glow.
    await control(request, '/rename', { what: 'title', target: 'work:0.0', name: '✳ building' });
    await control(request, '/notify', { pane, kind: 'working', text: '' });
    await expect(head).toHaveAttribute('data-state', 'working', { timeout: 15_000 });
    expect((await tint(head))![3]).toBeCloseTo(0.12, 2);
    expect((await glow(screen)).colour[3]).toBeCloseTo(0.14, 2);
    await control(request, '/rename', { what: 'title', target: 'work:0.0', name: 'test-pane' });
    await expect(head).not.toHaveAttribute('data-state', 'working', { timeout: 15_000 });
    // No colour at all.
    await pin(page, { [DOCS]: 'none' });
    await expect(head).not.toHaveAttribute('data-colour', { timeout: 15_000 });
    expect((await glow(screen)).colour[3]).toBe(0);
    t = await tint(head);
    expect(t?.[3] ?? 0).toBe(0);
  });

  test('147 the window view’s cell is drawn the same way', async ({ page }, info) => {
    await page.setViewportSize({ width: 1400, height: 900 });
    await signIn(page);
    await pin(page, { [DOCS]: 'cyan' });
    await page.goto(`/w/${HOST}/work/0`);
    await expect(page.getByTestId('cell')).toHaveCount(2);
    await settled(page);
    const head = page.locator('.mx-cell-head[data-colour="cyan"]');
    await expect(head).toHaveCount(1);
    const cell = page.getByTestId('cell').filter({ has: head });
    const cyan = await entry(page, 'cyan');
    const g = await glow(cell.locator('.mx-screen'));
    near(g.colour, cyan);
    expect(g.colour[3]).toBeCloseTo(0.3, 2);
    const t = await tint(head);
    near(t!, cyan);
    expect(t![3]).toBeCloseTo(0.34, 2);
    const other = page.getByTestId('cell').filter({ hasNot: head });
    expect((await glow(other.locator('.mx-screen'))).colour[3]).toBe(0);
    await shot(page, info, '147-cell-colour');
  });
});
