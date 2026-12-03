import { useMemo, useSyncExternalStore } from 'react';
import { ORDER_MAX } from './term/order';
import type { OpenMode, OpenWith } from './term/names';

// Per-browser preferences: theme, effects, browser notifications, the
// screen font size.
export const THEMES = ['amber', 'green', 'paper'] as const;
export type Theme = (typeof THEMES)[number];
export const FONTS = [11, 12, 13, 14, 16, 18, 20] as const;

const listeners = new Set<() => void>();
function read(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}
// `then` runs after the value is stored and before anybody is told, so
// a listener never reads the new setting while the page still shows the
// old one: the screen font's cell is measured from the page.
function write(key: string, value: string, then?: () => void) {
  try {
    localStorage.setItem(key, value);
  } catch {
    /* private mode */
  }
  then?.();
  listeners.forEach((fn) => fn());
}
function subscribe(fn: () => void) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

export function applyRoot() {
  const theme = getTheme();
  document.documentElement.dataset.theme = theme === 'amber' ? '' : theme;
  document.documentElement.dataset.motion = getMotion() ? '' : 'off';
  document.documentElement.style.setProperty('--mx-screen-size', `${getFont()}px`);
  // The tab's icon in the theme's colours.
  const icon = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
  if (icon) icon.href = theme === 'amber' ? '/icon.svg' : `/icon-${theme}.svg`;
  // The installed app's window colour: the theme's background.
  const colour = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]');
  if (colour) colour.content = THEME_BG[theme];
}

// The font size a pane is read at, and the cell the host is sized by.
// Where the client last was, a view or the list: a client closed in a
// view opens the desk when started on the list. Started means a new
// tab or the app opened, not a navigation in a tab that is open: the
// tab carries a mark of its own (session storage) from its first view.
export type Place = 'view' | 'list';
export function getLastPlace(): Place {
  return read('mx-last') === 'view' ? 'view' : 'list';
}
export function setLastPlace(p: Place) {
  write('mx-last', p);
  if (p === 'view') {
    try {
      sessionStorage.setItem('mx-tab', '1');
    } catch {
      /* no storage */
    }
  }
}
export function freshTab(): boolean {
  try {
    return !sessionStorage.getItem('mx-tab');
  } catch {
    return true;
  }
}

export function getFont(): number {
  const n = Number(read('mx-font'));
  return (FONTS as readonly number[]).includes(n) ? n : 14;
}
export function setFont(px: number) {
  write('mx-font', String(px), applyRoot);
}
export function cycleFont(): number {
  const next = FONTS[(FONTS.indexOf(getFont() as (typeof FONTS)[number]) + 1) % FONTS.length];
  setFont(next);
  return next;
}

export function getTheme(): Theme {
  const v = read('mx-theme');
  return (THEMES as readonly string[]).includes(v ?? '') ? (v as Theme) : 'amber';
}
export function setTheme(t: Theme) {
  write('mx-theme', t);
  applyRoot();
}
// The backgrounds of the three themes, as tokens.css has them.
const THEME_BG: Record<Theme, string> = { amber: '#0a0603', green: '#050806', paper: '#f1ead8' };

export function cycleTheme(): Theme {
  const next = THEMES[(THEMES.indexOf(getTheme()) + 1) % THEMES.length];
  setTheme(next);
  return next;
}
// How a Markdown file is shown in the file window: rendered, or as its source.
export type PreviewView = 'rendered' | 'plain';
export function getPreview(): PreviewView {
  return read('mx-preview') === 'plain' ? 'plain' : 'rendered';
}
export function setPreview(v: PreviewView) {
  write('mx-preview', v);
}
export function usePreview(): PreviewView {
  return useSyncExternalStore(subscribe, getPreview, getPreview);
}

