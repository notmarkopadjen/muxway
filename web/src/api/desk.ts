import { useQuery } from '@tanstack/react-query';
import { api } from './client';
import { keys } from './queries';
import type { Me } from './types';
import { queryClient } from '../query';
import type { Layout, TileNode, Weights } from '../term/tiles';

// The desk: the view the owner's clients share, kept by the hub. A view
// writes it half a second after its last change; a view opens it, and
// follows the other clients' changes to it, through the query below,
// which the desk event invalidates. The last desk known (read, or
// answered to a write) is kept so a view writes nothing the hub already
// has and applies nothing it already shows: two clients then settle
// instead of handing the same desk back and forth.
export interface Desk {
  // list: nothing open (the last tile minimised with no other pane awake).
  view: 'panes' | 'window' | 'list';
  panes?: string[];
  focused?: string;
  arrangement?: Layout;
  tree?: TileNode;
  weights?: Weights;
  order?: string[];
  window?: string;
  updated?: number;
  by?: string;
  // The hub's count of writes: how desks are ordered.
  rev?: number;
}

export const DESK_DEBOUNCE_MS = 500;

export function useDesk(enabled = true) {
  return useQuery({
    queryKey: keys.desk,
    queryFn: () => api<{ desk: Desk }>('/v1/desk', { conditional: true }).then((v) => v.desk),
    enabled,
    refetchInterval: 15_000,
    staleTime: 1_000,
  });
}

// What a desk says, without who and when: equal desks need no write.
export function deskBody(d: Desk): string {
  return JSON.stringify({
    view: d.view,
    panes: d.panes ?? [],
    focused: d.focused ?? '',
    arrangement: d.arrangement ?? '',
    tree: d.tree ?? null,
    weights: d.weights ?? {},
    order: d.order ?? [],
    window: d.window ?? '',
  });
}
export const sameDesk = (a: Desk | undefined, b: Desk | undefined) =>
  !!a && !!b && deskBody(a) === deskBody(b);

// The client touched last wins, as it does for a window's size: a view
// somebody is using is not moved by another client's desk. Every key,
// click, tap and wheel here says the view is in use; half a minute
// after the last of them another client's desk is followed again, so
// picking up the phone still brings the view with you.
export const DESK_QUIET_MS = 30_000;
let usedAt = 0;
export function deskUsed(at = Date.now()) {
  usedAt = at;
}
export function deskInUse(now = Date.now()): boolean {
  return !!usedAt && now - usedAt < DESK_QUIET_MS;
}

let known: Desk | undefined;
export function knownDesk(): Desk | undefined {
  return known;
}
export function noteDesk(d: Desk | undefined) {
  known = d;
}
export function forgetDesk() {
  known = undefined;
  pending = null;
  usedAt = 0;
}

let pending: Desk | null = null;
let timer: number | null = null;

// Whether this client has a change the hub has not been told about yet.
// While it has, the desk the hub holds is older than what the view
// shows, however high its rev: another client's write a moment ago knew
// nothing of the tile opened here since. A view applies no desk then, so
// a pane opened a moment before a desk lands is not taken away again.
export function deskPending(): boolean {
  return pending !== null;
}
async function flush(leaving = false) {
  const d = pending;
  pending = null;
  if (timer) window.clearTimeout(timer);
  timer = null;
  if (!d || sameDesk(d, known)) return;
  // A read-only principal reads the desk and cannot move it.
  const me = queryClient.getQueryData<Me>(keys.me);
  if (me && !me.write?.length) return;
  known = d;
  try {
    const r = await api<{ desk: Desk }>('/v1/desk', {
      method: 'PUT',
      body: JSON.stringify(d),
      // A page being left sends its last desk all the same.
      keepalive: leaving,
    });
    known = r.desk;
    queryClient.setQueryData(keys.desk, r.desk);
  } catch {
    // A refused desk (a pane outside the grants, a hub without desks)
    // is simply not kept; the next change tries again.
    known = undefined;
  }
}

// writeDesk sends the view's desk after a moment of quiet, or at once
// (now) when the view is leaving; a desk the hub already has is not sent.
export function writeDesk(d: Desk, now = false) {
  if (sameDesk(d, known) && !pending) return;
  pending = d;
  if (timer) window.clearTimeout(timer);
  timer = null;
  if (now) void flush();
  else timer = window.setTimeout(() => void flush(), DESK_DEBOUNCE_MS);
}

// A page left within the moment of quiet (a reload, a link away, the
// tab closed) sends what it was about to: a tile opened a moment before
// the tab closed is not lost.
if (typeof window !== 'undefined')
  window.addEventListener('pagehide', () => {
    if (pending) void flush(true);
  });

// The desk's focus is the view's on opening only; a running view keeps
// its own, so typing on the phone does not move the web's focus.
export function deskPanes(d: Desk | undefined): string[] {
  return d?.view === 'panes' && d.panes?.length ? d.panes : [];
}
