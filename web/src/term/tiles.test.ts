import { describe, expect, it } from 'vitest';
import {
  across,
  someExact,
  someHoles,
  someLayout,
  someTree,
  HIDDEN_COLS,
  FLOOR,
  close,
  fromHost,
  laidOut,
  rects,
  nearWeights,
  sameTree,
  dropOn,
  prune,
  zoneAt,
  type TileNode,
  drag,
  next,
  options,
  parseRoute,
  replace,
  routeFor,
  swap,
  bottomLeaves,
  exactLayout,
  tilesLayout,
  tree,
} from './tiles';

const A = 'alice-laptop/work/0.0';
const B = 'alice-laptop/work/0.1';
const C = 'bob-desktop/work/0.0';

describe('tiles', () => {
  it('offers the arrangements that make sense for the count and cycles them', () => {
    expect(options(1)).toEqual(['row', 'column']);
    expect(options(3)).toEqual(['row', 'column', 'main-left', 'main-top']);
    expect(options(4)).toContain('grid');
    expect(next('row', 2)).toBe('column');
    expect(next('column', 2)).toBe('row');
    expect(next('main-top', 3)).toBe('row');
    expect(next('grid', 2)).toBe('row');
  });

  it('builds the trees', () => {
    expect(tree(1, 'grid')).toBe(0);
    expect(tree(3, 'main-left')).toEqual({
      kind: 'h',
      key: 'main',
      children: [0, { kind: 'v', key: 'rest', children: [1, 2] }],
    });
    expect(tree(4, 'grid')).toEqual({
      kind: 'v',
      key: 'main',
      children: [
        { kind: 'h', key: 'top', children: [0, 1] },
        { kind: 'h', key: 'rest', children: [2, 3] },
      ],
    });
  });

  it('drags a split and stops at the floor', () => {
    expect(drag([0.5, 0.5], 0, 0.1)).toEqual([0.6, 0.4]);
    const [a, b] = drag([0.5, 0.5], 0, 0.9);
    expect(b).toBeCloseTo(0.15);
    expect(a).toBeCloseTo(0.85);
    expect(drag([0.5, 0.5], 1, 0.1)).toEqual([0.5, 0.5]);
  });

  it('swaps, replaces and closes', () => {
    expect(swap([A, B, C], A, C)).toEqual([C, B, A]);
    expect(swap([A, B], A, C)).toEqual([A, B]);
    expect(replace([A, B], 1, C)).toEqual([A, C]);
    expect(replace([A, B], 1, A)).toEqual([A, B]);
    expect(close([A, B], A)).toEqual([B]);
    expect(close([A], A)).toEqual([A]);
  });

  it('reads the route and refuses what is not a pane', () => {
    expect(parseRoute(routeFor([A, B]))).toEqual({ addresses: [A, B] });
    expect(parseRoute('')).toHaveProperty('error');
    expect(parseRoute([A, B, C, A].join(','))).toHaveProperty('error');
    expect(
      parseRoute(
        [A, B, C, 'c/d/1.0', 'e/f/1.0', 'g/h/1.0', 'i/j/1.0', 'k/l/1.0', 'm/n/1.0'].join(','),
      ),
    ).toHaveProperty('error');
    expect(parseRoute([A, B, C, 'c/d/1.0', 'e/f/1.0'].join(','))).not.toHaveProperty('error');
    expect(parseRoute(`work~${A},${B}`)).toEqual({ addresses: [`work~${A}`, B] });
    expect(parseRoute(`Work~${A}`)).toHaveProperty('error');
    expect(parseRoute(`work~~${A}`)).toHaveProperty('error');
    expect(parseRoute('../etc/passwd')).toHaveProperty('error');
    expect(parseRoute('<img src=x>/a/1.0')).toHaveProperty('error');
  });
});