// The strip's order: the addresses dragged into place, first to last.
// Garbage in storage is an empty order; see term/order.ts for the rest.
export function parseOrder(raw: string | null): string[] {
  if (!raw || raw.length > 65_536) return [];
  let v: unknown;
  try {
    v = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(v)) return [];
  const out: string[] = [];
  for (const x of v) {
    if (typeof x !== 'string' || !x || x.length > 256) return [];
    if (!out.includes(x)) out.push(x);
    if (out.length === ORDER_MAX) break;
  }
  return out;
}
export function getTabOrder(): string[] {
  return parseOrder(read('mx-tab-order'));
}
export function setTabOrder(order: string[]) {
  write('mx-tab-order', JSON.stringify(order.slice(0, ORDER_MAX)));
}
export function useTabOrder(): string[] {
  const raw = useSyncExternalStore(
    subscribe,
    () => read('mx-tab-order'),
    () => null,
  );
  return useMemo(() => parseOrder(raw), [raw]);
}

// The shell helper: whether the names of a shell pane's directory are
// links, and how a click on a file opens it.
export const OPEN_MODES: OpenMode[] = ['preview', 'cat', 'command'];
export const OPEN_COMMAND_MAX = 200;
export function getNames(): boolean {
  return read('mx-names') !== 'off';
}
export function toggleNames(): boolean {
  const next = !getNames();
  write('mx-names', next ? 'on' : 'off');
  return next;
}
export function getOpenWith(): OpenWith {
  const mode = read('mx-open') as OpenMode | null;
  const command = (read('mx-open-command') ?? 'vim {}').slice(0, OPEN_COMMAND_MAX);
  return { mode: mode && OPEN_MODES.includes(mode) ? mode : 'preview', command };
}
export function cycleOpenMode(): OpenMode {
  const next = OPEN_MODES[(OPEN_MODES.indexOf(getOpenWith().mode) + 1) % OPEN_MODES.length];
  write('mx-open', next);
  return next;
}
export function setOpenCommand(command: string) {
  write('mx-open-command', command.slice(0, OPEN_COMMAND_MAX));
}
// The ghost word: the rest of a known line drawn dim after the cursor,
// which Right accepts; off for a shell that draws its own.
export function getSuggest(): boolean {
  return read('mx-suggest') !== 'off';
}
export function toggleSuggest(): boolean {
  const next = !getSuggest();
  write('mx-suggest', next ? 'on' : 'off');
  return next;
}
// The footer narrows to the buttons pressed in the last week (see
// term/used.ts); off shows both rows in full, always.
export function getNarrow(): boolean {
  return read('mx-narrow') !== 'off';
}
export function toggleNarrow(): boolean {
  const next = !getNarrow();
  write('mx-narrow', next ? 'on' : 'off');
  return next;
}
export function useNarrow(): boolean {
  return useSyncExternalStore(subscribe, getNarrow);
}
export function useHelper(): { names: boolean; open: OpenWith; suggest: boolean } {
  const raw = useSyncExternalStore(
    subscribe,
    () => `${getNames()}\n${getOpenWith().mode}\n${getOpenWith().command}\n${getSuggest()}`,
  );
  return useMemo(() => ({ names: getNames(), open: getOpenWith(), suggest: getSuggest() }), [raw]);
}

export function getMotion(): boolean {
  return read('mx-motion') !== 'off';
}
export function toggleMotion(): boolean {
  const next = !getMotion();
  write('mx-motion', next ? 'on' : 'off');
  applyRoot();
  return next;
}
export function getNotify(): boolean {
  return (
    read('mx-notify') === 'on' && 'Notification' in window && Notification.permission === 'granted'
  );
}
export async function toggleNotify(): Promise<boolean> {
  if (getNotify()) {
    write('mx-notify', 'off');
    return false;
  }
  if (!('Notification' in window)) return false;
  const perm = await Notification.requestPermission();
  write('mx-notify', perm === 'granted' ? 'on' : 'off');
  return perm === 'granted';
}

// The chosen screen font alone, for what the cell's size decides: the
// columns and rows a box holds, and the font a scaled screen is drawn
// at. Both follow the person's choice while a view is open.
export function useScreenFont() {
  return useSyncExternalStore(subscribe, getFont);
}

export function useSettings() {
  return useSyncExternalStore(
    subscribe,
    () => `${getTheme()}|${getMotion()}|${getNotify()}|${getFont()}`,
  );
}
