import type { Pane } from '../api/types';

// Which pane a tile shows: the host's id, with the hub the pane came
// from. An address is a place (`work/1.1`) and the host renumbers a
// window's panes when one closes, so a tile is for a pane by its id and
// follows it; a frame of any other pane is never drawn in it.
export interface Identity {
  hub?: string;
  host: string;
  pane_id: string;
}
export const identityOf = (p: Pane): Identity => ({ hub: p.hub, host: p.host, pane_id: p.pane_id });
export const sameIdentity = (a: Identity, b: Identity) =>
  (a.hub ?? '') === (b.hub ?? '') && a.host === b.host && a.pane_id === b.pane_id;

// What a tile is known to be for. Confirmed: a frame fetched since the
// tile opened named the pane, or a listing fetched since did, or the
// host's answer to a fit. Otherwise the identity is provisional: it came
// from a listing the page already held when the tile opened, which may
// have been a moment stale, and the first listing fetched since settles it.
export interface Known {
  id: Identity;
  confirmed: boolean;
}

// What the pane view knows about its tiles, by address: which pane each
// is for, whose read found no pane at the address, when each opened, and
// which addresses the tiles have `left`: their panes were followed to
// other addresses and the route has not changed yet. Until it does, the
// route still names an address no tile is at, and the pane the host has
// numbered there is nobody's: nothing is learnt for it.
// It belongs to the view and not to one mount of its tiles: a change in
// the number of tiles mounts them anew, and what was just learnt about a
// renumbering must outlive the route change it causes.
export interface Tiles {
  known: Map<string, Known>;
  missing: Set<string>;
  opened: Map<string, number>;
  left: Set<string>;
}
export const noTiles = (): Tiles => ({
  known: new Map(),
  missing: new Set(),
  opened: new Map(),
  left: new Set(),
});

// The route is these addresses now: the ones new to it opened at `now`,
// and what was known of an address no longer in it is dropped, so an
// address opened again later starts clean, and no address
// of it is one the tiles have left: whatever the route is now, it is the
// one the tiles are in.
export function keep(t: Tiles, addresses: string[], now: number) {
  for (const a of addresses) if (!t.opened.has(a)) t.opened.set(a, now);
  for (const a of [...t.opened.keys()]) if (!addresses.includes(a)) t.opened.delete(a);
  for (const a of [...t.known.keys()]) if (!addresses.includes(a)) t.known.delete(a);
  for (const a of [...t.missing]) if (!addresses.includes(a)) t.missing.delete(a);
  t.left.clear();
}

// The route is about to change from one set of addresses to another: the
// ones it drops are left, and one it takes was not.
export function leaving(t: Tiles, from: string[], to: string[]) {
  for (const a of from) if (!to.includes(a)) t.left.add(a);
  for (const a of to) t.left.delete(a);
}

// The tiles went from one route to another, place by place, with their
// panes (the host named them in a fit's answer, or a fresh listing did
// after a split): what is known of each goes with it.
export function rekey(t: Tiles, from: string[], to: string[], confirmed: boolean) {
  const moved = from.map((a, i) => [to[i], t.known.get(a), t.opened.get(a)] as const);
  for (const a of from) {
    t.known.delete(a);
    t.missing.delete(a);
    t.opened.delete(a);
  }
  for (const [a, e, at] of moved) {
    if (a === undefined) continue;
    if (e) t.known.set(a, confirmed ? { ...e, confirmed: true } : e);
    if (at !== undefined) t.opened.set(a, at);
  }
  leaving(
    t,
    from,
    to.filter((a) => a !== undefined),
  );
}

// A tile with no identity yet takes the listing's pane at its address;
// `fresh` says whether the listing was fetched since that tile opened.
// An address the tiles have left has no tile to learn for.
export function learn(
  addresses: string[],
  known: Map<string, Known>,
  listed: Pane[],
  fresh: (address: string) => boolean,
  left?: Set<string>,
) {
  for (const a of addresses) {
    if (known.has(a) || left?.has(a)) continue;
    const e = listed.find((q) => q.address === a);
    if (e) known.set(a, { id: identityOf(e), confirmed: fresh(a) });
  }
}

