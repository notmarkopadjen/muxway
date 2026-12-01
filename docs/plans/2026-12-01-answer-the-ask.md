# Feature: an answer belongs to its ask

> Two faults found on a running hub after *one size per window*: a tile
> that latches *held* and draws the screen scaled (the type a shade
> smaller than the one the person chose), and zooming out of a pane
> opening the window's parked panes as tiles.

## 1. Goal

A pane view on a wide screen shows its tile *held* and draws the screen
at a font a little under the chosen one, and it stays that way: nothing
is sent again until the box changes, so the only way back is to zoom in
and out, which mounts the tile anew.

The host's audit log says what happens. Every pane opened sends **two**
window fits about half a second apart, for the same pane, both with the
zoom:

```
09:01:23.522 … pane=%55 cols=172 rows=35 scope=window zoom=true result=ok client=Chrome
09:01:24.045 … pane=%55 cols=257 rows=57 scope=window zoom=true result=ok client=Chrome
```

The two asks are one box measured with two different cells. The suite
measures the same box as 196×42 cells at a 14-pixel screen font and
249×53 at an 11-pixel one: a cell of another size, not a box of another
size, is what tells the two asks apart, and the second ask is the
window's own size, which the box holds exactly at the smaller font. The
cell is measured once and kept while the chosen font is the same
(`measureCell`), so a fit sent with the cell of a font that is not the
one the screen will be drawn at asks for the wrong number of cells, and
the fit after it asks again with the right one. Which of the two cells
reaches the page late was not pinned down in the browser; it is made
harmless from both ends below.

Two fits in flight is not itself the fault. The fault is what the tile
does with their answers: `useFit` takes **any** answer as the size that
landed, so the first answer, arriving after the second ask was
recorded, leaves `fitted ≠ asked`, which is what *held*
means. Held is the state for a size the host **would not give** — a
neighbour's fit holds the axis — and it is deliberately final: nothing
is sent again until the box changes. Here the host did give the size
asked; only the bookkeeping says otherwise, and the tile is stuck
drawing the pane scaled into a box that holds it whole at the chosen
font — at a font a shade under the person's, for good.

Second, smaller fault: in a pane view opened alone, zoom (⊡, `z`, a
double-click on the header) opens every pane of the window side by side,
**including the panes parked for later**. Parked means out of the way;
the row at the bottom is where they live until they are brought back.

Out of scope: how the two fits come about in the first place is made
harmless here (every fit is re-sent when the cell changes, and a late
answer is ignored), not hunted further in the browser.

## 2. Design

### 2.1 An answer belongs to its ask

`useFit` numbers its asks. The answer to ask *n* is taken only while *n*
is still the last ask; an answer to an ask that has been overtaken is
dropped — its size is not the size the pane has, and its layout is not
the layout to follow.

```mermaid
sequenceDiagram
    participant T as Tile (useFit)
    participant H as Hub and host
    T->>H: ask 1 · 196×42 (the box at one cell)
    Note over T: the cell changes (the chosen font reaches the page),<br/>and the box is measured again
    T->>H: ask 2 · 249×53
    H-->>T: answer 1 · 196×42 — dropped, ask 1 is over
    H-->>T: answer 2 · 249×53 — taken: fitted = asked, nothing held
```

### 2.2 A cell of another size is a new fit

The cell is the size of one character on this page: the box's pixels
divided by it are the columns and rows the host is asked for. It changes
when the person changes the screen font, and the fit must follow — until
now only a change of the **box** sent a fit again, so the font could be
changed under an open view and every pane kept the size it had, drawn
scaled. `useFit` watches the chosen font and measures again when it
changes; `Screen` rescales a drawn-scaled pane for the same reason.

### 2.3 Zoom leaves the parked panes parked

Zooming out of a pane opened alone collects the window's panes from the
listing. It now leaves out the ones parked for later, the pane zoomed
from excepted (a parked pane opened alone zooms out to its window's
unparked panes, itself among them). A window whose other panes are all
parked has nothing to open side by side, so zoom goes to the window
view, as it does for a window of one pane.

## 3. Protocol and API changes

None. No request, response or field changes; the web client sends the
same `/v1/panes/{address}/resize` body it sends today.

## 4. Security analysis

- An attacker gains nothing: no grant, route or stored value changes.
  Dropping a late answer only narrows what the browser does with a
  response it asked for.
- Authentication and authorisation: unchanged. A fit still needs the
  write grant on the pane; the host still refuses what it may not do.
- Input across a trust boundary: the resize answer, as before. The
  change reads two numbers fewer from it (a superseded answer is not
  read at all).
- Logging: unchanged, and nothing new is logged in the browser.
- No new dependencies.

## 5. Privacy check

No host name, person, service or secret enters the code, the docs or the
tests. The suite's own `alice-laptop` and its throwaway tmux server are
what the specs use; the plan quotes an audit line from a running host
with its pane id and sizes only, no names.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | A read-only token in a view whose fits are dropped: no resize reaches the host | UI (security, 136) | The host's size and layout are unchanged, ⊞ disabled |
| 2 | A late answer to an overtaken ask | UI (136) | The tile is not held, the screen carries no `data-font`, the pane has the size asked last |
| 3 | The screen font changed under an open view | UI (136) | Every open tile fits again at the new cell; the host's size changes; nothing is held and no tile is drawn scaled |
| 4 | Zoom out of a pane whose window has a parked pane | UI (136) | The parked pane gets no tile and no tab; it stays in the row at the bottom |
| 5 | Zoom out of a pane whose window's other panes are all parked | UI (136) | The window view opens instead |
| 6 | The suite as it stands | UI (135, 99, 122, 62, 84…) | Unchanged: one fit per sole tile, held still said where the host keeps a size |

