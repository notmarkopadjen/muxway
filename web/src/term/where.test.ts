import { describe, expect, it } from 'vitest';
import { asks, MAX_WHERE, recentDirs } from './where';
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

const host = (cwd?: boolean): Host => ({ name: 'alice-laptop', online: true, cwd }) as Host;

describe('where a new pane starts', () => {
  it('offers the source pane first, marked as here', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app', { activity: 1 });
    const got = recentDirs({
      panes: [pane('h/work/0.1', '/home/alice/src/web', { activity: 9 }), src],
      source: src,
    });
    expect(got).toEqual([
      { dir: '/home/alice/src/app', here: true },
      { dir: '/home/alice/src/web', here: false },
    ]);
  });

  it('orders the rest by activity, newest first', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app');
    const got = recentDirs({
      panes: [
        src,
        pane('h/work/1.0', '/home/alice/old', { activity: 2 }),
        pane('h/work/2.0', '/home/alice/new', { activity: 7 }),
      ],
      source: src,
    });
    expect(got.map((w) => w.dir)).toEqual([
      '/home/alice/src/app',
      '/home/alice/new',
      '/home/alice/old',
    ]);
  });

  it('names a directory once, however many panes stand in it', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app');
    const got = recentDirs({
      panes: [
        src,
        pane('h/work/1.0', '/home/alice/src/app/', { activity: 5 }),
        pane('h/work/2.0', '/home/alice/src/web', { activity: 4 }),
        pane('h/work/3.0', '/home/alice/src/web', { activity: 3 }),
      ],
      source: src,
    });
    expect(got.map((w) => w.dir)).toEqual(['/home/alice/src/app', '/home/alice/src/web']);
  });

  it('leaves out panes with no directory, read-only panes and other hosts', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app');
    const got = recentDirs({
      panes: [
        src,
        pane('h/work/1.0'),
        pane('h/work/2.0', '/home/alice/read', { mode: 'read', activity: 9 }),
        pane('h/work/3.0', '/home/alice/elsewhere', { host: 'bob-desktop', activity: 9 }),
        pane('h/work/4.0', '/home/alice/hub2', { hub: 'other', activity: 9 }),
      ],
      source: src,
    });
    expect(got.map((w) => w.dir)).toEqual(['/home/alice/src/app']);
  });

  it('keeps the source first even when it has no pane of its own listed', () => {
    const src = pane('h/work/0.0', '/home/alice/src/app', { activity: 0 });
    const got = recentDirs({
      panes: [pane('h/work/1.0', '/home/alice/src/web', { activity: 9 })],
      source: src,
    });
    expect(got[0]).toEqual({ dir: '/home/alice/src/app', here: true });
  });

  it('keeps a here row for a source whose own directory the client was not told', () => {
    const src = pane('h/work/9.0');
    const got = recentDirs({
      panes: [src, pane('h/work/1.0', '/home/alice/src/web', { activity: 9 })],
      source: src,
    });
    expect(got).toEqual([
      { dir: '', here: true },
      { dir: '/home/alice/src/web', here: false },
    ]);
  });

  it('offers nothing without a source, and nothing where no pane has a directory', () => {
    expect(recentDirs({ panes: [pane('h/work/0.0', '/x')], source: undefined })).toEqual([]);
    const src = pane('h/work/0.0');
    expect(recentDirs({ panes: [src, pane('h/work/1.0')], source: src })).toEqual([]);
  });

  it('cuts the list at five', () => {
    const src = pane('h/work/0.0', '/home/alice/0');
    const panes = [src];
    for (let i = 1; i < 9; i++)
      panes.push(pane(`h/work/${i}.0`, `/home/alice/${i}`, { activity: 9 - i }));
    const got = recentDirs({ panes, source: src });
    expect(got).toHaveLength(MAX_WHERE);
    expect(got.map((w) => w.dir)).toEqual([
      '/home/alice/0',
      '/home/alice/1',
      '/home/alice/2',
      '/home/alice/3',
      '/home/alice/4',
    ]);
  });

  it('asks only where the host takes a directory and there is a choice', () => {
    const one = [{ dir: '/home/alice/src/app', here: true }];
    const two = [...one, { dir: '/home/alice/src/web', here: false }];
    expect(asks(two, host(true))).toBe(true);
    expect(asks(one, host(true))).toBe(false);
    expect(asks(two, host(false))).toBe(false);
    expect(asks(two, undefined)).toBe(false);
  });
});
