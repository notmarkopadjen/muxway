// Shapes from docs/protocol/v1.md.
export type Kind = 'question' | 'permission' | 'idle' | 'done' | 'working';

export interface Attention {
  kind: Exclude<Kind, 'working'>;
  at: number;
  text?: string;
  choices?: string[]; // a question asked with fixed answers (muxway ask)
}

export interface Pane {
  host: string;
  address: string;
  session_id: string;
  session: string;
  window_id: string;
  window_index: number;
  window: string;
  window_layout: string;
  window_active: boolean;
  pane_id: string;
  pane_index: number;
  pane_active: boolean;
  width: number;
  height: number;
  title: string;
  command: string;
  activity: number;
  mode: 'read' | 'write';
  alias?: string;
  attention?: Attention;
  done_at?: number; // when its harness last ended a turn, until it works again; a key leaves it
  zoomed?: boolean;
  sized_by?: SizedBy; // the last muxway fit that sized the window, while one holds it
  mouse?: boolean;
  cursor_x?: number; // the cursor's cell, 1-based, where the program waits
  cursor_y?: number;
  last?: boolean; // the only pane of its session: closing it ends the session
  later?: boolean; // the owner parked it: its tab goes last and it stops calling
  later_at?: number; // when
  talk?: TalkPartner[]; // the panes this one talked with in the last ten minutes
  mail?: MailState; // mail its process has not read
  cwd?: string; // a shell pane's directory under the host's roots, for its writers
  shared?: number; // live shares this principal made of the pane
  hub?: string; // the hub of the hubs box it came from; none for this page's own
}

// A directory under the host's roots as a writer may see it: see
// GET /v1/panes/{address}/dir. A symlink has the kind of what it points
// to, `other` when that lies outside the roots.
export type EntryKind = 'dir' | 'file' | 'other';
export interface Entry {
  name: string;
  kind: EntryKind;
}
export interface Listing {
  path: string;
  truncated?: boolean;
  entries: Entry[];
}

// What waits in a pane's mailbox: how many unread, and when the newest came.
export interface MailState {
  unread: number;
  at: number;
}

// A pane another pane talked with lately, at its current address.
export interface TalkPartner {
  address: string;
  pane_id: string;
  at: number;
  way: 'to' | 'from' | 'both';
}

// One entry of the talk feed: a mail or a write from one pane to another.
// A mail from a client that is not a pane has no `from`.
export interface Talk {
  seq: number;
  at: number;
  actor: { id: string; name: string };
  from: TalkEnd | null;
  to: TalkEnd;
  kind: 'text' | 'key' | 'answer' | 'mail';
  bytes?: number;
  text: string;
  id?: number; // a mail's id
  reply_to?: number; // the mail a reply answers
  hub?: string; // as on a pane
}

// One mail a pane holds, as GET /v1/panes/{address}/mail lists it.
export interface Mail {
  id: number;
  at: number;
  actor: { id: string; name: string };
  from: TalkEnd | null; // null for a client that is not a pane, or an origin the token may not read
  text: string;
  read_at?: number; // when the process read it; absent until then
  reply_to?: number;
  replied?: boolean;
}

export interface TalkEnd {
  host: string;
  address: string;
  pane_id: string;
  alias?: string;
}

export interface Host {
  name: string;
  online: boolean;
  sessions?: boolean; // the agent starts sessions for clients
  close?: boolean; // the agent closes writable panes for clients
  keys?: number; // 2: the agent takes the whole key grammar
  preview?: boolean; // the agent serves files under roots its owner named
  repeat?: boolean; // the agent takes a count with a key
  ask?: boolean; // the agent takes answers to questions
  mail?: boolean; // the agent holds mail for its panes
  dir?: boolean; // the agent lists directories under its roots for writers
  cwd?: boolean; // a split may name the directory the new pane starts in
  home?: boolean; // a split may start the new pane in the agent's home directory
  move?: boolean; // a fit never moves panes: a sized layout moves them only with move
  start?: boolean; // a split may name an AI CLI to begin the new pane with
  starters?: string[]; // the ones installed on the host, by their word
  later?: boolean; // the agent parks panes for later
  rename?: boolean; // the agent names panes for writers
  hub?: string; // as on a pane
}

export interface Window {
  index: number;
  name: string;
  layout: string;
  active: boolean;
  panes: Pane[];
}

export interface Session {
  name: string;
  windows: Window[];
}

export interface Tree {
  host: string;
  sessions: Session[];
}

export interface PaneContent {
  pane: Pane;
  content: string;
  trimmed?: number; // blank rows at the screen's bottom left out of content
}

export interface WindowContent {
  host: string;
  session: string;
  window: { index: number; name: string; layout: string; active: boolean };
  panes: PaneContent[];
}

// Who holds a window's size: the fitting principal's name, the label its
// client gave itself, when, and whether this principal sent it.
export interface SizedBy {
  token: string;
  client: string;
  at: number;
  mine: boolean;
}

