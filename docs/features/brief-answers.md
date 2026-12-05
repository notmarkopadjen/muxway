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
on, a text sent to a pane that runs Claude Code, on a host that lists
`brief`, carries `"brief": true`:

```http
POST /v1/panes/alice-laptop/work/1.0/input
Authorization: Bearer <token>
Content-Type: application/json

{"text": "why did the build fail", "brief": true}
```

Any client may send it; the web client and the phone have no setting
for it.

**On the host.** Nothing to set up beyond the Claude Code hooks
`muxway hooks claude-code` prints (see
[notifications](notifications.md#hooks-for-every-harness)); hooks installed since
[mail](mail.md) already do it. The hint is on by default. An owner who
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

The sentence is the agent's own and is the same on every host.

## How it works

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

The agent finds the prompt again **by its text, not by the clock**. Per
pane it keeps, in memory only:

- a **draft**: the texts that came with the wish since the pane's last
  Enter, joined in order, 64 KiB at most;
- **pending**: the SHA-256 of each submitted draft, without the white
  space at either end, eight at most, each for one hour.

| Input into the pane | What the agent does beside typing it |
|---|---|
| a text with `brief`, the pane runs Claude Code, the host takes the wish | appends it to the draft |
| a text with `brief`, anywhere else | nothing; the draft, if any, is dropped |
| a text without `brief`, a key that is not `Enter`, a click | the draft is dropped |
| `Enter`, with a draft | the draft is hashed into pending and dropped |

When Claude Code submits a prompt it runs `muxway notify --from
claude-code`, as for every prompt. The hook hashes the prompt **in its
own process** and asks the agent, over the agent's socket, whether that
hash is pending for its pane. On a match the agent forgets the entry
and answers with the sentence; the hook prints it, after the pane's
mail if there is any, and Claude Code adds it to the context of that
prompt.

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
submitted when the turn ends; its hash is still pending then.

## Limits

- **Claude Code only.** The other AI CLIs get no hint yet; a text with
  the wish is typed into their panes as any other.
- **The hooks have to be installed.** A host whose Claude Code has no
  muxway hooks lists `brief`, takes the wish and gives no hint; nothing
  tells the client.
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
- **The hook's power.** The prompt hook already hands a session its
  mail; it now also hands it one fixed sentence. It decides nothing:
  it cannot block a prompt, allow a tool or answer a question.
- **The host's say.** `--no-brief` refuses the wish for the whole host.
