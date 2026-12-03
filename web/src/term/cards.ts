import type { Pane } from '../api/types';
import { describe } from './describe';
import type { Status } from './lens';
import { inboxOrder, rowOrder } from './order';
import { MAX_TILES, type Arrangement } from './tiles';

// The status cards under the pane list: the panes the list shows, read
// by what the lens says of each. Waiting first, the card the eye should
// go to; then working, sleeping (the panes parked for later) and quiet.
// A pane is in one card at most, a plain shell in none: quiet is a pane
// with a harness that is neither running nor asking. A status with no
// panes has no card, so the row is what is happening and not a legend.

export type CardKind = 'waiting' | 'working' | 'sleeping' | 'quiet';
export const CARD_ORDER: CardKind[] = ['waiting', 'working', 'sleeping', 'quiet'];

export interface Card {
  kind: CardKind;
  panes: Pane[];
}

// The card a pane is in, by its status, or none.
export function cardOf(p: Pane, status: Status): CardKind | undefined {
  if (status === 'later') return 'sleeping';
  if (status === 'quiet') return describe(p).agent ? 'quiet' : undefined;
  // A turn that ended calls for nothing: it is quiet, with its check in the row.
  if (status === 'done') return 'quiet';
  return status;
}

// The cards, in the order they are read. Waiting longest first, as the
// inbox; parked longest first, as the minimised row; the others as
// listed.
export function cardsOf(panes: Pane[], status: (p: Pane) => Status): Card[] {
  const by = new Map<CardKind, Pane[]>();
  const seen = new Set<string>();
  for (const p of panes) {
    if (seen.has(p.address)) continue;
    seen.add(p.address);
    const kind = cardOf(p, status(p));
    if (!kind) continue;
    by.set(kind, [...(by.get(kind) ?? []), p]);
  }
  const out: Card[] = [];
  for (const kind of CARD_ORDER) {
    const got = by.get(kind);
    if (!got) continue;
    out.push({
      kind,
      panes:
        kind === 'waiting' ? [...got].sort(inboxOrder) : kind === 'sleeping' ? rowOrder(got) : got,
    });
  }
  return out;
}

// The even arrangement for a count: side by side up to three (stacked on
// a screen taller than wide), a grid from four.
export function even(n: number, wide: boolean): Arrangement {
  if (n >= 4) return 'grid';
  return wide ? 'row' : 'column';
}

// What a card's click opens: the card's panes, after the panes already
// held when the click adds (Shift), up to the cap; `left` is how many of
// the card's panes did not fit.
export function opening(
  card: string[],
  held: string[] = [],
  max = MAX_TILES,
): { addresses: string[]; left: number } {
  const addresses = [...new Set([...held, ...card])].slice(0, max);
  const open = new Set(addresses);
  return { addresses, left: new Set(card.filter((a) => !open.has(a))).size };
}
