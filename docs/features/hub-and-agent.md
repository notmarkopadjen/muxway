# Hub and agent

## What it does

A **hub** is where clients connect. An **agent** runs on each machine with
tmux and keeps an outbound connection to the hub. Together they let a
client list the panes a host's owner exposed, read them, and type into
them; the AI agents in those panes call for their owner through the
agent, ask questions and, with a token, drive muxway themselves (see
[notifications](notifications.md), [the inbox](inbox.md) and
[driving muxway](driving.md)). See [the architecture](../ARCHITECTURE.md)
for the diagrams.

## Running a hub

```sh
# directly with TLS
muxway hub serve --listen 0.0.0.0:7600 --tls-cert cert.pem --tls-key key.pem \
  --public-url https://hub.example.com:7600

# or behind a TLS-terminating reverse proxy
muxway hub serve --listen 127.0.0.1:7600 --public-url https://hub.example.com --trust-proxy
```

- State lives in `--dir`, which must be mode 700: the hub's key, `hub.json`
  with paired agents and token hashes, `talk.json` with the [talk](talk.md)
  feed and the mail ids it issued (read back at start, so a restart keeps
  the chains), and `admin.sock`, through which the
  `muxway hub ...` commands talk to the running hub. The default is
  `muxway/hub` under the user's configuration directory: `$XDG_CONFIG_HOME`
  or `~/.config` on Linux, `~/Library/Application Support` on macOS. The
  `MUXWAY_DIR` environment variable replaces the whole default as it is,
  for the hub and the agent alike (no role is appended), so a service can
  keep its state where its unit says; a hub and an agent on one machine
  need different values, or `--dir`.
- The default port is 7600, on loopback. Without TLS the hub refuses any
  address but loopback.
- `--trust-proxy` takes the client address from `X-Forwarded-For` when the
  peer is loopback, so lockouts hit the real client and not the proxy. Use
  it only behind a proxy that sets that header itself.
