# A pane's colour, and its directory on the list

Several agent sessions open at once look alike: the same mark, the same
name, the same ink. What tells them apart is the directory each runs in,
and the listing already carries it (`cwd`). So **a pane takes a colour
from its directory**, and **its row of the pane list says that
directory**, the path in the directory's colour. The row teaches the
colour; the tab, the tile header and the parked chip carry it from
there.

The colour is worked out **from the path alone**. Nothing is stored for
it, nothing is agreed in advance, and two clients that never met paint
the same pane the same colour, on every machine, forever.

```mermaid
flowchart TD
    A["a pane of the listing"] --> B{"cwd?"}
    B -- no --> C["no colour: the theme's ink"]
    B -- yes --> D{"a pin on this exact path?"}
    D -- "a name" --> E["that entry"]
    D -- "none" --> C
    D -- "no pin" --> F["TABLE[fnv1a(path) mod 12]"]
```

## The formula

```
colour(path):
    p = path with one trailing "/" removed, unless p is "/"
    h = FNV-1a, 32-bit, over the UTF-8 bytes of p
    entry = TABLE[h mod 12]
```

FNV-1a, 32 bit: `h = 2166136261`; for each byte `b`: `h ^= b`,
`h = (h * 16777619) mod 2^32`. Nothing else is normalised: no case
folding, no `~` expansion, no symbolic link resolved. The table of
twelve entries, their colours in each theme and seven worked examples
are in [the UI guideline](../ui-guideline.md) §1.5, which is the
contract a client of your own implements; the core holds it twice, in
`internal/colour` and in `web/src/term/colour.ts`, and both are tested
against the same examples.

The colour is drawn as tinted **ink** — a `▌` before a name, the left
edge of a header, the mark at the start of a row — and never as the only sign of
anything: the name is still the name. It is not a block of ground,
with one exception (the owner, 2026-12-03, because the rule at a
header's edge was too little to tell several tiles apart): **a tile of
the pane view and a cell of the window view** also carry the colour as
a tint on the header's ground (34 %, with a line of the colour under
the header) and as a glow inside the
screen's edges (35 px deep, 30 % at the edge, fading to nothing), so
the middle of the screen stays the theme's ground and what a program
prints keeps its own colours and contrast. The tab of a pane that is in
the view is a box on the same ground, bordered in the colour; a tab of
a pane that is not has only its `▌`. A waiting header and tab keep the
colour under the glow that says they wait, and a working pane steps
back (12 % on its header, 14 % in its screen). The glasses, which have
no colour, show the entry's letter (`a`…`l`) instead of a hue; the
keypad phone draws the hue on its MIDP 2.0 build and the letter on its
1.0 build (decided by the owner on 2026-12-05).

**A text-mode client is told the colour.** The keypad phone reads the
listing as text, with the directory rewritten for its charset
(`bücher` reads `bucher` in ASCII). The formula runs over the path's
own bytes, so hashing what the phone was sent would paint such a
directory another colour than the browser does, and a pin on the true
path would not be found under the rewritten one. The hub holds the
path and the map, so the text listing ends in the colour's name — the
pin, `none`, or the formula's entry — and the phone reads one word. It
is told on a row that has a directory and on no other, so the rule
below holds there as well.

```mermaid
sequenceDiagram
    participant P as Keypad phone
    participant H as Hub
    participant A as Host agent
    P->>H: GET /v1/panes (Accept: text/plain, charset=latin1)
    H->>A: list
    A-->>H: panes, each with its directory
    Note over H: per row: the pin on the true path,<br/>else the formula over its bytes
    H-->>P: rows ending in …<TAB>%3<TAB><TAB>cyan
```

**A pane without a directory keeps the ink it has.** The listing gives
`cwd` to a pane's *writers* only, wherever the directory lies: inside
the host's preview roots or not, and on a host started without
`--preview` too. The roots decide which files a client may read, not
whether a writer is told where their own shell stands, which `pwd`
typed into the pane would tell them anyway. So a pane you may type into
has a directory, a colour, a group and a pin; a pane you may only read
has none of them, and neither has a pane whose directory is gone or
not a path a client could send back. An agent older than 2026-12-08
gave `cwd` only under its roots: there a pane outside them still has no
directory until the agent is updated.

