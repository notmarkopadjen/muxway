# Driving muxway: from a script, a shell, or an AI agent

Everything a client does is an HTTP request with a token, so `curl` has
always been a client. This gives the same to a shell script and to an AI
agent in a pane without the ceremony: a command-line client, the same as
an MCP server, and the guide an agent reads to use them.

```mermaid
flowchart LR
    S[a script] --> CLI[muxway client]
    AI[an AI agent in a pane] --> CLI
    AI --> MCP[muxway mcp]
    AI -- muxway skill --> G[SKILL.md]
    CLI --> H[(Hub)]
    MCP --> H
    H --> A[Agents]
```

## `muxway client`

```sh
muxway client connect --hub https://hub.example.com --token-file ./tok   # once
muxway client panes                      # every pane the token may read
muxway client inbox                      # what waits for its owner, oldest first
muxway client read alice-laptop/work/0.0 --lines 50
muxway client last alice-laptop/work/0.0        # what its AI CLI said last; --sentence, --lines N
muxway client send alice-laptop/work/0.0 "make test" --enter
muxway client key alice-laptop/work/0.0 C-c
muxway client answer alice-laptop/work/0.0 yes
muxway client later alice-laptop/work/0.0       # park it: minimised in every client, it stops calling; --off wakes it
muxway client mail alice-laptop/work/0.0 "run the tests and tell me"   # for its process, never typed
muxway client mailbox alice-laptop/work/0.0   # what it holds, and whether it was read
muxway client wait alice-laptop/work/0.0 --timeout 20m
muxway client wait                       # any pane
muxway client events --follow
muxway client talk --follow              # what panes said to panes
```

And in a pane, through the agent on the same machine, without a token:

```sh
muxway mail                      # the mail left for this pane, then it counts as read
muxway mail --wait --timeout 1h  # block until one comes
muxway mail reply 7 "done, two warnings"
```

`connect` checks the token against the hub (`GET /v1/me`) and keeps the
hub, an optional `--ca` file and the token in the client directory
(`muxway/client` under the configuration directory, or `MUXWAY_DIR`;
`--dir` picks another), the directory mode 700 and the token file 600.
`MUXWAY_HUB`, `MUXWAY_TOKEN` and `MUXWAY_CA` in the environment override
it, for a one-off or a service. The token is never printed.

Output is the hub's text mode for people (`panes`, `inbox`, `read`,
`events`), one line per thing; `--json` prints the hub's JSON as it is.
`last` prints the answer and says on stderr whether it is the AI CLI's
own or the screen's last lines, so a pipe gets the text alone.
`wait` prints `<address><TAB><kind><TAB><text>[<TAB><choices joined by |>]`
for the first pane that needs its owner, what already waits in the inbox
first, then the event feed, and exits 2 when the time runs out. A
refusal is the hub's code on stderr and exit 1: `read_only` for a write
the token may not make, `not_found` for a pane it may not see,
`bad_input` for a key outside the grammar or a choice not offered.

`send`, `key`, `answer` and `mail` name the pane they come from: by
default the pane the command runs in (`$TMUX_PANE`, on the host the
agent directory here is paired as; `--agent-dir` points elsewhere), or
`--from HOST/%ID` or `$MUXWAY_FROM`; `--from none` sends as nobody. The
owner then sees the write or the mail as a conversation between the two
panes, and `talk` prints that record; see [talk](talk.md) and
[mail](mail.md). Mail an agent, type into a shell.

## `muxway mcp`

