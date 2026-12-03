# Feature: a sleeping pane's chip drags into the view, and the drop wakes it

> Issue [#366](https://github.com/notmarkopadjen/muxway/issues/366), with
> the owner's decision of 2026-12-01: **the drop wakes the pane: one
> action**, no half state, and a reader cannot drag.

## 1. Goal

A tab of the strip can be dragged onto the view and its pane lands where
the drop says. A chip of the minimised row cannot: it only takes a
click, which wakes the pane and adds it as the last tile. The owner who
wants a parked pane in a particular place has to wake it first and then
move it.

After this change a chip is dragged like a tab. The drop wakes the pane
and places it in one action:

- the middle of a tile: the pane takes that tile's place;
- an edge of a tile: the pane comes in beside, while there is room for
  one more (with eight open the whole tile is its middle);
- a divider: the pane is laid across that split.

There is never a tile that holds a pane still parked and not being
woken. A chip the token cannot wake is not draggable.

Out of scope: the other clients (a tab dragged onto the view is
web-only in `docs/ui-guideline.md`, so the chip's drag is too); dragging
a chip onto the strip to wake it without a place (a click does that);
the row's click, which keeps what it does today for everyone.

## 2. Design

All of it is in the web client; the hub and the agent hear the same
`later: false` a click on the chip sends today.

- `web/src/components/Minimised.tsx`: the row takes `canDrag(address)`
  and `onDragPane(address | null)`. A chip with `canDrag` is
  `draggable`; its `dragstart` sets the same empty `text/plain` and
  `move` a tab does and reports the address, its `dragend` reports
  `null`. Its title says so. A chip without `canDrag` has
  `draggable={false}` and its title says why.
- `web/src/pages/Pane.tsx`: the row is given `canPark` (write mode on
  the pane, on a host whose agent parks: the rule minimise already
  uses) and `setDragging`. The view then treats the chip as it treats a
  tab of a pane not open, which the tiles and dividers already accept.
  The two places that bring such a pane in (the tile's drop, the
  divider's drop) call `setLater(from, false)` first; for a pane that is
  not parked that is a no-op, so a tab's drop is unchanged.
- The wake is sent only when the pane is placed. A drop that is refused
  (a divider with eight tiles open) or lands where nothing takes it
  (the strip, the row, the keys) leaves the pane parked.
- The wake counts at once, as a click's does (`parking`), so the chip
  leaves the row and the tile shows no `later` mark while the request
  is on its way. If the hub refuses it, the existing error path runs:
  a toast, and the listing decides.

```mermaid
sequenceDiagram
    participant O as owner
    participant R as minimised row
    participant V as view (tile or divider)
    participant H as hub
    participant A as host agent
    O->>R: press a chip and drag
    R->>V: dragging = the chip's address
    O->>V: drop on a middle, an edge or a divider
    alt the drop places the pane
        V->>H: POST /v1/panes/{address}/later {"later": false}
        H->>A: forward (write grant checked)
        A-->>H: 204
        V->>V: the tile takes its place, focused
        H-->>V: listing: later gone, the chip leaves the row
    else refused, or dropped where nothing takes it
        V->>R: dragging = null, the pane stays parked
    end
```

```mermaid
stateDiagram-v2
    [*] --> parked: chip in the row
    parked --> dragged: dragstart (token may wake it)
    dragged --> parked: dragend with no place
    dragged --> tile: drop placed, wake sent
    tile --> parked: hub refuses the wake (toast)
    tile --> [*]: listing confirms awake
```

A reader's click on a chip keeps today's behaviour (the tile opens with
the `later` mark, spec 131): the issue's rule is about the drag, and the
click is not changed here.

## 3. Protocol and API changes

None. The drop sends the existing `POST /v1/panes/{address}/later` with
`{"later": false}`, once.

## 4. Security analysis

- Nothing new reaches the hub: one request that exists, under the grant
  it already needs (write on the pane). The hub refuses a reader's mark
  with 403 today, whatever the client draws.
- The client-side rule (`draggable` off without the grant) is comfort,
  not a control; the test below shows the hub's refusal still stands.
- The address that travels is the one the chip was painted from, held
  in the view's state as a tab's is; nothing is read from
  `dataTransfer`, so a drag from another page or window brings nothing.
- Logging: the host's audit log records the mark as it does now. No
  pane content and no secret is involved.
- No new dependency.

## 5. Privacy check

The spec uses the test environment's hosts (`alice-laptop`,
`bob-desktop`) and synthetic panes; the screenshots are taken there.

## 6. Test plan

A new browser spec, `web/e2e/143-chip-drop.spec.ts`.

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | A reader's chip is not draggable; dragging it onto a tile changes nothing and sends no request other than reads | e2e-security | `draggable="false"`, the title names the reason, one tile still, no POST; screenshot `143-reader` |
| 2 | A reader's own `later: false` for that pane | e2e-security | 403, the pane still parked on the host |
| 3 | No token, pane text or secret in what the drop sends | e2e-security | the one POST's body is `{"later":false}` |
| 4 | A chip dropped on the right part of a lone tile | UI | two columns, the pane on the right and focused, awake in the listing, the chip gone, exactly one `later` request; screenshot `143-chip-edge` |
| 5 | A chip dropped on a tile's middle | UI | the pane takes that tile's place, the count unchanged, awake; screenshot `143-chip-middle` |
| 6 | A chip dropped on a divider | UI | the pane laid across that split, awake; screenshot `143-chip-across` |
| 7 | A chip dropped on the strip, and let go on its own row | UI | nothing changes, the pane still parked, no POST |
| 8 | Eight tiles open: a chip on a divider is refused, on a tile's edge takes the tile's place | UI | refused: the toast, the pane still parked, no POST; the edge: eight tiles, the pane awake |
| 9 | The tile never shows the `later` mark between the drop and the listing | UI | `pane-later` absent on the new tile from the moment it is up |
| 10 | A click on the chip still wakes the pane as the last tile (specs 118 and 131 unchanged and passing) | UI | as today |

## 7. Documentation

- `docs/ui-guideline.md`: the *minimised row* and *tiles* rows of §1.4,
  and the gesture rows *swap two tiles, or split a tile's place*, *lay a
  tile across* and *minimise* (web column): a chip drags as a tab does
  and the drop wakes it; Android, glasses and MIDP unchanged.
- `docs/features/web-client.md`: the minimised row's paragraph, with the
  sequence diagram above.
- `docs/features/notifications.md` (later): one line, that a chip
  dropped on the view wakes the pane.

## 8. Implementation steps

1. `Minimised.tsx` takes `canDrag` and `onDragPane`; `Pane.tsx` passes
   them and wakes on the two drops. Unit and lint clean.
2. Spec 143, tests 1 to 10.
3. The guideline and the feature pages; `make web` for `web/dist`.
4. `make e2e`, the run recorded, the plan's last section filled in.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations, all in the spec:

- Test 7 drops the chip on the strip and on the keys. "Let go on its own
  row" is not driven: a press and release on the chip itself is a click,
  which wakes the pane by design.
- Test 8 builds its eight tiles from window 0, with the parked pane
  alone in window 1. With tiles from the parked pane's own window the
  host renumbers that window under the view and a tile closes or the
  parked pane is woken: an older fault, written up as
  [#392](https://github.com/notmarkopadjen/muxway/issues/392) and not
  touched here.
- Test 9 watches the new tile with a `MutationObserver` from before the
  drop until the listing confirms, rather than one check after it.
- Test 10 is specs 105, 118 and 131, unchanged.

The owner's answer to the plan's open point: a reader's click on a chip
is left as it is.

## Test run

Run [#393](https://github.com/notmarkopadjen/muxway/issues/393): **passed**, 333 tests, 0 failed, 0 skipped, at `f923b06`
(`test-runs/20261203-041426-f923b06`). Spec 143's screenshots:
`143-reader`, `143-chip-edge`, `143-chip-middle`, `143-chip-across`,
`143-chip-eight`.
