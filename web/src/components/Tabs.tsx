import { useEffect, useMemo, useRef, useState, type RefObject } from 'react';
import type { Pane } from '../api/types';
import { describe } from '../term/describe';
import { groupsOf, pullTogether, runs } from '../term/groups';
import { tabName, useLens } from '../term/lens';
import { inOrder } from '../term/order';
import { colourOf } from '../term/colour';
import { usePins } from '../api/colours';
import { LensMark } from './Lens';
import { AgentMark } from './PaneTitle';
import { colourStyle } from './Colour';
import { MailMark } from './TalkMark';
import { openMailWindow } from '../shell/mailwin';

// The strip: one tab per pane, painted with its state. Open tabs are
// bordered, the focused one thick and bold, a hidden one dimmed. With
// `reorder` a tab can be dragged along the strip: a mark shows on the
// nearer edge of the tab under the pointer, and the drop puts it there.
// `onDragPane` hears the tab's drag start and end, so the view can take
// the drop as a header's: onto a tile, or a divider.
// Panes that talk to each other sit side by side inside one frame, like
// a browser's tab group: a tab is drawn next to its group while the
// group lasts, and let go when the owner drags it out. The pull is
// drawn, never stored: only the owner's own drag or key calls `reorder`.
// Nothing moves under a pointer that holds a tab: from the press to the
// release, or the drag's end, the strip keeps the order it had.

// What the page asks of the strip as it is drawn: its order, for the
// keys that walk it, and one step of a tab along it.
export type Strip = {
  order: () => string[];
  step: (address: string, dir: 1 | -1) => void;
};

