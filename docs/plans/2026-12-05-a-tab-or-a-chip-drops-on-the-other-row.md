# Feature: a tab or a sleeping chip can be dropped on the other row

> Issue [#424](https://github.com/notmarkopadjen/muxway/issues/424).
> Builds on [a sleeping pane's chip drags into the view](2026-12-03-a-sleeping-chip-drags-into-the-view.md)
> (#366) and the strip's own order (#367). Approved by the owner on
> 2026-12-06, every question of section 9 answered as recommended.

## 1. Goal

A tab of the strip and a chip of the minimised row can be dragged into
the view, or let go, which leaves them where they came from. The two
rows do not take each other's drops. The owner asked for both
directions on 2026-12-04:

- **Strip → row.** A tab dropped on the minimised row parks its pane,
  exactly as `_` does: it leaves the strip and the view and becomes a
  chip in the row.
- **Row → strip.** A chip dropped on the strip wakes its pane and makes
  it a tab, and does **not** lay it out as a tile: the view stays as it
  is. This state has no gesture today: a click on a chip wakes and
  opens, a drop into the view wakes and places.

Both are shortcuts to states the owner can already reach. Nothing new
is stored: parked is the listing's `later` flag (one state since
2026-11-11), and the tab's place is the strip's stored order.

Out of scope:

- The other clients. The drags are web-only in `docs/ui-guideline.md`
  today; Android gets a parity issue (section 7), the glasses and MIDP
  have neither a strip to drag along nor a row to drop on.
- The window view. Its strip keeps the host's order and takes no drag,
  and it draws no minimised row; both stay so.
- A tile's header dropped on the **strip** (a tile closed, its tab
  kept). Nobody asked for it.
- A key for *wake without opening*. See question 6.

## 2. Design

All of it is in the web client. The hub and the agent hear the
`later: true` that `_` sends and the `later: false` a click on a chip
sends.

### What is dragged, and what each row takes

The page already knows what is being dragged: `Pane.tsx` holds
`dragging`, the address a tab, a tile's header or a chip reported at
its `dragstart`. Each row is a target for the other row's drags only:

| Dragged | Dropped on the minimised row | Dropped on the strip |
|---|---|---|
| a tab of the strip | parks the pane | reorders the strip (as today) |
| a tile's header | parks the pane (it is `_` on that header) | nothing (as today) |
| a chip of the row | nothing (as today) | wakes the pane; it becomes a tab at the mark |

A drag is a target's business only when the token may do what the drop
means: `canPark(address)`, the rule `_` and the chip's drag already use
(write mode on the pane, on a host whose agent parks). For a tab that
cannot be parked the row is not a target and draws nothing; a chip a
reader sees is not draggable at all, as today.

### Strip → row

- `web/src/components/Minimised.tsx`: the row takes `dropping` (the
  address of a parkable tab or header being dragged, else `null`) and
  `onPark(address)`. While `dropping` is set the whole row is one drop
  zone, drawn as the tiles draw theirs, with the words
  `☾ park for later`. The drop calls `onPark`.
- **The empty row.** The row is not drawn while it has no chips. While
  a parkable tab is dragged it is drawn all the same, as the zone alone,
  so the first pane can be parked this way. It is laid over the bottom
  edge of the tiles, in the place the row takes when it has chips, and
  does not push the view up: a row that appeared under the pointer
  would move every tile's drop zone in the middle of the drag.
- `web/src/pages/Pane.tsx`: `onPark` is `minimise(address)` for a pane
  that is a tile, and `setLater(address, true)` for a tab that is not
  open. That is what `_` calls; the tile leaves as it does for `_`.
- **Where it lands.** The row is not ordered by hand: it is oldest
  parking first (`later_at`, then address). The dropped pane is the
  newest, so its chip is the last one. The row shows no insertion mark.
- **The last tile.** A tab whose pane is the only tile is parked like
  any other, and the view goes back to the pane list, as `_` on the
  last tile does (question 1).
- **A waiting pane** is parked all the same; its chip shows what waits
  underneath, dimmed, as the row already paints it (question 2).

### Row → strip

- `web/src/components/Tabs.tsx`: the strip takes `incoming` (the
  address of a chip being dragged, else `null`) and
  `onIncoming(address, before)`. While `incoming` is set, the strip's
  `dragover` draws the insertion mark it draws for a tab of its own:
  on the nearer edge of the tab under the pointer, or after the last
  tab over the space behind it. The drop calls `onIncoming` with the
  address the mark stands before, or `null` for the end.
- `web/src/pages/Pane.tsx`: `onIncoming` calls `setLater(address,
  false)` and then `reorder(address, before)`, which places that one
  tab in the stored order and moves nothing else. It does not call
  `go`: no tile is opened, the focus stays, the arrangement stays.
- The wake counts at once (`parking`), as a click's does: the chip
  leaves the row and the tab is in the strip while the request is on
  its way. If the hub refuses, the existing error path runs: a toast,
  the tab goes back to the row, and the place kept for it in the order
  does no harm (a later wake lands there).
- **A talk group.** The strip draws a group's tabs together. A chip
  dropped among them lands where the strip's own reorder would put a
  tab dropped there; nothing new is decided for groups.
- **More tabs than fit.** The mark stands among the tabs that are
  drawn, as it does for a tab of the strip's own; nothing is added to
  scroll the strip under a drag.

### A tile that shows a parked pane

For a token that may wake, there is none to consider: the row is the
parked panes *less the tiles*, and a tile whose pane is parked is
either woken by the view (it opened it parked) or leaves for the row
(another client parked it). So a chip is never also a tile, and a chip
dropped on the strip never has a tile to answer for.

A reader's view can hold a tile of a parked pane, with the `later`
mark; its tab stays in the strip because the reader cannot wake it.
Neither drop exists for a reader, so that tile and that tab are as
they are today.

### Read-only tokens

A reader can neither park nor wake. A tab of a pane the token cannot
write does not make the row a target; a chip is not draggable. The
titles say why, as the chip's does now. This is comfort: the hub
refuses the mark with 403 whatever the client draws.

### Touch

The drags are the browser's own (`draggable`), which a touch screen
starts with a long press. Nothing is added for touch.

```mermaid
sequenceDiagram
    participant O as owner
    participant S as strip
    participant R as minimised row
    participant P as Pane page
    participant H as hub
    participant A as host agent
    Note over O,A: strip → row
    O->>S: press a tab and drag
    S->>P: dragging = the tab's address
    P->>R: dropping = address (the token may park it)
    R->>R: draws the zone, also when it has no chips
    O->>R: drop
    R->>P: onPark(address)
    P->>H: POST /v1/panes/{address}/later {"later": true}
    H->>A: forward (write grant checked)
    A-->>H: 204
    P->>P: the tile, if there was one, leaves; the chip is last in the row
    Note over O,A: row → strip
    O->>R: press a chip and drag
    R->>P: dragging = the chip's address
    P->>S: incoming = address
    S->>S: insertion mark between two tabs
    O->>S: drop
    S->>P: onIncoming(address, before)
    P->>H: POST /v1/panes/{address}/later {"later": false}
    H->>A: forward (write grant checked)
    A-->>H: 204
    P->>P: the tab stands at the mark; no tile opens, focus and arrangement stay
```

```mermaid
stateDiagram-v2
    [*] --> tab: awake, in the strip
    [*] --> chip: parked, in the row
    tab --> tile: click, or a drop into the view
    tile --> tab: the tile is closed
    tab --> chip: `_`, or dropped on the row
    tile --> chip: `_`, or its tab or header dropped on the row
    chip --> tile: click, or a drop into the view (wakes)
    chip --> tab: dropped on the strip (wakes, no tile)
    chip --> chip: hub refuses the wake (toast)
    tab --> tab: hub refuses the mark (toast)
```

Stored: nothing new. The tab's place is the strip's order, kept in the
browser and on the desk as a reorder already keeps it.

## 3. Protocol and API changes

None. The drops send the existing `POST /v1/panes/{address}/later`,
once each, with `{"later": true}` or `{"later": false}`.

## 4. Security analysis

- **What an attacker gains.** Nothing new reaches the hub: two requests
  that exist, under the grant they already need (write on the pane).
  Parking and waking type nothing into a pane.
- **Authorisation.** The hub checks the write grant on every mark and
  refuses a reader's with 403. The client's rule (no target, no drag
  without the grant) is comfort and not a control; tests 1 and 2 show
  the hub's refusal still stands.
- **Input across a trust boundary.** The address that travels is the
  one the tab or chip was painted from, held in the page's state.
  Nothing is read from `dataTransfer`, which carries an empty string:
  a drag that starts in another page, window or program sets no
  `dragging`, so neither row is a target for it and its drop does
  nothing. The `before` address of a strip drop never leaves the
  browser except as the order the desk already stores.
- **Logging.** The host's audit log records each mark as it does now:
  who, when, which pane. No pane content and no secret is involved.
- **Dependencies.** None.

## 5. Privacy check

The specs use the test environment's hosts (`alice-laptop`,
`bob-desktop`) and synthetic panes; the screenshots are taken there.

