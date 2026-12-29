import { checksum, fractions, parseLayout, type Node } from './layout';

// Tiles: one to eight panes on one screen in the arrangements the Android
// client has (it shows the first four of a wider desk). The arrangement
// is the browser's own and never reaches the host. Addresses travel in
// the route, comma separated.

export const MAX_TILES = 8;

// A pane's address, with the hub's name before `~` for a pane of another hub.
export const ADDRESS = /^([a-z0-9-]{1,32}~)?[A-Za-z0-9][A-Za-z0-9_-]*(\/[A-Za-z0-9._@-]+){2,3}$/;

// What a board kept in this browser held, for a bookmark of one: its
// panes, up to eight, as tiles. The board itself is gone with this read.
export function boardPanes(name: string): string[] {
  const key = `mx-board:${name}`;
  let out: string[] = [];
  try {
    const walk = (n: unknown): string[] => {
      if (!n || typeof n !== 'object') return [];
      const o = n as { id?: unknown; children?: unknown };
      if (typeof o.id === 'string') return [o.id];
      return Array.isArray(o.children) ? o.children.flatMap(walk) : [];
    };
    const raw = localStorage.getItem(key);
    const ids = raw ? walk((JSON.parse(raw) as { layout?: unknown }).layout) : [];
    out = [...new Set(ids)].filter((a) => ADDRESS.test(a) && !a.includes('..')).slice(0, MAX_TILES);
    localStorage.removeItem(key);
  } catch {
    /* storage off */
  }
  return out;
}

export type Arrangement = 'row' | 'column' | 'grid' | 'main-left' | 'main-top';
// What the tiles are laid out by: a preset, or a tree the person made by
// dropping a header onto a tile's edge.
export type Layout = Arrangement | 'custom';

// Two panes split one way or the other; three and more add a main pane
// and, from four, a grid of two rows, the odd tile in the top one.
export function options(n: number): Arrangement[] {
  if (n <= 2) return ['row', 'column'];
  if (n === 3) return ['row', 'column', 'main-left', 'main-top'];
  return ['row', 'column', 'grid', 'main-left', 'main-top'];
}

export function next(a: Layout, n: number): Arrangement {
  const all = options(n);
  if (a === 'custom') return all[0];
  return all[(all.indexOf(a) + 1) % all.length] ?? all[0];
}

export function defaultFor(wide: boolean): Arrangement {
  return wide ? 'row' : 'column';
}

// What the arrangement button opens from one tile: the strip's panes, or,
// past the cap, that many along the strip from the pane shown, coming
// round past the end as the next-pane key does. Always in the strip's
// order, and the pane shown is always one of them.
export function laidOut(strip: string[], from: string, max = MAX_TILES): string[] {
  const all = strip.includes(from) ? strip : [from, ...strip];
  if (all.length <= max) return all;
  const at = all.indexOf(from);
  const taken = new Set<string>();
  for (let i = 0; i < max; i++) taken.add(all[(at + i) % all.length]);
  return all.filter((a) => taken.has(a));
}

// The tree of splits for an arrangement; leaves are tile indexes. Each
// split has a key its weights are kept under.
export type TileNode = number | { kind: 'h' | 'v'; key: string; children: TileNode[] };

export function tree(n: number, a: Arrangement): TileNode {
  const all = Array.from({ length: n }, (_, i) => i);
  if (n === 1) return 0;
  switch (a) {
    case 'row':
      return { kind: 'h', key: 'main', children: all };
    case 'column':
      return { kind: 'v', key: 'main', children: all };
    case 'main-left':
      return {
        kind: 'h',
        key: 'main',
        children: [0, { kind: 'v', key: 'rest', children: all.slice(1) }],
      };
    case 'main-top':
      return {
        kind: 'v',
        key: 'main',
        children: [0, { kind: 'h', key: 'rest', children: all.slice(1) }],
      };
    case 'grid': {
      const half = Math.ceil(n / 2);
      return {
        kind: 'v',
        key: 'main',
        children: [
          { kind: 'h', key: 'top', children: all.slice(0, half) },
          { kind: 'h', key: 'rest', children: all.slice(half) },
        ],
      };
    }
  }
}