describe('tilesLayout', () => {
  it('writes the arrangement as a tmux layout of the panes, in the weights', () => {
    const ids = ['%3', '%4', '%5'];
    expect(tilesLayout(tree(2, 'row'), {}, ids)).toMatch(
      /^[0-9a-f]{4},1000x1000,0,0\{500x1000,0,0,3,500x1000,0,0,4\}$/,
    );
    expect(tilesLayout(tree(2, 'column'), { main: [0.25, 0.75] }, ids)).toMatch(
      /^[0-9a-f]{4},1000x1000,0,0\[1000x250,0,0,3,1000x750,0,0,4\]$/,
    );
    expect(tilesLayout(tree(3, 'main-left'), {}, ids)).toMatch(
      /^[0-9a-f]{4},1000x1000,0,0\{500x1000,0,0,3,500x1000,0,0\[500x500,0,0,4,500x500,0,0,5\]\}$/,
    );
  });
});

describe('exactLayout', () => {
  const ids = ['%3', '%4', '%5'];
  it('gives each pane the cells its tile holds, a split the sum along it and the least across', () => {
    const r = exactLayout(
      tree(3, 'main-left'),
      [
        { cols: 60, rows: 40 },
        { cols: 60, rows: 19 },
        { cols: 60, rows: 19 },
      ],
      ids,
    );
    expect(r.cols).toBe(121);
    expect(r.rows).toBe(39);
    expect(r.layout).toMatch(
      /^[0-9a-f]{4},121x39,0,0\{60x39,0,0,3,60x39,0,0\[60x19,0,0,4,60x19,0,0,5\]\}$/,
    );
    expect(
      exactLayout(
        tree(2, 'column'),
        [
          { cols: 80, rows: 24 },
          { cols: 70, rows: 20 },
        ],
        ids,
      ).layout,
    ).toMatch(/^[0-9a-f]{4},70x45,0,0\[70x24,0,0,3,70x20,0,0,4\]$/);
  });
  it('scales a stack down to the tile across from it, never up', () => {
    const r = exactLayout(
      tree(3, 'main-left'),
      [
        { cols: 60, rows: 30 },
        { cols: 60, rows: 20 },
        { cols: 60, rows: 20 },
      ],
      ids,
    );
    expect(r.rows).toBe(30);
    expect(r.layout).toMatch(/\[60x15,0,0,4,60x14,0,0,5\]\}$/);
  });
  it('takes a host split within a cell of even as even', () => {
    const h = fromHost('c1a2,100x30,0,0{50x30,0,0,3,49x30,51,0[49x15,51,0,4,49x14,51,16,5]}', ids);
    expect(h?.weights).toEqual({ r: [0.5, 0.5], 'r.1': [0.5, 0.5] });
    const u = fromHost('4e55,100x30,0,0{70x30,0,0,3,29x30,71,0,4}', ids.slice(0, 2));
    expect(u?.weights.r).toEqual([70 / 99, 29 / 99]);
  });
  it('names the tiles along the bottom', () => {
    expect(bottomLeaves(tree(3, 'main-left'))).toEqual([0, 2]);
    expect(bottomLeaves(tree(3, 'main-top'))).toEqual([1, 2]);
    expect(bottomLeaves(tree(2, 'row'))).toEqual([0, 1]);
    expect(bottomLeaves(tree(2, 'column'))).toEqual([1]);
  });
});

