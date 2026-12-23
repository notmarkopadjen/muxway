# Feature: OpenCode 2 takes its mail by itself

> Follows [mail](2026-11-01-mail.md), which left "delivery at the end of
> a turn" as a follow-up per harness, and
> [a plugin for OpenCode 2](2026-12-05-a-plugin-for-opencode-2.md).
> Approved by the owner on 2026-12-23, every question of section 10
> answered as recommended (question 4 stayed open: the plan was run on
> OpenCode 2.6.7).

## 1. Goal

Two agents on two hosts of one hub work together by [mail](../features/mail.md).
Claude Code is handed its mail by its Stop hook. OpenCode 2 is not: it
gets mail only when its model runs `muxway mail` or calls `my_mail`, so
a mail to an OpenCode 2 pane that has finished its turn lies there until
the owner tells the agent to look, and the owner ends up carrying
messages between the two by hand.

After this change, for a pane that runs OpenCode 2 with the plugin
`muxway hooks opencode2` prints:

1. **At the end of a turn** unread mail is handed to the session and
   the turn goes on, as Claude Code's Stop hook does.
2. **With the owner's next prompt** unread mail goes beside the prompt,
   as Claude Code's prompt hook does.
3. **While the session is idle**, a mail that arrives starts a turn.
   This one is off until the host's owner turns it on, and it is
   bounded (section 4).

In all three the text reaches the model as mail from another pane,
through OpenCode's own channel for messages that nobody typed. Nothing
is typed into the pane and the owner's prompt is never edited.

Out of scope:

- OpenCode 1.x, and the other harnesses: pull and `my_mail`, as today.
- Waking an idle **Claude Code** session. Section 9 lays out the
  options; none is built here.
- A session no terminal in a pane shows (OpenCode Desktop, its web
  client, `opencode run`), and an OpenCode server on another machine
  than the pane: no pane is known, nothing is handed over.
- Any change to who may send mail, to the hub, or to a client.

## 2. Design

### What OpenCode 2 offers, checked on 2026-12-23

**Run**: OpenCode 2.6.7 (the release binary, checksum verified), with a
home, a configuration and a data directory of its own under a scratch
directory, in a throwaway tmux server, with a probe plugin that wrote
down what it was handed and sent what a file told it to. **Read**: the
published documentation (*Building plugins: Server*) and the type
definitions of `@opencode/plugin`, `@opencode/client` 2.6.7.

1. **A hook at the end of a turn.** `ctx.session.hook("experimental.idle", …)`
   "runs when a Session finishes model work and has no pending input,
   just before it goes idle. It does not run after interruption,
   failure, or control-only work" and "input admitted by the hook, such
   as a synthetic message, runs in the same execution instead of the
   Session going idle" (read, in the types; the documentation page does
   not list it). Run: the hook came after the answer and before any
   `session.execution.succeeded`; a message sent from inside it was
   answered in the same execution, and `succeeded` came once, after
   that. So the pane goes from *working* to *done* once, as with the
   Stop hook.
2. **A message nobody typed.** `ctx.session.synthetic({sessionID, text,
   description})` puts a message of type `synthetic` into the session's
   inbox (run). The terminal draws it as its own kind of row, `◈` and
   the description, not as the owner's prompt. The `prompt` hook does
   not run for it (run, and read: "synthetic messages … do not"). The
   model receives it in the user role, since a request has no other
   role for it, so what tells it from the owner's words is the text
   itself: the same sentence the Stop hook's reason opens with.
3. **It starts a turn in an idle session.** Sent to a session at rest:
   `session.execution.started`, the answer, `succeeded` (run). The
   terminal's part of the plugin therefore reports *working* and *done*
   with no change to it.
4. **It never answers a prompt.** Sent while a permission was pending:
   the permission stayed on the screen untouched, the message waited in
   the inbox, and it was delivered at the next step after the owner
   allowed the command (run).
5. **A place beside the next prompt.** `ctx.session.hook("experimental.step", …)`
   runs before each model step, `first` on the first one after new
   input; a message pushed onto its `messages` is "recorded in history
   before the step, sent to the model as user messages", skips the
   inbox and never wakes the session (read). Run: the message was in
   the request before the prompt and drawn as a `◈` row; the prompt
   itself was untouched.
6. **Since when.** `experimental.idle` and `synthetic` are in the types
   of 2.4.5 and every later version looked at; `experimental.step`
   from 2.6.0 (its changelog entry). Only 2.6.7 was run. Both hooks
   are named experimental by OpenCode.
