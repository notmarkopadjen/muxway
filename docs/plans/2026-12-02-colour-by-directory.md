# Feature: the pane list is organised by project, and a pane takes its colour from the directory it runs in

> Issue [#361](https://github.com/notmarkopadjen/muxway/issues/361), with
> the owner's two decisions of 2026-12-01: the colour is of the **exact
> `cwd`**, and the grouping **never crosses hosts**.

## 1. Goal

With several agent sessions open the panes look alike: the same mark,
the same name, the same ink. What tells them apart is the directory they
run in, and the listing already carries it (`cwd`).

Two halves of one piece of work:

- **A pane takes a colour from its directory**, worked out from the path
  alone by a formula written down in the guideline, so every client — and
  anyone writing their own — paints the same pane the same colour, on
  every machine, with nothing stored and nothing agreed in advance.
- **The pane list is grouped by directory**, inside a host, the group's
  heading drawn in that directory's colour. The heading teaches the
  colour; the tab, the tile header, the row and the parked chip carry it
  from there.

A directory's colour can be **overridden by hand**, and the override is
kept on the hub so it follows the person from the browser to the phone.

Out of scope: colouring a pane's output or the screen's own text; a
colour per session or per host; anything written to a host; the text
clients' own answer to the colour (the glasses and MIDP get the table's
index or letter in parity issues once this is settled); the Android
client (parity issue of its own).

## 2. Design

### 2.1 One colour per path, by formula

```
colour(path):
    p = path with one trailing "/" removed, unless p is "/"
    h = FNV-1a, 32-bit, over the UTF-8 bytes of p
    entry = TABLE[h mod 12]
```

Nothing else is normalised: no case folding, no `~` expansion, no
symbolic links resolved. The path is what the listing gives (`cwd`),
which the agent has already resolved under a preview root.

FNV-1a, 32 bit: `h = 2166136261`; for each byte `b`: `h ^= b`,
`h = (h * 16777619) mod 2^32`.

The table is twelve entries, in this order, index `0`…`11`:

| # | Name | Amber and green | Paper |
|---|---|---|---|
| 0 | `gold` | `#ffc247` | `#8a6b00` |
| 1 | `lemon` | `#e8e24a` | `#6f6a00` |
| 2 | `lime` | `#9ee04a` | `#4e7a12` |
| 3 | `green` | `#4ad07a` | `#0b5d2a` |
| 4 | `mint` | `#3fd6b0` | `#0a5f55` |
| 5 | `cyan` | `#3ad6ff` | `#0b5f73` |
| 6 | `azure` | `#4aa8ff` | `#0b4f8a` |
| 7 | `blue` | `#7a8cff` | `#33408f` |
| 8 | `violet` | `#b07aff` | `#5b2d8a` |
| 9 | `magenta` | `#e36bd8` | `#8a2a7a` |
| 10 | `pink` | `#ff7ab0` | `#9a2a55` |
| 11 | `tan` | `#c8a06a` | `#6b4f1f` |

The two dark themes share one set: both are a bright ink on near-black,
and a hue that reads on one reads on the other. Paper takes the dark set
of the same hues, at the contrast the rest of the page keeps.

The band from red to red-orange is **left out on purpose**: `--mx-talk`
(`#ff5c3a`) means two panes chained and `--mx-bad` (`#ff3b3b`) means an
error, and neither may be read as a directory. No entry is a theme's own
ink either, so "no colour" stays legible as itself.

Worked examples, which go in the guideline and in the unit tests of both
languages:

| Path | FNV-1a | `mod 12` | Entry |
|---|---|---|---|
| `/home/alice/src/muxway` | `0x97146dcd` | 5 | `cyan` |
| `/home/alice/src/muxway/web` | `0xb9a82070` | 8 | `violet` |
| `/home/alice/src/app` | `0x6d61a597` | 3 | `green` |
| `/home/alice` | `0x9b3a5b7a` | 6 | `azure` |
| `/` | `0x2a0c975e` | 2 | `lime` |
| `/srv/www` | `0x3128c48f` | 11 | `tan` |
| `/home/bob/notes` | `0x6312890b` | 7 | `blue` |

