# Feature: the text listing says when a turn ended and which colour a pane has

Issues #444 and #445, asked by muxway-midp#71 and muxway-midp#72.

## 1. Goal

The keypad phone reads text mode. Two things the JSON clients have are
out of its reach: the quiet mark of a turn that ended (`done_at`, JSON
only) and a pane's colour with the owner's pins (`GET /v1/colours`, JSON
only). The owner decided on 2026-12-05 that the phone shows both: the
done mark in its list, and on the MIDP 2.0 build the directory's hue,
pins included.

Both become **columns at the end of the text listing of
`GET /v1/panes`**: `done_at`, then `colour`.

This plan departs from #444 as filed, which asked for a text mode of
`GET /v1/colours`. The reason is the charset. A text client names one
(`charset=latin1`, `ascii`), and the listing's directory column is
folded to it; the colour is FNV-1a over the path's **UTF-8 bytes**. A
phone that hashes the folded column gets another colour than the browser
for every path with a letter outside its charset, and a pinned path of
the map, folded or not, need not match the folded column either. The hub
holds the true path and the map, so the hub says the colour: one word
per row, right for every path, with no second request over GPRS and no
hashing in a MIDlet.

Out of scope: a text `PUT` (the phone offers no pick); the colour in the
text inbox, the events or the hosts (no client reads it there); the
JSON listing, which keeps `cwd` and leaves the colour to the client;
the client's own change (muxway-midp#71, #72).

## 2. Design

`handlePanes` in `internal/hub/api.go` writes eleven columns per row.
It writes thirteen:

| # | Column | Content |
|---|--------|---------|
| 12 | `done_at` | the pane's `done_at` as the JSON gives it, seconds; empty when the pane carries none |
| 13 | `colour` | the pane's colour by name: the pin on its exact directory when the map has one (`none` included), else the formula's entry for its directory; empty when the row has no directory |

The colour is worked out by a small function in `internal/hub/colours.go`,
from the path the view holds **before** folding and the map read once
per request:

```
textColour(cwd, pins):
    cwd == ""            → ""
    pins[Normalise(cwd)] → that name (one of the twelve, or none)
    else                 → colour.Of(cwd)
```

The pin's key is looked up as the web client looks it up; step 1 of the
implementation reads `web/src/term/colour.ts` to match it exactly (the
trailing slash), and a test holds the two to the same answers.

A row has no directory exactly where the JSON has no `cwd`: the view
already blanks it for a principal that may not write the pane, and for
a share. So a reader's rows end in an empty colour, and the map's own
rule (a write grant to be read) is kept without a second check: a
colour is told only on a row whose directory is told.

```mermaid
sequenceDiagram
    participant P as Keypad phone
    participant H as Hub
    participant A as Host agent
    P->>H: GET /v1/panes (Accept: text/plain, charset=latin1)
    H->>A: list
    A-->>H: panes, each with cwd and done_at
    Note over H: per row: done_at as digits,<br/>colour = pin on the true path, else the formula
    H-->>P: rows ending in …<TAB>%3<TAB>1767225600<TAB>cyan
```

Nothing is stored. No new component, no new endpoint.

## 3. Protocol and API changes

Compatible: columns are added at the end, and a client reads the ones it
knows (`docs/features/text-mode.md`).

```
alice-laptop/work/0.0<TAB>write<TAB>node<TAB>fixing the build<TAB><TAB><TAB><TAB>review<TAB>/home/alice/src/muxway<TAB><TAB>%3<TAB>1767225600<TAB>cyan
alice-laptop/work/0.1<TAB>read<TAB>bash<TAB><TAB><TAB><TAB><TAB><TAB><TAB><TAB>%4<TAB><TAB>
```

`docs/protocol/v1.md` changes in three places: the sentence that says
text mode does not carry `done_at`; the text row of `GET /v1/panes`;
and `GET /v1/colours`, which says that a text client is told the colour
on the listing and that the endpoint itself stays JSON.

## 4. Security analysis

- **What an attacker gains.** Nothing beyond the JSON listing. `done_at`
  is already given to the same principal. The colour of an unpinned
  directory is a function of a path the row already carries. The colour
  of a pinned one tells a writer of that pane that the owner pinned it,
  which the map tells the same writer today.
- **Grants.** The listing's own. A reader, an observer of a share and a
  pane without preview roots get an empty colour, because they get an
  empty directory; a test holds that a reader cannot tell a pinned
  directory from an unpinned one.
