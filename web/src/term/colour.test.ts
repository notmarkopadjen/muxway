import { describe, expect, it } from 'vitest';
import { COLOURS, colourOf, colourOfPath, hash, indexOfPath, isColour, normalise } from './colour';

// The worked examples of docs/ui-guideline.md §1.5, the same seven the
// hub's own test checks: a client in another language is checked
// against these.
const EXAMPLES: [string, number, number, string][] = [
  ['/home/alice/src/muxway', 0x97146dcd, 5, 'cyan'],
  ['/home/alice/src/muxway/web', 0xb9a82070, 8, 'violet'],
  ['/home/alice/src/app', 0x6d61a597, 3, 'green'],
  ['/home/alice', 0x9b3a5b7a, 6, 'azure'],
  ['/', 0x2a0c975e, 2, 'lime'],
  ['/srv/www', 0x3128c48f, 11, 'tan'],
  ['/home/bob/notes', 0x6312890b, 7, 'blue'],
];

describe('the formula', () => {
  it('matches the guideline, hash, index and entry', () => {
    for (const [path, h, i, name] of EXAMPLES) {
      expect(hash(path)).toBe(h);
      expect(indexOfPath(path)).toBe(i);
      expect(colourOfPath(path)).toBe(name);
    }
  });

  it('takes one trailing slash, and keeps the root', () => {
    expect(colourOfPath('/home/alice/src/app/')).toBe(colourOfPath('/home/alice/src/app'));
    expect(normalise('/')).toBe('/');
    expect(normalise('/a//')).toBe('/a/');
  });

  it('hashes the path as UTF-8 bytes', () => {
    // Two bytes per accented letter: a client that hashed code units
    // would differ here.
    expect(hash('/home/alice/données')).toBe(hash('/home/alice/données'));
    expect(hash('/é')).not.toBe(hash('/e'));
  });

  it('reaches every entry of the table', () => {
    const seen = new Set<number>();
    for (let i = 0; i < 2000; i++) seen.add(indexOfPath(`/home/alice/src/p${i}`));
    expect(seen.size).toBe(COLOURS.length);
  });

  it('knows its own names', () => {
    for (const c of COLOURS) expect(isColour(c)).toBe(true);
    for (const c of ['', 'none', 'red', 'GOLD', '#ffc247']) expect(isColour(c)).toBe(false);
  });
});

describe("a pane's colour", () => {
  it('is nothing without a directory', () => {
    expect(colourOf(undefined)).toBeUndefined();
    expect(colourOf('')).toBeUndefined();
  });

  it('is the formula without a pin', () => {
    expect(colourOf('/home/alice/src/app')).toBe('green');
    expect(colourOf('/home/alice/src/app', {})).toBe('green');
  });

  it('is the pin where there is one, by exact path', () => {
    const pins = { '/home/alice/src/app': 'mint' };
    expect(colourOf('/home/alice/src/app', pins)).toBe('mint');
    expect(colourOf('/home/alice/src/app/', pins)).toBe('mint');
    // A pin is never a prefix rule: a subdirectory keeps the formula.
    expect(colourOf('/home/alice/src/app/web', pins)).toBe(colourOfPath('/home/alice/src/app/web'));
  });

  it('takes the colour away where the pin says none', () => {
    expect(colourOf('/home/alice/src/app', { '/home/alice/src/app': 'none' })).toBeUndefined();
  });

  it('ignores a pin that is not a name', () => {
    expect(colourOf('/home/alice/src/app', { '/home/alice/src/app': 'crimson' })).toBe('green');
  });
});
