import { expect, test, type APIRequestContext, type Locator, type Page } from '@playwright/test';
import { atRest, control, settled, shot, signIn } from './fixtures';

// Among several tiles, one look says which pane needs the owner (#411).
// The status is the first thing in a tile's header. A tile that waits
// glows whole, frame and screen, and is the only frame that glows: the
// focus has the accent's bar. While one waits the others step back in
// three steps: the focus not at all, a turn that ended (done: the notice
// was looked at, the harness still waits) a little, the rest to a half.
// Nothing is dimmed when nothing waits, or with one tile.

const ARRANGE = !!process.env.MX_ARRANGE;
const PREVIEW = process.env.MX_PREVIEW ?? '';
const hdr = { 'X-Muxway-Client': 'e2e' };

// Four panes of invented work: a turn that ended, one that runs and has
// the focus, one that waits, and a shell.
const PANES = [
  {
    key: 'api',
    colour: 'cyan',
    title: '✳ migrate the orders table',
    lines: [
      '● The migration runs clean on a copy of the',
      '  fixtures. Two ways to backfill old rows:',
      '  in the migration itself, or as a job after',
      '  the deploy. Which one do you want?',
      '',
      '> ',
    ],
  },
  {
    key: 'web',
    colour: 'violet',
    title: '✳ cart totals',
    lines: [
      '> the total is wrong with two coupons',
      '',
      '● Read(src/cart/total.ts)',
      '  ⎿ 212 lines',
      '● Bash(npm test -- cart)',
      '  ⎿ running…',
    ],
  },
  {
    key: 'docs',
    colour: 'lime',
    title: '✳ release notes',
    lines: [
      '● The notes for 2.4 are drafted from the',
      '  merged pull requests.',
      '',
      '  Do you want them sorted by hand first?',
      '',
      '> ',
    ],
  },
  {
    key: 'logs',
    colour: 'pink',
    title: 'test-pane',
    lines: ['12:04:11 GET /cart 200 18ms', '12:05:02 GET /health 200 1ms'],
  },
];
const [API, WEB, DOCS, LOGS] = [0, 1, 2, 3];

async function listing(page: Page) {
  const r = await page.request.get('/v1/panes', { headers: hdr });
  return (
    (await r.json()) as {
      panes: {
        address: string;
        pane_id: string;
        cwd?: string;
        mode: string;
        alias?: string;
        done_at?: number;
      }[];
    }
  ).panes;
}

// A computed colour as [r, g, b, a], channels 0..1.
function parse(colour: string): number[] {
  const srgb = /color\(srgb ([\d.e-]+) ([\d.e-]+) ([\d.e-]+)(?: \/ ([\d.e-]+))?\)/.exec(colour);
  if (srgb) return [+srgb[1], +srgb[2], +srgb[3], srgb[4] === undefined ? 1 : +srgb[4]];
  const rgb = /rgba?\(([\d.]+), ([\d.]+), ([\d.]+)(?:, ([\d.]+))?\)/.exec(colour);
  if (rgb) return [+rgb[1] / 255, +rgb[2] / 255, +rgb[3] / 255, rgb[4] === undefined ? 1 : +rgb[4]];
  throw new Error(`not a colour: ${colour}`);
}
async function token(page: Page, name: string) {
  const v = await page.evaluate((n) => {
    const probe = document.createElement('i');
    probe.style.color = `var(${n})`;
    document.body.append(probe);
    const c = getComputedStyle(probe).color;
    probe.remove();
    return c;
  }, name);
  return parse(v).slice(0, 3);
}
function near(got: number[], want: number[], what: string) {
  for (let i = 0; i < 3; i++)
    expect(Math.abs(got[i] - want[i]), `${what}: ${got} is not ${want}`).toBeLessThan(0.02);
}
const css = (l: Locator, prop: string) =>
  l.evaluate((e, p) => getComputedStyle(e).getPropertyValue(p), prop);
// The glow inside a screen's edges: the last inset layer of its shadow.
async function inside(screen: Locator) {
  const shadow = await css(screen, 'box-shadow');
  const inset = shadow
    .split(/,(?![^(]*\))/)
    .filter((s) => s.includes('inset'))
    .pop();
  expect(inset, `an inset in "${shadow}"`).toBeTruthy();
  return { colour: parse(inset!), blur: /\) 0px 0px (\d+)px/.exec(inset!)?.[1] };
}
// The header's tint: the first stop of its layer.
async function tint(head: Locator) {
  const image = await css(head, 'background-image');
  return image === 'none' ? 0 : parse(image)[3];
}

