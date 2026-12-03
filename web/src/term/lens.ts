import { useEffect, useState, useSyncExternalStore } from 'react';
import type { Pane } from '../api/types';
import { describe, label, type Named } from './describe';

// The lens, as the Android client has it: a pane running an AI agent is
// waiting for its owner (the listing carries a notification), working
// (the agent's last event was `working`, or its content changed in the
// last ten seconds while a tile reads it), or quiet. The last event kind per
// pane comes from the shell's event stream, the change time from the
// tile that reads the pane. tmux's own activity flag is not used: it is
// the window's, shared by every pane in it.

// A fourth state, later, is the owner's own: the pane is parked, its mark
// is the only sign, and it is painted plain whatever waits underneath.
// done is a turn that ended and was not set to work again: the notice
// was looked at (a key cleared it), the harness still waits. It calls
// for nothing; it only says whose move it is.
export type Status = 'waiting' | 'working' | 'done' | 'quiet' | 'later';

export const RECENT_MS = 10_000;

export function status(
  p: Pick<Pane, 'command' | 'title' | 'attention' | 'later' | 'done_at'>,
  lastKind: string | undefined,
  changedAt: number | undefined,
  now: number,
): Status {
  if (p.later) return 'later';
  const agent = !!describe(p).agent;
  const recent = changedAt !== undefined && now - changedAt >= 0 && now - changedAt < RECENT_MS;
  // An idle notice while the screen still moves is the program's own
  // background work, not a pane waiting for its owner.
  if (p.attention && !(p.attention.kind === 'idle' && agent && recent)) return 'waiting';
  if (agent && (lastKind === 'working' || recent)) return 'working';
  if (agent && p.done_at) return 'done';
  return 'quiet';
}

// One character for tabs, headers and rows; empty when there is nothing to say.
export function glyph(s: Status, kind?: string): string {
  if (s === 'working') return '⟳';
  if (s === 'later') return '☾';
  if (s === 'done') return '✓';
  if (s !== 'waiting') return '';
  switch (kind) {
    case 'question':
      return '?';
    case 'idle':
      return 'z';
    case 'done':
      return '✓';
    default:
      return '!';
  }
}

export function word(s: Status, kind?: string): string {
  if (s === 'working') return 'working';
  if (s === 'later') return 'later';
  if (s === 'done') return 'done';
  if (s === 'waiting') return kind ?? 'waiting';
  return '';
}

// A tab's name: the owner's, else what the agent wrote into the title,
// else what runs there.
export function tabName(p: Named): string {
  if (p.alias) return p.alias;
  const d = describe(p);
  return d.agent ? d.status || d.name : label(p);
}

const kinds = new Map<string, string>();
const changes = new Map<string, number>();
const own = new Map<string, number>();

// How long after this client's own input or resize a change of content
// is the client's doing, not the program's.
export const OWN_MS = 3_000;
const listeners = new Set<() => void>();
let version = 0;

function bump() {
  version++;
  listeners.forEach((fn) => fn());
}

export function noteEvent(address: string, kind: string) {
  if (!address || !kind) return;
  kinds.set(address, kind);
  bump();
}

export function noteChange(address: string, at = Date.now()) {
  const mine = own.get(address);
  if (mine !== undefined && at - mine < OWN_MS) return;
  changes.set(address, at);
  bump();
}

// This client typed into or resized the pane: what changes next is its doing.
export function noteOwn(address: string, at = Date.now()) {
  own.set(address, at);
}

// The person touched the pane here: typed, sent a key, focused its tile.
// A tile another client holds listens, to send its fit again (the client
// touched last wins); a resize is not a touch, or a refit would feed itself.
const touches = new Map<string, Set<() => void>>();
export function noteTouch(address: string) {
  touches.get(address)?.forEach((f) => f());
}
export function onTouch(address: string, f: () => void): () => void {
  let set = touches.get(address);
  if (!set) touches.set(address, (set = new Set()));
  set.add(f);
  return () => {
    set.delete(f);
    if (set.size === 0) touches.delete(address);
  };
}

export function changedAt(address: string): number | undefined {
  return changes.get(address);
}

export function changedRecently(address: string, now = Date.now()): boolean {
  const at = changes.get(address);
  return at !== undefined && now - at >= 0 && now - at < RECENT_MS;
}

export function lastKind(address: string): string | undefined {
  return kinds.get(address);
}

export function resetLens() {
  kinds.clear();
  changes.clear();
  own.clear();
  bump();
}

// The lens as of now: re-renders on an event or a change, and every few
// seconds so a working mark ages out.
export function useLens() {
  useSyncExternalStore(
    (fn) => {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    () => version,
  );
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = window.setInterval(() => setNow(Date.now()), 5_000);
    return () => window.clearInterval(t);
  }, []);
  return {
    now,
    status: (p: Pane) => status(p, kinds.get(p.address), changes.get(p.address), Date.now()),
  };
}
