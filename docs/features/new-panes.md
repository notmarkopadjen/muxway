# New panes and sessions

A client can only type into panes that exist. This lets a client **split**
a pane it may type into, so a second program runs next to the first, and
**start a session** for a fresh piece of work, where the host's owner
allowed it, and **close a pane** where the owner allowed that too.

## Using it

**A new pane.** `+ pane` — in the pane view's add menu (`+` after the
last tab, or the `+` key), and as a dim row under the panes of a window
where you may type in the pane list (`+` on a selected row) — puts an
**empty tile** where the new pane will stand: one more tile beside the
others, or the focused tile's place when eight are open. Nothing runs
in it and nothing is made on the host yet. From the pane list and the
window view, which have no tile, the pane view opens with the empty
tile alone, and the tile has its rows from what that page already
listed: `+` and a row's number typed as one start the pane, with no
wait for the pane view's own listing.

**Where it starts.** The tile asks, in its middle:

```
┌─ new pane · alice-laptop ──────────── × ─┐
│                                          │
│        1 ▌ ~/src/app/docs      here      │
│        2 ▌ ~/src/other                   │
│        3 ▌ ~/notes                       │
│                                          │
│        0 ▌ ~  home                       │
│        esc                               │
│                                          │
└──────────────────────────────────────────┘
```

- **here**, first: where the pane being split stands, so a second pane
  of the same work is one key. The split names no directory, so the
  host takes it wherever the pane stands. Where the client was never
  told that directory the row says *where it stands*.
- the host's other **directories**, the ones its panes were busy in most
  recently, parked panes included, and after them the ones **this
  browser started a pane in lately** — a directory whose pane was
  closed is no longer in the listing, and would otherwise be gone from
  the question. Each is named once and drawn as a folder in its own
  [colour](colours.md); fourteen rows at most, *here* among them, the first nine with a
  number.
- **home**, last and a little apart: the home directory of the host's
  user. It is drawn as `~  home`, never as a path, because the client
  is not told where it is.

A click, a row's number (`1` to `9`, `0` for home) or `Enter` on the row the arrows
stand on starts the pane there, and the tile becomes that pane, running
the host's shell; the command row then offers `claude` and the rest.
The split goes beside on a wide window and below on a tall one, as the
host shows it. `Esc` or the tile's `×` takes the tile away and nothing
was made; a click on another tile only moves the focus, and the empty
one stays until it is answered or dismissed. If the host refuses (*too
many*, *rate limited*), the reason stands under the rows and the tile
stays for another pick. *Rate limited* is the hub's one pane in two
seconds: the tile waits that out once by itself, still saying
`starting…`, before it says so.

**What it begins with.** A host whose agent found AI CLIs installed
says which, and the tile then shows a second thing to the left of the
first:

```
┌─ new pane · alice-laptop ───────────────────────────── × ─┐
│                                                           │
│    START                    WHERE                         │
│    ┌────────┐ ╔════════╗    1 ▌ ~/src/app/docs   here     │
│    │s  >_   │ ║c  ✳    ║    2 ▌ ~/src/other               │
│    │ shell  │ ║ Claude ║    3 ▌ ~/notes                   │
│    └────────┘ ╚════════╝                                  │
│    ┌────────┐ ┌ ─ ─ ─ ─┐    0 ▌ ~  home                   │
│    │x  ⬡    │   Anti-       ↑↓ ↵ where · a letter         │
│    │ Codex  │ │ gravity│    chooses what · esc            │
│    └────────┘ └ ─ ─ ─ ─┘                                  │
└───────────────────────────────────────────────────────────┘
```

A card for a shell, and one for each of Claude, Codex, Antigravity,
Gemini, Copilot and OpenCode; the ones the host has not got are set
back and cannot be chosen. **One card is chosen and stays chosen.** A
click on a card, or its letter (`s`, `c`, `x`, `a`, `g`, `p`, `o`),
chooses it and makes nothing; a click on a row, its number or `Enter`
then starts the pane there with what the chosen card names. The browser
remembers the choice, so on a day spent with Claude every new pane is
one click on where it goes. It is the shell until you choose, and the
shell on a host that has not got the CLI you chose last.

