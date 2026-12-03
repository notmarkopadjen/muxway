import { useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  keys,
  newSession,
  splitWindow,
  useHubHosts,
  useHubMe,
  useLater,
  useTree,
  type HubList,
} from '../api/queries';
import { ApiError } from '../api/client';
import type { Host, Me, Pane } from '../api/types';
import { Box } from '../components/Box';
import { LensMark } from '../components/Lens';
import { PaneTitle } from '../components/PaneTitle';
import { MailMark } from '../components/TalkMark';
import { openMailWindow } from '../shell/mailwin';
import { groupsOf, pullTogether } from '../term/groups';
import { projectsOf, shortPath, type Project } from '../term/projects';
import { colourOf } from '../term/colour';
import { usePins } from '../api/colours';
import { ColourMark, ColourPick, colourStyle } from '../components/Colour';
import { WhereList } from '../components/Where';
import { asks, recentDirs } from '../term/where';
import { useToast } from '../components/Toast';
import { label } from '../term/describe';
import { mayWriteOn } from '../term/grants';
import { onSessionRequest } from '../term/intent';
import { useLens, word } from '../term/lens';
import { MAX_TILES, routeFor } from '../term/tiles';
import { joinAddress, shownName } from '../hubs';
import { hostState } from '../term/hoststate';
import { deskPanes, noteDesk, useDesk, type Desk } from '../api/desk';
import { openingDesk, openingEven, wakingOnOpen } from './Pane';
import { Cards } from '../components/Cards';
import { cardsOf, even, opening, type Card } from '../term/cards';
import { noteMade } from '../term/made';
import { freshTab, getLastPlace, setLastPlace, setTabOrder as keepTabOrder } from '../settings';

// The app started on the list after being closed in a view: the desk
// opens at once when it holds panes. A link to a view goes where it
// points, a client closed on the list starts on the list, and coming
// back to the list later shows the list.
let startedHere =
  typeof window !== 'undefined' &&
  window.location.pathname === '/' &&
  getLastPlace() === 'view' &&
  freshTab();

// How a desk reads on its row.
export function deskWords(d: Desk | undefined): string {
  if (!d) return 'desk';
  if (d.view === 'window' && d.window) return `desk · the window ${d.window}`;
  if (d.view === 'list') return 'desk · the list';
  const n = deskPanes(d).length;
  if (!n) return 'desk · empty';
  const parts = [`${n} pane${n === 1 ? '' : 's'}`];
  if (d.arrangement && n > 1) parts.push(d.arrangement);
  if (d.by) parts.push(`by ${d.by}`);
  return `desk · ${parts.join(' · ')}`;
}

// The pane list: every hub of the hubs box, its hosts, their sessions,
// windows and panes. A click opens a pane; the pick box, space, or a
// click while something is picked gathers up to eight to open side by
// side. A window row opens the window view, the host's own layout. Under
// a window where you may type, `+ pane` splits it; on a host that starts
// sessions, `+ session`. With one hub the hub level is not drawn; with
// several each hub has its line, and one not signed in on says so, with
// a link to its own page.

// A host, by the hub it belongs to and its name.
function hostKey(hub: string | undefined, name: string): string {
  return joinAddress(hub, name);
}

// The pane a split starts from: the window's active pane when you may
// type there, else the first you may.
export function splitSource(panes: Pane[]): Pane | undefined {
  const writable = panes.filter((p) => p.mode === 'write');
  return writable.find((p) => p.pane_active) ?? writable[0];
}

// Beside on a wide pane, below on a tall one, as the host shows it: a cell
// is about twice as tall as it is wide.
export function splitDirection(p: Pane): 'h' | 'v' {
  return p.width > 2 * p.height ? 'h' : 'v';
}