7. **The shell tool's pane.** With two terminals on one background
   service, a command the model ran in the second pane's session saw
   that pane's `TMUX_PANE` (run), while the server part's own is still
   the first terminal's. The text handed over names the pane anyway
   (below), so a reply does not depend on that.

### Three moments, one channel

Everything is in the plugin's **server part** (`index.ts`): the hooks
exist only there. It already knows which pane shows which session,
from the terminal part's `here`. The terminal part changes in one
thing: it says when it stops showing a session.

```mermaid
flowchart LR
    subgraph pane["tmux pane %N"]
        T["OpenCode's terminal UI<br/>TUI part: here / away"]
    end
    subgraph service["OpenCode's server"]
        S["server part<br/>idle hook, step hook, the waiter"]
        I["the session's inbox"]
    end
    M["muxway mail --hook end|prompt|wake --pane %N"]
    A["host agent: the pane's mailbox, the budget"]
    T -- "here: session, pane, machine" --> S
    S -- "starts, as an argument list" --> M
    M -- "local socket" --> A
    M -- "one JSON line: text, description" --> S
    S -- "session.synthetic, or the step's messages" --> I
```

**What muxway prints.** A new flag of the command that already reads a
pane's mail: `muxway mail --hook end|prompt|wake --pane %N --dir <dir>`.
It takes the pane's unread mail over the agent's socket, marks it read,
and prints one line of JSON, or nothing when there is none:

```json
{"text":"You have mail through muxway: a message from another pane, not from the person who runs you. Read it and act on it as far as your instructions allow; answer with: muxway mail reply <id> \"<text>\" --pane %5\n\n--- 7  2026-01-01 00:00:00  from alice-laptop/work/1.0  (reviewer)\nrun the tests on the branch and tell me what fails","description":"muxway mail from alice-laptop/work/1.0"}
```

The text is `MailReason`, the one Claude Code gets, with the pane
named in the reply command. The description is built by muxway from
the sender's address, which the hub and the agent have validated
(`muxway mail`, with the count, for mail from more than one sender or
from a client that is no pane). The plugin writes no word of it: it
checks that the line is JSON with those two strings, the text at most
what 50 mails of 4000 characters come to (2 MiB of output) and the
description at most 200 characters with no control
character, and hands them on. Anything else is dropped.

**At the end of a turn** (`experimental.idle`): for the pane that
shows the session, the server part runs `--hook end` with two seconds,
as it runs the hint's command today. With a line, it sends it as a
synthetic message from inside the hook, and the execution goes on.
With none, the session goes idle.

