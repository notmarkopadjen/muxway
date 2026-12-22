import { describe, expect, it } from 'vitest';
import { homeOf, pathColumn, shortPath } from './projects';
import type { Pane } from '../api/types';

const pane = (address: string, cwd?: string): Pane =>
  ({ address, pane_id: '%' + address, cwd, mode: 'write' }) as unknown as Pane;

describe('the directory column of a host', () => {
  it('is as wide as the longest path a row draws', () => {
    const got = pathColumn([
      pane('h/work/0.0', '/home/alice/src/app'),
      pane('h/work/0.1', '/srv/www'),
      pane('h/work/0.2'),
    ]);
    expect(got).toEqual({ long: '~/src/app'.length, short: '~/…/app'.length });
  });

  it('is nothing where no pane has a directory', () => {
    expect(pathColumn([pane('h/work/0.0')])).toEqual({ long: 0, short: 0 });
    expect(pathColumn([])).toEqual({ long: 0, short: 0 });
  });

  it('stops at its cap', () => {
    const long = '/srv/' + 'a'.repeat(30) + '/' + 'b'.repeat(30);
    const got = pathColumn([pane('h/work/0.0', long)]);
    expect(got).toEqual({ long: 36, short: 14 });
  });
});

describe('a directory on a row', () => {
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
