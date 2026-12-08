# The desk: one view, every client of yours

Close the web client and open it again, or pick up the phone, and the
panes you had open are there, laid out as you left them. The **desk** is
the hub's record of the view: which panes are open as tiles, the focused
one, the arrangement and the tab order, or the window the window view
shows. The minimised row is not the desk's: it is the panes parked for
[later](notifications.md#later), a mark on the pane itself that every
client reads from the listing. Every client writes it as you change the view and opens it when
it starts; a client running follows the others within a second —
unless somebody is working in it. **The client touched last wins**, as
it does for a window's size: a key, a click or a tap in the view says
it is in use, and for half a minute after the last of them another
client's desk is not applied over it. So the pane you are typing in is
never taken away under your hands, and picking up the phone still
brings the view with you once you have stopped.

```mermaid
sequenceDiagram
    participant W as Web
    participant H as Hub
    participant P as Phone
    W->>H: PUT /v1/desk (two tiles)
    H->>H: hub.json, desk event
    P->>H: GET /v1/events (after cursor)
    H-->>P: desk updated
    P->>H: GET /v1/desk
    H-->>P: two tiles
    P->>P: opens the same two tiles
```

## Whose desk

The desk is a person's. Several people on one hub each have their own,
and one person's tiles never move another's view.

- A **user**, signed in through the identity provider (`muxway hub user
create`), has a desk of their own, on every browser they sign in on.
- A **token minted for a user** (`muxway hub token create --user
alice@example.com …`) shares that user's desk: that is how your phone,
  glasses or feature phone, which sign in with a token, follow the view
  you left in the browser.
- A **token minted for no one** shares the hub's own desk, as every
  token did before desks were per person. A hub with one person and
  plain tokens works as it always has.

A person who has written no desk yet has an empty one: the list. They
never get the hub's desk, nor anyone else's. When a user is removed,
their desk goes with them; the tokens minted for them stay valid until
revoked, and share the hub's desk from then on.

```mermaid
flowchart LR
    U[signed-in user alice] --> DA[alice's desk]
    T1[token --user alice: phone] --> DA
    B[signed-in user bob] --> DB[bob's desk]
    T0[token of no one] --> DH[the hub's desk]
```

```mermaid
sequenceDiagram
    participant AW as Alice, web
    participant AP as Alice, phone
    participant H as Hub
    participant BW as Bob, web
    AW->>H: PUT /v1/desk (two tiles)
    H->>H: alice's desk, rev 41
    H-->>AP: desk event 41
    Note over BW: no event: Bob's desk is untouched
    BW->>H: GET /v1/desk
    H-->>BW: Bob's own desk
```

## What it holds

One document per desk owner, in `hub.json` beside the tokens (see
[`GET /v1/desk`](../protocol/v1.md#get-v1desk)): `view` (`panes`,
`window` or `list`), up to four `panes`, the `focused` one, the `arrangement` and,
for a custom one, the `tree` and `weights` the tiles are laid out by,
the tab `order`, or the `window` the window view shows; a `list` desk
has nothing open and keeps the `order`, written when the last tile is
minimised while no other pane is awake, and opens nothing; `updated`,
`by`, the principal that wrote it last, and `rev`, the hub's count of
desk writes (one count for every owner's, so it never runs backwards
for a client), by which clients order desks. Panes are named by address, as
everywhere. A `minimised` list, which clients older than 2026-11-11
wrote for the row, is still taken and dropped.

## What the clients do

- **The web client** writes the desk, half a second after the last
  change, on every change of the tiles, the arrangement, the weights,
  the focus and the tab order (which leaves the browser's storage for
  the desk), and in the window view on a change of the window or the
  focus. The list has a `desk` row at the top (and
  `D`) that opens it; a client that was in a view when it was closed and
  is started on the list opens the desk at once when it holds panes,
  while a link to a view goes where it points and a client closed on
  the list starts on the list. An open client applies another client's
  `desk` event within a second: the panes and the arrangement; the
  focus is restored on opening only, so typing on the phone does not
  move the web's focus. A desk of a lower revision than the client's
  own last write is ignored, so a write in flight is not undone. A page
  left within the half second of quiet (a reload, the tab closed) sends
  its last desk on `pagehide`, with `keepalive`, so a tile opened a
  moment before is not lost.
- **A view in use** keeps what it shows: the web client marks the view
  used on every key it handles (the line's typing included) and on
  every press inside the tiles, and applies no other client's desk
  within half a minute of the last of them. The rule is the client's
  own: nothing is sent and nothing is stored for it, and the desk the
  hub holds is unchanged.
- **Android** reads and writes the desk the same way; the glasses and
  the phone open the desk's focused pane from their lists.

## Security considerations

- A desk is its owner's alone. The hub picks it from the authenticated
  principal, never from the request: no query, header or field names
  another desk, and a body with an unknown field is refused. The `desk`
  event goes to the owner's principals only, so another person learns
  neither the view nor when it changed.
- The desk names panes, never content. Reading it reveals which panes
  the owner has open, filtered to what the reader may read from the
  listing anyway. Writing it moves the owner's other clients' views: a write grant
  on any pane is required, an observer of a share never sees it, and
  the body is validated field by field (addresses by the grammar, one
  to four panes, the tree's leaves against the panes, weights in range)
  and capped at 8 KiB; a burst of five writes, then one a second per
  principal.
- Every pane a desk names must be one the writer may read; a pane the
  reader may not read is left out of the answer, the tree with it.
- The write is audited on the hub with the principal, the owner's id,
  the view and the count of panes, never the panes' names.
- Tokens minted for no one share the hub's desk: everyone holding one
  moves the others' views. Mint a person's tokens with `--user`, and
  give guests read-only tokens.
