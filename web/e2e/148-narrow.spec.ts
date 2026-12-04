import { expect, test, type Page } from '@playwright/test';
import { control, openPane, RO_TOKEN, SHELL0, shot, signIn } from './fixtures';

// The footer narrows: after a week the key row and the command row are
// one row of the buttons pressed in the last seven days, with … for the
// rest. What was pressed is kept in the browser as `mx-used`.

const DAY = 24 * 60 * 60 * 1000;
const KEYS = 42;

// Puts a record in storage and loads the client again, which reads it
// once, when it starts.
async function seed(page: Page, value: unknown) {
  await page.evaluate(
    (v) => localStorage.setItem('mx-used', v),
    typeof value === 'string' ? value : JSON.stringify(value),
  );
  await page.reload();
  await expect(page.getByTestId('panes')).toBeVisible({ timeout: 10_000 });
}
const stored = (page: Page) => page.evaluate(() => localStorage.getItem('mx-used') ?? '');
const texts = async (page: Page) =>
  (await page.getByTestId('footrow').getByRole('button').allTextContents()).map((t) => t.trim());
// The requests that change something, as the page makes them.
function writes(page: Page): string[] {
  const seen: string[] = [];
  page.on('request', (r) => {
    if (r.method() !== 'GET')
      seen.push(`${r.method()} ${new URL(r.url()).pathname} ${r.postData() ?? ''}`);
  });
  return seen;
}

// Each test starts from an empty line in the shell and gives the pane's
// title back, whatever the test before it left: a command sent as the
// page closed can leave its text on the line without its Enter, and the
// next command would be appended to it (#418).
test.beforeEach(async ({ request }) => {
  await control(request, '/key', { target: 'work:0.0', key: 'C-u' });
});
test.afterEach(async ({ request }) => {
  await control(request, '/rename', { what: 'title', target: 'work:0.0', name: 'test-pane' });
});

test('148 security: the record holds the names of buttons and never a line that was typed', async ({
  page,
  request,
}) => {
  await signIn(page);
  await openPane(page, SHELL0);
  const seen = writes(page);
  await page.getByTestId('input').fill('echo narrow-typed');
  await page.getByTestId('input').press('Enter');
  const capture = () => control(request, '/capture', { target: 'work:0.0' });
  await expect.poll(capture, { timeout: 5000 }).toContain('narrow-typed');
  const bar = page.getByTestId('cmdbar');
  // A sent line's button is pressed, a key, and a command of the row.
  await bar.getByRole('button', { name: 'echo narrow-typed', exact: true }).click();
  await page.getByTestId('keybar').getByRole('button', { name: 'C-l', exact: true }).click();
  await bar.getByRole('button', { name: 'pwd', exact: true }).click();
  await expect.poll(() => stored(page)).toContain('pwd');
  const raw = await stored(page);
  expect(raw).not.toContain('narrow-typed');
  expect(raw).not.toContain('echo');
  const used = JSON.parse(raw) as {
    since: number;
    keys: Record<string, number>;
    commands: Record<string, Record<string, number>>;
  };
  expect(Object.keys(used).sort()).toEqual(['commands', 'keys', 'since']);
  expect(Object.keys(used.keys)).toEqual(['C-l']);
  expect(used.commands).toEqual({
    claude: {},
    codex: {},
    antigravity: {},
    shell: { pwd: used.commands.shell.pwd },
  });
  for (const t of [used.since, used.keys['C-l'], used.commands.shell.pwd])
    expect(Math.abs(Date.now() - t)).toBeLessThan(60_000);
  // Nothing of it left the browser.
  for (const w of seen) {
    expect(w).not.toContain('since');
    expect(w).not.toContain('mx-used');
  }
  await page.evaluate(() => localStorage.removeItem('mx-recent'));
});

