import type { Host, Pane } from '../api/types';
import { normalise } from './colour';

// Where a new pane starts. `+ pane` has always opened the new pane where
// the pane it splits stands, which is right for a second pane of the same
// work and wrong for the next piece of work. So it offers the directories
// the host is already working in: read from the listing the client holds,
// nothing asked and nothing stored.
//
// The listing names a pane's directory to its writers alone, and only
// under the host's preview roots, so what is offered is what the owner
// already lets this client see. The directories are the host's, not the
// window's: a pane may start in any of them. The first row is always
// *here*, where the pane being split stands — the path when the client
// knows it, the pane's own unnamed directory when it does not — so the
// question never takes the old behaviour away. A host whose agent does
// not take a directory with a split (no `cwd` flag), and a host with
// nothing but *here* to offer, have no choice to make: the row splits
// as it always did.

// MAX is how many directories are offered: the owner asked for five.
export const MAX_WHERE = 5;

export interface Where {
  // The directory, or empty for *here* on a pane whose own directory the
  // client was not told: a pick of that one splits without naming one,
  // so the default is never taken away by the question.
  dir: string;
  // here: where the pane being split stands, which is what a split
  // without a directory does.
  here: boolean;
}

export function recentDirs(input: {
  panes: Pane[];
  source: Pane | undefined;
  max?: number;
}): Where[] {
  const { panes, source, max = MAX_WHERE } = input;
  if (!source) return [];
  const mine = panes.filter(
    (p) =>
      p.host === source.host &&
      (p.hub ?? '') === (source.hub ?? '') &&
      p.mode === 'write' &&
      !!p.cwd,
  );
  // The source's own directory first, then the rest by the activity of
  // the window each pane is in, the newest first; a tie keeps the order
  // the listing gave, so the list does not shuffle under the pointer.
  const here = source.cwd ? normalise(source.cwd) : '';
  const rest = mine
    .map((p, i) => ({ dir: normalise(p.cwd ?? ''), activity: p.activity, i }))
    .sort((a, b) => b.activity - a.activity || a.i - b.i);
  // Nothing to offer at all: no question, and the row splits as it did.
  if (!here && !rest.length) return [];
  const out: Where[] = [{ dir: here, here: true }];
  const seen = new Set(out.map((w) => w.dir));
  for (const { dir } of rest) {
    if (seen.has(dir)) continue;
    seen.add(dir);
    out.push({ dir, here: false });
    if (out.length >= max) break;
  }
  return out;
}

// asks says whether `+ pane` on this source has a question to ask: the
// host's agent takes a directory and there is more than one to pick
// from. With one, or none, the row makes the pane straight away.
export function asks(dirs: Where[], host: Host | undefined): boolean {
  return !!host?.cwd && dirs.length > 1;
}