const made: string[] = [];
let ids: string[] = [];
let addr: string[] = [];
// The name the first pane had before the scene: later specs find it by that.
let named = '';

async function scene(page: Page, request: APIRequestContext) {
  ids = [await control(request, '/pane-id', { target: 'work:1.0' })];
  for (let i = 0; i < 3; i++) {
    const id = await control(request, '/split', { target: 'work:1.0', dir: 'h' });
    made.push(id);
    ids.push(id);
    await control(request, '/select-layout', { target: 'work:1', layout: 'tiled' });
  }
  await signIn(page);
  const pins: Record<string, string> = {};
  for (const [i, p] of PANES.entries()) {
    const dir = `${PREVIEW}/shop/${p.key}`;
    pins[dir] = p.colour;
    const print = p.lines.map((l) => `'${l}'`).join(' ');
    // The pane sits in a silent read, so a key the test sends leaves no mark.
    await control(request, '/send', {
      target: ids[i],
      text: `mkdir -p ${dir} && cd ${dir} && clear && printf '%s\\n' ${print} && read -s x`,
    });
    await control(request, '/rename', { what: 'title', target: ids[i], name: p.title });
  }
  const { rev } = (await (await page.request.get('/v1/colours', { headers: hdr })).json()) as {
    rev: number;
  };
  const put = await page.request.put('/v1/colours', { headers: hdr, data: { colours: pins, rev } });
  expect(put.ok(), 'the pins are kept').toBe(true);
  await expect
    .poll(async () => (await listing(page)).filter((p) => p.cwd?.includes('/shop/')).length, {
      timeout: 30_000,
    })
    .toBe(4);
  const panes = await listing(page);
  addr = ids.map((id) => panes.find((p) => p.pane_id === id)!.address);
  named = panes.find((p) => p.pane_id === ids[0])!.alias ?? '';
  for (const [i, p] of PANES.entries()) {
    expect(panes.find((x) => x.pane_id === ids[i])!.mode, `${p.key} is writable`).toBe('write');
    const r = await page.request.post(`/v1/panes/${addr[i]}/alias`, {
      headers: hdr,
      data: { alias: p.key },
    });
    expect(r.ok(), `alias ${p.key}`).toBe(true);
  }
}
const notify = (request: APIRequestContext, i: number, kind: string, text = '') =>
  control(request, '/notify', { pane: ids[i], kind, text });
// A key from this client, as the key row sends one.
async function key(page: Page, i: number) {
  const r = await page.request.post(`/v1/panes/${addr[i]}/input`, {
    headers: hdr,
    data: { key: 'Down' },
  });
  expect(r.ok(), 'the key is taken').toBe(true);
}
const tile = (page: Page, i: number) =>
  page.locator(`[data-testid="tile"][data-pane="${addr[i]}"]`);
const head = (page: Page, i: number) => tile(page, i).locator('.mx-tile-head');
const screen = (page: Page, i: number) => tile(page, i).locator('.mx-screen');
const cell = (page: Page, i: number) => head(page, i).getByTestId('status-cell');
const focus = (page: Page, i: number) => head(page, i).click({ position: { x: 200, y: 18 } });
const still = async (page: Page) => {
  await page.addStyleTag({ content: '.mx-toaster { display: none; }' }).catch(() => undefined);
  await page.mouse.move(700, 880);
};

// The scene of the issue: docs waits, web works and has the focus, api
// ended its turn and the notice was looked at, logs is a shell.
async function fourTiles(page: Page, request: APIRequestContext) {
  await scene(page, request);
  await notify(request, API, 'done');
  await notify(request, WEB, 'working');
  await notify(request, DOCS, 'idle');
  await page.goto(`/p/${addr.join(',')}`);
  await expect(page.getByTestId('tile')).toHaveCount(4);
  await settled(page);
  await key(page, API);
  await focus(page, WEB);
  // A change in the last ten seconds reads as working: the screens settle.
  await expect(tile(page, DOCS)).toHaveAttribute('data-state', 'waiting', { timeout: 30_000 });
  await expect(tile(page, API)).toHaveAttribute('data-state', 'done', { timeout: 30_000 });
  await expect(tile(page, WEB)).toHaveAttribute('data-state', 'working', { timeout: 30_000 });
  await expect(tile(page, LOGS)).not.toHaveAttribute('data-state', /./, { timeout: 30_000 });
  await expect(tile(page, WEB)).toHaveAttribute('data-focused', '');
}

