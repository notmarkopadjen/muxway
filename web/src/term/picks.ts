// The directories this browser started a pane in, per host, newest
// first: the listing names only the directories of panes that still
// exist, so a directory whose pane was closed would otherwise be gone
// from the question. Kept in the browser and nowhere else; written only
// after the host made the pane; read back through the shape the hub
// asks of a `dir`, so what storage holds only ever filters to paths
// that could be sent; forgotten on sign-out, and one by one when the
// host refuses it.

const KEY = 'mx-where';
export const PICKS_MAX = 14;
// Hosts remembered: the least recently picked on goes first.
const HOSTS_MAX = 32;
const PATH_MAX = 1024;

// validDir mirrors the hub's check of a split's `dir`: absolute, at
// most 1024 bytes, no control character, no empty, `.` or `..` segment,
// no trailing slash.
export function validDir(dir: unknown): dir is string {
  if (typeof dir !== 'string' || !dir.startsWith('/')) return false;
  if (new TextEncoder().encode(dir).length > PATH_MAX) return false;
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(dir)) return false;
  if (dir === '/') return true;
  return dir
    .slice(1)
    .split('/')
    .every((s) => s !== '' && s !== '.' && s !== '..');
}

type Stored = Record<string, string[]>;

function read(): Stored {
  const out: Stored = {};
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(KEY) ?? '{}');
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return out;
    for (const [host, dirs] of Object.entries(raw as Record<string, unknown>).slice(0, HOSTS_MAX)) {
      if (!Array.isArray(dirs)) continue;
      const kept = [...new Set(dirs.filter(validDir))].slice(0, PICKS_MAX);
      if (kept.length) out[host] = kept;
    }
  } catch {
    /* storage off, or not ours */
  }
  return out;
}

function write(s: Stored) {
  try {
    if (Object.keys(s).length) localStorage.setItem(KEY, JSON.stringify(s));
    else localStorage.removeItem(KEY);
  } catch {
    /* storage off */
  }
}

const keyOf = (hub: string | undefined, host: string) => (hub ? `${hub}~${host}` : host);

export function picksFor(hub: string | undefined, host: string): string[] {
  return read()[keyOf(hub, host)] ?? [];
}

export function notePick(hub: string | undefined, host: string, dir: string) {
  if (!validDir(dir)) return;
  const s = read();
  const key = keyOf(hub, host);
  const dirs = [dir, ...(s[key] ?? []).filter((d) => d !== dir)].slice(0, PICKS_MAX);
  // The host picked on last goes to the end, so the cap drops the oldest.
  delete s[key];
  const hosts = Object.keys(s);
  for (const h of hosts.slice(0, Math.max(0, hosts.length - (HOSTS_MAX - 1)))) delete s[h];
  s[key] = dirs;
  write(s);
}

// The directories a host refused this page: the listing names a
// writer's directory wherever it lies, while a split may name one only
// under the host's preview roots (#481). One refusal is enough; they
// are kept in memory only, so a host whose owner adds a root takes
// them again after a reload.
const refused = new Map<string, Set<string>>();

export function refusedFor(hub: string | undefined, host: string): string[] {
  return [...(refused.get(keyOf(hub, host)) ?? [])];
}

export function forgetPick(hub: string | undefined, host: string, dir: string) {
  const k = keyOf(hub, host);
  refused.set(k, (refused.get(k) ?? new Set()).add(dir));
  const s = read();
  const key = keyOf(hub, host);
  if (!s[key]) return;
  s[key] = s[key].filter((d) => d !== dir);
  if (!s[key].length) delete s[key];
  write(s);
}

export function forgetPicks() {
  refused.clear();
  try {
    localStorage.removeItem(KEY);
  } catch {
    /* storage off */
  }
}
