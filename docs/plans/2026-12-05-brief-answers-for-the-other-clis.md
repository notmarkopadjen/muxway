# Feature: brief answers for the other AI CLIs

> Issues [#429](https://github.com/notmarkopadjen/muxway/issues/429)
> (Codex), [#430](https://github.com/notmarkopadjen/muxway/issues/430)
> (Gemini), [#431](https://github.com/notmarkopadjen/muxway/issues/431)
> (Copilot), [#432](https://github.com/notmarkopadjen/muxway/issues/432)
> (Antigravity), [#433](https://github.com/notmarkopadjen/muxway/issues/433)
> (OpenCode). One pull request for the five. Builds on
> [a small client asks for a brief answer](2026-12-04-a-small-client-asks-for-a-brief-answer.md).

## 1. Goal

A prompt sent with `"brief": true` gets the host's sentence in a pane
that runs Codex CLI, Gemini CLI, Copilot CLI, Antigravity CLI or
OpenCode, as it does today in a pane that runs Claude Code: through the
CLI's own prompt hook, beside the prompt, never in it.

Decided by the owner on 2026-12-04 and unchanged: the hint travels
beside the prompt; the agent finds the prompt again by its text; **no
fallback** that appends the sentence to the prompt. A CLI whose hook
cannot add context for the one prompt gets nothing, and its issue is
closed saying so.

Out of scope:

- **OpenCode 2.** Its plugin interface is new and does not run the
  plugin `muxway hooks opencode` prints, so notifications from OpenCode
  2 do not work today either. That is an issue of its own, written with
  this work; the hint is made here for the plugin that exists (the 1.x
  line).
- **The clients.** Their settings are their own issues
  (muxway-glasses-even#111, muxway-midp#70, muxway-android#131); each
  gets a comment with the new rule of section 2.
- **A wording per CLI.** The sentence is the one constant.

## 2. Design

What each CLI's documentation and source say (2026-12-05):

| CLI | Hook | Where the prompt is | How context is added | What has to change in the printed hooks |
|---|---|---|---|---|
| Codex 0.166 | `UserPromptSubmit` | `prompt`, the text items joined | plain text on stdout, or `hookSpecificOutput.additionalContext` | the prompt hook loses `"async": true`: a background hook's output comes with a later model request, not with this prompt |
| Gemini 0.73 | `BeforeAgent` | `prompt`, trimmed | JSON only: `hookSpecificOutput.additionalContext`; plain stdout is shown to the user and not to the model | nothing |
| Copilot 1.0.121 | `UserPromptSubmit` | `prompt` | JSON `additionalContext`, by the changelog since 1.0.65; the hooks reference still says the output is dropped | nothing, if it works at all |
| Antigravity 1.5 | `PreInvocation` | `lastUserInput` | JSON `injectSteps: [{"ephemeralMessage": …}]`, dropped after the turn | the handler reads its payload: `notify --from agy --kind working` |
| OpenCode 1.19 | the plugin's `chat.message` | the text parts that are not synthetic | a text part pushed onto the message, `synthetic: true` | the plugin gains the hook and asks `muxway notify --from opencode` |

**The agent** takes the wish for a pane that runs any CLI of this list
that passed its check (section 8, step 1). Nothing else changes in it:
the draft, the pending hashes, the bounds, `--no-brief`, the socket's
question and the audit field are as they are.

**The hook.** `muxway notify --from <cli>` reads the prompt from the
payload in the field the table names, hashes it in its own process,
asks the agent, and on a match prints the sentence in the shape that
CLI takes:

- Codex: the sentence, as plain text (the shape Claude Code gets).
- Gemini: `{"hookSpecificOutput": {"hookEventName": "BeforeAgent", "additionalContext": "<the sentence>"}}`.
- Copilot: `{"additionalContext": "<the sentence>", "hookSpecificOutput": {"hookEventName": "UserPromptSubmit", "additionalContext": "<the sentence>"}}`, if the check finds one of the two is read.
- Antigravity: `{"injectSteps": [{"ephemeralMessage": "<the sentence>"}]}`. `PreInvocation` fires before every model call of a turn; the first one takes the entry, the later ones ask and get nothing.
- OpenCode: the plugin hands the prompt to `muxway notify --from opencode` on stdin as `{"prompt": "…"}`, reads the sentence from its stdout and pushes it as a synthetic text part. The prompt is on stdin, never in the command line.

With no match the hook prints what it prints today (nothing).

**The clients' rule** widens by one word: a text carries the wish when
it goes to a pane that runs **an AI CLI**, on a host that lists `brief`.
The host's flag stays one boolean. An agent older than this, or a CLI
with no hint, types the text and gives no hint, as the protocol already
says.

```mermaid
sequenceDiagram
    participant C as Small client
    participant H as Hub
    participant A as Host agent
    participant P as AI CLI in the pane
    participant K as Its prompt hook (muxway notify --from <cli>)
    C->>H: POST /v1/panes/{address}/input {"text": "…", "brief": true}
    H->>A: input {pane, text, brief}
    A->>P: types the text
    A->>A: draft += text
    C->>H: POST …/input {"key": "Enter"}
    H->>A: input {pane, key}
    A->>P: Enter
    A->>A: pending += sha256(draft), draft dropped
    P->>K: the CLI's prompt event, with the prompt
    K->>A: brief? {pane, sha256(prompt)}
    A-->>K: the hint, entry dropped
    K-->>P: the hint, in this CLI's shape
    P->>P: answers, briefly where it can
```

The state diagram of the feature page is unchanged.

Stored: nothing new.

## 3. Protocol and API changes

None on the wire. `docs/protocol/v1.md` says under `brief` that the
wish is taken in a pane that runs an AI CLI whose hook hands it on, and
names them.

`muxway hooks codex`, `muxway hooks agy` and `muxway hooks opencode`
print something new; an owner who wants the hint there prints and
merges them again. Hooks printed before keep working as they do today
and give no hint.

## 4. Security analysis

- **What an attacker gains.** As before: with the write grant, one
  fixed sentence about length in the model's context; without it,
  nothing. Five more CLIs read the same constant.
- **Authorisation.** Unchanged: the write grant on the pane.
- **Input across a trust boundary.** The hook now reads a prompt from
  four more payload shapes; each is parsed as JSON, one string field is
  taken, and it is hashed and dropped. A payload that does not parse
  gives no hint. The JSON the hook prints is marshalled from the
  constant; no payload text is copied into it.
- **A synchronous hook in Codex.** The prompt hook now holds a Codex
  prompt until it returns. It asks a local socket and has a timeout of
  10 seconds in the printed configuration; a missing agent fails at
  once. The other three Codex hooks stay in the background.
- **The OpenCode plugin** runs a command with the prompt on its stdin.
  The command is the same binary and directory the plugin already
  calls; the prompt is never an argument, so it is in no process list.
- **Antigravity** documents that its hooks print JSON. The hook prints
  `{}` where it has nothing to say, for that CLI alone.
- **Logging.** Unchanged: `brief hint given` with the pane; no prompt,
  hash or sentence in any log.
- **Dependencies.** None.

## 5. Privacy check

Fixtures are synthetic payloads in each CLI's shape with synthetic
prompts. No screenshots.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | For each CLI: a payload that is not JSON, one without the prompt field, one whose prompt field is a number or an object, one of 1 MiB | e2e-security | no hint, no error to the CLI, nothing in the log but the notification |
| 2 | For each CLI: a client text shaped like that CLI's hook output (`{"injectSteps": …}`, `{"hookSpecificOutput": …}`), sent with `brief` | e2e-security | typed as text; the hook's output is marshalled from the constant alone |
| 3 | For each CLI: the hook asks with the hash of another pane's prompt; the same hash twice | e2e-security | no hint; hint once |
| 4 | The OpenCode plugin's command: the prompt is on stdin and in no argument | e2e-security | the process's arguments carry no prompt text |
| 5 | Agent log and audit log after tests 1 to 12 | e2e-security | no prompt, draft, hash or sentence |
| 6 | Codex pane: brief text, Enter, the hook with that payload | e2e | plain text, the sentence |
| 7 | Gemini pane, the same | e2e | the JSON of section 2 |
| 8 | Copilot pane, the same (if it passed its check) | e2e | the JSON of section 2 |
| 9 | Antigravity pane, the same; the hook a second time in that turn | e2e | `injectSteps` once, then `{}` |
| 10 | OpenCode pane: `notify --from opencode` with `{"prompt": …}` | e2e | the sentence |
| 11 | Each of these panes, the text without `brief` | e2e | what the hook prints today |
| 12 | A pane that runs a CLI of the watcher's list with no hint (`aider`); `--no-brief` | e2e | typed, no hint |
| 13 | `muxway hooks codex`, `agy`, `opencode` | unit | the prompt hook synchronous; `--from agy`; the plugin's `chat.message` |
| 14 | The prompt taken from each payload shape; the output shape per CLI | unit | as the table in section 2 |

By hand, per CLI, against the real one in a throwaway tmux server with
a test hub and a test agent, written into the test run: the payload's
prompt for a typed line, for a pasted block and for a prompt sent while
the CLI was busy equals what was sent; the answer is short for a small
question and long when an explanation is asked for.

## 7. Documentation

- `docs/features/brief-answers.md`: the CLIs, the output shape of each,
  and under *Limits* what each one's check found (Gemini: a prompt with
  an `@file` and prompts that waited in its queue get no hint).
- `docs/features/notifications.md`: the Codex prompt hook waits for its
  command; the Antigravity handler and the OpenCode plugin changed;
  owners print and merge them again.
- `docs/ui-guideline.md`: the row says *a pane that runs an AI CLI*.
- `docs/protocol/v1.md`: the sentence under `brief`.
- `docs/ARCHITECTURE.md`: the line that names Claude Code.

## 8. Implementation steps

1. **The check by hand**, for the CLIs installed and signed in on the
   development machine: Codex and Antigravity. Decided by the owner on
   2026-12-05: Gemini, Copilot and OpenCode are built as their
   documentation and source say they work, without a check against the
   real CLI; the owner tests them later and raises issues for what
   differs.
2. The prompt from each payload and the output shape per CLI; `notify
   --from` for the five. Tests 1 to 3, 6 to 11, 14.
3. The agent's list of CLIs. Test 12.
4. The printed hooks: Codex, Antigravity, the OpenCode plugin. Tests 4,
   13.
5. Docs.
6. The touched end-to-end tests locally; the pull request, whose CI
   runs the whole suite; the run recorded.
7. A comment on each client issue with the widened rule; an issue for
   the OpenCode 2 plugin.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations and what the plan did not say:

- The tests are 262 to 264 in `e2e/s39_briefs_test.go` and the unit
  tests in `internal/agent`; the plan's rows are spread over them by
  subject. Row 4 (the prompt in no argument) is checked on the printed
  plugin, which is the only place a command line is made: the plugin
  itself runs inside OpenCode, which no test here starts.
- `notify --from opencode` sends no notification: the plugin says
  *working* on its own, from `message.updated`.
- `notify --from agy` prints `{}` whenever it has no hint, for every
  payload; the `Stop` handler is unchanged and prints nothing.
- `docs/ARCHITECTURE.md` already spoke of *the AI CLI* and is untouched.
- Found by the check: Codex asks its user to review a hook that is new
  or changed before it runs it. The notifications page says so.

By hand, 2026-12-05, in a throwaway tmux server, with a hook that wrote
each payload to a file and printed the sentence in the CLI's shape for
some prompts and not for others:

- **Codex CLI 0.166.0**, a home of its own with the prompt hook
  synchronous. A typed line, a pasted block of eight lines (pasted the
  way the agent pastes) and a prompt sent while a turn ran each reached
  the hook as `prompt` exactly as sent. The transcript shows the
  sentence as a developer message right after its prompt, also for the
  prompt sent during a turn. Answers with it: 39, 15 and 33 words;
  one without it: 34 (Codex answers a small question briefly anyway).
- **Antigravity CLI 1.5.24**, the hook in the workspace's
  `.agents/hooks.json`. The same three cases reached the hook as
  `lastUserInput` exactly as sent; the payload names its event
  (`hookEventName: PreInvocation`). The transcript shows the injected
  step right after each prompt that got it; the answer to a question
  with it was about half as long as the answer to one of the same kind
  without it.

The check ran the capture hook, not `muxway notify`: what it settles is
what each CLI hands its hook and that the output reaches the model.
`muxway notify` printing that output for a prompt sent with the wish is
what tests 262 to 264 run.

## Test run

Tests 262 to 264 (Go, end to end) and the unit tests passed on their
own in the main environment, with the end-to-end tests 247 to 252 and
those around hooks and notifications. The whole suite passed in the
`e2e` workflow on pull request #442, at commit `074c708`
([run 47532661337](https://github.com/notmarkopadjen/muxway/actions/runs/47532661337)),
and is recorded as a test run on main after the merge.