export function SessionForm({
  host,
  hub,
  onDone,
}: {
  host: string;
  hub?: string;
  onDone: (address: string | null) => void;
}) {
  const [name, setName] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const field = useRef<HTMLInputElement>(null);
  useEffect(() => field.current?.focus(), []);
  const submit = async () => {
    if (busy) return;
    const n = name.trim();
    if (!/^[a-z0-9_-]{1,32}$/.test(n)) {
      setError('a-z, 0-9, _ and -, up to 32');
      return;
    }
    setBusy(true);
    try {
      const { pane } = await newSession(host, n, hub);
      noteMade(pane.pane_id);
      onDone(pane.address);
    } catch (err) {
      setError(err instanceof ApiError ? err.code.replace('_', ' ') : 'failed');
      setBusy(false);
    }
  };
  return (
    <form
      className="mx-session-form"
      data-testid="session-form"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <span>+ session</span>
      <input
        ref={field}
        value={name}
        onChange={(e) => {
          setName(e.target.value);
          setError('');
        }}
        placeholder="name"
        aria-label="session name"
        data-testid="session-name"
        maxLength={32}
        spellCheck={false}
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.stopPropagation();
            onDone(null);
          }
        }}
      />
      {error ? (
        <span className="mx-bad" data-testid="session-error">
          {error}
        </span>
      ) : (
        <span className="mx-dim">Enter starts · Esc cancels</span>
      )}
    </form>
  );
}

// An online host that lists nothing: how to expose something from it, and
// the way to a pane from here, `+ session`, where the agent allows it.
function EmptyHost({
  host,
  canStart,
  naming,
  onNaming,
}: {
  host: Host;
  canStart: boolean;
  naming: boolean;
  onNaming: () => void;
}) {
  return (
    <div className="mx-empty mx-empty-host" data-testid="empty-host">
      <div>no panes exposed</div>
      <div>
        on the host: <code>muxway expose -t &lt;session&gt; --write</code>
      </div>
      <div>
        to keep a session marked across tmux restarts:{' '}
        <code>muxway agent run --expose &lt;session&gt;=write</code>
      </div>
      {canStart && !naming && (
        <button
          type="button"
          className="mx-host-new"
          data-testid="empty-new-session"
          title="start a session on this host (S)"
          onClick={onNaming}
        >
          + session starts one here
        </button>
      )}
      {!host.sessions && (
        <div>
          this host&apos;s agent does not start sessions (<code>--allow-sessions</code>)
        </div>
      )}
    </div>
  );
}

