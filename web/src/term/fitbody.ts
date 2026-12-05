import type { Resize } from '../api/types';

// The body of a fit. move goes only with a layout, and only where the
// caller found the host lists it: a hub that does not know the field
// refuses the whole request.
export function fitBody(
  cols: number,
  rows: number,
  scope: 'pane' | 'window',
  layout: string | undefined,
  zoom: boolean,
  client: string,
  move: boolean,
): Resize {
  return {
    cols,
    rows,
    scope,
    layout,
    move: (move && !!layout) || undefined,
    zoom: zoom || undefined,
    client,
  };
}