test.describe(() => {
  test.skip(ARRANGE, 'the main environment');
  test.describe.configure({ timeout: 240_000 });

  test.afterEach(async ({ page, request }) => {
    for (const id of made.splice(0).reverse()) await control(request, '/kill-pane', { target: id });
    const first = await control(request, '/pane-id', { target: 'work:1.0' });
    await control(request, '/notify', { pane: first, kind: 'working', text: '' });
    await control(request, '/key', { target: 'work:1.0', key: 'Enter' });
    // Back where the scene found it: the environment has no HOME for a bare cd.
    await control(request, '/send', { target: 'work:1.0', text: 'cd - > /dev/null && clear' });
    await control(request, '/rename', { what: 'title', target: 'work:1.0', name: 'test-pane' });
    const { rev } = (await (await page.request.get('/v1/colours', { headers: hdr })).json()) as {
      rev: number;
    };
    await page.request.put('/v1/colours', { headers: hdr, data: { colours: {}, rev } });
    // The split panes took their names with them; the first has its own back.
    const kept = (await listing(page)).find((p) => p.pane_id === ids[0]);
    if (kept)
      await page.request.post(`/v1/panes/${kept.address}/alias`, {
        headers: hdr,
        data: { alias: named },
      });
    await atRest(request, 'work:1');
  });

  test('149 the status is first in a tile’s header; a waiting tile glows whole, the focus has no frame, the others step back in three steps', async ({
    page,
    request,
  }, info) => {
    await page.setViewportSize({ width: 1400, height: 900 });
    await fourTiles(page, request);
    const ink = await token(page, '--mx-ink');
    const dim = await token(page, '--mx-ink-dim');

    // The status cell is the header's first child on every tile: the
    // filled chip, the ring, the check in the full ink, or its place.
    for (const i of [API, WEB, DOCS, LOGS]) {
      const first = head(page, i).locator(':scope > :first-child');
      await expect(first).toHaveAttribute('data-testid', 'status-cell');
      expect(await css(first, 'width'), 'the cell keeps its place').toBe('18px');
    }
    const chip = cell(page, DOCS).getByTestId('badge');
    await expect(chip).toHaveText('z');
    near(
      parse(await css(chip, 'background-color')),
      ink,
      'the waiting chip is filled with the ink',
    );
    await expect(cell(page, WEB).getByTestId('working')).toBeVisible();
    near(parse(await css(cell(page, WEB).getByTestId('working'), 'color')), ink, 'the ring');
    const check = cell(page, API).getByTestId('turn');
    await expect(check).toHaveText('✓');
    near(parse(await css(check, 'color')), ink, 'the check is the full ink, not the dim one');
    expect(parse(await css(check, 'background-color'))[3], 'the check is never filled').toBe(0);
    await expect(cell(page, LOGS).locator('.mx-badge')).toHaveCount(0);
    // The word is at the header's end, without a second mark.
    await expect(head(page, DOCS).locator('.mx-attention')).toHaveText('idle');
    await expect(head(page, API).locator('.mx-word')).toHaveText('done');
    await expect(head(page, DOCS).getByTestId('badge')).toHaveCount(1);

    // Waiting has the tile: the ink as its border, a glow around it, and
    // the ink inside its screen's edges.
    near(parse(await css(tile(page, DOCS), 'border-top-color')), ink, 'the waiting frame');
    expect(await css(tile(page, DOCS), 'box-shadow')).not.toBe('none');
    near(parse(await css(screen(page, DOCS), 'border-top-color')), ink, 'the waiting screen');
    const glow = await inside(screen(page, DOCS));
    near(glow.colour, ink, 'the ink inside the waiting screen');
    expect(glow.colour[3]).toBeCloseTo(0.38, 2);
    expect(glow.blur).toBe('60');
    // The focus has the bar and the bold name, and no frame of its own.
    near(parse(await css(tile(page, WEB), 'border-top-color')), dim, 'the focused frame');
    expect(await css(tile(page, WEB), 'box-shadow')).toBe('none');
    near(parse(await css(screen(page, WEB), 'border-top-color')), dim, 'the focused screen');
    expect(await css(head(page, WEB), 'box-shadow')).toContain('inset');
    expect(Number(await css(head(page, WEB).locator('.mx-title-name'), 'font-weight'))).toBe(700);

    // The ladder.
    expect(await css(screen(page, WEB), 'opacity'), 'the focus').toBe('1');
    expect(await css(head(page, WEB), 'opacity')).toBe('1');
    expect(await css(screen(page, DOCS), 'opacity'), 'waiting').toBe('1');
    expect(await css(screen(page, API), 'opacity'), 'a turn that ended').toBe('0.8');
    expect(await css(head(page, API), 'opacity')).toBe('1');
    expect(await css(screen(page, LOGS), 'opacity'), 'a shell').toBe('0.5');
    expect(await css(head(page, LOGS), 'opacity')).toBe('0.7');
    // All that do not wait take the weaker tints; the waiting one keeps its own.
    expect(await tint(head(page, DOCS))).toBeCloseTo(0.34, 2);
    for (const i of [API, WEB, LOGS]) expect(await tint(head(page, i))).toBeCloseTo(0.12, 2);
    // The strip: the waiting tab glows, the ended turn's has its check and no glow.
    const tab = (i: number) => page.locator(`[data-testid="tab"][data-address="${addr[i]}"]`);
    await expect(tab(API).getByTestId('turn')).toBeVisible();
    expect(await css(tab(API), 'box-shadow')).toBe('none');
    expect(await css(tab(DOCS), 'box-shadow')).not.toBe('none');
    await still(page);
    await shot(page, info, '149-waits-amber');
    for (const theme of ['green', 'paper']) {
      await page.keyboard.press('t');
      await expect(page.locator('html')).toHaveAttribute('data-theme', theme);
      await still(page);
      await shot(page, info, `149-waits-${theme}`);
    }
    // Paper has no glow: a line of the ink, twice as thick, and still.
    expect(await css(tile(page, DOCS), 'box-shadow')).toMatch(/0px 0px 0px 2px/);
    expect(await css(tile(page, DOCS), 'animation-name')).toBe('none');
    await page.keyboard.press('t');
    await expect(page.locator('html')).toHaveAttribute('data-theme', '');

    // With effects off the steps are the same and nothing pulses.
    expect(await css(tile(page, DOCS), 'animation-name')).toBe('mx-cell-glow');
    await page.evaluate(() => (document.documentElement.dataset.motion = 'off'));
    expect(await css(tile(page, DOCS), 'animation-name')).toBe('none');
    expect(await css(screen(page, LOGS), 'opacity')).toBe('0.5');
    await page.evaluate(() => (document.documentElement.dataset.motion = ''));

    // The focus on the waiting tile: it keeps its glow and takes the bar.
    await focus(page, DOCS);
    await expect(tile(page, DOCS)).toHaveAttribute('data-focused', '');
    near(parse(await css(tile(page, DOCS), 'border-top-color')), ink, 'waiting and focused');
    expect(await css(tile(page, DOCS), 'box-shadow')).not.toBe('none');
    expect(await css(head(page, DOCS), 'box-shadow')).toContain('inset');
    expect(await css(screen(page, WEB), 'opacity'), 'the working tile, the focus gone').toBe('0.5');
    await focus(page, WEB);
  });

  test('149 a key turns a waiting tile to done, an answer to working; two tiles that wait both glow; nothing is dimmed when nothing waits', async ({
    page,
    request,
  }, info) => {
    await page.setViewportSize({ width: 1400, height: 900 });
    await fourTiles(page, request);
    // Two wait: the ended turn asks again. Both glow, the name is whole
    // and the notice's text is what gives way.
    await notify(request, API, 'question', 'in the migration, or after the deploy has gone out?');
    await expect(tile(page, API)).toHaveAttribute('data-state', 'waiting', { timeout: 15_000 });
    for (const i of [API, DOCS]) {
      expect(await css(tile(page, i), 'box-shadow')).not.toBe('none');
      expect(await css(screen(page, i), 'opacity')).toBe('1');
    }
    await expect(cell(page, API).getByTestId('badge')).toHaveText('?');
    await still(page);
    await shot(page, info, '149-two-wait');

    // A key into a waiting tile is the notice looked at: no glow, the
    // check, on the tile and on its tab. The other still waits.
    await key(page, API);
    await expect(tile(page, API)).toHaveAttribute('data-state', 'done', { timeout: 15_000 });
    expect(await css(tile(page, API), 'box-shadow')).toBe('none');
    await expect(cell(page, API).getByTestId('turn')).toBeVisible();
    await expect(
      page.locator(`[data-testid="tab"][data-address="${addr[API]}"]`).getByTestId('turn'),
    ).toBeVisible();
    expect(await css(screen(page, API), 'opacity')).toBe('0.8');
    // The answer submitted: the harness works, the mark is gone.
    await notify(request, API, 'working');
    await expect(tile(page, API)).toHaveAttribute('data-state', 'working', { timeout: 15_000 });
    await expect(cell(page, API).getByTestId('turn')).toHaveCount(0);
    expect((await listing(page)).find((p) => p.address === addr[API])!.done_at).toBeUndefined();

    // Nothing waits: nothing is dimmed, the tints are back, and a turn
    // that ended still says so.
    await key(page, DOCS);
    await expect(tile(page, DOCS)).toHaveAttribute('data-state', 'done', { timeout: 15_000 });
    await expect(page.locator('.mx-tile[data-state="waiting"]')).toHaveCount(0);
    for (const i of [API, WEB, DOCS, LOGS]) {
      expect(await css(screen(page, i), 'opacity')).toBe('1');
      expect(await css(head(page, i), 'opacity')).toBe('1');
      expect(await css(tile(page, i), 'animation-name')).toBe('none');
    }
    expect(await tint(head(page, DOCS))).toBeCloseTo(0.34, 2);
    expect(await tint(head(page, LOGS))).toBeCloseTo(0.34, 2);
    await expect(cell(page, DOCS).getByTestId('turn')).toBeVisible();
    await still(page);
    await shot(page, info, '149-calm');
  });

  test('149 a narrow header keeps the status and the whole name and cuts the notice; one tile is never framed or dimmed', async ({
    page,
    request,
  }, info) => {
    await page.setViewportSize({ width: 760, height: 900 });
    await scene(page, request);
    await notify(request, API, 'question', 'in the migration, or after the deploy has gone out?');
    await page.goto(`/p/${addr.join(',')}`);
    await expect(page.getByTestId('tile')).toHaveCount(4);
    await settled(page);
    await expect(tile(page, API)).toHaveAttribute('data-state', 'waiting', { timeout: 30_000 });
    const width = (await head(page, API).boundingBox())!.width;
    expect(width, 'the header is a narrow one').toBeLessThan(400);
    await expect(cell(page, API).getByTestId('badge')).toBeVisible();
    const name = head(page, API).locator('.mx-title-name');
    await expect(name).toHaveText('api');
    expect(await name.evaluate((e) => e.scrollWidth <= e.clientWidth), 'the name is whole').toBe(
      true,
    );
    const notice = head(page, API).locator('.mx-attention');
    expect(
      await notice.evaluate((e) => e.scrollWidth > e.clientWidth),
      'the notice gives way',
    ).toBe(true);
    await still(page);
    await shot(page, info, '149-narrow');

    // One tile: the header glows as before, nothing frames it.
    await page.setViewportSize({ width: 1400, height: 900 });
    await page.goto(`/p/${addr[API]}`);
    await expect(page.getByTestId('tile')).toHaveCount(1);
    await settled(page);
    await expect(tile(page, API)).toHaveAttribute('data-state', 'waiting', { timeout: 30_000 });
    expect(await css(tile(page, API), 'box-shadow')).toBe('none');
    expect(await css(tile(page, API), 'animation-name')).toBe('none');
    expect(await css(head(page, API), 'box-shadow')).not.toBe('none');
    expect(await css(screen(page, API), 'opacity')).toBe('1');
  });
});