function HostTree({
  hub,
  host,
  filter,
  selected,
  picked,
  naming,
  canStart,
  onOpen,
  onPick,
  onSplit,
  onNaming,
  register,
  asking,
  onAsking,
}: {
  hub?: string;
  host: Host;
  filter: string;
  selected: string | null;
  picked: string[];
  naming: boolean;
  canStart: boolean;
  onOpen: (address: string) => void;
  onPick: (address: string) => void;
  onSplit: (panes: Pane[], dir?: string) => void;
  onNaming: (host: string | null) => void;
  register: (host: string, panes: Pane[]) => void;
  // The window whose `+ pane` is asking where, as `<host>/<session>/<window>`,
  // and the way to ask or to stop asking.
  asking: string | null;
  onAsking: (window: string | null) => void;
}) {
  const tree = useTree(host.name, host.online, hub);
  const navigate = useNavigate();
  const lens = useLens();
  // The panes as this page names them: a peer's with its hub's name.
  const sessions = useMemo(
    () =>
      (tree.data?.sessions ?? []).map((s) => ({
        ...s,
        windows: s.windows.map((w) => ({
          ...w,
          panes: w.panes.map((p) =>
            hub ? { ...p, address: joinAddress(hub, p.address), hub } : p,
          ),
        })),
      })),
    [tree.data, hub],
  );
  const panes = useMemo(() => {
    const all: Pane[] = [];
    for (const s of sessions) for (const w of s.windows) all.push(...w.panes);
    const f = filter.toLowerCase();
    return f
      ? all.filter((p) =>
          `${p.address} ${label(p)} ${p.title} ${p.alias ?? ''}`.toLowerCase().includes(f),
        )
      : all;
  }, [sessions, filter]);
  const key = hostKey(hub, host.name);
  useEffect(() => register(key, panes), [key, panes, register]);
  // Rows of a group are kept together, with the frame's edge.
  const groups = useMemo(() => groupsOf(panes), [panes]);
  // One group per directory, inside this host and never across hosts:
  // what a person means by a project.
  const projects = useMemo(() => projectsOf(panes), [panes]);
  const { pins, pinnable } = usePins();
  // A group of one is a row with its heading inline, and draws no
  // window rows of its own.
  const inline = (proj: Project) => !!proj.dir && proj.panes.length === 1;
  // `+ pane` belongs to the window, not to a directory: a window whose
  // panes sit in two directories is drawn under both groups, and the
  // split row is offered once, under the first group that draws that
  // window's row.
  const splitIn = useMemo(() => {
    const first = new Map<string, string>();
    for (const proj of projects) {
      if (!!proj.dir && proj.panes.length === 1) continue;
      for (const p of proj.panes) {
        const key = `${p.session}/${p.window_index}`;
        if (!first.has(key)) first.set(key, proj.dir ?? '');
      }
    }
    return first;
  }, [projects]);
  // The directory whose colour is being picked, if any.
  const [picking, setPicking] = useState<string | null>(null);
  // Where a new pane in this window could start: the directories of the
  // panes shown for this host, the source pane's own first. With one, or
  // on a host whose agent takes no directory, `+ pane` asks nothing.
  const where = (ps: Pane[]) => {
    const dirs = recentDirs({ panes, source: splitSource(ps) });
    return { dirs, asks: asks(dirs, host) };
  };

  // One pane's row, drawn the same under a window and inline beside a
  // group's heading. The tree bar at its left carries the directory's
  // colour.
  const paneRow = (p: Pane) => {
    const st = lens.status(p);
    const isPicked = picked.includes(p.address);
    return (
      <div
        key={p.pane_id}
        className={`mx-pane-row${selected === p.address ? ' mx-selected' : ''}${isPicked ? ' mx-picked' : ''}`}
        onClick={() => (picked.length ? onPick(p.address) : onOpen(p.address))}
        data-testid="pane-row"
        data-address={p.address}
        data-state={st === 'quiet' ? undefined : st}
        data-group={groups.get(p.address)}
        data-colour={colourOf(p.cwd, pins)}
        style={colourStyle(colourOf(p.cwd, pins))}
      >
        <button
          type="button"
          className="mx-pick"
          data-testid="pick"
          aria-label={isPicked ? 'unpick' : 'pick'}
          title="pick, to open several side by side (space)"
          onClick={(e) => {
            e.stopPropagation();
            onPick(p.address);
          }}
        >
          {isPicked ? '[x]' : '[ ]'}
        </button>
        <span className="mx-write" title={p.mode === 'write' ? 'you may type here' : 'read-only'}>
          {p.mode === 'write' ? '*' : ''}
        </span>
        <LensMark status={st} attention={p.attention} />
        <span className="mx-meta">
          <PaneTitle pane={p} />
          {p.mail && (
            <MailMark
              unread={p.mail.unread}
              onClick={() => openMailWindow({ address: p.address })}
            />
          )}
        </span>
        <span className="mx-addr">{p.address}</span>
        <span className="mx-state">{word(st, p.attention?.kind)}</span>
      </div>
    );
  };

  return (
    <Box
      title={host.name}
      className={host.online ? '' : 'mx-host-offline'}
      active={false}
      testId={`host-${key}`}
    >
      <span className="mx-host-top">
        {host.online && canStart && !naming && (
          <button
            type="button"
            className="mx-host-new"
            data-testid="new-session"
            title="start a session on this host (S)"
            onClick={() => onNaming(host.name)}
          >
            + session
          </button>
        )}
        {naming && (
          <SessionForm
            host={host.name}
            hub={hub}
            onDone={(address) => {
              onNaming(null);
              if (address) onOpen(address);
            }}
          />
        )}
        <span className="mx-host-state" data-testid="host-state">
          {hostState(host.online, !!tree.data, panes.length, !!filter)}
        </span>
      </span>
      {host.online && tree.isPending && <div className="mx-empty">listing…</div>}
      {host.online && tree.isError && (
        <div className="mx-empty mx-bad">could not list this host</div>
      )}
      {host.online && tree.data && panes.length === 0 && filter && (
        <div className="mx-empty">no panes match</div>
      )}
      {host.online && tree.data && panes.length === 0 && !filter && (
        <EmptyHost
          host={host}
          canStart={canStart}
          naming={naming}
          onNaming={() => onNaming(host.name)}
        />
      )}
      <ul className="mx-tree">
        {projects.map((proj) => {
          const inside = new Set(proj.panes.map((p) => p.address));
          // A group of one is a row with its heading inline, so a
          // listing of many directories is not a wall of headings.
          const alone = inline(proj) ? proj.panes[0] : undefined;
          return (
            <li key={proj.dir ?? ''} data-testid="project" data-dir={proj.dir}>
              <div
                className={`mx-project${alone ? ' mx-project-one' : ''}${proj.dir ? '' : ' mx-project-loose'}`}
              >
                {proj.dir ? (
                  pinnable ? (
                    <button
                      type="button"
                      className="mx-project-mark"
                      data-testid="project-mark"
                      title={`${proj.dir} · pick this directory's colour`}
                      onClick={(e) => {
                        e.stopPropagation();
                        setPicking(picking === proj.dir ? null : (proj.dir ?? null));
                      }}
                    >
                      <ColourMark cwd={proj.dir} fallback />
                    </button>
                  ) : (
                    <ColourMark cwd={proj.dir} fallback />
                  )
                ) : null}
                {proj.dir ? (
                  <span
                    className="mx-project-path"
                    data-testid="project-path"
                    style={colourStyle(colourOf(proj.dir, pins))}
                    title={proj.dir}
                  >
                    {shortPath(proj.dir)}
                  </span>
                ) : (
                  <span className="mx-project-path mx-dim" data-testid="project-path">
                    no directory
                  </span>
                )}
                {alone && paneRow(alone)}
              </div>
              {picking === proj.dir && proj.dir && (
                <ColourPick dir={proj.dir} onClose={() => setPicking(null)} />
              )}
              {!alone &&
                sessions.map((s) => {
                  const shown = s.windows
                    .map((w) => ({
                      w,
                      panes: w.panes.filter((p) => panes.includes(p) && inside.has(p.address)),
                    }))
                    .filter((x) => x.panes.length);
                  if (!shown.length) return null;
                  return (
                    <div key={s.name}>
                      <div className="mx-session">{s.name}</div>
                      {shown.map(({ w, panes: ps }) => (
                        <div key={w.index}>
                          <div className="mx-window-line">
                            {hub ? (
                              // The window view is this page's own hub's.
                              <span className="mx-window mx-window-still">
                                ▦ {w.index}: {w.name} · {w.panes.length} pane
                                {w.panes.length === 1 ? '' : 's'}
                              </span>
                            ) : (
                              <button
                                type="button"
                                className="mx-window"
                                data-testid="window-row"
                                onClick={() =>
                                  navigate({ to: `/w/${host.name}/${s.name}/${w.index}` })
                                }
                                title="the window as the host lays it out"
                              >
                                ▦ {w.index}: {w.name} · {w.panes.length} pane
                                {w.panes.length === 1 ? '' : 's'} · mirror layout ▸
                              </button>
                            )}
                          </div>
                          {pullTogether(ps, groups).map((p) => paneRow(p))}
                          {splitSource(w.panes) &&
                            splitIn.get(`${s.name}/${w.index}`) === (proj.dir ?? '') && (
                              <>
                                <button
                                  type="button"
                                  className="mx-new-row"
                                  data-testid="new-pane"
                                  data-window={`${key}/${s.name}/${w.index}`}
                                  data-asks={where(w.panes).asks ? '' : undefined}
                                  title={
                                    where(w.panes).asks
                                      ? 'one more pane in this window, in a directory of your choice (+)'
                                      : 'one more pane in this window (+)'
                                  }
                                  onClick={() =>
                                    where(w.panes).asks
                                      ? onAsking(`${key}/${s.name}/${w.index}`)
                                      : onSplit(w.panes)
                                  }
                                >
                                  + pane
                                </button>
                                {asking === `${key}/${s.name}/${w.index}` && (
                                  <WhereList
                                    dirs={where(w.panes).dirs}
                                    onPick={(dir) => {
                                      onAsking(null);
                                      onSplit(w.panes, dir);
                                    }}
                                    onClose={() => onAsking(null)}
                                  />
                                )}
                              </>
                            )}
                        </div>
                      ))}
                    </div>
                  );
                })}
            </li>
          );
        })}
      </ul>
    </Box>
  );
}