export interface Followed {
  // The next route, and whether it or anything known changed the route.
  route: string[];
  changed: boolean;
  // The addresses (of the route given) whose panes are gone.
  gone: string[];
  known: Map<string, Known>;
  missing: Set<string>;
  // Where each moved tile came from, by its new address.
  from: Map<string, string>;
}

// The listing moved or lost a tile's pane: the tile goes with it, or
// goes. One pass over the tiles and one route for all of them: a kill
// both takes a pane away and renumbers its neighbours, and two moves made
// one after the other would undo each other. Nothing given is changed.
//
// - A confirmed tile whose pane the listing has at another address moves
//   there.
// - A confirmed tile whose pane is in no listing is gone when its host is
//   listed without it (another pane may sit at the address now), or when
//   its read found no pane at the address.
// - A read that found no pane closes nothing while the listing still has
//   the tile's pane: the two have to agree, and the tile waits.
// - A provisional tile is settled by a listing fetched since it opened:
//   the pane at its address then is its pane, and from then on it follows
//   by id like the others. Until then it adopts nothing; but when nothing
//   is numbered at its address any more (such a listing, or its read,
//   says so) and its pane is listed elsewhere, it moves there: the route
//   named a place the host renumbered.
// - A tile whose pane the view never knew goes on its read alone.
export function follow(
  addresses: string[],
  was: Map<string, Known>,
  wasMissing: Set<string>,
  listed: Pane[],
  fresh: (address: string) => boolean,
): Followed {
  const known = new Map(was);
  const missing = new Set(wasMissing);
  const next: string[] = [];
  const gone: string[] = [];
  const moved = new Map<string, Known>();
  const from = new Map<string, string>();
  let changed = false;
  for (const a of addresses) {
    let entry = known.get(a);
    if (!entry) {
      if (missing.has(a)) {
        gone.push(a);
        changed = true;
      } else next.push(a);
      continue;
    }
    if (!entry.confirmed) {
      const at = listed.find((q) => q.address === a);
      if (at && fresh(a)) {
        entry = { id: identityOf(at), confirmed: true };
        known.set(a, entry);
        next.push(a);
        continue;
      }
      const now = listed.find((q) => sameIdentity(identityOf(q), entry!.id));
      // Nothing is numbered at the address any more, on the word of a
      // listing fetched since the tile opened or of the tile's own read,
      // and the pane the tile opened for is listed elsewhere: the host
      // renumbered the window under a route (a desk, the strip, a row
      // the list drew a moment before) that still named the old place.
      // The tile goes with its pane; left where it was, it would wait
      // on an address no read ever answers again.
      if (!at && now && (fresh(a) || missing.has(a))) {
        known.delete(a);
        missing.delete(a);
        changed = true;
        // A tile of the route is that pane already: this one is dropped.
        const holder = was.get(now.address);
        if (addresses.includes(now.address) && holder && sameIdentity(holder.id, entry.id))
          continue;
        moved.set(now.address, fresh(a) ? { ...entry, confirmed: true } : entry);
        from.set(now.address, a);
        next.push(now.address);
        continue;
      }
      if (!at && !now && missing.has(a)) {
        gone.push(a);
        changed = true;
        continue;
      }
      next.push(a);
      continue;
    }
    const { id } = entry;
    const now = listed.find((q) => sameIdentity(identityOf(q), id));
    if (now && now.address !== a) {
      // Another tile is already this pane, where it went: the key is a
      // stale one from a route the view changed itself, and the pane here
      // is the listing's.
      const holder = known.get(now.address);
      if (addresses.includes(now.address) && holder && sameIdentity(holder.id, id)) {
        const at = listed.find((q) => q.address === a);
        if (at) known.set(a, { id: identityOf(at), confirmed: false });
        else known.delete(a);
        next.push(a);
        continue;
      }
      known.delete(a);
      missing.delete(a);
      moved.set(now.address, entry);
      from.set(now.address, a);
      next.push(now.address);
      changed = true;
      continue;
    }
    const hostListed = listed.some((q) => (q.hub ?? '') === (id.hub ?? '') && q.host === id.host);
    if (!now && (hostListed || missing.has(a))) {
      gone.push(a);
      changed = true;
      continue;
    }
    next.push(a);
  }
  for (const a of gone) {
    known.delete(a);
    missing.delete(a);
  }
  for (const [a, e] of moved) known.set(a, e);
  return { route: [...new Set(next)], changed, gone, known, missing, from };
}
