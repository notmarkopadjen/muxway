# Feature: a turn that runs again takes back what the hooks left behind

> The owner met a pane on 2026-12-01 marked `✓ done` in the tab and the
> strip while Claude Code in it had been whirring for six and a half
> minutes, and asked for every status signal to be rechecked. Built from
> that message; the plan records the decisions.

## 1. Goal

A pane's state must say what the pane is doing. One hole makes it lie,
and it lies for as long as the work lasts.

A pane that has ever sent a notification over the socket is **hooked**:
the watcher hands `working` and `done` to its hooks and reports neither
itself (`internal/agent/watch.go`). Claude Code fires `Stop` at the end
of a turn, muxway says `done` — and then the turn starts again with no
`UserPromptSubmit` behind it: a scheduled wakeup, a background task or a
subagent finishing, auto mode going on, a message from another session.
No harness has a hook for that. Nothing takes `done` back, so the badge,
the tab, the row and the inbox all say finished until the owner looks.

The same hole has a second victim: a **permission the hook raised** and
the owner answered on the host keeps its `!` until the next `Stop`,
because the watcher only clears a prompt it raised itself.

What the agent lacks is not knowledge. Fed the screen of the pane in the
report, the classifier already answers `waiting: "" atPrompt: false
busy: true`: it can see the way out of a running turn. It is simply not
allowed to act on it.

Out of scope: the watcher saying `done` for a hooked pane (the hooks keep
that, and a quiet screen is not an ending); unhooked panes, where a
changed screen already means working; the other clients, which read the
host's answer and need no change; colour-coded panes (issue #361, its own
plan).

## 2. Design

**The rule.** The hooks keep `done`. A screen that has plainly been
running a turn for eight seconds *since the hooks last spoke* takes back
whatever notice they left, and the pane reads `working` again.

"Plainly running" is the signal the classifier already reads: the way out
of a turn (`esc to interrupt`, `ctrl+c to interrupt`), which these CLIs
show the whole time a turn runs and take away when it ends. The watcher
already leans on that — it is why a hooked pane sitting still at its
prompt is not called finished — so the rule rests on nothing new.

- `watched` gains `busySince`: when the screen last *started* saying a
  turn runs, cleared the moment it stops saying so.
- A hook notification resets `busySince` beside `state` and `ownPrompt`
  (`Agent.Notify`, the `sourceHook` branch), so the count always runs
  from the last thing the hooks said.
- The hooked branch of `watchPane` gains one case: no prompt on the
  screen, an attention recorded, no question with fixed answers pending,
  and a turn running for `watchStill` (8 s) → `working`, once. Reporting
  it clears the attention, so it cannot repeat.

Four guards, each for a case that would otherwise be got wrong:

| Guard | What it stops |
|---|---|
| no prompt on the screen (`s.waiting == ""`) | a permission or question the owner can see is never cleared by this rule; a visible prompt always wins |
| no pending `ask` | a process blocked on a question with fixed answers keeps its question, however busy the screen looks |
| busy without a break for 8 s, counted from the last hook notice | a hint that flickers through one capture is not a turn |
| the screen moved under it (`changedAt` after `busySince`) | a frozen screen that kept a hint it should have taken away is not a turn; a turn that is really running redraws its elapsed time every second |

```mermaid
stateDiagram-v2
    [*] --> hooked: the pane notified over the socket
    hooked --> waiting: a hook says permission, question or idle
    hooked --> finished: a hook says done
    waiting --> working: a hook says working
    finished --> working: a hook says working
    waiting --> working: the screen has run a turn for 8 s since the notice
    finished --> working: the screen has run a turn for 8 s since the notice
    working --> finished: a hook says done
    note right of working
        the watcher never says done
        for a hooked pane: that stays
        with its hooks
    end note
```

Nothing is stored, nothing new is captured: the watcher already reads
each harness pane's visible screen every two seconds and already
classifies it. One `time.Time` per watched pane is added in memory.

## 3. Protocol and API changes

None. The kinds, the events and every answer keep their shape; a pane
that was reported `done` in error is now reported `working` afterwards,
which is an event clients already handle. No version impact.

## 4. Security analysis

- **What an attacker gains.** Nothing reachable: the rule runs inside the
  host agent over a screen it already reads, and its only effect is to
  *clear* an attention, never to grant, write or expose anything. A pane
  that drew `esc to interrupt` on purpose could keep its own badge at
  `working` — it could already do that by sending the notification, and
  whoever controls a pane's output controls its own badge by definition.
