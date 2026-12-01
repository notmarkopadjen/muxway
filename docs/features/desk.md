# The desk: one view, every client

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

## What it holds

One document per hub, in `hub.json` beside the tokens (see
[`GET /v1/desk`](../protocol/v1.md#get-v1desk)): `view` (`panes`,
`window` or `list`), up to four `panes`, the `focused` one, the `arrangement` and,
for a custom one, the `tree` and `weights` the tiles are laid out by,
the tab `order`, or the `window` the window view shows; a `list` desk
has nothing open and keeps the `order`, written when the last tile is
minimised while no other pane is awake, and opens nothing; `updated`,
`by`, the principal that wrote it last, and `rev`, the hub's count of
writes, by which clients order desks. Panes are named by address, as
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

- The desk names panes, never content. Reading it reveals which panes
  the owner has open, filtered to what the reader may read from the
  listing anyway. Writing it moves other clients' views: a write grant
  on any pane is required, an observer of a share never sees it, and
  the body is validated field by field (addresses by the grammar, one
  to four panes, the tree's leaves against the panes, weights in range)
  and capped at 8 KiB; a burst of five writes, then one a second per
  principal.
- Every pane a desk names must be one the writer may read; a pane the
  reader may not read is left out of the answer, the tree with it.
- The write is audited on the hub with the principal, the view and the
  count of panes, never the panes' names.
- A hub used by several people with write grants shares one desk: they
  move each other's views. Give guests read-only tokens.
