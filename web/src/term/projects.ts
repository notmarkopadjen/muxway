import type { Pane } from '../api/types';
import { normalise } from './colour';

// A pane's directory on its row of the list: how the path is shortened,
// and how wide the column is that holds it. The list is not grouped by
// directory (decided by the owner on 2026-12-22): every row says its own.

// The widest a directory column gets, in characters; a longer path is
// cut with an ellipsis and read whole under the pointer.
const WIDEST = 36;
const WIDEST_SHORT = 14;

// The width of a host's directory column: its longest path as a row
// draws it, and as a narrow screen draws it (the last segment). Nothing
// where no pane has a directory, so a reader's list has no empty column.
export function pathColumn(panes: Pane[]): { long: number; short: number } {
  let long = 0;
  let short = 0;
  for (const p of panes) {
    if (!p.cwd) continue;
    long = Math.max(long, [...shortPath(p.cwd)].length);
    short = Math.max(short, [...shortPath(p.cwd, 1)].length);
  }
  return { long: Math.min(long, WIDEST), short: Math.min(short, WIDEST_SHORT) };
}

// The host user's home, as far as a path says: the hub tells a client no
// home directory, so this is what a path of the usual shape carries. It
// is drawing only — the colour is of the whole path, never of this.
const HOME = /^(\/home\/[^/]+|\/Users\/[^/]+|\/root)(\/|$)/;

export function homeOf(path: string): string | undefined {
  const m = HOME.exec(path);
  return m ? m[1] : undefined;
}

// How a directory reads on a row: `~` for the home directory, the
// last segments when it is long. The whole path goes in the title.
export function shortPath(path: string, segments = 3): string {
  let p = normalise(path);
  const home = homeOf(p);
  if (home) p = '~' + p.slice(home.length);
  const parts = p.split('/');
  if (parts.length <= segments + 1) return p;
  return (p.startsWith('~') ? '~/…/' : '…/') + parts.slice(-segments).join('/');
}
