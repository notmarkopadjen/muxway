import { useSyncExternalStore } from 'react';
import { KEYS, type Key } from '../api/types';
import {
  AGY_COMMANDS,
  CLAUDE_COMMANDS,
  CODEX_COMMANDS,
  SHELL_COMMANDS,
  type Command,
  type Row,
} from './commands';

// Which buttons of the footer were pressed, and when each was pressed
// last, kept by the browser: after a week the footer shows only those.
// A name is one of the client's own (a key of KEYS, a command of the
// fixed list of its program), never a line somebody typed; what is read
// back from storage only ever filters those lists.

export const WEEK = 7 * 24 * 60 * 60 * 1000;
export const USED_MAX = 16 * 1024;
const KEY = 'mx-used';

export type Kind = Row['kind'];
const FIXED: Record<Kind, Command[]> = {
  claude: CLAUDE_COMMANDS,
  codex: CODEX_COMMANDS,
  antigravity: AGY_COMMANDS,
  shell: SHELL_COMMANDS,
};
const KINDS = Object.keys(FIXED) as Kind[];
const KEY_NAMES: readonly string[] = KEYS;
// The keys the narrowed row always has.
const PINNED: readonly Key[] = ['Escape', 'Enter'];

export interface Used {
  // When this browser first ran a client that narrows.
  since: number;
  keys: Record<string, number>;
  commands: Record<Kind, Record<string, number>>;
}

export function fresh(now: number): Used {
  return { since: now, keys: {}, commands: { claude: {}, codex: {}, antigravity: {}, shell: {} } };
}

function own(o: object, name: string): unknown {
  return Object.prototype.hasOwnProperty.call(o, name)
    ? (o as Record<string, unknown>)[name]
    : undefined;
}

// The presses of the names given that are inside the window: a time that
// is no finite number is dropped, one in the future (a clock set back)
// is now.
function presses(from: unknown, names: readonly string[], now: number): Record<string, number> {
  const out: Record<string, number> = {};
  if (typeof from !== 'object' || from === null) return out;
  for (const name of names) {
    const t = own(from, name);
    if (typeof t !== 'number' || !Number.isFinite(t)) continue;
    if (now - t < WEEK) out[name] = Math.min(t, now);
  }
  return out;
}

// What storage holds, or null for anything that is not it. Names not in
// the client's lists and presses older than a week are left behind.
export function parseUsed(raw: string | null, now: number): Used | null {
  if (!raw || raw.length > USED_MAX) return null;
  let v: unknown;
  try {
    v = JSON.parse(raw);
  } catch {
    return null;
  }
  if (typeof v !== 'object' || v === null || Array.isArray(v)) return null;
  const since = own(v, 'since');
  if (typeof since !== 'number' || !Number.isFinite(since) || since < 0) return null;
  const used = fresh(Math.min(since, now));
  used.keys = presses(own(v, 'keys'), KEY_NAMES, now);
  const commands = own(v, 'commands');
  if (typeof commands === 'object' && commands !== null)
    for (const kind of KINDS)
      used.commands[kind] = presses(
        own(commands, kind),
        FIXED[kind].map((c) => c.text),
        now,
      );
  return used;
}

// The record with one more press, or the same record for a name that is
// no button of the footer: a sent line of the shell row, say.
export function press(used: Used, where: 'keys' | Kind, name: string, now: number): Used {
  if (where === 'keys') {
    if (!KEY_NAMES.includes(name)) return used;
    return { ...used, keys: { ...used.keys, [name]: now } };
  }
  if (!FIXED[where].some((c) => c.text === name)) return used;
  return {
    ...used,
    commands: { ...used.commands, [where]: { ...used.commands[where], [name]: now } },
  };
}

export interface Narrowed {
  commands: Command[];
  keys: Key[];
}

// What the footer shows instead of its two rows, or null for the two
// rows: the setting is off, the first week is not over, or nothing of
// this row was pressed in the week before `now`. `now` is when the view
// read the week, so a press made since then joins a narrowed row, and
// never narrows a full one under the pointer.
export function narrowed(used: Used, row: Row | null, now: number, on: boolean): Narrowed | null {
  if (!on || now - used.since < WEEK) return null;
  const within = (t: number | undefined) => t !== undefined && now - t < WEEK;
  const before = (t: number | undefined) => within(t) && t! <= now;
  const mine = row ? used.commands[row.kind] : {};
  const had =
    KEYS.some((k) => before(used.keys[k])) ||
    (row !== null && FIXED[row.kind].some((c) => before(mine[c.text])));
  if (!had) return null;
  return {
    commands: row ? FIXED[row.kind].filter((c) => within(mine[c.text])) : [],
    keys: KEYS.filter((k) => PINNED.includes(k) || within(used.keys[k])),
  };
}

function save(u: Used) {
  try {
    localStorage.setItem(KEY, JSON.stringify(u));
  } catch {
    // a browser without storage keeps the record for the page's life
  }
}

// A browser that has no record starts its week now.
function load(): Used {
  const now = Date.now();
  let raw: string | null = null;
  try {
    raw = localStorage.getItem(KEY);
  } catch {
    // no storage
  }
  const had = parseUsed(raw, now);
  if (had) return had;
  const u = fresh(now);
  save(u);
  return u;
}

let used: Used = load();
const listeners = new Set<() => void>();

// A click on a button of the footer.
export function pressed(where: 'keys' | Kind, name: string) {
  const next = press(used, where, name, Date.now());
  if (next === used) return;
  used = next;
  save(used);
  listeners.forEach((l) => l());
}

export function useUsed(): Used {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => used,
  );
}