- **Authentication and authorisation.** Unchanged. The watcher runs as
  the agent, over exposed panes only (`p.Exposed()`), and the event
  travels on the agent's existing authenticated session. No grant changes.
- **Input crossing a trust boundary.** Pane content, as before, matched
  against fixed regular expressions. No row of the screen travels: the
  rule sends `working`, whose text is empty.
- **Logged.** The existing `notify` line: pane id, kind, source
  `watcher`, result. No text, no content, no secret.
- **New dependencies.** None.

## 5. Privacy check

The fixture added to the unit tests is a Claude Code screen of the shape
that was got wrong — the footer below the prompt — written from scratch
with a synthetic path, no host name, no account and no real output. The
report that prompted the work is not committed, quoted or described by
its host, project or content. The browser spec's screenshots are taken
against the test environment.

## 6. Test plan

Security first.

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | a question with fixed answers pending, the screen busy past the hold | unit | the question stands; the process is not left without an answer |
| 2 | a permission on the screen, busy past the hold | unit | the prompt wins; nothing is cleared |
| 3 | the event the rule sends carries no row of the screen | unit | text is empty (the existing travel check covers it) |
| 4 | a hook says done, the screen runs a turn for 8 s | unit | `working`, once, then silence |
| 5 | a frozen screen that keeps the hint after the hook said done | unit | nothing: a stale hint is not a restart |
| 6 | a hook raised a permission, answered on the host, the turn runs on | unit | `working` after the hold |
| 7 | busy for less than the hold | unit | nothing yet |
| 8 | the classifier on a real-shaped screen: footer under the prompt, `auto mode on … esc to interrupt … ← 5 agents` | unit | `busy`, not `atPrompt` |
| 9 | a watched pane, a `done` hook over the socket, a screen that keeps running | e2e | the host's listing clears itself within the hold, with no input |
| 10 | the badge on an untouched pane | UI | `✓` becomes `⟳`; screenshots `3x-stale-done` and `3x-took-it-back` |

## 7. Documentation

`docs/features/notifications.md`: the watcher's state diagram and the
"Hooks win" bullet both say the hooks own `done` unconditionally; both
change, with the new rule and its three guards written out.
`docs/ui-guideline.md` needs nothing: no visible vocabulary changes.

## 8. Implementation steps

1. The plan.
2. `busySince` in the watcher, the reset in `Notify`, the new case, and
   its unit tests.
3. The Go end-to-end test and the busy-screen stand-in harness.
4. The browser spec and its screenshots.
5. The feature page and its diagram.

---

## Review (after implementation)

- [x] Diff matches the plan, with one deviation, found while writing
      test 2 and agreed in the console: the watcher would not raise a
      prompt it could see at all while *any* notice sat on the pane
      (`!attended`), so a stale `done` also swallowed a permission that
      arrived after it. The guard is now "the pane's own prompt", not
      "any notice": `done` and `idle` are no answer to a question on the
      screen, while a `permission` or `question` the hooks raised is
      still left alone. Same bug family, one line, covered by test 2.
- [x] Security rules (AGENTS.md section 2) hold: the rule only ever
      *clears* an attention, over a screen the agent already reads, on
      exposed panes, on the agent's existing authenticated session. No
      grant changes, no row of the screen travels, no new dependency.
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

## Test run

[Run 20261201-200940-03b8b9c](https://github.com/notmarkopadjen/muxway/issues/370):
**passed**, 312 tests, 0 failed, at `03b8b9c`.

An earlier attempt at this run is worth recording, since the suite's
shape made it look like a failure it was not. The box was loaded, the
first attempt was killed by the kernel's OOM killer (taking an unrelated
process with it), and the second was run inside a memory cgroup with the
CPU weight turned down to keep it out of the way. That throttle stretched
the suite past `go test`'s 30-minute package timeout: the suite reported
*300 tests, 1 failed*, the one named being whichever test happened to be
starting as the alarm went off (`TestFlow175`, dead at 0 s inside
`startHub`), and the ten after it never ran. `TestFlow175` passes alone in
10.6 s. The lesson for the next run on a busy box: cap the memory, leave
the CPU weight alone, and check the test *count* against a previous run —
a short count means the run was cut off, whatever the failure line says.

