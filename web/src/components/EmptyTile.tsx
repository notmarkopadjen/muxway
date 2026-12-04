import { useLayoutEffect, useState } from 'react';
import { usePins } from '../api/colours';
import { colourOf } from '../term/colour';
import { shortPath } from '../term/projects';
import { lastStarter, noteStarter, SHELL_KEY, type Starter } from '../term/starters';
import type { Where } from '../term/where';
import { ColourMark, colourStyle } from './Colour';
import { AgentMark, ShellMark } from './PaneTitle';

// A new pane before it is one: `+ pane` puts this tile where the pane
// will stand, and nothing runs on the host yet. In its middle the tile
// asks where the pane starts — *here*, where the pane being split
// stands; the directories the host is working in and the ones this
// browser picked lately, each drawn as a folder with the path it leads
// to; and last, a little apart, home. A click, a row's number (`0` for
// home) or `Enter` on the row the arrows stand on starts the pane there,
// in this tile's place. `Esc` and `×` take the tile away, and nothing
// was made.
//
// On a host that names its starters the tile says a second thing to the
// left of the first: what the pane begins with. A card each for a shell
// and for the AI CLIs, the ones the host has not got set back and dead.
// One card is chosen, and stays chosen: a click on a card or its letter
// chooses it and makes nothing, the browser remembers it for the next
// tile, and every way of picking a row starts the pane there with what
// the chosen card names.
export function EmptyTile({
  host,
  entries,
  starters,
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
  // What the pane may begin with; undefined on a host that names none,
  // and the tile asks where alone.
  starters?: (Starter & { on: boolean })[];
  focused: boolean;
  several: boolean;
  // The pick is with the host: the tile waits and takes no other.
  busy: boolean;
  // Why the host made no pane, said under the list; the tile stays.
  refused?: string;
  style?: React.CSSProperties;
  onFocus: () => void;
  onPick: (w: Where, start?: string) => void;
  onClose: () => void;
}) {
  const { pins } = usePins();
  const dirs = entries.filter((w) => !w.home);
  const home = entries.find((w) => w.home);
  const rows = home ? [...dirs, home] : dirs;
  // The row the arrows stand on.
  const [cursor, setCursor] = useState(0);
  const at = Math.min(cursor, rows.length - 1);
  // What the pane begins with: the card chosen here, and before any was,
  // the one this browser chose last. A CLI this host has not got falls
  // back to the shell, which is the empty word.
  const [chosen, setChosen] = useState(lastStarter);
  const what = starters?.some((s) => s.on && s.word === chosen) ? chosen : '';
  const choose = (word: string) => {
    setChosen(word);
    noteStarter(word);
  };
  const pick = (w: Where) => onPick(w, what || undefined);
  // While the tile has the focus the keys are its own: the page under it
  // has a meaning for most of them (`x` closes a tile, a digit focuses
  // one), so the handler takes them in the capture phase and none goes
  // further. A chord is left alone: it moves between panes. The handler
  // is there as soon as the tile is: a key pressed the moment it shows
  // is the tile's, not the page's.
  useLayoutEffect(() => {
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
      const key = ev.key.toLowerCase();
      if (ev.key === '0' && home) pick(home);
      else if (/^[1-9]$/.test(ev.key) && n <= dirs.length) pick(dirs[n - 1]);
      else if (ev.key === 'ArrowDown') setCursor((at + 1) % rows.length);
      else if (ev.key === 'ArrowUp') setCursor((at - 1 + rows.length) % rows.length);
      else if (ev.key === 'Enter') pick(rows[at]);
      else if (starters && key === SHELL_KEY) choose('');
      else {
        const s = starters?.find((x) => x.on && x.key === key);
        if (s) choose(s.word);
      }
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
        pick(w);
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
        <div className="mx-empty-pick" data-starters={starters ? '' : undefined}>
          {starters && (
            <div className="mx-empty-what" data-testid="empty-starters">
              <div className="mx-empty-label">start</div>
              <div
                className="mx-empty-cards"
                role="radiogroup"
                aria-label="what the pane begins with"
              >
                <button
                  type="button"
                  role="radio"
                  aria-checked={what === ''}
                  className="mx-empty-card"
                  data-testid="empty-start"
                  data-start=""
                  data-on={what === '' ? '' : undefined}
                  disabled={busy}
                  title={`a shell (${SHELL_KEY})`}
                  onClick={(e) => {
                    e.stopPropagation();
                    choose('');
                  }}
                >
                  <span className="mx-empty-key">{SHELL_KEY}</span>
                  <ShellMark />
                  <span className="mx-empty-name">shell</span>
                </button>
                {starters.map((s) => (
                  <button
                    key={s.word}
                    type="button"
                    role="radio"
                    aria-checked={what === s.word}
                    className="mx-empty-card"
                    data-testid="empty-start"
                    data-start={s.word}
                    data-on={what === s.word ? '' : undefined}
                    data-off={s.on ? undefined : ''}
                    disabled={busy || !s.on}
                    title={s.on ? `${s.name} (${s.key})` : `${s.name} is not installed on ${host}`}
                    onClick={(e) => {
                      e.stopPropagation();
                      choose(s.word);
                    }}
                  >
                    <span className="mx-empty-key">{s.on ? s.key : ''}</span>
                    <AgentMark agent={s.agent} />
                    <span className="mx-empty-name">{s.name}</span>
                  </button>
                ))}
              </div>
            </div>
          )}
          <div className="mx-empty-list">
            {starters && <div className="mx-empty-label">where</div>}
            <div className="mx-empty-dirs">
              {dirs.map((w, i) => row(w, i, i < 9 ? String(i + 1) : ''))}
            </div>
            {home && <div className="mx-empty-home">{row(home, dirs.length, '0')}</div>}
            <div className="mx-empty-foot" data-testid="empty-foot" aria-live="polite">
              {busy ? (
                <span className="mx-dim">starting…</span>
              ) : refused ? (
                <span className="mx-bad" data-testid="empty-refused">
                  {refused}
                </span>
              ) : (
                <span className="mx-dim">
                  {starters ? '↑↓ ↵ where · a letter chooses what · esc' : 'esc'}
                </span>
              )}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
