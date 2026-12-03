# Feature: one kill closes one tile, and the others follow their panes

> Issue [#382](https://github.com/notmarkopadjen/muxway/issues/382). The
> issue names a likely mechanism; the trace it points at says otherwise,
> and section 2.1 is what the trace shows.

## 1. Goal

A pane killed in a window with several tiles open took three tiles with
it, each announced as `alice-laptop/work/1.1 is gone`. One tile should
go, the killed pane's; the others follow their panes by id to wherever
the host renumbered them.

After this change:

- what the view knows about its tiles (which pane each one is for)
  outlives a change in the number of tiles;
- a tile learns which pane it is for only from something fetched since
  it opened, never from a frame the page kept for its address;
- a tile that has no frame yet follows its pane like the others.

Out of scope: #366 and #364 (same view, other paths); the other clients
(the fault is in the web client's tile view; whether another client
loses a tile to a renumbering has not been looked at here); the hub and
the agent.

## 2. Design

### 2.1 The fault

The failed run's trace (attempt 1 of run 46948087574, spec 105) has the
whole sequence. Window `work:1` held `1.0=%2 1.1=%3 1.2=%7 1.3=%6
1.4=%5 1.5=%4`; the tiles were `1.1` to `1.5` of it and three others;
`%3` was killed.

| ms after the kill | what happened |
|---|---|
| 1038 | the read of `1.5` answers 404, the read of `1.3` answers `%5` |
| 1044 | the listing answers `1.1=%7 1.2=%6 1.3=%5 1.4=%4`: right |
| 1054 | the reads of `1.1`, `1.2`, `1.4` go out, **after** the route changed |
| 1074, 1106, 1123 | the listing *and the event log from its start* are fetched again, three times |
| 1440 | a window fit names `%5` and `%4` as the only open panes of the window |

The follow pass did the right thing at 1044: one tile gone, four moved,
seven tiles in the route. Then it lost its own work. `PanePage` renders
`<Tiles key={count}>`, so a route with one tile fewer mounts the view
anew, and the identities the pass had just moved lived in a ref of the
view that was thrown away. The three fetches of the event log from its
start are those mounts.

A fresh tile with no identity takes one from the first frame it sees,
and the first frame it sees is the one the page kept for its address.
For `1.1` that was a frame of `%3`, the dead pane: the tile declared
itself to be `%3`, *confirmed*, the listing had no `%3`, and the tile
was closed as gone. That remounted the view again, and the next tile to
land on `1.1` did the same.

The race is only in which reads had come back before the listing. All
tiles poll together, so usually every kept frame is already the
renumbered pane's and the fresh tiles learn the truth. Here the reads
of `1.1`, `1.2` and `1.4` were late (the runner was slow and the reads
were being rate-limited), so three tiles learnt a pane that no longer
sat there. The issue's two suspects, the 404 path and the unconfirmed
re-key, did not fire.

```mermaid
sequenceDiagram
    participant H as hub
    participant V as view (Tiles)
    participant T as tile at 1.1
    Note over H: %3 killed, %7 is now 1.1
    H-->>V: listing without %3
    V->>V: follow pass: %3 gone, %7 moves to 1.1
    V->>V: route has 7 tiles: the view mounts anew
    Note over V: identities lost with the old view
    T->>T: no identity: take it from the kept frame of 1.1 (%3)
    T-->>V: I am %3, confirmed
    V->>V: follow pass: %3 is in no listing: "1.1 is gone"
    Note over V,T: and again for the next tile that lands on 1.1
```

### 2.2 What the view knows outlives the mount

The identities, the set of tiles whose read found no pane, and when each
tile opened move from refs of `Tiles` to one ref of `PanePage`, which is
not keyed and lives as long as the pane view. `Tiles` and the fit's
answer (`followOf`) read and write it through that ref. Entries for
addresses no longer in the route are dropped when the route changes, so
an address closed and opened again later starts clean (today such an
entry lingers until the next change of count).

### 2.3 A tile learns its pane from what is fetched since it opened

In `Tile`, a frame names the tile's pane (the `learnt` fallback and the
`onIdentity` confirmation) only when it was fetched after the tile
mounted (`isFetchedAfterMount`). A kept frame is still drawn while the
tile has no identity, as today; it just says nothing about who the
tile is.

### 2.4 A tile with no frame yet follows too

Today an identity the listing gave stays *unconfirmed* until a frame
arrives, and an unconfirmed tile adopts whatever pane sits at its
address. That exists for one case: a tile opened from a listing already
in hand, which may be a moment stale.

The rule becomes: an identity is confirmed by a frame, by a fit's
answer, **or by a listing fetched since the tile opened**. A page that
opens with eight tiles has all of them confirmed by its first listing,
frame or no frame. Only a tile added to a view that already held a
listing starts provisional, and the first listing fetched after it
opened settles it (the pane at its address then is its pane, which is
the old correction, made once). In that one interval, at most a poll
long, a renumbering can still hand such a tile a neighbour; nothing the
client has can tell the two cases apart before a frame or a listing
arrives.

