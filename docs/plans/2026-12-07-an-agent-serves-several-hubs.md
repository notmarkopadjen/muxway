# Feature: an agent serves several hubs

## 1. Goal

A host belongs to two circles: its owner's own hub, and the hub of a
team the owner works with. Today an agent serves one tmux server to one
hub, so the host needs two agents, and the two do not know of each
other: a hook's `muxway notify` reaches one of them, a question is
pending in one and not the other, mail lands in two mailboxes, and each
sizes the same windows by its own lease.

One agent pairs with several hubs and serves the same tmux server to
all of them, with one notify socket and one state. A notification
reaches every hub, a question is answered once by whichever hub's
client picks first, and a reply to a mail goes back through the hub the
mail came through.

Out of scope, and why:

- **Exposure per hub.** A mark means reachable, by every hub the host
  is paired with. Who may read or write what is each hub's own matter,
  as it is today, by the grants of its tokens and users. A mark that
  names hubs gets an issue of its own if the grants turn out too
  little.
- **Flags per hub** (`--allow-close`, `--inbox`, `--preview`,
  `--last-answers` for one hub and not another). The flags stay the
  host's. Same follow-up as above.
- **The hub.** Nothing changes there, nor on the wire.
- **Hubs that know of each other.** `--peer` is the browser's matter
  and stays as it is.

## 2. Design

**A link.** What the agent holds per hub moves out of `Agent` into a
`link`: the hub's name, URL and pinned key, the host's alias there, the
extra CA, the agent's key for that hub, and the current session. `Run`
starts one connect loop per link, each with its own backoff, so a hub
that is away delays nothing for the others. Requests from every link go
through the same lanes (`claim`, the read permits, the per-pane write
queues, the shape lock), so the order of writes to a pane is one order
whatever hub they came through.

```mermaid
flowchart LR
    P[process in a pane] -- notify.sock --> A[agent: one state]
    A -- link home --> H1[hub: home]
    A -- link work --> H2[hub: work]
    C1[clients] --> H1
    C2[clients] --> H2
    A --- T[(tmux server)]
```

**On disk.** `agent.json` and `agent.key` stay as they are and are the
first hub, named `default`: a directory paired before this change runs
unchanged. Each further hub is a directory `hubs/<name>/` with its own
`agent.json` and its own `agent.key`, mode 700 and 600 as today. A key
per hub, so that removing a hub ends that key and no hub holds a key
another hub knows.

**Pairing.** `muxway agent pair CODE` pairs the first hub, as today,
and refuses a directory that is already paired unless `--hub NAME` is
given; with it, the code pairs a further hub under that name (`a-z`,
`0-9`, `-`, up to 32, never `default`). `muxway agent hubs` lists the
names, URLs and aliases; `muxway agent unpair NAME` removes a further
hub's directory. The running agent reads its hubs at start: pairing or
unpairing takes a restart, and says so.

**What goes to every hub.** `send` writes the event to every link that
has a session: a hook's notification, the watcher's, the question of an
ask, and the `working` that ends one. Attention, aliases, *later* and
the marks are tmux options already, so every hub's listing shows the
same.

**What is one.** A pending ask, the brief hints, the last answers, the
watcher, the panes a split made, the sessions started for clients: one
of each, as now.

```mermaid
sequenceDiagram
    participant P as process (muxway ask)
    participant A as agent
    participant H1 as hub home
    participant H2 as hub work
    P->>A: ask, choices
    A->>H1: event question
    A->>H2: event question
    H2->>A: answer "yes"
    A-->>P: yes
    A->>H1: event working
    A->>H2: event working
    H1->>A: answer "no"
    A-->>H1: no_question
```

**What is told apart by hub.**

- *Actors.* A token's id is a hub's own; two hubs may issue the same.
  The window lease keys its viewports by hub, actor and client, and the
  audit line of every request names the hub it came through
  (`hub=work`).
- *Mail.* A mail keeps the name of the hub it came through, in memory
  and in `mail/<pane>.json`; a file from before has none and belongs to
  `default`. A process reads all of its mail, whatever hub brought it.
  A reply goes out on the link the mail came through and waits for that
  hub's word; that hub away, the reply fails with `host_offline`, as it
  does today. A hub's reader (`mail_list`) is given only the mail that
  came through that hub. Two hubs number their mail on their own: in
  the rare case that one mailbox holds the same number from two,
  `muxway mail reply` refuses and asks for `--hub NAME`.
- *Reply ids.* The word on a reply (`replied`) is taken only from the
  link the reply went out on.
- *Panes a split made.* Only the hub whose client made the pane may
  undo it (`kill_pane`).

**A pane's own name for its host.** `muxway client send` and the like
name the pane they come from as `host/%id`, reading the alias from
`agent.json`. A host may have a different alias on each hub, so the
origin is read from the hub whose URL is the one the client talks to,
and from `default` when none matches.

## 3. Protocol and API changes

None on the wire: each hub sees an agent as before. Compatible; no new
protocol version.

Command line:

```sh
muxway agent pair --hub work mxp_...     # a further hub, named work
muxway agent hubs                        # default  https://hub.example.com   alice-laptop
                                         # work     https://work.example.com  alice
muxway agent unpair work
muxway mail reply --hub work 1764950400001 "done"   # only when a number is held twice
```

## 4. Security analysis

- **What a further hub is.** A second party that can type into every
  writable pane of the host, exactly as the first can. Pairing one is
  the owner's act on the host, with a one-time code, and nothing but
  that act adds one. The log says at start which hubs the host serves.