Screenshots: `136-font-changed`, `136-zoom-skips-parked`.

## 7. Documentation

- `docs/features/web-client.md`: the fit follows the chosen font; zoom
  leaves parked panes parked.
- `docs/ui-guideline.md`: the same two lines where the pane view's zoom
  and the screen font are described.
- This plan, with the review and the run.

## 8. Implementation steps

1. `settings.ts`: a hook for the chosen screen font alone.
2. `useFit.ts`: number the asks, drop a superseded answer; measure again
   when the font changes.
3. `Screen.tsx`: rescale a scaled screen when the font changes.
4. `pages/Pane.tsx`: zoom leaves parked panes out.
5. Specs 136, the docs, the run.

---

## 9. Three more, by the owner's word (2026-12-01)

Found while this change was in review, and asked for in the same pull
request.

### 9.1 A prompt is not an ending (the watcher)

A pane running a harness **without hooks** kept being called *finished*
while its turn was plainly still running: the agent's own log shows one
such pane going `done`, `working`, `done` every twenty seconds for an
hour. The rule (`internal/agent/watch.go`) calls a pane done when it was
working, the screen has been still for eight seconds and the last row is
the harness's input prompt — but these CLIs keep that prompt on the
screen the whole time they work, and a tool of theirs can take minutes
with nothing moving. What they also show, and only while a turn runs, is
the way out of it: *esc to interrupt*. A row saying that now stops the
pane being called finished (`harness.go`, `busyRow`), whatever the
prompt says. *Cancel* is deliberately not among the words: a picker and
a half-written message offer that at the prompt.

### 9.2 A view in use is not moved (the desk)

The desk is one view across a person's clients, and a client running
follows the others within a second. With a phone open on one pane and a
browser on another, that means the view is taken away from under the
hands using it, and a pane opened here a moment ago is dropped back to
a tab when the other client's desk lands. The rule becomes the one the
window's size already has — **the client touched last wins**: a key the
view handles (the line's typing included) or a press inside the tiles
marks the view in use, and no other client's desk is applied within
half a minute of the last of them (`api/desk.ts`, `DESK_QUIET_MS`).
Nothing is sent or stored for it, and the desk the hub holds is
untouched, so picking up the phone still brings the view along once
this one is quiet.

### 9.3 The release is asked again (the suite)

`atRest` released a window and polled for its size, and a fit the page
had sent a moment before it left could land after the release: the
window then kept that size and the next spec found it wrong (CI, spec
105). The fixture asks for the release again while the window is not
back, which is what a person would do.

## Review (after implementation)

- [x] Diff matches the plan, with one addition: zoom back from a pane
      shown alone (the tiles it came from, kept in `unzoomed`) leaves out
      a pane parked meanwhile as well, and falls through to the window's
      own panes when nothing else is left. Found by the spec: without it
      a parked pane came back the moment the view was zoomed out again.
      The tiles that do come back keep their arrangement, pruned of the
      parked one, as closing a tile already does (`carried`).
- [x] The review's two remaining notes, answered rather than taken:
      falling through to the window's own panes can bring up a pane of
      the window that was not open before, which is what zoom out of a
      pane shown alone has always done and what the guideline says it
      does; and `setFont` now puts the new size on the page before any
      listener is told, so no cell can be measured between the two.
- [x] One thing the suite caught on a slower machine than this one: an
      answer that a newer ask overtook must still hand on what the host
      said about the window's panes, since the tiles follow their panes
      by it after a kill renumbers them; only the size it carries is
      dropped. Spec 105 (eight tiles, a pane killed under them) is what
      found it.
- [x] One flake fixed beside the change: spec 131's own `later` calls
      ran into the hub's rate limit on a slow machine (the run on `main`
      an hour before this branch failed the same way, 429 and a listing
      without `panes`). Its helpers give the hub a moment and ask again;
      what the spec asserts is unchanged.
- [x] Security rules (AGENTS.md section 2) hold: no grant, route, token
      or stored value changes; a dropped answer is read less, not more;
      a read-only view sends no fit when the font changes, which spec
      136 asserts.
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and the
      diff read, commit headers included. The plan quotes two audit
      lines from a running host: pane id and sizes only, no name,
      address or content.
- [x] Section 9's three: the watcher's unit tests cover a turn still
      running with its prompt on the screen (it fails without the busy
      row); `api/desk.test.ts` pins the in-use rule; spec 125 keeps a
      view in use at its own tiles, though it passes without the rule
      too, since the hub's desk is older there — it is a guard, not a
      proof, and the unit tests are what hold the rule.
- [x] Docs and diagrams updated: `docs/features/web-client.md` (the
      answer to the last ask, the font setting's row, zoom and parked
      panes) and `docs/ui-guideline.md` (§1.4 *size*, the zoom row).

## Test run

[Run 20261201-164548-7657ec2](https://github.com/notmarkopadjen/muxway/issues/362):
passed, 310 tests, 0 failed, against `9fda153`, with section 9 in it.
Before it, [run 20261201-105814-5be5b92](https://github.com/notmarkopadjen/muxway/issues/359):
passed, 310 tests, 0 failed, against `4649967`. The four specs of 136
are in it, with the screenshots `136-font-changed` and
`136-zoom-skips-parked`; the overtaken-answer spec was run against the
tree without the fix first and fails there (the tile is held).