This needs the listing's fetch time, which `useAllPanes` gives per hub
(`dataUpdatedAt`).

### 2.5 The pass is a function

The follow pass leaves `Pane.tsx` for `web/src/term/follow.ts`:

```ts
follow(addresses, known, missing, listed, fresh) →
  { route, known, missing, gone, changed }
```

It takes the route, what is known, the listing and whether the listing
is newer than each tile, and returns the next route and the next state
without touching anything. The effect in `Tiles` applies the result:
toasts, the carried arrangement, the navigation. Its rules are today's,
plus 2.4:

- confirmed, listed elsewhere: the tile moves there;
- confirmed, in no listing while its host is listed, or its read found
  no pane: gone;
- a read that found no pane closes nothing while the listing still has
  the tile's pane;
- two moves in one pass are one route.

```mermaid
stateDiagram-v2
    [*] --> provisional: opened, listing already in hand
    [*] --> confirmed: opened, then a listing or a frame
    provisional --> confirmed: listing fetched since / own frame / fit's answer
    confirmed --> confirmed: pane listed at another address (the tile moves)
    confirmed --> [*]: pane in no listing (gone, one toast)
```

## 3. Protocol and API changes

None. The web client only; no request is added or changed.

## 4. Security analysis

- Nothing is gained by abusing it: the change is which tile the browser
  keeps open. It asks the hub nothing new and shows no pane the token
  could not already read.
- The rule that a tile draws its own pane or nothing is kept and made
  stricter: a kept frame no longer decides which pane a tile is for, so
  a tile cannot settle on a pane that happened to be cached for its
  address.
- No grant, input or log changes; no dependency.

## 5. Privacy check

Fixtures and the spec use `alice-laptop`, `bob-desktop` and the test
environment's panes. The trace quoted in 2.1 is the test environment's.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | The suite's security tests, unchanged | e2e-security | pass: no request, grant or input changes |
| 2 | `follow`: the trace's renumbering (`%3` killed at `1.1` under five tiles of the window) | unit | one address gone, four moved, one route |
| 3 | `follow`: run again on its own result, and on the old route with the new state | unit | no change, no second *gone* |
| 4 | `follow`: a read found no pane while the listing still has the tile's pane | unit | the tile stays or moves, never gone |
| 5 | `follow`: a provisional tile under a fresh listing naming another pane | unit | settles once, then follows by id |
| 6 | `follow`: a tile confirmed by the listing alone, then renumbered | unit | moves, adopts nothing |
| 7 | Spec `142-follow`: eight tiles, six of one window; the reads of the window's tiles are held except the last address; a pane of the window is killed | UI | exactly one tile goes, exactly one *gone* toast, the other seven show their own panes by id at the new addresses; fails before the fix. Screenshots `142-before-kill`, `142-after-kill` |
| 8 | Spec `142-follow`: the same with one tile's reads held from the start, so it has no frame | UI | that tile follows its pane too |
| 9 | Specs 105, 97, 99, 134 (kill, drop, held, new pane) | UI | unchanged |

## 7. Documentation

`docs/features/web-client.md`: the paragraph on a tile and its pane
(what confirms a tile's pane, and that it outlives a change of count).
`docs/ui-guideline.md` needs no change: its line already says a pane
that exits leaves the view by itself and the others close up.

## 8. Implementation steps

1. Spec 142, failing on `main`.
2. `term/follow.ts` with its unit tests; `Pane.tsx` calls it.
3. The state moves to `PanePage`; the tile learns from fetched frames
   only; the listing's fetch time; the provisional rule.
4. Docs, `web/dist`, the full suite, the run recorded.

---

## Review (after implementation)

- The diff is the plan, with these differences.
- A tile takes a frame as fetched since it opened by the frame's own
  fetch time (`dataUpdatedAt`), not `isFetchedAfterMount`: that flag
  also turns true on a refused read, with the kept frame still in hand.
- The listing's fetch time is read from the query cache
  (`usePanesFetchedAt`) and not carried through `useAllPanes`, whose
  other callers would then be handed a new list on every poll.
- A pane split beside open tiles (`onMade`) now takes what is known of
  each tile to its new address. Before, the count change that followed
  wiped it, which is no longer so.
- Spec 142 opens all six panes of the window, in the window's order, so
  that no fit moves a pane before the kill; its assertions compare the
  tiles with the listing by pane id, not with fixed addresses.
- Security rules hold: the web client only, no request added. Privacy:
  the fixtures and the trace quoted are the test environment's.

## Test run

[Run 20261202-233401-e59bc7f](https://github.com/notmarkopadjen/muxway/issues/389):
**passed**, 333 tests, 0 failed, at `e59bc7f` (the commit after it is
this record). Both cases of spec 142 passed in it; before the fix both
failed with a surviving pane's tile missing after the kill.
