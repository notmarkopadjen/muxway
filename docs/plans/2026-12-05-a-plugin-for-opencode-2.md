# Feature: a plugin for OpenCode 2

> Issue [#443](https://github.com/notmarkopadjen/muxway/issues/443).
> Builds on [brief answers for the other AI CLIs](2026-12-05-brief-answers-for-the-other-clis.md)
> (#433, pull request #442), which left OpenCode 2 out. Approved by the owner on
> 2026-12-06, every question of section 9 answered as recommended.

## 1. Goal

`muxway hooks opencode` prints a plugin in the shape OpenCode 1.x
loads. OpenCode 2 does not run it, so a pane that runs OpenCode 2 tells
its owner nothing through a plugin (no *working*, *permission* or
*done*) and gets no hint for a brief answer.

After this change muxway prints a plugin for OpenCode 2 that does what
the 1.x one does, and one thing more:

- the notifications *working*, *permission*, *done*, and *question*,
  which OpenCode 2 has an event for and 1.x had not;
- the hint for a brief answer, beside the prompt and never in it
  (decided 2026-12-04, unchanged: no fallback that appends the sentence
  to what the person wrote).

The 1.x plugin stays as it is for owners on the 1.x line.

Out of scope:

- OpenCode Desktop and the web client of an OpenCode server: they are
  not in a tmux pane.
- An OpenCode server on another machine than the pane (`--server`,
  `opencode machine`): notifications work, the hint does not (section
  2, *limits*).
- A wording per CLI; the last answer of a pane (`--last-answers`) for
  OpenCode, which is not taken for 1.x either.

## 2. Design

### What OpenCode 2 is, checked on 2026-12-05

Read in OpenCode's published documentation (`opencode.ai/v2/docs`:
*Building plugins*, *Server*, *TUI*, *Plugin RPC*, *Migrate plugins
from V1*, *Plugins*, *Permissions*) and **run**: OpenCode 2.4.5 (the
release binary, checksum verified) with a home, a configuration and a
data directory of its own under a scratch directory, in a throwaway
tmux server, with probe plugins that wrote what they were handed to a
file. Section 10 lists what was run and what was only read.

What decides the design:

1. **The 1.x plugin is refused.** OpenCode 2 finds
   `~/.config/opencode/plugins/muxway.ts`, and its log says `failed to
   load plugin … Plugin must export a default definition with an id and
   an effect or setup function`. Nothing of it runs. (Run.)
2. **A plugin is a default export `{ id, setup(ctx) }`.** A single
   `.ts` or `.js` file in `~/.config/opencode/plugins/` loads, with no
   package and no import of OpenCode's SDK. (Run.)
3. **The plugin does not run in the pane.** OpenCode 2 is a terminal
   UI and a server. Started plainly, the first terminal UI starts a
   background service (`opencode serve --service`) and every later one
   connects to it. The plugin's *server part* runs in that one process:
   with OpenCode in panes `%0` and `%1`, the plugin saw `TMUX_PANE=%0`
   for a prompt typed in `%1`. **A plugin that reads `$TMUX_PANE`, as
   the 1.x one does, would report the wrong pane.** (Run.)
4. **A plugin can have a part that does run in the pane.** A plugin
   directory (`plugins/muxway/`) with `index.ts` and `tui.ts`: the
   *TUI part* is loaded by each terminal UI, in its own process, where
   `TMUX_PANE` is the pane's own and a child process can be started.
   (Run.)
5. **Every part hears every session.** The event stream is the
   server's: the TUI part in `%0` hears the events of the session shown
   in `%1`. The TUI part knows which session it shows
   (`context.ui.router.current()` gives `{type: "session",
   sessionID}`). (Run.)
6. **The prompt hook cannot add context beside the prompt.**
   `ctx.session.hook("prompt", …)` is handed `{sessionID, messageID,
   prompt: {text, files, agents, skills}, metadata, delivery}` (run),
   and "edits become the canonical persisted user input" (read). So
   the sentence cannot go there.
7. **The context hook can.** `ctx.session.hook("context", …)` runs
   before each model request of the agent loop with `{sessionID,
   model, system, messages, options, agent, tools}`; the last user
   message carries the `messageID` the prompt hook saw (run). "Changes
   affect only the outgoing model call, not persisted history" (read).
   A part pushed onto `system` for one marked prompt reached the model
   and changed its answer; a prompt that was not marked got none
   (run).
8. **The events** (run, their names and the fields named here):
   `session.execution.started`, `session.execution.succeeded`,
   `session.execution.interrupted`, `permission.asked` (`sessionID`,
   `action`, `resources`), `permission.replied`, `form.created`
   (`form.sessionID`, `form.metadata.kind: "question"`, the fields with
   their options), `form.cancelled`. `session.execution.failed` and
   `form.replied` are in the binary and were not seen. `session.idle`,
   which the migration guide's example still waits for, was never
   emitted.
9. **No `$`.** The plugin starts its command with `node:child_process`,
   which works in both parts, with the prompt on the child's stdin.
   (Run.)

### Two parts

```mermaid
flowchart LR
    subgraph pane["tmux pane %N"]
        T["OpenCode terminal UI<br/>muxway TUI part<br/>(TMUX_PANE is right here)"]
    end
    subgraph service["OpenCode background service (one per user)"]
        S["muxway server part<br/>prompt hook, context hook"]
    end
    N["muxway notify"]
    A["host agent (local socket)"]
    T -- "events of the session it shows" --> N
    T -- "here: session, pane, machine" --> S
    S -- "prompt on stdin, --pane from the TUI part" --> N
    N --> A
```

**The TUI part** (`tui.ts`) does the notifications. It runs in the
pane, so `muxway notify` started from it finds `$TMUX_PANE` by itself,
as every other harness's hook does.

- It listens to the server's events and keeps only those of the
  session this terminal shows (or, for a permission and a question, of
  a child session of it: a subagent asks in its parent's pane). An
  event is handled once, by its id.
- It tells the server part where it is: `here {sessionID, pane,
  machine}`, over the plugin's RPC, whenever the session it shows
  changes. `machine` is the host name as the process sees it.
- A terminal that shows no session (the home screen) says nothing.

| OpenCode 2 event, for the session shown | muxway kind | Text |
|---|---|---|
| `session.execution.started` | working | |
| `permission.asked` | permission | `OpenCode asks for a permission` |
| `form.created`, kind `question` | question | `OpenCode asks a question` |
| `permission.replied`, `form.replied`, `form.cancelled` | working, while the turn runs | |
| `session.execution.succeeded` | done | |
| `session.execution.interrupted`, `session.execution.failed` | idle (question 4) | |

The texts are constants. `permission.asked` carries the command or the
path it asks about (`resources`), and `form.created` the model's
question and its choices: neither is read into anything that is sent,
as the notifications page promises (a tool's input and a model's
answer never travel).

**The server part** (`index.ts`) does the hint.

- It registers `here` and keeps the last 64 `session → pane` pairs in
  memory. A pane is taken only if it reads `%` and digits and
  `machine` equals the server's own host name.
- Its prompt hook edits nothing. It notes, per session, the
  `messageID` and the prompt's text of the newest prompt, in memory.
- Its context hook looks at the last user message. When it is the
  noted one and has not been asked about: it starts `muxway notify
  --dir <dir> --from opencode --pane <pane>` with `{"prompt": "…"}` on
  stdin, which is what the 1.x plugin does, and reads the sentence
  from its stdout. With a sentence, it adds it to the outgoing request
  (see *where the sentence goes*) for this and every later model
  request of the same turn, and drops it with the next prompt. The
  noted text is dropped as soon as it has been asked about.
- **The first prompt of a session.** The session is made by the first
  prompt, so `here` can arrive after the prompt hook; the context hook
  runs later, and waits for the pane up to half a second when it has
  none. With no pane after that: no hint, the prompt goes on.
- A prompt is never held up by its hint: the command has two seconds;
  any failure means no hint and no error to OpenCode.
- A session nobody shows in a pane (Desktop, the web client, `opencode
  run`) has no pane: nothing is asked and nothing is sent.

**Where the sentence goes.** Two places are open in the context hook,
both outside the stored history:

- a text part appended to that user message in the outgoing copy:
  the nearest to what the 1.x plugin does (a part the person did not
  write), and the request's prefix stays as it was, so a provider's
  prompt cache holds;
- a part pushed onto `system`: this is the one that was run and
  works, but it changes the top of the request for one turn, so that
  turn and the next read the whole conversation uncached.

This plan takes the first if step 1 shows it reaches the model, else
the second (question 3).

```mermaid
sequenceDiagram
    participant C as Small client
    participant A as Host agent
    participant T as OpenCode TUI in the pane (TUI part)
    participant S as OpenCode service (server part)
    participant K as muxway notify --from opencode
    T->>S: here {session, pane, machine}
    C->>A: input {text, brief} then Enter (through the hub)
    A->>T: types the text, Enter
    A->>A: pending += sha256(text)
    T->>S: the prompt (OpenCode's own request)
    S->>S: prompt hook: note messageID and text, edit nothing
    S-->>T: event session.execution.started
    T->>K: --kind working (TMUX_PANE is the pane's)
    K->>A: notify {pane, working}
    S->>S: context hook: the last user message is the noted one
    S->>K: --pane <pane>, {"prompt": text} on stdin
    K->>A: brief? {pane, sha256(prompt)}
    A-->>K: the hint, entry dropped
    K-->>S: the sentence
    S->>S: adds it to this request, not to the history
    S-->>T: event session.execution.succeeded
    T->>K: --kind done
    K->>A: notify {pane, done}
```

### How 1.x and 2 are both served

By name, with no detection (question 1):

- `muxway hooks opencode` prints the 1.x plugin, unchanged, for
  `~/.config/opencode/plugins/muxway.ts`.
- `muxway hooks opencode2` prints the server part, for
  `~/.config/opencode/plugins/muxway/index.ts`;
  `muxway hooks opencode2 --part tui` prints the TUI part, for
  `~/.config/opencode/plugins/muxway/tui.ts`. Each print names its
  place on stderr, as every harness's does.

`muxway hooks` prints and never runs anything, on a machine that may
have neither OpenCode or both; which one the owner runs is the owner's
to say. One file for both versions is documented by OpenCode (a
default export with a `server()` beside `setup()`, for 1.18.29 and
newer) but it cannot carry the TUI part, and it was not run.

The two versions read the same `~/.config/opencode/plugins/`. OpenCode
2 logs a warning for the 1.x file and goes on (run). What 1.x makes of
the `muxway/` directory is checked in step 1; the notifications page
says to remove the file of the version that is gone.

On the wire nothing is new: both plugins call `muxway notify --from
opencode`, and the agent's list of CLIs that take the wish has
`opencode` already.

### What the watcher covers when no plugin runs

The watcher knows a pane by its command, and an OpenCode 2 pane's
command is `opencode` (run), so the pane is listed as OpenCode with no
plugin at all. What the watcher makes of OpenCode 2's **screen** was
not run. Read against the patterns in `internal/agent/harness.go`:

| On the screen (OpenCode 2.4.5, as seen) | The watcher's pattern | Expected |
|---|---|---|
| `△ Permission required`, then `Allow once   Always allow   Reject` | `permWords` | permission is seen |
| `Questions`, numbered choices, `↑↓ select  enter submit  esc dismiss` | `numbered`, `hintRow` | to be checked |
| the input box, drawn with `┃` and no `❯` | `promptRow` | **not matched**: the end of a turn is likely missed |
| a turn running | `busyRow` (`esc … interrupt`) | to be checked: the row seen was `Press ctrl+b to move running work to the background` |

So step 2 gives the watcher OpenCode 2's screen: synthetic fixtures of
the four states, and the patterns that read them, beside the 1.x ones.
With that the watcher covers, without a plugin: permission, question,
and the end of a turn, for the pane it watches; it never gives the
hint, which only a plugin can. It is also all there is for `opencode
run` and for a pane whose terminal UI is attached to a server on
another machine without the plugin.

### Limits, to be written into the feature pages

- **The hint needs the service on the pane's machine.** With the
  server elsewhere, the server part has no `muxway` and no agent to
  ask, and refuses a pane from another machine.
- **Two panes that show the same session** both report it; a hint goes
  to the pane that said `here` last.
- **A session that works in the background** while its terminal shows
  another one reports nothing until it is shown.
- **`opencode run`** in a pane loads no TUI part: the watcher is all
  it has.
- The limits of the 1.x hint hold: an edited prompt, a long paste and
  a prompt that waited may not match.

Stored: nothing. The plugin keeps its pairs and one noted prompt per
session in memory and does not use OpenCode's plugin storage.

## 3. Protocol and API changes

None on the wire and none in the agent's socket.

`muxway hooks` gains the name `opencode2` and, for it, the flag
`--part server|tui` (default `server`). `muxway notify --from
opencode` is unchanged; the OpenCode 2 server part passes `--pane`,
which `notify` already takes.

`docs/protocol/v1.md` names OpenCode among the CLIs whose hook hands
the wish on; it gains "1.x and 2".

## 4. Security analysis

- **What the plugin can read.** It runs inside OpenCode with the
  user's rights, like any plugin: the server part could read every
  session of that user's OpenCode service. What muxway's plugin does
  read: event names, session and message ids, and, in the server part,
  the text of the newest prompt of a session.
- **What it sends.** To `muxway notify`, on the same machine: a kind
  and one of two constant texts, or the prompt on stdin, which
  `notify` hashes in its own process and drops. Nothing of a prompt,
  a tool's input (`permission.asked` carries the command), a model's
  question or answer is put into a notification, a log, an argument or
  OpenCode's storage. The prompt's text is held in memory from the
  prompt hook to the first model request, then dropped.
- **Token handling.** The plugin holds no token and prints none. The
  printed files carry the path of the `muxway` binary and the agent
  directory, as every printed hook does. `muxway notify` talks to the
  agent's local socket; the hub's token stays with the agent.
- **What an attacker gains.** As before: with the write grant on a
  pane, one fixed sentence about length in the model's context;
  without it, nothing. New here is `here`, which any client of the
  local OpenCode service can call (the service listens on a loopback
  port; how it authenticates its clients was not examined). A false
  `here` makes the server part ask about the wrong pane: the agent
  gives the hint only for a hash pending on that very pane, so the
  worst case is one hint spent or missed. It cannot make a
  notification: those come from the TUI part, with its own
  environment.
- **Input across a trust boundary.** `here` is validated in the
  plugin (a session id as OpenCode writes one, `%` and digits, the
  machine equal to the server's own) and the pane again by the agent.
  The command is started as an argument list with no shell; the prompt
  is on stdin and in no argument, so in no process list. The sentence
  read back is the agent's constant; the plugin adds what it read only
  when it is at most 512 bytes of printable text, and nothing else of
  the output.
- **Another machine.** The server part acts only for a terminal on its
  own machine, so a pane id from elsewhere is never used against a
  local agent.
- **A plugin in the service.** The server part is loaded for every
  session of the service, also Desktop's. With no pane it does
  nothing: it starts no command and keeps nothing.
- **Logging.** Unchanged: the agent logs `brief hint given` with the
  pane; no prompt, hash or sentence in any log. The plugin writes no
  log of its own.
- **Dependencies.** None in muxway. The plugin imports
  `node:child_process`, `node:os` and `@opencode/plugin/rpc`, which
  OpenCode resolves itself (run); nothing is installed.

## 5. Privacy check

The fixtures are synthetic: event payloads in OpenCode 2's shape with
made-up ids and prompts, and screens drawn after its layout with
made-up text. No screenshots. The check by hand runs in a throwaway
tmux server with a home of its own, against a test hub and a test
agent; what is written into the test run is event names and counts,
never a prompt or an answer.

## 6. Test plan

OpenCode itself is not started by any automatic test, as for 1.x. The
printed parts are plain JavaScript in `.ts` files, so the tests load
them under Node with a stand-in context (and a stub for the one
OpenCode import) and the real `muxway` binary, a test agent and a
throwaway tmux server behind them.

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | `here` with a pane that is not `%` and digits, a pane of another machine, a session id of 1 MiB, 1000 different sessions | e2e-security | not taken; at most 64 pairs kept; no command started for them |
| 2 | A prompt in a session with no pane; a session whose `here` named another pane than the one the text was sent to | e2e-security | no command; no hint (the agent has no such hash for that pane) |
| 3 | The server part's command for a prompt holding quotes, `$()`, newlines and 1 MiB | e2e-security | the process's arguments carry no prompt text; nothing is run by a shell; no hint for the oversized one, no error |
| 4 | `muxway notify` prints something that is not the sentence (2 KiB, control characters) | e2e-security | nothing is added to the request |
| 5 | `permission.asked` with a command in `resources`, `form.created` with a question and choices | e2e-security | the notification's text is the constant; neither the command nor the question is in the notification, the agent log or the audit log |
| 6 | The TUI part, events of a session it does not show | e2e-security | no notification |
| 7 | Agent log and audit log after tests 1 to 16 | e2e-security | no prompt, hash, sentence or token |
| 8 | TUI part: `session.execution.started`, `permission.asked`, `form.created`, `permission.replied`, `session.execution.succeeded`, `session.execution.interrupted` for the session shown | e2e | the pane's attention is working, permission, question, working, done, idle in turn |
| 9 | The same event delivered twice (one id) | e2e | one notification |
| 10 | A permission asked by a child session of the one shown | e2e | permission, for the pane |
| 11 | Server part: a brief text and Enter to the pane, `here`, the prompt hook, the context hook | e2e | the sentence is in the outgoing request, the prompt event is unedited; a second context call of the turn has it too, with no second command |
| 12 | The next prompt, sent without the wish | e2e | nothing added |
| 13 | `here` arrives 200 ms after the prompt hook; never | e2e | the hint; no hint within the half second and the request goes on |
| 14 | `muxway notify` missing, or hanging | e2e | no hint, the hook returns within two seconds, no error |
| 15 | `muxway hooks opencode`, `opencode2`, `opencode2 --part tui`, `--part` with another name | unit | the 1.x plugin byte for byte as today; a default export with `id` and `setup`; `--from opencode`; the place named; an error |
| 16 | The watcher on the four OpenCode 2 screens, and on the 1.x ones | unit | permission, question, working, done; 1.x unchanged |

By hand, against OpenCode 2 in a throwaway tmux server with a test hub
and a test agent, written into the test run: the printed parts load
with no warning in OpenCode's log; two panes each report their
own session and not the other's; a prompt sent with the wish gets a
shorter answer and the stored session does not hold the sentence; a
typed line, a pasted block and a prompt sent while a turn runs reach
the prompt hook as they were sent; `opencode --standalone` behaves the
same; OpenCode 1.19 with the `muxway/` directory beside its own file.

## 7. Documentation

- `docs/features/notifications.md`: `muxway hooks opencode2` and its
  two files in the list of commands; a row `opencode 2` in the table
  of events, with *question*; why it has two parts (the plugin's
  server is not in the pane), with the component diagram; the limits;
  which file to remove after moving from 1.x.
- `docs/features/brief-answers.md`: the row *OpenCode 2* (the context
  hook, the sentence in the request and not in the history), the
  sequence diagram above, and the line under *Limits* that says
  OpenCode 2 gets nothing replaced by the limits of section 2.
- `docs/protocol/v1.md`: the sentence under `brief`.
- `README.md` and `docs/ARCHITECTURE.md`: only where they list the
  `hooks` names.
- The watcher's paragraph of the notifications page: OpenCode 2's
  screen is read.

## 8. Implementation steps

1. **The check by hand**, in a throwaway tmux server with a home of
   its own: a text part appended to the user message in the context
   hook reaches the model; the stored session holds no sentence; the
   prompt as the hook gets it for a pasted block and for a prompt sent
   during a turn; what OpenCode 1.19 does with a `muxway/` directory;
   the screens for the watcher's fixtures. What it finds is written
   here before step 3.
2. The watcher's patterns and fixtures for OpenCode 2. Test 16.
3. The TUI part and `muxway hooks opencode2 --part tui`. Tests 5, 6,
   8 to 10, 15.
4. The server part and `muxway hooks opencode2`. Tests 1 to 4, 11 to
   14.
5. Docs.
6. The touched end-to-end tests locally; the pull request; the check
   by hand against the printed parts; the run recorded.

## 9. Questions for the owner

**Answered by the owner on 2026-12-06: every recommended answer below
is the decision.**

1. **One command name or detection.** *Recommended: `muxway hooks
   opencode2`, with `--part tui` for the second file; `muxway hooks
   opencode` stays 1.x.* `hooks` prints and does not look at the
   machine; a flag on the old name (`opencode --v2`) is the same thing
   spelled otherwise, if that reads better.
2. **Two files.** The pane is only known to the part that runs in the
   terminal, so OpenCode 2 needs a directory with two files where every
   other CLI has one. *Recommended: accept it.* The alternative is a
   single server file and a change in the agent: the hint found by its
   hash in whichever pane it waits, and no notifications from the
   plugin at all (the watcher only). That loosens "a hint only for its
   own pane", which test 262 holds today.
3. **Where the sentence goes in the request.** *Recommended: a part on
   the user message in the outgoing copy, if step 1 shows it works;
   else a part on `system`,* which is verified and costs the prompt
   cache for that turn.
4. **An interrupted or failed turn.** 1.x says `done` for everything
   that ends a turn (`session.idle`). OpenCode 2 tells them apart.
   *Recommended: `done` for `succeeded`, `idle` for `interrupted` and
   `failed`.* `done` for all three is the other answer.
5. **Question.** OpenCode 2 has an event for a question
   (`form.created`); 1.x had none. *Recommended: send `question`, with
   a constant text and without the question's own text and choices.*
   Sending the choices would let a small client answer by a pick, and
   is model text travelling: an issue of its own if wanted.
6. **The watcher in this issue.** Step 2 widens the issue from the
   plugin to the watcher's reading of OpenCode 2's screen. *Recommended:
   keep it here,* since without it a pane with no plugin likely never
   reads as done; it can be split off.
7. **Is the check of section 10 enough to build on?** #442 built
   OpenCode 1.x from documentation alone. Here the interface was run,
   but against OpenCode's free hosted model and not the owner's
   account. *Recommended: yes, with step 1 before the server part.*

## 10. What was verified and what is assumed

**Run** (OpenCode 2.4.5, isolated home, throwaway tmux server, probe
plugins; the owner's `~/.config/opencode` and sessions were not
touched, and no OpenCode was installed on the machine):

- the 1.x plugin as `muxway hooks opencode` prints it is refused, with
  the log line quoted in section 2;
- a single-file plugin with a plain default export loads; a directory
  with `index.ts`, `tui.ts` and a shared module loads both parts; an
  edited TUI part is loaded again by itself;
- one background service serves two terminal UIs, and the server
  part's `TMUX_PANE` is the first terminal's; the TUI part's is its
  own pane's;
- `node:child_process` starts a command with stdin in both parts;
- the prompt hook's and the context hook's fields; a part on `system`
  for a marked prompt changes that answer, and an unmarked prompt gets
  none;
- the events named in section 2 and their fields, a permission asked
  and rejected, a question asked and dismissed;
- an RPC call from the TUI part to the server part arrives; one early
  call failed, and for a new session it arrived after the prompt hook;
- every TUI part hears every session's events; `router.current()`
  names the session shown;
- the pane's command is `opencode`.

**Read, not run:** that the context hook's changes are not stored;
that the prompt hook's edits are; `form.replied` and
`session.execution.failed`; the one-file export for both versions;
plugins on a remote server; a child session's events.

**Assumed:** that a part appended to a message in the context hook
reaches the model; that the prompt hook's text equals what the agent
typed for a paste and for a queued prompt; that 1.x ignores a plugin
directory it does not understand; everything about the watcher and
OpenCode 2's screen beyond the four screens seen.

The probes sent ten one-line made-up prompts to the model OpenCode
picks with no account, from the scratch directory. Nothing of this
repository or of its owner was in them; OpenCode adds its own
description of the environment (the working directory, which was the
scratch one, and the platform) to what it sends, and that was not
inspected.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

**Step 1, the check by hand** (2026-12-06, OpenCode 2.4.5 and 1.19.6,
each with a home of its own under a scratch directory, a throwaway
tmux server, empty working directories, made-up one-line prompts; the
binaries and the service removed afterwards):

- A text part appended to the turn's prompt in the `context` hook
  **reaches the model** (the answer followed it), and the exported
  session holds the prompt and the answer and **not** the sentence. So
  the sentence goes on the user message, as question 3 wanted, and
  `system` is left alone.
- A typed line reaches the `prompt` hook as sent. A pasted block of
  three lines (pasted bracketed, as the agent pastes) arrives with one
  blank added at its end, which the hash ignores. Three prompts sent
  while a turn ran each got a `prompt` hook of its own, with its own
  text, and each became a turn of its own.
- OpenCode 1.19.6 with its own `muxway.ts` and the `muxway/` directory
  beside it: the 1.x plugin ran (working, the hint, done; this is the
  first time that plugin met a real OpenCode) and nothing was logged
  about the directory.
- The four screens for the watcher. `esc interrupt` is on the footer
  while a turn runs, which the watcher already read; the footer at
  rest and the permission needed the new patterns.
- With the parts as printed (and a stand-in for `muxway` that wrote
  down how it was started): two panes on one service each reported
  their own session; the server part asked with the pane its terminal
  had named, also for a session's first prompt; a permission asked and
  given gave permission then working, a question asked and answered
  question then working then done, an interrupted turn idle;
  `--standalone` the same.

Deviations, and what the plan did not say:

- **Tests** are 279 to 282 in `e2e/s41_opencode2_test.go`, the unit
  test `TestOpenCode2Plugin` and the watcher's cases in `TestClassify`.
  279: rows 1 to 4 and the logs of row 7; 280: rows 5, 6, 7; 281: rows
  8, 9, 10 and the printed parts of row 15; 282: rows 11 to 14.
- **A prompt of a megabyte** (row 3) is not asked about at all: the
  server part notes no prompt over 64 KiB, the size past which the
  agent files none either.
- **Prompts are noted by message**, the newest 64, not one per
  session: two prompts that waited behind a turn each get their answer.
- **A session with no pane** has its prompt noted until its first
  model request, like any other, because the pane of a session's first
  prompt is known only then; the plan said nothing is kept. No command
  is started for it.
- **The TUI part says `here` again** every 30 seconds and after the
  terminal joined its server anew, since the server part keeps the
  pairs in memory and a restart loses them.
- **One commit** for both parts, not two: they share their head and
  one test file.
- **The check by hand used a stand-in for `muxway`**, as the check for
  #442 did, not a test hub and agent. What it settles is what OpenCode
  hands the parts and that their output reaches the model; the parts
  against the real `muxway` and a real agent are tests 279 to 282.
  That a prompt sent with the wish gets a shorter answer from OpenCode
  2 was not measured: the stand-in's sentence was one whose effect
  shows in one word.
- **Not run against OpenCode:** an OpenCode server on another machine;
  a permission asked by a subagent's session (tested with synthetic
  events); `session.execution.failed`.
- `docs/ARCHITECTURE.md` names OpenCode without a version and is
  untouched.
- The 1.x plugin says `working` twice for a prompt on 1.19.6 (its
  `message.updated` comes twice). Harmless, and left.

## Test run

Run [#459](https://github.com/notmarkopadjen/muxway/issues/459): **passed**, 400 tests, 0 failed, 0 skipped, at `79f0229`
(`test-runs/20261206-195757-79f0229`), the whole suite on the
development machine. The run before it at that commit failed one
browser spec this work does not touch (124, a toast that did not show
in time), which then passed twice on its own; an earlier one ran on a
loaded machine. The pull request's smoke run passed in CI.
Tests 279 to 282 are in it, with the brief answers' 262 to 264; the
check by hand is in the review above.
