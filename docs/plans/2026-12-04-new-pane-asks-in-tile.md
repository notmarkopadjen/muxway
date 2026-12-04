# Feature: a new pane takes its place empty and asks where in the tile

> Issue [#416](https://github.com/notmarkopadjen/muxway/issues/416).
> Builds on [#373](2026-12-02-new-pane-asks-where.md), which gave the
> split its `dir`.

## 1. Goal

`+ pane` asks where the new pane starts in a small menu in front of the
split (`+ pane in…`, #373), and where there is nothing to offer but
*here* it asks nothing: the pane is a shell at once, in the directory of
the pane it was split from.

The owner, 2026-12-04: *"When I create a new pane it opens a console in
the folder where it was last used."*

What is wanted instead:

1. `+ pane` puts a **new tile** into the layout at once, where a new
   pane goes today. Nothing runs in it.
2. The empty tile **asks where**, in its middle: the directories used
   lately and the directories of the host's panes, awake or parked, each
   named once and drawn as a folder with the path it leads to.
3. A pick **starts the pane there**, in that tile.
4. The last entry, a little apart, is **home**: the pane starts in the
   home directory of the host's user.

Out of scope, and why:

- **`+ session`.** Not asked for; a session has no tile to stand in
  before it exists.
- **Browsing or typing a path.** The tile offers what the client was
  already told, and home. That keeps the security analysis short.
- **A history kept by the host.** It would be a protocol change of its
  own; the browser's own last picks cover the ask (§2.3).
- **The other clients.** Android gets its own issue from the guideline
  this change writes. The glasses' `+ pane` keeps splitting at once,
  which stays valid: a split with no `dir` is unchanged.

## 2. Design

### 2.1 The tile is the client's until the pick

A tmux pane cannot stand without a process, so nothing is made on the
host while the tile asks. The empty tile is view state of the pane view
and nothing else: it is not in the route, not in the desk the hub keeps,
and no other client sees it. The split is sent on the pick, with the
directory, as #373 sends it.

```mermaid
sequenceDiagram
    participant O as Owner
    participant C as Client
    participant H as Hub
    participant A as Host agent
    O->>C: + pane
    C->>C: an empty tile takes its place and lists where
    O->>C: a pick (a directory, or home)
    C->>H: POST /v1/windows/{host}/{session}/{window}/panes {"direction":"v","dir":"…"} or {"direction":"v","home":true}
    H->>H: shape, the agent takes it, write grant on the source
    H->>A: split {pane, direction, path | home}
    A->>A: path under a --preview root, or its own home directory
    A->>A: split-window -d -c <directory>
    A-->>H: the new pane as listed
    H->>H: write grant covers its address? else kill-pane
    H-->>C: 201 {"pane": {...}}
    C->>C: the tile becomes that pane
```

```mermaid
stateDiagram-v2
    [*] --> asking: + pane
    asking --> starting: a pick
    asking --> [*]: Esc, ×, leaving the view (nothing made)
    starting --> pane: 201
    starting --> asking: refused (the reason under the list)
    pane --> [*]
```

- **Its place.** The tile stands where the made pane lands today: at the
  end, or, with eight tiles open, in the focused tile's place (that pane
  stays in the strip). It takes the focus. One empty tile at a time: `+
  pane` while one asks gives it the focus.
- **The source** is the pane `+ pane` would split today (the focused
  pane from the add menu, the window's active or first writable pane
  from the list), remembered by pane id so a renumbering does not move
  it. If that pane goes away while the tile asks, the tile leaves.
- **Leaving.** `Esc` and the tile's `×` take the tile away; so does
  leaving the pane view. Nothing was made. A click on another tile only
  moves the focus: it is a tile, and the owner may want to read the pane
  beside it before picking.
- **Refused.** `too_many`, `rate_limited`, `bad_input` and the rest are
  shown as one line under the list and the tile stays, so another pick
  is one key away. A remembered directory the host refuses is forgotten.
- **Sizes.** The other tiles give room when the empty tile appears, so
  their writable panes are sized on the host as they are when any tile
  is added. Leaving without a pick sizes them back.
- **From the pane list.** The list has no tile, so its `+ pane` row (and
  `+` on a selected row) opens the pane view with the empty tile alone;
  the pick opens the new pane alone, as today, and `Esc` goes back to
  the list.
- **From the add menu.** `+ pane` closes the menu and the tile appears.
  The `+ pane in…` list (`WhereList`) is removed from both places.
- **No question to ask.** A host whose agent offers neither a directory
  nor home (an agent from before #373) splits at once, as it always did.
  Every agent from this change on offers home, so there the tile always
  asks.

### 2.2 What the tile shows

```
┌─ new pane · alice-laptop ────────────────┐
│                                          │
│        1 ▌ ~/src/shop/api      here      │
│        2 ▌ ~/src/shop/web                │
│        3 ▌ ~/notes                       │
│                                          │
│        0 ▌ ~  home                       │
│                                          │
│                              esc         │
└──────────────────────────────────────────┘
```

- The header is a tile's header: `new pane`, the host, `×`.
- Each entry is a folder: the mark `▌` in the directory's colour
  (§1.5 of the guideline), the path shortened as a project heading is,
  the whole path in the title. Box-drawing and type only, no icon font.
- The list is centred in the tile, across and down. In a tile too short
  for it the directories scroll and home stays in sight.
- Home is drawn as `~  home`, never as a path: the client is not told
  where it is.
- Keys, while the empty tile has the focus: `1`–`8` pick a directory,
  `0` picks home, `↑` `↓` walk, `Enter` picks, `Esc` leaves. The input
  line is disabled, as for a pane that cannot be typed into.

### 2.3 Which directories

```
whereTo(panes of the host, source pane, the browser's picks, max = 8):
    here — the source pane's directory when the client was told it
    then the panes the token may type into that have a cwd, parked ones
        included, by window activity, newest first
    then the browser's own last picks on that host, newest first
    each directory once, cut to max
    home, last and apart, where the host says it takes it
```

- **Which panes.** Unchanged from #373: the client is told `cwd` only
  for panes it may type into and only under the host's preview roots.
  A read grant learns no more paths than today.
- **Used lately.** The listing names only directories of panes that
  still exist. So the browser remembers the directories it started a
  pane in: per hub and host, the last eight, in `localStorage`
  (`mx-where`), written only after a `201`, read back through the same
  shape check the hub applies, forgotten on sign-out and when the host
  refuses one. Nothing is stored on the hub or the host.
- **Here** stays first and marked, where the client knows it: a second
  pane of the same work is still one key. Where the client was never
  told the source's directory there is no *here* row; home and the
  host's other directories are the offer.

## 3. Protocol and API changes

Compatible additions to v1.

**`POST /v1/windows/{host}/{session}/{window}/panes`** takes an optional
`home`:

```json
{"direction": "v", "home": true}
```

The new pane starts in the home directory of the user the host's agent
runs as. The agent resolves it; a client never names the path. `home`
and `dir` together are `400 bad_input`, as is `home` on a host whose
agent does not take it; nothing is made. `false` is as if absent. The
answer is the pane as listed, so its `cwd` is present only where home
lies under a preview root.

**`GET /v1/hosts`** gains the flag `home`, present and true when the
host's agent takes it. Text mode gains `home` to its flags, after `cwd`.

**Hub → agent (`split`)** gains `home`, alongside `path`; the agent's
listing answer gains `home: true`.

## 4. Security analysis

- **What an attacker gains.** Nothing a write grant did not already
  give. The pane is a shell in a window the token may already type into,
  and `cd` typed into that pane reaches home today. The cap, the rate
  limit, the mark copy and the undo of a pane outside the grant are
  untouched.
- **A decision for the owner.** #373 said a client may start a pane
  *only in a directory the owner already consented to show it*. Home may
  lie outside the preview roots, so this plan relaxes that sentence for
  one fixed target. What keeps it narrow: the target is a word, not a
  path; the agent resolves it itself with `os.UserHomeDir`; the client
  is never told the path (the listing still names `cwd` only under the
  roots, the tile draws `~  home`); and it needs no preview roots,
  because nothing is shown. The alternative is to offer home only where
  it is one of the roots or lies under one. Recommended: the fixed
  target, on by default; approving this plan is that decision.
- **Authorisation.** As today: a read grant on the host, a write grant
  on a pane of the window, a writable mark, and a write grant covering
  the new pane's address or the hub closes it again. A read-only token
  has no `+ pane` and so no empty tile.
- **Input across the boundary.** `home` is a boolean, decoded strictly;
  with `dir` it is refused. `dir` is checked as #373 checks it, on the
  hub and again on the agent. The directory reaches tmux as the argument
  of `-c`, never through a shell, and nothing is typed into any pane.
- **What the browser keeps.** Paths the hub already told this client,
  never pane content, never a secret; bounded (eight per host, the
  path's own length cap), validated when read back, drawn as text, and
  sent only through the same `dir` the host checks again. A path kept
  after a grant was narrowed is refused by the host and then forgotten.
- **Disclosure.** A refusal is the code and nothing else. An agent that
  cannot resolve a home directory answers `bad_input`.
- **Logged.** The hub's `audit split` records `home` as the word. The
  agent's audit records the directory it resolved, on the host, as it
  does for a `dir`. Never pane content.
- **Dependencies.** None added. No change to the content security
  policy.

## 5. Privacy check

Paths in docs, tests and fixtures are `/home/alice/...` or the test
environment's own temporary root; the test agent's home is a directory
of the run. Screenshots are taken against the test environment. Nothing
of a real machine.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 240 | `home` with `dir`, `home` of the wrong type, and `home` on a host whose agent does not take it | e2e-security | `400 bad_input`, no pane made, no path in the answer |
| 241 | A read-only token and a one-pane grant, with `home` | e2e-security | `403 read_only`; the undo closes the pane outside the grant; both audits record the split, the hub's with the word and no path |
| 242 | Home outside the preview roots, and an agent with no roots at all | e2e-security | `201`, tmux says the pane stands in the agent's home, and neither the answer nor the listing names its `cwd`; `GET /v1/hosts` carries `home` in JSON and text |
| 243 | Home under a root, and a split with neither `home` nor `dir` | e2e | `201`; the first is listed with its `cwd`, the second stands where the source does |
| — | `whereTo`: *here* first, order by activity, parked panes included, the browser's picks after, each once, the cap, home last, read-only panes and panes without `cwd` left out | unit (vitest) | the list §2.3 describes |
| — | The picks store: the cap, the shape check on read, another host's picks not offered, cleared on sign-out, a refused one forgotten | unit (vitest) | as §2.3 |
| — | The hub's decode of `home` and its refusal with `dir` | unit (Go) | as §3 |
| — | The agent's split with `home`, with and without roots | unit (Go) | its own home directory, no root needed |
| 150 | The browser: `+ pane` from the add menu puts an empty tile at the end with the focus, nothing made on the host; the list is centred, *here* first, each directory in its colour, home last and apart; `Esc` takes the tile away and the host has no new pane; a number starts the pane there in that tile; `0` starts one in home; a pick of a pane's directory is offered again after that pane is closed; a refusal shows under the list and the tile stays; with eight tiles the empty one takes the focused tile's place; the list's `+ pane` opens the view with the empty tile alone and `Esc` goes back; a read-only token has no `+ pane` | UI | screenshots `150-empty-tile`, `150-picked`, `150-home`, `150-refused`, `150-from-list` |
| 98, 139 and the specs that make a pane (90, 105, 134) | pick in the tile instead of the menu or the single click | UI | pass as before |

## 7. Documentation

- `docs/ui-guideline.md` first: §1.3 `+ pane` and *where*, §1.4 the add
  menu and the empty tile as a kind of tile, the key table (`1`–`8`,
  `0`, `↑` `↓`, `Enter`, `Esc` on the empty tile), and what Android and
  the glasses do not have yet.
- `docs/protocol/v1.md`: `home` on the split, on `GET /v1/hosts`, on the
  agent channel, in the text flags.
- `docs/features/new-panes.md`: the empty tile, both diagrams above, the
  browser's picks, the security considerations with the home decision.
- `docs/features/web-client.md`: the add menu.
- This plan, with the run recorded at the end.

## 8. Implementation steps

1. Guideline: the empty tile, the entries, the keys.
2. Wire and agent: `split` takes `home`; the listing advertises it.
   Unit tests.
3. Hub: `home` on the split body, the refusals, the flag on
   `GET /v1/hosts` and in text mode, the audit. Unit tests, protocol
   page.
4. Web: `whereTo` and the picks store, with their unit tests.
5. Web: the empty tile in the pane view (its place, focus, keys, the
   pick, refusals, leaving), opened from the add menu.
6. Web: the pane list's `+ pane` opens the view with the empty tile
   alone; `WhereList` and its styles removed.
7. Docs: feature pages.
8. Tests: the Go e2e tests, spec 150, the specs that make a pane;
   `make web`; the touched specs locally, then the pull request.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
  - ***Here* is always the first row.** The plan dropped it where the
    client was never told the source's directory. That would have taken
    away the one answer `+ pane` always had on a host with no preview
    roots, where the offer would have been home and nothing else; the
    row says *where it stands* there, as #373 had it.
  - **The empty tile stands beside the arrangement, not inside it.**
    The tree of tiles is what the host's window is laid out by, and a
    leaf with no pane has no place in a tmux layout. So the tile is
    drawn next to the tree with one share of the room: at the right in
    a row (and wherever the screen is wide), below in a column. In a
    grid or a main-and-stack it is a column at the side until the pick,
    and the made pane then takes its place in the arrangement. With
    eight open, and alone from the list, it stands in a tile's own
    place, as planned.
  - **The window view asks too.** It has `+ pane` in its add menu and
    no tile either: it opens the pane view with the empty tile alone,
    and leaving the tile comes back to the window view.
  - **`home` of the wrong type is `400 bad_json`**, as every body the
    strict decoder refuses is, not `bad_input`.
  - **A pick of *here* is remembered too**, where it has a path: it is
    a directory a pane was started in.
  - **Spec 139 is gone**, with the menu it tested; spec 150 covers what
    it covered. The eight-tile case is in spec 105, which already opens
    eight. Specs 90, 98, 105 and 134 pick *here* in the tile; 98 also
    covers the window view's way there and back.
  - **Not tested end to end: `home` sent to a host whose agent does not
    take it.** Every agent built from this tree takes it, so the suite
    has no such host; the hub's refusal is three lines beside the one
    for `dir`, which test 233 covers.
  - The browser tests' agent now runs with a home of the run's own, so
    a pane started in home never stands in the home of whoever runs the
    suite; and spec 150's shots wait for the test title, since a pane
    the host makes is titled with the machine's name.
  - **Added after the first review, on the owner's word of 2026-12-04:
    what the pane begins with, and a lit ground.** The owner saw the
    tile on their own hub, chose among three mock-ups and asked for it
    in this pull request. (1) A split takes `start`, the word of one of
    six AI CLIs (`claude`, `codex`, `agy`, `gemini`, `copilot`,
    `opencode`); the agent says which it found installed (`start`,
    `starters` on the host, `start=…` in text mode), and types the word
    and Enter into the pane it made. (2) The tile shows a card for a
    shell and for each CLI beside the rows, the ones not installed set
    back (how they are picked changed once more, below). (3)
    The tile's ground is lit in the middle and black toward the
    corners, with a grid of dots. (4) Gemini, Copilot and OpenCode got
    marks, which their panes now carry everywhere a mark is drawn.
    **The security decision, the owner's:** a starter is a word of a
    fixed list and never a command; the hub and the agent both check it
    against the list and against what the host has; it needs the
    split's own write grant and gives a writer nothing a line typed
    into the new pane would not; both audits name it. Which CLIs are
    installed is told to every token that sees the host.
  - **Changed again the same day, after the owner used it.** The cards
    stand to the left of the rows and are a choice that stays: a click
    on a card or its letter (`s` for the shell) chooses it and makes
    nothing, the browser keeps the choice for the next tile, and a
    click on a row, its number or `Enter` starts the pane there with
    it. The rows are fourteen at most, the first nine numbered, and the
    browser keeps fourteen picks a host. A pick the hub answers
    `rate limited` is tried once more after two seconds before the
    tile says so.
  - **Found on the owner's host: an agent run as a system service has
    no `$HOME`.** Home was refused there and the CLIs under home were
    not found. The agent now asks the system's user database when the
    variable is unset, and says it takes home only where it finds one.
  - **The agent finds a CLI by looking, not by asking a shell.** It
    checks its own `PATH` and the usual places under its user's home
    for an executable of the name. Running the user's login shell to
    ask would have run their profile from a service; the cost is that
    a CLI installed somewhere else is not offered, and the owner types
    its name instead.
  - **The word is typed into a shell, not run in place of one**, so the
    CLI has the shell's environment and leaving it leaves a prompt. The
    typed word can be echoed twice in the new pane, once before the
    shell's prompt is up; nothing runs twice.
- [x] Security rules (AGENTS.md section 2) hold: one boolean on the
  split, refused with `dir`; the directory is the agent's own to find
  and reaches tmux as an argument; no answer, listing or hub log names
  it outside a root (tests 240 to 243); the browser's picks pass the
  hub's shape check when read back
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated
- Android parity: an issue in `muxway-android`, linked from the pull
  request.

## Test run

After the addition: tests 244 to 246 (a starter is a word of the list
and never a command; it needs the split's write grant; the host names
its starters and a split begins with one) passed with 231 to 243, and
spec 150, now three tests, with specs 90, 98, 105 and 134, on their
own. The browser tests' agent has stand-ins for two of the CLIs, and
the panes it makes run the suite's bare shell, so no CLI of the machine
the suite runs on is ever started.

Tests 240 to 243 and 231 to 234 (Go, end to end) and spec 150 passed on
their own in the main environment, with the specs that make a pane or
open the add menu (84, 90, 98, 105, 106, 120, 131, 134, 138): 34
browser tests, 0 failed. The whole suite is run by the `e2e` workflow
on the pull request, and recorded as a test run on main after the
merge.