## The list

The list is not grouped by directory (decided by the owner on
2026-12-22; it was, from 2026-12-01). Inside a host box the rows stand
under their session and their window, in the order the listing gives,
and every row says its own directory:

```
── alice-laptop ───────────────────────────── + session · online ──
  work
  ├─ ▦ 0: main · 3 panes · mirror layout ▸
    ▌ ~/src/muxway  [ ] * ⟳ fixing the build   alice-laptop/work/0.0   working
    ▌ ~/src/muxway  [ ]   bash                 alice-laptop/work/0.1
    ▌ ~/src/app     [ ] * claude               alice-laptop/work/0.2   waiting
    │  + pane
  ├─ ▦ 1: logs · 1 pane · mirror layout ▸
    │               [ ]   bash                 alice-laptop/work/1.0
```

A row starts with the directory's `▌` and the directory itself,
shortened (`~` for the host user's home, the last segments when it is
long) with the whole path under the pointer, both in the directory's
colour. The directories of a host stand in one column, as wide as its
longest, so the names line up; on a narrow screen the column holds the
last segment. Two rows of one directory say the same path in the same
colour. A window is drawn once, with all its panes and its `+ pane`,
whatever directories they stand in. A pane with no directory keeps a
faint `│` and an empty cell.

The filter reads the directory with the name and the address: type a
part of a path and the list is that project's panes.

The strip is never grouped: it stays in the order you put it in, and
the colour is what ties a tab back to its directory there.

## Pinning a colour

Two directories can be made to match, or a directory's colour taken
away, by hand. Click the `▌` on a row: the pick names the directory,
and offers the twelve entries by name, each in its hue, *as the path
says* (the pin removed) and *no colour*. The pin is the directory's, so
every row of that directory takes it. The pin is kept by the hub, where the desk is kept — one map
per person, as the [desk](desk.md#whose-desk) is — so it follows you
from the browser to the phone, and another person on the hub keeps
their own. A token minted for no one shares the hub's own map; a person
who has pinned nothing yet has an empty map, never the hub's.

```mermaid
sequenceDiagram
    participant W as Web client
    participant H as Hub
    participant P as Phone
    W->>H: GET /v1/colours
    H-->>W: {"colours": {…}, "rev": 7}
    Note over W: mint pinned on /home/alice/src/app
    W->>H: PUT /v1/colours {"colours": {…}, "rev": 7}
    H-->>W: {"colours": {…}, "rev": 8}
    H--)P: event colours · text "8"
    P->>H: GET /v1/colours
    H-->>P: the same map
```

A pin is matched on the **exact path**, as the colour is: it is not a
prefix rule. The write carries the revision the map was read at, so a
pick made on a map two writes old is refused (`409 stale`) instead of
quietly throwing another device's entries away; the client reads the
map again, applies the pick to what comes back and writes once more.

See [`GET /v1/colours`](../protocol/v1.md#get-v1colours) and
[`PUT /v1/colours`](../protocol/v1.md#put-v1colours).

## Security and privacy

- **Nothing here reaches a host.** The map is read and written on the
  hub; no path of it is ever sent to an agent, resolved, or used to
  open anything.
- **Grants.** Reading the map and writing it both want a write grant
  (`403 read_only` otherwise). The map holds the person's own
  directories, and the listing gives a path of a host to that pane's
  writers alone, so a principal that may only read is shown no
  directory and no map — the formula still colours what it is shown,
  which is nothing. An observer of a share is no principal here: `401`.
  A share carries no `cwd` and no colours.
- **Caps.** At most 200 entries; a key is an absolute path of at most
  1024 bytes with no `..` segment, no empty segment and no control
  character; a value is one of the twelve names or `none`; the body is
  at most 64 KiB; five writes in a burst, then one a second per
  principal.
- **The paths are yours.** They are stored on the hub for you alone (the
  `colours` event, too, goes to your own principals only), never
  logged (the audit line carries the principal, the count of entries and
  the revision, never a path or a colour), never shown to another
  principal, and never put in an error.
- **The colour says nothing new.** It is a function of a path the client
  was already shown, so a client learns nothing from it that the listing
  did not already tell it.
