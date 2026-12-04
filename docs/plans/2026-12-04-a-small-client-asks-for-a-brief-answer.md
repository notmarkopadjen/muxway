# Feature: a small client asks for a brief answer

> Issue [#421](https://github.com/notmarkopadjen/muxway/issues/421).
> Builds on [mail](2026-11-01-mail.md), which made Claude Code's
> prompt hook hand the session context.

## 1. Goal

A prompt sent from a small client (glasses, a watch, a feature phone) tells the
AI CLI in the pane that its answer will be read on a small screen, and
the CLI answers briefly where it can.

The owner, 2026-12-04: *"When I work on a small client, they transfer
the context somehow to Claude or the other AI agent so he knows to
respond in small sentences. […] This needs to be an option in settings
for a client, turned on by default but turned off if somebody doesn't
want to use it. Also this should be just a hint."*

Decided by the owner on 2026-12-04:

- The hint **travels beside the prompt**, never in it: nothing extra is
  typed into the pane.
- The agent finds the prompt again **by its text**, not by the clock.
- **Claude Code first.** No other CLI gets the hint in this version.
- **No fallback** that appends a sentence to the prompt.

Out of scope, and why:

- **Codex, Gemini, Copilot, Antigravity, OpenCode.** Whether each one's
  hook takes added context is to be checked against its documentation;
  each follows with an issue of its own.
- **The setting in the web client and on Android.** Neither is a small
  client and nobody asked for it there; the protocol lets them add it
  later with no change here.
- **The clients' settings.** They are made in the clients' own
  repositories: the glasses, MIDP, and the watch, which is part of the
  Android app and sends through the phone.
- **A wording the host's owner edits.** The sentence is fixed in the
  agent; the owner of a host can refuse the hint, not rewrite it.

## 2. Design

**The client** has a setting, *brief answers*, on by default on the
glasses, on MIDP and for the watch (a setting on the phone, which
sends for it). With it on, a text typed into a pane that runs
Claude Code, on a host that lists `brief`, is sent with `"brief": true`.
The setting is not shown for a host that does not list it.

**The hub** checks the flag's shape and forwards it with the input.

**The agent** keeps two things per pane, in memory only:

- a **draft**: the texts that came with `brief` since the pane's last
  Enter, joined in order, at most 64 KiB;
- **pending**: at most 8 SHA-256 hashes of submitted drafts, each kept
  for one hour.

| Input into the pane | What the agent does with them |
|---|---|
| text with `brief`, the pane runs Claude Code, the host takes hints | types it; appends it to the draft |
| text with `brief`, anything else | types it; the flag is ignored |
| text without `brief`, a key that is not Enter, a mouse click | types it; the draft is dropped |
| Enter, with a draft | sends it; the draft, trimmed of white space at both ends, is hashed into pending and dropped |

So a prompt that was edited after it was typed, or typed on top of text
that was already in the box, is never matched: no hint, which is the
safe side. A long prompt sent as several requests is one draft.

**The hook.** Claude Code runs `muxway notify --from claude-code` when a
prompt is submitted, as it does today, and the payload carries the
prompt. The hook hashes the trimmed prompt **in its own process** and
asks the agent over the agent's socket whether that hash is pending for
the pane. On a match the agent drops the entry and answers with the
hint; the hook prints it, after the pane's mail if there is any, and
Claude Code adds it to the context of that prompt. The prompt itself
never leaves the hook's process.

A prompt sent while Claude Code is busy waits in its queue and is
submitted later; its hash is still pending then, which a clock of a few
seconds would have missed.

**The wording**, one constant in the agent:

> The reader of this answer is on a small screen. For this prompt,
> answer in two or three sentences where that is enough; take the room
> a full answer needs when one is asked for.

**The host's say.** The hint is on by default; `muxway agent --no-brief`
refuses it. `GET /v1/hosts` lists `brief` for a host that takes it.

A host whose Claude Code has no muxway hooks takes the flag and gives no
hint; nothing tells the client. The feature page says so.

```mermaid
sequenceDiagram
    participant C as Small client
    participant H as Hub
    participant A as Host agent
    participant P as Claude Code in the pane
    participant K as Its prompt hook
    C->>H: POST /v1/panes/{address}/input {"text": "…", "brief": true}
    H->>A: input {pane, text, brief}
    A->>P: types the text
    A->>A: draft += text
    C->>H: POST …/input {"key": "Enter"}
    H->>A: input {pane, key}
    A->>P: Enter
    A->>A: pending += sha256(draft), draft dropped
    P->>K: UserPromptSubmit {prompt}
    K->>A: brief? {pane, sha256(prompt)}
    A-->>K: the hint, entry dropped
    K-->>P: stdout: the hint
    P->>P: answers, briefly where it can
```

```mermaid
stateDiagram-v2
    [*] --> empty
    empty --> draft: text with brief
    draft --> draft: text with brief
    draft --> empty: other text, another key, a click
    draft --> pending: Enter
    pending --> [*]: the hook asks with the same hash (hint given)
    pending --> [*]: one hour passes, or 8 newer ones
```

Stored: nothing on disk. An agent that restarts forgets drafts and
pending hashes; those prompts get no hint.

## 3. Protocol and API changes

Compatible; no new protocol version.

`POST /v1/panes/{address}/input` takes an optional `brief` with `text`:

```json
{"text": "why did the build fail", "brief": true}
```

- `brief` is a boolean; anything else is `400 bad_json`.
- With `key` or `mouse` it is `400 bad_input` and nothing is typed.
- It needs nothing beyond the write grant the input needs.
- It is a wish: a host that does not list `brief`, a pane that does not
  run Claude Code, or an older agent types the text and gives no hint.
  The answer is the same either way.
- A hub older than this refuses a field it does not know with `400
  bad_json`, so a client sends `brief` only to a host that lists it.

`GET /v1/hosts` lists `"brief": true` for a host whose agent takes the
hint; in text mode the flag `brief` stands after `rename`:

```
alice-laptop<TAB>online<TAB>sessions|mail|later|rename|brief|keys2|start=claude
```

The hook's question on the agent's local socket (not part of the public
protocol): `{"pane": "%3", "brief": "<64 hex digits>"}`, answered with
`{"ok": true, "text": "<the hint>"}` or `{"ok": true}`.

## 4. Security analysis

- **What an attacker gains.** With a write grant on a pane: the power to
  make Claude Code read one fixed sentence about answer length. The
  grant already lets them type any prompt. Without it: nothing.
- **Authorisation.** The write grant on the pane, checked where the
  input is checked. No new grant.
- **Input across a trust boundary.** From the client: one boolean. The
  hint's text is the agent's constant and no client text reaches it, so
  this is no way to add context a client chose. From the hook: a pane id
  (the existing pattern) and a hash that must be 64 lower-case hex
  digits, or `bad_input`.
- **The local socket.** A process of the host's user can ask whether a
  hash is pending and so learn that a given text was sent briefly and,
  by asking, use the entry up. It can already read the pane; the entry
  is worth one sentence. Accepted.
- **Memory.** The draft holds prompt text in the agent's memory until
  Enter or the next other input, 64 KiB a pane at most; a draft that
  would grow past that is dropped. Pending holds hashes only.
- **Logging.** The audit line of the input gains `brief true`; a given
  hint is logged as the pane and the word, like a mail taken. Never the
  text, the draft or the hash.
- **The hook's new power.** It already adds mail to the context; it now
  adds one fixed sentence. Written on the notifications page.
- **Dependencies.** None.

## 5. Privacy check

Fixtures use `alice-laptop`, synthetic prompts and synthetic hook
payloads. No screenshots: nothing here has a screen in this repository.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | `brief` with a read-only token | e2e-security | `403`, nothing typed, nothing pending |
| 2 | `brief` that is a string, a number, an object | e2e-security | `400 bad_json`, nothing typed |
| 3 | `brief` with `key`, with `mouse` | e2e-security | `400 bad_input`, nothing typed |
| 4 | The hook asks with a hash that is not 64 hex digits, with a pane id that is not one | e2e-security | `bad_input`, no hint |
| 5 | The hook asks with the hash of another pane's pending prompt | e2e-security | no hint; the other pane's entry stays |
| 6 | Same hash asked twice | e2e-security | hint once, then none |
| 7 | A client text shaped like the hint, or like hook output, sent with `brief` | e2e-security | typed as text; the hook's output is the constant alone |
| 8 | Agent log and audit log after tests 1 to 15 | e2e-security | `brief true` on the input lines; no prompt text, draft or hash anywhere |
| 9 | 9 brief prompts submitted, none asked for; 70 KiB of brief text without Enter | e2e-security | the oldest hash is gone; the draft is dropped, the text still typed |
| 10 | Text with `brief`, Enter, the hook with that prompt | e2e | the hook prints the hint |
| 11 | The same without `brief` | e2e | the hook prints nothing |
| 12 | Brief text, then `BSpace`, then Enter; brief text, plain text, Enter | e2e | no hint |
| 13 | A brief prompt in two requests, then Enter | e2e | hint for the joined text |
| 14 | A brief prompt and mail waiting for the pane | e2e | the hook prints the mail, then the hint |
| 15 | Agent with `--no-brief`; a pane that runs a shell | e2e | the text is typed, no hint; the host does not list `brief` |
| 16 | `GET /v1/hosts`, JSON and text mode | e2e | `brief` listed, in its place |
| 17 | Draft and pending rules, the expiry with a clock that is moved | unit | as the table in section 2 |
| 18 | The hash of a prompt with white space at both ends, and of a pasted one with newlines | unit | equal to the draft's |

By hand, once, against a real Claude Code in the test environment and
written into the test run: the payload's `prompt` for a typed line, for
a pasted block and for a prompt that waited in the queue equals what was
sent; the answer is short for a small question and long when an
explanation is asked for.

## 7. Documentation

- `docs/protocol/v1.md`: `brief` under the input and under
  `GET /v1/hosts`, with the examples above.
- `docs/features/brief-answers.md`: new, with both diagrams, the
  setting, the limits (Claude Code only, hooks needed, an edited prompt
  gets no hint) and the security notes.
- `docs/features/notifications.md`: the prompt hook also hands the hint.
- `docs/ui-guideline.md`: the setting, its wording, where it is on by
  default (glasses, MIDP, the watch) and that the web and the phone do
  not have it.
- `docs/ARCHITECTURE.md`: one line where the hooks are described.

**Found by the check of step 1** (2026-12-04, Claude Code 2.1.336): a
typed line, a pasted block of three lines and a prompt that waited in
the queue come back as sent, the white space at the end aside. A pasted
block of six lines or more comes back wrapped in a `<pasted_content>`
mark with an id of Claude Code's own, so it is never matched. Decided by
the owner on 2026-12-04: left as it is; a prompt with a long paste gets
no hint, and the feature page says so.

## 8. Implementation steps

1. The check by hand of the payload's `prompt` (section 6). If a pasted
   or queued prompt does not come back as sent, the plan returns to the
   owner before any code.
2. `wire`: `brief` on the input request, `brief` on the host; the hub
   validates and forwards it and lists the flag. Protocol page. Tests
   1 to 3, 16.
3. Agent: draft and pending, `--no-brief`, the audit field. Tests 9, 12,
   13, 15, 17.
4. Agent socket and hook: the question, the hash, the hint printed after
   mail. Tests 4 to 8, 10, 11, 14, 18.
5. Feature page, notifications page, guideline, architecture line.
6. Full e2e run, recorded.
7. One issue each in `muxway-glasses-even`, `muxway-midp` and
   `muxway-android` (the watch) for the setting; one issue here per
   other CLI.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations and what the plan did not say:

- A text with `brief` into a pane that does not run Claude Code, or on
  a host that refuses, counts as any other text: it drops a draft that
  pane had. The plan said only that the flag is ignored there.
- A draft that outgrew its 64 KiB stays lost until the next Enter, so
  the pieces that follow are not filed as a prompt of their own.
- `"brief": false` with a `key` or a `mouse` is `400 bad_input` like
  `true`: the field goes with a text alone.
- The tests are 247 to 252 in `e2e/s38_brief_test.go` and the unit tests
  in `internal/agent/brief_test.go`; the plan's rows 1 to 16 are spread
  over them by subject, not one test a row.
- The web client is untouched, so `web/dist` is as it was.

By hand, 2026-12-04, against Claude Code 2.1.336 in a throwaway tmux
server with a test hub and a test agent, the hooks as `muxway hooks
claude-code` prints them: a question sent without the wish was answered
in 439 words; a question of the same kind with it in 68; a prompt with
it that asked for a full, step by step explanation in 855. The agent
logged `brief hint given` for the two and nothing for the first.

## Test run

Tests 247 to 252 (Go, end to end) and the unit tests passed on their
own in the main environment, with the end-to-end tests around input,
hooks, mail, hosts and text mode. The whole suite passed in the `e2e`
workflow on pull request #428, at commit `0286a71`
([run 47407384118](https://github.com/notmarkopadjen/muxway/actions/runs/47407384118)),
and is recorded as a test run on main after the merge.