export type Weights = Record<string, number[]>;

export type Zone = 'swap' | 'top' | 'bottom' | 'left' | 'right';

// Where on a tile a dragged header lands: its middle swaps the two, a part
// near an edge splits the tile's place that way.
export function zoneAt(x: number, y: number): Zone {
  if (x > 1 / 3 && x < 2 / 3 && y > 1 / 3 && y < 2 / 3) return 'swap';
  const edges: [Zone, number][] = [
    ['top', y],
    ['bottom', 1 - y],
    ['left', x],
    ['right', 1 - x],
  ];
  return edges.reduce((a, b) => (b[1] < a[1] ? b : a))[0];
}

// Keys by place in the tree, so a made tree's weights have names.
function relabel(node: TileNode, key = 'r'): TileNode {
  if (typeof node === 'number') return node;
  return { ...node, key, children: node.children.map((c, i) => relabel(c, `${key}.${i}`)) };
}

// Takes leaf `at` out; a split left with one child gives way to it, and one
// that runs the same way as its parent joins it.
function without(node: TileNode, at: number): TileNode | null {
  if (typeof node === 'number') return node === at ? null : node;
  const kept = node.children.map((c) => without(c, at)).filter((c): c is TileNode => c !== null);
  if (!kept.length) return null;
  if (kept.length === 1) return kept[0];
  const flat = kept.flatMap((c) =>
    typeof c !== 'number' && c.kind === node.kind ? c.children : [c],
  );
  return { ...node, children: flat };
}

// Drops tile `from` onto an edge of tile `to`: `to`'s place splits, the
// dragged tile on the side of that edge; its old place closes up.
export function dropOn(
  node: TileNode,
  from: number,
  to: number,
  zone: Exclude<Zone, 'swap'>,
): TileNode {
  if (from === to) return node;
  const rest = without(node, from) ?? to;
  const kind = zone === 'top' || zone === 'bottom' ? 'v' : 'h';
  const first = zone === 'top' || zone === 'left';
  const put = (n: TileNode): TileNode => {
    if (typeof n === 'number')
      return n === to ? { kind, key: '', children: first ? [from, to] : [to, from] } : n;
    return { ...n, children: n.children.map(put) };
  };
  return relabel(flatten(put(rest)));
}

// A split inside one that runs the same way joins it.
function flatten(node: TileNode): TileNode {
  if (typeof node === 'number') return node;
  const children = node.children
    .map(flatten)
    .flatMap((c) => (typeof c !== 'number' && c.kind === node.kind ? c.children : [c]));
  return { ...node, children };
}

// Takes tile `at` out of a tree for good: the tiles after it move up one.
export function prune(node: TileNode, at: number): TileNode {
  const shift = (n: TileNode): TileNode =>
    typeof n === 'number' ? (n > at ? n - 1 : n) : { ...n, children: n.children.map(shift) };
  return relabel(shift(without(node, at) ?? 0));
}

export const FLOOR = 0.15;
// The host's floor for a pane: an exact layout never asks for less.
export const FLOOR_COLS = 20;
export const FLOOR_ROWS = 5;

export function equal(n: number): number[] {
  return Array(n).fill(1 / n) as number[];
}

// Moves `delta` of the whole between children k and k+1, keeping each at
// least the floor.
export function drag(weights: number[], k: number, delta: number): number[] {
  const w = [...weights];
  if (k < 0 || k + 1 >= w.length) return w;
  const move = Math.max(-(w[k] - FLOOR), Math.min(w[k + 1] - FLOOR, delta));
  w[k] += move;
  w[k + 1] -= move;
  return w;
}

export function swap(addresses: string[], a: string, b: string): string[] {
  const i = addresses.indexOf(a);
  const j = addresses.indexOf(b);
  if (i < 0 || j < 0 || i === j) return addresses;
  const out = [...addresses];
  out[i] = b;
  out[j] = a;
  return out;
}

