# Notifications

A process in an exposed pane can tell muxway that the pane needs its owner.
AI coding agents that run in tmux tell the hub, through their hooks, when
they ask a question, wait for a permission, have gone idle or have
finished, and which pane to open. For a harness without hooks the agent's
own [watcher](#the-watcher) reads the screen and says the same. A process
can also [ask a question with fixed answers](#questions-with-fixed-answers)
and get the answer back.

On a host paired with [several hubs](hub-and-agent.md#a-host-on-several-hubs)
a notification reaches every one of them, and a question is answered
once: by the first client to pick, through whichever hub.

A notification carries the pane, the kind and a short text and nothing
else, so the hub and the clients do not learn which harness sent it;
`--from <harness>` only tells the command how to read that harness's
payload. Where a small client should reshape the agent's screen, it also
needs a lens of its own: what a lens is and shows is in the
[UI guideline](../ui-guideline.md#12-the-lens), the web client's in
[its page](web-client.md#the-lens).

```mermaid
flowchart LR
    CC[AI coding agent in a pane] -- hook --> N[muxway notify]
    S[a script in a pane] -- ask --> Q[muxway ask]
    N -- notify.sock --> A[Agent]
    Q -- notify.sock --> A
    A -- reads the screen --> W[watcher]
    W --> A
    A -- event --> H[(Hub)]
    H -- GET /v1/events, attention on panes, GET /v1/inbox --> C[Clients]
    C -- POST .../answer --> H
    H --> A
    A -- the answer --> Q
```

## Hooks for every harness

On the host, with the agent paired and running:

```sh
muxway hooks claude-code     # ~/.claude/settings.json
muxway hooks codex           # ~/.codex/hooks.json
muxway hooks gemini          # ~/.gemini/settings.json
muxway hooks copilot         # ~/.copilot/hooks/muxway.json
muxway hooks opencode        # ~/.config/opencode/plugins/muxway.ts (OpenCode 1.x)
muxway hooks opencode2       # ~/.config/opencode/plugins/muxway/index.ts (OpenCode 2), and
muxway hooks opencode2 --part tui   # ~/.config/opencode/plugins/muxway/tui.ts beside it
muxway hooks agy             # ~/.gemini/config/hooks.json (Antigravity CLI)
```

prints the harness's own configuration shape (merge the `hooks` key with
what is there; print and merge again after an upgrade, since the shape
grows: Claude Code's Stop and UserPromptSubmit hooks hand the session
its [mail](mail.md) and run synchronously since then; every harness's
prompt hook also hands its session the host's sentence for a
[brief answer](brief-answers.md) when the prompt was sent with that
wish, for which Codex's prompt hook is no longer `async`, Antigravity's
`PreInvocation` handler names itself with `--from agy` and OpenCode's
plugin has a `chat.message` hook: those three are printed and merged
again, and Codex asks its user to review a hook that changed) with
`muxway notify --from <harness> --dir <agent dir>` as
the command, run with a short timeout, and in the background where the
harness has that and the hook has nothing to hand back, so the harness
never waits long for it. The agent directory is spelled out because hooks run
in the harness's environment, which may resolve the default differently;
pass `--dir` to `hooks` if the agent uses another one.

| Harness | → working | → permission | → question | → done | → cleared |
|---|---|---|---|---|---|
| claude-code | `UserPromptSubmit` | `Notification` `permission_prompt` | `elicitation_dialog`, `agent_needs_input` | `Stop` | |
| codex | `UserPromptSubmit` | `PermissionRequest`, text `Codex wants to use <tool>` | | `Stop` | `SessionEnd` |
| gemini | `BeforeAgent` | `Notification` `ToolPermission`, its message | | `AfterAgent` | `SessionEnd` |
| copilot | `UserPromptSubmit` | `Notification` `permission_prompt`, its message | `elicitation_dialog` | `Stop` | `SessionEnd` |
| opencode (1.x) | `message.updated`, a user message | `permission.asked` | | `session.idle` | |
| opencode2 | `session.execution.started`; `permission.replied`, `form.replied`, `form.cancelled` while the turn runs | `permission.asked`, text `OpenCode asks for a permission` | `form.created` of kind `question`, text `OpenCode asks a question` | `session.execution.succeeded`; `idle` for `session.execution.interrupted` and `.failed` | |
| agy (Antigravity CLI) | `PreInvocation` | none: the [watcher](#the-watcher) sees the prompt | | `Stop` | |

"Cleared" is a `working` notification with no text: the attention goes
when the harness exits. Only a harness's own notice to its user travels
as text (Claude's, Gemini's and Copilot's `message`); a prompt, a tool's
input or a model's answer never does: the event carries nothing of it.
Claude Code's and Codex's `Stop` carry `last_assistant_message`, which
the hook hands to the agent beside the notification; an agent started
with `--last-answers` keeps it for a reader of the pane, any other
drops it (see [the last answer](last-answer.md)). Copilot's hooks are
registered under their PascalCase names so the payload names its event.
OpenCode has no hook command: its plugin calls `muxway notify --kind`
itself from the events it sees (and `muxway notify --from opencode`,
with a prompt on stdin, to ask for a brief answer's sentence, which
sends no notification), in both versions (see [OpenCode 2](#opencode-2)); Antigravity's handlers carry the kind in the
command the same way, as its payload did not always name its event. Claude Code is the harness tested daily;
the other parsers are built from the harnesses' documentation and
tested on payloads shaped as it describes.

### OpenCode 2

OpenCode 2 does not load the plugin printed for 1.x (its log says the
file has no default export) and has an interface of its own, so muxway
prints a second plugin for it. It is **two files in one directory**,
because of where OpenCode 2 runs a plugin:

```mermaid
flowchart LR
    subgraph pane["tmux pane %N"]
        T["OpenCode's terminal UI<br/>the plugin's TUI part (tui.ts)<br/>$TMUX_PANE is this pane"]
    end
    subgraph service["OpenCode's server: one background service for the user"]
        S["the plugin's server part (index.ts)<br/>prompt hook, context hook<br/>idle hook, step hook, the mail's waiter"]
    end
    N["muxway notify"]
    M["muxway mail --hook"]
    A["host agent (local socket)"]
    T -- "the events of the session it shows" --> N
    T -- "here: session, pane, machine; away" --> S
    S -- "the prompt on stdin, --pane as the TUI part said" --> N
    S -- "--pane as the TUI part said" --> M
    M -- "the mail, one line of JSON" --> S
    N --> A
    M --> A
```

- The **server part** runs in OpenCode's server. Started plainly, the
  first terminal starts that server as a background service and every
  later terminal joins it, so its `$TMUX_PANE` is the first terminal's
  and says nothing about the pane a prompt was typed in. It sends no
  notification. It does the [brief answer](brief-answers.md)'s hint,
  and hands the pane's [mail](mail.md#opencode-2) to the session: at
  the end of a turn, with the owner's next prompt, and, with the
  agent's `--mail-wake`, when a mail arrives while the session is idle.
- The **TUI part** runs in each terminal, in the pane. It hears the
  server's events, every session's, and acts on those of the session
  its terminal shows (for a permission and a question also on those of
  a session that one started: a subagent asks in its parent's pane),
  each once. It tells the server part which pane its session is in,
  every 30 seconds, and that it shows none any more when it goes to
  another screen or closes. A terminal outside tmux, or on its home
  screen, says nothing.

The texts are the two constants of the table. `permission.asked`
carries the command or path it asks about, and `form.created` the
model's question and its choices: neither is read. A question's
choices are therefore not offered to a small client as a pick; the
pane shows them.

Limits: a session that works while its terminal shows another one
reports nothing until it is shown; two terminals that show one session
both report it; `opencode run` loads no TUI part and has the
[watcher](#the-watcher) alone, as does a pane with no plugin. OpenCode
Desktop and its web client are not in a pane and report nothing.

**Moving from 1.x.** Both versions read `~/.config/opencode/plugins/`.
OpenCode 2 logs a warning for `muxway.ts` and goes on; OpenCode 1.19
runs `muxway.ts` and does not look into the `muxway/` directory. So
both may lie there while both versions are in use; remove the one of
the version that is gone.

Checked against OpenCode 2.4.5 and 1.19.6 on 2026-12-06, in a
throwaway tmux server with a home of their own and a stand-in for
`muxway` that wrote down how it was started: each of two panes
reported its own session and not the other's; a permission asked and
given, a question asked and answered, an interrupted turn and the end
of a turn arrived as the table says.

The mail was checked against OpenCode 2.6.7 on 2026-12-23, the same
way, with the parts as printed and a real agent and hub: a mail that
waited went beside the next prompt, one that came during a turn was
handed over at its end and the turn went on, one that came to the idle
session started a turn (with `--mail-wake`), one that came after an
interrupted turn waited for the next prompt, and one that came after
the terminal had quit stayed unread. A permission that was pending
when a message was sent stayed on the screen untouched. The two hooks
the mail uses (`experimental.idle`, `experimental.step`) are named
experimental by OpenCode; on a version that has not both (before 2.6)
no mail is handed over and the rest works as before.

### Claude Code's background work

Claude Code ends a turn with `Stop` even while a shell, a subagent, a
workflow or a monitor it started keeps running; it takes the turn up
again when that work finishes, and that next turn ends with its own
`Stop`. Since Claude Code 2.1, `Stop` lists that work in
`background_tasks` (and scheduled wake-ups in `session_crons`). While any
of it runs the pane is reported as **working** with counts only (`1
shell still running`, `2 shells, 1 agent still running`), and Claude
Code's `idle` notice for that pane is dropped until the pane's next
event. A long-lived background task (a dev server, a monitor) keeps the
pane working until a turn ends without it. A task's description, command
or a wake-up's prompt never leaves the host, since they can hold anything
typed into a shell. `Stop` with only wake-ups left is `done` with the
text `next wake scheduled`.

```mermaid
stateDiagram-v2
    [*] --> working: UserPromptSubmit
    working --> background: Stop with background_tasks
    background --> background: idle notice (dropped)
    background --> working_again: task done, Claude resumes (no hook)
    working_again --> done: Stop, nothing left running
    working_again --> background: Stop, more still running
    done --> idle: idle notice
    working --> done: Stop, nothing running
```

Other notification types are ignored. The hook finds its pane through the
`TMUX_PANE` variable tmux gives every pane, so the harness must run inside
tmux and the pane must be exposed; otherwise the agent refuses the
notification and nothing leaves the host. If the agent is not running the
hook says so on stderr and exits 0.

## From any script

```sh
make test; muxway notify --kind done --text "tests: $?"
muxway notify --kind question --text "deploy to staging?"
muxway notify --kind working        # clears a pending notification
```

`--kind` is one of `question`, `permission`, `idle`, `done` or `working`.
`--text` is a short line, cut to 200 characters with control characters
removed. `--pane` overrides `$TMUX_PANE`. An AI agent in a pane learns
these from `muxway skill` (see [driving muxway](driving.md)).

## The watcher

A harness without hooks, or whose hooks are not installed, still shows
up: every two seconds the agent reads the visible screen of each exposed
pane that runs a known harness and tells the hub when its state changes.
Known harnesses, by `pane_current_command`: `claude`, `codex`, `gemini`,
`agy` (Antigravity CLI), `opencode`, `copilot`, `aider`, `goose`, `amp`,
`cursor-agent`; Claude Code by the spark it leads its title with, and
Gemini, Antigravity and Copilot by their names in the title when they
run under `node`.

OpenCode's two lines draw differently, and the watcher reads both: 1.x
leads its input line with a glyph, as the others do; OpenCode 2 draws a
box with none, so its turn has ended when the last row is its footer
(`… ctrl+p commands`) with no `esc interrupt` on it, and its permission
is the heading `Permission required` over the row `Allow once   Always
allow   Reject`. Its question is numbered choices under a line that
ends with a question mark, as elsewhere.

```mermaid
stateDiagram-v2
    [*] --> unseen: first look remembers the screen
    unseen --> working: the screen changed
    working --> working: the screen changed
    working --> waiting: a prompt near the bottom (permission or question)
    waiting --> working: the screen changed, no prompt
    working --> done: 8 s still at the input prompt,<br/>and no way out of a turn on the screen
    done --> working: the screen changed
```

On a hooked pane the hooks hold `working` and `done`, and the watcher
takes back only what has plainly been overtaken:

```mermaid
stateDiagram-v2
    [*] --> hooked: the pane notified over the socket
    hooked --> waiting: a hook says permission, question or idle
    hooked --> finished: a hook says done
    waiting --> working: a hook says working
    finished --> working: a hook says working
    waiting --> working: a turn running on the screen<br/>for 8 s since the notice
    finished --> working: a turn running on the screen<br/>for 8 s since the notice
    working --> finished: a hook says done
```

- A **permission** is the harness's wording ("Do you want to proceed?",
  "Allow execution", "Allow command") with numbered choices or a yes/no
  under it; a **question** is a line ending in `?` with numbered choices;
  the **input prompt** is a `❯`, `›` or `>` row at the bottom, hint lines
  (`? for shortcuts`, `Esc to cancel`) aside. Box frames are read through.
- **A prompt is not an ending.** These CLIs keep their input prompt on
  the screen while a turn of theirs runs, so the prompt alone says
  nothing; what says the turn is still running is the way out of it
  (`esc to interrupt`, `ctrl+c to interrupt`), which they show the
  whole time and take away when they are done. While that is on the
  screen the pane is never called finished, however long it has been
  still: a tool of theirs can take minutes with nothing moving. Cancel
  is not among the words — a picker and a half-written message offer
  that at the prompt.
- The texts are fixed phrases: `asks for a permission`, `asks a question`,
  `finished`. A row of the screen never travels.
- **Hooks win** for done. A pane that has sent a notification over the
  socket since the agent started leaves the ending to its hooks: the
  watcher never says a hooked pane has finished, however quiet its
  screen. A **prompt** on such a pane is still reported while the hooks
  have said nothing about it (not every harness has a hook for a
  permission: Antigravity has none), and the watcher takes it back when
  the screen moves on; a prompt the hooks raised themselves is left
  alone.
- **A turn that runs again takes back what the hooks left behind.** No
  harness has a hook for a turn that starts without its owner — a wake,
  a background task or a subagent that finished, a message from another
  pane, a mode that goes on by itself — so the ending of the turn before
  it would otherwise stand for as long as the new turn ran. When the way
  out of a turn has been on a hooked pane's screen without a break for
  eight seconds, counted from the last thing its hooks said, and the
  screen has moved under it, the pane is **working** again and whatever
  notice was on it goes. Three things are never taken this way: a
  permission or question the owner can see on the screen (a visible
  prompt wins), a question with fixed answers that a process is blocked
  on, and a pane the hooks have said nothing about. A screen that keeps
  the hint but never moves says nothing either: a turn that is really
  running redraws. This is also what clears a permission the hooks
  raised once the owner answers it on the host.
- A harness sitting quietly at its prompt when the agent starts has
  nothing to report; a prompt already on the screen is reported at once.
- `muxway agent run --watch=false` turns it off. On, it costs one
  `capture-pane` of the visible screen every two seconds per harness
  pane, and events only on a change.

## Questions with fixed answers

A process in a pane asks its owner something and gets the answer back,
without the owner typing into the pane:

```sh
muxway ask --text "deploy to staging?" --choice yes --choice no --timeout 10m
```

blocks until a client picks a choice, prints it on stdout and exits 0.
Exit 2 when nobody answered in time (the attention is cleared, the hub
hears a `working` event); 3 when the owner typed into the pane through
muxway or the harness said `working` (answered in the pane), or a second
ask on the same pane replaced it; 1 without an agent, for a hidden or
read-only pane, or bad choices. `--timeout 0` waits a day. Two to eight
distinct choices, each 1 to 40 characters without `|`. An AI agent runs
it from its shell tool and reads the answer as the tool's output.

The pane's attention carries the choices (`"choices": ["yes","no"]`), as
does the event, so every client can offer them; a client answers with
`POST /v1/panes/{address}/answer {"choice": "yes"}`, which needs a write
grant on the pane and the pane's write mark, like input. The agent checks
the choice against the list it gave: a client cannot inject text into the
asking process. The hub answers `409 no_question` when nothing waits and
`400 bad_input` for a choice not offered. On the web the choices are
buttons on the pane's header, in the toast and in the
[inbox](inbox.md).

![a question with its choices in a toast](images/web-choices.png)

```mermaid
sequenceDiagram
    participant P as muxway ask
    participant A as Agent
    participant H as Hub
    participant C as Client
    P->>A: question, choices, over notify.sock (held open)
    A->>H: event question with choices
    H-->>C: event, the listing's attention carries the choices
    C->>H: POST .../answer {"choice":"yes"}
    H->>H: write grant? the choice clean?
    H->>A: answer %3 "yes"
    A->>A: a question pending? "yes" offered? clear the attention
    A-->>H: ok, audited on both sides
    H-->>C: 204
    A-->>P: yes
```

## What clients see

Every pane in a listing carries `attention` while something is pending:

```json
{"address": "alice-laptop/work/1.0", "mode": "write", "command": "node",
 "attention": {"kind": "permission", "at": 1767225600, "text": "Claude needs your permission to use Bash"}}
```

The newest notification wins. Attention clears when a `working`
notification arrives (the hooks send one as soon as you submit a
prompt) and when anybody types text or a key into the pane through
muxway. A mouse click does not clear it: a click focuses the pane,
scrolls it or follows a link, it is not an answer, so a pane that
waits at its prompt keeps waiting through a click. It vanishes
with the pane and with the agent process; it survives a hub restart.
`GET /v1/inbox` lists every pane with attention, oldest first (see
[the inbox](inbox.md)).

### A turn that ended

A notice looked at is not a turn answered. A harness that ended its
turn with a question raises `done` (or `idle`); an arrow, `Esc` or a
scroll key into the pane clears that attention, and the harness still
waits. So beside the attention the agent keeps when a pane's harness
last ended a turn, and the listing carries it as `done_at`:

| | sets it | takes it away |
|---|---|---|
| `attention` | `done`, `idle`, `question`, `permission` | `working`, **text or a key typed into the pane**, an answer picked |
| `done_at` | the same four | `working` only; the pane or the agent's process going |

```mermaid
stateDiagram-v2
  direction LR
  [*] --> quiet
  quiet --> working: prompt submitted, or the screen moves
  working --> waiting: done, idle, question, permission
  waiting --> done: a key into the pane (the notice is seen)
  waiting --> working: an answer is submitted
  done --> working: an answer is submitted
```

`done_at` calls for nothing: no event, no toast, no inbox entry. A
client draws it as a check in the ink on a pane of a named harness that
neither waits nor works (the web client: on the tile's header, its tab,
its row and in the quiet card), and among several tiles sets such a
tile back less than the rest while another one waits. The time is the
agent's own clock; nothing a client sends sets or clears it. A harness
that exits without a hook leaves the mark on its pane, where a client
shows it only while a harness is named there: a new session at its
prompt is the owner's move as well. Text mode carries it as the
listing's `done_at` column, for the keypad phone's list.

Security: the field rides the listing, so a token gets it for the panes
it may read and no other; it holds a time and none of the notice's
text; a share's guest does not get it; the hub drops a time before time
or more than five minutes ahead of its clock.

## Later

Several agents call at once, and some of them can wait: the owner has
looked, decided not now, and wants the pane out of the way without
losing it. **Later** is that decision, made on a pane from any client,
and **minimise** is its name on a tile: the pane leaves the tiles and
the strip for the minimised row above the keys with a sleeping mark
(`☾`, or `zz` where a font has no moon), it stops calling (no toast, no
pulse, no flash), and it counts among the done panes rather than the
pressing ones, in the inbox last, until the owner opens it again or
wakes it on purpose. Where a parked pane is still shown as a tile or a
cell (a reader's, the window view's), its name leans in the header
(italics, where the font has them). In text mode the listing's `kind` column reads `later` and its
last column, `pending`, names what waits underneath, so a keypad phone
draws `zz · !` as the web draws `☾ later · ! permission`.

The mark lives on the pane itself, a tmux pane option the agent sets
and reads back like the pane's alias, so every client sees it, it
survives a restart of the hub and of the agent alike, and it dies with
the pane. A client sets it with
[`POST /v1/panes/{address}/later`](../protocol/v1.md#post-v1panesaddresslater),
under the write grant, like an answer; the listing carries `"later":
true` and when it was parked, with the attention underneath as it is.

```mermaid
stateDiagram-v2
    [*] --> Awake
    Awake --> Later: the owner marks it, from any client
    Later --> Awake: the owner opens the pane, a tab, a row, the inbox
    Later --> Awake: the owner unmarks it
    Later --> Awake: text or a key, an answer or mail from a client
    Later --> Later: a notification arrives, the pane stays parked
    Later --> [*]: pane gone
```

A notification that arrives while the pane is parked does not wake it:
the owner said later, and the listing still carries the kind underneath
for anyone who looks. Typing into it, answering its question or mailing
its process is the owner coming back, so that wakes it, as it clears
attention today; a mouse click is not, and leaves it parked. Opening
the pane is the owner coming back too: the client that opens a parked
pane sends the wake itself. On the web `_` on a tile's header, or `-` or
`d` on the focused tile, minimises it: the pane is parked and its tab
goes to the row above the keys; `d` parks the list's selected row and
the window view's focused cell; the inbox row has *later* and *wake*; a
click on the row's tab, the add menu, the list or the inbox wakes the
pane and opens it, and the row's tab dragged onto a tile or a divider
wakes it and places it there, and dragged onto the strip wakes it as a
tab with no tile; a tab of the strip or a tile's header dragged onto
the row parks its pane; the list's *sleeping*
[status card](web-client.md#status-cards) wakes the panes it opens. A pane parked from anywhere, `muxway client later` or
the MCP tool `later` from a script included (see [driving
muxway](driving.md)), leaves the tiles of every client for their rows.
Going round the panes with `]` and `[` in a single tile never reaches a
parked pane, as the phone's swipe does not: the owner said later. The
native clients follow in their repositories: Android with its row, the
glasses and the phone with *later* and *wake* on the pane's menu.

![a parked pane in the minimised row](images/web-minimised.png)

```mermaid
stateDiagram-v2
    [*] --> Quiet
    Quiet --> Attention: question / permission / idle / done
    Attention --> Attention: another kind, newest wins
    Attention --> Quiet: working
    Attention --> Quiet: text or a key through muxway, or an answer
    Attention --> [*]: pane gone
```

For a feed of what happened, poll `GET /v1/events`:

```sh
curl -H "Authorization: Bearer $TOKEN" -H "Accept: text/plain" \
  "https://hub.example.com/v1/events?after=$CURSOR&wait=30"
```

With `wait` the hub holds the request, up to 30 seconds, until an event
the token may see arrives, so a client can sit in a loop without hammering
the hub. The last line, `next<TAB><seq>`, is the cursor for the next call.
See [the protocol](../protocol/v1.md#get-v1events) for the JSON shape.

## Security considerations

- A notification reveals that a pane needs attention and a short line of
  text. It reaches only tokens with a read grant on that pane, which could
  read the pane anyway. Nothing here can type.
- The agent accepts notifications and questions on a socket in its
  directory, mode 600, from processes of its own user: the user who
  already owns the tmux server. Hidden panes are refused on the host; a
  question on a read-only pane too, since nobody could answer it.
- The hub trusts nothing in an event: the host is the connection's
  authenticated alias, kind and pane id are checked against fixed forms,
  text must be free of control characters and short, choices 2 to 8 of
  1 to 40 clean characters. A host may send 10 events a second with a
  burst of 30; the rest are dropped and logged. The buffer holds the last
  500 events in memory.
- The watcher reads screens the agent can read anyway and sends fixed
  phrases: a screen can make itself look like a prompt, which lights a
  badge and nothing else. Hooks win over it.
- An answer is a write: write grant and write mark are checked on the hub
  and on the agent, the choice is checked against the list the ask gave,
  and both sides audit-log it with the choice's length, not its text.
- Events raised while the agent cannot reach the hub are not delivered,
  but the pane's `attention` shows on the next listing.
- Logs carry kind and pane id, never the text or a choice.
- Parking a pane needs the write grant and the writable mark, checked
  on the hub and again on the agent; a reader sees the mark and cannot
  move it. It is one boolean, typed nowhere; with the write grant one
  could clear the attention outright by typing, so parking adds no
  reach. Five a second per principal. Both sides audit who, which pane
  and the value.
- A hook never passes anything back to its harness and does not block it,
  whatever happens.
