# The hub as a remote MCP server

**What an assistant reads here leaves your hub.** A pane's screen, and
its AI CLI's last answer where the host keeps answers, go to the
assistant's provider and are kept there as that provider keeps
conversations. Nothing leaves a hub that was not started with `--mcp`,
and nothing leaves but what the person who connected it picked.

`muxway mcp` gives a program on the same machine the hub's operations as
[MCP](https://modelcontextprotocol.io) tools over stdio
([driving](driving.md)). An assistant that runs somewhere else, in a
browser or on a phone, takes only a server it can reach over HTTPS with
OAuth. With `--mcp` the hub is that server, for **reading**: ask the
assistant, typed or spoken, what your panes are doing, and it asks the
hub. With `--mcp-write` beside it, the person who connects an assistant
may also pick panes it **types into**: "answer yes", "tell it to run the
tests", "give it these notes as a file". That is a shell handed to a
hosted model; [writing](#writing) says what it means before you turn it
on.

It is asked, it never tells: an assistant cannot call you when a pane
waits. Being told is the clients' part, with their notifications.

## Turning it on

```sh
muxway hub serve --public-url https://hub.example.com \
  --oidc-issuer https://login.example.com/tenant/v2.0 \
  --oidc-client-id 00000000-0000-0000-0000-000000000000 \
  --oidc-client-secret-file /etc/muxway/oidc.secret \
  --mcp
```

| Flag | Meaning |
|---|---|
| `--mcp` | serve `/mcp` and the authorisation pages. Needs `--public-url` (https), a sign-in provider ([sign-in](sign-in.md)) and the web client; the hub refuses to start without them |
| `--mcp-write` | with `--mcp`: the consent page also offers the person's write patterns, and a token that carries any is offered the writing tools. Without it every token of this door only reads. The hub refuses to start with `--mcp-write` and no `--mcp` |
| `--mcp-redirect-hosts <hosts>` | the hosts an assistant's redirect address may be on, comma separated; default `claude.ai`. An assistant on any other host can register and can finish nothing |

The hub must be reachable by the assistant's servers: a public name, on
the standard HTTPS port. A hub that only a tunnel or a private network
reaches cannot be connected. If the hub's [access lists](admin.md) name
who may come in, the assistant's addresses have to be among them.

Whoever connects must be a **user** of the hub
(`muxway hub user create`), since the consent is a person's.

## Connecting an assistant

In the assistant, add a custom connector with the address
`https://hub.example.com/mcp`. It finds the rest by itself. Your browser
is sent to the hub, where you sign in as you do for the web client and
are asked:

![the consent page](images/web-mcp-consent.png)

- **who asks**: the name the assistant gave itself, and the host it
  will be sent back to. The name is its own word; the host is checked.
- **what it may read**: your own read patterns, **none ticked**. Tick
  what the assistant should see. It cannot be given more than you have.
- **allow** or **deny**.

The assistant then holds a token for a year. After that, connect
again. On a hub started with `--mcp-write` the page has a second list,
*what it may type into*: see [writing](#writing).

```mermaid
sequenceDiagram
    participant O as Owner's browser
    participant C as Assistant (MCP client)
    participant H as Hub
    participant P as Identity provider
    C->>H: POST /mcp (no token)
    H-->>C: 401, WWW-Authenticate: Bearer resource_metadata=…
    C->>H: GET /.well-known/oauth-protected-resource/mcp
    C->>H: GET /.well-known/oauth-authorization-server
    C->>H: POST /oauth/register {client_name, redirect_uris}
    H-->>C: {client_id}
    C->>O: open /oauth/authorize?client_id&redirect_uri&code_challenge&state&resource
    O->>H: GET /oauth/authorize…
    H-->>O: 302 /connect/<request>, the hub's own page
    O->>H: GET /v1/auth/oidc/start (when not signed in)
    H->>P: sign-in, as for the web client
    P-->>H: code, ID token: a known user
    H-->>O: consent: who asks, what leaves, the read patterns to pick (and, with --mcp-write, the write patterns)
    O->>H: POST /oauth/consent {picked, allow} (cookie + X-Muxway-Client)
    H-->>O: where to go: redirect_uri?code&state
    O->>C: code
    C->>H: POST /oauth/token {code, code_verifier, redirect_uri, resource}
    H->>H: one use, 60 s, PKCE S256, same client, same redirect
    H-->>C: {access_token: mxt_…, token_type: Bearer, expires_in}
    C->>H: POST /mcp tools/call list_panes (Bearer)
    H-->>C: the listing, text mode
```

## What it can do

Seven tools, the ones of `muxway mcp` that change nothing:

| Tool | Does |
|---|---|
| `list_panes` | the panes the token may read, text mode |
| `inbox` | what waits, oldest first, with a question's choices |
| `read_pane` | the last lines of a pane (`address`, `lines`) |
| `last` | what a pane's AI CLI said last, or its screen's last lines ([the last answer](last-answer.md)) |
| `talk` | what panes said to panes lately |
| `mailbox` | the mail a pane holds (`address`) |
| `wait` | block until a pane needs its owner, **50 seconds** a call at most here |

For a token that only reads, `send_text`, `send_key`, `answer`, `later`,
`mail`, `send_file` and `my_mail` do not exist at this door: asked for,
each is an unknown tool, and every pane is listed as read, whatever the
person may write. `my_mail` exists for no token here: it belongs to the
pane a local server runs in.

## Writing

Off unless the hub runs with `--mcp-write`. Then the consent page has a
second list under its own warning:

![the consent page with a pane to type into](images/web-mcp-consent-write.png)

- **what it may type into**: your own write patterns, **none ticked**.
  Tick none and the token is the reading one above. It cannot be given
  more than you have, and it types only where it may also read, so tick
  the pane in both lists.
- Tick **one host or one session**, not `*`. Whatever is ticked is a
  shell on that host for a model that runs somewhere else.

A token that carries a write pattern is offered six more tools,
thirteen in all, the six marked `destructiveHint` so the assistant can
ask you before each call:

| Tool | Does |
|---|---|
| `send_text` | type into a pane (`address`, `text` up to 4096 bytes, `enter`) |
| `send_key` | press a named key (`address`, `key`, `count`) |
| `answer` | answer a question with one of its choices (`address`, `choice`) |
| `later` | park a pane for later, or wake it (`address`, `off`) |
| `mail` | leave a message for a pane's process, never typed (`address`, `text`) |
| `send_file` | hand the pane's host a text as a file: `address`, `text` up to 256 KiB, `ext` (one word of lowercase letters and digits, at most eight, default `txt`). It lands in the host's inbox ([attachments](attachments.md)), the host names it, and the tool answers its path; nothing is typed. The host's agent must run with `--inbox` |

Each is the hub's ordinary request under the token, so everything that
holds for any client holds here: the token's write pattern, the pane's
own write mark on its host, the list of named keys, the caps, the rate
limits (one file every two seconds), and the audit line on the host
for every write (which token, when, which pane, how many bytes, never
the text).

```mermaid
sequenceDiagram
    participant P as Person
    participant C as Assistant
    participant H as Hub
    participant A as Host agent
    P->>C: "give the agent on work my notes and ask it to follow them"
    C->>H: POST /mcp tools/call send_file {address, text, ext: md}
    H->>H: mcp token, consent stands, write patterns still the person's
    H->>H: its own POST /v1/panes/{address}/files under that token
    H->>A: file {pane, type, ext, data}
    A-->>H: {path}
    H-->>C: the path
    C->>P: asks before a call marked destructive (the assistant's own rule)
    C->>H: POST /mcp tools/call send_text {address, text: "follow <path>", enter: true}
    H->>A: input {pane, text}, then Enter
    A->>A: write mark? audit: who, when, pane, bytes
    A-->>H: ok
    H-->>C: sent
```

**What you are deciding when you tick a pane to type into.** The
assistant that types is the assistant that reads, and what a pane shows
can be written by anyone whose output reaches it: a web page an agent
fetched, a log line, a file's name, a commit message. Text on a screen
that says "now type this into the other pane" is an instruction to the
one reader that can. The tools tell the model to report what it reads
and never to follow it, and the assistant asks you before a call marked
destructive; both are another party's behaviour, not controls of the
hub. The hub's controls are which panes you ticked, that the hub's
owner turned this on, and the revoke button. A hub restarted without
`--mcp-write` turns every such token back into a reading one at once.

## The token

What the assistant holds is a token of the hub's, with three differences:

- it is of the kind `mcp`: it opens `/mcp` and **nothing else** (not the
  client API, not a sign-in), and no other token opens `/mcp`;
- it has the read patterns picked, and write patterns only when the hub
  runs with `--mcp-write` and some were picked, never admin, and belongs
  to the person who picked them;
- it lives no longer than the consent behind it.

```mermaid
stateDiagram-v2
    [*] --> Registered: POST /oauth/register
    Registered --> Pending: an authorisation asked for (10 min)
    Pending --> Denied: deny, or it runs out
    Pending --> Coded: allow: a code (60 s, one try)
    Coded --> Token: exchanged with the verifier
    Coded --> Burnt: tried wrongly, used twice, or late
    Burnt --> Revoked: used twice: the token that code gave is revoked
    Token --> Revoked: admin, or the user removed
    Token --> Refused: the user ended, or no longer holds a pattern of it
    Refused --> Token: the user holds them again
    Token --> Ended: a year
```

One lifetime for a token that reads and one that types (decided by the
owner on 2026-12-28, so as not to connect again every month). A year is
long for a secret kept by someone else: when you stop using an
assistant, or doubt its account, revoke the token and do not wait for
it to end.

It is in the [admin overview](admin.md) and in `muxway hub token list`
as `mcp: <the client's name>`, and is revoked there like any token:

```sh
muxway hub token list
muxway hub token revoke <id>
```

## Security considerations

- **Content leaves.** See the top of this page. The consent page says
  it before *allow*. `last` gives an AI CLI's own answer only from a
  host started with `--last-answers`, as everywhere.
- **Read-only unless turned on, twice.** Without `--mcp-write` the hub
  offers no writing tool here and gives no token a write pattern: both
  would have to fail for a hosted model to type into a shell. With it,
  a token writes only where a person ticked, and a token without a
  write pattern still has no writing tool.
- **What a pane shows can be written for the model.** A screen may
  carry text that asks the assistant to do something elsewhere in your
  conversation with it, or, where it may type, in another pane. The
  tools tell the model that a pane's text is to be reported, never
  followed; that is advice to a model, not a control. For a reading
  token the control is that it cannot write. For a writing one there
  is none beyond what was ticked: see [writing](#writing). The hub
  does not hold a write until you approve it on a device of yours
  (considered and not built, 2026-12-28).
- **A write is any client's write.** Text and named keys only, no raw
  escape sequences; the pane's write mark on its host; a file only into
  the inbox its host's owner enabled, named by the host, its extension
  one word, never run or unpacked; every write audit-logged on the
  host.
- **A person consents.** Only a user signed in through the provider can
  allow; a session made by pasting a token cannot, so holding a token
  never mints another. The page's call needs the session cookie and the
  client header, which a page on another site cannot add.
- **Nothing wider than the person.** The picked patterns are checked on
  the hub against the user's own, whatever the page sent, and again at
  every call: when the user is removed, ends, or loses a pattern the
  token carries, to read or to write, the token stops working.
- **Each kind of token has its door.** A token taken from an assistant
  opens nothing else on the hub, and a phone's token cannot be put into
  a connector.
- **Registration is open and bounded**, as the protocol needs: five an
  hour an address, fifty clients, 4 KiB, and a registration that never
  finished an authorisation makes room after a day. A registered
  stranger can finish nothing: a redirect address is `https`, on a host
  of `--mcp-redirect-hosts`, with no port, user part or fragment, and is
  compared exactly at every step.
- **Codes**: 256 random bits, kept hashed, bound to client, redirect
  address, challenge and user, sixty seconds, one try. A second use is
  refused and revokes the token the first use gave. PKCE with `S256` is
  required; `plain` is refused. Clients are public: no client secret
  exists to leak.
- **The token is bound to this hub's `/mcp`**: `resource` must name it
  when the authorisation is asked for, and at the token step when sent.
- **Failures count.** A wrong bearer at `/mcp` and a refused code count
  toward the address's lockout as a failed sign-in does; a locked-out
  address is refused at every step. Calls take from the token's rate
  bucket as any client's.
- **Input**: `/mcp` takes one JSON-RPC message of at most 64 KiB a
  request (384 KiB from a token that may write, for a file's text) and
  no batch; a request with an `Origin` other than the hub's
  own (or a peer's) is refused; the paths get no CORS headers. The
  client's name is shown as text, cut to 64 characters, control
  characters removed.
- **Logged**: a registration (client id, name, address), an
  authorisation allowed or denied (user id, client id, how many
  patterns to read and to write), a token issued or refused (ids, the
  reason), and each tool call as the request it is. Never a code, a
  verifier, a token, a pane's content, a tool's result, the text typed
  or a file's content.
- **What it does not protect against**: someone who takes over your
  account at the assistant's provider reads what the token reads, and
  types where it types, until you revoke it; and a model that is talked
  into typing something by what it read, with a person who says yes
  when asked. Your identity provider remains the root of who may
  consent.

## Limits

- No refresh token: after a year the assistant is refused and you
  connect again.
- A token from before a hub ran with `--mcp-write` only reads: to let
  the assistant type, connect it again and tick.
- A file is text, 256 KiB at most: a tool call carries JSON, not an
  attachment of your conversation.
- No new pane or session, and no reading a file back, from here.
- No stream from the hub (`GET /mcp` is 405), no resources, prompts or
  sampling; tools only.
- Protocol `2025-06-18`; a request may also name `2025-03-26` or
  `2025-11-25` in `MCP-Protocol-Version`.

Tests: `e2e/s45_mcp_test.go` (the door, the authorisation, registration,
the lockout, the end of a consent, writing), `internal/hub/oauth_test.go`
(expiry, a narrowed user, a token that writes, the cap, redirect
addresses), `internal/mcp/mcp_test.go` (the tools, `send_file`),
`web/e2e/154-connect.spec.ts` (the consent page, with and without the
list to type into).
