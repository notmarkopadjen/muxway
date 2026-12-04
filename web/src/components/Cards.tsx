import type { Pane } from '../api/types';
import { usePins } from '../api/colours';
import { type Card, type CardKind } from '../term/cards';
import { colourOf } from '../term/colour';
import { MAX_TILES } from '../term/tiles';
import { GLYPH } from './Badge';
import { ColourMark, colourStyle } from './Colour';
import { LensMark, WorkingMark } from './Lens';
import { PaneTitle } from './PaneTitle';

// The status cards under the pane list (docs/ui-guideline.md §1.3): one
// card per status that has panes, each an itemised list of its panes. A
// click on a card opens its panes as tiles in an even split, Shift adds
// them to what the desk holds; a click on a row opens that pane alone.
// The cards are a reading of the listing the page already has, and the
// click a shortcut for a view the owner could build by hand.

const MARK: Record<CardKind, React.ReactNode> = {
  waiting: '!',
  working: <WorkingMark />,
  sleeping: '☾',
  quiet: '·',
};
const STATUS = {
  waiting: 'waiting',
  working: 'working',
  sleeping: 'later',
  quiet: 'quiet',
} as const;

// The host of an address, with its hub's name where it has one.
const hostOf = (p: Pane) => p.address.split('/')[0];

export function Cards({
  cards,
  onOpen,
  onOpenOne,
}: {
  cards: Card[];
  onOpen: (card: Card, add: boolean) => void;
  onOpenOne: (address: string) => void;
}) {
  const { pins } = usePins();
  if (!cards.length) return null;
  return (
    <div className="mx-cards" data-testid="cards">
      {cards.map((card) => {
        const n = card.panes.length;
        const over = n > MAX_TILES;
        return (
          <section
            key={card.kind}
            className="mx-box mx-card"
            data-testid="card"
            data-card={card.kind}
            onClick={(e) => onOpen(card, e.shiftKey)}
          >
            <button
              type="button"
              className="mx-box-title mx-card-title"
              data-testid="card-open"
              title={`open ${over ? `the first ${MAX_TILES} of these ${n}` : n === 1 ? 'this pane' : `these ${n} panes`} in an even split; Shift adds them to the desk's`}
            >
              <span className="mx-card-mark">{MARK[card.kind]}</span> {card.kind} · {n}
              {over && <span data-testid="card-over"> · opens the first {MAX_TILES}</span>}
            </button>
            <ul className="mx-card-rows">
              {card.panes.map((p) => (
                <li key={p.address}>
                  <button
                    type="button"
                    className="mx-card-row"
                    data-testid="card-row"
                    data-address={p.address}
                    data-colour={colourOf(p.cwd, pins)}
                    style={colourStyle(colourOf(p.cwd, pins))}
                    title={`${p.address} · open this pane alone`}
                    onClick={(e) => {
                      e.stopPropagation();
                      onOpenOne(p.address);
                    }}
                  >
                    <ColourMark cwd={p.cwd} />
                    <span className="mx-write">{p.mode === 'write' ? '*' : ''}</span>
                    <LensMark
                      status={card.kind === 'quiet' && p.done_at ? 'done' : STATUS[card.kind]}
                      attention={p.attention}
                    />
                    {card.kind === 'sleeping' && p.attention && (
                      <span className="mx-dim" data-testid="under-later">
                        · {GLYPH[p.attention.kind]}
                      </span>
                    )}
                    <span className="mx-card-name">
                      <PaneTitle pane={p} />
                    </span>
                    <span className="mx-card-host">{hostOf(p)}</span>
                  </button>
                </li>
              ))}
            </ul>
          </section>
        );
      })}
    </div>
  );
}