- The proxy must pass WebSocket upgrades on `/v1/agent`; see
  [operations](#operations) for the rest a proxy needs.
- `--stt-url` gives the hub a transcriber for spoken clips; see
  [transcription](transcription.md).

| `hub serve` flag | Does |
|---|---|
| `--dir <path>` | state directory (see above) |
| `--listen <addr>` | address to listen on; default `127.0.0.1:7600` |
| `--public-url <url>` | the URL agents use to reach this hub, carried in pairing codes, e.g. `https://hub.example.com` |
| `--tls-cert <file>`, `--tls-key <file>` | serve TLS with these; without them the hub listens on loopback only |
| `--trust-proxy` | take client addresses from `X-Forwarded-For` set by a loopback proxy |
| `--no-web` | do not serve the web client; `GET /` then only sends a browser to the sign-in provider, if any |
| `--session-ttl <duration>` | how long a browser stays signed in; default `12h` |
| `--peer <origin>` | another hub of yours, `https://work.example.com`, whose web page may use a session here (repeatable); see [several hubs](web-client.md#several-hubs) |
| `--oidc-issuer <url>` | OpenID Connect issuer, to let people sign in with it (see [signing in](sign-in.md)) |
| `--oidc-client-id <id>` | client id registered at the issuer |
| `--oidc-client-secret-file <file>` | file, mode 600, holding the client secret |
| `--oidc-claim <name>` | ID token claim that carries the e-mail; default `email` |
| `--oidc-label <text>` | what the sign-in button says; default `Sign in` |
| `--stt-url <url>` | transcriber for spoken clips: an OpenAI-compatible `/v1/audio/transcriptions` |
| `--stt-key-file <file>` | file, mode 600, holding the transcriber's key, if it needs one |
| `--stt-model <name>` | model name sent to the transcriber; default `whisper-1` |
| `--stt-prompt <text>` | vocabulary hint sent with every clip: host and project names |
| `--mcp` | serve the reading tools to a remote assistant at `/mcp`, with the authorisation pages; what it reads leaves the hub. Needs `--public-url`, a sign-in provider and the web client; see [the hub as a remote MCP server](remote-mcp.md) |
| `--mcp-write` | with `--mcp`: a person who connects an assistant may also pick panes it types into, and such a token is offered the writing tools. A shell for a hosted model: read [writing](remote-mcp.md#writing) first |
| `--mcp-redirect-hosts <hosts>` | hosts an assistant's redirect address may be on, comma separated; default `claude.ai` |

## Pairing an agent

```sh
hub$   muxway hub pair-code --host alice-laptop
mxw1-eyJ1Ijoi...
host$  muxway agent pair mxw1-eyJ1Ijoi...
paired as alice-laptop with https://hub.example.com
host$  muxway agent run
```

The code is valid for 10 minutes (`--ttl`, at most an hour), works once,
and is burnt after three wrong attempts. It carries the hub's public key:
the agent pins it and will never talk to a hub that cannot prove it, even
if the hub's address or TLS certificate is taken over. `--ca` adds a CA
for hubs with a private certificate.

`muxway hub agents` lists paired agents and whether they are connected;
`muxway hub agents remove <alias>` unpairs one and drops its connection.

### A host on several hubs

A host may belong to more than one hub: its owner's own, and a team's.
One agent serves the same tmux server to all of them.

```sh
work$  muxway hub pair-code --host alice
host$  muxway agent pair --hub work mxw1-eyJ1Ijoi...
paired as alice with https://work.example.com
hub work is served once the agent starts again
host$  muxway agent hubs
default  https://hub.example.com   alice-laptop
work     https://work.example.com  alice
host$  muxway agent unpair work
```

The first pairing is the hub named `default`; `--hub <name>` (`a-z`,
`0-9`, `-`, up to 32) pairs a further one beside it, with a key of its
own, and needs the first to be there. The host has an alias on each hub,
the one that hub's code named. The agent reads its hubs when it starts:
pairing or removing one takes a restart, and until then the agent serves
what it started with.

```mermaid
flowchart LR
    P[process in a pane] -- notify.sock --> A[Agent: one state]
    A --- T[(tmux server)]
    A -- "link default" --> H1[(Hub)]
    A -- "link work" --> H2[(Hub work)]
    C1[Clients] --> H1
    C2[Clients] --> H2
```

Each hub has its own connection and its own retries, so a hub that is
away delays nothing for the others. What the hubs share is the host:

- **The marks, the flags and the panes.** A pane marked for reading or
  writing is reachable through every hub the host is paired with, and
  `--allow-sessions`, `--allow-close`, `--inbox`, `--preview` and
  `--last-answers` hold for all of them. Who may read or write what is
  each hub's own matter, by the grants of its tokens and users.
- **Attention.** A [notification](notifications.md) goes to every hub. A
  question is one question: the first answer through any hub is the
  answer, and the others are told the pane works again.
- **One order of writes.** Requests from every hub go through the same
  lanes, so what is typed into a pane arrives in one order.
- **The window's size.** Clients of two hubs are two clients to the
  [lease](web-client.md): the one touched last has the window.

What is kept apart by hub:

- **[Mail](mail.md).** A mail belongs to the hub it came through: a
  reply goes back through that hub, and a hub's reader is shown only the
  mail that came through it.
- **The undo of a split.** Only the hub whose client made a pane may
  take it back.
- **Who holds a window's size.** A hub's clients are told the token
  and client that sized a window when they are that hub's own; of
  another hub's they are told when, not who. The same goes for the
  unread count on a pane: it counts the mail that came through the hub
  that asks.
- **The audit log** names the hub a request came through (`hub=work`)
  on a host with more than one.

## Running an agent

```sh
muxway agent run                       # the default tmux server of this user
muxway agent run --tmux-name work      # a server started with tmux -L work
muxway agent run --inbox default --allow-sessions
muxway agent run --expose work=write   # mark the session "work" whenever it exists
muxway agent run --preview ~/work --preview ~/notes   # files under these, previewed by writers
muxway agent run --preview ~/work --preview-hidden    # .github and such too; never .git, .ssh, .env
muxway agent run --watch=false         # do not read the screens of AI harnesses without hooks
muxway agent run --no-brief            # never hint an AI CLI that a small client wants a brief answer
muxway agent run --last-answers        # keep what each pane's AI CLI said last, for a reader of the pane
muxway agent run --mail-wake           # a mail may start a turn in an idle AI CLI whose plugin can (OpenCode 2)
muxway agent run --mail-turns 8        # mail hand-overs to a pane with no prompt of its owner between, 1 to 100
```

Run it as the user who owns the tmux server, as a service (a systemd user
unit, see [operations](#operations)). `--tmux-socket` or `--tmux-name` pick
a tmux server other than the default. Once the server answers, the agent
turns its `extended-keys` option on if it is off, so a modified key a
client sends (`Shift+Enter`, which Claude Code takes as a new line)
reaches a program that asked for modified keys. Before sending such a
key the agent asks tmux whether the pane's program asked (`pane_key_mode`,
tmux 3.5 and newer) and sends the plain key to a program that did not,
as a terminal would; a tmux before 3.5 cannot say, so there every program
gets the plain key and Shift+Enter is an Enter. `on` and `always` are left as
set; a tmux older than 3.2 has no such option, which the agent logs once.
The agent's state is its `--dir`
(default `muxway/agent` under the configuration directory, or
`MUXWAY_DIR`), mode 700:

| File | Holds |
|---|---|
| `agent.json` | the hub's URL and public key, this host's alias, the path of the extra CA if one was given |
| `agent.key` | the agent's Ed25519 key, the one the hub pinned at pairing |
| `hubs/<name>/` | a further hub's pairing: an `agent.json` and an `agent.key` of its own, and nothing else; anything else under `hubs/` and the agent does not start |
| `notify.sock` | the socket the AI CLI hooks post attention events to, and `muxway ask` holds a question open on (see [notifications](notifications.md)) |
| `inbox/` | files clients hand a pane's program, with `--inbox default` (see [attachments](attachments.md)) |
| `mail/` | a file per pane holding the [mail](mail.md) its process has not yet lost to the day, read back at start |

Losing `agent.key` means pairing again: the hub knows the host by that key
and refuses any other, so `muxway hub agents remove <alias>` on the hub,
then a new code. `--allow-sessions` and `--allow-close` let clients with a
write grant start sessions and close panes; both are off by default (see
[new panes and sessions](new-panes.md)). `--expose <session>=<mode>`,
repeatable, marks a session of that exact name whenever one exists, so a
session started again after it ended needs no second `muxway expose`
(see [standing marks](exposing-panes.md#standing-marks)). `--preview <dir>`, repeatable,
lets clients with a write grant read files under that directory when a
pane prints their paths (see [preview](preview.md)), list the directories
under it so the names a shell pane prints are links (see [shell
helper](shell-helper.md)), and see the changes of
a repository under it with read-only `git status` and `git diff` run by
the agent (see [changes](changes.md)); the agent reads them with its own
rights, so choose roots the agent's user should show. `--watch`, on by
default, reads the visible screens of exposed panes that run a known AI
harness and reports working, a prompt or done when no hook does (see
[the watcher](notifications.md#the-watcher)). A prompt a small client
sends may wish for a brief answer, which the agent has Claude Code's
prompt hook say in a sentence of its own; `--no-brief` refuses that for
the host (see [brief answers](brief-answers.md)). A model's answer
does not leave the host: with `--last-answers` the agent keeps what
each pane's AI CLI said when its turn ended, in memory, and serves it
to a client that may read the pane (see [the last answer](last-answer.md)).

## Tokens

```sh
muxway hub token create --name phone --read 'alice-laptop/*' \
  --write 'alice-laptop/work/1.*' --ttl 720h
muxway hub token list
muxway hub token revoke <id>
```

- The token is printed once; the hub keeps only its SHA-256 hash.
- Patterns are `host/session/window.pane` with `*` inside a segment;
  missing segments mean all: `alice-laptop` is the whole host,
  `alice-laptop/work` a session, `alice-laptop/work/logs.*` a window,
  `alice-laptop/@build` the one pane with that alias.
- Writing needs a write grant **and** a read grant **and** a pane marked
  for writing on the host.
- Default lifetime 30 days.
- `--user <e-mail or id>` mints the token for a user the hub knows
  (`muxway hub user create`): it shares that person's [desk](desk.md)
  and [colours](colours.md#pinning-a-colour), so a phone follows the view
  its owner left in the browser. A token minted for no one shares the
  hub's own. `token list` names the user's id under `USER`. Removing
  the user leaves the token valid until revoked, on the hub's desk.
- `--admin` gives the token the admin grant (the [admin overview](admin.md)):
  it may mint tokens, end sessions and change the address lists, so it
  lives 24 hours unless `--ttl` says otherwise. `muxway hub user create
  --admin` does the same for a person.

## Address lists

```sh
muxway hub access list
muxway hub access allow 198.51.100.0/24 2001:db8::/32
muxway hub access deny 203.0.113.9
muxway hub access clear [allow|deny]
```

The hub refuses, with `403`, every request from an address on the deny
list, and with a non-empty allow list every address not on it, agents
included. These commands go over the admin socket, which the lists do not
cover, so they are the way back in. Admins change the same lists on the
web; see [the admin overview](admin.md).

## Operations

### What a request costs the host

The agent serves the hub's requests concurrently, in lanes, so that a
key typed into a pane never waits behind the reads of the open tiles:

- **Reads** (`read`, the files and directories under the roots, git's
  view, a mailbox) hold one of four permits: at most four captures run
  at once, however many clients ask.
- **Writes** (`input`, an answer, a mail, *later*, an alias, a file for
  the inbox) wait only for the earlier writes to the same pane, in
  their order of arrival; the audit log keeps that order.
- **Ops that move windows** (`resize`, `split`, a new session, closing)
  run one at a time. One that does not get its turn within its deadline
  is refused, never run late: the hub has stopped waiting by then, and
  a window moved after it would be a change no client is told of. The
  hub logs a resize it gave up on as `audit resize … result=unanswered`
  ([#476](https://github.com/notmarkopadjen/muxway/issues/476)).
- `list` is single-flighted: concurrent listings, the watcher's own
  included, share one `list-panes`.

Every request runs under the hub's ten-second deadline, at most 256 at
once; past that the agent reads no more from the hub until one ends.

A read of a pane that stands still costs no process. The agent keeps
the last capture of each pane (per lines, `ansi` and wrapping) and
answers from it while the listing says the pane has not moved: tmux's
activity time for the window falls in a second before the capture was
taken (whole seconds, so output in the capture's own second counts as
moved), the cursor and the size are unchanged, the listing is younger
than the capture, and the capture is under five seconds old. Reads may
share a listing up to half a second old; one older than the kept
capture is replaced by a fresh one, shared by whoever asks at that
moment. Writes list afresh every time, so a pane unexposed or made
read-only is refused the moment tmux says so. At most 256 captures are
kept, the oldest out, and a pane's goes with the pane. The activity
time is the window's: a printing pane beside an idle one in the same
window makes the idle one capture again.

```mermaid
flowchart TD
    A[read %1 lines 400 ansi] --> B{capture kept for %1 400 ansi}
    B -- no --> C[capture-pane]
    B -- yes --> D{activity second earlier than the capture, cursor and size same, listing newer, under 5 s}
    D -- no --> C
    D -- yes --> E[answer from the kept capture]
    C --> F[keep it with the time]
    F --> E
```

The hub, for its part, asks the agent once for the clients reading the
same pane, lines and form at the same moment; the content is the
pane's alone, and the view, the talk and the shares around it are
still built per principal.

### As a service

The hub as a system service under its own user, its state in a directory
that user alone can read:

```ini
# /etc/systemd/system/muxway-hub.service
[Unit]
Description=muxway hub
After=network-online.target
Wants=network-online.target

[Service]
User=muxway
Group=muxway
ExecStart=/usr/local/bin/muxway hub serve --dir /var/lib/muxway/hub \
  --listen 127.0.0.1:7600 --public-url https://hub.example.com --trust-proxy
Restart=on-failure
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
ReadWritePaths=/var/lib/muxway/hub
PrivateTmp=yes

[Install]
WantedBy=multi-user.target
```

`muxway hub token create` and the other hub commands talk to the running
hub through `admin.sock` in that directory, so run them as the same user
with the same `--dir` (or `MUXWAY_DIR=/var/lib/muxway/hub`).

The agent as a user unit of whoever owns the tmux server, so it finds
that user's tmux socket and state:

```ini
# ~/.config/systemd/user/muxway-agent.service
[Unit]
Description=muxway agent
After=default.target

[Service]
ExecStart=%h/go/bin/muxway agent run
Restart=on-failure
RestartSec=5
# Stop the agent alone: never a tmux server and the programs in it.
KillMode=process

[Install]
WantedBy=default.target
```

`systemctl --user enable --now muxway-agent`; `loginctl enable-linger
alice` keeps it running when that user is not logged in.

**A restart of the agent never ends a pane.** When the agent starts the
tmux server itself (the first `+ session` on a machine where none runs),
a service's processes would include that server: systemd stops every
process of a unit's cgroup when the unit stops (`KillMode=control-group`,
its default), so upgrading the agent would end every pane and every
program in them. Under systemd the agent therefore starts a new server
in a scope of its own, `muxway-tmux-<random>.scope`, through
`systemd-run --scope` (`--user` when the agent is a user unit), beside
the agent and not under it. A server that already runs is left where it
is. Where there is no systemd, or it refuses the scope, the server is
started as before; `KillMode=process` in the unit covers that case and
any server an older agent started, so set it in a unit you already have
before you restart into a new version.

```mermaid
flowchart LR
    A["agent: new-session"] --> B{"a server runs?"}
    B -- yes --> C["tmux new-session"]
    B -- no --> D{"under systemd,<br/>systemd-run found?"}
    D -- yes --> E["systemd-run --scope … tmux new-session<br/>(the server outlives the agent's unit)"]
    D -- no --> C
    E -- refused --> C
```

### Behind a reverse proxy

The hub does what a proxy cannot: authentication, grants, rate limits,
audit. The proxy only needs to pass everything through unchanged. What it
must get right:

- the WebSocket upgrade on `/v1/agent`;
- `X-Forwarded-For` set by the proxy itself, with `--trust-proxy` on the
  hub, so lockouts hit the client and not the proxy;
- a body of at least 8 MiB on `/v1/panes/.../files` (the hub's limit),
  16 KiB suffices elsewhere;
- no buffering and a read timeout above 30 s on `/v1/events` and
  `/v1/admin/log`, which long-poll for up to 30 s, and above 90 s on
  `/v1/transcribe`, which waits for the transcriber;
- `Strict-Transport-Security`: the hub sets it only when it ends TLS
  itself, so behind a proxy the proxy must.

Caddy does most of this by default:

```
hub.example.com {
    header Strict-Transport-Security "max-age=31536000"
    request_body {
        max_size 9MB
    }
    reverse_proxy 127.0.0.1:7600 {
        flush_interval -1
        transport http {
            read_timeout 120s
        }
    }
}
```

nginx:

```nginx
server {
    listen 443 ssl;
    server_name hub.example.com;
    ssl_certificate     /etc/letsencrypt/live/hub.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/hub.example.com/privkey.pem;
    add_header Strict-Transport-Security "max-age=31536000" always;
    client_max_body_size 9m;

    location / {
        proxy_pass http://127.0.0.1:7600;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $http_connection;
        proxy_buffering off;
        proxy_read_timeout 120s;
    }
}
```

`$remote_addr`, not `$proxy_add_x_forwarded_for`: the hub must see the
address the proxy saw, never one the client wrote in a header of its own.

### Backup, upgrade, rotation

- **Back up** the hub's directory: `hub.key` (losing it means re-pairing
  every agent) and `hub.json` (paired agents, token hashes, users, the [desk](desk.md), the
  address lists). Browser sessions and the log ring live in memory and
  are gone with a restart: people sign in again. The agent's directory
  holds `agent.key` and `agent.json`; without them the host pairs again.
- **Upgrade** the hub first, then the agents: the hub answers an older
  agent, and a client learns what a host takes from the hosts list (see
  [feature detection](../protocol/v1.md#feature-detection)). The web
  client is embedded in the binary, so `go install
  github.com/notmarkopadjen/muxway/cmd/muxway@latest` (or a new release
  binary) upgrades everything at once; restart the service and reload the
  page.
- **A lost connection** is retried by the agent at once when it had held
  for five seconds or more (a hub restart, a cut line), and with a
  backoff doubling from one second to a minute when it fails quickly.
  For three seconds after an agent dropped, the hub holds a client's
  request for that host instead of answering `host_offline`, so a
  reconnect costs clients a pause and not an error; `muxway hub agents`
  and the admin page show the drop at once.
- **Rotate a token** by creating the new one, putting it on the client,
  then revoking the old one by id: `muxway hub token create ...`,
  `muxway hub token list`, `muxway hub token revoke <id>`. Revocation is
  immediate and ends that token's browser sessions too. The same from the
  [admin overview](admin.md) in a browser.

## Security considerations

- A writable pane is a shell. Grant write narrowly and expose writable
  panes sparingly; see [exposing panes](exposing-panes.md).
- Every input is audited by hub and agent: time, token id, pane, key name
  or text length. The text itself and tokens are never logged.
- Every frame between hub and agent is sealed under a counter; one that
  fails to open ends the connection, whether it was tampered with,
  replayed or sent out of order. The sender never skips a frame: a write
  outlives the request that asked for it, within ten seconds, and a
  write that failed ends the session's sending.
- Ten failed authentications from one address in ten minutes lock that
  address out for ten minutes. An agent with a stale key that keeps
  reconnecting counts too, so unpair or re-pair it promptly.
- Keep the hub's directory private and backed up: losing `hub.key` means
  re-pairing every agent.
- A further hub is a second party that can do on the host what the
  first can: read every exposed pane and type into every writable one.
  Pairing one is the owner's act on the host, with a one-time code, and
  nothing else adds one; the agent says at start which hubs it serves.
  Each hub's key is pinned by its own pairing and the agent's key
  differs from hub to hub, so one hub can neither stand in for another
  nor learn of its clients, tokens or mail. What a hub's client may do
  that the other hub's people will notice is what any writer may:
  answer a pending question, type, resize, park a pane. Pane content,
  events and, with `--last-answers`, a model's answer leave the host to
  every hub it is paired with.
