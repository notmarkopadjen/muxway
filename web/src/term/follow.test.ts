import { describe, expect, it } from 'vitest';
import type { Pane } from '../api/types';
import { follow, keep, learn, leaving, noTiles, rekey, type Known } from './follow';

const HOST = 'alice-laptop';
const at = (i: number) => `${HOST}/work/1.${i}`;
// A listing of the window: the pane ids in the window's order.
const listing = (...ids: string[]): Pane[] =>
  ids.map((pane_id, i) => ({ host: HOST, address: at(i), pane_id }) as Pane);
const sure = (pane_id: string): Known => ({ id: { host: HOST, pane_id }, confirmed: true });
const maybe = (pane_id: string): Known => ({ id: { host: HOST, pane_id }, confirmed: false });
const known = (...ids: string[]) => new Map(ids.map((id, i) => [at(i + 1), sure(id)]));
const idsOf = (m: Map<string, Known>) => [...m].map(([a, k]) => `${a.slice(-3)}=${k.id.pane_id}`);
const stale = () => false;
const fresh = () => true;

describe('follow', () => {
  // The run that lost three tiles: %3 killed at 1.1 under the tiles of
  // 1.1 to 1.5, the window being %2 %3 %7 %6 %5 %4.
  const route = [1, 2, 3, 4, 5].map(at);
  const after = listing('%2', '%7', '%6', '%5', '%4');

  it('one kill closes one tile and moves the others, as one route', () => {
    const f = follow(route, known('%3', '%7', '%6', '%5', '%4'), new Set([at(5)]), after, fresh);
    expect(f.gone).toEqual([at(1)]);
    expect(f.route).toEqual([1, 2, 3, 4].map(at));
    expect(idsOf(f.known)).toEqual(['1.1=%7', '1.2=%6', '1.3=%5', '1.4=%4']);
    expect([...f.missing]).toEqual([]);
    expect(f.from.get(at(1))).toBe(at(2));
    expect(f.changed).toBe(true);
  });

  it('changes nothing it was given', () => {
    const was = known('%3', '%7', '%6', '%5', '%4');
    const missing = new Set([at(5)]);
    follow(route, was, missing, after, fresh);
    expect(idsOf(was)).toEqual(['1.1=%3', '1.2=%7', '1.3=%6', '1.4=%5', '1.5=%4']);
    expect([...missing]).toEqual([at(5)]);
  });

  it('run again on its own result, nothing more goes', () => {
    const f = follow(route, known('%3', '%7', '%6', '%5', '%4'), new Set([at(5)]), after, fresh);
    // On the new route.
    const again = follow(f.route, f.known, f.missing, after, fresh);
    expect(again.changed).toBe(false);
    expect(again.gone).toEqual([]);
    // On the old route, the route change not made yet.
    const early = follow(route, f.known, f.missing, after, fresh);
    expect(early.gone).toEqual([]);
    expect(early.route).toEqual(route);
  });

  it('a read that found no pane closes nothing while the listing still has the pane', () => {
    // The listing is behind: it still has %4 at 1.5, whose read found nothing.
    const before = listing('%2', '%3', '%7', '%6', '%5', '%4');
    const was = known('%3', '%7', '%6', '%5', '%4');
    const f = follow(route, was, new Set([at(5)]), before, stale);
    expect(f.changed).toBe(false);
    expect(f.route).toEqual(route);
    expect([...f.missing]).toEqual([at(5)]);
  });

  it('a pane in no listing is gone when its host is listed, or when its read found no pane', () => {
    const one = new Map([[at(1), sure('%3')]]);
    expect(follow([at(1)], one, new Set(), after, fresh).gone).toEqual([at(1)]);
    // The host is in no listing (offline, or the listing is another hub's).
    expect(follow([at(1)], one, new Set(), [], fresh).gone).toEqual([]);
    expect(follow([at(1)], one, new Set([at(1)]), [], fresh).gone).toEqual([at(1)]);
  });

  it('a tile the view never knew goes on its read alone', () => {
    expect(follow([at(9)], new Map(), new Set(), after, fresh).route).toEqual([at(9)]);
    expect(follow([at(9)], new Map(), new Set([at(9)]), after, fresh).gone).toEqual([at(9)]);
  });

  it('a provisional tile adopts nothing from a listing no newer than itself', () => {
    const was = new Map([[at(2), maybe('%7')]]);
    const f = follow([at(2)], was, new Set(), after, stale);
    expect(f.changed).toBe(false);
    expect(f.known.get(at(2))).toEqual(maybe('%7'));
  });

  it('a listing fetched since it opened settles a provisional tile, once', () => {
    // The listing the page held was stale: %6 sits at 1.2, not %7.
    const was = new Map([[at(2), maybe('%7')]]);
    const f = follow([at(2)], was, new Set(), after, fresh);
    expect(f.route).toEqual([at(2)]);
    expect(f.known.get(at(2))).toEqual(sure('%6'));
    // From then on it follows by id: %2 is killed and %6 is at 1.1.
    const later = follow([at(2)], f.known, f.missing, listing('%7', '%6', '%5', '%4'), fresh);
    expect(later.route).toEqual([at(1)]);
    expect(later.known.get(at(1))).toEqual(sure('%6'));
    expect(later.gone).toEqual([]);
  });

  it('a provisional tile whose pane is nowhere and whose read found no pane is gone', () => {
    const was = new Map([[at(7), maybe('%9')]]);
    expect(follow([at(7)], was, new Set([at(7)]), after, fresh).gone).toEqual([at(7)]);
    expect(follow([at(7)], was, new Set(), after, fresh).gone).toEqual([]);
  });

  // A route that names a place the host renumbered while no view was
  // open: the desk, or a row drawn a moment before, still says 1.5 for
  // %4, which the kill of %3 numbered 1.4. The page's listing was the one
  // it held when it left the view, so the tile opened provisional on %4.
  describe('a provisional tile on an address nothing is numbered at any more', () => {
    const was = () => new Map([[at(5), maybe('%4')]]);

    it('follows its pane on its read that found no pane', () => {
      const f = follow([at(5)], was(), new Set([at(5)]), after, stale);
      expect(f.changed).toBe(true);
      expect(f.route).toEqual([at(4)]);
      expect(f.gone).toEqual([]);
      expect(f.from.get(at(4))).toBe(at(5));
      expect(idsOf(f.known)).toEqual(['1.4=%4']);
      expect([...f.missing]).toEqual([]);
    });

    it('follows its pane on a listing fetched since it opened, confirmed', () => {
      const f = follow([at(5)], was(), new Set(), after, fresh);
      expect(f.route).toEqual([at(4)]);
      expect(f.known.get(at(4))).toEqual(sure('%4'));
    });

    it('waits on a listing no newer than itself that says nothing of the address', () => {
      // The listing is the one the tile was learnt from: it still has
      // %4 at 1.5, and the tile adopts nothing.
      const before = listing('%2', '%3', '%7', '%6', '%5', '%4');
      const f = follow([at(5)], was(), new Set(), before, stale);
      expect(f.changed).toBe(false);
      expect(f.route).toEqual([at(5)]);
    });

    it('is gone when its pane is in no listing either', () => {
      const f = follow([at(5)], was(), new Set([at(5)]), listing('%2', '%7'), fresh);
      expect(f.gone).toEqual([at(5)]);
    });

    it('is dropped, not doubled, when a tile of the route is its pane already', () => {
      const both = new Map([
        [at(4), sure('%4')],
        [at(5), maybe('%4')],
      ]);
      const f = follow([at(4), at(5)], both, new Set([at(5)]), after, fresh);
      expect(f.route).toEqual([at(4)]);
      expect(f.gone).toEqual([]);
      expect(idsOf(f.known)).toEqual(['1.4=%4']);
    });

    it('follows by hub and id: the same id on another hub is another pane', () => {
      const peer = (...ids: string[]) => listing(...ids).map((p) => ({ ...p, hub: 'hub2' }));
      const f = follow([at(5)], was(), new Set([at(5)]), peer('%2', '%7', '%6', '%5', '%4'), fresh);
      // Only the peer's panes are listed: nothing is followed to them, and
      // the read that found no pane closes the tile.
      expect(f.from.size).toBe(0);
      expect(f.gone).toEqual([at(5)]);
    });
  });

  it('a tile confirmed by the listing alone moves with its pane and adopts nothing', () => {
    const t = noTiles();
    keep(t, route, 100);
    learn(route, t.known, listing('%2', '%3', '%7', '%6', '%5', '%4'), fresh);
    expect([...t.known.values()].every((k) => k.confirmed)).toBe(true);
    const f = follow(route, t.known, t.missing, after, fresh);
    expect(f.gone).toEqual([at(1)]);
    expect(idsOf(f.known)).toEqual(['1.1=%7', '1.2=%6', '1.3=%5', '1.4=%4']);
  });

  it('two tiles never end on one address', () => {
    // A key left stale by a route the view changed itself: 1.2 is said to
    // be %7, which another tile already is, at 1.1.
    const was = new Map([
      [at(1), sure('%7')],
      [at(2), sure('%7')],
    ]);
    const f = follow([at(1), at(2)], was, new Set(), after, fresh);
    expect(f.route).toEqual([at(1), at(2)]);
    expect(f.known.get(at(2))).toEqual(maybe('%6'));
  });
});

