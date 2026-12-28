# Feature: the hub serves MCP over HTTPS

> Issue [#519](https://github.com/notmarkopadjen/muxway/issues/519).
> Builds on [agent orchestration](2026-10-31-agent-orchestration.md),
> which gave `muxway mcp` over stdio, and on the hub's sign-in
> (`docs/features/sign-in.md`).
> It adds to [#422](https://github.com/notmarkopadjen/muxway/issues/422)
> and replaces nothing there.

## 1. Goal

The owner asks an assistant that runs somewhere else, Claude in a
browser or on a phone, typed or spoken, what their panes are doing, and
it answers from the hub: which panes there are, what waits, what a
pane's screen says, what its AI CLI said last.

`muxway mcp` serves these tools today to a program on the same machine
over stdio. A hosted assistant takes only a **remote** MCP server: one
URL over HTTPS, with OAuth. The hub becomes that server.

Decided by the owner on 2026-12-24:

- **Build it.** "I actually need the MCP working on the web."
- **Sign-in is the hub's own**, through the identity provider it is
  already configured with: "I do have an OAuth here on my business
  account."

Decided by the owner on the same day, on this plan as presented
("yes, approved"); section 4 says what each means, as AGENTS.md
section 2 asks:

- **D1. Pane content leaves for a third party.** What a tool returns
  goes to the assistant's provider. Until now it reached the owner's own
  clients only.
- **D2. Read-only.** A token that comes through this door never writes.
  *Reopened on 2026-12-28: with `--mcp-write`, see
  [an assistant writes through the hub's MCP door](2026-12-28-an-assistant-writes-through-mcp.md).*
- **D3. Thirty days, no refresh token.** The token ends by itself and
  the owner connects again. *A year since 2026-12-28, by the same plan.*
- **D4. Users only.** The consent page takes a sign-in through the
  provider, not a pasted token.

Out of scope, and why:

- **Writing**: `send_text`, `send_key`, `answer`, `later`, `mail`. A
  hosted model that reads one pane and types into another is a
  different risk and a decision of its own; an issue follows if the
  owner wants it.
- **`my_mail`.** It belongs to the pane a local server runs in.
- **Being told.** An assistant that is asked cannot call its owner; the
  ear and the concierge of #422 stay the way to be told and to act.
- **A hub that is not reachable from the internet.** The assistant's
  servers make the calls; a hub behind a tunnel cannot be connected.
- **Server-sent streams, resources, prompts, sampling.** Tools only, as
  over stdio.
- **Anything in a client.** The admin overview shows the new tokens
  because they are tokens; no client changes.

## 2. Design

Off by default. `muxway hub serve --mcp` turns it on and needs
`--public-url` and an identity provider (`--oidc-issuer`); without the
flag every path below answers 404 and the hub is as it was.

**Three parts**, all in the hub's binary, no new dependency:

| Part | What it is | Where |
|---|---|---|
| the endpoint | `POST /mcp`: JSON-RPC 2.0, one request, one JSON answer | `internal/hub/mcp.go`, the tools from `internal/mcp` |
| the authorisation server | discovery, registration, authorise, token: the least OAuth 2.1 that MCP's 2025-06-18 authorisation asks of a server | `internal/hub/oauth.go` |
| the consent page | signed in through the provider, the owner picks what the assistant may read | a page of the embedded web client |

**The endpoint runs the tools with the caller's token and nothing
else.** `internal/mcp` gets a seam: its `Server` takes an interface with
the calls it makes today on `*client.Client` and a list of the tools it
offers. Over stdio nothing changes. In the hub the interface is a
client whose requests go to the hub's **own handler in process**, with
the bearer token of the call, so every grant check, rate limit and
audit line is the one a client on the network gets, and there is no
second copy of any rule. The hub offers seven tools: `list_panes`,
`inbox`, `read_pane`, `last`, `talk`, `mailbox`, `wait`; any other name
is `unknown tool`. `wait` is cut to 50 seconds here, so a call never
outlives a proxy's patience; its description says so.

**The authorisation server gives out ordinary tokens.** What the
assistant ends up holding is a hub token (`mxt_…`) as `muxway hub token
create` mints: minted for the user who consented, with the read
patterns they picked, no write, no admin, a name `mcp: <client name>`,
thirty days. It is in the admin overview with the rest and is revoked
there. Marked `mcp` in its record, it is accepted **only** at `/mcp`,
and `/mcp` accepts no other kind: a token taken from the assistant
opens no other door, and a token of the owner's phone cannot be put
into a connector by hand (the audience rule of the specification).

**The consent step is the sign-in the hub has.** The assistant sends
the owner's browser to the hub's `/oauth/authorize`. The hub seals the
request, sends the browser through the provider as for any sign-in,
and then shows the consent page: who is asking (the client's name and
its redirect host, as registered), what it will be able to read, a
warning that what it reads leaves the hub, and the user's own read
patterns as boxes, **none ticked**. The picked patterns must each be
one of the user's own; nothing wider can be asked for. *Allow* issues a
code; *deny* returns `access_denied`.

The session cookie is `SameSite=Strict`, so it does not ride on the
navigation that arrives from the assistant's site. `/oauth/authorize`
therefore answers with a page of the hub's that carries the sealed
request and continues by itself on the hub's own origin; from there the
cookie, or the provider when there is none, does the rest.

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
    H-->>O: the hub's page, the request sealed
    O->>H: GET /v1/auth/oidc/start (when not signed in)
    H->>P: sign-in, as today
    P-->>H: code, ID token: a known user
    H-->>O: consent: who asks, what leaves, the read patterns to pick
    O->>H: POST /oauth/consent {picked, allow} (cookie + X-Muxway-Client)
    H-->>O: redirect to redirect_uri?code&state
    O->>C: code
    C->>H: POST /oauth/token {code, code_verifier, redirect_uri, resource}
    H->>H: one use, 60 s, PKCE S256, same client, same redirect
    H-->>C: {access_token: mxt_…, token_type: Bearer, expires_in}
    C->>H: POST /mcp tools/call list_panes (Bearer)
    H-->>C: the listing, text mode
```

```mermaid
stateDiagram-v2
    [*] --> Registered: POST /oauth/register
    Registered --> Pending: authorise request sealed (10 min)
    Pending --> Denied: deny, or the seal runs out
    Pending --> Coded: allow: a code (60 s, one use)
    Coded --> Token: exchanged with the verifier
    Coded --> Burnt: used twice, or late
    Burnt --> Revoked: the token that code gave is revoked
    Token --> Revoked: admin, the user removed, or the user's patterns narrowed
    Token --> Ended: 30 days
```

**What is stored.** Registered clients in the hub's state file: id,
name (cleaned, 64 characters), redirect URIs, created, last used; 50 at
most, and one that never finished an authorisation is dropped after a
day. Codes and sealed requests in memory only. A token's `mcp` mark and
its client id in the token's record. No client secret exists: clients
are public and PKCE is required.

**Redirect URIs** are `https` only, compared exactly, and their host
must be on `--mcp-redirect-hosts`, a list the hub's owner sets (default
`claude.ai,claude.com`). Registration is open to anyone, as the
protocol needs; the list is what keeps a registered stranger from being
able to finish anything.

## 3. Protocol and API changes

Compatible: new paths, nothing existing changes. `docs/protocol/v1.md`
gets a section. All of it only with `--mcp`.

| Path | Does |
|---|---|
| `POST /mcp` | JSON-RPC 2.0: `initialize`, `notifications/initialized`, `ping`, `tools/list`, `tools/call`. Answer `application/json`. `GET` and `DELETE` are 405: no stream, no session id |
| `GET /.well-known/oauth-protected-resource/mcp` (and without `/mcp`) | RFC 9728: the resource `<public url>/mcp` and its authorisation server |
| `GET /.well-known/oauth-authorization-server` | RFC 8414: the endpoints, `code` only, `S256` only, `none` as client authentication |
| `POST /oauth/register` | RFC 7591: `client_name`, `redirect_uris`; answers a `client_id` |
| `GET /oauth/authorize` | starts the consent; `response_type=code`, `code_challenge_method=S256`, `resource` must be `<public url>/mcp` |
| `GET /oauth/pending`, `POST /oauth/consent` | the consent page's own calls: session cookie and `X-Muxway-Client`, as every browser call |
| `POST /oauth/token` | `grant_type=authorization_code` with `code_verifier`; no other grant |

```http
POST /mcp HTTP/1.1
Host: hub.example.com
Authorization: Bearer <token>
Content-Type: application/json
MCP-Protocol-Version: 2025-06-18

{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"inbox","arguments":{}}}
```

```json
{"jsonrpc":"2.0","id":7,"result":{"content":[{"type":"text","text":"alice-laptop/work/1.0  question  deploy?  choices: yes | no"}]}}
```

```http
HTTP/1.1 401 Unauthorized
WWW-Authenticate: Bearer resource_metadata="https://hub.example.com/.well-known/oauth-protected-resource/mcp"
```

A refusal by the hub inside a tool (`forbidden`, `not_found`,
`rate_limited`) is a tool result with `isError`, as over stdio. A
missing, unknown, ended, revoked or wrong-kind token is the 401 above
with no body that tells them apart. The client type in logs and the
admin overview is `mcp`.

## 4. Security analysis

**What an attacker gains.** With a token from this door: reading the
panes its patterns name, for up to thirty days, and nothing else on the
hub. Without one: three new unauthenticated paths to throw requests at.
Neither reaches a shell.

**The decisions the owner made (2026-12-24):**

- **D1. Content leaves.** Screens and, where a host runs
  `--last-answers`, answers, go to the assistant's provider and are
  kept as that provider keeps conversations. The consent page says it
  in one plain sentence before *Allow*; the feature page says it first.
  Nothing leaves a hub started without `--mcp`.
- **D2. Read-only.** The hub offers no writing tool here and the token
  has no write pattern, so both would have to fail for a hosted model
  to type. What it reads can still carry instructions written for it
  (a pane's text asking it to do something elsewhere in the owner's
  conversation); the tools' descriptions say that what a pane shows is
  to be reported, never followed, as `last` does today. That is advice
  to a model, not a control; the control is that it cannot write here.
- **D3. Thirty days, no refresh token.** One secret, one lifetime, one
  place to revoke. The price is connecting again once a month. A
  rotating refresh token is more to get wrong and can be added without
  changing anything else.
- **D4. Users only.** The consent is given by a person the provider
  vouched for. A pasted token on the consent page would let whoever
  holds any token mint another; not offered.

**Authentication and authorisation.**

- `/mcp`: a bearer token marked `mcp`, looked up as every token is
  (hashed, constant time); then each tool call is the hub's ordinary
  request under that token, with its read patterns. No cookie is
  honoured at `/mcp`.
- A token is bound to the resource: `resource` at authorise and at the
  token step must be this hub's `/mcp`, and the mark keeps the token
  from working anywhere else, and any other token from working here.
- Consent: the session of a known user; the picked patterns are checked
  against that user's own on the server, whatever the page sent.
- Codes: 256 random bits, stored hashed, bound to client, redirect URI,
  challenge and user, sixty seconds, one use. A second use is refused
  and the token the first use gave is revoked.
- `state` is returned untouched; PKCE `S256` is required, `plain`
  refused.
- **The token lives no longer than the consent behind it.** Today a
  token minted for a user outlives that user's removal and keeps its
  patterns when the user's are narrowed. An `mcp` token does not: at
  every call the hub checks that its user still exists, has not ended,
  and still holds each of the token's patterns; if not, the call is the
  401 above. Removing a user also revokes their `mcp` tokens. Other
  tokens are left as they are; whether they should follow is not this
  plan's question.

**Input across the trust boundary.**

- Every body is capped (register 4 KiB, token 4 KiB, `/mcp` 64 KiB),
  JSON with unknown fields refused where the hub parses its own shapes,
  one JSON-RPC message per request (a batch is refused).
- `client_name` is shown on the consent page: control characters out,
  64 characters, rendered as text, and the page shows the redirect
  **host** beside it, since a name is whatever the caller typed.
- Redirect URIs: `https`, no fragment, no user part, host on the list,
  exact match at authorise and token.
- `Origin` on `/mcp`, when a browser sends one, must be the hub's own or
  an allowed peer; the paths get no permissive CORS. The well-known
  documents are public and static.
- Tool arguments are what `internal/mcp` validates today.

**Rate limits and lockouts.** Registration: five an hour per address
and the cap of fifty. Authorise and token: per address, and a failed
token exchange counts toward the address's lockout as a failed sign-in
does. `/mcp`: the token's bucket as for any client; a bad bearer counts
toward the lockout. The access lists (`PUT /v1/admin/access`) apply to
all of it.

**What is logged.** Registration (client id, name, address);
authorisation allowed or denied (user id, client id, how many patterns);
token issued (token id, client id); each tool call as the request it
is, as today. Never: a code, a verifier, a challenge, a token, a
sealed request, a pane's content, a tool's result.

**Dependencies.** None. The specification's documents are JSON the hub
writes itself; hashing and sealing use what sign-in uses.

**What this does not protect against.** A compromised account at the
assistant's provider reads what the token reads until it is revoked.
The owner's identity provider remains the root of who may consent.

## 5. Privacy check

Docs and fixtures use `hub.example.com`, `alice`, `alice-laptop`,
`<token>`, and a stub client named `example-assistant` with the redirect
`https://client.example.com/callback`. The identity provider in tests
is the suite's own stub. The names of the assistant's real redirect
hosts appear only as the default of a flag, which are public facts of a
public product. No screenshot is taken against a real hub.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | `/mcp` with no token, a wrong one, an ended one, a revoked one | e2e-security | 401 with the metadata header, one indistinguishable body |
| 2 | an ordinary client token at `/mcp`; an `mcp` token at `/v1/panes` | e2e-security | 401 both ways |
| 3 | `tools/call send_text`, `send_key`, `answer`, `later`, `mail`, `my_mail` | e2e-security | `unknown tool`; the pane's screen and the host's audit log unchanged |
| 4 | `read_pane` on a pane outside the picked patterns | e2e-security | tool result `isError`, `forbidden` or `not_found` as for any client |
| 5 | consent posts a pattern the user does not have, or a write pattern | e2e-security | refused, no code |
| 6 | a code used twice; used after 60 s; with a wrong verifier; by another client; with another redirect URI | e2e-security | refused each time; after the replay the first token is revoked |
| 7 | `code_challenge_method=plain`, no challenge, `resource` of another host, `response_type=token` | e2e-security | refused before any page is shown |
| 8 | register with `http`, a host off the list, a fragment, a user part, 51 clients, six in an hour, a 5 KiB body | e2e-security | refused; nothing stored |
| 9 | consent without a session, with a session but no `X-Muxway-Client`, from a cross-site form | e2e-security | refused |
| 10 | `client_name` with markup and control characters | UI | shown as text, cut to 64; screenshot `mcp-consent-hostile-name` |
| 11 | bad bearers, and bad codes, from one address up to the sign-in's failure limit | e2e-security | locked out, as a failed sign-in |
| 12 | a 65 KiB body, a JSON-RPC batch, broken JSON, an unknown method at `/mcp` | e2e-security | 413 or a JSON-RPC error; the hub goes on |
| 13 | every response and every log line of the run searched for the tokens, codes and verifiers used | e2e-security | none found |
| 14 | the hub without `--mcp` | e2e | every path of section 3 is 404; `--mcp` without a provider or public URL refuses to start |
| 15 | the whole flow with a scripted client and the stub provider, then `initialize`, `tools/list`, `list_panes`, `inbox`, `read_pane`, `last`, `talk`, `mailbox`, `wait` | e2e | seven tools listed; each answers as `muxway mcp` does for the same token |
| 16 | `wait` with nothing waiting | e2e | answers within 50 s with nothing |
| 17 | the token in the admin overview, revoked there | e2e | named `mcp: example-assistant`, client type `mcp`; the next call is 401 |
| 18 | the user removed; the user's patterns narrowed below the token's | e2e-security | 401 at the next call both times; removal also takes the token out of the admin overview |
| 19 | the consent page: signed out to signed in to consent, allow and deny | UI | screenshots `mcp-consent`, `mcp-consent-denied`; none ticked at first; *Allow* disabled until one is |
| 20 | `internal/mcp` over stdio after the seam | unit | its existing tests pass unchanged; thirteen tools |
| 21 | codes, seals, the redirect check, the metadata documents | unit | table tests |

Tests 14, 15 and 19 join `web/e2e/smoke.list` where they are browser
specs.

## 7. Documentation

- `docs/features/remote-mcp.md`, new: what it is, that content leaves
  the hub (first), turning it on, connecting an assistant, the consent
  page, revoking, the two diagrams above, security considerations.
- `docs/features/driving.md`: a short section pointing there, and the
  table of which tools each door offers.
- `docs/protocol/v1.md`: section 3 of this plan, with the examples.
- `docs/features/hub-and-agent.md`: `--mcp`, `--mcp-redirect-hosts`.
- `docs/features/sign-in.md`: the authorise detour and why the cookie
  needs the hub's own page first.
- `docs/features/admin.md`: `mcp` tokens in *tokens & users*.
- `docs/ARCHITECTURE.md`: the endpoint in the component diagram.

## 8. Implementation steps

1. **Check the assistant's side against its documentation** before any
   code: the protocol version its connector speaks, that it registers
   dynamically and sends `resource`, its redirect URIs, whether it
   needs a `GET` stream to exist. What differs from this plan comes
   back to the owner as a change to the plan, not as a quiet fix.
2. `internal/mcp`: the client interface and the tool list as
   parameters; stdio unchanged (test 20).
3. The token's `mcp` mark and client id; accepted only at `/mcp`
   (test 2). `--mcp` and its start-up checks (test 14).
4. `POST /mcp` with the in-process client and the seven tools
   (tests 1, 3, 4, 12, 15 with a token minted by a test helper).
5. The metadata documents and registration (tests 8, 21).
6. Authorise, the sealed request, the code, the token step
   (tests 6, 7, 11).
7. The consent page in the web client; `make web` (tests 5, 9, 10, 19).
8. Admin overview, removal of a user (tests 17, 18); the log search
   (test 13).
9. Docs of section 7, in the commits of the behaviour they describe;
   the last commit is the feature page.
10. Local review against this plan and AGENTS.md sections 1 and 2; the
    suite; then, with the owner, the first connection from a real
    assistant against a hub of theirs, which no test here can stand in
    for.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

### Step 1: the assistant's side, as its documentation has it (2026-12-24)

Read: the connector documentation at `claude.com/docs/connectors`
(building, authentication, troubleshooting), the support article on
custom connectors, and MCP's authorisation and transport pages of
`2025-06-18` and `2025-11-25`.

| Asked | Found | For this plan |
|---|---|---|
| transport | Streamable HTTP; a JSON answer to a POST and `405` to a GET are both allowed | as planned |
| registration | dynamic registration is supported and is what it uses when the server's metadata does not advertise client-id metadata documents | as planned |
| redirect address | `https://claude.ai/api/mcp/auth_callback` for the hosted apps; none on another host is documented | **changed**: the default of `--mcp-redirect-hosts` is `claude.ai` alone, not `claude.ai,claude.com` |
| `resource` | sent on the authorisation and the token request; the metadata's `resource` must equal the address the user typed | as planned: `<public url>/mcp`, exactly |
| discovery | the `resource_metadata` pointer of the 401 first, then the two well-known paths | as planned |
| tool hints | a `title`, and `readOnlyHint` or `destructiveHint`, asked of listed connectors and usable by the assistant to decide when to ask | **added**: every tool is listed with them, over stdio too |
| refresh | it refreshes when the server gives a refresh token; what it does with an ended token and none is not documented | D3 stands; expected: a 401, and the owner connects again. To be seen at the first real connection |
| limits | a tool call may take 240 s; a result about 150 000 characters; discovery and the token step 10 s | `wait` at 50 s and `read_pane` at 2000 lines are inside them |
| reachability | the public internet, port 443, IPv4, from the provider's published ranges | in the feature page |
| protocol version | not documented as a list | **added**: `MCP-Protocol-Version` may also be `2025-11-25`; the hub answers `initialize` with `2025-06-18` |

### Deviations

- **The seam in `internal/mcp` is a transport, not an interface.** The
  plan gave the server an interface over the client's calls. The client
  already had one place where a request leaves; `client.Through` hands
  it a transport, and in the hub that transport is the hub's own
  handler. Same effect (every tool is the hub's ordinary request under
  the caller's token), a quarter of the change, and no second
  implementation of the client to keep in step.
- **A request is kept in memory under a random id, not sealed into the
  page.** Section 2 said both; the id in `/connect/<id>` is what was
  built. It is no credential: answering it takes the person's session.
- **`/oauth/authorize` answers with a redirect to the hub's own page**,
  not with a page that continues by itself. The effect is the one
  planned: the first request that needs the cookie is made by the hub's
  page.
- **A code is good for one try, not only one use.** A code presented
  with a wrong verifier, client or redirect address is spent.
- **A token whose user lost a pattern is refused, not revoked**: it
  works again if the user gets the pattern back. Removal of the user
  revokes, as planned.
- **Screenshots**: `mcp-consent`, `mcp-consent-picked`,
  `mcp-consent-hostile-name` and `mcp-consent-answered` (the page of a
  request already answered); there is no `mcp-consent-denied`, since a
  denial leaves the hub's page at once.
- **Tests moved**: a code running out, an ended token, a narrowed user
  and the fifty-first client are unit tests (`internal/hub/oauth_test.go`):
  the end-to-end suite cannot wait a minute or thirty days. Test 18's
  narrowing is there; its removal is end to end.
- **`--mcp` also needs the web client** (`--no-web` refuses), since the
  consent page is the web client's.

### Not done

- **Step 10's last part: the first connection from a real assistant**
  against a hub of the owner's. Nothing here stands in for it; the
  table above is from documentation, not from a connection.

## Test run

Locally, the smoke suite at `fc610d7` (2026-12-24): 460 tests, 459
passed. The one that failed, browser spec 151 (a tile dropped on the
parked row), is not touched by this change and passed when run alone
afterwards. The recorded run is the one on `main` after the merge.