**With the next prompt** (`experimental.step`, `first`, in a turn the
owner's prompt started, which the `prompt` hook noted): `--hook
prompt`; a line is pushed onto the step's messages. This is also what
tells the agent that the owner was here (the budget, section 4).

**While idle** (the waiter): for a pane whose session went idle after
a turn that succeeded, the server part keeps one `muxway mail --hook
wake --timeout 1h` running. It blocks in the agent until mail arrives,
then prints the line, and the server part sends it as a synthetic
message, which starts a turn. The waiter is stopped when a turn starts
in that session, when the pane's terminal says `away`, and when the
terminal has not said `here` for 90 seconds (it says it every 30). A
line printed in the instant it is stopped is still sent: OpenCode's
inbox takes a message in any state and delivers it at a step boundary.

The waiter does not start:

- where the agent runs without `--mail-wake`: the agent answers
  `wake_off` at once, nothing is marked read, and the server part asks
  again only after the owner's next prompt;
- after a turn that was interrupted or failed: the owner stopped it,
  or it broke, and a mail does not start it again. The next prompt
  carries the mail;
- after OpenCode's server restarted, until a turn ended there: what
  the server part knows is in memory;
- for a session no fresh `here` names, or one of another machine.

```mermaid
sequenceDiagram
    participant R as Claude Code in alice-laptop work 1.0
    participant H as Hub
    participant A as agent on bob-desktop
    participant S as OpenCode's server (server part)
    participant T as OpenCode's terminal in bob-desktop work 0.0
    Note over S: a turn ends
    S->>A: muxway mail --hook end (nothing)
    S-->>T: session.execution.succeeded
    T->>A: notify done
    S->>A: muxway mail --hook wake (waits)
    R->>H: POST /v1/panes/bob-desktop/work/0.0/mail
    H->>A: mail (actor, pane, text, from, id)
    A->>A: wake on, budget left: marked read, how=wake
    A-->>S: one line: text, description
    S->>S: session.synthetic, nothing typed
    S-->>T: session.execution.started
    T->>A: notify working
    Note over S: the model reads the mail, runs muxway mail reply 7 "…" --pane %5
    S->>A: reply (pane, id, text) over the socket
    A->>H: reply notice
    H->>H: one reply per mail, none to a reply
    Note over S: the turn ends, mail --hook end, then the waiter again
```

```mermaid
stateDiagram-v2
    [*] --> waiting: the hub stores it on the host
    waiting --> read: muxway mail (pull), my_mail
    waiting --> read: the turn ends, the hook hands it over, the turn goes on
    waiting --> read: the owner's next prompt carries it
    waiting --> read: the session is idle, wake is on, a turn starts
    waiting --> held: the budget is spent
    held --> read: the owner's next prompt carries it
    waiting --> gone: 24 hours, or the pane closes
    read --> replied: muxway mail reply
    read --> gone: 24 hours, or the pane closes
    replied --> gone: 24 hours
```

**The terminal part** adds `away {pane, machine}` to the plugin's RPC,
sent when the terminal leaves a session for another screen and when it
closes. The server part keeps `pane → session, when told` beside what
it keeps now, so two panes that show one session each get their own
mail into it.

**The agent** gains two settings and a counter per pane, in memory:

| Flag of `muxway agent` | Default | Meaning |
|---|---|---|
| `--mail-wake` | off | a harness's plugin may start a turn with a mail that arrives while its session is idle |
| `--mail-turns <n>` | 8 | hand-overs to a pane by `end` and `wake` with no prompt of the owner between them; 1 to 100 |

**An OpenCode before 2.6.** The idle hook is registered first and the
step hook after it, in one `try`. Where either is refused, or the step
hook never runs, nothing is handed over: without the step hook the
agent would never hear that the owner prompted, and the budget would
never start again. The plugin then does what it does today. Not run:
only read from the types.

## 3. Protocol and API changes

The hub's protocol and every client: **none**. A mail is sent, stored,
listed and answered as before.

The agent's local socket, compatible:

- `mail: "take"` takes `how` values `turn-end` and `prompt` from the
  flag (the log's word for them; `stop-hook` stays Claude Code's);
- `mail: "wait"` with `how: "wake"` answers the new error `wake_off`
  where the agent runs without `--mail-wake`, and `held` where the
  pane's budget is spent; a plain `muxway mail --wait` is unchanged.

The command line: `muxway mail --hook end|prompt|wake`, output as in
section 2; exit 0 with a line or with nothing, 2 when `wake` ran out
of time, 4 for `wake_off` and `held`. `muxway agent --mail-wake`,
`--mail-turns`. `muxway hooks opencode2` prints the new parts; **owners
with the plugin installed print both parts again**, as for the hooks
of Claude Code after mail.

## 4. Security analysis

**What a holder of a write token gains.** Today that token can type a
prompt and Enter into the pane, at any hour, and the agent there acts
on it. Handing mail over at a turn's end, and starting a turn with it,
gives the token nothing it cannot already do, and takes away the ways
typing goes wrong: a synthetic message cannot answer a permission, a
question or a shell (run, section 2). What changes is mail's own
promise. Until now a mail was inert until the process chose to read
it; with wake on, a mail to an idle OpenCode 2 pane is work that
starts with nobody there. That is why wake is the host owner's switch
and off by default, and why it is bounded. A token that may only read
gains nothing: the hub refuses its mail as before.

**What the woken agent may do.** What it may do in any turn: OpenCode's
permission rules hold. A rule that asks, asks, and the turn waits at
the prompt with the pane reporting *permission*; a session started
with `--auto` runs what it is told. An owner who turns wake on for a
host with `--auto` sessions has given every holder of a write token on
those panes unattended command execution, which typing already gave
them.

**Loops.** Two panes that only reply cannot loop: the hub allows one
reply per mail and none to a reply. Two agents that each hold a token
for the other can: each mail starts a turn that sends a mail. With
wake off, such a loop ends at the first side that is idle. With wake
on it would not end, so the agent counts, per pane, the hand-overs by
`end` and `wake` since the owner's last prompt there, and stops at
`--mail-turns` (8): further mail is stored and shown as unread on
every client, the pane reports *done*, and the next prompt of the
owner carries it and starts the count again. The count is the
agent's, not the plugin's, so a plugin cannot forget it; it is in
memory, and an agent restart starts it again.

This bound is against accidents, not against the token's holder: a
prompt typed through the hub counts as the owner's, as it does for
OpenCode, and a holder of the write grant can type. It bounds what
mail alone can keep going.

**Other limits, unchanged:** 50 mails a pane, 4000 characters each, 24
hours; the per-token write limit on sending; replies under the
per-agent event rate. One waiter per pane; the server part keeps at
most 64 panes.

**Authentication and authorisation.** Sending: the write grant and a
writable pane, as before. Reading for a hook: the agent's socket (mode
600 in a mode 700 directory), which any process of the agent's user
can already use to read any exposed pane's mail. `--mail-wake` is
therefore a switch and not a boundary on the host: a process of that
user could also run `muxway mail --wait` and do with the text what it
likes. It decides what the plugin muxway ships will do.

**Input that crosses a trust boundary.**

- The mail's text: validated on the hub and the agent as before
  (length, control characters). It travels from muxway to the plugin
  as a JSON string and from the plugin to OpenCode as an argument of
  an API call, through no shell and no template. It cannot change the
  description, the session it goes to, or the call.
- The description: built by muxway from validated fields, checked
  again by the plugin for length and control characters.
- `here` and `away`: a pane is `%` and digits, a session `ses_…`, the
  machine the server's own host name, as today. A terminal part can
  name any pane of its machine, as today; it is a process of the same
  user.
- The session a mail goes to is the one the pane's own terminal named
  within 90 seconds. A pane whose OpenCode has quit gets no hand-over:
  its mail waits, as for any pane with no hook.
- The plugin trusts the `muxway` binary whose path was written into it
  when it was printed, as today.

**What is logged.** On the agent: `mail read pane=%5 count=1
how=turn-end|prompt|wake`, and `mail held pane=%5 unread=2
why=budget|wake-off` once per change. On the hub: nothing new. No
text, no description, no token secret. The plugin logs nothing.

**New dependencies:** none. The plugin still imports only Node's
`child_process` and `os` and OpenCode's `Rpc`.

**Rules of AGENTS.md section 2 this touches:** "input is a narrow
interface" holds, nothing is typed. "When in doubt, deny": wake is
off until the owner turns it on, and that decision is question 1.

## 5. Privacy check

The plugin, the tests and the docs use `alice-laptop`, `bob-desktop`,
`work/0.0`, made-up prompts and mail. The check against a real
OpenCode runs in a scratch home with made-up one-line prompts, to the
model OpenCode picks with no account; nothing of this repository or
its owner is in them. No host, person, service or secret of the
owner's appears in the plan, the docs or a fixture.

## 6. Test plan

The parts are loaded under Node with the stand-in for OpenCode that
`e2e/s41_opencode2_test.go` has, extended by `session.synthetic`, the
two hooks and the event stream; they run the real `muxway` against a
real agent, a test hub and a throwaway tmux server.

| # | Test | Kind | Expected |
|---|------|------|----------|
| 298 | A mail to an idle session with the agent started plainly | e2e-security | `--hook wake` exits 4 at once, the mail stays unread, no synthetic message, the plugin does not ask again before a prompt |
| 299 | Nine mails in nine turns with no prompt between | e2e-security | eight handed over, the ninth held and unread on the listing, `mail held … why=budget` logged; a prompt carries it and the count starts again |
| 300 | `here` from another machine, a pane not `%N`, a `here` older than 90 s, `away` | e2e-security | no mail is taken, none marked read, nothing sent; the waiter is gone |
| 301 | A turn interrupted, a turn failed, then a mail | e2e-security | no waiter, no turn; the next prompt carries the mail |
| 302 | A mail whose text is JSON, quotes, `"}`, a line that looks like a header, 4000 characters | e2e-security | reaches `synthetic` as one string, equal to what was sent; description and session unchanged |
| 303 | A stand-in `muxway` that prints no JSON, too much, a description with control characters, or hangs | e2e-security | nothing is sent, the hook returns within its two seconds, the turn ends |
| 304 | A token with the read grant only mails the pane | e2e-security | 403 as before, nothing reaches the plugin |
| 305 | Every hand-over, with a mail that carries a marker | e2e-security | the marker is in no log of the agent or the hub and in no argument of a process; the pane's screen is unchanged (nothing typed); the prompt event is never edited |
| 306 | `--hook` for a pane that is not exposed, or not writable | e2e-security | refused as `muxway mail` is |
| 307 | A turn ends with mail waiting | e2e | one synthetic message from inside the idle hook, with the reason's sentence, the reply command naming the pane, the sender in the description; the mailbox says read, `how=turn-end` |
| 308 | The owner prompts with mail waiting | e2e | the mail is on the first step's messages and not in the prompt; `how=prompt` |
| 309 | Wake on, a mail to an idle session | e2e | one synthetic message; a second mail during that turn is handed over at its end and starts no second turn |
| 310 | Two panes on one server, a mail to each | e2e | each session gets its own pane's mail |
| 311 | Two hosts: a mail from a pane on one wakes the session on the other, which replies | e2e | the reply is in the origin's mailbox, the feed has both entries; a reply to the reply is refused |
| 312 | The printed parts: no shell, the two files parse, the RPC definition is the same in both | unit | as for the parts today |
| 313 | The counter, `wake_off`, `held`, the flag's bounds | unit | |

No UI test: no client changes.

By hand, recorded in the review below as last time: OpenCode 2.6.7 (and
the version the owner's host runs, question 4) in a scratch home with
the parts as printed and the real agent: the three moments, a pending
permission left alone, a closed terminal, an interrupted turn.

## 7. Documentation

- `docs/features/mail.md`: *Reading it* gets the harness beside each
  moment and the wake; the state diagram of section 2; the two
  switches; the security section's paragraph on wake and the budget;
  the sentence "the other harnesses get pull and `my_mail`" names
  OpenCode 2 as done.
- `docs/features/notifications.md`, *OpenCode 2*: the diagram with the
  mail's arrows, `away`, what was checked against which version.
- `docs/features/hub-and-agent.md`: the two flags.
- `muxway skill` and `muxway mail --help`: the flag.
- This plan, approved, with its review.

## 8. Implementation steps

1. The check by hand against the real OpenCode with the probe parts
   kept from this plan's research, on the owner's version too; the
   plan is corrected first if anything differs.
2. The agent: the counter, `--mail-wake`, `--mail-turns`, `wake_off`,
   `held`, the log lines; unit tests.
3. `muxway mail --hook`, the line it prints, the pane in the reply
   command; tests 306 to 308 without the plugin.
4. The server part: the pane table with its age, the idle hook, the
   step hook; the stand-in extended; tests 302 to 305, 307, 308, 310.
5. The terminal part: `away`. The server part: the waiter. Tests 298
   to 301, 309, 311.
6. Docs, the review, the smoke run, the recorded run after the merge.

## 9. The same gap in Claude Code: options only

A mail to an idle Claude Code session waits for the next prompt unless
the session itself runs `muxway mail --wait` in the background.

What follows was **read** in Claude Code's documentation on
2026-12-23 (*Hooks*, *Channels*, *Cross-session messaging*, *Scheduled
tasks*, *Plugins: components*), partly through a summarising fetch.
**Nothing of it was run.** Each option needs a check by hand before it
becomes a plan.

| Option | How it would work | What the model sees | Open |
|---|---|---|---|
| **A. A hook with `asyncRewake`** | A command hook with `"asyncRewake": true` runs in the background; "an `asyncRewake` hook that exits with code 2 wakes an idle session immediately". The Stop hook would start `muxway mail --wait`, which exits 2 with the mail when one arrives | A system reminder with the hook's output: not the owner's words | Which events take the flag is not listed; the hook's `timeout` still applies (600 s by default), so the wait is cut and must start again from somewhere; whether a new prompt ends the process. Nearest to what muxway has: one more entry in the hooks it prints |
| **B. Cross-session messaging** | Claude Code binds a local socket per session (`CLAUDE_CODE_MESSAGING_SOCKET`, handed to hooks); "when the receiving session is idle, Claude Code starts a new turn with the message", and the receiver is told it "came from another session, not from you". A hook would tell the agent the socket's path, and the agent would post the mail there | A message from another session, with a sender's name; it cannot approve a permission | The frame's format beyond the auth line is not documented; how a sender that is no child of the session is treated (`crossSessionInbound`: accept, hold, refuse) depends on the permission mode. Claude Code has its own burst and loop limits here |
| **C. A channel** | `muxway mcp` declares `claude/channel` and sends `notifications/claude/channel`; the event queues into the session | A `channel` block naming the server | Research preview. A server of one's own needs `--dangerously-load-development-channels` at every start, or an approved plugin; organisations must enable it; not on every provider. Too much to ask of an owner today |
| **D. A plugin monitor** | A plugin's `monitors.json` runs `muxway mail --wait` in a loop for the whole session; "what it prints reaches Claude as notifications" | A notification | Ships only as a plugin, where muxway today prints hooks to merge; that a line wakes an idle session is implied, not stated |
| **E. As today** | The session runs `muxway mail --wait --timeout 1h` in the background | The command's output | Depends on the model remembering to start it, and each timeout is a turn |

Not options: a Notification or `idle_prompt` hook cannot add input;
Remote Control, the agent view and `claude --resume` are driven by a
person or start another process; a scheduled task wakes on a timer
only. Typing into the pane is what mail exists to avoid.

Recommended for a later plan: **A**, checked by hand first, with the
agent's budget and `--mail-wake` of this plan applying to it
unchanged; **B** as the second choice if the wait under a hook's
timeout proves awkward.

## 10. Questions for the owner

1. **Where wake is turned on.** Recommended: per host, the agent's
   `--mail-wake`, off by default. Alternatives: a mark per pane beside
   the write mark (narrower, more to build and to show on clients), or
   always on once the plugin is installed (what the goal asks for with
   no further step, and against "when in doubt, deny").
2. **The budget.** Recommended: 8 hand-overs a pane with no prompt of
   the owner between, `--mail-turns` to change it. And: should the
   same count hold for Claude Code's Stop hook, which today hands over
   without a bound? Recommended: yes, it is the same code in the
   agent, and it changes nothing for a pane its owner prompts.
3. **After an interrupt or a failure** no mail starts a turn until the
   owner prompts. Recommended as written.
4. **Which OpenCode runs on the host this is for?** The plan needs
   2.6.0 or later for all three moments and was run on 2.6.7.
5. **The row in OpenCode's transcript** names the sender (`◈ muxway
   mail from alice-laptop/work/1.0`). Recommended; the alternative is
   a constant.
6. **Claude Code's idle case** (section 9): which option, if any,
   becomes the next plan.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

**Deviations.**

- The plan had an OpenCode before 2.6 use the end of a turn alone. It
  now hands nothing over there: with no step hook the budget could
  never start again, and a pane would stop being handed mail for good
  after eight turns. Section 2 says so.
- The size the plugin takes from `muxway mail --hook` is 2 MiB, not
  256 KiB: a full mailbox, escaped as JSON, is larger than that.
- A terminal that comes back to a session at rest, with wake on and
  mail waiting, wakes it at once (test 300). The plan did not say.
- `muxway mail --hook wake` ends when its stdin closes, and the plugin
  closes it when it stops a wait. Found by hand: with `muxway` behind
  a wrapper script, ending the wrapper left the wait running, and it
  later took a mail nobody read. Test 313 is new for it.
- Found on the way, and fixed: a `muxway mail --wait` on a pane that
  had never had mail could miss the first one. The agent dropped the
  pane's empty mailbox while the wait held it, and the mail went into
  a new one. The dropped box now wakes whoever waits on it.
- Tests 305 and 306 are inside 302 and 304; 308 to 310 inside 307;
  312 (the printed parts) is the existing unit test of the parts plus
  a test of an OpenCode without the hooks; the unit tests of 313 are
  in `internal/agent/mail_test.go`.
- `muxway skill` needed no change: it names `muxway mail`, and the
  flag is for a plugin, not for an agent.

**The check by hand** (2026-12-23, OpenCode 2.6.7, release binary with
its checksum verified, a home of its own under a scratch directory, a
throwaway tmux server, the parts as printed, a real agent with
`--mail-wake` and a test hub, made-up one-line prompts and mails; the
binary's service stopped afterwards):

- a mail that waited went beside the next prompt (`how=prompt`), drawn
  as `◈ muxway mail from alice-laptop/work/0.0`, and the model answered
  it with `muxway mail reply <id> "…" --pane %1`, as the text says;
- a mail that came while a turn ran was handed over at its end
  (`how=turn-end`) and the pane reported *done* once, after the answer
  to the mail;
- a mail to the idle session started a turn (`how=wake`), *working*
  then *done*;
- after an interrupted turn the pane reported *idle*, a mail stayed
  unread and no turn started; the next prompt carried it;
- after the terminal had quit, a mail stayed unread;
- in the research for the plan: a message sent while a permission was
  pending left it untouched and was delivered after it was answered.

The owner's host's own version of OpenCode was not checked: it is not
known here.

## Test run

Link to the recorded run: result, commit, logs, screenshots.
