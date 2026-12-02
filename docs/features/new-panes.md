# New panes and sessions

A client can only type into panes that exist. This lets a client **split**
a pane it may type into, so a second program runs next to the first, and
**start a session** for a fresh piece of work, where the host's owner
allowed it, and **close a pane** where the owner allowed that too.

## Using it

**A new pane.** In the pane list, under the panes of a window where you may
type, a dim `+ pane` row; a click splits the window's active pane (or the
first one you may type into) and opens the new pane. The split goes beside
on a wide window and below on a tall one, as the host shows it. The new
pane runs the host's shell; the command row then offers `claude` and the
rest. Keyboard: `+` on a selected row.

**Where it starts.** Where there is a choice to make, `+ pane` asks it
first:

```
+ pane in…
  1 ▌ ~/src/app/docs    here
  2 ▌ ~/src/other
  3 ▌ ~/src/app
  esc
```

Up to five rows. The first is always *here*, where the pane being split
stands, so the old answer is one key away; under it the host's other
directories, the ones its panes were busy in most recently, each named
once and drawn in its own [colour](colours.md). A click, `Enter` or the
row's number makes the pane there; `Esc` makes nothing.

The directories are the **host's**, not the window's: a pane may start
in any of them, and a window whose own pane stands outside the host's
roots still offers them, with *where it stands* as its *here*. The list
is read from the listing the client already holds — the directories of
the panes of that host you may type into, which are the only ones it is
told — so nothing is asked of the hub to draw it and nothing is
remembered anywhere. Where there is no choice — a host whose agent takes
no directory, or one with nothing but *here* to offer — the row stays
the single click it was, and the new pane opens where the source pane
stands.

**A new session.** At the right of a host's line, `+ session`, for hosts
whose agent runs with `--allow-sessions`. It opens a one-line form for the
name (`Enter` creates, `Esc` cancels); the session's first pane then opens.
Keyboard: `S`. The selector (`p`) lists `+ session on <host>` as well.

