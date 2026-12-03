# Feature: the arrangement button is always there

> Issue [#380](https://github.com/notmarkopadjen/muxway/issues/380). The
> owner, 2026-12-02: the button for rearranging the panes should be
> available always; with the view zoomed in, a click lays out all the
> panes of the top list, the sleeping ones left out.

## 1. Goal

`▦` in the pane view is disabled with one tile, and `l` does nothing
there. The way from one tile to several is `z`, which brings back the
tiles the zoom came from or the panes of the pane's own tmux window,
never the strip.

After this change `▦` and `l` work with one tile: they open **the panes
of the strip** as tiles, arranged, with the pane that was shown focused.
With two or more tiles they cycle the arrangements as today.

Out of scope: `⊞` (equal shares of one tile is the tile); the window
view's own `▦` (`/w/…`, the host's layout); `z`, which keeps its
meaning; the other clients (Android has `▦` and follows from the
guideline in its own repository; the glasses and MIDP have no
arrangements).

## 2. Design

All of it is in the web client. Nothing new is sent to the hub: the
view navigates to a route of several addresses, as a status card's
click or *open N side by side* does.

- `web/src/term/tiles.ts`: `laidOut(strip, from, max = MAX_TILES)`, a
  pure function. `strip` is the strip's addresses in the order drawn,
  `from` the pane shown. With `max` or fewer it returns the strip. With
  more it takes `max` addresses along the strip starting at `from`,
  coming round past the end as `]` does, and returns them in the
  strip's order. `from` is always in the result.
