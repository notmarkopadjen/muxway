import { useEffect, useState, type DragEvent } from 'react';
import type { Pane } from '../api/types';
import { describe } from '../term/describe';
import { tabName } from '../term/lens';
import { Badge, GLYPH } from './Badge';
import { AgentMark } from './PaneTitle';
import { colourStyle } from './Colour';
import { colourOf } from '../term/colour';
import { usePins } from '../api/colours';

// The minimised row: the panes parked for later, less the tiles, each a
// tab painted from the listing with the moon and what waits underneath,
// dimmed. A click wakes the pane and brings it back as a tile, focused.
// A chip the token may wake (`canDrag`) drags as a tab of the strip does:
// `onDragPane` hears its drag start and end, and the view takes the drop
// on a tile or a divider, waking the pane as it places it. Not drawn
// while empty, except as a target: while a tab of the strip or a tile's
// header that the token may park is dragged (`dropping`), the row is one
// drop zone, and the drop parks that pane (`onPark`). With no chips the
// zone is laid over the lower edge of the tiles, so nothing moves under
// the pointer. The address is the page's own: nothing is read from the
// drag's data.
export function MinimisedRow({
  panes,
  onRestore,
  canDrag,
  onDragPane,
  dropping = null,
  onPark,
}: {
  panes: Pane[];
  onRestore: (address: string) => void;
  canDrag?: (address: string) => boolean;
  onDragPane?: (address: string | null) => void;
  dropping?: string | null;
  onPark?: (address: string) => void;
}) {
  const { pins } = usePins();
  const [over, setOver] = useState(false);
  const target = !!dropping && !!onPark;
  useEffect(() => {
    if (!target) setOver(false);
  }, [target]);
  if (!panes.length && !target) return null;
  const zone = target
    ? {
        'data-dropping': '',
        'data-over': over ? '' : undefined,
        onDragOver: (e: DragEvent<HTMLDivElement>) => {
          e.preventDefault();
          e.dataTransfer.dropEffect = 'move';
          if (!over) setOver(true);
        },
        onDragLeave: (e: DragEvent<HTMLDivElement>) => {
          if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setOver(false);
        },
        onDrop: (e: DragEvent<HTMLDivElement>) => {
          e.preventDefault();
          setOver(false);
          onPark(dropping);
        },
      }
    : {};
  if (!panes.length)
    return (
      <div className="mx-minimised-anchor">
        <div className="mx-minimised mx-minimised-empty" data-testid="minimised" {...zone}>
          <span className="mx-minimised-zone" data-testid="minimised-zone">
            ☾ park for later
          </span>
        </div>
      </div>
    );
  return (
    <div className="mx-minimised" data-testid="minimised" {...zone}>
      {target && (
        <span className="mx-minimised-zone" data-testid="minimised-zone">
          ☾ park for later
        </span>
      )}
      {panes.map((p) => {
        const drags = !!onDragPane && !!canDrag?.(p.address);
        return (
          <button
            type="button"
            key={p.address}
            className="mx-tab mx-painted"
            data-testid="minimised-tab"
            data-address={p.address}
            data-colour={colourOf(p.cwd, pins)}
            style={colourStyle(colourOf(p.cwd, pins))}
            data-state="later"
            draggable={drags}
            onDragStart={
              drags
                ? (e) => {
                    e.dataTransfer.setData('text/plain', '');
                    e.dataTransfer.effectAllowed = 'move';
                    onDragPane(p.address);
                  }
                : undefined
            }
            onDragEnd={drags ? () => onDragPane(null) : undefined}
            onClick={() => onRestore(p.address)}
            title={`${p.address} · minimised for later${
              p.attention ? `, ${p.attention.kind} underneath` : ''
            }; a click wakes it and brings it back${
              drags
                ? ', a drag onto a tile or a divider wakes it there, onto the strip wakes it as a tab'
                : onDragPane
                  ? '; dragging it into the view or onto the strip needs a writable pane'
                  : ''
            }`}
          >
            <AgentMark agent={describe(p).agent} />
            <Badge attention={p.attention} later />
            {p.attention && (
              <span className="mx-dim" data-testid="under-later">
                {' '}
                · {GLYPH[p.attention.kind]}
              </span>
            )}
            <span className="mx-tab-name">{tabName(p)}</span>
          </button>
        );
      })}
    </div>
  );
}