A monochrome client (the glasses, MIDP) shows the entry's **index**
(`1`…`12`, one more than the table's) or its **letter** (`a`…`l`) where
a hue would be.

**A pane without a directory keeps the ink it has.** `cwd` is in the
listing for a pane's *writers* only, and only when it lies under one of
the host's preview roots (`internal/agent/listing.go`, `cwdFor`): a
read-only pane, and every pane of a host with no preview roots
configured, has no directory, no colour and no group. That is not a
fault and is not worked around here.

### 2.2 The override, kept on the hub

```mermaid
sequenceDiagram
    participant W as Web client
    participant H as Hub
    participant P as Phone
    W->>H: GET /v1/colours
    H-->>W: {"colours": {…}, "rev": 7}
    Note over W: the owner picks "mint" on /home/alice/src/app
    W->>H: PUT /v1/colours {"colours": {…}, "rev": 7}
    H-->>W: {"colours": {…}, "rev": 8}
    H--)P: event colours · text "8"
    P->>H: GET /v1/colours
    H-->>P: {"colours": {…}, "rev": 8}
```

The map is read when a client starts and re-read when the `colours`
event says the revision moved, exactly as the desk is. A write carries
the `rev` it was read at; a hub whose revision has moved on refuses with
`409 stale`, and the client re-reads and applies the pick again. (The
desk has no such check — the last writer wins there, because a desk is
a *view* and the person is looking at it. A colour map is a *setting*
edited from two devices, where a blind overwrite silently loses the
other device's entries.)

Resolving a pane's colour, in every client:

```mermaid
flowchart TD
    A["pane"] --> B{"cwd in the listing?"}
    B -- no --> C["no colour: the theme's ink"]
    B -- yes --> D{"an override for this exact path?"}
    D -- "a name" --> E["that entry"]
    D -- "none" --> C
    D -- "no entry" --> F["TABLE[fnv1a(path) mod 12]"]
```

An override is matched on the **exact path**, as the colour is: it is
how two directories are made to match, not a prefix rule.

### 2.3 The list, grouped by directory

Inside a host box, and only inside it (two machines' `/home/alice/src/app`
are not the same work), the panes are gathered into one group per `cwd`,
in the order the listing already gives. The group's heading is the
directory, shortened the way a folder is shortened elsewhere (`~` for the
home directory, the last segments when it is long), the whole path in its
`title`, and the heading is drawn in the directory's colour. Panes with
no directory go in one last group with no heading, keeping the ink they
have. A group of one is drawn as a row with its heading inline, not as a
block, so a listing of many directories is not a wall of headings.

The session line and the window rows keep their work: the window row is
the only way into the window view and `+ pane` is the only split. They
move **under** the group:

```
── alice-laptop ──────────────────────── + session · online ──
  ▌ ~/src/muxway                                     (in cyan)
    ▦ 0: work · 2 panes · mirror layout ▸
    [ ] * ⟳ fixing the build     alice-laptop/work/0.0   working
    [ ]   bash                   alice-laptop/work/0.1
    │  + pane
  ▌ ~/src/app · [ ] * claude     alice-laptop/side/0.0   waiting   (in mint)
  ─ no directory ─
    [ ]   bash                   alice-laptop/work/1.0
```

A window whose panes sit in two directories appears under both groups,
with only that group's panes under it. The session name stays as the
line above its windows inside a group, since the address on each row
already names it. An inline group of one draws no window row, and
`+ pane` — which belongs to the window, not to a directory — is drawn
once, under the first group that draws that window's row.

**The strip is not grouped.** It stays in the owner's order, which is
reorderable by hand and which a grouping would fight; the colour is what
ties a tab back to its project there.

### 2.4 Where the colour is drawn

Tinted **ink**, never a block of background, and never the only sign of
anything:

| Place | How |
|---|---|
| the list's group heading | the path, in the colour, after a `▌` in the same colour |
| the list's pane row | a `▌` before the write mark, in the colour |
| a tab in the strip | a `▌` before the name |
| a tile header | the header's left edge in the colour (a 2px rule), the name unchanged |
| a cell header in the window view | the same edge |
| a parked pane's chip | the same `▌`, dimmed with the chip |

Everything else — the screen, the lens glyph and word, the talk frame,
the alert — is untouched. The talk frame and a colour mark can sit on one
row: the frame is the row's border, the mark is a glyph inside it.

### 2.5 Picking a colour

The pick is where the directory's name is: a click on the group
heading's `▌` opens a small box under it with the twelve entries by
name, each drawn in its hue, plus *as the path says* (remove the
override) and *no colour* (`none`). The pick writes the whole map with
the revision it was read at, and the box closes. Esc closes it; it takes
the keyboard like the other boxes on the page.

A client that cannot reach `/v1/colours` (an older hub: `404`) draws the
formula's colours and does not offer the pick.

### 2.6 Several hubs

The formula needs nothing from a hub, so a pane of another hub is
coloured like any other. The **overrides are the own hub's only**: they
are the person's own setting, kept where their desk is, and they apply to
every pane the client shows. Another hub's map is not read and not
written.

## 3. Protocol and API changes

A compatible addition to v1: two endpoints and one event kind. No
existing answer changes.

### `GET /v1/colours`

The colours the person pinned on directories, by exact path.

```json
{"colours": {"/home/alice/src/app": "mint", "/home/alice/tmp": "none"}, "rev": 7}
```

Nothing written yet answers `{"colours": {}, "rev": 0}`. The answer
carries an `ETag`; `If-None-Match` gets `304`. A principal with a read
grant reads it; an observer of a share gets `401`.

### `PUT /v1/colours`

Replaces the map with the body.

```json
{"colours": {"/home/alice/src/app": "mint"}, "rev": 7}
```

- `colours`: at most **200** entries. A key is an absolute path of at
  most **1024** bytes that passes the wire's path check. A value is one
  of the table's twelve names or `none`.
- `rev`: the revision the map was read at. The hub's own revision is
  answered back, one higher.
- The body is at most **64 KiB**.

Answers `200` with the map as stored, `400 bad_input` (a cap, a path or
a name), `403 read_only` (no write grant at all), `409 stale` (the
revision moved), `413 too_large`, `429 rate_limited` (a burst of five,
then one a second per principal). The write is audited as the desk is:
the principal, the count of entries and the revision — **never a path**.

### The `colours` event

`GET /v1/events` gains a `colours` kind: no pane, the `text` the map's
new revision, every principal that may read the map sees it. Clients
that do not know the kind ignore it, as they ignore any other.

### Feature detection

One line in the table of `docs/protocol/v1.md`:

| What | How a client learns it |
|---|---|
| pinning a directory's colour (`/v1/colours`) | `GET /v1/colours`: a map; a hub older than that answers `404 not_found`, and a client draws the formula's colours only |

## 4. Security analysis

- **What an attacker gains.** The map is a list of the person's own
  directory paths with a colour name each. It names no host, reaches no
  host, and opens no pane. A principal who can write it can make two
  directories share a hue or take a hue away — a cosmetic nuisance on the
  owner's own clients, nothing more. Nothing here types into a pane.
- **Authentication and authorisation.** Both endpoints sit behind the
  same authentication as the rest of v1. Reading wants a read grant;
  writing wants a write grant somewhere (`403 read_only` otherwise, as
  the desk answers). An observer of a share has no map: `401`. No path
  of the map is checked against grants, because a path is not an
  address and grants are over panes — which is also why the map is
  never shown to another principal (see the open point in §9).
- **Input crossing a trust boundary.** The body is decoded with the
  hub's limited decoder (`decodeLimited`, 64 KiB). Every key must be an
  absolute path that passes `wire.ValidPath` and is at most 1024 bytes;
  every value must be one of the thirteen allowed words; the map must
  hold at most 200 entries. Anything else is `400 bad_input` with no
  echo of what was sent. The path never leaves the hub's JSON: it is
  not logged, not put in an error, not sent to an agent, not used to
  open a file. On the client the path is drawn as text in a heading,
  escaped by the framework as every other listing string is.
- **Replay and races.** A replayed `PUT` with a stale `rev` is refused
  (`409 stale`); a replay with the current one writes what is already
  there. The rate limit is the desk's (burst five, then one a second per
  principal), keyed by the principal, so a flood costs the flooder their
  own budget only.
- **Logging.** `audit colours` carries the principal, the method, the
  number of entries, the revision and the result. No path, no colour,
  no secret. The `colours` event carries a number.
- **Dependencies.** None added. FNV-1a is twelve lines in each
  language; the Go side is `internal/colour`, the web side
  `web/src/term/colour.ts`.
- **Share.** `/v1/share/…` carries no `cwd` today (`internal/hub/shares.go`
  blanks it) and gains no colours: a share shows a pane, not a project.

## 5. Privacy check

The formula and the table carry nothing of anybody. Every path in the
plan, the docs, the fixtures and the tests is a placeholder
(`/home/alice/src/app`, `/srv/www`, `/home/bob/notes`); the test vectors
are made from those. The end-to-end tests run against the throwaway tmux
server, whose directories are the run directory's own. Screenshots are
of the test environment. Nothing of a real machine, person or project is
committed, and no real path is logged by the hub at any level.

## 6. Test plan

Security first.

| # | Test | Kind | Expected |
|---|---|---|---|
| 1 | `GET`/`PUT /v1/colours` with no token, a wrong token, an expired one | e2e-security | `401`, nothing stored |
| 2 | `PUT` from a read-only principal | e2e-security | `403 read_only`; `GET` from the same principal works |
| 3 | `GET`/`PUT` as an observer of a share | e2e-security | `401` |
| 4 | 201 entries; a path of 1025 bytes; a relative path; a path with `..`, a NUL or a newline; a colour that is not a name; a value that is not a string | e2e-security | `400 bad_input` each, nothing stored, the answer echoes nothing |
| 5 | A body over 64 KiB | e2e-security | `413 too_large` |
| 6 | A `PUT` with a stale `rev`, then a re-read and a second `PUT` | e2e-security | `409 stale`, then `200` with `rev` one higher |
| 7 | Six writes in a second | e2e-security | the sixth `429 rate_limited` |
| 8 | The hub's log over the whole run | e2e-security | no path and no colour name in any line; `audit colours` has the counts only |
| 9 | FNV-1a and the index over the seven worked examples, in Go and in TypeScript | unit | the same entry on both sides, equal to the table in the guideline |
| 10 | A trailing `/` removed, `/` kept, a path with UTF-8 outside ASCII | unit | one colour for `…/app` and `…/app/`; `/` is `lime`; the UTF-8 path hashes over its bytes |
| 11 | Resolving a pane's colour: no `cwd`, an override, `none`, no entry, a subdirectory of an overridden path | unit (web) | no colour, the override, no colour, the formula, the formula |
| 11b | A read-only principal's list | UI | the hub gives it no `cwd` at all, so there are no groups, no colours and no pick, and the rows keep the ink they have; screenshot `138-reader` |
| 12 | The map survives a hub restart | e2e | the same map and the same `rev` |
| 13 | Two panes in different directories, in the list and in the strip | UI | different colour marks; screenshots `138-list`, `138-groups` |
| 14 | One pane in the list, the strip, the tile header and the window view | UI | the same entry in all four; screenshots `138-tile`, `138-window` |
| 15 | The list grouped: two groups and the headless group, a group of one inline, a window under two groups | UI | the shape of §2.3; screenshots `138-groups`, `138-inline` |
| 16 | The grouping does not cross hosts | UI + unit | each host's groups are inside its own box, and a second host has groups of its own. (The test environment cannot give two hosts one *writable* path — a pane's `cwd` is for its writers — so the identical-path case is the unit test of `projectsOf`, which takes one host's panes and nothing more.) |
| 17 | An override picked, then the page reloaded | UI | the pick holds; screenshot `138-pick` |
| 18 | *no colour* on a directory the formula would colour | UI | the mark goes, the name stays |
| 19 | *as the path says* on an overridden directory | UI | the formula's colour is back |
| 20 | A hub that answers `404` to `/v1/colours` | UI | the formula's colours are drawn, no pick offered, no error on the page |
| 21 | The list on each of the three themes, and the pick with its twelve entries | UI | the marks and the headings read on amber, green and paper; screenshots `138-amber`, `138-green`, `138-paper`, `138-pick` |

## 7. Documentation

- `docs/ui-guideline.md`: §1.3 gains the grouping and the row's mark;
  §1.5 gains the table, the formula, the worked examples and the
  monochrome fallback, written as the **fourth exception** to "no second
  hue", with the owner's date.
- `docs/protocol/v1.md`: the two endpoints, the `colours` event, the
  feature-detection line, the version note.
- `docs/features/colours.md`: new page — what it does, how to use it,
  the formula, the override, the security considerations.
- `docs/features/web-client.md`: the list's grouping and the pick.
- This plan, with its review and test run filled in.

## 8. Implementation steps

1. The guideline and the protocol: the table, the formula, the worked
   examples, the two endpoints, the event, the feature-detection line.
2. `internal/colour`: the table's names, FNV-1a, the index, the
   validation of a name; unit tests over the worked examples.
3. The hub: the store's map and revision, `GET`/`PUT /v1/colours`, the
   rate limit, the CORS list, the `colours` event, the audit line; unit
   tests.
4. `web/src/term/colour.ts` and the CSS variables per theme; vitest over
   the same worked examples.
5. The web client's `useColours` query and its write, on the desk's
   pattern (the event invalidates it).
6. The list grouped by directory, inside a host, with the headless group
   and the inline group of one.
7. The colour marks: the row, the tab, the tile header, the window cell,
   the parked chip.
8. The pick on the group heading.
9. The end-to-end suite: the security specs and the browser specs of §6,
   `make web`, the run recorded.

---

## 9. Open points for the owner

Two places where the issue and the code did not meet. **Both were
decided by the owner on 2026-12-02, each as the plan proposed**, and the
plan above is written to those answers.

1. **Whose map it is.** The issue says the map "belongs to the
   principal, not to the token, so it is the same from the browser and
   from the phone", and that "a read-only account may set its own". On
   this hub those two cannot both hold: a browser signed in through the
   identity provider and a phone holding a token are *different*
   principals with different ids, so a per-principal map is exactly what
   does **not** follow the person across devices. The desk solves it by
   being **one per hub**, shared by every principal with a write grant.
   The plan does the same: one map per hub, read by read-only
   principals, written by any principal with a write grant, invisible to
   an observer. The cost is that a guest with a read-only token cannot
   pin a colour of their own. **Decided 2026-12-02: one map per hub.**
2. **What happens to the session and window rows.** The issue says the
   list is grouped by directory and does not say where the window row
   (the only way into the window view) and `+ pane` (the only split)
   go. The plan keeps them, under the group (§2.3), so a window whose
   panes sit in two directories is drawn under both. The alternatives
   were: drop the window rows inside a host (loses the window view's
   door), or offer the grouping as a second mode of the list the owner
   switches to (more to build, and two lists to keep).

## 10. Deviations found while building it

- **Reading the map wants a write grant too.** The plan had a read grant
  read it. Reviewing the diff against AGENTS.md §2 (least privilege, and
  deny when in doubt) showed what that costs: the listing gives `cwd`
  for a pane's **writers only**, so a read-only guest is told no
  directory at all — and the map would have handed it a list of the
  owner's directory paths it is otherwise never shown, while being of no
  use to it (it has nothing to colour). `GET /v1/colours` now answers
  `403 read_only` to a principal with no write grant, the client takes
  that as "no map and no pick", exactly as it takes a `404`, and the
  tests check both.
- **`+ pane` is drawn once per window.** With the grouping, a window
  whose panes sit in two directories drew its split row twice, which is
  the same action offered twice. It is now drawn under the first group
  that draws that window's row; an inline group of one draws neither.
- **A tab's mark is drawn, not written.** The first cut put the `▌` in
  the tab as text, which changed what a tab *says*; spec 74 caught it.
  It is a `::before` of the tab now, so a tab's text is still its pane's
  name, and the colour rides on `data-colour` and a CSS variable.
- **Two run directories may share an entry.** The browser spec asked
  that the two directories it makes carry two different hues, which one
  run in twelve fails by the table's own arithmetic. It asks each
  heading for its own path's entry instead; that two *fixed* paths
  differ is the unit tests' business.
- **The suite's watchdog was raised to an hour.** The run before this
  work took 1796 seconds of the 1800 the `go test -timeout` allowed, so
  it had twelve seconds left; the first run with this feature's five
  tests reached the watchdog and died with no result for the tests it
  had not reached. The watchdog is there for a hung test, not as a
  budget, so `scripts/e2e.sh` now allows an hour.
- **The browser spec hands the window back.** Spec 138 opens a tile and
  the window view, so it ends with `atRest(request, 'work:0')`, as the
  other specs that size a window do; without it the specs after it
  measured a window somebody else had resized.

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here (section 10)
- [x] Security rules (AGENTS.md section 2) hold: both endpoints want a
      write grant, every path and name is checked against a whitelist,
      nothing is logged but counts, nothing reaches a host, the desk's
      rate limit applies, and an observer of a share is refused
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and the
      diff read; every path in the code, docs, fixtures and tests is a
      placeholder
- [x] Docs and diagrams updated: `docs/ui-guideline.md` §1.3 and §1.5,
      `docs/protocol/v1.md`, `docs/features/colours.md` (new),
      `docs/features/web-client.md`, `docs/ARCHITECTURE.md`

## Test run

[Run 20261202-100719-8e81d7f](https://github.com/notmarkopadjen/muxway/issues/371):
**passed**, 321 tests, 0 failed, at commit `8e81d7f`. The run directory
holds the logs and the screenshots (`138-groups`, `138-inline`,
`138-list`, `138-tile`, `138-window`, `138-pick`, `138-reader`,
`138-amber`, `138-green`, `138-paper`).
