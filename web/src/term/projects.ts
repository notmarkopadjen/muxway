import type { Pane } from '../api/types';
import { normalise } from './colour';

// A project is a directory: the panes of a host that run in the same
// `cwd`, in the order the listing gives. The grouping never crosses a
// host (decided by the owner on 2026-12-01: two machines'
// `/home/alice/src/app` are not the same work), which is why this takes
// one host's panes and nothing more. Panes with no directory — one you
// may not type in, or a host with no preview roots — go in one last
// group that has no heading and keeps the ink it has.

export interface Project {
  // The directory, normalised; undefined for the last group.
  dir?: string;
  panes: Pane[];
}

export function projectsOf(panes: Pane[]): Project[] {
  const out: Project[] = [];
  const byDir = new Map<string, Project>();
  const loose: Project = { panes: [] };
  for (const p of panes) {
    if (!p.cwd) {
      loose.panes.push(p);
      continue;
    }
    const dir = normalise(p.cwd);
    let g = byDir.get(dir);
    if (!g) {
      g = { dir, panes: [] };
      byDir.set(dir, g);
      out.push(g);
    }
    g.panes.push(p);
  }
  if (loose.panes.length) out.push(loose);
  return out;
}

// The host user's home, as far as a path says: the hub tells a client no
// home directory, so this is what a path of the usual shape carries. It
// is drawing only — the colour is of the whole path, never of this.
const HOME = /^(\/home\/[^/]+|\/Users\/[^/]+|\/root)(\/|$)/;

export function homeOf(path: string): string | undefined {
  const m = HOME.exec(path);
  return m ? m[1] : undefined;
}

// How a directory reads as a heading: `~` for the home directory, the
// last segments when it is long. The whole path goes in the title.
export function shortPath(path: string, segments = 3): string {
  let p = normalise(path);
  const home = homeOf(p);
  if (home) p = '~' + p.slice(home.length);
  const parts = p.split('/');
  if (parts.length <= segments + 1) return p;
  return (p.startsWith('~') ? '~/…/' : '…/') + parts.slice(-segments).join('/');
}
