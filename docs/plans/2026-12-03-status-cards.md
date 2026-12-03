# Feature: the pane list is answered by status: cards below it

> Issue [#364](https://github.com/notmarkopadjen/muxway/issues/364), with
> the owner's decisions of 2026-12-01: **a click replaces the view,
> Shift adds**; **four cards: waiting, working, sleeping, quiet**; **no
> key for now**.

## 1. Goal

With many agent sessions open the pane list is one long list, and the
owner's question is not *which panes exist* but *which ones want me*.
The lens knows the answer for every pane and the list does not organise
anything by it.

After this change the list page has a row of cards below the list, one
per status that has panes. A card is an itemised list of its panes. A
click on a card opens its panes as tiles in an even split; a click on
one of its rows opens that pane alone. The click is a shortcut for a
view the owner could have built by hand: nothing about the view
remembers it came from a card.

Out of scope: a key for the cards (decided); cards inside the pane view;
the other clients, which get parity issues once the guideline and the
web client are settled; any change to the hub or the agent.

## 2. Design

All of it is in the web client, on the list page (`/`).

**What is in a card.** The cards read the panes the list is showing, on
every hub and host, so the filter narrows them as it narrows the list.
Each pane is in at most one card, by the lens's status (§1.2 of the
guideline), which the rows of the list already draw:

| card | panes | order |
|---|---|---|
| waiting | status `waiting` | waiting longest first, as the inbox |
| working | status `working` | listing order |
| sleeping | status `later` (the client's word stays *later*; the card says *sleeping*, with `☾`) | parked longest first, as the minimised row |
| quiet | status `quiet` **and a harness** in the pane | listing order |

A plain shell is in no card: the issue's *quiet* is a pane with a
harness that is neither running nor asking. A status with no panes has
no card, and with no card at all the row is not drawn.

**How a card looks.** A box in the list's own style, its heading the
status glyph, the word and the count (`! waiting · 3`); under it one row
per pane: the directory's `▌` in its colour, the write mark, the badge
the pane carries (for a sleeping one, what waits underneath, dimmed),
the name as the list names it, and the host. The cards sit side by side
and wrap; a card with many panes scrolls inside itself past twelve rows.
A card with more than eight panes says so in its heading
(`⟳ working · 11 · opens the first 8`).

**The click.**

- A click on a card's heading or frame opens the card's first eight
  panes: the route is the panes joined, the arrangement the even one for
  the count — `row` up to three (`column` on a screen taller than wide),
  `grid` from four. The arrangement travels over the navigation the way
  the desk's does today (`carried` in `Pane.tsx`), so the view does not
  fall back to whatever arrangement it used last.
- `Shift`+click adds: the panes of the desk (the view the owner would go
  back to, the `desk` row above the list) stay, and the card's panes
  that are not among them come in after, up to eight in all, in the even
  arrangement for the new count. With a desk that holds no panes (empty,
  `list`, or a window view) Shift is a plain click.
- A card that overflows the eight opens the first eight and says so in a
  toast (`waiting: 8 of 11 open`), also when Shift leaves room for fewer.
- A click on a row of a card opens that pane alone, as its row in the
  list does.
- **The sleeping card wakes what it opens**, as every other way of
  opening a parked pane does (the list, the inbox, the minimised row):
  for a writer a parked pane is never a tile. One `later: false` per
  pane the token may wake; a reader gets the tiles with the `later`
  mark, as from the list today. See the open points.

The cards are buttons, so `Tab` and `Enter` reach them as they reach any
button; no key is bound and the guideline's key table gets no row.

```mermaid
sequenceDiagram
    participant O as owner
    participant L as list page
    participant V as pane view
    participant H as hub
    O->>L: click the card "waiting" (3 panes)
    L->>L: first eight of the card, even arrangement for 3
    opt the card is "sleeping", write grant
        L->>H: POST /v1/panes/{address}/later {"later": false} (one per pane)
    end
    L->>V: navigate /p/a,b,c carrying the arrangement
    V->>H: reads, fits, desk (as for any view)
    O->>V: drags, splits, closes as always
```

```mermaid
stateDiagram-v2
    [*] --> list: the cards read the listing
    list --> view: click (replace)
    list --> view: Shift+click (desk's panes + the card's)
    list --> view: click on a row (that pane alone)
    view --> list: back; the cards are read again
```

Code:

- `web/src/term/cards.ts` (new, pure, unit-tested): `cardsOf(panes,
  status)` returns the cards in order with their panes; `even(n, wide)`
  the arrangement; `opening(card, held, max)` the addresses to open and
  how many were left out.
- `web/src/components/Cards.tsx` (new): the row of cards.
- `web/src/pages/Panes.tsx`: draws the row under the hosts, above the
  pick bar; opens through the existing `open`, wakes through the
  existing `setLater`.
- `web/src/pages/Pane.tsx`: `openingEven(panes, layout)` beside
  `openingDesk`, setting `carried`.
- `web/src/styles/pages.css`: the cards.

## 3. Protocol and API changes

None. The cards read `GET /v1/hosts/{host}/tree` and the event stream as
the list does; the sleeping card sends the existing
`POST /v1/panes/{address}/later`.

## 4. Security analysis

- Nothing new reaches the hub. A card shows only panes the token already
  lists; a pane the token cannot read is in no listing and so in no card.
- The only write is the wake, under the write grant it already needs.
  The client sends it only for panes it may write; the hub's 403 stands
  whatever the page draws, and the test shows it.
- The addresses a click opens come from the listing held in the page's
  state, not from the DOM or the URL, and go through `routeFor` and the
  view's `parseRoute` as a pick's do. A pane's name, title and directory
  are drawn as text by React, as in the list (the hostile-names spec is
  extended to the cards).
- The cap of eight is enforced in `opening` and again by `parseRoute`.
- Logging: the host's audit log records each wake as now. No pane
  content and no secret is involved. No new dependency.

## 5. Privacy check

The spec and the screenshots use the test environment's hosts
(`alice-laptop`, `bob-desktop`) and synthetic panes only.

## 6. Test plan

Unit: `web/src/term/cards.test.ts`. Browser: `web/e2e/145-cards.spec.ts`.

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | A reader clicks the sleeping card | e2e-security | the tiles open with the `later` mark, no POST is sent, the panes stay parked on the host; the reader's own `later: false` is 403 |
| 2 | A pane the token cannot read is in no card | e2e-security | the reader's cards hold only the reader's listing |
| 3 | A hostile title and directory in a card's row | e2e-security | drawn as text, no element made, no alert (in `40-hostile`) |
| 4 | What a card's click sends | e2e-security | nothing but reads, fits and the desk; for the sleeping card one `{"later":false}` per pane and no token or pane text in any body |
| 5 | `cardsOf`: each status, the order inside each, a shell in none, an empty status gives no card | unit | as §2 |
| 6 | `even` and `opening`: counts 1 to 8, the cap, Shift's union without duplicates, the left-out count | unit | as §2 |
| 7 | The row: a waiting, a working, a sleeping and a quiet pane give four cards in that order, each row with its badge and colour; a status that empties loses its card | UI | screenshot `145-cards` |
| 8 | A click on a card of three | UI | three tiles in a row of equal widths, the route the three joined, the first focused; screenshot `145-three` |
| 9 | A click on a card of four, after a view left in `main-left` | UI | a grid, not the arrangement used last |
| 10 | Shift+click with a desk of two | UI | the two stay, the card's come in after, even arrangement for the sum; screenshot `145-shift` |
| 11 | A card of more than eight | UI | the heading says *opens the first 8*, eight tiles, the toast names the rest; screenshot `145-eight` |
| 12 | A click on a row of a card | UI | that pane alone |
| 13 | A writer clicks the sleeping card | UI | the panes are tiles without the `later` mark, awake in the listing, the minimised row empty |
| 14 | The filter narrows the cards with the list | UI | a card whose panes are filtered out is gone |
| 15 | After the click the view is free: a tile dragged, one closed | UI | as in any view (the existing drag helper), nothing snaps back |

## 7. Documentation

- `docs/ui-guideline.md`: a *status cards* row in §1.3 (what a card
  holds, the order, the click, Shift, the cap, the sleeping card
  waking), the mock-up above it extended, and a row in the gesture table
  (web: click / `Shift`+click; the other clients: not yet).
- `docs/features/web-client.md`: a section with the two diagrams above.
- `docs/features/notifications.md` (later): one line, that the sleeping
  card wakes what it opens.

## 8. Implementation steps

1. `cards.ts` with its unit tests.
2. `Cards.tsx`, the styles, the row on the list page; `openingEven`.
3. Spec 145 and the addition to `40-hostile`.
4. The guideline and the feature pages; `make web` for `web/dist`.
5. `make e2e`, the run recorded, this plan's last sections filled in.
6. After the merge: parity issues in the client repositories.

## Open points for the owner

All four approved as written on 2026-12-03: the sleeping card wakes its
panes; Shift adds to the desk; even from four is the grid; parity
issues for Android only.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations:

- **One wake, not two.** A parked pane opened from the list was woken
  twice: by the list as it opened it, and by the view, which wakes a
  tile it finds parked. The list now tells the view the mark is asked
  for (`wakingOnOpen` in `Pane.tsx`, the view's own `parking`), so the
  sleeping card sends one request per pane as the plan says and the
  tile is never drawn parked. The same holds for a parked row of the
  list and of a card, which go through the same call.
- `opening` takes the addresses and not the card, and `openingEven`
  takes a `Layout`.
- Test 3 is the pane's hostile title in the waiting card (`40-hostile`).
  A directory comes from the host's own shell and the environment has
  no way to set a hostile one; it is drawn by the same `ColourMark` the
  list uses.
- Test 9 does not leave a view in `main-left` first: the view keeps no
  arrangement once it is left, so there is nothing to fall back to. The
  grid is shown by Shift's five tiles and by the card of nine.
- Tests 8 and 11 open the *quiet* card, of panes made for the spec
  (three, then nine): the environment's own panes are three.
- Test 15 changes the arrangement of the opened view with `l`; no tile
  is dragged, the drags being specs 97, 113 and 143.
- The spec reads the cards again after every view: a view of some of a
  window's panes lays the window out, and the host numbers its panes
  anew.

## Test run

Run [#400](https://github.com/notmarkopadjen/muxway/issues/400): **passed**, 333 tests, 0 failed, 0 skipped, at `6da7846`
(`test-runs/20261203-120455-6da7846`). Spec 145's screenshots:
`145-reader`, `145-cards`, `145-three`, `145-shift`, `145-eight`.

The run before it, [#399](https://github.com/notmarkopadjen/muxway/issues/399) at `fe6c616`, failed in spec 99 with the
machine's disk full (`ENOSPC`), not on an assertion; spec 145 passed in
it.