describe('dropping a header on a tile', () => {
  const row = tree(3, 'row');
  it('knows the middle from the edges', () => {
    expect(zoneAt(0.5, 0.5)).toBe('swap');
    expect(zoneAt(0.5, 0.9)).toBe('bottom');
    expect(zoneAt(0.5, 0.05)).toBe('top');
    expect(zoneAt(0.1, 0.5)).toBe('left');
    expect(zoneAt(0.95, 0.6)).toBe('right');
  });
  it('splits the target down, the dragged pane below, and closes its old place', () => {
    expect(dropOn(row, 2, 0, 'bottom')).toEqual({
      kind: 'h',
      key: 'r',
      children: [{ kind: 'v', key: 'r.0', children: [0, 2] }, 1],
    });
    expect(dropOn(row, 2, 0, 'top')).toEqual({
      kind: 'h',
      key: 'r',
      children: [{ kind: 'v', key: 'r.0', children: [2, 0] }, 1],
    });
  });
  it('splits across, and a split left with one child gives way', () => {
    const t = dropOn(row, 2, 0, 'bottom');
    expect(dropOn(t, 2, 1, 'right')).toEqual({ kind: 'h', key: 'r', children: [0, 1, 2] });
  });
  it('prunes a closed tile and renumbers the rest', () => {
    const t = dropOn(row, 2, 0, 'bottom');
    expect(prune(t, 0)).toEqual({ kind: 'h', key: 'r', children: [1, 0] });
  });
  // A tab of a pane not open: the new leaf comes in where the drop says,
  // and nothing else moves. A single tile is a leaf with no split.
  it('brings a new leaf in beside a tile, or across a split', () => {
    expect(dropOn(0, 1, 0, 'right')).toEqual({ kind: 'h', key: 'r', children: [0, 1] });
    expect(dropOn(0, 1, 0, 'bottom')).toEqual({ kind: 'v', key: 'r', children: [0, 1] });
    expect(dropOn(row, 3, 1, 'left')).toEqual({
      kind: 'h',
      key: 'r',
      children: [0, 3, 1, 2],
    });
    expect(across(row, 3, 'main', 'v', false)).toEqual({
      kind: 'v',
      key: 'r',
      children: [{ kind: 'h', key: 'r.0', children: [0, 1, 2] }, 3],
    });
  });
  it('lays out a made tree for the window as well', () => {
    const t = dropOn(tree(2, 'row'), 1, 0, 'bottom');
    expect(tilesLayout(t, {}, ['%1', '%2'])).toMatch(
      /1000x1000,0,0\[1000x500,0,0,1,1000x500,0,0,2\]$/,
    );
  });
});

describe('fromHost', () => {
  // .1 over .2 on the left, .0 down the right: tiles open as .0, .1, .2.
  const layout = 'abcd,197x41,0,0{98x41,0,0[98x20,0,0,25,98x20,0,21,26],98x41,99,0,14}';
  it('builds the tiles tree from the host, panes by id', () => {
    const h = fromHost(layout, ['%14', '%25', '%26'])!;
    expect(h.node).toEqual({
      kind: 'h',
      key: 'r',
      children: [{ kind: 'v', key: 'r.0', children: [1, 2] }, 0],
    });
    expect(h.weights.r).toEqual([0.5, 0.5]);
  });
  it('is null for a layout naming a pane not open', () => {
    expect(fromHost(layout, ['%14', '%25'])).toBeNull();
    expect(fromHost('junk', ['%14'])).toBeNull();
  });
  it('round-trips through tilesLayout with the ids where the tiles are', () => {
    const ids = ['%14', '%25', '%26'];
    const h = fromHost(layout, ids)!;
    const back = fromHost(tilesLayout(h.node, h.weights, ids), ids)!;
    expect(sameTree(back.node, h.node)).toBe(true);
    expect(nearWeights(h.node, back.weights, h.weights, 0.01)).toBe(true);
  });
  it('tells a moved tile from new shares', () => {
    const h = fromHost(layout, ['%14', '%25', '%26'])!;
    const swapped = fromHost(layout, ['%25', '%14', '%26'])!;
    expect(sameTree(h.node, swapped.node)).toBe(false);
    expect(nearWeights(h.node, h.weights, { r: [0.6, 0.4] }, 0.03)).toBe(false);
  });
});