test('148 security: a record somebody wrote into storage can only hide buttons, never make one', async ({
  page,
}) => {
  const errors: string[] = [];
  page.on('pageerror', (e) => errors.push(String(e)));
  await signIn(page);
  await openPane(page, SHELL0);
  const all = await page.getByTestId('keybar').getByRole('button').allTextContents();
  expect(all).toHaveLength(KEYS);
  const commands = (await page.getByTestId('cmd').allTextContents()).map((t) => t.trim());
  await page.goBack();
  const now = Date.now();
  // What is not a record at all: both rows in full, and a week that starts now.
  for (const junk of [
    '{"since":',
    '[1,2,3]',
    '"<img src=x onerror=alert(1)>"',
    'x'.repeat(20_000),
  ]) {
    await seed(page, junk);
    await openPane(page, SHELL0);
    await expect(page.getByTestId('keybar').getByRole('button')).toHaveCount(KEYS);
    await expect(page.getByTestId('footrow')).toHaveCount(0);
    await expect(page.getByTestId('footmore')).toHaveCount(0);
    expect(JSON.parse(await stored(page)).since).toBeGreaterThanOrEqual(now);
    await page.goBack();
  }
  // A record with names that are no button: markup, a command line, the
  // command of another program, the names every object has.
  await seed(
    page,
    `{"since":${now - 8 * DAY},"keys":{"<img src=x onerror=alert(1)>":${now},"Hyper":${now},` +
      `"Tab":${now - DAY},"__proto__":{"F5":${now}},"constructor":${now}},` +
      `"commands":{"shell":{"rm -rf ~":${now},"/clear":${now},"echo typed":${now}},` +
      `"claude":{"/clear":${now}},"__proto__":{"shell":{"exit":${now}}}}}`,
  );
  await openPane(page, SHELL0);
  await expect(page.getByTestId('footrow')).toBeVisible();
  expect(await texts(page)).toEqual(['Enter', 'Tab', 'Escape']);
  await expect(page.getByTestId('cmd')).toHaveCount(0);
  await expect(page.locator('.mx-below img')).toHaveCount(0);
  // … shows what the client has, and nothing else.
  await page.getByTestId('footmore').click();
  expect(await page.getByTestId('keybar').getByRole('button').allTextContents()).toEqual(all);
  expect((await page.getByTestId('cmd').allTextContents()).map((t) => t.trim())).toEqual(commands);
  expect(errors).toEqual([]);
});

test('148 security: a read-only grant sees the narrowed row, cannot use it and leaves no press', async ({
  page,
}) => {
  await signIn(page, RO_TOKEN);
  const now = Date.now();
  await seed(page, {
    since: now - 8 * DAY,
    keys: { Tab: now - DAY },
    commands: { shell: { 'git status': now - DAY } },
  });
  const before = await stored(page);
  const seen = writes(page);
  await openPane(page, SHELL0);
  const row = page.getByTestId('footrow');
  expect(await texts(page)).toEqual(['git status', 'Enter', 'Tab', 'Escape']);
  for (const b of await row.getByRole('button').all()) {
    await expect(b).toBeDisabled();
    await b.click({ force: true });
  }
  // … is no write: it opens and closes.
  const more = page.getByTestId('footmore');
  await expect(more).toBeEnabled();
  await more.click();
  await expect(page.getByTestId('keybar').getByRole('button')).toHaveCount(KEYS);
  for (const b of await page.getByTestId('keybar').getByRole('button').all())
    await expect(b).toBeDisabled();
  await page.getByTestId('keybar').getByRole('button', { name: 'F5', exact: true }).click({
    force: true,
  });
  await more.click();
  expect(await texts(page)).toEqual(['git status', 'Enter', 'Tab', 'Escape']);
  expect(await stored(page)).toBe(before);
  expect(seen.filter((w) => w.includes('/input'))).toEqual([]);
});

test('148 a fresh browser shows both rows in full and starts its week', async ({
  page,
  request,
}, info) => {
  await signIn(page);
  const started = JSON.parse(await stored(page)) as { since: number };
  expect(Math.abs(Date.now() - started.since)).toBeLessThan(60_000);
  await openPane(page, SHELL0);
  await control(request, '/rename', { what: 'title', target: 'work:0.0', name: '✳ building' });
  await expect(page.getByTestId('cmdbar')).toHaveAttribute('data-kind', 'claude', {
    timeout: 10_000,
  });
  await expect(page.getByTestId('keybar').getByRole('button')).toHaveCount(KEYS);
  await expect(page.getByTestId('footrow')).toHaveCount(0);
  await expect(page.getByTestId('footmore')).toHaveCount(0);
  await shot(page, info, '148-full');
  await page.getByTestId('keybar').getByRole('button', { name: 'C-l', exact: true }).click();
  await expect.poll(() => stored(page)).toContain('C-l');
  expect((JSON.parse(await stored(page)) as { since: number }).since).toBe(started.since);
  // A press does not narrow anything in the first week.
  await expect(page.getByTestId('footrow')).toHaveCount(0);
  await control(request, '/rename', { what: 'title', target: 'work:0.0', name: 'test-pane' });
});

