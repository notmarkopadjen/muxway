# Brief answers

A prompt sent from a small client (glasses, a watch, a feature phone)
tells the AI CLI in the pane that its answer will be read on a small
screen, and the CLI answers in two or three sentences where that is
enough. It is a hint, never a limit: a question that needs a long
answer gets one.

Nothing is added to the prompt. What is typed into the pane is what the
person wrote; the hint travels beside it and reaches the model through
the CLI's own prompt hook, the one muxway installs for the
[notifications](notifications.md).

## Using it

**On the client.** The small clients have a setting, *brief answers*,
on by default (see [the guideline](../ui-guideline.md), §1.6). With it
on, a text sent to a pane that runs an AI CLI, on a host that lists
`brief`, carries `"brief": true`:

```http
POST /v1/panes/alice-laptop/work/1.0/input
Authorization: Bearer <token>
Content-Type: application/json

{"text": "why did the build fail", "brief": true}
```

Any client may send it; the web client and the phone have no setting
for it.

**On the host.** Nothing to set up beyond the hooks `muxway hooks
<harness>` prints for the AI CLI (see
[notifications](notifications.md#hooks-for-every-harness)). Claude
Code's, installed since [mail](mail.md), Gemini CLI's and Copilot CLI's
already do it; those of Codex CLI, Antigravity CLI and OpenCode have to
be **printed and merged again**, because the hint needs something the
earlier ones did not have (the table below says what). The hint is on
by default. An owner who
does not want prompts coloured this way starts the agent with

```
muxway agent run --no-brief
```

and the host no longer lists `brief`; a text that carries the wish is
typed all the same.

**What the model is told**, word for word, with the prompt it belongs to:

> The reader of this answer is on a small screen. For this prompt,
> answer in two or three sentences where that is enough; take the room
> a full answer needs when one is asked for.

The sentence is the agent's own and is the same on every host and for
every AI CLI.

**Which AI CLIs**, and how the sentence reaches each one's model:

| AI CLI | Its hook | The prompt in the payload | What the hook prints | In the printed hooks since this |
|---|---|---|---|---|
| Claude Code | `UserPromptSubmit` | `prompt` | the sentence, as text | nothing new |
| Codex CLI | `UserPromptSubmit` | `prompt` | the sentence, as text | the prompt's hook is no longer `"async"`: Codex waits for it, since what a background hook prints reaches a later request |
| Gemini CLI | `BeforeAgent` | `prompt` | `{"hookSpecificOutput": {"hookEventName": "BeforeAgent", "additionalContext": "…"}}` | nothing new |
| Copilot CLI | `UserPromptSubmit` | `prompt` | `{"additionalContext": "…", "hookSpecificOutput": {"hookEventName": "UserPromptSubmit", "additionalContext": "…"}}` | nothing new |
| Antigravity CLI | `PreInvocation` | `lastUserInput` | `{"injectSteps": [{"ephemeralMessage": "…"}]}`, and `{}` when there is no hint | the handler is `notify --from agy --kind working`, so that it reads its payload |
| OpenCode (1.x) | the plugin's `chat.message` | the text parts the person wrote | the sentence, which the plugin adds to the message as a part marked `synthetic` | the plugin has that hook, and hands the prompt to `notify --from opencode` on stdin as `{"prompt": "…"}` |
| OpenCode 2 | the plugin's `prompt` hook notes the prompt, its `context` hook asks | the prompt's `text` | the sentence, which the plugin adds to the request to the model as a part after the prompt's own; the stored prompt is not touched | a plugin of its own, `muxway hooks opencode2`, in two files (see [notifications](notifications.md#opencode-2)) |

Antigravity's `PreInvocation` fires before every model call of a turn:
the first takes the hint, the later ones ask and get none.

**OpenCode 2** has no hook that adds context to one prompt and is
printed for the user: its `prompt` hook edits the prompt itself, and
what it edits is stored as what the person wrote, so the sentence does
not go there. Its `context` hook runs before every model request of
the agent loop and changes that request alone. So the plugin's server
part notes a prompt when it is admitted, asks `muxway notify --from
opencode --pane <pane>` about it before the turn's first model request,
and adds the sentence to the copy of the prompt that goes out, in that
request and every later one of the turn. The session OpenCode stores
holds the prompt as it was sent.

```mermaid
sequenceDiagram
    participant C as Small client
    participant A as Host agent
    participant T as OpenCode 2 in the pane (the plugin's TUI part)
    participant S as OpenCode's server (the plugin's server part)
    participant K as muxway notify --from opencode
    T->>S: here {session, pane, machine}
    C->>A: input {text, brief} then Enter (through the hub)
    A->>T: types the text, Enter
    A->>A: pending += sha256(text)
    T->>S: the prompt (OpenCode's own request)
    S->>S: prompt hook: notes the message's id and text, edits nothing
    S->>S: context hook: the last message of the user is the noted one
    S->>K: --pane <pane>, {"prompt": text} on stdin
    K->>A: brief? {pane, sha256(prompt)}
    A-->>K: the hint, entry dropped
    K-->>S: the sentence
    S->>S: a part after the prompt's own, in this request and the turn's later ones
```

## How it works

```mermaid
sequenceDiagram
    participant C as Small client
    participant H as Hub
    participant A as Host agent
    participant P as AI CLI in the pane
    participant K as Its prompt hook
    C->>H: POST /v1/panes/{address}/input {"text": "…", "brief": true}
    H->>A: input {pane, text, brief}
    A->>P: types the text
    A->>A: draft += text
    C->>H: POST …/input {"key": "Enter"}
    H->>A: input {pane, key}
    A->>P: Enter
    A->>A: pending += sha256(draft), draft dropped
    P->>K: its prompt event, with the prompt
    K->>A: brief? {pane, sha256(prompt)}
    A-->>K: the hint, entry dropped
    K-->>P: stdout: the hint, in this CLI's shape
    P->>P: answers, briefly where it can
```

The agent finds the prompt again **by its text, not by the clock**. Per
pane it keeps, in memory only:

- a **draft**: the texts that came with the wish since the pane's last
  Enter, joined in order, 64 KiB at most;
- **pending**: the SHA-256 of each submitted draft, without the white
  space at either end, eight at most, each for one hour.

| Input into the pane | What the agent does beside typing it |
|---|---|
| a text with `brief`, the pane runs one of the AI CLIs above, the host takes the wish | appends it to the draft |
| a text with `brief`, anywhere else | nothing; the draft, if any, is dropped |
| a text without `brief`, a key that is not `Enter`, a click | the draft is dropped |
| `Enter`, with a draft | the draft is hashed into pending and dropped |

When the AI CLI submits a prompt it runs `muxway notify --from
<harness>`, as for every prompt. The hook hashes the prompt **in its
own process** and asks the agent, over the agent's socket, whether that
hash is pending for its pane. On a match the agent forgets the entry
and answers with the sentence; the hook prints it in the shape the
table gives (for Claude Code after the pane's mail, if there is any),
and the CLI adds it to the context of that prompt.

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

A prompt sent while Claude Code is busy waits in its queue and is
submitted when the turn ends; its hash is still pending then. Codex CLI
and Antigravity CLI hand their hook such a prompt as it was sent, too.

## Limits

- **The AI CLIs of the table.** A text with the wish into a pane
  that runs any other program is typed as any other.
- **The hooks have to be installed**, and for Codex CLI, Antigravity
  CLI and OpenCode they have to be the ones printed since this. A host
  whose AI CLI has no muxway hooks, or the earlier ones, lists `brief`,
  takes the wish and gives no hint; nothing tells the client.
- **What was checked against the real CLI.** Claude Code, Codex CLI
  0.166 and Antigravity CLI 1.5: a typed line, a pasted block and a
  prompt sent while the CLI was busy reach the hook as sent, and the
  answer is shorter. Gemini CLI, Copilot CLI and OpenCode are built from
  their documentation and source and tested on payloads shaped as those
  describe. Copilot CLI's documentation contradicts its release notes
  on whether a prompt hook's context reaches the model (they say it
  does since 1.0.65); the hook prints both shapes it names.
- **Gemini CLI: a prompt with an `@file`, and prompts that waited.**
  Its hook is handed the prompt with the file's contents in it, and the
  prompts that waited behind a turn joined into one; neither is the
  text that was sent, so neither gets a hint.
- **OpenCode 2 needs its own plugin**, `muxway hooks opencode2`: it
  refuses the one printed for 1.x. Checked against OpenCode 2.4.5 with a
  stand-in for `muxway`: the sentence reaches the model, the stored
  session does not hold it, and a typed line, a pasted block and
  prompts sent while a turn ran reach the plugin as sent (a paste with
  a blank after it, which the hash ignores). **The hint needs OpenCode's
  server on the pane's machine**: with the terminal attached to a
  server elsewhere there is no `muxway` and no agent for it to ask.
  **`opencode run`** in a pane loads no terminal part, so its session
  has no pane and gets no hint. Two panes that show the same session:
  the hint goes to the pane that said last where it is. A first prompt
  whose terminal has not said where it is within half a second gets
  none.
- **An edited prompt gets no hint**: one that was changed in the pane
  after it was sent, or typed on top of text that was already in the
  box. Only a prompt that is submitted as it was sent is matched.
- **A long paste gets no hint.** Claude Code hands its hook a pasted
  block of more than a few lines wrapped in a mark of its own, so the
  prompt is not the text that was sent.
- **A draft past 64 KiB** is typed and not kept.
- **An agent that restarts** forgets drafts and pending prompts.
- The sentence stays in the conversation, as everything said in it
  does; it speaks of *this prompt* so that later ones are not held to it.

## Security considerations

- **The client says one boolean.** The words the model reads are a
  constant of the agent. No text of a client reaches them, so the wish
  is no way to hand a model context of the sender's choosing. A value
  that is not a boolean is `400 bad_json`.
- **The write grant.** The wish goes with a text, and a text needs the
  write grant on the pane; a reader cannot send it. With that grant the
  sender could type any prompt already.
- **The prompt stays where it is.** The hook sends the agent a hash,
  never the prompt. The agent holds the draft in memory until Enter or
  the next other input, bounded per pane, and after that hashes alone.
  Nothing is written to disk.
- **Once, and for its pane.** A hint is given for the pane the prompt
  was sent to and is then forgotten; the same hash asked again, or
  asked for another pane, gets nothing.
- **The agent's socket** is the one notifications and mail use, open to
  the host's user alone. A process of that user that knows a prompt can
  ask for its hash and use the entry up; it could read the pane anyway,
  and what it takes away is one sentence about length.
- **Logs.** The audit line of the input carries `brief=true` beside the
  byte count, on the host and on the hub; the agent logs `brief hint
  given` with the pane. The prompt, the draft, the hash and the sentence
  are in no log.
- **The hook's power.** Claude Code's prompt hook already hands a
  session its mail; every prompt hook now also hands its session one
  fixed sentence. It decides nothing: it cannot block a prompt, allow a
  tool or answer a question. Where the CLI reads JSON, the hook prints
  an object built from the constant alone: no field of the payload, and
  no word of the prompt, is copied into it.
- **A hook the CLI waits for.** Codex CLI waits for its prompt hook
  since this, as Claude Code, Gemini CLI, Copilot CLI and Antigravity
  CLI always did. The hook asks a local socket and is given ten seconds
  by the printed configuration; with no agent it fails at once.
- **OpenCode's plugin** hands the prompt to `muxway notify` on stdin,
  never as an argument, so it is in no process list; the command hashes
  it and sends the agent the hash.
- **OpenCode 2's plugin runs in OpenCode's server**, which serves every
  terminal of its user. It keeps a prompt's text in memory from its
  admission to the turn's first model request and then drops it (the
  newest sixty-four at most, none longer than 64 KiB), starts
  `muxway` as an argument list through no shell, and adds what comes
  back only when it is one line of at most 512 bytes with no control
  character. Which pane a session is in it is told by the plugin's
  terminal part (`here`), and takes it only from a terminal of its own
  machine, for a pane id that reads as one. Any program that can call
  the local OpenCode server can say `here` too: the agent gives the
  sentence only for a prompt that waits on that very pane, so a false
  `here` can spend or miss one sentence and nothing else.
- **The host's say.** `--no-brief` refuses the wish for the whole host.