describe('across', () => {
  // .1 over .2 on the left, .0 down the right.
  const t: TileNode = {
    kind: 'h',
    key: 'r',
    children: [{ kind: 'v', key: 'r.0', children: [1, 2] }, 0],
  };
  it('lays a tile across the whole view, at the bottom or the top', () => {
    expect(across(t, 2, 'r', 'v', false)).toEqual({
      kind: 'v',
      key: 'r',
      children: [{ kind: 'h', key: 'r.0', children: [1, 0] }, 2],
    });
    expect(across(t, 0, 'r', 'v', true)).toEqual({ kind: 'v', key: 'r', children: [0, 1, 2] });
  });
  it('lays a tile across an inner split only', () => {
    expect(across(t, 1, 'r.0', 'h', false)).toEqual({ kind: 'h', key: 'r', children: [2, 1, 0] });
  });
  it('leaves the tree as it is for a key not in it', () => {
    expect(across(t, 0, 'nope', 'v', true)).toBe(t);
  });
});

describe('rects', () => {
  it('places each tile in fractions of the area', () => {
    const t: TileNode = {
      kind: 'h',
      key: 'r',
      children: [{ kind: 'v', key: 'r.0', children: [1, 2] }, 0],
    };
    const r = rects(t, { r: [0.6, 0.4] });
    expect(r.get(0)).toEqual({ x: 0.6, y: 0, w: 0.4, h: 1 });
    expect(r.get(2)).toEqual({ x: 0, y: 0.5, w: 0.6, h: 0.5 });
  });
});

