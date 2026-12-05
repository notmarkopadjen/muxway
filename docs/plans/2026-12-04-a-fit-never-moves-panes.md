# Feature: a fit never moves panes

Issue #419. Approved in principle by the owner on 2026-12-04: the
protocol changes; a client-only patch was the alternative and was not
chosen.

## 1. Goal

A window fit that carries a layout says how the panes share the window.
Today the same request also **moves** the panes whenever its layout has
another shape than the live window and the caller may write to every
pane: the hub decides that from the shape alone. A fit computed a moment
before the window was arranged therefore arranges it back. The owner
sees it as `l` or `▦` turning the window, the window turning back, and
turning again a third of a second later; spec 62 saw it as a failure.

After this change a request moves panes only when it **says** it means
to. A plain fit sizes; where its layout no longer has the window's
shape, the size alone is taken and the panes stay where they are.

Out of scope: the pane fit (it never carried a layout), the release,
the stored viewport's replay (it already drops a layout of another
shape), and any change to which grants a move needs.

## 2. Design

One new field on the resize body, `move`, and one rule on the host,
where the live shape is known.

| Request | Today | After |
|---|---|---|
| layout, no size (`▦`, `l`) | moves | moves (it has no other meaning) |
| size + layout, `move: true` | moves when the shape differs | moves when the shape differs |
| size + layout, no `move` | moves when the shape differs | never moves: another shape → size alone |

- **Hub** (`internal/hub/windows.go`). `arrange` is set only for an
  arrangement alone or for `move: true`, and only then is the write
  grant on every pane of the window checked, as now. A sized layout
  without `move` is passed on with `arrange` unset and without that
  check: it cannot move anything.
- **Agent** (`internal/agent/agent.go`). Without `arrange`, a layout of
  another shape than the live window: an arrangement alone is refused
  (`read_only`, as now); a sized request drops the layout and sizes the
  window, the panes keeping the proportions they have. This is what
  `retake` already does for a stored viewport, done in one place.
  The answer says so: `"layout_dropped": true`.
- **A host that does not know the field.** The agent says it takes the
  rule with a flag, `move`, in what it tells the hub about itself, and
  the hub lists it as `hosts[].move`. For a host without the flag the
  hub keeps today's rule (the shape decides), so an agent older than
  this change behaves as it does now under a new hub.
- **Web client.** The window view's fit (`Window.tsx`, `layoutFor`) is
  a plain fit: unchanged on the wire, and now harmless when stale. The
  pane view's window fit (`Pane.tsx`, the tiles of one window laid out
  as one, #352) means to move: it sends `move: true` where
  `hosts[].move` is set. On `layout_dropped` the window view asks for
  the window again at once instead of waiting for its next read.
- **Android** sends the same two kinds (`TileFit.kt`, `AppModel.fit`).
  Until it sends `move`, its tile fit against a new host sizes the
  window and leaves the panes in the host's places. A parity issue in
  muxway-android goes with this plan; its change is one field. The
  glasses and the feature-phone client send no resize.

```mermaid
sequenceDiagram
    participant P as Page (window view)
    participant H as Hub
    participant A as Agent
    P->>H: fit: size + row layout (measured before the click)
    P->>H: ▦ arrangement: column layout, no size
    H->>A: resize, arrange=true
    A-->>P: column
    H->>A: the row fit, arrange unset
    Note over A: live shape is a column: the layout is dropped, the size taken
    A-->>P: 200, layout_dropped
    P->>H: reads the window: column
```

```mermaid
stateDiagram-v2
    [*] --> Checked: resize with a layout
    Checked --> Moved: arrange set (arrangement alone, or move with the grants)
    Checked --> Proportions: arrange unset, same shape
    Checked --> SizeOnly: arrange unset, sized, another shape
    Checked --> Refused: arrange unset, arrangement alone, another shape
```

Nothing new is stored.

## 3. Protocol and API changes

`POST /v1/panes/{address}/resize` gains a field and an answer field:

```json
{"cols": 140, "rows": 32, "scope": "window", "layout": "…", "move": true}
→ 200 {"pane": {...}, "panes": [...]}

{"cols": 140, "rows": 32, "scope": "window", "layout": "<a shape the window no longer has>"}
→ 200 {"pane": {...}, "layout_dropped": true}
```

- `move` goes with a layout and the window scope only, `400
  bad_parameter` otherwise. With an arrangement alone it is allowed and
  changes nothing.
- `403 read_only` for a move without the write grant on every pane: as
  now, but only where `move` is set or the request is an arrangement
  alone. A sized layout of another shape from a caller with fewer
  grants was `403`; it is now `200` with `layout_dropped`.
- Feature detection: `hosts[].move` is true. Absent, the host moves
  panes by the shape, as before, and a client sends no `move` (a hub
  older than this answers `400 bad_json` to it).
- Hub to agent: `arrange` keeps its name and meaning; the agent's
  answer gains `layout_dropped`; the agent's description of itself
  gains `move`.

Version impact: stays v1. The field and the flag are additions. The one
behaviour that changes for a client that does not know them is the
point of the change (a sized layout no longer moves panes on a host
with the flag); the only clients that relied on it are the web client,
changed here, and Android, changed by its parity issue.

## 4. Security analysis