## 6. Test plan

A new browser spec with the next free number, here called
`151-row-drop.spec.ts`.

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | A reader drags a tab over the row and a chip over the strip | e2e-security | the row shows no zone, the chip has `draggable="false"`, both titles name the reason, the listing unchanged, no POST; screenshot `151-reader` |
| 2 | A reader's own `later: true` and `later: false` for those panes | e2e-security | 403 both, the marks unchanged on the host |
| 3 | What the two drops send | e2e-security | one POST each, bodies `{"later":true}` and `{"later":false}`, no token, pane text or order in them |
| 4 | A `drop` event on each row with no drag of this page behind it (a synthetic drop carrying an address in `dataTransfer`) | e2e-security | nothing parks, nothing wakes, no POST |
| 5 | A tab of a pane on a host whose agent does not park, dragged over the row | e2e-security | no zone, no POST |
| 6 | A tab of a pane that is not open, dropped on the row | UI | parked on the host, the tab gone, the chip last in the row, the tiles unchanged; screenshot `151-park-tab` |
| 7 | A tab whose pane is one of two tiles, dropped on the row | UI | parked, its tile gone, the other tile fills the view, the chip in the row |
| 8 | A tile's header dropped on the row | UI | as test 7 |
| 9 | The empty row: no chips, a tab dragged | UI | the zone is drawn over the tiles' bottom edge, no tile changes size; the drop parks; after the drag with no drop the zone is gone; screenshot `151-empty-row` |
| 10 | The only tile's tab dropped on the row | UI | parked, the view is the pane list (as `_` does) |
| 11 | A waiting pane's tab dropped on the row | UI | parked without a question, the chip shows the kind underneath |
| 12 | A chip dropped between the second and third tab | UI | awake in the listing, a tab in third place, `data-panes` and the focused tile unchanged, exactly one `later` request; the place holds after a reload; screenshot `151-wake-tab` |
| 13 | A chip dropped on the space after the last tab | UI | awake, the last tab, the view unchanged |
| 14 | The hub refuses the wake (the grant taken away between the listing and the drop) | UI | the toast, the chip back in the row, no tab |
| 15 | A tab dragged along the strip, a chip dropped on a tile, a chip clicked (specs 105, 118, 131, 143 and the strip's reorder spec, unchanged) | UI | as today |
| 16 | The mark and the zone are drawn only during their drag | UI | no `data-drop` on any tab and no zone after `dragend`, for a drop and for a drag let go elsewhere |

## 7. Documentation

- `docs/ui-guideline.md`, first, before anything is bound:
  - §1.4 *strip*: it takes a chip of the minimised row, which is woken
    and stands where the mark showed, with no tile.
  - §1.4 *minimised row*: it takes a tab of the strip or a tile's
    header, which parks the pane; it is drawn as the target while such
    a drag is on, also with no chips.
  - §3 *minimise* (web column): `a tab or a header dragged onto the
    minimised row`.
  - §3, a new row: *wake into the strip: a parked pane becomes a tab
    again and no tile opens* — web: drag the row's tab onto the strip
    (a mark shows where it lands); Android, glasses, MIDP: `—` until
    the parity issue.
  - §3 *reorder the strip*: the mark also shows for a chip.
- `docs/features/web-client.md`: the strip's and the row's paragraphs,
  with the sequence and the state diagram above.
- `docs/features/notifications.md` (later): one line each way.
- **Android parity.** One issue in `muxway-android`, written once the
  questions here are answered and not before: *a header or a chip can
  be dropped on the other row*. It depends on muxway-android#137 (the
  chip's drag into the view), which gives the chip its drag there. It
  has one thing of its own to settle: on Android a header let go on the
  strip opens the pane menu today, so the strip takes only a chip's
  drop, and the row takes a header's. The glasses and MIDP need none.

## 8. Implementation steps

1. `docs/ui-guideline.md`: the rows of section 7.
2. `Minimised.tsx` takes `dropping` and `onPark` and draws the zone,
   with chips and without; `Pane.tsx` passes them. Tests 1 to 11.
3. `Tabs.tsx` takes `incoming` and `onIncoming` and draws the mark;
   `Pane.tsx` wakes and places. Tests 12 to 16.
4. The feature pages; `make web` for `web/dist`.
5. The spec alone locally, then the pull request; the run recorded and
   the plan's last section filled in.
6. The Android parity issue.

## 9. Questions for the owner

**Answered by the owner on 2026-12-06: every recommended answer below
is the decision.**

The first four are the issue's own. Each has the answer this plan is
written to; another answer changes the lines named.

1. **The only tile's tab is dropped on the row.** Park it and go back
   to the pane list, as `_` on the last tile does, or refuse the drop?
   *Recommended: the same as `_`.* One meaning for one action; a
   refused drop would need a rule and a message of its own.
2. **A waiting pane's tab is dropped on the row.** Park it all the
   same, or ask first? *Recommended: park it, no question.* `_` does
   not ask, the chip shows what waits underneath, and parking a pane
   that calls is the main reason to park.
3. **A chip dropped on the strip: is the place honoured?**
   *Recommended: yes, at the mark.* The strip is the owner's order and
   already draws the mark for its own tabs; always joining at the end
   would make the drop on a long strip land out of sight.
4. **Panes of another host or hub than the view's.** *Recommended: no
   difference.* Parked is per pane and the grant is per pane; a tab of
   a host whose agent does not park is simply no target.
5. **The empty row as a target: laid over the view, or pushing it up?**
   *Recommended: laid over the bottom edge of the tiles, no reflow.*
   A row that appears mid-drag moves the tiles' drop zones under the
   pointer.
6. **A key for the new state.** Parking has `_`; *wake without
   opening* would be drag-only, in a keyboard-first client.
   *Recommended: none in this issue.* If one is wanted it goes into the
   guideline's table first; `Shift+click` on a chip is the nearest free
   gesture, the inbox's *wake* the nearest existing one.
7. **A tile's header on the row.** The issue says a header "behaves as
   a tab from the strip". *Recommended: yes for the row* (it is `_`),
   *and nothing new for a header on the strip.*

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations, and what the plan did not say:

- **The last tile.** `_` on the last tile shows the next awake pane of
  the strip in it and goes back to the list only when none is awake.
  The drop does exactly that, since it calls what `_` calls; the plan's
  "goes back to the pane list" was the short form.
- **The spec** is `web/e2e/151-row-drop.spec.ts`, five tests for the
  sixteen rows: the reader (rows 1, 2); a drop with no drag behind it
  and a host that does not park (4, 5); a tab parked, the empty row,
  the waiting pane, the wake at the mark, after the last tab and
  across a reload, a click still opening (3, 6, 9, 11, 12, 13, 15, 16);
  a tile's tab and header and the last tile (7, 8, 10); the refused
  wake (14). Row 3's bodies are asserted wherever a drop is made.
- **Row 5** has no host in the test environment whose agent does not
  park: the page is handed its hosts without the `later` flag
  (`page.route`), which is what it would read from such a host.
- **Row 14** answers the wake with 403 in the same way; the hub's own
  refusal of a reader is row 2.
- **Spec 143** dropped a row's tab on the strip as a place that takes
  nothing. It no longer does that; the keys are still such a place.
- A tab's title says that it parks by a drag onto the row, or why it
  does not, and a tile header's title names the row; the row's tab
  names the strip.
- The strip forgets a drag of its own when the dragged tab leaves it
  under the drag (parked by the drop): that tab's `dragend` is not
  promised once it is gone from the page.
- **Found by the spec, and fixed here:** a pane woken a moment ago and
  parked again before the listing was read anew was not parked. The
  page compared the wish with the listing's older word, took the pane
  for parked already and sent nothing; `_` right after a wake had the
  same fault, and so had a wake right after `_`. `setLater` now
  compares with the mark as it stands with what was asked for.
- Screenshots beyond the plan's: `151-wake-mark`, `151-park-header`.
- The Android parity issue is not opened here: its title and body are
  handed to the owner with this work.

## Test run

Run [#459](https://github.com/notmarkopadjen/muxway/issues/459): **passed**, 400 tests, 0 failed, 0 skipped, at `79f0229`
(`test-runs/20261206-195757-79f0229`), the whole suite on the
development machine. The run before it at that commit failed one
browser spec this work does not touch (124, a toast that did not show
in time), which then passed twice on its own; an earlier one ran on a
loaded machine. The pull request's smoke run passed in CI.
Spec 151's screenshots: `151-reader`, `151-empty-row`, `151-park-tab`,
`151-wake-mark`, `151-wake-tab`, `151-park-header`.