export function Tabs({
  panes,
  open,
  focused,
  hidden = [],
  addable = false,
  onTab,
  onZoom,
  reorder,
  onDragPane,
  incoming = null,
  onIncoming,
  canPark,
  along,
}: {
  panes: Pane[];
  open: string[];
  focused: string | null;
  hidden?: string[];
  addable?: boolean;
  onTab: (address: string, add: boolean) => void;
  onZoom?: (address: string) => void;
  reorder?: (dragged: string, before: string | null) => void;
  onDragPane?: (address: string | null) => void;
  incoming?: string | null;
  onIncoming?: (address: string, before: string | null) => void;
  canPark?: (address: string) => boolean;
  along?: RefObject<Strip | null>;
}) {
  const lens = useLens();
  const { pins } = usePins();
  const strip = useRef<HTMLDivElement>(null);
  const [dragging, setDragging] = useState<string | null>(null);
  const [mark, setMark] = useState<{ address: string; side: 'before' | 'after' } | null>(null);
  // The order held under a pressed tab, and whether a drag came of the press.
  const [held, setHeld] = useState<string[] | null>(null);
  const inDrag = useRef(false);
  const endDrag = () => {
    inDrag.current = false;
    setHeld(null);
    setDragging(null);
    setMark(null);
    onDragPane?.(null);
  };
  // What the mark is drawn for: a tab of the strip's own on its way
  // along it, or a tab of the minimised row coming in.
  const coming = onIncoming ? incoming : null;
  const moving = dragging ?? coming;
  useEffect(() => {
    if (!coming && !dragging) setMark(null);
  }, [coming, dragging]);
  // A dragged tab that left the strip under the drag (parked by its drop
  // on the row) may never hear its dragend.
  const gone = !!dragging && !panes.some((p) => p.address === dragging) && !open.includes(dragging);
  useEffect(() => {
    if (!gone) return;
    inDrag.current = false;
    setHeld(null);
    setDragging(null);
    setMark(null);
  }, [gone]);
  const holding = held !== null;
  useEffect(() => {
    if (!holding) return;
    let live = true;
    const up = () => {
      inDrag.current = false;
      setHeld(null);
    };
    // A drag takes the pointer away with a cancel and ends with dragend;
    // a cancel with no drag (a touch that scrolled) is a release.
    const cancel = () =>
      setTimeout(() => {
        if (live && !inDrag.current) setHeld(null);
      }, 250);
    window.addEventListener('pointerup', up);
    window.addEventListener('pointercancel', cancel);
    return () => {
      live = false;
      window.removeEventListener('pointerup', up);
      window.removeEventListener('pointercancel', cancel);
    };
  }, [holding]);
  useEffect(() => {
    strip.current
      ?.querySelector('[data-focused]')
      ?.scrollIntoView({ inline: 'nearest', block: 'nearest' });
  }, [focused, panes.length]);
  // The strip hides its scrollbar: the wheel moves it sideways, and ‹ ›
  // appear at its ends while there is more than fits. Keys: ] and [ with one tile.
  const [more, setMore] = useState(false);
  useEffect(() => {
    const el = strip.current;
    if (!el) return;
    const check = () => setMore(el.scrollWidth > el.clientWidth + 1);
    check();
    const ro = new ResizeObserver(check);
    ro.observe(el);
    for (const c of el.children) ro.observe(c);
    return () => ro.disconnect();
  }, [panes, open]);
  useEffect(() => {
    const el = strip.current;
    if (!el) return;
    const onWheel = (ev: WheelEvent) => {
      if (el.scrollWidth <= el.clientWidth) return;
      ev.preventDefault();
      el.scrollLeft += ev.deltaX + ev.deltaY;
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, []);
  const page = (dir: number) => {
    const el = strip.current;
    if (el) el.scrollBy({ left: (dir * el.clientWidth) / 2, behavior: 'smooth' });
  };
  const rows: { address: string; pane?: Pane }[] = panes.map((p) => ({
    address: p.address,
    pane: p,
  }));
  for (const a of open) if (!rows.some((r) => r.address === a)) rows.push({ address: a });
  // Groups drawn together; a tab dragged out of its frame stays out
  // until a newer message of its group arrives.
  const groups = useMemo(() => groupsOf(panes), [panes]);
  const [away, setAway] = useState<ReadonlyMap<string, number>>(new Map());
  const loose = new Set<string>();
  for (const [a, since] of away) {
    const p = panes.find((q) => q.address === a);
    if (p?.talk?.length && !p.talk.some((tp) => tp.at * 1000 > since)) loose.add(a);
  }
  const pulled = pullTogether(rows, groups, loose);
  const shown = held ? inOrder(pulled, held) : pulled;
  const after = (address: string) =>
    shown[shown.findIndex((r) => r.address === address) + 1]?.address ?? null;
  const dropped = (dragged: string, before: string | null) => {
    const g = groups.get(dragged);
    if (g !== undefined) {
      // Out of its frame: beside no member of its group any more.
      const rest = shown.filter((r) => r.address !== dragged).map((r) => r.address);
      const at = before === null ? rest.length : rest.indexOf(before);
      const beside = [rest[at - 1], rest[at]].filter((a) => a !== undefined);
      const out = !beside.some((a) => groups.get(a) === g);
      setAway((was) => {
        const now = new Map(was);
        if (out) now.set(dragged, Date.now());
        else now.delete(dragged);
        return now;
      });
    }
    reorder?.(dragged, before);
  };
  if (along)
    along.current = {
      order: () => shown.map((r) => r.address),
      step: (address, dir) => {
        const order = shown.map((r) => r.address);
        const i = order.indexOf(address);
        const j = i + dir;
        if (i < 0 || j < 0 || j >= order.length) return;
        dropped(address, dir > 0 ? (order[j + 1] ?? null) : order[j]);
      },
    };
  const tab = ({ address, pane }: { address: string; pane?: Pane }) => {
    const st = pane ? lens.status(pane) : 'quiet';
    const isOpen = open.includes(address);
    const isHidden = hidden.includes(address);
    return (
      <button
        key={address}
        type="button"
        className="mx-tab mx-painted"
        data-testid="tab"
        data-address={address}
        data-colour={colourOf(pane?.cwd, pins)}
        style={colourStyle(colourOf(pane?.cwd, pins))}
        data-open={isOpen ? '' : undefined}
        data-focused={address === focused ? '' : undefined}
        data-hidden={isHidden ? '' : undefined}
        data-state={st === 'quiet' ? undefined : st}
        data-group={groups.get(address)}
        data-dragging={dragging === address ? '' : undefined}
        data-drop={mark?.address === address ? mark.side : undefined}
        draggable={!!reorder}
        onPointerDown={reorder && (() => setHeld(shown.map((r) => r.address)))}
        onDragStart={
          reorder &&
          ((e) => {
            e.dataTransfer.setData('text/plain', '');
            e.dataTransfer.effectAllowed = 'move';
            inDrag.current = true;
            if (!held) setHeld(shown.map((r) => r.address));
            setDragging(address);
            onDragPane?.(address);
          })
        }
        onDragEnd={reorder && endDrag}
        onDragOver={
          reorder && moving
            ? (e) => {
                e.preventDefault();
                e.dataTransfer.dropEffect = 'move';
                const r = e.currentTarget.getBoundingClientRect();
                const side = e.clientX < r.left + r.width / 2 ? 'before' : 'after';
                if (mark?.address !== address || mark.side !== side) setMark({ address, side });
              }
            : undefined
        }
        onClick={(e) => onTab(address, e.shiftKey)}
        onDoubleClick={onZoom && (() => onZoom(address))}
        title={
          (isHidden
            ? `${address} · hidden here, click brings it back`
            : addable && !isOpen
              ? `${address} · Shift+click opens it beside`
              : address) +
          (reorder
            ? onDragPane
              ? ' · drag along the strip to reorder, onto a tile to lay it out there' +
                (canPark
                  ? canPark(address)
                    ? ', onto the minimised row to park it'
                    : '; parking it by a drag needs a writable pane on a host that parks'
                  : '')
              : ' · drag along the strip to reorder'
            : '') +
          (pane?.cwd ? `\n${pane.cwd}` : '')
        }
      >
        {pane && <AgentMark agent={describe(pane).agent} />}
        {st !== 'quiet' && <LensMark status={st} attention={pane?.attention} />}
        <span className="mx-tab-name">
          {pane ? tabName(pane) : address.split('/').slice(1).join('/')}
        </span>
        {pane?.mail && (
          <MailMark unread={pane.mail.unread} onClick={() => openMailWindow({ address })} />
        )}
      </button>
    );
  };
  return (
    <div className="mx-strip">
      {more && (
        <button
          type="button"
          className="mx-strip-end"
          onClick={() => page(-1)}
          title="earlier tabs ([ shows the previous pane in a single tile)"
          data-testid="tabs-prev"
        >
          ‹
        </button>
      )}
      <div
        className="mx-tabs"
        ref={strip}
        data-testid="tabs"
        onDragOver={
          reorder && moving
            ? (e) => {
                // The space after the last tab: the drop goes last.
                if (e.target !== e.currentTarget) return;
                e.preventDefault();
                const last = shown[shown.length - 1];
                if (last) setMark({ address: last.address, side: 'after' });
              }
            : undefined
        }
        onDrop={
          reorder && moving
            ? (e) => {
                e.preventDefault();
                const before = !mark
                  ? null
                  : mark.side === 'before'
                    ? mark.address
                    : after(mark.address);
                if (dragging) {
                  if (mark) dropped(dragging, before);
                  endDrag();
                } else if (coming) {
                  // A tab of the minimised row: woken, and a tab here.
                  setMark(null);
                  onIncoming?.(coming, before);
                }
              }
            : undefined
        }
        onDragLeave={(e) => {
          if (!strip.current?.contains(e.relatedTarget as Node | null)) setMark(null);
        }}
      >
        {runs(shown, groups).map((run, i) =>
          run.group === undefined ? (
            run.rows.map(tab)
          ) : (
            <div
              key={`g${run.group}-${i}`}
              className="mx-tab-group"
              data-testid="tab-group"
              data-group={run.group}
              title="these panes talk to each other"
            >
              {run.rows.map(tab)}
            </div>
          ),
        )}
      </div>
      {more && (
        <button
          type="button"
          className="mx-strip-end"
          onClick={() => page(1)}
          title="later tabs (] shows the next pane in a single tile)"
          data-testid="tabs-next"
        >
          ›
        </button>
      )}
    </div>
  );
}