describe('some of a window as tiles', () => {
  // Four tiles: a main-left of tile 0 beside a stack of 1, 2, 3; tiles 1
  // and 3 are another window's.
  const shape: TileNode = {
    kind: 'h',
    key: 'main',
    children: [0, { kind: 'v', key: 'rest', children: [1, 2, 3] }],
  };
  const ids = ['%10', '', '%12', ''];
  const sizes = [
    { cols: 80, rows: 40 },
    { cols: 60, rows: 12 },
    { cols: 60, rows: 12 },
    { cols: 60, rows: 12 },
  ];
  it("takes the other windows' tiles out and keeps the splits' keys", () => {
    expect(someTree(shape, [0, 2], 4, 0)).toEqual({ kind: 'h', key: 'main', children: [0, 2] });
  });
  it("puts hidden panes in the other windows' places, the rest in a stack", () => {
    expect(someHoles(4, [0, 2], 2)).toEqual([1, 3]);
    expect(someTree(shape, [0, 2], 4, 2)).toEqual({
      kind: 'h',
      key: 'main',
      children: [0, { kind: 'v', key: 'rest', children: [4, 2, 5] }],
    });
    expect(someTree(shape, [0, 2], 4, 4)).toEqual({
      kind: 'h',
      key: 'some',
      children: [
        { kind: 'h', key: 'main', children: [0, { kind: 'v', key: 'rest', children: [4, 2, 5] }] },
        { kind: 'v', key: 'hidden', children: [6, 7] },
      ],
    });
  });
  it('one hidden pane takes the first place; the second closes up', () => {
    expect(someTree(shape, [0, 2], 4, 1)).toEqual({
      kind: 'h',
      key: 'main',
      children: [0, { kind: 'v', key: 'rest', children: [4, 2] }],
    });
  });
  it('one hidden pane left over stands beside the tiles, not in a stack of one', () => {
    expect(someTree(shape, [0, 2], 4, 3)).toEqual({
      kind: 'h',
      key: 'some',
      children: [
        { kind: 'h', key: 'main', children: [0, { kind: 'v', key: 'rest', children: [4, 2, 5] }] },
        6,
      ],
    });
    const r = someExact(shape, [0, 2], sizes, ids, ['%13', '%14', '%15']);
    // 80 + 1 + 60 + 1 + 20 wide, as tall as the stack of three.
    expect(r).toMatchObject({ cols: 162, rows: 38 });
    expect(r.layout).toMatch(new RegExp(`${HIDDEN_COLS}x38,0,0,15\\}$`));
  });
  it("lays a hidden pane in another window's place out at that tile's cells", () => {
    const r = someExact(shape, [0, 2], sizes, ids, ['%13', '%14']);
    expect(r).toMatchObject({ cols: 141, rows: 38 });
    expect(r.layout).toMatch(/80x38,0,0,10/);
    expect(r.layout).toMatch(/60x12,0,0,13/);
    expect(r.layout).toMatch(/60x12,0,0,12/);
    expect(r.layout).toMatch(/60x12,0,0,14/);
  });
  it('lays the hidden panes left over in a stack at the floor', () => {
    const r = someExact(shape, [0, 2], sizes, ids, ['%13', '%14', '%15', '%16']);
    expect(r).toMatchObject({ cols: 162, rows: 38 });
    expect(r.layout).toMatch(new RegExp(`${HIDDEN_COLS}x19,0,0,15`));
    expect(r.layout).toMatch(new RegExp(`${HIDDEN_COLS}x18,0,0,16`));
  });
  it('never asks the host for less than its floor', () => {
    const r = someExact(
      shape,
      [0, 2],
      [
        { cols: 19, rows: 4 },
        { cols: 60, rows: 12 },
        { cols: 60, rows: 12 },
        { cols: 60, rows: 12 },
      ],
      ids,
      [],
    );
    expect(r.layout).toMatch(/20x5,0,0,10/);
    expect(r).toMatchObject({ cols: 81, rows: 5 });
  });
  it('without hidden panes it is the tiles alone, in the shape that keeps the most of them', () => {
    // Side by side the tall tile would be cut to the short one's 12
    // rows; one over the other it only loses 20 columns.
    const r = someExact(shape, [0, 2], sizes, ids, []);
    expect(r).toMatchObject({ cols: 60, rows: 53 });
    expect(r.layout).toMatch(/60x53,0,0\[60x40,0,0,10,60x12,0,0,12\]$/);
  });
  it('a grid of two over one beside another window: a row, each pane its tile', () => {
    // Three panes, every one of the window, and a fourth tile of
    // another: the place closes up, and as the tiles are the top row
    // would be as wide as the one tile under it, each pane half its tile.
    const grid: TileNode = {
      kind: 'v',
      key: 'main',
      children: [
        { kind: 'h', key: 'top', children: [0, 1] },
        { kind: 'h', key: 'rest', children: [2, 3] },
      ],
    };
    const four = [0, 1, 2, 3].map(() => ({ cols: 85, rows: 17 }));
    const r = someExact(grid, [0, 1, 2], four, ['%4', '%6', '%5', ''], []);
    expect(r).toMatchObject({ cols: 257, rows: 17 });
    expect(r.layout).toMatch(/257x17,0,0\{85x17,0,0,4,85x17,0,0,6,85x17,0,0,5\}$/);
  });
  it('a shape that holds its tiles is kept, and so is one on a tie', () => {
    const row: TileNode = { kind: 'h', key: 'main', children: [0, 1, 2] };
    const three = [0, 1, 2].map(() => ({ cols: 50, rows: 30 }));
    const r = someExact(row, [0, 2], three, ['%1', '', '%3'], []);
    expect(r).toMatchObject({ cols: 101, rows: 30 });
  });
  it('never a window past what a host is asked for', () => {
    // Six tiles of 120 columns in a row would be 725 wide: the tiles'
    // own shape stays.
    const grid: TileNode = {
      kind: 'v',
      key: 'main',
      children: [
        { kind: 'h', key: 'top', children: [0, 1, 2, 3] },
        { kind: 'h', key: 'rest', children: [4, 5, 6] },
      ],
    };
    const seven = [0, 1, 2, 3, 4, 5, 6].map((i) => ({ cols: i < 4 ? 120 : 160, rows: 140 }));
    const r = someExact(
      grid,
      [0, 1, 2, 3, 4, 5],
      seven,
      ['%1', '%2', '%3', '%4', '%5', '%6', ''],
      [],
    );
    expect(r.cols).toBeLessThanOrEqual(500);
    expect(r.rows).toBeLessThanOrEqual(300);
    expect(r.layout).toMatch(/\[/);
  });
  it('the proportional layout names every pane and gives the stack the floor share', () => {
    const l = someLayout(shape, { main: [0.7, 0.3] }, [0, 2], ids, ['%13', '%14', '%15']);
    for (const id of [10, 12, 13, 14, 15]) expect(l).toMatch(new RegExp(`,0,0,${id}[,}\\]]`));
    expect(l).not.toMatch(/,0,0,11[,}\]]/);
    expect(l).toMatch(new RegExp(`${Math.round(FLOOR * 1000)}x1000,0,0,15\\}$`));
  });
  // A grid of three over two, the last tile another window's: the three
  // of the top row kept their width only while the hidden panes stood
  // at the right. The tile under them was then alone in its row, the
  // host's stack is as wide as its narrowest, and the row of three was
  // fitted into the one tile's width (about half of the screen's).
  it("keeps a grid's top row as wide as the screen has it", () => {
    const grid: TileNode = {
      kind: 'v',
      key: 'main',
      children: [
        { kind: 'h', key: 'top', children: [0, 1, 2] },
        { kind: 'h', key: 'rest', children: [3, 4] },
      ],
    };
    const cells = [
      { cols: 76, rows: 28 },
      { cols: 76, rows: 28 },
      { cols: 76, rows: 28 },
      { cols: 114, rows: 28 },
      { cols: 114, rows: 28 },
    ];
    const gids = ['%1', '%2', '%3', '%4', ''];
    const r = someExact(grid, [0, 1, 2, 3], cells, gids, ['%20', '%21']);
    // The top row and the bottom one at their own width, the one hidden
    // pane left over at the right.
    expect(r).toMatchObject({ cols: 229 + 1 + HIDDEN_COLS, rows: 57 });
    for (const id of [1, 2, 3]) expect(r.layout).toMatch(new RegExp(`7[56]x28,\\d+,\\d+,${id}\\b`));
    expect(r.layout).toMatch(/114x28,0,0,4\b/);
    expect(r.layout).toMatch(/114x28,0,0,20\b/);
    // Without a hidden pane the place closes up: as the tiles are the
    // narrower would win, so the four stand in a row, each its tile.
    const alone = someExact(grid, [0, 1, 2, 3], cells, gids, []);
    expect(alone).toMatchObject({ cols: 76 * 3 + 114 + 3, rows: 28 });
    expect(alone.layout).toMatch(/\{76x28,0,0,1,76x28,0,0,2,76x28,0,0,3,114x28,0,0,4\}$/);
  });
});

