import type { Pane } from '../api/types';
import { identityOf, sameIdentity, type Identity, type Known } from './follow';

// The later mark (minimise) is a pane's, and a pane is its identity: an
// address is a place, and the host renumbers a window's panes under the
// view. What the view remembers about marks is kept by this key, never
// by address, so nothing learnt about one pane is believed of the pane
// numbered there next.
export const keyOf = (id: Identity) => `${id.hub ?? ''}\n${id.host}\n${id.pane_id}`;
export const paneKey = (p: Pane) => keyOf(identityOf(p));

export interface Reconciled {
  // The tile to close for the row: another client parked its pane.
  leave?: string;
  // The tiles opened on a parked pane, to wake.
  wake: string[];
  // Whether a mark asked for was settled, so the row is drawn again.
  settled: boolean;
}

// The tiles against a listing's later marks. `awake` (the panes of the
// tiles the listing has shown awake) and `parking` (the marks this
// client asked for and the listing has not shown yet) are the view's,
// by pane key, and are brought up to date here.
//
// - A mark asked for is settled when the listing shows its pane with
//   it, wherever the pane is numbered now, and dropped when the pane's
//   host is listed without the pane.
// - A tile is judged only when the listing's pane at its address is the
//   pane the tile is for. Otherwise the tile is on its way to another
//   address, or not settled yet: following it is term/follow's, and the
//   listing is read again for the route that comes of it.
// - A tile's pane listed awake is noted. Listed parked while this
//   client waits for a mark it asked on it, or in the listing that
//   settles that mark (the tile is on its way to the row), nothing is
//   done.
// - A tile seen awake and then listed parked was parked by another
//   client: it leaves for the row, one tile a pass, since the route
//   changes under the rest.
// - A tile never seen awake was opened parked, and is woken where the
//   token may (`canWake`); a reader's stays, with the mark.
export function reconcile(
  addresses: string[],
  known: Map<string, Known>,
  listed: Pane[],
  awake: Set<string>,
  parking: Map<string, boolean>,
  canWake: (p: Pane) => boolean,
): Reconciled {
  const out: Reconciled = { wake: [], settled: false };
  const byKey = new Map(listed.map((p) => [paneKey(p), p]));
  // A park this client asked for and this very listing confirms: its
  // tile may still be on the route, the view's move to the row not yet
  // drawn, and is the one tile here never to be woken.
  const parkedHere = new Set<string>();
  for (const [k, on] of parking) {
    const p = byKey.get(k);
    if (p ? !!p.later === on : hostListed(listed, k)) {
      parking.delete(k);
      if (on) parkedHere.add(k);
      out.settled = true;
    }
  }
  const open = new Set([...known.values()].map((e) => keyOf(e.id)));
  for (const k of awake) if (!open.has(k)) awake.delete(k);
  for (const a of addresses) {
    const entry = known.get(a);
    const p = listed.find((q) => q.address === a);
    if (!entry || !p || !sameIdentity(identityOf(p), entry.id)) continue;
    const k = paneKey(p);
    if (!p.later) {
      awake.add(k);
      continue;
    }
    if (parking.has(k) || parkedHere.has(k)) continue;
    if (awake.has(k)) {
      awake.delete(k);
      out.leave = a;
      break;
    }
    if (canWake(p)) out.wake.push(a);
  }
  return out;
}

// Whether the listing has the host of a pane key (the pane itself or not).
function hostListed(listed: Pane[], key: string) {
  const [hub, host] = key.split('\n');
  return listed.some((q) => (q.hub ?? '') === hub && q.host === host);
}