- **Input across a boundary.** None new from the client. `done_at` comes
  from the agent and is already bounded by the hub (not before time, not
  more than five minutes ahead); it is printed with `strconv`. The colour
  is one of thirteen fixed words from the hub's own table, never a
  stored string printed as it stands: a name the store holds that is not
  of the table is printed as empty.
- **Logging.** Nothing is logged by this; no path and no colour reaches
  a log line.
- **Dependencies.** None.

## 5. Privacy check

Fixtures and examples use `alice-laptop`, `/home/alice/src/muxway` and
the guideline's worked examples only.

## 6. Test plan

Numbers follow main's, which ends at 272: they were 262–267 and then
265–270, and main took those twice while this waited (the other CLIs'
brief answers, then the last answer).

| # | Test | Kind | Expected |
|---|------|------|----------|
| 273 | A read-only token's text rows | e2e-security | both new columns of a pane it may not write: `done_at` as the JSON gives it, colour empty; the same with the directory pinned, so a pin is not told |
| 274 | A share's observer | e2e-security | no listing at all, as today (`401`); the share's own pane read carries neither |
| 275 | A path with a tab, and a pin on a non-ASCII path with `charset=ascii` | e2e-security | every row has thirteen columns; the colour is the pin's, though the folded directory column no longer equals the pinned path |
| 276 | A writer's text row after a `done` notification | e2e | `done_at` set; gone after a `working` one |
| 277 | A writer's text rows for the guideline's worked examples | e2e | `cyan`, `violet`, `green`, `azure`, `lime`, `tan`, `blue` |
| 278 | A pin, then `none`, then the pin removed | e2e | the pinned name, `none`, the formula's name again |
| — | `textColour` | unit | empty path, pin, `none`, an unknown stored name, the trailing slash as the web client has it |

No UI test: no client of this repository reads the columns.

## 7. Documentation

- `docs/protocol/v1.md`: the three places of section 3.
- `docs/features/text-mode.md`: the column list of `GET /v1/panes`, and
  the sequence diagram's row.
- `docs/features/colours.md`: a text client is told the colour by the
  hub, and why (the charset).
- `docs/features/notifications.md`, *A turn that ended*: text mode
  carries it.
- `docs/ui-guideline.md` §1.5: the sentence on monochrome clients — the
  glasses show the letter; MIDP draws the table's hue on its 2.0 build
  and the letter on its 1.0 build, from the listing's colour column.

## 8. Implementation steps

1. `textColour` and its unit test, matched against the web client's pin
   lookup.
2. The two columns in `handlePanes`; tests 276–278.
3. Tests 273–275.
4. Docs of section 7.
5. Local review, `make e2e`, the run recorded; one pull request closing
   #444 and #445.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations:

- **A stored name that is not of the table** is no pin, and the row
  takes the formula's colour; section 4 said it would be printed empty.
  The web client does the same (`colourOf` in `web/src/term/colour.ts`),
  and the two must agree. The column is still only ever a word of the
  table, `none` or empty. The pin is looked up as the web looks it up:
  under the normalised path, then under the path as it stands.
- **Test 275 has no path with a tab.** The hub already drops a
  directory with a control character before any view is made
  (`internal/hub/hub.go`), so such a path never reaches the row; the
  test keeps the charset half, with a real directory named `bücher`,
  and checks thirteen columns in each of the three charsets.
- **Test 274** checks the share's answers for the fields and the pinned
  name, not for the path as text: the screen may show a path someone
  typed, which is the pane's content and what a share is for.
- **Test 277** runs against the test's own temporary directory, whose
  colour it takes from the formula; the guideline's worked examples are
  in the unit test `TestTextColour`, since the suite cannot stand in
  `/home/alice`.
- `textRow` in `e2e/s23_talk_test.go` now asks for thirteen columns, so
  every older text-listing test holds the new shape too.
- **Three older tests held the row's end** and failed on the pull
  request's first run (375 of 378 passed): 16, 140 and 223 compared a
  row's suffix or its last column with the pane id. They now name the
  two columns after it; 223 reads the id from the eleventh column and
  refuses a row that has not thirteen.

## Test run

The six tests and the older text-listing tests (100, the pane id, later
and mail ones) pass locally at the branch's head; the whole suite runs
on the pull request.
