import { describe, expect, it } from 'vitest';
import { DESK_QUIET_MS, deskInUse, deskUsed } from './desk';

// The client touched last wins: a view somebody is working in is not
// moved by another client's desk, and follows again once it is quiet.
describe('a view in use', () => {
  it('is not in use until something is done in it', () => {
    expect(deskInUse(1_000_000)).toBe(false);
  });

  it('is in use while the keys and the clicks are recent', () => {
    deskUsed(1_000_000);
    expect(deskInUse(1_000_000)).toBe(true);
    expect(deskInUse(1_000_000 + DESK_QUIET_MS - 1)).toBe(true);
  });

  it('is quiet again half a minute after the last of them', () => {
    deskUsed(1_000_000);
    expect(deskInUse(1_000_000 + DESK_QUIET_MS)).toBe(false);
    expect(deskInUse(1_000_000 + 10 * DESK_QUIET_MS)).toBe(false);
  });

  it('is in use again from the next key', () => {
    deskUsed(1_000_000);
    expect(deskInUse(2_000_000)).toBe(false);
    deskUsed(2_000_000);
    expect(deskInUse(2_000_000 + 1_000)).toBe(true);
  });
});
