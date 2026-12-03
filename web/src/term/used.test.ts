import { describe, expect, it } from 'vitest';
import { CLAUDE_COMMANDS, SHELL_COMMANDS, type Row } from './commands';
import { fresh, narrowed, parseUsed, press, USED_MAX, WEEK, type Used } from './used';

const NOW = 1_800_000_000_000;
const DAY = WEEK / 7;
const MINUTE = 60_000;
const CLAUDE: Row = { kind: 'claude', commands: CLAUDE_COMMANDS };
const SHELL: Row = { kind: 'shell', commands: SHELL_COMMANDS };

function used(
  since: number,
  keys: Record<string, number> = {},
  more: Partial<Used['commands']> = {},
) {
  const u = fresh(since);
  u.keys = keys;
  Object.assign(u.commands, more);
  return u;
}
const texts = (n: ReturnType<typeof narrowed>) => n?.commands.map((c) => c.text);

describe('narrowed', () => {
  const old = NOW - 8 * DAY;
  it('shows everything in the first week and narrows from the minute it is over', () => {
    const u = used(NOW - WEEK + MINUTE, { Tab: NOW - DAY });
    expect(narrowed(u, CLAUDE, NOW, true)).toBeNull();
    expect(narrowed({ ...u, since: NOW - WEEK }, CLAUDE, NOW, true)).not.toBeNull();
  });
  it('shows everything with the setting off', () => {
    expect(narrowed(used(old, { Tab: NOW - DAY }), CLAUDE, NOW, false)).toBeNull();
  });
  it('shows everything when nothing was pressed in the week', () => {
    expect(narrowed(used(old), CLAUDE, NOW, true)).toBeNull();
    expect(narrowed(used(old, { F5: NOW - WEEK - MINUTE }), CLAUDE, NOW, true)).toBeNull();
    expect(narrowed(used(old), null, NOW, true)).toBeNull();
  });
  it('gives the commands in their list order, then the keys in theirs, Escape and Enter always', () => {
    const u = used(
      old,
      { 'C-c': NOW - DAY, Tab: NOW - DAY, F5: NOW - 9 * DAY },
      { claude: { '/compact': NOW - DAY, '/clear': NOW - 2 * DAY, '/help': NOW - 8 * DAY } },
    );
    const n = narrowed(u, CLAUDE, NOW, true);
    expect(texts(n)).toEqual(['/clear', '/compact']);
    expect(n?.keys).toEqual(['Enter', 'Tab', 'Escape', 'C-c']);
  });
  it('counts a command for its own program only', () => {
    const u = used(old, {}, { claude: { '/clear': NOW - DAY } });
    expect(narrowed(u, SHELL, NOW, true)).toBeNull();
    expect(narrowed(u, null, NOW, true)).toBeNull();
    expect(texts(narrowed(u, CLAUDE, NOW, true))).toEqual(['/clear']);
    const keyed = { ...u, keys: { Up: NOW - DAY } };
    expect(narrowed(keyed, SHELL, NOW, true)).toEqual({
      commands: [],
      keys: ['Enter', 'Escape', 'Up'],
    });
    expect(narrowed(keyed, null, NOW, true)?.keys).toEqual(['Enter', 'Escape', 'Up']);
  });
  it('adds a press made after the week was read to a narrowed row, and never narrows a full one', () => {
    expect(narrowed(used(old, { F5: NOW + MINUTE }), null, NOW, true)).toBeNull();
    expect(
      narrowed(used(old, {}, { claude: { '/clear': NOW + MINUTE } }), CLAUDE, NOW, true),
    ).toBeNull();
    const u = used(old, { Tab: NOW - DAY, F5: NOW + MINUTE }, { claude: { '/clear': NOW + 1 } });
    const n = narrowed(u, CLAUDE, NOW, true);
    expect(n?.keys).toEqual(['Enter', 'Tab', 'Escape', 'F5']);
    expect(texts(n)).toEqual(['/clear']);
  });
});

describe('parseUsed', () => {
  const parse = (v: unknown) => parseUsed(JSON.stringify(v), NOW);
  it('takes only its own shape', () => {
    expect(parseUsed(null, NOW)).toBeNull();
    expect(parseUsed('', NOW)).toBeNull();
    expect(parseUsed('{"since":', NOW)).toBeNull();
    expect(parse(42)).toBeNull();
    expect(parse([])).toBeNull();
    expect(parse({})).toBeNull();
    expect(parse({ since: 'yesterday' })).toBeNull();
    expect(parse({ since: -1 })).toBeNull();
    expect(parseUsed('{"since":1e999}', NOW)).toBeNull();
    expect(parseUsed(`{"since":1,"pad":"${'x'.repeat(USED_MAX)}"}`, NOW)).toBeNull();
    expect(parse({ since: 5 })).toEqual(fresh(5));
    expect(parse({ since: 5, keys: 'Tab', commands: [1] })).toEqual(fresh(5));
  });
  it('keeps only the names of the client and only numbers', () => {
    const u = parse({
      since: NOW - 8 * DAY,
      keys: { Tab: NOW - DAY, Hyper: NOW, '<b>x</b>': NOW, Up: 'now', Down: null },
      commands: {
        claude: { '/clear': NOW - DAY, 'git status': NOW, 'rm -rf ~': NOW },
        shell: { 'git status': NOW - DAY, '/clear': NOW, 'echo typed': NOW },
        vim: { ':q': NOW },
      },
    });
    expect(u?.keys).toEqual({ Tab: NOW - DAY });
    expect(u?.commands).toEqual({
      claude: { '/clear': NOW - DAY },
      codex: {},
      antigravity: {},
      shell: { 'git status': NOW - DAY },
    });
  });
  it('is not fooled by the names every object has', () => {
    const raw = `{"since":1,"keys":{"__proto__":{"Tab":${NOW}},"constructor":${NOW}},"__proto__":{"since":2}}`;
    const u = parseUsed(raw, NOW);
    expect(u?.since).toBe(1);
    expect(u?.keys).toEqual({});
    expect(parseUsed(`{"__proto__":{"since":2}}`, NOW)).toBeNull();
    expect(({} as Record<string, unknown>).Tab).toBeUndefined();
  });
  it('drops a press older than a week and takes a time in the future as now', () => {
    const u = parse({
      since: NOW + DAY,
      keys: { Tab: NOW - WEEK - MINUTE, Up: NOW - WEEK + MINUTE, F5: NOW + DAY },
    });
    expect(u?.since).toBe(NOW);
    expect(u?.keys).toEqual({ Up: NOW - WEEK + MINUTE, F5: NOW });
  });
});

describe('press', () => {
  it('records a key and a command of the program, and nothing else', () => {
    const u = fresh(1);
    expect(press(u, 'keys', 'Tab', NOW).keys).toEqual({ Tab: NOW });
    expect(press(u, 'claude', '/clear', NOW).commands.claude).toEqual({ '/clear': NOW });
    expect(press(u, 'keys', 'echo typed', NOW)).toBe(u);
    expect(press(u, 'shell', 'echo typed', NOW)).toBe(u);
    expect(press(u, 'shell', '/clear', NOW)).toBe(u);
    expect(press(u, 'claude', '/rename ', NOW).commands.claude).toEqual({ '/rename ': NOW });
    expect(u).toEqual(fresh(1));
  });
});