- **A hub against a hub.** Each hub's key is pinned by its own link and
  the agent's key differs per hub, so one hub cannot stand in for
  another nor take over its session. A hub cannot see another hub's
  clients, tokens or mail, cannot end another hub's reply wait, and
  cannot undo a pane another hub's client made. It can do what any
  writer can: answer a pending question, type, resize, park. That is
  the grant the owner gave by pairing it, and the audit log names the
  hub.
- **Shared limits.** The resize bucket of a window and the read permits
  are the host's: a hub that spends them slows the others. It could
  already do that to its own clients; no new limit is added.
- **What leaves the host.** Events, pane content and, where
  `--last-answers` is on, a model's answer go to every paired hub. The
  feature page says so where the flags are described.
- **Input across the boundary.** The hub's name is checked at pairing
  and again when the directory is read; a directory under `hubs/` with
  another name, or with files other than the two, is refused at start
  rather than skipped.
- **Logs.** The hub's name and URL are logged; keys, codes and mail
  text are not, as today.
- **Dependencies.** None.

## 5. Privacy check

The plan, the docs and the tests name only `hub.example.com`,
`work.example.com`, `alice`, `bob` and the test environment's loopback
hubs. No real host, person, service or secret.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | hub B sends `replied` for a reply id that went out to hub A | unit, security | ignored; the process keeps waiting for A |
| 2 | hub B asks `kill_pane` for a pane hub A's client split | e2e-security | refused; the pane stays |
| 3 | hub B's reader lists a mailbox holding mail from A and B | e2e-security | only B's mail |
| 4 | `agent pair --hub` with a name of `default`, `../x`, upper case, 33 characters | unit, security | refused, nothing written |
| 5 | a directory under `hubs/` with a bad name or a foreign file | unit, security | the agent does not start, and says which |
| 6 | a hub presents another hub's key on a link | unit, security | handshake fails; the other link is untouched |
| 7 | the audit line of an input through hub B | e2e-security | names `hub=B`; no key, code or text in any log |
| 8 | `muxway notify` on a host paired with two hubs | e2e | both hubs' event feeds show it |
| 9 | `muxway ask`, answered on hub B | e2e | the process gets the answer; hub A's inbox no longer lists the question; a later answer on A is `no_question` |
| 10 | mail through A and through B to one pane; the process replies to each | e2e | each reply arrives at its own hub's origin pane |
| 11 | hub A is stopped | e2e | B's clients read and type as before; A's link backs off; a reply to A's mail is `host_offline` |
| 12 | two clients, one per hub, fit the same window | e2e | the lease treats them as two clients, the last touch wins |
| 13 | a directory paired before this change | e2e | runs with one hub, named `default`, nothing rewritten |
| 14 | `agent hubs`, `agent unpair` | e2e | list matches; after unpair and a restart the hub's link is gone and its key file removed |
| 15 | `muxway client send` from a pane, client pointed at hub B | e2e | the origin carries the host's alias on B |

## 7. Documentation

- `docs/features/hub-and-agent.md`: pairing a further hub, the files
  under `hubs/`, what every hub receives, a diagram of one agent and
  two hubs.
- `docs/ARCHITECTURE.md`: "Agent serves one tmux server to one hub"
  becomes several; the component diagram.
- `docs/features/mail.md`: a mail belongs to the hub it came through.
- `docs/features/notifications.md`: a notification reaches every hub.
- `docs/features/exposing-panes.md`: a mark exposes to every paired
  hub.

## 8. Implementation steps

1. `link` type; `Agent` holds a slice of one; `connect`, `send`,
   `reply` and `replied` go through it. No behaviour change, tests
   green.
2. Reading `hubs/<name>/`; one connect loop per link; the hub's name in
   the audit and connection logs.
3. Viewport keys, made panes and reply waits told apart by hub.
4. Mail keeps its hub: store, file, `mail_list`, reply routing,
   `--hub` on `mail reply`.
5. `agent pair --hub`, `agent hubs`, `agent unpair`; the origin's alias
   by hub URL.
6. End-to-end tests with two hubs and one agent.
7. Docs and diagrams.

---

## Review (after implementation)

Deviations from the plan:

- **Pairing a paired directory again** is not refused. It is how a host
  pairs anew after its hub lost it, and it stays as it was; `--hub`
  alone decides whether a code pairs the first hub or a further one.
- **The hub's name in the logs** appears on a host with more than one
  hub; with one, every line reads as it did, for whoever reads those
  logs today.
- **The same mail number from two hubs is not rare** where the hubs
  started in the same second, as the end-to-end tests' do: the test
  meets it and replies with `--hub`.
- **Tests 1, 2 and 6** are unit tests where the plan said end-to-end
  for 2: `kill_pane` is the hub's own undo and no client can ask for
  it, so a second real hub has no way to send one. Test 6 is run
  end-to-end instead, with a pairing that holds the other hub's key.
- **Found in review, not in the plan:** a pane's listing carried who
  sized its window and how much mail waits, to every hub alike. A hub
  is now told the holder's token and client only when they are its
  own, and the unread count of its own mail.
- **The numbers** are the suite's next, 283 to 292.

- [ ] Diff matches the plan, deviations explained here
- [ ] Security rules (AGENTS.md section 2) hold
- [ ] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [ ] Docs and diagrams updated

## Test run

Link to the recorded run: result, commit, logs, screenshots.