test('148 after a week: one row of what was pressed, … for the rest, per program', async ({
  page,
  request,
}, info) => {
  await signIn(page);
  const now = Date.now();
  await seed(page, {
    since: now - 8 * DAY,
    keys: { Tab: now - DAY, 'C-c': now - DAY, F5: now - 9 * DAY },
    commands: {
      claude: { '/compact': now - DAY, '/clear': now - 2 * DAY, '/help': now - 9 * DAY },
    },
  });
  await openPane(page, SHELL0);
  const row = page.getByTestId('footrow');
  const more = page.getByTestId('footmore');
  // A shell: no command of Claude's counts for it, so the row is the keys.
  await expect(row).toBeVisible();
  expect(await texts(page)).toEqual(['Enter', 'Tab', 'Escape', 'C-c']);
  await expect(row.locator('.mx-cmdmark')).toHaveCount(0);
  await expect(row.locator('.mx-cmdsep')).toHaveCount(0);
  // Claude Code in the pane: its commands first, a bar, the keys.
  await control(request, '/rename', { what: 'title', target: 'work:0.0', name: '✳ building' });
  await expect(row.locator('.mx-mark-claude').first()).toBeVisible({ timeout: 10_000 });
  expect(await texts(page)).toEqual(['/clear', '/compact', 'Enter', 'Tab', 'Escape', 'C-c']);
  await expect(row.locator('.mx-cmdsep')).toHaveText('│');
  // One row: nothing under it, nothing wrapped, … at its end.
  await expect(page.locator('.mx-below > .mx-cmdbar, .mx-below > .mx-keybar')).toHaveCount(0);
  expect(await row.evaluate((el) => getComputedStyle(el).flexWrap)).toBe('nowrap');
  const tops = await row
    .getByRole('button')
    .evaluateAll((els) => [
      ...new Set(els.map((el) => Math.round(el.getBoundingClientRect().top))),
    ]);
  expect(tops).toHaveLength(1);
  await expect(more).toHaveAttribute('aria-pressed', 'false');
  await shot(page, info, '148-narrowed');
  // … brings back both rows; a button pressed there is in the row afterwards.
  await more.click();
  await expect(row).toHaveCount(0);
  await expect(more).toHaveAttribute('aria-pressed', 'true');
  await expect(page.getByTestId('keybar').getByRole('button')).toHaveCount(KEYS);
  const bar = page.getByTestId('cmdbar');
  await expect(bar).toHaveAttribute('data-kind', 'claude');
  await expect(bar.getByTestId('cmd').first()).toHaveText('/clear');
  await shot(page, info, '148-show-all');
  await bar.getByRole('button', { name: '/usage', exact: true }).click();
  const capture = () => control(request, '/capture', { target: 'work:0.0' });
  await expect.poll(capture, { timeout: 5000 }).toContain('$ /usage');
  await page.getByTestId('keybar').getByRole('button', { name: 'F5', exact: true }).click();
  // It stays open until it is closed.
  await expect(more).toHaveAttribute('aria-pressed', 'true');
  await more.click();
  await expect(row).toBeVisible();
  expect(await texts(page)).toEqual([
    '/clear',
    '/compact',
    '/usage',
    'Enter',
    'Tab',
    'Escape',
    'C-c',
    'F5',
  ]);
  // A command that fills the line counts as well.
  await more.click();
  await bar.getByRole('button', { name: '/rename', exact: true }).click();
  await expect(page.getByTestId('input')).toHaveValue('/rename ');
  await page.getByTestId('input').fill('');
  await more.click();
  expect(await texts(page)).toContain('/rename');
  // Back to a shell: its own commands only, and a sent line only under ….
  await control(request, '/rename', { what: 'title', target: 'work:0.0', name: 'test-pane' });
  await expect(row.locator('.mx-mark-claude')).toHaveCount(0, { timeout: 10_000 });
  expect(await texts(page)).toEqual(['Enter', 'Tab', 'Escape', 'C-c', 'F5']);
  await page.getByTestId('input').fill('echo narrow-line');
  await page.getByTestId('input').press('Enter');
  await expect.poll(capture, { timeout: 5000 }).toContain('narrow-line');
  await page.keyboard.press('Escape');
  expect(await texts(page)).toEqual(['Enter', 'Tab', 'Escape', 'C-c', 'F5']);
  await more.click();
  await expect(bar.getByRole('button', { name: 'echo narrow-line', exact: true })).toBeVisible();
  await bar.getByRole('button', { name: 'echo narrow-line', exact: true }).click();
  await bar.getByRole('button', { name: 'pwd', exact: true }).click();
  await more.click();
  expect(await texts(page)).toEqual(['pwd', 'Enter', 'Tab', 'Escape', 'C-c', 'F5']);
  await expect(row.locator('.mx-cmdmark')).toHaveText('$');
  await shot(page, info, '148-narrowed-shell');
  // A program the client has no commands for: the keys alone.
  await control(request, '/send', { target: 'work:0.0', text: 'cat' });
  await expect(row.locator('.mx-cmdmark')).toHaveCount(0, { timeout: 10_000 });
  expect(await texts(page)).toEqual(['Enter', 'Tab', 'Escape', 'C-c', 'F5']);
  await row.getByRole('button', { name: 'C-c', exact: true }).click();
  await expect(row.locator('.mx-cmdmark')).toHaveText('$', { timeout: 10_000 });
  // The row is the record's: a reload draws it again.
  await page.reload();
  await expect(row).toBeVisible();
  expect(await texts(page)).toEqual(['pwd', 'Enter', 'Tab', 'Escape', 'C-c', 'F5']);
  await expect(more).toHaveAttribute('aria-pressed', 'false');
  // A phone: still one row, scrolling sideways, Esc and Enter in it.
  await page.setViewportSize({ width: 390, height: 800 });
  await expect(row).toBeVisible();
  expect(await row.evaluate((el) => getComputedStyle(el).overflowX)).toBe('auto');
  const phone = await row
    .getByRole('button')
    .evaluateAll((els) => [
      ...new Set(els.map((el) => Math.round(el.getBoundingClientRect().top))),
    ]);
  expect(phone).toHaveLength(1);
  await expect(more).toBeInViewport();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await shot(page, info, '148-narrowed-phone');
  await page.evaluate(() => localStorage.removeItem('mx-recent'));
});