**From the pane view.** `+` right after the last tab (or the `+` key)
opens the add menu: `+ pane`, a new pane beside the focused one, and
`+ session` on its host, where each is allowed (elsewhere dimmed with
the reason, *read only* or *no sessions here*); the new pane opens
beside the others. Under them the menu lists the panes minimised below
(parked for [later](notifications.md#later); a pick wakes one) and every
other pane you may read, to open as one more tile without asking the
hub; see [the web client](web-client.md#the-add-menu).

On the host:

```sh
muxway agent run --allow-sessions      # let clients start sessions (default: off)
muxway exposed                         # sessions clients started are listed, mode write
```

A session a client starts is named `[a-z0-9_-]{1,32}`, must not exist yet,
and runs the host's default shell, detached.

## How it works

```mermaid
sequenceDiagram
    participant C as Client
    participant H as Hub
    participant A as Agent
    C->>C: + pane → the directories this host is working in
    C->>H: POST /v1/windows/{host}/{session}/{window}/panes {"direction": "v", "dir": "…"}
    H->>H: a pane in the window the principal may type into? the directory's shape?
    H->>A: split {pane, direction, path}
    A->>A: the path resolves under a --preview root?
    A->>A: split-window -c, copy a pane-level mark
    A-->>H: the new pane as listed
    H->>H: write grant covers its address? else kill-pane
    H-->>C: 201 {"pane": {...}}
    C->>C: open it
```

The agent splits the pane with `split-window -d -c <directory>`, so the
host's focus stays where it was: the directory the request named, or the
source pane's own when it named none. A directory a client names has to
resolve under one of the agent's `--preview` roots, the same boundary
that decides which directories a listing names to a client at all, and
anything else is `bad_input` with nothing made. It reaches tmux as the
argument of `-c`, never through a shell, and nothing is typed into any
pane. A host whose agent takes a directory says so with `cwd` in
`GET /v1/hosts`, so a client never believes a pane opened somewhere it
did not. A mark set on the source pane itself
is copied onto the new pane; a mark on the window or session already
covers it (see [exposing panes](exposing-panes.md)). The hub then checks
the principal's write grant against the new pane's address and, when it
does not match, has the agent close the pane again: a grant for one pane
never grows into a window.

tmux numbers panes by place, so a split shifts its neighbours'
addresses, and the hub's listing of the host, cached for a second, is
forgotten the moment the split is done. A listing the hub had asked
the agent for *before* the split and received after it is never kept
either: it would name the old neighbour under the new pane's address
for up to a second, and a client opening the new pane would read the
old one and follow it. The client's next read asks the agent again.

A session is `new-session -d -s <name>`, allowed only when the agent runs
with `--allow-sessions`. The agent marks the new session
`@muxway-mode = write`, in the open, so `muxway exposed` lists it like any
other. The hub asks only when the principal has a write grant matching
`host/<name>/*`.

Protocol: [`POST /v1/windows/{host}/{session}/{window}/panes`,
`POST /v1/hosts/{host}/sessions`, `POST /v1/panes/{address}/close`](../protocol/v1.md)
and the `sessions` and `close` fields of `GET /v1/hosts`.

## Closing a pane

```sh
muxway agent run --allow-close        # let clients close writable panes (default: off)
```

In a tile's header `×`, or `x` on the focused tile, asks on the header
itself: `close the pane on alice-laptop? y n`. `y` closes the pane on the
host, ending what runs in it, and the tile leaves; `n` keeps it. For the
only pane of its session the question is `end session work on
alice-laptop? y n`, because tmux ends a session with its last pane, and
with it any mark set on it (a [standing
mark](exposing-panes.md#standing-marks) comes back with the next session
of the name). The agent says which pane is the last (`"last": true` in
the listing), counting panes it does not expose too. A read-only pane, or
a host whose agent runs without `--allow-close`, is never asked about:
there `×` and `x` close the tile in this browser only, and the button's
title says so.

```mermaid
sequenceDiagram
    participant C as Client
    participant H as Hub
    participant A as Agent
    C->>C: x, then y on the header's question
    C->>H: POST /v1/panes/{address}/close
    H->>H: write grant? writable mark? one per 2 s?
    H->>A: close-pane {pane}
    A->>A: --allow-close? exposed and writable?
    A->>A: tmux kill-pane
    A-->>H: ok (audit on both sides)
    H-->>C: 204
```

## Security considerations

- A client can now start shells, not only type into them. A new pane runs
  as the host's user in a window the token may already write to: the same
  power as typing `tmux split-window` into that pane. The grant check on
  the new address keeps a one-pane token a one-pane token.
- A client may start a pane only in a directory the owner already
  consented to show it. The path is checked twice: the hub takes an
  absolute, clean path of at most 1024 bytes and refuses one outright
  where the agent does not say it takes one; the agent resolves it under
  the preview roots, symbolic links followed, hidden directories refused
  unless the owner allowed them. A refusal is the code `bad_input` and
  nothing else, so a probe learns no more than the preview endpoints
  already answer to the same token.
- A new session is a shell where nothing was exposed, so it needs the
  owner's `--allow-sessions`, a write grant for the name, and it is
  marked by the agent where the owner can see it.
- Names are validated on the hub and again on the agent, and passed to
  tmux as arguments, never through a shell. Sessions are started detached;
  nothing attaches.
- Caps: 8 panes per window, 32 live sessions per host started this way,
  one creation per two seconds per principal, a refused one included.
- Every creation is audited on both sides: who, host, window or name, the
  directory asked for, result and the new pane's id; never a pane's
  content.
- The undo, `kill-pane`, is the hub's alone and reaches only a pane the
  agent made within the last 30 seconds.
- `last` tells a client that a session has no other pane, exposed or
  not: a count, not content, and what the client would learn the moment
  it closed the pane.
- Closing a pane ends whatever runs there, so it needs the owner's
  `--allow-close` (off by default), a write grant and a writable mark, and
  the client asks its person first. It shares the creation rate limit
  and is audited on both sides like any write. Decided by the owner on
  2026-10-25.
- No new dependencies; no change to the web client's content security
  policy.
