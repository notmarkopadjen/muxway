import { describe, expect, it } from 'vitest';
import type { Host } from '../api/types';
import { STARTERS, startersOf } from './starters';

const host = (h: Partial<Host>): Host => ({ name: 'alpha', online: true, ...h }) as Host;

describe('startersOf', () => {
  it('offers nothing on a host whose agent takes no starter', () => {
    expect(startersOf(undefined)).toBeUndefined();
    expect(startersOf(host({}))).toBeUndefined();
    expect(startersOf(host({ starters: ['claude'] }))).toBeUndefined();
  });
  it('lists every starter, the installed ones on', () => {
    const got = startersOf(host({ start: true, starters: ['codex', 'claude', 'nonsense'] }))!;
    expect(got.map((s) => s.word)).toEqual(STARTERS.map((s) => s.word));
    expect(got.filter((s) => s.on).map((s) => s.word)).toEqual(['claude', 'codex']);
  });
  it('lists them all off when the host has none', () => {
    expect(startersOf(host({ start: true }))!.every((s) => !s.on)).toBe(true);
  });
  it('gives every starter a key of its own, none a digit', () => {
    const keys = STARTERS.map((s) => s.key);
    expect(new Set(keys).size).toBe(keys.length);
    expect(keys.every((k) => /^[a-z]$/.test(k))).toBe(true);
  });
});
