import { describe, expect, it } from 'vitest';
import { fitBody } from './fitbody';

describe('fitBody', () => {
  it('says move with a layout on a host that takes it', () => {
    expect(fitBody(140, 32, 'window', '0000,1x1,0,0,1', false, 'web', true)).toEqual({
      cols: 140,
      rows: 32,
      scope: 'window',
      layout: '0000,1x1,0,0,1',
      move: true,
      client: 'web',
    });
  });
  it('sends no move field where the host does not list it', () => {
    const body = JSON.parse(
      JSON.stringify(fitBody(140, 32, 'window', '0000,1x1,0,0,1', false, 'web', false)),
    );
    expect('move' in body).toBe(false);
  });
  it('sends no move without a layout', () => {
    const body = JSON.parse(
      JSON.stringify(fitBody(140, 32, 'pane', undefined, false, 'web', true)),
    );
    expect('move' in body).toBe(false);
    expect('layout' in body).toBe(false);
  });
  it('keeps the zoom and leaves it out when off', () => {
    const wire = (zoom: boolean) =>
      JSON.parse(JSON.stringify(fitBody(140, 32, 'window', undefined, zoom, 'web', false)));
    expect(wire(true).zoom).toBe(true);
    expect('zoom' in wire(false)).toBe(false);
  });
});