export function replace(addresses: string[], at: number, address: string): string[] {
  if (addresses.includes(address)) return addresses;
  return addresses.map((a, i) => (i === at ? address : a));
}

export function close(addresses: string[], address: string): string[] {
  if (addresses.length <= 1) return addresses;
  return addresses.filter((a) => a !== address);
}

// The route's splat: addresses joined with commas, each well formed, at
// most eight, none twice.
export function parseRoute(splat: string): { addresses: string[] } | { error: string } {
  const parts = splat.split(',').filter(Boolean);
  if (!parts.length) return { error: 'no pane named' };
  if (parts.length > MAX_TILES) return { error: `up to ${MAX_TILES} panes side by side` };
  for (const p of parts)
    if (!ADDRESS.test(p) || p.includes('..')) return { error: 'not a pane address' };
  if (new Set(parts).size !== parts.length) return { error: 'a pane named twice' };
  return { addresses: parts };
}

export function routeFor(addresses: string[]): string {
  return addresses.join(',');
}

// The tiles' arrangement as a tmux layout for their window, when the open
// tiles are all of its panes: each split hands its children a thousand
// units in the weights' proportions, and the host scales it to the window.
export function tilesLayout(node: TileNode, weights: Weights, ids: string[]): string {
  const cell = (n: TileNode, w: number, h: number): string => {
    if (typeof n === 'number') return `${w}x${h},0,0,${ids[n].replace(/^%/, '')}`;
    const f = weights[n.key] ?? equal(n.children.length);
    const parts = n.children.map((c, i) => {
      const size = Math.max(1, Math.round(f[i] * 1000));
      return n.kind === 'h' ? cell(c, size, h) : cell(c, w, size);
    });
    return `${w}x${h},0,0${n.kind === 'h' ? '{' : '['}${parts.join(',')}${n.kind === 'h' ? '}' : ']'}`;
  };
  const body = cell(node, 1000, 1000);
  return `${checksum(body)},${body}`;
}

// Shares of a split taken from the host. Children within a cell of one
// another are equal shares: the host could not split its cells more
// evenly, and a 50/49 carried over as 0.505 would come back as 66/64 at
// a wider size when the tiles are sized exactly.
function evenShares(s: Extract<Node, { kind: 'h' | 'v' }>): number[] {
  const sizes = s.children.map((c) => (s.kind === 'h' ? c.w : c.h));
  if (Math.max(...sizes) - Math.min(...sizes) <= 1) return sizes.map(() => 1 / sizes.length);
  return fractions(s);
}

// The host's layout of a window as the tiles' tree, when the tiles are
// its panes: `ids` are the tiles' pane ids. Null when it names another pane.
export function fromHost(
  layout: string,
  ids: string[],
): { node: TileNode; weights: Weights } | null {
  let root: Node;
  try {
    root = parseLayout(layout);
  } catch {
    return null;
  }
  const weights: Weights = {};
  const walk = (n: Node, key: string): TileNode | null => {
    if (n.kind === 'pane') {
      const at = ids.indexOf(n.id);
      return at < 0 ? null : at;
    }
    const children = n.children.map((c, i) => walk(c, `${key}.${i}`));
    if (children.some((c) => c === null)) return null;
    weights[key] = evenShares(n);
    return { kind: n.kind, key, children: children as TileNode[] };
  };
  const node = walk(root, 'r');
  return node === null ? null : { node, weights };
}

// Same splits with the same tiles in the same places, shares aside.
export function sameTree(a: TileNode, b: TileNode): boolean {
  if (typeof a === 'number' || typeof b === 'number') return a === b;
  return (
    a.kind === b.kind &&
    a.children.length === b.children.length &&
    a.children.every((c, i) => sameTree(c, b.children[i]))
  );
}

