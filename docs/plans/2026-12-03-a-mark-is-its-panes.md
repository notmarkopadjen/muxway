# Feature: a later mark is its pane's, not its address's

> Issue [#392](https://github.com/notmarkopadjen/muxway/issues/392),
> found while writing spec 143 for #366.

## 1. Goal

With several panes of one window open as tiles, a pane of that window
parked from another client made the page arrange the window, the host
renumbered it, and the parked pane landed on an address a tile held a
moment before. The view then closed tiles whose panes were awake and
still there (eight tiles fell to four), and woke the parked pane, which
nobody had asked for.

After this change:

- a renumbering never closes a tile whose pane is still there and awake;
- a renumbering never wakes a pane the owner parked;
- a mark this client asked for stays with the pane it was asked for,
  wherever the host numbers it next.

Out of scope: why an arrangement renumbers the window (the host's
business, and the view must survive any renumbering); the other clients
(Android's tiles have not been looked at here; an issue is opened in its
repository if the same lookup is found there); the hub and the agent.

## 2. Design

### 2.1 The fault

Two effects of `Tiles` in `web/src/pages/Pane.tsx` read each listing.
The *follow* pass (`term/follow`, #382) knows each tile's pane by id and
moves the route when the host renumbers. The *marks* pass, right after
it, reconciles the tiles with the listing's `later` marks, and it looks
panes up **by address**:

```ts
const p = listed.find((q) => q.address === a);
```

In the listing that shows the renumbering, the follow pass has already
asked for the new route, but the marks pass still runs over the old
addresses. An old address now names the parked pane, so the pass takes
one of its two branches for "this tile's pane is parked":

- the address was seen awake (`awakeTiles`): `leave(a)`, computed from
  the **old** route, which also overwrites the route the follow pass
  just asked for. Tiles close, and the ones that follow are judged
  against the wrong panes again;
- otherwise: `setLater(a, false)`, and the parked pane is woken on the
  host.

The same lookup is behind two more maps kept by address:

- `awakeTiles` (the tiles the listing has shown awake) is a set of
  addresses, so what was learnt about one pane is believed of the pane
  that is numbered there next;
- `parking` (the marks asked for and not yet listed) is a map by
  address. After a renumbering its entry names another pane: that pane
  is drawn parked, or awake, against the listing, and the entry is never
  confirmed, so it stays.

### 2.2 The change

A mark belongs to a pane, and a pane is its identity (`hub`, `host`,
`pane_id`), as everywhere else in the view since #382.

1. **`term/later.ts`, new, pure.** The marks pass moves out of the
   component into one function, so it can be tested without a page:

   ```ts
   reconcile(addresses, known, listed, awake, parking, canWake)
     → { leave?: string; wake: string[]; settled: boolean }
   ```

   - a tile is judged only when the listing's pane **at its address is
     the pane the tile is for** (`known.get(a)`, same identity).
     Otherwise the tile is on its way somewhere, or not settled yet, and
     the pass says nothing about it: the follow pass moves it, and the
     listing is read again for the new route;
   - `awake` is a set of identity keys, pruned to the open tiles' panes;
   - `parking` is a map by identity key; an entry is dropped when the
     listing shows that pane with the mark asked for, or no longer lists
     the pane.

   Unchanged in meaning: a tile seen awake and then listed parked leaves
   for the row (another client parked it); a tile never seen awake was
   opened parked and is woken; a reader's stays with its mark.

2. **`Pane.tsx`.** The effect calls `reconcile` and acts on its answer.
   `setLater`, `isLater`, `minimise` and the restore paths key `parking`
   and `awakeTiles` by the pane's identity, found once from the listing
   at the moment the owner acts (the address they clicked is the pane
   they saw).

3. **`term/follow.ts`, found while building (see the review).** A fit's
   answer updates the listing and moves what is known of the tiles to
   their new addresses at once, and the route follows a render later.
   In between the route still names an address no tile is at, and
   `learn` gave it the listing's pane there: the parked one, which the
   marks pass then woke as "a tile opened parked". The view now notes
   the addresses its tiles have `left` (`rekey`, and the follow pass),
   learns nothing for them, and forgets them when the route changes.

No stored data changes: both maps are in memory and are cleared with the
frames, as now.

```mermaid
sequenceDiagram
    participant O as Other client
    participant H as Hub and host
    participant V as Pane view (tiles 1.1 … 1.6)
    O->>H: POST /v1/panes/work/1.0/later {later:true}
    V->>H: resize (window, layout, arrange)
    H-->>V: the window is renumbered
    V->>H: GET /v1/panes
    H-->>V: 1.5 is the parked pane now, the tiles' panes one address down
    Note over V: follow: each tile goes with its pane, by id
    Note over V: marks: the pane at 1.5 is not that tile's pane, nothing is said
    V->>H: GET /v1/panes (the new route)
    Note over V: marks: every tile's own pane is awake, noted
    Note over V: the parked pane stays in the row, parked
```

## 3. Protocol and API changes

None. The page sends fewer requests than before (no wake nobody asked
for); nothing new is sent or read.

## 4. Security analysis

- **What an attacker gains:** nothing new. The change removes a write
  the page made on its own (`later:false` on a pane the owner parked).
- **Authentication and authorisation:** unchanged; the later mark is a
  write grant on the pane, checked by the hub and the agent.
- **Input across a trust boundary:** the listing's `pane_id`, `host` and
  `hub`, compared as strings, never drawn as markup or put in a request.
- **Logging:** nothing added.
- **Dependencies:** none.

## 5. Privacy check

Fixtures and the spec use the test environment's `alice-laptop` and
`work`; screenshots are of the test environment only.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | A reader's page with tiles of the window, a pane of it parked from outside and the window renumbered | e2e-security | the reader's page sends no write at all; its tiles follow |
| 2 | `reconcile`: the listing's pane at a tile's address is another pane, parked | unit | no `leave`, no `wake` |
| 3 | `reconcile`: the tile's own pane, seen awake, listed parked | unit | `leave` that tile |
| 4 | `reconcile`: the tile's own pane, never seen awake, listed parked; writable, and read-only | unit | `wake`; nothing for the reader |
| 5 | `reconcile`: a mark asked for follows its pane to a new address, and is dropped when listed or when the pane is gone | unit | the entry settles for the pane, never for the address |
| 6 | `reconcile`: `awake` learnt for a pane is not believed of the next pane at its address | unit | the newcomer, parked, is not closed as "parked by another client" |
| 7 | Spec 144, the issue's reproduction: `work:1.0` split six times, eight tiles (`0.0`, `0.1`, `1.1` … `1.6`), `1.0` parked through the API | e2e UI | eight tiles stay, each on the pane it had (by `pane_id`); the parked pane stays parked and in the row; the page sent no `/later`. Screenshot `144-renumbered` |
| 8 | Spec 144: the same with five of the window's panes open | e2e UI | as 7, five tiles |
| 9 | Spec 144: a tile minimised from the page while its window is renumbered by the arrangement | e2e UI | exactly that pane is parked, the row shows it and only it. Screenshot `144-minimised` |
| 10 | Specs 143, 142, 105 and the minimise specs | e2e | pass unchanged |

## 7. Documentation

- `docs/features/web-client.md`: the minimised-row paragraph says a mark
  is its pane's and a renumbering moves neither a tile nor a mark.
- `docs/ui-guideline.md`, *minimised row*: one clause, the same rule,
  since it holds for every client.

## 8. Implementation steps

1. `term/later.ts` with `reconcile` and its unit tests (2 to 6).
2. `Pane.tsx` uses it; `parking` and `awakeTiles` by identity.
3. Spec 144 (1, 7, 8, 9), with the eight-tiles reproduction first shown
   failing on `main`.
4. Docs; `make web`; the full suite; the run recorded.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here:
  - **A second cause, section 2.2 point 3.** With the marks pass judging
    by identity the tiles held, and the parked pane was still woken,
    100 ms after the arranging fit answered and before any listing was
    fetched. The audit log placed it; `learn` on an address the tiles
    had just left was the cause. Fixed in `term/follow` with unit tests.
  - **The reproduction.** Opening some of a window's panes arranges the
    window at once, so a pane parked afterwards is already in its place
    and nothing is renumbered. Spec 144 parks the pane first and opens
    the tiles after: the arrangement then numbers it onto a tile's
    address in the listing that first shows the tiles. All four tests
    were run against a build without the fix and failed there, each
    with a tile lost; the minimise test too, which shows the `parking`
    half was a live fault and not only a reading of the code.
  - **The reader's test** opens the same six tiles as the writer, so the
    parked pane lands on one of the reader's addresses.
- [x] Security rules (AGENTS.md section 2) hold: no new request, one
  write the page made unasked is gone
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

## Test run

[Run 20261203-082645-d136ec8](https://github.com/notmarkopadjen/muxway/issues/396):
passed at `d136ec8`, 333 tests, 0 failed; 189 browser specs passed,
spec 144's four among them, with their screenshots and traces in the
run directory.
