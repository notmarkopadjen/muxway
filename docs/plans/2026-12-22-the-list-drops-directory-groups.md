# Feature: the list drops the directory groups, and every row says its directory

Approved by the owner on 2026-12-22.

## 1. Goal

The pane list is no longer grouped by directory. It is host → session →
window → panes again, in the listing's order, and every pane row
carries its own directory: the `▌` in the directory's colour, then the
shortened path in that colour — the row a directory with one pane
already had.

This takes back the owner's decisions of 2026-12-01 (one group per
directory) and 2026-12-17 (directories as the list's first level): on a
real listing, a row under a window said no path while a directory with
one pane said it inline.

Out of scope: the colours themselves, the status cards, the strip, the
*where* rows of the empty tile, the protocol.

## 2. Design

Drawing only, in the web client (`web/src/pages/Panes.tsx`,
`web/src/styles/pages.css`, `web/src/term/projects.ts`).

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

```mermaid
flowchart TD
    H["host box"] --> S["session line"]
    S --> W["window row"]
    W --> R1["▌ path · pane row, the directory's colour"]
    W --> R2["│ pane row with no directory, faint, no path"]
    W --> N["+ pane, once per window"]
```

- **Row:** mark, path (shortened as the headings were, the whole path
  under the pointer), pick, write mark, lens glyph, name, address,
  state.
- **Path column:** as wide as the host's longest shortened path, 36
  characters at most, so the names line up. On a narrow screen it holds
  the last segment, 14 characters at most.
- **No directory:** the row keeps the faint `│` and an empty path cell;
  the `─ no directory ─` heading goes. Where no pane of a host has a
  directory the column has no width.
- **Window rows:** each window is drawn once, with all its panes and
  its `+ pane`.
- **Colour pick:** on every row's `▌`, in place of the group heading's.
  It still pins the directory, so every row of it changes together.
- **Filter:** it also matches the directory path, which is how the list
  is narrowed to one project now.
- **Removed:** `projectsOf`, the `mx-project*` styles, the group-of-one
  special case. `shortPath` stays.

## 3. Protocol and API changes

None.

## 4. Security analysis

- Nothing new is shown: a row's directory is the `cwd` the listing
  already gives, and only to a pane's writers. A reader's row still
  shows no path, no colour and no mark.
- The path is drawn as text, never as markup.
- The filter matches on the client only; nothing is sent.
- No new dependency; nothing new is logged.

## 5. Privacy check

The sketches and fixtures use `alice-laptop` and `~/src/…` only. The
owner's screenshot that prompted this is not committed.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | a reader's row (spec 138) | e2e-security | no path, no colour, no mark; `138-reader` |
| 2 | a directory whose name reads as a tag | e2e-security | drawn as text, no element made; `138-markup` |
| 3 | two panes of one directory in one window | UI | each row has `▌` and the path in the same colour; no heading; `138-rows` |
| 4 | a window with panes in two directories | UI | one window row, one `+ pane`, rows in the listing's order |
| 5 | a row with no directory | UI | faint `│`, empty path cell, no `no directory` heading |
| 6 | the colour pick on a row's mark | UI | every row of that directory changes, the click opens no pane; `138-pick` |
| 7 | the filter, by a path | UI | only that directory's rows remain; `138-filter` |
| 8 | `shortPath`, `pathColumn` | unit | the column's width and its caps; the `projectsOf` tests go |

## 7. Documentation

`docs/ui-guideline.md` §1.3 (the *row*, *directory* and *colour*
entries, the decision dated) and §1.5, `docs/features/colours.md`,
`docs/features/web-client.md`.

## 8. Implementation steps

1. Guideline and feature pages, the list and its styles, spec 138, the
   unit tests, the rebuilt `web/dist`.
2. Parity issues for the clients that draw the §1.3 groups.

---

## Review (after implementation)

- [ ] Diff matches the plan, deviations explained here
- [ ] Security rules (AGENTS.md section 2) hold
- [ ] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [ ] Docs and diagrams updated

## Test run

Link to the recorded run: result, commit, logs, screenshots.