// Whether every split of `node` has shares within `by` of the other's.
export function nearWeights(node: TileNode, a: Weights, b: Weights, by: number): boolean {
  if (typeof node === 'number') return true;
  const n = node.children.length;
  const wa = a[node.key] ?? equal(n);
  const wb = b[node.key] ?? equal(n);
  return (
    wa.every((w, i) => Math.abs(w - (wb[i] ?? 0)) <= by) &&
    node.children.every((c) => nearWeights(c, a, b, by))
  );
}

// Lays tile `at` across the place of the split keyed `key`: its old place
// closes up, and the split's place is wrapped in a split of kind `wrap`
// with the tile first or last. Wrapped stacked ('v'), the tile takes the
// place's whole width; side by side ('h'), its whole height.
export function across(
  node: TileNode,
  at: number,
  key: string,
  wrap: 'h' | 'v',
  first: boolean,
): TileNode {
  const gone = -1;
  const mark = (n: TileNode): TileNode =>
    typeof n === 'number' ? (n === at ? gone : n) : { ...n, children: n.children.map(mark) };
  let found = false;
  const put = (n: TileNode): TileNode => {
    if (typeof n === 'number') return n;
    if (n.key === key && !found) {
      found = true;
      const rest = without(n, gone) ?? n;
      return { kind: wrap, key: '', children: first ? [at, rest] : [rest, at] };
    }
    return { ...n, children: n.children.map(put) };
  };
  const made = put(mark(node));
  if (!found) return node;
  return relabel(flatten(without(made, gone) ?? at));
}

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

// Where each tile is in the area, in fractions of it.
export function rects(node: TileNode, weights: Weights): Map<number, Rect> {
  const out = new Map<number, Rect>();
  const walk = (n: TileNode, r: Rect) => {
    if (typeof n === 'number') {
      out.set(n, r);
      return;
    }
    const f = weights[n.key] ?? equal(n.children.length);
    let at = 0;
    n.children.forEach((c, i) => {
      walk(
        c,
        n.kind === 'h'
          ? { x: r.x + at * r.w, y: r.y, w: f[i] * r.w, h: r.h }
          : { x: r.x, y: r.y + at * r.h, w: r.w, h: f[i] * r.h },
      );
      at += f[i];
    });
  };
  walk(node, { x: 0, y: 0, w: 1, h: 1 });
  return out;
}

// The root split's key, for laying a tile across the whole view.
export function rootKey(node: TileNode): string | null {
  return typeof node === 'number' ? null : node.key;
}

// The tiles along the bottom of the view: every tile of a row, the last
// of a stack. Height the input line took is theirs to measure back.
export function bottomLeaves(node: TileNode): number[] {
  if (typeof node === 'number') return [node];
  if (node.kind === 'h') return node.children.flatMap(bottomLeaves);
  return bottomLeaves(node.children[node.children.length - 1]);
}

// Whole shares of `total` in the proportions of `wants`, summing to it.
function shares(wants: number[], total: number): number[] {
  const sum = wants.reduce((s, w) => s + w, 0) || 1;
  const out = wants.map((w) => Math.max(1, Math.floor((w * total) / sum)));
  let left = total - out.reduce((s, w) => s + w, 0);
  for (let i = 0; left > 0; i = (i + 1) % out.length, left--) out[i]++;
  for (let i = 0; left < 0 && i < out.length; i++)
    if (out[i] > 1) {
      out[i]--;
      left++;
    }
  return out;
}

// The tiles' arrangement as an exact tmux layout of their window: each
// pane as many cells as its tile's screen holds. A split side by side is
// as wide as its children together with a divider between each two, and
// as tall as the shortest of them; stacked, as tall as its children
// together and as wide as the narrowest. So no pane is given rows its
// tile cannot show: the tiles of a stack lose a header each, and a tile
// across from them keeps that much spare. The window's size is the
// root's.
export function exactLayout(
  node: TileNode,
  sizes: { cols: number; rows: number }[],
  ids: string[],
): { cols: number; rows: number; layout: string } {
  const { cols, rows, layout } = exactCells(node, sizes, ids);
  return { cols, rows, layout };
}

type Size = { cols: number; rows: number };