The host decides what is installed: the agent looks for a program of
each CLI's name in its own `PATH` and in the places under its user's
home these tools install themselves to (`~/.local/bin`, `~/bin`, npm's,
bun's, volta's and nvm's). The new pane is the host's shell, and the
agent types the CLI's name and Enter into it as you would, so the CLI
runs with your shell's environment and leaving it leaves you at the
prompt. A CLI that was found stays offered for five minutes after a
look that misses it, since these tools replace their own file when they
update themselves. A CLI your shell finds somewhere else is not offered; type its
name, or use the command row.

The directories are the **host's**, not the window's: a pane may start
in any of them. They are read from the listing the client already holds
— the directories of the panes of that host you may type into, which
are the only ones it is told. The listing names them wherever they lie,
the host takes one only under its preview roots, and the client is not
told the roots: a directory outside them is offered until the host
refuses it once, and then no more on that page. The last picks are the
browser's own: kept in its storage per hub and host, the last fourteen,
written only after the host made the pane in a directory the request
named, forgotten when you sign out and one by one when the host no
longer takes one. Nothing is kept on the hub or
the host.

A host whose agent names no starters (one older than this) shows no
cards, and every pane starts as a shell. A host whose
agent takes neither a directory nor home nor a starter (one older still)
has nothing to ask: there `+ pane` splits at once, where the
source pane stands, as it always did.

```mermaid
stateDiagram-v2
    [*] --> asking: + pane (an empty tile, nothing on the host)
    asking --> starting: a pick
    asking --> [*]: Esc, ×, leaving the view
    starting --> pane: 201, the tile is the pane
    starting --> asking: refused, the reason under the rows
    pane --> [*]
```

**A new session.** At the right of a host's line, `+ session`, for hosts
whose agent runs with `--allow-sessions`. It opens a one-line form for the
name (`Enter` creates, `Esc` cancels); the session's first pane then opens.
Keyboard: `S`. The selector (`p`) lists `+ session on <host>` as well.

**From the pane view.** `+` right after the last tab (or the `+` key)
opens the add menu: `+ pane`, the empty tile of a new pane beside the
focused one, and `+ session` on its host, where each is allowed
(elsewhere dimmed with the reason, *read only* or *no sessions here*);
the new pane opens beside the others. Under them the menu lists the panes minimised below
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
    C->>C: + pane → an empty tile asks where; a pick
    C->>H: POST /v1/windows/{host}/{session}/{window}/panes {"direction": "v", "dir": "…"} or {"direction": "v", "home": true}, either with "start": "claude"
    H->>H: a pane in the window the principal may type into? the directory's shape? dir and home not both?
    H->>H: start, if any: a word of the list, and one the host named?
    H->>A: split {pane, direction, path | home, start}
    A->>A: the path resolves under a --preview root, or: its own home directory
    A->>A: split-window -c, copy a pane-level mark
    A->>A: start, if any: installed here? then type the word and Enter into the new pane
    A-->>H: the new pane as listed
    H->>H: write grant covers its address? else kill-pane
    H-->>C: 201 {"pane": {...}}
    C->>C: the tile becomes that pane
```

The agent splits the pane with `split-window -d -c <directory>`, so the
host's focus stays where it was: the directory the request named, or the
source pane's own when it named none. A directory a client names has to
resolve under one of the agent's `--preview` roots, the boundary that
decides which files a preview serves, and anything else is `bad_input`
with nothing made, a directory the listing named included: the listing
names a writer's directory wherever it lies. It reaches tmux as the
argument of `-c`, never through a shell, and nothing is typed into any
pane. **Home** is the other answer a request may give: the word, never
a path. The agent finds the home directory of the user it runs as
itself, needs no preview root for it, and neither the request, its
answer nor the hub's log says where it is; the listing then names the
new pane's directory to its writers, as it names any pane's. A host whose agent takes a directory says so with `cwd` in
`GET /v1/hosts`, and one that takes home with `home`, so a client never
believes a pane opened somewhere it did not. A mark set on the source pane itself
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
- Home is the one place outside the preview roots a client may start a
  pane in, decided by the owner on 2026-12-04. It gives a writer
  nothing new — `cd` typed into a pane it may write reaches home
  already — and it shows nothing: the request carries a boolean, the
  agent resolves the directory itself, neither the answer nor the hub's
  log names the path, and the client draws `~  home`. Once the pane
  stands there, the listing names its directory to its writers as it
  names any pane's (#481), which `pwd` typed into it would tell them. `home` together with `dir` is refused.
- What a pane begins with is a word of a fixed list of six, decided by
  the owner on 2026-12-04, and never a command: the hub refuses any
  other string and any word the host did not list, the agent checks it
  again against the list and against what it found installed, and what
  is typed into the new pane is the agent's own word for that CLI and
  Enter. It gives a writer nothing new, since a writer of the window may
  type any line into the pane the split makes, and it needs the same
  write grant as the split: a pane outside the grant is closed again,
  and the CLI with it. Both audit lines name the word. The list of
  installed CLIs is told to every token that may see the host, as its
  other flags are: six booleans about the machine, no path and no
  version.
- What the browser remembers of its picks is paths the hub already told
  it, never pane content: fourteen per host, checked against the shape of
  a `dir` when read back, drawn as text, and sent only through the same
  `dir` the host checks again. A path kept after a grant was narrowed
  is refused by the host and then forgotten.
- The empty tile is the browser's alone: nothing exists on the host
  until the pick, so a tile left asking leaves nothing to clean up, and
  a read-only token, which has no `+ pane`, has no empty tile.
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
