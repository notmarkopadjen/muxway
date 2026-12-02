# Feature: a pane fit sizes the window from the asks, and a size not given is said so

> Issue [#368](https://github.com/notmarkopadjen/muxway/issues/368).

## 1. Goal

Three tiles of one window, each sending its own fit, ratchet that window
outward: asks of 83 columns left a window **1374 columns** wide, two panes
at 1247 and one at **1 column** against a floor of 20. The host answered
`result=ok` to every one of them. The client compared what it asked with
what came back, saw the difference, called the tile *held* and drew it at
about 5 % of the chosen font. Nobody recorded a failure and the person got
text too small to read.

This fixes the four faults the issue names:

1. a pane fit grows the window without bound;
2. `ResizePane` returns success after giving up;
3. the floor of 20 columns and 5 rows is attempted, not guaranteed;
4. the window-group fit was not used here (why, below), so the per-pane
   path was reached at all.

And the seatbelt: a tile is never drawn below a readable share of the
chosen font.

Out of scope, and why:

- **Releasing windows.** Nothing in a browser hands a window back and
  that does not change.
- **The other clients.** Android, the glasses and MIDP send pane fits
  too and gain the bounded window for free, from the host. The client
  side here (the *held* word, the font floor) is the web client's; the
  guideline change carries it to the others in their own repositories.
- **Changing who wins.** The pane asked for last still wins where two
  asks cannot both be had. Only the window's size stops being a
  function of its own past.

## 2. Design

### 2.1 Today: the window grows by a shortfall, a fit at a time

`resizePaneOnce` reads the window and the pane, and on an axis the pane
shares it **grows the window by what the pane lacks**:

```
nw = ww + (want - pane)      when want > pane
```

`ResizePane` then replays every other pane's remembered fit, sizes this
pane last so it wins, and goes round up to four times. Each tile's fit
makes its own pane the winner, the window keeps the growth the previous
winner caused, and three tiles taking turns walk the window outward.
Nothing is a function of the asks alone, so nothing settles:

```mermaid
stateDiagram-v2
    [*] --> W257: window 257, panes 126 + 126
    W257 --> W341: fit %A 83 — %A lacks, window grows
    W341 --> W424: fit %B 83 — %B lacks, window grows
    W424 --> W1374: fit %C 83 … and round again
    W1374 --> W1374: round == 3 → return nil (ok)
```

### 2.2 The fix: the window is what the asks need, computed once

The agent already keeps every fit of a window (`a.fits[windowID]`) and
hands the others to `ResizePane`. So the host knows the whole set of
asks and does not have to discover it by pushing panes about. One pure
function builds the target layout from the asks, and one resize applies
it:

```mermaid
sequenceDiagram
    participant C as Client (a tile)
    participant H as Hub
    participant A as Host agent
    participant T as tmux
    C->>H: POST /v1/panes/{address}/resize {"cols":83,"rows":57}
    H->>A: resize {pane, cols, rows}
    A->>A: asks = the window's remembered fits + this one (last)
    A->>T: window layout, pane sizes
    A->>A: FitLayout(layout, asks, last) → layout', w, h
    A->>T: resize-window w×h + select-layout layout'
    A->>T: list-panes — is this pane at its ask?
    A-->>H: {"pane": {...}} + held when it is not
    H-->>C: 200 {"pane": {...}, "held": true}
```

`FitLayout(layout, asks, last) (layout string, w, h int, err error)` in
`internal/tmux/layout.go`, over the layout tree, bottom up:

- **a leaf** wants its ask when it has one, else the size it has, never
  under `floorCols` × `floorRows`;
- **along a split's axis** the cell wants the sum of its children plus a
  separator each. If some child holds no asked pane, that child takes
  the slack when the cell is larger (the neighbours keep their sizes,
  as the protocol says today); if every child holds an ask, the cell is
  exactly the sum, so a fitted pane never keeps what its client did not
  ask for;
- **across a split's axis** the cell takes the value from the child
  holding the **last** ask, else the largest ask, else the largest size
  held, and never less than that subtree's `least()`. Children are
  scaled to it with the floor kept, as `scaleFloor` does;
- the **window** is the root's size, but never smaller than it is now
  when an unfitted pane can absorb the difference — a fit that shrinks
  a pane still leaves the window alone and gives the rows to the
  neighbour, which is what the protocol describes and what
  `TestFlow58` pins.

The shape is never touched: the same tree, the same pane order, only
sizes. A pane fit therefore still moves nothing and still needs a write
grant on **this** pane only.

The result is a function of the asks, the layout and the unfitted panes'
current sizes. It is idempotent: sending the same three asks again, in
any order, gives the same window. That is the invariant the ratchet
broke, and it is what the unit tests check.

The owner's window, rebuilt by this rule: three asks of 83 columns, two
panes not open at the floor →

```
window 167x57 (not 1374)   %A 83  %D 20  %E 62  %F 83  %G 83
```

`ResizePane` loses its four rounds, its `GrowLayout` calls and its
replaying of the others' fits one at a time: it unzooms, reads, computes,
resizes once, and checks.

### 2.3 A size not given is said so

After the single resize the host lists the panes and compares this pane
with its ask. Not at it → the answer carries `"held": true` and the
audit line carries `held=true`; the resize is still `200`, since the
window was sized and the other panes were given what they could have.

```
op=resize pane=%A cols=83 rows=57 held=true result=ok client=<label>
```

The client stops guessing:

- the answer says `held` → the tile is held, and the header says so
  with the holder's words as today;
- the answer says nothing (an older agent) → the old comparison of the
  ask with the size that came back stands, so a mixed estate keeps
  working;
- **no answer yet** → the tile says *sync*, never *held*. Today three
  seconds of silence turn into *held*, which tells the person a window
  is holding when nothing is: a slow agent, a hub away, a resize that
  has not landed yet. The frame handling does not change — the tile
  still shows the last good frame for those three seconds and then the
  live one — only the word and the scaling trigger.

### 2.4 The readability floor

`fontFor` clamps at 6 px, which is how 59 columns of box drew a 143
column pane. The chosen font is a setting; scaling may bend it, not
erase it:

```js
// before: Math.max(6, Math.min(byW, byH, c.px * 1.6)) * scale
// after:  Math.max(c.px * MIN_SHARE, Math.min(byW, byH, c.px * 1.6)) * scale
const MIN_SHARE = 0.5;   // never below half the chosen size
```

Below half, the tile stops shrinking and the pane is **clipped**, which
is what `.mx-screen` already does sideways (`overflow: hidden auto`) and
what the stylesheet already says it does for a wide glyph. The header
already carries the pane's size next to *held*; its tooltip gains *wider
than the tile* while the floor is in force, so the clipping is named
rather than silent.

Alternatives considered, for the record: letting the tile scroll
sideways (a terminal that scrolls sideways is not a terminal), and
keeping no floor (today's fault). **This is the decision the issue asks
for and it belongs to the owner** — the guideline sentence is written
either way.

### 2.5 Why the window-group fit was not used (fault 4)

It was declined, correctly, by `fitsWindow` in `web/src/pages/Pane.tsx`:

```js
const fitsWindow = (g) => g.writable && !refusedFits.includes(keyOf(g));
// g.writable = every *listed* pane of the window is mode === 'write'
```

The group fit lays the window out — the panes not open go in a stack at
the right — and moving panes needs a write grant on every pane of the
window, so a window holding a read-only or unexposed pane cannot take
it. The owner's window had five panes and three tiles; one of the two
others was not writable, so the view fell back to per-pane fits, exactly
as the guideline says it should. The fault is not that it fell back; it
is that the per-pane path was unbounded, which §2.2 fixes.

One thing is worth saying out loud, so no-one has to read the source to
learn it: the tile's *held* tooltip names the reason the window could
not be fitted as one — *a pane of this window is read-only*. No new
state; the group is already computed.

## 3. Protocol and API changes

`POST /v1/panes/{address}/resize` answers one new, optional field:

```json
→ 200 {"pane": {"address": "alice-laptop/work/0.1", "width": 59, "height": 57, ...}, "held": true}
```

`held` is `true` when the host could not give the pane the size asked
(pane or window scope); it is **absent** otherwise. Additive and
compatible: v1 stays v1, a client that ignores it behaves as today, and
an agent that never sends it is read as today. The agent↔hub wire
answer carries the same flag.

The pane-scope paragraph of the spec is rewritten to describe the
computed window ("the window is what the window's asks need, never what
an earlier fit left behind") in place of "the window grows by what the
pane lacks".

## 4. Security analysis

- **What abuse gains.** Nothing new is exposed. A resize is already a
  write; `held` says only whether the host gave the size asked, which
  the answer's own `width`/`height` already reveal to the same caller.
- **Grants.** Unchanged: a write grant and a pane marked for writing.
  The fit keeps the window's shape and pane order, so it still needs no
  grant on the neighbours — the check that a layout which *moves* panes
  needs write on every pane of the window is untouched and is tested
  again here.
- **Input across the boundary.** `cols` 20–500 and `rows` 5–300 as
  today. The asks `FitLayout` works from are the host's own memory of
  past fits, already bounds-checked, plus the layout string tmux gave;
  both are parsed by the existing parser, which rejects a shape it does
  not understand. The computed window is bounded by the asks: at most
  8 panes × 500 columns, so no ask can walk the window anywhere.
  A `select-layout` is built by our own printer, never from client text.
- **Logged.** `held=true` beside the existing `cols`, `rows`, `scope`
  and `client`. No pane content, no path, no secret; the client label is
  the one already recorded.
- **Dependencies.** None added.
- **Denial of service.** The rate limit (eight at once per window, then
  one a second) is unchanged, and the work per resize goes *down*: one
  `resize-window` and one `select-layout` instead of up to four rounds
  of per-pane resizes.

## 5. Privacy check

The plan, the tests and the docs use `alice-laptop`, `work` and pane ids
only. The e2e tests build their own tmux server and panes. No real host,
session, person or path appears, and the screenshots are of the test
environment. The issue's own numbers (1374, 1247) are sizes, not
identifiers.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | A pane fit still needs a write grant and a write mark | e2e-security | `403 read_only`, nothing resized (existing 52, kept green) |
| 2 | `cols`/`rows` outside 20–500 / 5–300 refused; the burst limit holds | e2e-security | `400`, `429` (existing 53, kept green) |
| 3 | A pane fit in a window holding a read-only pane sizes it and moves nothing | e2e-security | `200`, pane order and shape unchanged, the read-only pane never swapped |
| 4 | A layout that moves panes still needs write on every pane | e2e-security | `403 read_only` (existing, kept green) |
| 5 | No answer and no log line carries a token, a path or pane content | e2e-security | `held=true` only; the audit line is `op=resize pane=%A cols=.. rows=.. held=true result=ok` |
| 6 | `FitLayout` is idempotent: three asks applied in any order, twice | unit | the same layout and window size every time |
| 7 | `FitLayout` keeps every pane at or above the floor | unit | no cell under 20×5, including the 1-column case from the issue |
| 8 | `FitLayout` keeps the shape and the pane order | unit | `SameShape` holds, `LayoutPanes` unchanged |
| 9 | `FitLayout` gives the last ask exactly, where two cannot both be had | unit | the last-asked pane is at its ask; another asked pane is not |
| 10 | Three pane fits of a five-pane window settle (the issue's repro) | e2e | window ≤ the asks + the floors + separators (not 1374), every pane ≥ floor, stable over a second round |
| 11 | A fit the host cannot give answers `held: true` and audits `held=true` | e2e | the field is there, and absent when the size was given |
| 12 | The old shared-axis behaviour still holds | e2e | `TestFlow58`, `TestFlow59`, `TestFlow171` unchanged and green |
| 13 | A tile says *held* on the host's word | UI (`99-held.spec.ts`) | header reads *held*; screenshot `held-host-word.png` |
| 14 | A tile with no answer says *sync*, not *held* | UI | header reads *sync* past three seconds; screenshot `sync-no-answer.png` |
| 15 | A held tile is never drawn below half the chosen font | UI | computed `font-size` ≥ 0.5 × chosen; screenshot `held-font-floor.png` |
| 16 | The group fit declined says why in the tooltip | UI | *a pane of this window is read-only*; screenshot `held-why.png` |

## 7. Documentation

- `docs/protocol/v1.md`: the resize endpoint — the pane scope rewritten,
  `held` in the answer, the audit line's new word.
- `docs/ui-guideline.md`, the *size* row: *held* is the host's word; a
  tile with no answer yet says *sync*; the readability floor and what a
  tile does below it.
- `docs/features/web-client.md` (the page that describes the tiles and
  their fitting): the same, in prose, with the state diagram of §2.1
  replaced by the settled one.
- The plan's own review and test-run sections, filled in at the end.

## 8. Implementation steps

1. `FitLayout` in `internal/tmux/layout.go`, with its unit tests (6–9).
2. `ResizePane` rebuilt on it: one resize, the floor by construction,
   and the pane's size afterwards returned to the caller.
3. The agent: `held` from that comparison into the wire answer and the
   audit line; the hub passes it through to the HTTP answer.
4. The e2e tests 3, 5, 10, 11, with 12 kept green.
5. The web client: `held` taken from the answer, the three-second
   timeout saying *sync*, the `fontFor` floor, the tooltip reasons.
6. The browser specs 13–16.
7. The docs of §7, in the commits that change the behaviour they
   describe.
8. `make e2e`, the run recorded, the plan's two closing sections filled.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations from the plan, and why:

- **`FitLayout` reads the layout as rigid and elastic cells**, which §2.2
  describes in words but not in those terms: a pane with an ask is rigid
  at it, a pane without one keeps what it has and gives or takes what
  the asks need; a split along its own axis is elastic when any child is
  (the slack goes there), across it when every child is. The rule that
  came out of it is the one the plan asked for — the window is a
  function of the asks, the layout and the unfitted panes' sizes, and
  the same asks give the same window in any order.
- **`GrowLayout`, `layoutCell.grow` and `layoutCell.shift` are gone**
  with the loop that used them, along with their two unit tests. The
  plan did not say to remove them; nothing else called them.
- **`gofmt` realigned a struct's comment column in `internal/agent/
  agent.go`.** The file was not gofmt-clean on `main` (`make lint` runs
  `go vet`, not `gofmt`), so writing it back formatted it. Whitespace
  only.
- **No state diagram was replaced in `docs/features/web-client.md`**:
  the page has none. The prose says it instead, and the plan's own §2.1
  diagram records the fault.
- **A pane-scope fit now almost never answers `held`**, because the pane
  asked for last gets its ask by construction; the flag earns its keep
  at window scope (the floor forcing a larger window) and for older
  agents' clients. Test 11 therefore pins it at window scope. The
  tile's *held* for a pane a later sibling's fit moved is still the
  client's own reading, which is what the guideline says.
- **Test 5 (no secret in any answer or log)** is the suite's own
  `TestSec15_NoSecretInAnyLog`, which searches every log of the run for
  every secret it made; test 236 adds that both audit lines carry
  `held=true` once and nothing else.

## Test run

[Run 20261202-171627-abc2cd3](https://github.com/notmarkopadjen/muxway/issues/378):
**passed**, 333 tests, 0 failed, at `abc2cd3` (the commits after it are
comments and this page). The run holds the logs of every component, the
browser specs' screenshots — `140-sync-no-answer.png`,
`140-font-floor.png`, `99-held.png` among them — and their traces.
