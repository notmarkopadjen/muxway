# Feature: the list reads as directories first, and every row carries its colour

Approved by the owner on 2026-12-17.

## 1. Goal

The pane list is grouped by directory inside a host, and a directory
with one pane is a row with its heading inline. Read on a real listing,
that drew two things wrongly. The session line stood flush with the
directory headings, so a session's name read as one more top-level
entry and the inline rows read as panes in no session. And a row under
a window carried its directory's colour only on a thin `│`, so the
colour seemed to belong to the inline rows alone.

After this, a directory is visibly the list's first level, with its
sessions and windows a step in under it, and every row that has a
directory starts with that directory's `▌` in its colour.

Out of scope: the grouping itself, the order of the rows, the strip.

## 2. Design

Drawing only, in the web client's list (`web/src/pages/Panes.tsx`,
`web/src/styles/pages.css`).

```
── alice-laptop ──────────────────────── + session · online ──
  ▌ ~/src/muxway
      work
      ├─ ▦ 0: main · 2 panes · mirror layout ▸
        ▌ [ ] * ⟳ fixing the build   alice-laptop/work/0.0   working
        ▌ [ ]   bash                 alice-laptop/work/0.1
      │  + pane
  ▌ ~/src/app · [ ] * claude     alice-laptop/side/0.0   waiting
```

```mermaid
flowchart TD
    H["host box"] --> D1["▌ directory with several panes"]
    H --> D2["▌ directory with one pane · its row, inline"]
    H --> L["─ no directory ─"]
    D1 --> S["session line, a step in"]
    S --> W["window row"]
    W --> R["▌ pane row, the directory's mark"]
    L --> S2["session line, a step in"]
    S2 --> W2["window row"]
    W2 --> R2["│ pane row, faint"]
```

- What a directory holds (session lines, window rows, pane rows,
  `+ pane`) is wrapped in one block a step in from the heading; half a
  step on a narrow screen.
- A pane row under a window starts with `▌` in the directory's colour
  where the row has one, and with the faint `│` where it has none (no
  directory, or the pin *no colour*).
- A group of one is unchanged: its heading's mark is its row's.

## 3. Protocol and API changes

None. Nothing the hub or the agent sends changes.

## 4. Security analysis

- Nothing new is asked of the hub and nothing new is shown: the
  directory and its colour are already told to a pane's writers only.
- No input crosses a trust boundary; no new dependency; nothing logged.

## 5. Privacy check

The sketches and fixtures use `alice-laptop` and `~/src/…` only. The
owner's screenshot that prompted this is not committed.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | a reader's row (spec 138, the reader) | e2e-security | no directory, no colour, no mark: unchanged |
| 2 | a row with no directory keeps `│` | UI | `::before` is `│` |
| 3 | a row under a window carries `▌` in its heading's colour | UI | `::before` is `▌`, same colour as the heading's mark; `138-groups` |
| 4 | the session line stands in from the heading | UI | its left edge is right of the heading's mark |
| 5 | a group of one draws its mark once | UI | no body block, no `::before`; `138-inline` |

## 7. Documentation

`docs/ui-guideline.md` §1.3, `docs/features/colours.md`,
`docs/features/web-client.md`.

## 8. Implementation steps

1. Guideline and feature pages, the list and its styles, spec 138, the
   rebuilt `web/dist`.
2. Parity issues for the Android and iOS clients, which draw §1.3.

---

## Review (after implementation)

- [ ] Diff matches the plan, deviations explained here
- [ ] Security rules (AGENTS.md section 2) hold
- [ ] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [ ] Docs and diagrams updated

## Test run

Link to the recorded run: result, commit, logs, screenshots.