describe('what the view knows', () => {
  it('learn gives a tile the pane at its address, confirmed by a listing fetched since it opened', () => {
    const k = new Map<string, Known>();
    learn([at(1), at(2), at(9)], k, listing('%2', '%3', '%7'), (a) => a === at(1));
    expect(k.get(at(1))).toEqual(sure('%3'));
    expect(k.get(at(2))).toEqual(maybe('%7'));
    expect(k.has(at(9))).toBe(false);
    // What is known is not asked again.
    learn([at(1)], k, listing('%2', '%9'), fresh);
    expect(k.get(at(1))).toEqual(sure('%3'));
  });

  it('keep notes when a tile opened and drops what is known of a closed address', () => {
    const t = noTiles();
    keep(t, [at(1), at(2)], 100);
    t.known.set(at(1), sure('%3'));
    t.missing.add(at(1));
    keep(t, [at(2), at(3)], 200);
    expect([...t.opened]).toEqual([
      [at(2), 100],
      [at(3), 200],
    ]);
    expect(t.known.size).toBe(0);
    expect(t.missing.size).toBe(0);
  });

  it('an address the tiles left is learnt for nobody until the route changes', () => {
    // The issue's case (#392): the tiles of 1.1 to 1.3 arranged to 1.0
    // to 1.2 by a fit, whose answer has another pane, %1, at 1.3 now.
    const t = noTiles();
    const from = [at(1), at(2), at(3)];
    const to = [at(0), at(1), at(2)];
    keep(t, from, 100);
    learn(from, t.known, listing('%1', '%2', '%3', '%4'), fresh);
    rekey(t, from, to, true);
    expect([...t.left]).toEqual([at(3)]);
    // The route is still the old one when the answer's listing is read.
    learn(from, t.known, listing('%2', '%3', '%4', '%1'), fresh, t.left);
    expect(idsOf(t.known)).toEqual(['1.0=%2', '1.1=%3', '1.2=%4']);
    // The route changed: nothing is left, and an address opened is learnt.
    keep(t, to, 200);
    expect(t.left.size).toBe(0);
    keep(t, [...to, at(3)], 300);
    learn([...to, at(3)], t.known, listing('%2', '%3', '%4', '%1'), fresh, t.left);
    expect(t.known.get(at(3))).toEqual(sure('%1'));
  });

  it('leaving notes the addresses a route drops, and not one it takes', () => {
    const t = noTiles();
    leaving(t, [at(1), at(2)], [at(1)]);
    expect([...t.left]).toEqual([at(2)]);
    leaving(t, [at(1), at(2)], [at(2), at(3)]);
    expect([...t.left]).toEqual([at(1)]);
  });

  it('rekey takes what is known of each tile to its new address', () => {
    const t = noTiles();
    keep(t, [at(1), at(2)], 100);
    t.known.set(at(1), maybe('%3'));
    t.known.set(at(2), sure('%7'));
    // The two swap places; then the host names them in a fit's answer.
    rekey(t, [at(1), at(2)], [at(2), at(1)], false);
    expect(t.known.get(at(2))).toEqual(maybe('%3'));
    expect(t.known.get(at(1))).toEqual(sure('%7'));
    rekey(t, [at(2), at(1)], [at(4), at(1)], true);
    expect(t.known.get(at(4))).toEqual(sure('%3'));
    expect(t.opened.get(at(4))).toBe(100);
    expect(t.known.has(at(2))).toBe(false);
  });
});
