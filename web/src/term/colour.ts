// A pane takes a colour from the directory it runs in, worked out from
// the path alone: FNV-1a over the path's UTF-8 bytes, 32 bit, one
// trailing slash removed unless the path is the root, the entry
// `hash mod 12` of the table below. Nothing is stored for it, so two
// clients that never met agree. The formula and the table are the
// public contract: docs/ui-guideline.md §1.5 writes them down with the
// same worked examples the tests check, and internal/colour holds the
// hub's copy.

// The table, in the order the index runs. The band from red to
// red-orange is left out on purpose: the talk hue means two panes
// chained and the alert red means an error.
export const COLOURS = [
  'gold',
  'lemon',
  'lime',
  'green',
  'mint',
  'cyan',
  'azure',
  'blue',
  'violet',
  'magenta',
  'pink',
  'tan',
] as const;

export type ColourName = (typeof COLOURS)[number];
// What a pin may say: one of the table's names, or no colour at all on a
// directory the formula would colour.
export type Pin = ColourName | 'none';

export function normalise(path: string): string {
  return path.length > 1 && path.endsWith('/') ? path.slice(0, -1) : path;
}

// FNV-1a, 32 bit, over the normalised path's UTF-8 bytes.
export function hash(path: string): number {
  let h = 2166136261;
  for (const b of new TextEncoder().encode(normalise(path))) {
    h ^= b;
    h = Math.imul(h, 16777619) >>> 0;
  }
  return h >>> 0;
}

export function indexOfPath(path: string): number {
  return hash(path) % COLOURS.length;
}

// The colour a path falls on by the formula alone.
export function colourOfPath(path: string): ColourName {
  return COLOURS[indexOfPath(path)];
}

export function isColour(name: string): name is ColourName {
  return (COLOURS as readonly string[]).includes(name);
}

// The map the owner pinned by hand, by exact path: it is how two
// directories are made to match, never a prefix rule.
export type Pins = Record<string, string>;

// The colour a directory carries: the pin, else the formula; nothing for
// a pane with no directory, and nothing where the pin says `none`.
export function colourOf(path: string | undefined, pins?: Pins): ColourName | undefined {
  if (!path) return undefined;
  const pinned = pins?.[normalise(path)] ?? pins?.[path];
  if (pinned === 'none') return undefined;
  if (pinned && isColour(pinned)) return pinned;
  return colourOfPath(path);
}

// The CSS variable a colour is drawn with; the page defines one per
// entry per theme.
export function colourVar(name: ColourName | undefined): string | undefined {
  return name ? `var(--mx-dir-${name})` : undefined;
}
