import { useQuery } from '@tanstack/react-query';
import { api, ApiError } from './client';
import { keys, useMe } from './queries';
import { queryClient } from '../query';
import type { Me } from './types';
import { colourOf, type ColourName, type Pin, type Pins } from '../term/colour';

// The colours the owner pinned on directories, kept by the hub where the
// desk is: one map per hub, so a pick made in the browser is the pick the
// phone shows. Everything else about a directory's colour is worked out
// from its path (web/src/term/colour.ts) and needs no hub at all, so a
// hub that does not know this endpoint costs the formula nothing: the
// map is simply empty and no pick is offered.
export interface ColourMap {
  colours: Pins;
  rev: number;
  updated?: number;
  by?: string;
}

export const NO_COLOURS: ColourMap = { colours: {}, rev: 0 };

// A hub older than the colour map answers 404; so does one that has it
// behind another path. Either way the formula stands alone.
export interface ColoursQuery {
  map: ColourMap;
  // Whether this hub keeps pins at all: the pick is offered only then.
  pinnable: boolean;
}

export function useColours(enabled = true) {
  return useQuery<ColoursQuery>({
    queryKey: keys.colours,
    queryFn: async () => {
      try {
        const map = await api<ColourMap>('/v1/colours', { conditional: true });
        return { map: { ...NO_COLOURS, ...map }, pinnable: true };
      } catch (err) {
        // A hub that does not keep pins (404), and one that keeps them
        // for writers only (403, this principal may read alone): the
        // formula stands on its own either way.
        if (err instanceof ApiError && (err.status === 404 || err.status === 403))
          return { map: NO_COLOURS, pinnable: false };
        throw err;
      }
    },
    enabled,
    refetchInterval: 60_000,
    staleTime: 5_000,
  });
}

// The pins this client holds, for drawing: an empty map until the first
// read lands, so a row never waits for the hub to take its colour — the
// formula alone already gives it one.
export function usePins(): { pins: Pins; pinnable: boolean } {
  const q = useColours();
  const me = useMe();
  // A pick is offered where the hub keeps pins and the person may write
  // one: a read-only principal reads the map and draws by it, as it reads
  // the desk and cannot move it.
  return {
    pins: q.data?.map.colours ?? {},
    pinnable: !!q.data?.pinnable && !!me.data?.write?.length,
  };
}

// The colour a pane carries: the pin where there is one, else what the
// path says, nothing without a directory.
export function useColourOf(cwd: string | undefined): ColourName | undefined {
  const { pins } = usePins();
  return colourOf(cwd, pins);
}

// The map as it stands here, for a write that starts from it.
function heldMap(): ColourMap {
  return queryClient.getQueryData<ColoursQuery>(keys.colours)?.map ?? NO_COLOURS;
}

function withPin(map: ColourMap, path: string, pin: Pin | undefined): Pins {
  const next = { ...map.colours };
  if (pin === undefined) delete next[path];
  else next[path] = pin;
  return next;
}

// pinColour writes one directory's pin: a name of the table, `none` for
// no colour at all, or nothing at all to let the path say. The whole map
// goes up with the revision it was read at; a hub whose revision has
// moved refuses, and the pick is applied once more to the map that comes
// back, so the other device's entries are kept.
export async function pinColour(path: string, pin: Pin | undefined): Promise<ColourMap> {
  const me = queryClient.getQueryData<Me>(keys.me);
  if (me && !me.write?.length) throw new ApiError(403, 'read_only');
  let map = heldMap();
  for (let tries = 0; tries < 2; tries++) {
    try {
      const saved = await api<ColourMap>('/v1/colours', {
        method: 'PUT',
        body: JSON.stringify({ colours: withPin(map, path, pin), rev: map.rev }),
      });
      queryClient.setQueryData<ColoursQuery>(keys.colours, { map: saved, pinnable: true });
      return saved;
    } catch (err) {
      if (!(err instanceof ApiError) || err.status !== 409) throw err;
      map = await api<ColourMap>('/v1/colours');
      queryClient.setQueryData<ColoursQuery>(keys.colours, { map, pinnable: true });
    }
  }
  throw new ApiError(409, 'stale');
}