The same operations, fourteen tools, as [MCP](https://modelcontextprotocol.io) tools
over stdio, for an AI agent's MCP configuration:

```sh
claude mcp add muxway -- muxway mcp            # Claude Code
# or in a configuration file:
{"mcpServers": {"muxway": {"command": "muxway", "args": ["mcp"]}}}
```

| Tool | Does |
|---|---|
| `list_panes` | the panes the token may read, text mode |
| `inbox` | what waits, oldest first, with a question's choices |
| `read_pane` | the last lines of a pane (`address`, `lines`) |
| `send_text` | type into a pane (`address`, `text`, `enter`) |
| `send_key` | press a named key (`address`, `key`, `count`) |
| `send_file` | hand the pane's host a text as a file in its inbox and get its path; nothing is typed (`address`, `text` up to 256 KiB, `ext`, default `txt`); see [attachments](attachments.md) |
| `answer` | answer a question with one of its choices (`address`, `choice`) |
| `later` | park a pane for later (minimised in every client), or wake it (`address`, `off`); see [notifications](notifications.md#later) |
| `wait` | block until a pane, or any pane, needs its owner (`address`, `timeout_seconds`, at most 3600) |
| `talk` | what panes said to panes lately: who, to whom, the kind and the text |
| `mail` | leave a message for a pane's process, never typed (`address`, `text`) |
| `mailbox` | the mail a pane holds, read and unread (`address`) |
| `last` | what a pane's AI CLI said last, or its screen's last lines where the host keeps no answers (`address`, `part`: `all`, `sentence` or `lines`, `lines`); see [the last answer](last-answer.md) |
| `my_mail` | the unread mail for the pane this server runs in, then marked read; `timeout_seconds` waits for one |

Each tool is listed with a title and with `readOnlyHint` or
`destructiveHint`, so a client can tell the seven that only read
(`list_panes`, `inbox`, `read_pane`, `wait`, `talk`, `mailbox`, `last`)
from those that type, answer, park, mail or land a file.

Newline-delimited JSON-RPC 2.0, protocol `2025-06-18`, `initialize`,
`tools/list`, `tools/call` and `ping`; a refusal by the hub is a tool
result with `isError`, so the agent reads the code and goes on. It reads
the same client directory and environment as `muxway client`, and the
same `--from` and `--agent-dir`: it runs in the pane of the agent that
started it, so its writes come from that pane. No dependency beyond the
standard library.

```mermaid
sequenceDiagram
    participant AI as AI agent (MCP client)
    participant M as muxway mcp
    participant H as Hub
    participant A as Agent on the other host
    AI->>M: tools/call wait {address}
    M->>H: GET /v1/inbox, then GET /v1/events?wait=30 (Bearer token)
    H-->>M: question with choices on that pane
    M-->>AI: "host/work/1.0  question  deploy?  choices: yes | no"
    AI->>M: tools/call answer {address, choice: "yes"}
    M->>H: POST /v1/panes/.../answer
    H->>A: answer, grants checked, audited
    A-->>H: ok
    M-->>AI: "answered"
```

A reviewer agent on a laptop, for example, holds a token with read on a
build host and write on one pane there: it waits on that pane, reads
what the agent there printed, answers its question, and types the next
instruction, every step in the hub's audit log under its own token.

### The same over HTTPS, for an assistant elsewhere

An assistant that does not run on a machine of yours cannot start
`muxway mcp`. A hub started with `--mcp` serves the reading tools at
`https://<hub>/mcp` with OAuth, for a connector in a hosted assistant,
and with `--mcp-write` the writing ones to a token whose person picked
panes to type into: see [the hub as a remote MCP server](remote-mcp.md).

| Door | Tools | Token |
|---|---|---|
| `muxway mcp` (stdio) | all fourteen | a client token the owner minted, with its grants |
| `POST /mcp` on the hub | the seven that read; `wait` 50 s at most | one a person consented to: read patterns only, a year, good there alone |
| `POST /mcp` on a hub with `--mcp-write` | thirteen for a token with a write pattern: all but `my_mail` | one whose person also ticked panes to type into; the same year, the same door |

## `muxway skill`

```sh
mkdir -p .claude/skills/muxway && muxway skill > .claude/skills/muxway/SKILL.md
```

prints the short guide an agent in a pane reads: how to notify its owner,
how to ask a question with fixed answers (`muxway ask`), how to read and
answer its mail, how to reach other panes with `muxway client` or the
MCP tools (mail an agent, type into a shell), and that what it mails or
types there is shown to its owner as talk between the panes. The source is
[`internal/skill/SKILL.md`](../../internal/skill/SKILL.md).

## Security considerations

- The client and the MCP server hold a token the owner minted, with its
  grants; they can do nothing the token cannot. Mint a narrow one for an
  agent: read on what it may watch, write on the one pane it may drive.
- The token file is mode 600 in a mode 700 directory; a token from the
  environment is visible to processes of the same user, as any
  environment is. The token never appears in output, errors or logs.
- Plain `http` is accepted for `127.0.0.1` and `localhost` only; anything
  else must be `https`, with `--ca` for a private certificate.
- The MCP server speaks to one local process over its own stdin and
  stdout; it listens on nothing.
- Every write goes through the hub's audit log like any client's, with
  `X-Muxway-Client: cli`, and names the pane it came from when it runs
  in one; the hub takes that origin only among the panes the token may
  read (see [talk](talk.md)).