// Why a hub's hosts cannot be listed, for its line.
function hubReason(l: HubList<Host[]>) {
  if (l.pending && !l.data) return <span className="mx-dim">listing…</span>;
  if (!l.error) return null;
  if (l.error instanceof ApiError && l.error.status === 401)
    return (
      <span className="mx-dim" data-testid="hub-reason">
        not signed in ·{' '}
        <a href={l.hub.url + '/'} rel="noreferrer" data-testid="hub-signin">
          sign in
        </a>
      </span>
    );
  return (
    <span className="mx-dim" data-testid="hub-reason">
      unreachable
    </span>
  );
}

export function PanesPage() {
  const lists = useHubHosts();
  const mes = useHubMe();
  const hosts = useMemo(
    () => ({
      data: lists[0]?.data === undefined ? undefined : lists.flatMap((l) => l.data ?? []),
      isPending: !!lists[0]?.pending,
    }),
    [lists],
  );
  // The grants on a host are its own hub's.
  const meOf = useCallback(
    (hub: string | undefined): Me | undefined =>
      mes.find((m) => (m.own ? undefined : m.hub.name) === hub)?.data,
    [mes],
  );
  const navigate = useNavigate();
  const qc = useQueryClient();
  const toast = useToast();
  const [filter, setFilter] = useState('');
  const [selected, setSelected] = useState<string | null>(null);
  const [picked, setPicked] = useState<string[]>([]);
  const [naming, setNaming] = useState<string | null>(null);
  // The window whose `+ pane` is asking where the new pane starts.
  const [asking, setAsking] = useState<string | null>(null);
  const filterRef = useRef<HTMLInputElement>(null);
  const [panesOf, setPanesOf] = useState<Map<string, Pane[]>>(new Map());
  const register = useMemo(
    () => (host: string, panes: Pane[]) => {
      setPanesOf((m) => (m.get(host) === panes ? m : new Map(m).set(host, panes)));
    },
    [],
  );
  const ordered = useMemo(() => {
    const out: string[] = [];
    for (const h of hosts.data ?? [])
      for (const p of panesOf.get(hostKey(h.hub, h.name)) ?? []) out.push(p.address);
    return out;
  }, [hosts.data, panesOf]);
  const open = useCallback(
    (addresses: string[]) => navigate({ to: '/p/$', params: { _splat: routeFor(addresses) } }),
    [navigate],
  );
  // Later: d parks the selected pane on its host, or wakes it; opening a
  // parked pane wakes it too.
  const later = useLater();
  // `opening`: the pane is about to be a tile, and the view is told the
  // wake is already asked for.
  const setLater = useCallback(
    (address: string, on: boolean, opening = false) => {
      const p = [...panesOf.values()].flat().find((q) => q.address === address);
      const host = p && hosts.data?.find((h) => h.name === p.host && h.hub === p.hub);
      if (!p || p.mode !== 'write' || !host?.later || !!p.later === on) return;
      if (opening) wakingOnOpen(p);
      later.mutate(
        { address, later: on },
        {
          onError: (err) => {
            if (opening) wakingOnOpen(p, true);
            toast.push({ kind: 'later', title: address, text: String(err) });
          },
        },
      );
    },
    [panesOf, hosts.data, later, toast],
  );
  const openOne = useCallback(
    (address: string) => {
      setLater(address, false, true);
      open([address]);
    },
    [setLater, open],
  );
  // The desk: its row opens it, as the start does.
  const desk = useDesk();
  // The status cards: the panes the list shows, by what the lens says.
  const lens = useLens();
  const shown = useMemo(() => {
    const out: Pane[] = [];
    for (const h of hosts.data ?? []) out.push(...(panesOf.get(hostKey(h.hub, h.name)) ?? []));
    return out;
  }, [hosts.data, panesOf]);
  const cards = cardsOf(shown, lens.status);
  // A card's click: its panes as tiles in an even split, the first eight
  // of a bigger one. Shift adds them to the panes the desk holds. The
  // sleeping card wakes what it opens, as opening a parked pane does.
  const openCard = useCallback(
    (card: Card, add: boolean) => {
      const d = desk.data;
      const held = add && d && d.view !== 'window' ? deskPanes(d) : [];
      const mine = card.panes.map((p) => p.address);
      const { addresses, left } = opening(mine, held);
      if (!addresses.length) return;
      for (const a of mine) if (addresses.includes(a)) setLater(a, false, true);
      if (left)
        toast.push({
          kind: card.kind,
          title: `${mine.length - left} of ${mine.length} open`,
          text: `up to ${MAX_TILES} panes side by side`,
        });
      openingEven(addresses, even(addresses.length, window.innerWidth > window.innerHeight));
      void open(addresses);
    },
    [desk.data, setLater, toast, open],
  );
  const openDesk = useCallback(() => {
    const d = desk.data;
    if (!d) return;
    noteDesk(d);
    if (d.view === 'window' && d.window) {
      const [host, session, win] = d.window.split('/');
      void navigate({ to: `/w/${host}/${session}/${win}` });
      return;
    }
    const panes = deskPanes(d);
    if (!panes.length) return;
    if (d.order) keepTabOrder(d.order);
    openingDesk(d);
    void open(panes);
  }, [desk.data, navigate, open]);
  useEffect(() => {
    if (!startedHere || !desk.data) return;
    startedHere = false;
    if (deskPanes(desk.data).length || (desk.data.view === 'window' && desk.data.window))
      openDesk();
    else setLastPlace('list');
  }, [desk.data, openDesk]);
  // Being on the list is the place to come back to, once the start is past.
  useEffect(() => {
    if (!startedHere) setLastPlace('list');
  }, []);
  const pick = useCallback((address: string) => {
    setPicked((p) =>
      p.includes(address)
        ? p.filter((a) => a !== address)
        : p.length < MAX_TILES
          ? [...p, address]
          : p,
    );
  }, []);
  // The selector asks for the form from anywhere.
  useEffect(() => onSessionRequest(setNaming), []);
  const canStart = useCallback(
    (h: Host) => !!h.sessions && mayWriteOn(meOf(h.hub)?.write ?? [], h.name),
    [meOf],
  );

  // One more pane in the window these panes make up; the new one opens.
  // With a directory it starts there, else where the source pane stands.
  const splitting = useRef(false);
  const split = useCallback(
    async (panes: Pane[], dir?: string) => {
      const src = splitSource(panes);
      if (!src || splitting.current) return;
      splitting.current = true;
      try {
        const { pane } = await splitWindow(
          src.host,
          src.session,
          src.window_index,
          splitDirection(src),
          src.hub,
          dir,
        );
        qc.invalidateQueries({ queryKey: keys.tree(src.host, src.hub) });
        qc.invalidateQueries({ queryKey: keys.panesOf(src.hub) });
        noteMade(pane.pane_id);
        open([pane.address]);
      } catch (err) {
        toast.push({
          kind: 'new pane',
          title: err instanceof ApiError ? err.code.replace('_', ' ') : 'failed',
        });
      } finally {
        splitting.current = false;
      }
    },
    [open, qc, toast],
  );

  // A layout effect: the listener exists before the first paint, so a key
  // pressed the instant the page shows is not lost.
  useLayoutEffect(() => {
    let pendingG = false;
    const onKey = (ev: KeyboardEvent) => {
      const target = ev.target as HTMLElement | null;
      if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA')) {
        if (ev.key === 'Enter' && target === filterRef.current && ordered.length) {
          if (picked.length) open(picked);
          else openOne(selected ?? ordered[0]);
        }
        return;
      }
      if (ev.ctrlKey || ev.metaKey || ev.altKey) return;
      if (pendingG) {
        pendingG = false;
        const host = (hosts.data ?? []).find((h) => h.name.startsWith(ev.key.toLowerCase()));
        const first = host && panesOf.get(hostKey(host.hub, host.name))?.[0];
        if (first) setSelected(first.address);
        return;
      }
      const i = selected ? ordered.indexOf(selected) : -1;
      const current = selected
        ? [...panesOf.values()].flat().find((p) => p.address === selected)
        : undefined;
      if (ev.key === 'j') setSelected(ordered[Math.min(i + 1, ordered.length - 1)] ?? null);
      else if (ev.key === 'k') setSelected(ordered[Math.max(i - 1, 0)] ?? null);
      else if (ev.key === ' ' && selected) {
        ev.preventDefault();
        pick(selected);
      } else if (ev.key === 'Enter' && (picked.length || selected)) {
        if (picked.length) open(picked);
        else openOne(selected!);
      } else if (ev.key === 'd' && current) setLater(current.address, !current.later);
      else if (ev.key === 'D') openDesk();
      else if (ev.key === '/') {
        ev.preventDefault();
        filterRef.current?.focus();
      } else if (ev.key === 'g') pendingG = true;
      else if (ev.key === '+' && current) {
        const siblings = (panesOf.get(hostKey(current.hub, current.host)) ?? []).filter(
          (p) => p.session === current.session && p.window_index === current.window_index,
        );
        // The same question the row asks: where there is a choice of
        // directory, the list opens under that window's row.
        const host = (hosts.data ?? []).find(
          (h) => h.name === current.host && h.hub === current.hub,
        );
        const dirs = recentDirs({
          panes: panesOf.get(hostKey(current.hub, current.host)) ?? [],
          source: splitSource(siblings),
        });
        if (asks(dirs, host))
          setAsking(
            `${hostKey(current.hub, current.host)}/${current.session}/${current.window_index}`,
          );
        else void split(siblings);
      } else if (ev.key === 'S') {
        const host = (hosts.data ?? []).find(
          (h) =>
            h.online &&
            canStart(h) &&
            (!current || (h.name === current.host && h.hub === current.hub)),
        );
        if (host) setNaming(hostKey(host.hub, host.name));
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [
    ordered,
    selected,
    picked,
    open,
    openOne,
    setLater,
    pick,
    split,
    canStart,
    hosts.data,
    panesOf,
  ]);

  return (
    <div data-testid="panes">
      <button
        type="button"
        className="mx-desk-row"
        data-testid="desk-row"
        data-empty={deskPanes(desk.data).length || desk.data?.window ? undefined : ''}
        onClick={openDesk}
        title="the view every client shares, kept by the hub (D)"
      >
        <span className="mx-glyph">▤</span> {deskWords(desk.data)}
      </button>
      <div className="mx-filter">
        <span className="mx-dim">/</span>
        <input
          ref={filterRef}
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="filter panes"
          aria-label="filter panes"
          data-testid="filter"
        />
        <span className="mx-dim">
          {ordered.length} pane{ordered.length === 1 ? '' : 's'}
        </span>
      </div>
      {lists.map((l) => (
        <div key={l.hub.url} data-testid="hub" data-hub={l.own ? '' : l.hub.name}>
          {lists.length > 1 && (
            <div className="mx-hub-line" data-testid="hub-line">
              <span className="mx-hub-rule">═══</span> {shownName(l.hub)}{' '}
              <span className="mx-hub-rule">═══</span> {hubReason(l)}
            </div>
          )}
          {l.own && l.pending && !l.data && <div className="mx-empty">contacting the hub…</div>}
          {l.data?.length === 0 && <div className="mx-empty">this account sees no hosts</div>}
          {l.data?.map((h) => {
            const key = hostKey(h.hub, h.name);
            return (
              <HostTree
                key={key}
                hub={h.hub}
                host={h}
                filter={filter}
                selected={selected}
                picked={picked}
                naming={naming === key}
                canStart={canStart(h)}
                onOpen={openOne}
                onPick={pick}
                onSplit={(panes, dir) => void split(panes, dir)}
                onNaming={setNaming}
                register={register}
                asking={asking}
                onAsking={setAsking}
              />
            );
          })}
        </div>
      ))}
      <Cards cards={cards} onOpen={openCard} onOpenOne={openOne} />
      {picked.length > 0 && (
        <div className="mx-picked-bar" data-testid="picked-bar">
          <button type="button" onClick={() => setPicked([])} data-testid="clear-picked">
            clear
          </button>
          <span className="mx-dim">
            {picked.length}/{MAX_TILES}
          </span>
          <span className="mx-spacer" />
          <button type="button" onClick={() => open(picked)} data-testid="open-picked">
            {picked.length === 1 ? 'open' : `open ${picked.length} side by side`}
          </button>
        </div>
      )}
      <div className="mx-hint mx-dim">
        {picked.length
          ? `${picked.length}/${MAX_TILES} picked · click adds or removes · Enter opens them`
          : 'click to open · [ ] or space picks several'}
      </div>
    </div>
  );
}