- **What an attacker gains:** nothing new. The change removes a way to
  move panes; it adds none. Moving still needs the write grant on every
  pane of the window, checked by the hub and against the live window by
  the agent.
- **The relaxation:** a sized layout of another shape from a caller
  without all the grants answers `200` instead of `403`. It does what
  the same caller's fit without a layout already may do: size the
  window through a pane it may write to. No pane moves, no address
  changes.
- **A hostile hub** can set `arrange` as it can today; the agent's own
  checks (the layout names exactly the window's panes, the pane is
  writable, the burst) are unchanged.
- **Input crossing a boundary:** one boolean. `move` with no layout or
  another scope is refused. The layout's validation is unchanged.
- **Logged:** the audit lines of hub and agent gain `move` and
  `layout_dropped` as booleans beside `layout` and `arrange`. No
  layout string, no content.
- **Dependencies:** none.

## 5. Privacy check

Fixtures use the test environment's hosts and panes only. No real
host, person, service or secret in code, docs or screenshots.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 253 | A move needs the grant on every pane: `move: true` with another shape from a token that writes one pane | e2e-security | `403 read_only`, panes where they were |
| 254 | A sized layout of another shape without `move`, from the same token | e2e-security | `200`, `layout_dropped`, window sized, no pane moved, no address changed |
| 255 | `move` without a layout, with pane scope, with a release | e2e-security | `400 bad_parameter` each |
| 256 | A hub that sends `arrange` unset with an arrangement alone of another shape (the agent alone) | e2e-security | `read_only`, as test 55 has it for the other cases |
| 257 | The audit lines of both carry `move` and `layout_dropped`, and no layout string | e2e-security | present, booleans only |
| 258 | The race itself: arrange a column, then a sized row layout without `move` | e2e | the window stays a column, sized as asked, `layout_dropped` |
| 259 | The same with `move: true` | e2e | the window is a row, `panes` lists the new addresses |
| 260 | A sized layout of the window's own shape, without `move` | e2e | proportions taken, no `layout_dropped` |
| 261 | `hosts[].move` is listed; a host whose agent does not say it keeps the old rule | e2e | flag present; old rule by a fake agent without it |
| — | 123, 124, 55 and the fit tests 56–59, 170–180 | e2e | pass unchanged |
| — | Spec 62: `l` and `▦` with a stale fit sent by hand between them | UI | host and page stay a column; screenshot `62-arranged` |
| — | Specs of the pane view's window fit (122 and the #352 ones) | UI | pass: the tiles still lay the window out |
| — | `useFit` and the resize call: `move` only where the host has the flag | unit (vitest) | field present or absent |

## 7. Documentation

- `docs/protocol/v1.md`: the resize section (the field, the answer,
  the rule in one sentence where "a layout that moves panes" is
  described), the feature-detection table, the hub-to-agent `resize`
  op and the agent's description of itself.
- `docs/features/web-client.md`: the window view's fit and the pane
  view's, which of them moves.
- `docs/ui-guideline.md`: no change; no key, gesture or drawing moves.
- The sequence diagram above goes into the protocol page.

## 8. Implementation steps

1. Protocol: the field, the answer, the flag, the diagram.
2. Wire and agent: the flag, the drop, `layout_dropped`, the audit
   line; tests 256, 258–260.
3. Hub: `move`, the grant check where it is asked, the old rule for a
   host without the flag, `hosts[].move`; tests 253–255, 257, 261.
4. Web client: `move` from the pane view's window fit, the window
   view's re-read on `layout_dropped`; vitest; `make web`.
5. Spec 62's stale fit; the touched specs.
6. Docs: the feature page. Parity issue in muxway-android.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations:

- **Test 261's second half is a unit test.** What the hub does for a
  host whose agent does not list `move` is decided in one function
  (`mayArrange`), tested in `internal/hub/arrange_test.go` with every
  case. An end-to-end test would need a stand-in for an older agent,
  which the suite does not have; the first half (the host lists `move`)
  is end to end.
- **The hub tells a new agent what the principal may, not what the
  listing shows.** For a move from a principal with every grant the
  hub sets `arrange` even where the window as it last listed it has the
  layout's shape: that listing may be a moment old, and the agent
  compares with the window it has. Without this a move sent right
  after the window changed would have been dropped as a fit.
- **The body of a fit is built in `web/src/term/fitbody.ts`**, so the
  rule "`move` only with a layout, only where the host lists it" has a
  unit test without a browser.
- **The window view reads the window again on `layout_dropped`**, as
  planned; the pane view's window fit needs nothing for it, its tiles
  already follow the host's layout.
- `hosts[].move` is JSON only: the text clients send no layout, so the
  text row's flags are unchanged.

Found in review: the comment on the stored viewport's replay described
the refusal the agent no longer gives; rewritten. The answer lists
`panes` only where the layout was taken.

## Test run

Pull-request run of #434 at `7225cc8`:
[workflow run](https://github.com/notmarkopadjen/muxway/actions/runs/47415733524),
logs, screenshots and traces in its artifacts.

- First attempt, run `20261204-201024-c4cdd0d`: 360 tests, 359 passed,
  1 failed. The failure was spec 98 (`1` pressed on the empty tile that
  `+` opened, and no split sent), which this change does not touch:
  nothing between the two keys is a resize. It is #436.
- Second attempt, the same commit: passed.

Tests 253–261 and spec 62 with the stale fit passed in both.
