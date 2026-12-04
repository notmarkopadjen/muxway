import { useEffect, useState } from 'react';
import { usePins } from '../api/colours';
import { colourOf } from '../term/colour';
import { shortPath } from '../term/projects';
import type { Where } from '../term/where';
import { ColourMark, colourStyle } from './Colour';

// A new pane before it is one: `+ pane` puts this tile where the pane
// will stand, and nothing runs on the host yet. In its middle the tile
// asks where the pane starts — *here*, where the pane being split
// stands; the directories the host is working in and the ones this
// browser picked lately, each drawn as a folder with the path it leads
// to; and last, a little apart, home. A click, a row's number (`0` for
// home) or `Enter` on the row the arrows stand on starts the pane there,
// in this tile's place. `Esc` and `×` take the tile away, and nothing
// was made.
export function EmptyTile({
  host,
  entries,
  focused,
  several,
  busy,
  refused,
  style,
  onFocus,
  onPick,
  onClose,
}: {
  host: string;
  entries: Where[];
  focused: boolean;
  several: boolean;
  // The pick is with the host: the tile waits and takes no other.
  busy: boolean;
  // Why the host made no pane, said under the list; the tile stays.
  refused?: string;
  style?: React.CSSProperties;
  onFocus: () => void;
  onPick: (w: Where) => void;
  onClose: () => void;
}) {
  const { pins } = usePins();
  const dirs = entries.filter((w) => !w.home);
  const home = entries.find((w) => w.home);
  const rows = home ? [...dirs, home] : dirs;
  // The row the arrows stand on.
  const [cursor, setCursor] = useState(0);
  const at = Math.min(cursor, rows.length - 1);
  // While the tile has the focus the keys are its own: the page under it
  // has a meaning for most of them (`x` closes a tile, a digit focuses
  // one), so the handler takes them in the capture phase and none goes
  // further. A chord is left alone: it moves between panes.
  useEffect(() => {
    if (!focused) return;
    const onKey = (ev: KeyboardEvent) => {
      const t = ev.target as HTMLElement | null;
      if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
      if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA')) return;
      // `+` is the add menu's, which gives this tile the focus again.
      if (ev.key === '+') return;
      ev.preventDefault();
      ev.stopImmediatePropagation();
      if (ev.key === 'Escape') return onClose();
      if (busy || !rows.length) return;
      const n = Number(ev.key);
      if (ev.key === '0' && home) onPick(home);
      else if (/^[1-9]$/.test(ev.key) && n <= dirs.length) onPick(dirs[n - 1]);
      else if (ev.key === 'ArrowDown') setCursor((at + 1) % rows.length);
      else if (ev.key === 'ArrowUp') setCursor((at - 1 + rows.length) % rows.length);
      else if (ev.key === 'Enter') onPick(rows[at]);
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  });
  const row = (w: Where, i: number, key: string) => (
    <button
      key={w.home ? '~' : w.dir}
      type="button"
      role="menuitem"
      className="mx-empty-row"
      data-testid={w.home ? 'empty-home' : 'empty-dir'}
      data-dir={w.home ? undefined : w.dir}
      data-here={w.here ? '' : undefined}
      data-cursor={focused && i === at ? '' : undefined}
      disabled={busy}
      title={
        w.home ? `the home directory on ${host}` : w.dir || 'where the pane being split stands'
      }
      onMouseEnter={() => setCursor(i)}
      onClick={(e) => {
        e.stopPropagation();
        onPick(w);
      }}
    >
      <span className="mx-empty-n">{key}</span>
      <ColourMark cwd={w.dir} fallback />
      {w.home ? (
        <span className="mx-empty-path">
          ~ <span className="mx-dim">home</span>
        </span>
      ) : w.dir ? (
        <span className="mx-empty-path" style={colourStyle(colourOf(w.dir, pins))}>
          {shortPath(w.dir)}
        </span>
      ) : (
        <span className="mx-empty-path mx-dim">where it stands</span>
      )}
      {w.here && <span className="mx-empty-here">here</span>}
    </button>
  );
  return (
    <div
      className="mx-tile mx-empty-tile"
      data-testid="empty-tile"
      data-several={several ? '' : undefined}
      data-focused={focused ? '' : undefined}
      data-busy={busy ? '' : undefined}
      style={style}
      onMouseDown={onFocus}
    >
      <div className="mx-tile-head">
        <span className="mx-title-name">new pane</span>
        <span className="mx-dim">{host}</span>
        <span className="mx-empty-fill" />
        <button
          type="button"
          data-testid="empty-close"
          title="no new pane (Esc)"
          aria-label="no new pane"
          onClick={(e) => {
            e.stopPropagation();
            onClose();
          }}
        >
          ×
        </button>
      </div>
      <div className="mx-empty-body" role="menu" aria-label="where the new pane starts">
        <div className="mx-empty-list">
          <div className="mx-empty-dirs">{dirs.map((w, i) => row(w, i, String(i + 1)))}</div>
          {home && <div className="mx-empty-home">{row(home, dirs.length, '0')}</div>}
          <div className="mx-empty-foot" data-testid="empty-foot" aria-live="polite">
            {busy ? (
              <span className="mx-dim">starting…</span>
            ) : refused ? (
              <span className="mx-bad" data-testid="empty-refused">
                {refused}
              </span>
            ) : (
              <span className="mx-dim">esc</span>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
