import { describe, expect, it } from 'vitest';
import type { Pane } from '../api/types';
import { cardOf, cardsOf, even, opening } from './cards';
import { status, type Status } from './lens';

const pane = (address: string, over: Partial<Pane> = {}): Pane =>
  ({ address, command: 'claude', title: '', ...over }) as Pane;
const at = (n: number) => ({ kind: 'question' as const, text: '', at: n });
const A = 'alice-laptop/work/0.0';
const B = 'alice-laptop/work/0.1';
const C = 'alice-laptop/work/1.0';
const D = 'bob-desktop/work/0.0';
const E = 'bob-desktop/work/0.1';
const working = new Set<string>();
const st = (p: Pane): Status =>
  status(p, working.has(p.address) ? 'working' : undefined, undefined, 0);

describe('cardOf', () => {
  it('names the card for each status, and none for a plain shell', () => {
    expect(cardOf(pane(A), 'waiting')).toBe('waiting');
    expect(cardOf(pane(A), 'working')).toBe('working');
    expect(cardOf(pane(A), 'later')).toBe('sleeping');
    expect(cardOf(pane(A), 'quiet')).toBe('quiet');
    // A turn that ended calls for nothing: it is in the quiet card.
    expect(cardOf(pane(A), 'done')).toBe('quiet');
    expect(cardOf(pane(A, { command: 'bash' }), 'quiet')).toBeUndefined();
    // A shell that waits or sleeps is still in its card.
    expect(cardOf(pane(A, { command: 'bash' }), 'waiting')).toBe('waiting');
    expect(cardOf(pane(A, { command: 'bash' }), 'later')).toBe('sleeping');
  });
});

describe('cardsOf', () => {
  it('gives the cards in reading order, each pane in one, an empty status none', () => {
    working.clear();
    working.add(B);
    const cards = cardsOf(
      [
        pane(A),
        pane(B),
        pane(C, { attention: at(5) }),
        pane(D, { later: true, later_at: 9, attention: at(1) }),
        pane(E, { command: 'bash' }),
      ],
      st,
    );
    expect(cards.map((c) => [c.kind, c.panes.map((p) => p.address)])).toEqual([
      ['waiting', [C]],
      ['working', [B]],
      ['sleeping', [D]],
      ['quiet', [A]],
    ]);
    expect(cardsOf([pane(E, { command: 'bash' })], st)).toEqual([]);
    expect(cardsOf([pane(A)], st).map((c) => c.kind)).toEqual(['quiet']);
  });
  it('orders waiting by the wait, sleeping by the parking, the rest as listed', () => {
    working.clear();
    const cards = cardsOf(
      [
        pane(A, { attention: at(30) }),
        pane(B, { attention: at(10) }),
        pane(C, { later: true, later_at: 7 }),
        pane(D, { later: true, later_at: 3 }),
        pane(E),
        pane('bob-desktop/work/1.0'),
      ],
      st,
    );
    expect(cards.map((c) => c.panes.map((p) => p.address))).toEqual([
      [B, A],
      [D, C],
      [E, 'bob-desktop/work/1.0'],
    ]);
  });
  it('counts a pane listed twice once', () => {
    expect(cardsOf([pane(A), pane(A)], st)[0].panes).toHaveLength(1);
  });
});

describe('even', () => {
  it('is side by side up to three, stacked on a tall screen, a grid from four', () => {
    for (const n of [1, 2, 3]) {
      expect(even(n, true)).toBe('row');
      expect(even(n, false)).toBe('column');
    }
    for (const n of [4, 5, 6, 7, 8]) {
      expect(even(n, true)).toBe('grid');
      expect(even(n, false)).toBe('grid');
    }
  });
});

describe('opening', () => {
  const many = Array.from({ length: 11 }, (_, i) => `alice-laptop/work/2.${i}`);
  it('opens the card, the first eight of a bigger one, and says how many are left', () => {
    expect(opening([A, B, C])).toEqual({ addresses: [A, B, C], left: 0 });
    expect(opening(many)).toEqual({ addresses: many.slice(0, 8), left: 3 });
    expect(opening([])).toEqual({ addresses: [], left: 0 });
  });
  it('adds to what is held, without a pane twice, the held ones kept first', () => {
    expect(opening([B, C], [A, B])).toEqual({ addresses: [A, B, C], left: 0 });
    expect(opening([A, B], [A, B])).toEqual({ addresses: [A, B], left: 0 });
    const r = opening(many, [A, B, many[1]]);
    expect(r.addresses).toEqual([A, B, many[1], many[0], many[2], many[3], many[4], many[5]]);
    expect(r.left).toBe(5);
    expect(opening([C], many.slice(0, 8))).toEqual({ addresses: many.slice(0, 8), left: 1 });
  });
});