// The exact layout with what each leaf was given, by leaf.
function exactCells(
  node: TileNode,
  sizes: Size[],
  ids: string[],
): Size & { layout: string; given: Map<number, Size> } {
  const given = new Map<number, Size>();
  const natural = (n: TileNode): Size => {
    if (typeof n === 'number')
      return {
        cols: Math.max(FLOOR_COLS, sizes[n].cols),
        rows: Math.max(FLOOR_ROWS, sizes[n].rows),
      };
    const kids = n.children.map(natural);
    const gaps = kids.length - 1;
    return n.kind === 'h'
      ? {
          cols: kids.reduce((s, k) => s + k.cols, 0) + gaps,
          rows: Math.min(...kids.map((k) => k.rows)),
        }
      : {
          cols: Math.min(...kids.map((k) => k.cols)),
          rows: kids.reduce((s, k) => s + k.rows, 0) + gaps,
        };
  };
  const cell = (n: TileNode, w: number, h: number): string => {
    if (typeof n === 'number') {
      given.set(n, { cols: w, rows: h });
      return `${w}x${h},0,0,${ids[n].replace(/^%/, '')}`;
    }
    const kids = n.children.map(natural);
    const gaps = kids.length - 1;
    const parts =
      n.kind === 'h'
        ? shares(
            kids.map((k) => k.cols),
            w - gaps,
          ).map((cw, i) => cell(n.children[i], cw, h))
        : shares(
            kids.map((k) => k.rows),
            h - gaps,
          ).map((ch, i) => cell(n.children[i], w, ch));
    return `${w}x${h},0,0${n.kind === 'h' ? '{' : '['}${parts.join(',')}${n.kind === 'h' ? '}' : ']'}`;
  };
  const root = natural(node);
  const body = cell(node, root.cols, root.rows);
  return { ...root, layout: `${checksum(body)},${body}`, given };
}

// The most a fit asks of a host (useFit holds every ask to it).
export const MAX_COLS = 500;
export const MAX_ROWS = 300;

function leaves(node: TileNode): number[] {
  return typeof node === 'number' ? [node] : node.children.flatMap(leaves);
}

// The cells the tiles hold that their panes were not given.
function lost(sizes: Size[], given: Map<number, Size>): number {
  let sum = 0;
  for (const [i, g] of given) {
    const want = sizes[i];
    sum += Math.max(
      0,
      want.cols * want.rows - Math.min(want.cols, g.cols) * Math.min(want.rows, g.rows),
    );
  }
  return sum;
}

// A place closed up leaves the tiles' tree a shape the tiles are not: a
// split's children are as wide (or as tall) as each other on the host,
// and the tiles either side of the gap are not. The host's window need
// not look like the screen, only give each pane its tile's cells, so the
// same panes in one row, or one column, are tried too, and the layout
// that costs the tiles the fewest cells is the one sent: the tiles' own
// shape on a tie, and never a window past what a host is asked for.
function leastLost(
  node: TileNode,
  sizes: Size[],
  ids: string[],
): { cols: number; rows: number; layout: string } {
  const own = exactCells(node, sizes, ids);
  let best = own;
  let least = lost(sizes, own.given);
  const all = leaves(node);
  if (all.length < 2 || !least) return { cols: own.cols, rows: own.rows, layout: own.layout };
  for (const kind of ['h', 'v'] as const) {
    const flat = exactCells({ kind, key: 'flat', children: all }, sizes, ids);
    if (flat.cols > MAX_COLS || flat.rows > MAX_ROWS) continue;
    const l = lost(sizes, flat.given);
    if (l < least) {
      best = flat;
      least = l;
    }
  }
  return { cols: best.cols, rows: best.rows, layout: best.layout };
}

