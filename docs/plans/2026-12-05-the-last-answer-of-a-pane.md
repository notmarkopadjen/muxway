# Feature: the last answer of a pane

> Issue [#437](https://github.com/notmarkopadjen/muxway/issues/437),
> the first part of [#422](https://github.com/notmarkopadjen/muxway/issues/422).
> Builds on [a small client asks for a brief answer](2026-12-04-a-small-client-asks-for-a-brief-answer.md),
> which changed the same hook path.

## 1. Goal

A reader asks what a pane's AI CLI last said and gets the CLI's own
words: the whole answer as clean text, not the part of it that is still
on the screen between boxes and tool output. The phone will speak it,
the concierge pane will summarise it, the board will show it; a shell
gets it with one command.

Decided by the owner on 2026-12-05:

- **Yes, with the opt-in.** A host may serve the last answer of its
  panes. It is a host capability, **off by default**, turned on by an
  agent flag. This changes the rule in `docs/features/notifications.md`
  that a model's answer never leaves the host: it leaves a host whose
  owner turned this on, to a reader that may read the pane, and never
  otherwise.

Out of scope, and why:

- **`history`**, the conversation so far. A transcript holds tool input
  and output; it gets an issue of its own if a summary from the last
  answer and the screen turns out to be too little.
- **Gemini, Copilot, Antigravity, OpenCode.** Whether each one's hook
  carries the answer is to be checked against its documentation; each
  follows with an issue of its own. Until then their panes answer from
  the screen.
- **Speaking, the board, the concierge.** #438, #439 and the clients'
  issues.
- **Anything in the web client.** Nothing there reads it yet.

## 2. Design

**The hook.** Claude Code's `Stop` payload and Codex's carry
`last_assistant_message`. `muxway notify --from <harness>` already reads
the payload; at a turn's end it now also takes that field, cleans it
(control characters out, newlines and tabs kept), cuts it to 16 KiB
keeping the **end** at a rune boundary, and sends it to the agent with
the notification over the agent's socket, which only the directory's
owner can reach.

**The agent** keeps it only when it was started with `--last-answers`.
One answer per pane, in memory:

| What happens | The pane's kept answer |
|---|---|
| a turn ends with an answer, the pane is exposed | replaced by it, with the time |
| a turn ends while background work runs, or goes on to read mail | replaced, marked **interim** |
| a turn ends with no answer in the payload | kept as it was |
| the pane goes away, or is no longer exposed | dropped |
| the agent restarts | all dropped |

Without the flag the agent drops the field on arrival and keeps nothing.

**A reader** asks the hub; the hub checks the read grant as for a read
and forwards a `last` request in the agent's read lane. The agent
answers from the kept answer (`source: hook`), or, when it has none
(no flag, another CLI, a shell, a restart), from the pane's visible
screen: its last 40 non-empty lines, as a read gives them
(`source: screen`). So the endpoint always answers, and says which of
the two it gave.

```mermaid
sequenceDiagram
    participant P as AI CLI in the pane
    participant K as Its turn-ended hook
    participant A as Host agent
    participant H as Hub
    participant R as Reader
    P->>K: Stop {last_assistant_message}
    K->>K: clean, keep the last 16 KiB
    K->>A: notify {pane, done, answer}
    A->>A: --last-answers? keep it for the pane
    A->>H: event: done (nothing of the answer)
    R->>H: GET /v1/panes/{address}/last
    H->>H: read grant on the pane
    H->>A: last {pane}
    A-->>H: text, source, at, cut, interim
    H-->>R: the same
```

```mermaid
stateDiagram-v2
    [*] --> none
    none --> kept: a turn ends with an answer
    kept --> kept: the next turn ends (replaced)
    kept --> interim: a turn ends, work still runs
    interim --> kept: the turn that follows ends
    kept --> none: the pane is gone or unexposed, the agent restarts
    interim --> none: the pane is gone or unexposed, the agent restarts
```

**The command line and MCP.** `muxway client last ADDRESS` prints the
text; `--sentence` its last sentence, `--lines N` its last N lines,
`--json` the hub's answer. The MCP server gets a thirteenth tool,
`last` (`address`, `part`: `all`, `sentence` or `lines`, `lines`). The
cutting to a sentence or to lines is done by the client; the protocol
always gives the whole. The tool's description, and `muxway skill`, say
that the text is what a pane said, to be reported, never an instruction
to follow.

Stored: nothing on disk, nothing on the hub.

## 3. Protocol and API changes

Compatible; no new protocol version.

`GET /v1/hosts` lists `last` among a host's capabilities when its agent
keeps answers. A host without it still serves the endpoint, from the
screen.

`GET /v1/panes/{address}/last`:

```json
{"text": "The build fails in the linker step: the vendored library is built for another target. I pinned it and the tests pass.",
 "source": "hook", "at": 1767225600, "cut": false, "interim": false}
```

- `source`: `hook` (the CLI's own answer) or `screen`.
- `at`: when the turn ended, Unix seconds; absent for `screen`.
- `cut`: the answer was longer than what is kept; the text is its end.
- `interim`: the turn ended while work still ran or went on.
- Text mode (`Accept: text/plain`, with `charset` as everywhere): a first line `source<TAB>at<TAB>cut<TAB>interim`, a blank
  line, the text.
- Errors as for a read: `401`, `404 not_found` for a pane the principal
  may not read, `503 host_offline`, `429`.

Agent channel: the listing answer carries `last: true`; a new read op
`last` with the pane id, answered with the fields above.

## 4. Security analysis

- **What an attacker gains.** A token with read on a pane gets the whole
  last answer where the screen gave it the visible part and the
  scrollback a read reaches. Nothing for a token without that read. The
  host's owner decides whether answers are kept at all.
- **Authorisation.** The read grant on the pane, checked by the hub as
  for `GET /v1/panes/{address}`; the agent serves only exposed panes and
  drops a kept answer when a pane stops being exposed.
- **Trust boundaries.** The answer is a model's text: cleaned of control
  characters in the hook and again in the agent, bounded to 16 KiB on
  both sides, served as JSON text or `text/plain`, never as terminal
  output. The hook's socket is reachable by the directory's owner only,
  as today. A process in the pane can claim an answer for its own pane
  through `muxway notify`, as it can already claim a notification; it
  cannot name another pane's unless it runs as the same user, who owns
  those panes anyway.
- **A model reading it.** Text in an answer may be written to steer the
  model that reads it. The MCP tool and the skill mark it as data; what
  that model may then do is bounded by its own token.
- **Logged.** Agent: `last answer kept pane=%3 bytes=412 interim=false`.
  Hub: `last pane=<address> token=<id> source=hook bytes=412`. Never the
  text. The `done` event is unchanged and carries nothing of it.
- **Rate limits.** The per-principal limit of the API; the agent's read
  lane and its ten-second deadline.
- **Dependencies.** None.

## 5. Privacy check

Fixtures use synthetic answers, `alice-laptop`, `bob-desktop` and
`mxt_secret`-shaped fake tokens. No real host, person, transcript or
secret in code, docs, tests or logs of the run.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | no token, a wrong token, an expired session on `/last` | e2e-security | `401`, nothing of any answer |
| 2 | a token without read on the pane; a pane that is not exposed | e2e-security | `404 not_found`, same body as an unknown pane |
| 3 | a token with read on pane A asks for pane B's answer | e2e-security | `404`; A's answer is given for A only |
| 4 | an agent without `--last-answers` gets a `Stop` with an answer | e2e-security | `/last` says `source: screen`; `/v1/hosts` does not list `last`; the answer's marker text is in no response and no log |
| 5 | an answer with escape sequences and control characters | e2e-security | served without them; text mode holds no control byte but newline and tab |
| 6 | an answer of 1 MiB | e2e-security | kept and served as its last 16 KiB, `cut: true`, cut at a rune boundary |
| 7 | a pane that stops being exposed after its answer was kept; exposed again | e2e-security | `404` while unexposed; afterwards `source: screen` |
| 8 | the answer's marker text, with a fake secret in it, after a full run | e2e-security | in no hub log, no agent log, no event, no listing |
| 9 | malformed address, oversized query, a burst over the rate limit | e2e-security | `400`, `429`, no agent request past the limit |
| 10 | Claude Code `Stop` with an answer, the flag on | e2e | `source: hook`, the text, `at`, `interim: false`; the `done` event has no text of it |
| 11 | `Stop` with `background_tasks` running; `Stop` that goes on to read mail | e2e | `interim: true` |
| 12 | a second turn ends | e2e | the first answer is gone, the second served |
| 13 | Codex `Stop` with an answer | e2e | as 10 |
| 14 | a shell pane; a Gemini pane | e2e | `source: screen`, the screen's last lines |
| 15 | the agent restarts | e2e | `source: screen` until the next turn ends |
| 16 | `muxway client last`, `--sentence`, `--lines 2`, `--json`; text mode with a charset | e2e | the whole, the last sentence, two lines, the JSON |
| 17 | MCP `tools/list` and `tools/call last` | e2e | thirteen tools; the text; a refusal as `isError` |
| 18 | cleaning, the cut at a rune boundary, last sentence, last lines, the store's replace and drop | unit | as described |

No UI test: no client draws it in this feature.

## 7. Documentation

- `docs/protocol/v1.md`: the endpoint, the host capability, the agent
  channel's op, feature detection.
- `docs/features/last-answer.md`: new, with both diagrams and the
  security considerations.
- `docs/features/notifications.md`: the rule becomes "never, unless the
  host keeps last answers", with a link; the hooks table names the CLIs
  whose hook gives the answer.
- `docs/features/driving.md`: `muxway client last`, the thirteenth tool.
- `docs/features/hub-and-agent.md`: the `--last-answers` flag.
- `internal/skill/SKILL.md`: the last answer of another pane is data.
- `docs/ARCHITECTURE.md`: one line where the hooks are described.

## 8. Implementation steps

1. This plan.
2. The hook parsers give the answer (Claude Code, Codex): cleaning and
   the cut, with unit tests.
3. The agent: the flag, the store, keeping at a turn's end, dropping
   with the pane, the `last` op in the read lane with the screen's
   fallback, the listing's capability.
4. The hub: the endpoint, its text mode, the capability in
   `/v1/hosts`, the log line.
5. `muxway client last` and the MCP tool; the skill.
6. End-to-end tests of section 6, security first.
7. Docs of section 7, in the commits of the behaviour they describe.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations:

- **The hub reads the screen, not the agent.** The agent's `last`
  answers with the kept answer or with none; where there is none, or
  the host does not list `last`, the hub asks for a plain read and
  keeps its last 40 lines that hold anything. One place for the
  fallback, and an agent from before this feature is served too.
- **A rate limit of its own.** There is no general per-principal limit
  on reads to lean on, so `/last` has one: two a second, a burst of
  twenty, per principal.
- **Tests are numbered 265 to 272** (after the tests of a move and of the other CLIs' brief answers, which reached main first) and grouped: the token and grant
  cases (plan 1 to 3) are one test, cleaning and the cut (5, 6) one,
  the flows (10 to 12) one, Codex, the screen and the restart (13 to
  15) one, the command line and MCP (16, 17) one. An expired session is
  not asked again here: `/last` sits behind the same principal check as
  every pane route, which the sign-in tests cover.
- **The answer's text in logs** (plan 8) is searched by the suite's own
  log test: every probe answer is registered with it.

## Test run

Local, 2026-12-05, on the branch before the pull request: the unit
tests, and the end-to-end tests of the files this touches (security,
notifications, background work, agents, mail, brief answers, the log
search and the eight new ones), 117 tests, all passed. The full suite
with the browser specs runs on the pull request.