describe('laying out the strip', () => {
  const strip = Array.from({ length: 11 }, (_, i) => `h/s/0.${i}`);
  it('is the strip when it fits', () => {
    expect(laidOut(strip.slice(0, 8), strip[3])).toEqual(strip.slice(0, 8));
    expect(laidOut([strip[0]], strip[0])).toEqual([strip[0]]);
  });
  it('takes eight along the strip from the pane shown', () => {
    expect(laidOut(strip, strip[0])).toEqual(strip.slice(0, 8));
    expect(laidOut(strip, strip[2])).toEqual(strip.slice(2, 10));
  });
  it("comes round past the end, in the strip's order", () => {
    expect(laidOut(strip, strip[9])).toEqual([...strip.slice(0, 6), strip[9], strip[10]]);
  });
  it('keeps the pane shown when the strip lacks it', () => {
    expect(laidOut(strip.slice(0, 3), 'h/s/9.9')).toEqual(['h/s/9.9', ...strip.slice(0, 3)]);
    const many = laidOut(strip, 'h/s/9.9');
    expect(many).toHaveLength(8);
    expect(many[0]).toBe('h/s/9.9');
  });
  it('honours another cap', () => {
    expect(laidOut(strip, strip[10], 2)).toEqual([strip[0], strip[10]]);
  });
});