// Some of a window's panes as tiles fit the window as one too: the
// tiles' tree with the window's panes not open (hidden, leaves n and up)
// in the places of the other windows' tiles, as many as there are, and
// the rest of them in a stack at the right. A place of another window
// no hidden pane takes closes up. The surviving splits keep their keys,
// so the tiles' weights still apply. The host shows a window shaped for
// the tiles; that is the point.
//
// A place closed up is a hole in the shape: the tiles of a grid's top
// row and the one tile of this window under them share a width on the
// host (a stack's panes are as wide as each other), and the exact
// layout takes the narrower, so the row of three was squeezed to the
// one tile's width. A hidden pane in the other window's place keeps the
// row as wide as the screen has it; where the window has none left to
// put there, the exact layout looks for another shape (leastLost).
export const HIDDEN_COLS = FLOOR_COLS;
export const HIDDEN_ROWS = FLOOR_ROWS;

// The other windows' tiles a hidden pane stands in for: the first
// `hidden` of them, in route order. Hidden pane j takes the place of
// holes[j].
export function someHoles(n: number, keep: number[], hidden: number): number[] {
  return Array.from({ length: n }, (_, i) => i)
    .filter((i) => !keep.includes(i))
    .slice(0, hidden);
}

export function someTree(node: TileNode, keep: number[], n: number, hidden: number): TileNode {
  const holes = someHoles(n, keep, hidden);
  const put = (t: TileNode): TileNode => {
    if (typeof t !== 'number') return { ...t, children: t.children.map(put) };
    const j = holes.indexOf(t);
    return j < 0 ? t : n + j;
  };
  let sub: TileNode | null = put(node);
  for (let i = 0; i < n && sub !== null; i++)
    if (!keep.includes(i) && !holes.includes(i)) sub = without(sub, i);
  const tiles = sub ?? keep[0];
  const rest = hidden - holes.length;
  if (!rest) return tiles;
  // A split has two children at least: one hidden pane stands alone.
  const first = n + holes.length;
  const stack: TileNode =
    rest === 1
      ? first
      : { kind: 'v', key: 'hidden', children: Array.from({ length: rest }, (_, i) => first + i) };
  return { kind: 'h', key: 'some', children: [tiles, stack] };
}

// The proportional layout of some of a window's panes: a hidden pane in
// another window's place takes that tile's share, the stack the floor's
// share of the width.
export function someLayout(
  node: TileNode,
  weights: Weights,
  keep: number[],
  ids: string[],
  hidden: string[],
): string {
  const t = someTree(node, keep, ids.length, hidden.length);
  const rest = hidden.length - someHoles(ids.length, keep, hidden.length).length;
  return tilesLayout(t, { ...weights, some: [1 - FLOOR, FLOOR], hidden: equal(rest) }, [
    ...ids,
    ...hidden,
  ]);
}

// The exact layout of some of a window's panes: the tiles their cells, a
// hidden pane in another window's place that tile's cells, the stack
// HIDDEN_COLS wide, its panes sharing the tiles' height at HIDDEN_ROWS
// each at least (the host grows the window for them). Where a place
// closes up, the panes may stand in one row or one column instead
// (leastLost).
export function someExact(
  node: TileNode,
  keep: number[],
  sizes: { cols: number; rows: number }[],
  ids: string[],
  hidden: string[],
): { cols: number; rows: number; layout: string } {
  const n = ids.length;
  const k = hidden.length;
  const holes = someHoles(n, keep, k);
  const f = holes.length;
  const placed = [...sizes, ...holes.map((i) => sizes[i])];
  const names = [...ids, ...hidden.slice(0, f)];
  // A place no hidden pane takes closes up, and the tiles' shape with
  // it may not hold them: the layout that keeps the most of them.
  if (k === f && n - keep.length > f) return leastLost(someTree(node, keep, n, f), placed, names);
  const own = exactLayout(someTree(node, keep, n, f), placed, names);
  if (k === f) return own;
  const rest = k - f;
  const rows = Math.max(HIDDEN_ROWS, Math.ceil((own.rows - (rest - 1)) / rest));
  return exactLayout(
    someTree(node, keep, n, k),
    [...placed, ...hidden.slice(f).map(() => ({ cols: HIDDEN_COLS, rows }))],
    [...ids, ...hidden],
  );
}
