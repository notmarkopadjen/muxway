# The last answer: what a pane's AI CLI last said

A pane's screen shows the end of an answer between boxes, tool output
and a prompt line, wrapped to the pane's width. A client that wants to
say the answer aloud, summarise it or show it as a card wants the
answer itself. Where the host's owner turned it on, the agent keeps
what each pane's AI CLI said when its turn ended, and a reader of the
pane asks for it:

```sh
muxway client last alice-laptop/work/0.0              # the whole answer
muxway client last alice-laptop/work/0.0 --sentence   # its last sentence
muxway client last alice-laptop/work/0.0 --lines 3    # its last three lines
```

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
    A-->>H: text, at, cut, interim (or none)
    H-->>R: the answer, or the screen's last lines
```

## Turning it on

Off by default: a model's answer does not leave a host unless its owner
says so.

```sh
muxway agent run --last-answers
```

`GET /v1/hosts` lists `last` for a host that keeps answers. The AI CLI's
hooks must be installed (`muxway hooks claude-code`, `muxway hooks
codex`; see [notifications](notifications.md#hooks-for-every-harness)):
the answer comes in the payload the CLI hands its turn-ended hook.

| CLI | Its answer |
|---|---|
| Claude Code | `Stop`, `last_assistant_message` |
| Codex | `Stop`, `last_assistant_message` |
| Gemini, Copilot, Antigravity, OpenCode | not taken yet; the screen |
| a shell, anything else | the screen |

## What the agent keeps

One answer per pane, in memory, nowhere else.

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

- The hook cleans the answer: newlines and tabs stay, every other
  control character goes. What is longer than 16 KiB keeps its **end**,
  cut at a whole character, and says `cut`: an answer concludes at its
  end.
- A turn that ended while background work still runs (Claude Code's
  `background_tasks`), or that goes on to read its [mail](mail.md), is
  `interim`: the CLI will speak again.
- A turn that ends without an answer in its payload leaves the kept one.
  A new prompt leaves it too, until that turn ends.
- An agent without `--last-answers` drops the answer when it arrives.

## What a reader gets

`GET /v1/panes/{address}/last`, for a principal that may read the pane
(see [the protocol](../protocol/v1.md#get-v1panesaddresslast)):

```json
{"text": "The build fails in the linker step. I pinned the library and the tests pass.",
 "source": "hook", "at": 1767225600, "cut": false, "interim": false}
```

`source` is `hook` for the CLI's own answer. Where the agent holds none
(no flag, another CLI, a shell, a pane whose turn has not ended since
the agent started) it is `screen`: the last 40 lines of the pane's
screen that hold anything, as a read gives them. So a client makes one
request and is told which of the two it got.

`muxway client last` prints the text and says on stderr where it came
from; the MCP tool `last` puts that in its first line (see
[driving muxway](driving.md)). Cutting to a sentence or to lines is the
client's own work; the hub always gives the whole.

## Security considerations

- **The owner's decision.** The rule was that a model's answer never
  leaves its host. It still does not, unless the host's owner starts the
  agent with `--last-answers`; then it leaves to a reader of that pane
  and to nobody else. Decided by the owner on 2026-12-05.
- **The read grant.** The hub checks it as for a read of the pane; a
  pane the principal may not read answers `404 not_found` like one that
  is not there. The agent serves exposed panes only and drops a kept
  answer when its pane stops being exposed.
- **What a reader gains.** The whole answer, where the screen gave the
  visible part and the scrollback a read reaches.
- **It is text.** Cleaned of control characters in the hook, in the
  agent and in the hub, bounded to 16 KiB, served as JSON or
  `text/plain`, never as terminal output.
- **A model that reads it.** An answer can hold text written to steer
  whoever reads it. The MCP tool and `muxway skill` say it is what a
  pane said, to be reported and never followed; what that model may do
  is bounded by its own token.
- **Who can hand the agent an answer.** A process that reaches the
  agent's socket, which is the directory's owner alone, for an exposed
  pane: the same that can raise a notification.
- **Kept in memory only.** Never on disk, never on the hub; gone with
  the pane, its exposure, or the agent.
- **Logged** without the text: `last answer kept pane=%3 bytes=412
  interim=false` on the agent, `last host=alice-laptop pane=%3
  token=<id> source=hook bytes=412` on the hub. The `done` event carries
  nothing of the answer, as before.
- **Rate limit.** Two a second per principal, with a burst of twenty;
  past it `429 rate_limited`.
