import { describe, expect, it } from 'vitest';
import { homeOf, projectsOf, shortPath } from './projects';
import type { Pane } from '../api/types';

const pane = (address: string, cwd?: string): Pane =>
  ({ address, pane_id: '%' + address, cwd, mode: 'write' }) as unknown as Pane;

describe('the panes of a host, by project', () => {
  it('makes one group per directory, in the listing order', () => {
    const got = projectsOf([
      pane('h/work/0.0', '/home/alice/src/app'),
      pane('h/other/0.0', '/home/alice/src/web'),
      pane('h/work/0.1', '/home/alice/src/app'),
    ]);
    expect(got.map((g) => g.dir)).toEqual(['/home/alice/src/app', '/home/alice/src/web']);
    expect(got[0].panes.map((p) => p.address)).toEqual(['h/work/0.0', 'h/work/0.1']);
  });

  it('groups by the exact path, not by a prefix', () => {
    const got = projectsOf([
      pane('h/work/0.0', '/home/alice/src/app'),
      pane('h/work/0.1', '/home/alice/src/app/web'),
    ]);
    expect(got).toHaveLength(2);
  });

  it('takes a trailing slash as the same directory', () => {
    const got = projectsOf([
      pane('h/work/0.0', '/home/alice/src/app/'),
      pane('h/work/0.1', '/home/alice/src/app'),
    ]);
    expect(got).toHaveLength(1);
    expect(got[0].dir).toBe('/home/alice/src/app');
  });

  it('puts the panes without a directory in one last group', () => {
    const got = projectsOf([
      pane('h/work/0.0'),
      pane('h/work/0.1', '/home/alice/src/app'),
      pane('h/work/0.2'),
    ]);
    expect(got.map((g) => g.dir)).toEqual(['/home/alice/src/app', undefined]);
    expect(got[1].panes.map((p) => p.address)).toEqual(['h/work/0.0', 'h/work/0.2']);
  });

  it('is nothing for nothing', () => {
    expect(projectsOf([])).toEqual([]);
  });
});

describe('a directory as a heading', () => {
  it('writes the host user’s home as ~', () => {
    expect(shortPath('/home/alice/src/app')).toBe('~/src/app');
    expect(shortPath('/home/alice')).toBe('~');
    expect(shortPath('/Users/alice/src')).toBe('~/src');
    expect(shortPath('/root')).toBe('~');
  });

  it('keeps the last segments of a long path', () => {
    expect(shortPath('/a/b/c/d/e/f')).toBe('…/d/e/f');
    expect(shortPath('/srv/www')).toBe('/srv/www');
    expect(shortPath('/')).toBe('/');
    expect(shortPath('/home/alice/a/b/c/d')).toBe('~/…/b/c/d');
  });

  it('does not take a prefix that is not a segment', () => {
    expect(homeOf('/home/alice/src')).toBe('/home/alice');
    expect(homeOf('/homely/alice')).toBeUndefined();
    expect(homeOf('/srv/www')).toBeUndefined();
  });
});
