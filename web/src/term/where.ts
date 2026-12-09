import type { Host, Pane } from '../api/types';
import { normalise } from './colour';

// Where a new pane starts. `+ pane` puts an empty tile into the view and
// the tile asks: *here*, where the pane being split stands; the
// directories the host is working in, read from the listing the client
// holds; the directories this browser started a pane in lately (see
// picks.ts); and, last and apart, home.
//
// The listing names a pane's directory to its writers alone, wherever
// it lies; a split may name one only under the host's preview roots,
// which the client is not told. A directory outside them is offered
// until the host refuses it once, and then no more (picks.ts). *Here*
// names no directory at all, so it is never refused for where it is.
// The directories are the host's, not the window's: a pane may start in
// any of them. The first row is always
// *here* — the path when the client knows it, the pane's own unnamed
// directory when it does not — so the question never takes the old
// answer away. Home is a word: the host's agent finds the directory and
// the client is never told where it is.

// The pane a split starts from: the window's active pane when you may
// type there, else the first you may.
export function splitSource(panes: Pane[]): Pane | undefined {
  const writable = panes.filter((p) => p.mode === 'write');
  return writable.find((p) => p.pane_active) ?? writable[0];
}

// Beside on a wide pane, below on a tall one, as the host shows it: a cell
// is about twice as tall as it is wide.
export function splitDirection(p: Pane): 'h' | 'v' {
  return p.width > 2 * p.height ? 'h' : 'v';
}

// MAX is how many directories are offered, *here* among them: the first
// nine are picked with 1–9, the rest with the arrows or a click, and 0
// is home.
export const MAX_WHERE = 14;

export interface Where {
  // The directory, or empty for *here* on a pane whose own directory the
  // client was not told, and for home: a pick of the first splits
  // without naming one, a pick of the second names the word.
  dir: string;
  // here: where the pane being split stands, which is what a split
  // without a directory does.
  here: boolean;
  // home: the home directory of the host's user, wherever that is.
  home?: boolean;
}

export function whereTo(input: {
  panes: Pane[];
  source: Pane | undefined;
  host: Host | undefined;
  picks?: string[];
  // refused: the directories the host refused this page, left out.
  refused?: string[];
  max?: number;
}): Where[] {
  const { panes, source, host, picks = [], refused = [], max = MAX_WHERE } = input;
  if (!source) return [];
  const here = source.cwd ? normalise(source.cwd) : '';
  const out: Where[] = [{ dir: here, here: true }];
  // A directory can be named to a host whose agent takes one, and to no
  // other: there the offer is *here* and, where it is taken, home.
  if (host?.cwd) {
    const mine = panes.filter(
      (p) =>
        p.host === source.host &&
        (p.hub ?? '') === (source.hub ?? '') &&
        p.mode === 'write' &&
        !!p.cwd,
    );
    // By the activity of the window each pane is in, the newest first; a
    // tie keeps the order the listing gave, so the list does not shuffle
    // under the pointer. Then what this browser picked before, as kept.
    const listed = mine
      .map((p, i) => ({ dir: normalise(p.cwd ?? ''), activity: p.activity, i }))
      .sort((a, b) => b.activity - a.activity || a.i - b.i)
      .map((x) => x.dir);
    const seen = new Set([...out.map((w) => w.dir), ...refused.map(normalise)]);
    for (const dir of [...listed, ...picks.map(normalise)]) {
      if (out.length >= max) break;
      if (!dir || seen.has(dir)) continue;
      seen.add(dir);
      out.push({ dir, here: false });
    }
  }
  if (host?.home) out.push({ dir: '', here: false, home: true });
  return out;
}

// asks says whether `+ pane` on this host has a question to ask: its
// agent takes home or names what a pane may begin with, or it takes a
// directory and there is more than one to pick from. Otherwise the pane is made straight away, where the
// source stands, as it always was.
export function asks(entries: Where[], host: Host | undefined): boolean {
  return !!host?.home || !!host?.start || (!!host?.cwd && entries.length > 1);
}