export type Resize =
  | {
      cols: number;
      rows: number;
      scope?: 'pane' | 'window';
      layout?: string;
      // With a layout, on a host that lists move: the layout means to
      // move panes. Without it a layout of another shape than the
      // window is dropped and the size alone taken.
      move?: boolean;
      zoom?: boolean;
      client?: string;
    }
  | { scope: 'window'; layout: string }
  | { fit: 'auto' };

export interface Event {
  seq: number;
  at: number;
  host: string;
  address: string;
  pane_id: string;
  alias?: string;
  // desk: the shared view changed; colours: a directory's colour was
  // pinned. Neither names a pane.
  kind: Kind | 'desk' | 'colours';
  text?: string;
  choices?: string[];
}

export interface Events {
  events: Event[];
  next: number;
}

export interface Me {
  id: string;
  name: string;
  method: string;
  read: string[];
  write: string[];
  expires: number;
  admin?: boolean;
}

export interface AdminToken {
  id: string;
  name: string;
  read: string[];
  write: string[];
  admin: boolean;
  created: number;
  expires: number;
}

export interface AdminUser {
  id: string;
  email: string;
  name: string;
  read: string[];
  write: string[];
  admin: boolean;
  created: number;
  expires: number;
}

export interface AdminClient {
  kind: 'session' | 'bearer';
  id?: string;
  client: string;
  principal: string;
  method: string;
  addr: string;
  since: number;
  seen: number;
  expires?: number;
}

export interface Access {
  allow: string[];
  deny: string[];
}

export interface AdminOverview {
  hub: {
    version: string;
    tls: boolean;
    trust_proxy: boolean;
    providers: string[];
    transcriber: boolean;
    web: boolean;
    public_url: string;
    session_ttl: number;
  };
  agents: { host: string; online: boolean; paired: number; connected?: number; addr?: string }[];
  tokens: AdminToken[];
  users: AdminUser[];
  clients: AdminClient[];
  shares?: AdminShare[];
  locked: { addr: string; until: number }[];
  access: Access;
  you: { id: string; addr: string };
}

// A share of one pane: see docs/features/share.md.
export interface Share {
  id: string;
  url: string;
  password?: string; // only in the answer that made it
  expires: number;
  host: string;
  pane_id: string;
  address?: string;
  watching: number;
}

// What the sharer's page shows over the pane, as the observer learns it.
export type ShowingKind = 'file' | 'diff';
export type ShowingView = 'rendered' | 'plain' | 'diff' | 'file';
export interface Showing {
  kind: ShowingKind;
  path: string;
  view: ShowingView;
  type: string;
  bytes: number;
  file_rev: number; // the revision the bytes last changed at
}

// The changes window the sharer's page has open, as the observer learns it.
export interface SharedChanges extends Changes {
  folded?: boolean;
}

// The shared pane as its observer reads it.
export interface SharedPane {
  pane: Pane;
  content: string;
  trimmed?: number;
  expires: number;
}

export interface AdminShare {
  handle: string;
  id: string;
  by: string;
  host: string;
  pane_id: string;
  address?: string;
  created: number;
  expires: number;
  watching: number;
}

export interface LogRecord {
  seq: number;
  at: number;
  level: string;
  msg: string;
  attrs?: Record<string, string>;
}

export interface AuthMethods {
  methods: string[];
  [provider: string]: { label: string } | string[];
}

export const BUTTONS = ['left', 'middle', 'right', 'wheelup', 'wheeldown'] as const;
export type Button = (typeof BUTTONS)[number];
export interface Mouse {
  button: Button;
  x: number;
  y: number;
  count?: number; // wheel notches in one go, 1 to 50
}

export const KEYS = [
  'Enter',
  'Tab',
  'BTab',
  'BSpace',
  'Escape',
  'Space',
  'Up',
  'Down',
  'Left',
  'Right',
  'PageUp',
  'PageDown',
  'Home',
  'End',
  'Insert',
  'Delete',
  'C-c',
  'C-d',
  'C-z',
  'C-l',
  'C-a',
  'C-e',
  'C-u',
  'C-k',
  'C-w',
  'C-r',
  'C-x',
  'C-n',
  'C-p',
  'C-f',
  'F1',
  'F2',
  'F3',
  'F4',
  'F5',
  'F6',
  'F7',
  'F8',
  'F9',
  'F10',
  'F11',
  'F12',
] as const;
export type Key = (typeof KEYS)[number];

// Git's view of the repository a pane works in, from under the host's
// preview roots: see GET /v1/panes/{address}/git.
export type ChangeKind = 'added' | 'modified' | 'deleted' | 'renamed' | 'untracked' | 'conflict';
export interface Change {
  path: string;
  from?: string; // the old path of a rename
  kind: ChangeKind;
  staged?: boolean;
}
export interface Changes {
  root: string;
  branch: string;
  ahead?: number;
  behind?: number;
  truncated?: boolean;
  entries: Change[];
}
// One change's diff against the last commit.
export interface Diff {
  diff: string;
  binary?: boolean;
  cut?: boolean;
}
