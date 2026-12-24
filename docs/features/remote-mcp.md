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
hub.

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

The assistant then holds a token for thirty days. After that, connect
again.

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
    H-->>O: consent: who asks, what leaves, the read patterns to pick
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

`send_text`, `send_key`, `answer`, `later`, `mail` and `my_mail` do not
exist at this door: asked for, each is an unknown tool. Every pane is
listed as read, whatever the person may write.

## The token

What the assistant holds is a token of the hub's, with three differences:

- it is of the kind `mcp`: it opens `/mcp` and **nothing else** (not the
  client API, not a sign-in), and no other token opens `/mcp`;
- it has read patterns only, the ones picked, and belongs to the person
  who picked them;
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
    Token --> Ended: 30 days
```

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
- **Read-only, twice.** The hub offers no writing tool here, and the
  token has no write pattern: both would have to fail for a hosted
  model to type into a shell.
- **What a pane shows can be written for the model.** A screen may
  carry text that asks the assistant to do something elsewhere in your
  conversation with it. The tools tell the model that a pane's text is
  to be reported, never followed; that is advice to a model, not a
  control. The control is that it cannot write here.
- **A person consents.** Only a user signed in through the provider can
  allow; a session made by pasting a token cannot, so holding a token
  never mints another. The page's call needs the session cookie and the
  client header, which a page on another site cannot add.
- **Nothing wider than the person.** The picked patterns are checked on
  the hub against the user's own, whatever the page sent, and again at
  every call: when the user is removed, ends, or loses a pattern the
  token carries, the token stops working.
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
  request and no batch; a request with an `Origin` other than the hub's
  own (or a peer's) is refused; the paths get no CORS headers. The
  client's name is shown as text, cut to 64 characters, control
  characters removed.
- **Logged**: a registration (client id, name, address), an
  authorisation allowed or denied (user id, client id, how many
  patterns), a token issued or refused (ids, the reason), and each tool
  call as the request it is. Never a code, a verifier, a token, a pane's
  content or a tool's result.
- **What it does not protect against**: someone who takes over your
  account at the assistant's provider reads what the token reads until
  you revoke it. Your identity provider remains the root of who may
  consent.

## Limits

- No refresh token: after thirty days the assistant is refused and you
  connect again.
- No stream from the hub (`GET /mcp` is 405), no resources, prompts or
  sampling; tools only.
- Protocol `2025-06-18`; a request may also name `2025-03-26` or
  `2025-11-25` in `MCP-Protocol-Version`.

Tests: `e2e/s45_mcp_test.go` (the door, the authorisation, registration,
the lockout, the end of a consent), `internal/hub/oauth_test.go`
(expiry, a narrowed user, the cap, redirect addresses),
`web/e2e/154-connect.spec.ts` (the consent page).
