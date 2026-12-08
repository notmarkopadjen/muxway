import { beforeEach, describe, expect, it } from 'vitest';
import {
  forgetPick,
  forgetPicks,
  notePick,
  PICKS_MAX,
  picksFor,
  refusedFor,
  validDir,
} from './picks';

const store = new Map<string, string>();
beforeEach(() => {
  store.clear();
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
      removeItem: (k: string) => void store.delete(k),
    },
  });
});

describe('the directories this browser started a pane in', () => {
  it('keeps them per host, newest first, each once', () => {
    notePick(undefined, 'alice-laptop', '/home/alice/a');
    notePick(undefined, 'alice-laptop', '/home/alice/b');
    notePick(undefined, 'alice-laptop', '/home/alice/a');
    notePick(undefined, 'bob-desktop', '/home/bob/c');
    notePick('other', 'alice-laptop', '/home/alice/d');
    expect(picksFor(undefined, 'alice-laptop')).toEqual(['/home/alice/a', '/home/alice/b']);
    expect(picksFor(undefined, 'bob-desktop')).toEqual(['/home/bob/c']);
    expect(picksFor('other', 'alice-laptop')).toEqual(['/home/alice/d']);
    expect(picksFor(undefined, 'carol-server')).toEqual([]);
  });

  it('keeps the last eight', () => {
    for (let i = 0; i < PICKS_MAX + 3; i++)
      notePick(undefined, 'alice-laptop', `/home/alice/d${i}`);
    const got = picksFor(undefined, 'alice-laptop');
    expect(got).toHaveLength(PICKS_MAX);
    expect(got[0]).toBe(`/home/alice/d${PICKS_MAX + 2}`);
  });

  it('takes only a path the hub would take', () => {
    for (const bad of [
      '',
      'relative',
      '~/src',
      '/home/alice/',
      '/home//alice',
      '/home/alice/../bob',
      '/home/./alice',
      '/home/alice\n',
      '/' + 'd'.repeat(1024),
      7,
      null,
    ])
      expect(validDir(bad)).toBe(false);
    expect(validDir('/')).toBe(true);
    expect(validDir('/home/alice/src')).toBe(true);
    notePick(undefined, 'alice-laptop', '/home/alice/../bob');
    expect(picksFor(undefined, 'alice-laptop')).toEqual([]);
  });

  it('reads back only what has the shape, whatever storage holds', () => {
    store.set(
      'mx-where',
      JSON.stringify({
        'alice-laptop': ['/home/alice/ok', '../etc', 7, '/home/alice/ok', '<b>x</b>'],
        'bob-desktop': 'not a list',
      }),
    );
    expect(picksFor(undefined, 'alice-laptop')).toEqual(['/home/alice/ok']);
    expect(picksFor(undefined, 'bob-desktop')).toEqual([]);
    store.set('mx-where', 'not json');
    expect(picksFor(undefined, 'alice-laptop')).toEqual([]);
    store.set('mx-where', '[1,2]');
    expect(picksFor(undefined, 'alice-laptop')).toEqual([]);
  });

  it('forgets one the host refused, and all of them on sign-out', () => {
    notePick(undefined, 'alice-laptop', '/home/alice/a');
    notePick(undefined, 'alice-laptop', '/home/alice/b');
    forgetPick(undefined, 'alice-laptop', '/home/alice/a');
    expect(picksFor(undefined, 'alice-laptop')).toEqual(['/home/alice/b']);
    forgetPicks();
    expect(picksFor(undefined, 'alice-laptop')).toEqual([]);
    expect(store.has('mx-where')).toBe(false);
  });

  it('remembers a refused directory for the page, picked or only listed, until sign-out', () => {
    forgetPicks();
    // Listed, never picked: the host refused it all the same (#481).
    forgetPick(undefined, 'alice-laptop', '/srv/outside');
    forgetPick('hub-b', 'alice-laptop', '/srv/other');
    expect(refusedFor(undefined, 'alice-laptop')).toEqual(['/srv/outside']);
    expect(refusedFor('hub-b', 'alice-laptop')).toEqual(['/srv/other']);
    expect(refusedFor(undefined, 'bob-desktop')).toEqual([]);
    expect(store.has('mx-where')).toBe(false);
    forgetPicks();
    expect(refusedFor(undefined, 'alice-laptop')).toEqual([]);
  });
});