- `web/src/pages/Pane.tsx`:
  - `layOut()`: the list is `laidOut(stripDrawn.current?.order() ??
    strip, focused)`. The strip already leaves the parked panes to the
    minimised row (`shownPanes`), so they are not opened and not woken;
    a reader's own parked tile is in the strip and stays the tile it is.
    With fewer than two addresses it does nothing. Otherwise it sets
    `carried` to the list with the arrangement below, `focusNext` to the
    pane shown, and navigates inside `drawn(…, focused)`, the zoom's
    transition.
  - The arrangement of the first click: the preset the view last had
    for that many tiles (a module-level `Map<number, Arrangement>`,
    written while the view has several tiles in a preset; kept for the
    page's life, not stored), else the even one a status card opens
    its panes in (`even` in `cards.ts`): a grid from four tiles, below
    that a row on a wide screen and a column on a tall one (the owner,
    2026-12-03: *grid from four*; eight tiles in a row are an eighth of
    the screen each). Later clicks
    cycle `options(n)` as today, so the first click skips nothing.
  - The `arrange` tool: `onClick` is `several ? next arrangement :
    layOut()`. `disabled` is `several ? oneWindow && !movable : the
    strip has no other pane`. The title with one tile reads *lay out
    the strip's N panes (l)*, or *no other pane in the strip to lay
    out*.
  - `l` does the same as the click in both cases.
- When the strip's panes are every pane of one tmux window, the tiles
  open as the host has that window, by the rule the view already has
  (§1.4, *tiles*); the arrangement chosen here applies everywhere else.

```mermaid
stateDiagram-v2
    one: one tile
    several: two or more tiles
    [*] --> one: a pane opened alone, or z on a tile
    one --> several: ▦ / l · the strip's panes, up to eight, the shown one focused
    one --> one: ▦ / l · nothing else in the strip (button disabled)
    several --> several: ▦ / l · next arrangement
    several --> one: z
    one --> several: z · the tiles the zoom came from, or the window's panes
```

```mermaid
sequenceDiagram
    participant O as owner
    participant V as pane view
    participant H as hub
    O->>V: ▦ (or l) with one tile
    V->>V: laidOut(strip, shown pane), arrangement for the count
    V->>V: navigate to /p/<a>,<b>,… (drawn transition)
    loop each tile
        V->>H: GET /v1/panes/<address> (as any tile)
        H-->>V: frame
    end
    V->>H: PUT /v1/desk (the view's write, half a second later)
```

## 3. Protocol and API changes

None. No new message, endpoint or field; compatible.

## 4. Security analysis

- An attacker gains nothing: the click opens panes the listing already
  gave this token, each read under the token's own grants, exactly as
  opening them one at a time would.
- Authorisation: read on each pane, as any tile. No pane is woken, so
  no write is needed and a reader can use the button.
- A consequence to know about: a tile of a writable pane sizes its
  window (§1.4, *size*). One click can therefore resize the windows of
  up to eight panes across hosts, as a status card's click does. It is
  the existing rule and each resize is the token's own write.
- Input crossing a trust boundary: none new. The addresses come from
  the listing and go into the route through `routeFor`, which the route
  parser validates as today.
- Logging: nothing new; no pane content or secret is involved.
- Dependencies: none.

## 5. Privacy check

The spec uses the suite's synthetic hosts and panes; the screenshots
are of the test environment. No real host, person, service or secret.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | A reader's token: `▦` with one tile | e2e-security | the tiles open; the page sends no write (no `later`, no input); the read-only pane's tile says `read-only` |
| 2 | A parked pane in the listing, `▦` with one tile | e2e-security | it stays in the minimised row, is not a tile, and no wake is sent |
| 3 | `laidOut`: at most eight, more than eight from the middle and from the end (comes round), `from` not in the strip | unit | the lists described in §2 |
| 4 | A pane opened alone, click `▦` | UI | every unparked pane of the strip is a tile, in the strip's order; the pane it started from is focused; the arrangement is the grid for four or more, else the row on the wide test window. Screenshots `one-tile`, `laid-out` |
| 5 | Click `▦` again | UI | the next arrangement of `options(n)`; a zoom in and `▦` then returns to the arrangement last had for that count |
| 6 | The same with `l` | UI | as 4 |
| 7 | More than eight panes listed | UI | eight tiles: the eight along the strip from the pane shown; the rest stay tabs. Screenshot `eight-of-many` |
| 8 | The strip holds only the pane shown (every other parked; the arrange environment, where every pane can be) | UI | `▦` disabled, its title says why; `l` does nothing |
| 9 | Two or more tiles of one window with a read-only pane | UI | `▦` still disabled with today's title (unchanged) |

## 7. Documentation

- `docs/ui-guideline.md`: §3's *next arrangement* row says what `l` and
  `▦` do with one tile; §1.4's *header* row drops `▦` from what one
  tile disables (`⊞` stays) and says when it is disabled instead; the
  *tiles* row gains the sentence.
- `docs/features/web-client.md`: the same in prose, with the state
  diagram above.

## 8. Implementation steps

1. `laidOut` in `tiles.ts` with its unit tests.
2. `Pane.tsx`: the remembered arrangement, `layOut`, the tool and `l`.
3. Spec `146-lay-out.spec.ts`; `make web`.
4. Docs.
5. Review, `make e2e`, the run recorded, the pre-push check.
6. A parity issue in muxway-android pointing at the guideline's rows.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
  - Test 1 said the reader's page sends no write. It sends no wake and
    no input, but the view asks a fit for a window its tiles fill, for
    a reader as for anyone, and the hub answers 403. That is the view's
    behaviour before this change (spec 145 leaves fits out of its count
    for the same reason); the spec asserts that every non-read the page
    sent is a resize the hub refused.
  - Test 9 is spec 100's existing read-only case, which still passes
    unchanged; no second copy was written.
  - Test 8 runs in the arrange environment (`TestUI_Arrange` now takes
    spec 146 too), the only one where every other pane can be parked.
  - Spec 90 asserted `▦` disabled with one tile; it now asserts it
    enabled there and leaves `⊞` and `↺` disabled.
  - The help overlay's line for the tiles' keys says what `l` does with
    one tile; the plan did not list it.
- [x] Security rules (AGENTS.md section 2) hold: no new request, no
  write, panes from the token's own listing only
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated
- Android parity: [muxway-android#126](https://github.com/notmarkopadjen/muxway-android/issues/126)

## Test run

[Run 20261203-151711-7455f99](https://github.com/notmarkopadjen/muxway/issues/403): passed at `7455f99`, 333 tests,
0 failed, 0 skipped. Spec 146 ran in the main environment (the reader,
the strip laid out, more than eight) and in the arrange environment
(nothing else in the strip). Two earlier runs of the day were red: one
on spec 90, which asserted the button disabled with one tile and was
updated, and one each on specs 62 and 131, which passed when run again.