test('148 a week with nothing pressed shows everything, and so does the setting off', async ({
  page,
}) => {
  await signIn(page);
  const now = Date.now();
  await seed(page, { since: now - 8 * DAY, keys: { F5: now - 9 * DAY }, commands: {} });
  await openPane(page, SHELL0);
  await expect(page.getByTestId('keybar').getByRole('button')).toHaveCount(KEYS);
  await expect(page.getByTestId('cmdbar')).toHaveAttribute('data-kind', 'shell');
  await expect(page.getByTestId('footrow')).toHaveCount(0);
  await expect(page.getByTestId('footmore')).toHaveCount(0);
  // The first press of the week narrows the row when the view opens next.
  await page.getByTestId('keybar').getByRole('button', { name: 'C-l', exact: true }).click();
  await expect.poll(() => stored(page)).toContain('C-l');
  const row = page.getByTestId('footrow');
  await expect(row).toHaveCount(0);
  await expect(page.getByTestId('keybar').getByRole('button')).toHaveCount(KEYS);
  await page.reload();
  await expect(row).toBeVisible();
  expect(await texts(page)).toEqual(['Enter', 'Escape', 'C-l']);
  // narrow: off in the help draws both rows again, and no ….
  await page.keyboard.press('?');
  const narrow = page.getByTestId('narrow');
  await expect(narrow).toHaveText('narrow: on');
  await narrow.click();
  await expect(narrow).toHaveText('narrow: off');
  await page.keyboard.press('Escape');
  await expect(row).toHaveCount(0);
  await expect(page.getByTestId('footmore')).toHaveCount(0);
  await expect(page.getByTestId('keybar').getByRole('button')).toHaveCount(KEYS);
  await expect(page.getByTestId('cmdbar')).toHaveAttribute('data-kind', 'shell');
  // The setting is the browser's: it survives a reload, and presses are still counted.
  await page.reload();
  await expect(page.getByTestId('keybar').getByRole('button')).toHaveCount(KEYS);
  await expect(row).toHaveCount(0);
  await page.getByTestId('cmdbar').getByRole('button', { name: 'pwd', exact: true }).click();
  await expect.poll(() => stored(page)).toContain('pwd');
  await page.keyboard.press('?');
  await narrow.click();
  await expect(narrow).toHaveText('narrow: on');
  await page.keyboard.press('Escape');
  await expect(row).toBeVisible();
  expect(await texts(page)).toEqual(['pwd', 'Enter', 'Escape', 'C-l']);
});
