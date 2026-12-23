import { useEffect, useRef, useState } from 'react';
import { pinColour, usePins } from '../api/colours';
import { COLOURS, colourOf, colourVar, normalise, type ColourName, type Pin } from '../term/colour';

// The directory's mark: a block of its colour, before a tab's name, a
// parked chip's and a row's directory. It is never the only sign of
// anything — the name is still the name — and a pane without a
// directory draws nothing at all.
export function ColourMark({
  cwd,
  title,
  fallback,
}: {
  cwd?: string;
  title?: string;
  // On a row of the list the mark is also what the pick hangs on, so it
  // is drawn dim where there is no colour; everywhere else it is drawn
  // only when there is one.
  fallback?: boolean;
}) {
  const { pins } = usePins();
  const name = colourOf(cwd, pins);
  if (!name && !fallback) return null;
  return (
    <span
      className={name ? 'mx-dir-mark' : 'mx-dir-mark mx-dim'}
      data-testid="colour-mark"
      data-colour={name ?? 'none'}
      style={name ? { color: colourVar(name) } : undefined}
      title={title ?? cwd}
      aria-hidden="true"
    >
      ▌
    </span>
  );
}

// The colour of a directory as a style, for a header's left edge and a
// row's mark: the variable the stylesheet draws with, or nothing.
export function colourStyle(name: ColourName | undefined): React.CSSProperties | undefined {
  return name ? ({ ['--mx-dir' as string]: colourVar(name) } as React.CSSProperties) : undefined;
}

// The pick, under a row of the list, for that row's directory: the twelve entries by name, each in
// its hue, *as the path says* (the pin taken away) and *no colour*. The
// whole map goes to the hub with the revision it was read at.
export function ColourPick({ dir, onClose }: { dir: string; onClose: () => void }) {
  const { pins } = usePins();
  const path = normalise(dir);
  const pinned = pins[path];
  const [why, setWhy] = useState('');
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => {
    box.current?.querySelector<HTMLButtonElement>('button')?.focus();
  }, []);
  const set = async (pin: Pin | undefined) => {
    try {
      await pinColour(path, pin);
      onClose();
    } catch {
      setWhy('refused');
    }
  };
  return (
    <div
      className="mx-colour-pick"
      data-testid="colour-pick"
      ref={box}
      role="menu"
      onClick={(e) => e.stopPropagation()}
      onKeyDown={(e) => {
        if (e.key === 'Escape') {
          e.stopPropagation();
          onClose();
        }
      }}
    >
      <div className="mx-dim mx-colour-path" title={dir}>
        {dir}
      </div>
      {COLOURS.map((c) => (
        <button
          key={c}
          type="button"
          className="mx-colour-swatch"
          data-testid={`colour-${c}`}
          data-chosen={pinned === c ? '' : undefined}
          style={{ color: colourVar(c) }}
          onClick={() => void set(c)}
        >
          ▌ {c}
          {pinned === c ? ' ·' : ''}
        </button>
      ))}
      <button
        type="button"
        className="mx-colour-swatch mx-dim"
        data-testid="colour-formula"
        data-chosen={pinned === undefined ? '' : undefined}
        onClick={() => void set(undefined)}
      >
        as the path says
      </button>
      <button
        type="button"
        className="mx-colour-swatch mx-dim"
        data-testid="colour-none"
        data-chosen={pinned === 'none' ? '' : undefined}
        onClick={() => void set('none')}
      >
        no colour
      </button>
      {why && (
        <span className="mx-bad" data-testid="colour-error">
          {why}
        </span>
      )}
    </div>
  );
}
