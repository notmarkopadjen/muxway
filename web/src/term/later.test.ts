import { describe, expect, it } from 'vitest';
import type { Pane } from '../api/types';
import type { Known } from './follow';
import { keyOf, paneKey, reconcile } from './later';

const HOST = 'alice-laptop';
const at = (i: number) => `${HOST}/work/1.${i}`;
const key = (pane_id: string) => keyOf({ host: HOST, pane_id });
// A listing of the window: the pane ids in the window's order, a `z`
// after the id for a parked pane, an `r` for one the token only reads.
const listing = (...ids: string[]): Pane[] =>
  ids.map((s, i) => {
    const pane_id = s.replace(/[zr]+$/, '');
    const tail = s.slice(pane_id.length);
    return {
      host: HOST,
      address: at(i),
      pane_id,
      later: tail.includes('z'),
      mode: tail.includes('r') ? 'read' : 'write',
    } as Pane;
  });
// The tiles from 1.1 on, each sure of its pane.
const known = (...ids: string[]) =>
  new Map<string, Known>(
    ids.map((pane_id, i) => [at(i + 1), { id: { host: HOST, pane_id }, confirmed: true }]),
  );
const writer = (p: Pane) => p.mode === 'write';

describe('reconcile', () => {
  // The issue's case: %1 parked from outside at 1.0 under the tiles of
  // 1.1 to 1.3 (%2 %3 %4), and the host numbers it to 1.3.
  const route = [1, 2, 3].map(at);
  const renumbered = listing('%2', '%3', '%4', '%1z');

  it('a parked pane numbered onto a tile’s address closes nothing and is not woken', () => {
    const awake = new Set(['%2', '%3', '%4'].map(key));
    const r = reconcile(route, known('%2', '%3', '%4'), renumbered, awake, new Map(), writer);
    expect(r).toEqual({ wake: [], settled: false });
    expect([...awake]).toEqual(['%2', '%3', '%4'].map(key));
  });

  it('nor when the tile there was never seen awake', () => {
    const r = reconcile(route, known('%2', '%3', '%4'), renumbered, new Set(), new Map(), writer);
    expect(r.leave).toBeUndefined();
    expect(r.wake).toEqual([]);
  });

  it('once the tiles have followed, each is judged by its own pane', () => {
    // What term/follow leaves: the tiles at 1.0 to 1.2, on the old route
    // first, then on the new one.
    const followed = new Map<string, Known>(
      ['%2', '%3', '%4'].map((pane_id, i) => [
        at(i),
        { id: { host: HOST, pane_id }, confirmed: true },
      ]),
    );
    const awake = new Set(['%2', '%3', '%4'].map(key));
    expect(reconcile(route, followed, renumbered, awake, new Map(), writer).wake).toEqual([]);
    expect(awake.size).toBe(3);
    const r = reconcile([0, 1, 2].map(at), followed, renumbered, awake, new Map(), writer);
    expect(r).toEqual({ wake: [], settled: false });
    expect(awake.size).toBe(3);
  });

  it('a tile’s own pane, seen awake and listed parked, leaves for the row: one a pass', () => {
    const awake = new Set(['%2', '%3', '%4'].map(key));
    const parked = listing('%1', '%2', '%3z', '%4z');
    const r = reconcile(route, known('%2', '%3', '%4'), parked, awake, new Map(), writer);
    expect(r.leave).toBe(at(2));
    expect(r.wake).toEqual([]);
    expect(awake.has(key('%3'))).toBe(false);
    expect(awake.has(key('%4'))).toBe(true);
  });

  it('a tile minimised here is not woken by the listing that confirms its park while it leaves', () => {
    // `_` on the tile of %3: the mark is asked, the tile is no longer
    // noted awake, and the view's move to the row is still being drawn
    // when the listing comes back with the mark (spec 151).
    const awake = new Set(['%2', '%4'].map(key));
    const parking = new Map([[key('%3'), true]]);
    const parked = listing('%1', '%2', '%3z', '%4');
    const r = reconcile(route, known('%2', '%3', '%4'), parked, awake, parking, writer);
    expect(r).toEqual({ wake: [], settled: true });
    expect(parking.size).toBe(0);
    // A wake asked here and confirmed is no such exception.
    const waking = new Map([[key('%3'), false]]);
    const woke = reconcile(
      route,
      known('%2', '%3', '%4'),
      listing('%1', '%2', '%3', '%4'),
      new Set(),
      waking,
      writer,
    );
    expect(woke).toEqual({ wake: [], settled: true });
  });

  it('a tile opened on a parked pane is woken, a reader’s is left with its mark', () => {
    const parked = listing('%1', '%2z', '%3zr', '%4');
    const awake = new Set<string>();
    const r = reconcile(route, known('%2', '%3', '%4'), parked, awake, new Map(), writer);
    expect(r).toEqual({ wake: [at(1)], settled: false });
    expect([...awake]).toEqual([key('%4')]);
  });

  it('a tile whose pane is not known yet is left alone', () => {
    const r = reconcile(route, new Map(), listing('%1', '%2z'), new Set(), new Map(), writer);
    expect(r).toEqual({ wake: [], settled: false });
  });

  it('a mark asked for is its pane’s: settled where the pane is numbered now', () => {
    // %1 minimised here at 1.0; the listing has it parked at 1.3.
    const parking = new Map([[key('%1'), true]]);
    const r = reconcile(route, known('%2', '%3', '%4'), renumbered, new Set(), parking, writer);
    expect(r.settled).toBe(true);
    expect(parking.size).toBe(0);
  });

  it('a mark not listed yet waits, and its tile is not judged on the old mark', () => {
    // %2 brought back from the row as a tile: the listing still has it parked.
    const parking = new Map([[key('%2'), false]]);
    const awake = new Set<string>();
    const still = listing('%1', '%2z', '%3', '%4');
    const r = reconcile(route, known('%2', '%3', '%4'), still, awake, parking, writer);
    expect(r).toEqual({ wake: [], settled: false });
    expect(parking.get(key('%2'))).toBe(false);
    // The pane now at its old address is not held to the mark either.
    const moved = listing('%2z', '%9', '%3', '%4');
    reconcile(route, known('%9', '%3', '%4'), moved, awake, parking, writer);
    expect(parking.get(key('%2'))).toBe(false);
    expect(parking.has(paneKey(moved[1]))).toBe(false);
  });

  it('a mark is dropped when the host is listed without its pane, kept while the host is not listed', () => {
    const parking = new Map([[key('%8'), true]]);
    expect(reconcile([], new Map(), [], new Set(), parking, writer).settled).toBe(false);
    expect(parking.size).toBe(1);
    expect(reconcile([], new Map(), listing('%1'), new Set(), parking, writer).settled).toBe(true);
    expect(parking.size).toBe(0);
  });

  it('what was seen of one pane is not believed of the next pane at its address', () => {
    // %3 seen awake at 1.2 and closed; %7, parked, is opened there.
    const awake = new Set([key('%2'), key('%3')]);
    const next = listing('%1', '%2', '%7z', '%4');
    const r = reconcile(route, known('%2', '%7', '%4'), next, awake, new Map(), writer);
    expect(r.leave).toBeUndefined();
    expect(r.wake).toEqual([at(2)]);
    expect(awake.has(key('%3'))).toBe(false);
  });

  it('keeps apart the same pane id on two hosts and on two hubs', () => {
    expect(keyOf({ host: 'a', pane_id: '%1' })).not.toBe(keyOf({ host: 'b', pane_id: '%1' }));
    expect(keyOf({ hub: 'h', host: 'a', pane_id: '%1' })).not.toBe(
      keyOf({ host: 'a', pane_id: '%1' }),
    );
  });
});
