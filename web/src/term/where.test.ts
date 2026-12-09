import { describe, expect, it } from 'vitest';
import { asks, MAX_WHERE, whereTo } from './where';
import type { Host, Pane } from '../api/types';

const pane = (address: string, cwd?: string, extra: Partial<Pane> = {}): Pane =>
  ({
    address,
    pane_id: '%' + address,
    host: 'alice-laptop',
    cwd,
    mode: 'write',
    activity: 0,
    ...extra,
  }) as unknown as Pane;

const host = (cwd?: boolean, home?: boolean): Host =>
  ({ name: 'alice-laptop', online: true, cwd, home }) as Host;

const dirs = (ws: { dir: string }[]) => ws.map((w) => w.dir);

describe('where a new pane starts', () => {
  it('offers the source pane first, marked as here', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app', { activity: 1 });
    const got = whereTo({
      panes: [pane('h/work/0.1', '/home/alice/src/web', { activity: 9 }), src],
      source: src,
      host: host(true),
    });
    expect(got).toEqual([
      { dir: '/home/alice/src/app', here: true },
      { dir: '/home/alice/src/web', here: false },
    ]);
  });

  it('leaves out what the host refused, but never here', () => {
    // A pane outside the preview roots has its directory listed (#481);
    // a split that names it is refused once and it is offered no more.
    const src = pane('h/work/0.0', '/srv/outside', { activity: 1 });
    const got = whereTo({
      panes: [
        pane('h/work/0.1', '/home/alice/src/web', { activity: 9 }),
        pane('h/work/0.2', '/srv/elsewhere/', { activity: 8 }),
        src,
      ],
      source: src,
      host: host(true),
      picks: ['/srv/elsewhere', '/home/alice/src/old'],
      refused: ['/srv/outside', '/srv/elsewhere'],
    });
    expect(got).toEqual([
      { dir: '/srv/outside', here: true },
      { dir: '/home/alice/src/web', here: false },
      { dir: '/home/alice/src/old', here: false },
    ]);
  });

  it('orders the rest by activity, newest first', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app');
    const got = whereTo({
      panes: [
        src,
        pane('h/work/1.0', '/home/alice/old', { activity: 2 }),
        pane('h/work/2.0', '/home/alice/new', { activity: 7 }),
      ],
      source: src,
      host: host(true),
    });
    expect(dirs(got)).toEqual(['/home/alice/src/app', '/home/alice/new', '/home/alice/old']);
  });

  it('names a directory once, however many panes stand in it, parked ones included', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app');
    const got = whereTo({
      panes: [
        src,
        pane('h/work/0.1', '/home/alice/src/app', { activity: 5 }),
        pane('h/work/1.0', '/home/alice/src/web/', { activity: 4 }),
        pane('h/work/1.1', '/home/alice/src/web', { activity: 3 }),
        pane('h/work/2.0', '/home/alice/parked', { activity: 1, later: true }),
      ],
      source: src,
      host: host(true),
    });
    expect(dirs(got)).toEqual(['/home/alice/src/app', '/home/alice/src/web', '/home/alice/parked']);
  });

  it('leaves out panes with no directory, read-only panes and other hosts', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app');
    const got = whereTo({
      panes: [
        src,
        pane('h/work/1.0'),
        pane('h/work/2.0', '/home/alice/read', { mode: 'read', activity: 9 }),
        pane('h/work/3.0', '/home/alice/elsewhere', { host: 'bob-desktop', activity: 9 }),
        pane('h/work/4.0', '/home/alice/hub2', { hub: 'other', activity: 9 }),
      ],
      source: src,
      host: host(true),
    });
    expect(dirs(got)).toEqual(['/home/alice/src/app']);
  });

  it("puts the browser's own picks after the listing's directories, each once", () => {
    const src = pane('h/work/0.0', '/home/alice/src/app');
    const got = whereTo({
      panes: [src, pane('h/work/1.0', '/home/alice/src/web', { activity: 3 })],
      source: src,
      host: host(true),
      picks: ['/home/alice/closed', '/home/alice/src/web', '/home/alice/src/app'],
    });
    expect(dirs(got)).toEqual(['/home/alice/src/app', '/home/alice/src/web', '/home/alice/closed']);
  });

  it('keeps a here row for a source whose own directory the client was not told', () => {
    const src = pane('h/work/0.0');
    const got = whereTo({
      panes: [src, pane('h/work/1.0', '/home/alice/src/web')],
      source: src,
      host: host(true),
    });
    expect(got).toEqual([
      { dir: '', here: true },
      { dir: '/home/alice/src/web', here: false },
    ]);
  });

  it('puts home last, after the cap, where the host takes it', () => {
    const src = pane('h/work/0.0', '/home/alice/d0');
    const panes = [src];
    for (let i = 1; i < MAX_WHERE + 4; i++)
      panes.push(pane(`h/work/${i}.0`, `/home/alice/d${i}`, { activity: i }));
    const got = whereTo({ panes, source: src, host: host(true, true) });
    expect(got).toHaveLength(MAX_WHERE + 1);
    expect(got[0].here).toBe(true);
    expect(got[MAX_WHERE]).toEqual({ dir: '', here: false, home: true });
    expect(whereTo({ panes, source: src, host: host(true) })).toHaveLength(MAX_WHERE);
  });

  it('names no directory to a host whose agent takes none, picks included', () => {
    const src = pane('h/work/0.0');
    const got = whereTo({
      panes: [src, pane('h/work/1.0', '/home/alice/src/web')],
      source: src,
      host: host(false, true),
      picks: ['/home/alice/closed'],
    });
    expect(got).toEqual([
      { dir: '', here: true },
      { dir: '', here: false, home: true },
    ]);
  });

  it('offers nothing without a source', () => {
    expect(whereTo({ panes: [], source: undefined, host: host(true, true) })).toEqual([]);
  });

  it('asks where the host takes home, or a directory and there is a choice', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app');
    const other = pane('h/work/1.0', '/home/alice/src/web');
    const one = (h: Host) => whereTo({ panes: [src], source: src, host: h });
    const two = (h: Host) => whereTo({ panes: [src, other], source: src, host: h });
    expect(asks(one(host(true, true)), host(true, true))).toBe(true);
    expect(asks(one(host(false, true)), host(false, true))).toBe(true);
    expect(asks(two(host(true)), host(true))).toBe(true);
    expect(asks(one(host(true)), host(true))).toBe(false);
    expect(asks(two(host()), host())).toBe(false);
    expect(asks(two(host(true)), undefined)).toBe(false);
  });
});
