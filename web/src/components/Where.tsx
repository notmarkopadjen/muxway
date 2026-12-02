import { useEffect, useRef } from 'react';
import { usePins } from '../api/colours';
import { colourOf } from '../term/colour';
import { shortPath } from '../term/projects';
import type { Where } from '../term/where';
import { ColourMark, colourStyle } from './Colour';

// Where the new pane starts: *here*, where the pane being split stands
// (its path, or `where it stands` when the client was never told it),
// then the directories the host is working in. A click, `Enter` or a
// row's number makes the pane there; `Esc` makes nothing. The rows are
// drawn like a group's heading in the list, so a directory looks the
// same wherever it is read.
export function WhereList({
  dirs,
  onPick,
  onClose,
}: {
  dirs: Where[];
  onPick: (dir: string) => void;
  onClose: () => void;
}) {
  const { pins } = usePins();
  const box = useRef<HTMLDivElement>(null);
  // The first row takes the focus, so the arrows and `Enter` work with
  // nothing else bound, and the list is reachable by keyboard alone.
  useEffect(() => {
    box.current?.querySelector<HTMLButtonElement>('button')?.focus();
  }, []);
  useEffect(() => {
    const away = (e: MouseEvent) => {
      if (!box.current?.contains(e.target as Node)) onClose();
    };
    document.addEventListener('mousedown', away);
    return () => document.removeEventListener('mousedown', away);
  }, [onClose]);
  // The page under the list has keys of its own (`+`, `d`, a letter that
  // picks a row): while the list is open they are this list's, so the
  // handler takes the event in the capture phase and stops it there.
  useEffect(() => {
    const onKey = (ev: KeyboardEvent) => {
      const t = ev.target as HTMLElement | null;
      if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
      if (t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA')) return;
      const rows = () =>
        Array.from(
          box.current?.querySelectorAll<HTMLButtonElement>('[data-testid="where-dir"]') ?? [],
        );
      const n = Number(ev.key);
      if (ev.key === 'Escape') {
        onClose();
      } else if (n >= 1 && n <= dirs.length) {
        onPick(dirs[n - 1].dir);
      } else if (ev.key === 'ArrowDown' || ev.key === 'ArrowUp') {
        const all = rows();
        const at = all.indexOf(document.activeElement as HTMLButtonElement);
        const next = ev.key === 'ArrowDown' ? at + 1 : at - 1;
        all[(next + all.length) % all.length]?.focus();
      } else {
        return;
      }
      ev.preventDefault();
      ev.stopPropagation();
    };
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, [dirs, onPick, onClose]);
  return (
    <div className="mx-where" data-testid="where" ref={box} role="menu">
      <div className="mx-where-head">+ pane in…</div>
      {dirs.map((w, i) => (
        <button
          key={w.dir}
          type="button"
          role="menuitem"
          className="mx-where-row"
          data-testid="where-dir"
          data-dir={w.dir}
          data-here={w.here ? '' : undefined}
          title={w.dir || 'where the pane being split stands'}
          onClick={() => onPick(w.dir)}
        >
          <span className="mx-where-n">{i + 1}</span>
          <ColourMark cwd={w.dir} fallback />
          {w.dir ? (
            <span className="mx-where-path" style={colourStyle(colourOf(w.dir, pins))}>
              {shortPath(w.dir)}
            </span>
          ) : (
            <span className="mx-where-path mx-dim">where it stands</span>
          )}
          {w.here && <span className="mx-where-here">here</span>}
        </button>
      ))}
      <button
        type="button"
        className="mx-where-esc"
        data-testid="where-esc"
        onClick={onClose}
        title="make no pane (Esc)"
      >
        esc
      </button>
    </div>
  );
}
