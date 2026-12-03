# Feature: among several tiles, one look says which pane needs the owner

> Issue [#411](https://github.com/notmarkopadjen/muxway/issues/411). The
> owner, 2026-12-03, with four panes open as tiles: *"it's really hard
> for me to distinguish, from four actives, when all four of them are
> displayed, which one requires my feedback and which one doesn't."*
>
> The look was picked by the owner on 2026-12-03 from stills of the
> real client with the proposals laid over the shipped style sheet:
> the *spotlight*, with the ink inside the waiting screen and the
> three-step dimming together, and *full ink for the ✓*. Section 9
> lists what is still the owner's to confirm.

## 1. Goal

A tile's frame and header say three things today: the directory (its
colour), the focus (a frame, the accent's bar) and the status (a glow
on the header, a chip and a word at the header's end). The status is
the weakest of the three, and it is the one the owner looks for first.

- **Waiting does not win.** Its glow is on the header alone, among
  three other tinted headers; the focused tile's frame is the loudest
  thing in the view, and it is often a pane that only works.
- **A finished turn says nothing.** A harness that ended its turn with
  a question to the owner raises `done` (or `idle`). Any key into the
  pane clears that notice (an arrow, `Esc`, a scroll key); after that
  the tile is *quiet*, drawn like a shell that tails a log, although
  the harness still waits for an answer.

After this change the view reads in three steps while a tile waits:

1. **waiting**: the whole tile glows in the theme's ink, frame and
   screen, and its status is a filled chip at the start of the header;
2. **done**, a turn finished and not set to work again: a `✓` in full
   ink at the start of the header, the tile a little set back;
3. **everything else** that is not focused: at half strength.

The focused tile is always at full strength and has the accent's bar;
it has no glowing frame. With nothing waiting, nothing is dimmed.

The directory colours stay. No second hue for states, no filled
header (§1.5).

Out of scope: the strip's own rules (#409), the inbox, the toast, the
watch, the glasses and MIDP (no tiles). Android follows from the
guideline in its own repository, as one issue.

## 2. Design

### The status, said first

The header of a tile and of a cell (the window view) begins with one
status cell, 18 px square, before the mark:

| State | Cell | Word at the header's end |
|---|---|---|
| waiting | the glyph as a filled chip (`!` `?` `z` `✓`): ink ground, background letter | the kind, and the notice's text for a question or a permission, as today |
| working | the ring `⟳`, drawn, in the ink | `working`, dim |
| done (new, see below) | `✓` in an outlined chip, **full ink**, never filled | `done`, dim |
| quiet, a harness | empty | none |
| quiet, no harness | empty; the cell's place is kept so names line up | none |
| later (a reader's tile) | `☾`, as today | as today |

The badge leaves the header's end; the word stays there. When a
header is too narrow, what goes first is the notice's text, then the
word, then the folder and the status; **the cell and the name never
go** (today a question's text cuts the name to a letter).

### Waiting has the tile, the focus has the bar

- **Waiting.** `.mx-tile:has(> .mx-tile-head[data-state='waiting'])`:
  the ink as the tile's border and a glow around the whole tile
  (`0 0 0 1px` and `0 0 16px` of `--mx-warn`), drawn outside the
  layout as a cell's already is, pulsing with effects on; its screen's
  border in the ink, and the glow inside the screen's edges
  (`--mx-vignette`) in the ink at 38 %, 60 px deep, in place of the
  directory's. The header keeps its glow of #409, its directory tint
  and the bright name. On paper, which has no glow, the frame is a
  2 px ink border.
- **Focus.** The accent's bar along the header's top and the bold
  name, as today. The tile's border goes from the ink with
  `--mx-glow-box-strong` to the dim ink without a shadow, and the
  focus ring the screen draws around itself (on paper a 2 px frame in
  the accent, louder than anything a waiting tile has) is not drawn on
  a tile's screen: the bar and the cursor say where typing goes.
- **The ladder.** While any tile of the view waits, for a tile that
  neither waits nor has the focus:

  | Tile | Screen | Header |
  |---|---|---|
  | done | 0.8 | 1 |
  | working, quiet, a shell | 0.5 | 0.7 |

  and every tile that does not wait takes the tints a working pane has
  today (12 % on the header, 14 % in the screen). The focus is never
  dimmed. Nothing is dimmed when nothing waits, and nothing is dimmed
  with one tile. Opacity only: no size changes, no neighbour moves.
  With effects off the steps are the same, without the pulse.

### Done: a turn finished, not set to work again

A new, quiet state between *waiting* and *working*. It is not
attention: it raises nothing and is in no inbox.

- **Agent.** Beside `attention` the agent keeps, per pane, when a
  harness last ended a turn: set by a `done`, `idle`, `question` or
  `permission` notification (hooks or the watcher), removed by a
  `working` one, with the pane and with the agent's process. Typing a
  key does **not** remove it: that is the difference from `attention`.
  The listing carries it as `done_at` (unix seconds).
- **Hub.** Passes the field with the pane, like `later_at`. Nothing
  stored.
- **Lens** (`web/src/term/lens.ts`): `status()` gains `done`: a named
  harness, no attention, not working, `done_at` present. It ranks
  below working, so a screen that moves is *working* whatever the
  field says. `glyph` `✓`, word `done`.
- **Everywhere else the lens paints**, the new state is the outlined
  `✓` in the ink where a waiting pane has its filled chip, and nothing
  more: a tab (no glow, no flash; a tab not in the view stays at six
  tenths), the pane list's row, and the status cards, which count it
  under *quiet* with its `✓` in the row. The minimised row is
  untouched.

```mermaid
stateDiagram-v2
  direction LR
  [*] --> quiet
  quiet --> working: prompt submitted, or the screen moves
  working --> waiting: done, idle, question, permission
  waiting --> done: a key into the pane (the notice is seen)
  waiting --> working: an answer is submitted
  done --> working: an answer is submitted
  done --> quiet: the harness exits
  waiting --> quiet: the harness exits
```

```mermaid
sequenceDiagram
    participant X as Harness (hook)
    participant A as Host agent
    participant H as Hub
    participant C as Client
    X->>A: notify done
    A->>A: attention = done, done_at = now
    A->>H: event done
    C->>H: GET /v1/panes
    H-->>C: attention {kind: done}, done_at
    Note over C: the tile glows, the others step back
    C->>H: input: key Down
    H->>A: key
    A->>A: attention removed, done_at kept
    C->>H: GET /v1/panes
    H-->>C: done_at
    Note over C: ✓ in the ink, no glow, nothing dimmed
    X->>A: notify working (prompt submitted)
    A->>A: done_at removed
    Note over C: ring: working
```

## 3. Protocol and API changes

One additive field on a pane in `GET /v1/panes` and wherever a pane is
returned, protocol v1, compatible (a client that does not know it
ignores it; an agent that does not send it draws as today):

```json
{"address": "alice-laptop/work/1.0", "mode": "write", "command": "node",
 "done_at": 1767225600}
```

`done_at`: when the pane's harness last finished a turn, present until
it works again. Independent of `attention`, which may be there too.
Text mode gains nothing (its columns are fixed; the inbox is its
answer). `docs/protocol/v1.md`: the pane object, with the example.

## 4. Security analysis

- **Abuse.** The field says that a harness in a pane is idle since a
  time. That is already known to any token that may read the pane
  (the `done` event, the screen). It rides the listing, so it is given
  for exactly the panes the token reads, by the filter that is there.
- **Grants.** Read. No write path: nothing a client sends sets or
  clears it; it follows the harness's own notifications, which need
  the agent's local socket as today.
- **Input across a boundary.** None new from clients. From a hook: the
  kinds are the existing validated set; the value stored is the
  agent's own clock, never the hook's.
- **Logged.** Nothing new. No pane content, no notice text.
- **Styles.** The state and the glyph come from the client's own
  tables; no value from a hub or host reaches a style or markup.
- **Dimming is not hiding.** A dimmed tile is still read, typed into
  when focused, and audit-logged as before; a tile is never dimmed
  while it has the focus, so nothing is typed into a pane that is hard
  to read.
- **Dependencies.** None.

## 5. Privacy check

Fixtures, screenshots and the stills the look was picked from use the
test environment's names (`alice-laptop`) and invented pane content.
The owner's screenshot stays off the issue.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | a token without read on a pane lists no `done_at` for it; a read-only token gets it and no input of its own changes it | e2e-security | field absent / unchanged |
| 2 | a notification of an unknown kind sets nothing; `done_at` is the agent's clock whatever the hook sends | e2e-security | refused, no field |
| 3 | no notice text, prompt or pane content in the listing's new field or in the agent's and hub's logs of the run | e2e-security | grep clean |
| 4 | `done` sets `attention` and `done_at`; a key clears `attention` only; `working` clears both; harness exit clears both; the field is still there after a hub restart | e2e | as stated |
| 5 | `status()`: done ranks under waiting and working, needs a named harness | unit (vitest) | table |
| 6 | spec 149, four tiles (waiting, working and focused, done, a shell): the status cell is the header's first child; filled chip, ring, outlined `✓` in the ink (not the dim ink, not filled), empty; screenshots `149-waits-{amber,green,paper}.png` | UI | computed styles |
| 7 | spec 149: the waiting tile has the ink border, the outer glow and the ink inside its screen; the focused tile has neither and no ring on its screen; the done tile's screen is at 0.8, the shell's at 0.5 and its header at 0.7, the focused one at 1 | UI | computed styles |
| 8 | spec 149: after the answer nothing is dimmed and the tints are back at 34 %; with one tile nothing is ever dimmed; screenshot `149-calm.png` | UI | computed styles |
| 9 | spec 149: a key into the waiting tile turns it to done (no glow, `✓` on tile and tab); text and Enter to working | UI | as stated |
| 10 | spec 149: two tiles wait, both glow, the focus on one of them keeps its glow and the bar; screenshot `149-two-wait.png` | UI | as stated |
| 11 | spec 149: a question on a header 300 px wide keeps the cell and the whole name and cuts the notice's text; screenshot `149-narrow.png` | UI | name not truncated |
| 12 | specs 88 and 147, amended: the focused tile's border is not the ink and has no glow; the badge is at the header's start; the rest holds | UI | pass |
| 13 | spec 145: a done pane is in the quiet card with its `✓` | UI | pass |
| 14 | effects off: the same steps, no animation on the waiting tile | UI | no running animation |

## 7. Documentation

- `docs/ui-guideline.md`: §1.2 (the table gains *done*; the paragraph
  on cells: the status first, the tile is waiting's, the ladder),
  §1.4 *header* and *tiles*, §1.5 (no new token; the dimming steps).
- `docs/protocol/v1.md`: `done_at`.
- `docs/features/notifications.md`: what clears what, with the state
  diagram above. `docs/features/web-client.md`: *The lens*, tiles.
- An Android parity issue in `muxway-android`.

## 8. Implementation steps

1. Agent and wire: `done_at`, set and cleared; unit tests; the hub
   passes it. Protocol page.
2. e2e tests 1 to 4.
3. Lens: the `done` state, its glyph and word; vitest.
4. The status cell in the tile's and the cell's header, the badge
   moved; the header's shrink order.
5. Styles: the waiting tile, the focus, the ladder, paper; tab, row
   and card for done.
6. Spec 149; specs 88, 147, 145 amended. `make web`.
7. Guideline and feature pages; the Android issue.

## 9. Decided, and still to confirm

Decided by the owner on 2026-12-03:

- the spotlight, with the ink inside the waiting screen and the
  three-step dimming;
- the `✓` of a finished turn in full ink.

Follows from the look picked, said here so it is not a surprise:

- the focused tile loses its glowing frame and the ring around its
  screen; the bar and the bold name stay.

Recommended, and taken as the plan unless the owner says otherwise:

1. **Done is a listing field**, `done_at`, not read from the events
   the client holds: those are lost on a reload once the event leaves
   the hub's ring, and on a hub restart.
2. **Every kind that ends a turn leaves the mark** (`done`, `idle`,
   `question`, `permission`), so a permission prompt looked at and
   left still says *your move*.
3. **The word is `done`**, the glyph's own name in §1.2.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
  - The frame, the ink inside the screen and the steps are drawn only
    among several tiles, as the plan says of the dimming; one tile
    keeps its header's glow and nothing else.
  - The window view's cells have the status cell and the ink inside a
    waiting screen. The steps are the tiles' alone: a window view is
    the host's window, and its cells already glowed whole.
  - A share's guest is not given `done_at` (not in the plan): a share
    is a screen, and already goes without the mail and the directory.
  - The hub drops a `done_at` before time or more than five minutes
    ahead of its clock (the plan said only that the value is the
    agent's clock).
  - A harness that exits without a hook leaves `done_at` on the pane;
    the client draws it only while a harness is named there, so the
    plan's *done to quiet when the harness exits* holds on the screen,
    and a new session at its prompt shows the check until its first
    prompt.
  - Spec 86 is amended too: before its hook the pane is "neither
    calling nor running", which a turn an earlier spec ended there
    still is.
- [x] Security rules (AGENTS.md section 2) hold: one read-only field
  on the listing, by the listing's own filter; no request sets it
  (tests 237, 238)
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated
- Android parity: an issue in `muxway-android`, linked from the pull
  request.

## Test run

Tests 237 to 239 (Go, end to end) and specs 149, 145, 147, 86 and 88
passed on their own in the main environment, with the specs around
them (47, 66, 83 to 86, 90, 99, 100, 105, 109, 118, 128, 131, 132, 136,
137, 146). The whole suite is run by the `e2e` workflow on the pull
request, and recorded as a test run on main after the merge.
