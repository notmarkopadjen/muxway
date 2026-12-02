# Feature: the strip keeps the owner's order, and holds still under a pressed tab

> Issue [#367](https://github.com/notmarkopadjen/muxway/issues/367), with
> the owner's decision of 2026-12-01: **the pull draws the group; it
> never rewrites the stored order.**

## 1. Goal

A tab dragged from the strip onto the view dropped a different pane
than the one pressed. The drop was right; the address that travelled
was wrong, because the strip reordered itself between the press and the
start of the drag.

After this change:

- a talk group's pull is a *render*: it decides where tabs are drawn and
  writes nothing, in the browser or on the hub;
- nothing on the strip moves under a pointer that holds a tab, from the
  press to the release or the drag's end;
- the keys that walk the strip walk it as it is drawn.

Out of scope: #366 (a parked pane's chip cannot be dragged), the window
view (it never stored an order), the other clients (none stores a tab
order; the guideline's line is shared and is updated).

## 2. Design

### 2.1 The fault

`Tabs.tsx` persisted the pull with an effect that had no dependency
array: after every render it compared the drawn order with the stored
one and called `reorder` for the first difference, which wrote
`mx-tab-order` and the desk. A browser fires `dragstart` on whatever is
under the pointer when the drag threshold is crossed, not on what was
pressed.

```mermaid
sequenceDiagram
    participant O as owner
    participant S as strip
    participant L as listing
    O->>S: press tab B (order A B C)
    L-->>S: A and C talk: a group
    S->>S: effect: reorder(C, B), order A C B
    O->>S: pointer moves past the threshold
    S-->>O: dragstart on C, the tab now under the pointer
    O->>S: drop on a tile
    Note over O,S: C is laid out, B was pressed
```

Reproduced in the agents environment before the fix: pane `work/0.1`
pressed, `work/0.2` dropped.

### 2.2 The pull is drawn

The effect is deleted. `pullTogether(rows, groups, loose)` decides the
drawn order of this render and nothing else. `reorder` is called only by
the owner's own drop on the strip and by `}` `{`. When a group ends the
strip is back in the owner's order by itself; this is the consequence
the owner chose.

### 2.3 The strip holds under a pressed tab

A group can still form between the press and `dragstart`, so removing
the write is not enough. The strip keeps the drawn order from
`pointerdown` on a tab until the pointer is released or the drag ends.

```mermaid
stateDiagram-v2
    [*] --> free
    free --> held: pointerdown on a tab
    held --> free: pointerup
    held --> dragging: dragstart
    held --> free: pointercancel with no drag (a touch that scrolled)
    dragging --> free: dragend, or a drop on the strip
    note right of held: drawn order frozen, new panes last
    note right of dragging: the same frozen order
```

While held, a pane that appears is drawn last and one that goes is
dropped; a group that forms is drawn when the hold ends.

### 2.4 Loose stays

The issue left open whether `loose` (a tab dragged out of its frame)
could go. It cannot: with the pull drawn on every render, `loose` is
the only thing that lets a dragged-out tab stay out. It moves from a
ref mutated during render to state, because a drag out of a frame can
now leave the stored order unchanged, and a ref would not redraw.

### 2.5 The keys follow what is drawn

Before, the stored order converged on the drawn one, so `]` `[` (the
strip's neighbour in a single tile) and `}` `{` (the focused tab one
place along) could read the stored order. Now the two differ while a
group lasts. The page reads the drawn order from the strip: `]` `[`
take the drawn neighbour; `}` `{` are a drop one place along the drawn
strip, with the same in-or-out-of-the-frame rule as a drag.

## 3. Protocol and API changes

None. The desk's `order` field is unchanged; it is written less often.

## 4. Security analysis

No new input, endpoint or stored value. The change removes writes: a
talk group, which another pane's process can cause, no longer changes
the owner's stored order or writes the desk. That closes a small way
for a process in one pane to rearrange the owner's view and to make the
client write to the hub.

## 5. Privacy check

Spec, fixtures and screenshots use the test environment's panes
(`alice-laptop/work/…`) only.

## 6. Test plan

Browser spec `141-strip-holds` in the agents environment:

1. A tab is pressed and held; another pane then talks to the first so a
   group forms; the strip's order is unchanged while held; the drag
   onto a tile lays out the pane that was pressed. Fails before the fix.
2. After the release the group is drawn in one frame, and neither
   `mx-tab-order` nor any desk write carries the pulled order.
3. `]` `[` take the drawn neighbour; `}` steps a group's tab out of its
   frame and `{` back in.

Security section: nothing to authenticate or inject here; test 2 is the
check that a talk group causes no write. The suite's existing security
tests run unchanged. Existing specs 106 (reorder), 110, 111 (groups) and
113 (tab drop) cover what must not change.

## 7. Documentation

`docs/ui-guideline.md` (the strip row, the talk rule, the reorder key
row), `docs/features/talk.md`, `docs/features/web-client.md`.

## 8. Implementation steps

1. Spec 141, failing.
2. `Tabs.tsx`: no persisted pull, the hold, `loose` as state, the
   strip's handle; `Pane.tsx`: keys read the drawn order.
3. Docs, `web/dist`, the full suite, the run recorded.

## Review (after implementation)

- The hold starts at `pointerdown`, not at `dragstart` as the issue's
  step 2 put it: the gap the issue describes is before `dragstart`.
- `TestUI_Agents` now runs only the specs `MX_GREP` names, as
  `TestUI_Arrange` does, so one agents spec can be run alone.
- Spec 141 first leaned on the window's third standing pane, which the
  specs before it in the agents environment take off the strip: run
  [#385](https://github.com/notmarkopadjen/muxway/issues/385) failed on
  it alone. It splits its own panes now.

## Test run

[Run 20261202-210801-d7a6b4c](https://github.com/notmarkopadjen/muxway/issues/386):
**passed**, 333 tests, 0 failed, at `d7a6b4c` (the commit after it is
this page). The run holds the logs of every component, the browser
specs' screenshots (`141-held.png`, `141-dropped.png`,
`141-stepped-out.png` among them) and their traces.
