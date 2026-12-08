# Feature: a desk (and colours) per person

> Issue [#470](https://github.com/notmarkopadjen/muxway/issues/470), approved by the owner on 2026-12-07.

## 1. Goal

A hub shared by several people keeps **one desk**: the last client to write it sets the view for everyone. Two people signed in to the same hub with their own SSO identities, working in their own tmux sessions on the same host, keep replacing each other's open tiles. Today's docs say so (`docs/features/desk.md`: *"A hub used by several people with write grants shares one desk: they move each other's views"*), and the only advice is read-only tokens for guests, which does not help two people who both write.

The owner's words: *"I actually don't care if he can see my panes. I only want each other not to step on each other's toes."*

**Goal:** each person has their own desk and their own pinned colours. Their tiles, arrangement, focus, tab order and directory colours follow them across their own clients and never change anyone else's.

**Out of scope:**
- Hiding panes from each other. Grants already do that, and the owner does not want it here.
- Recording who created a tmux session, or a "mine" filter in the listing. A session started over SSH has no SSO identity behind it; session name prefixes plus grants (`alice-laptop/alice-*`) already cover the listing when someone wants it.
- Separation at the operating-system level. The people may share a Unix account; this feature is about muxway's view, not a security boundary between them.

## 2. Design

The desk is kept per **desk owner** instead of per hub:

- A **user** (signed in with SSO, `muxway hub user create`) owns the desk keyed by the user's id. Every session of that user, on every browser, reads and writes it.
- A **token** with an owner (new: `muxway hub token create --user alice@example.com …`) uses its owner's desk. This is how a person's phone, glasses or feature phone, which sign in with a token, follow that person's desk.
- A **token with no owner** (every token minted before this change) keeps using the **hub desk**, the one stored today. A single-person hub sees no change.

`hub.json` gets `desks: {<owner id>: Desk}` beside today's `desk`, which stays as the hub desk. `rev` stays one counter per hub across all desks, so it keeps rising monotonically for every client and needs no migration.

**First read by an owner with no desk yet:** an empty desk, `{"view": "panes"}`, as a hub with no desk answers today. The hub desk is never handed to a user (*decided by the owner, 2026-12-07*). The owner's first write creates their own desk.

**Pinned colours** (`/v1/colours`) move the same way in this change (*decided by the owner, 2026-12-07*): `colours_by: {<owner id>: Colours}` beside today's `colours`, which stays the hub map for tokens with no owner. A user with no map of their own reads `{"colours": {}, "rev": 0}`, never the hub map. The `colours` event, like the `desk` event, goes only to principals of the same owner. Each map has its own `rev`, as today.

**Events:** the `desk` event is today delivered to every principal. It becomes visible only to principals of the same desk owner. The event shape is unchanged: kind `desk`, text = rev.

```mermaid
sequenceDiagram
    participant AW as Alice web (SSO)
    participant AP as Alice phone (token, owner alice)
    participant H as Hub
    participant BW as Bob web (SSO)
    AW->>H: PUT /v1/desk (two tiles)
    H->>H: desks[alice] = …, rev 41
    H-->>AP: event desk 41
    Note over BW: no desk event: Bob's desk is untouched
    AP->>H: GET /v1/desk
    H-->>AP: Alice's two tiles
    BW->>H: GET /v1/desk
    H-->>BW: Bob's own desk
```

```mermaid
flowchart LR
    P[principal] -->|SSO user| U[desks by user id]
    P -->|token with --user| U
    P -->|token, no owner| D[hub desk, as today]
```

**Clients:** none change. The web client, Android, glasses and MIDP already read and write `/v1/desk` and `/v1/colours` and follow the `desk` and `colours` events; they simply get the caller's own. The parity issues in the client repositories are therefore not needed.

## 3. Protocol and API changes

- `GET /v1/desk` and `PUT /v1/desk`: same shapes, same errors. The text changes from *"one per hub, shared by every principal with a write grant"* to *"one per desk owner: a user, or the user a token was minted for; a token minted for no one shares the hub's desk"*.
- `GET /v1/colours` and `PUT /v1/colours`: same shapes, same errors, one map per owner, as the desk. A user with no map reads the empty one.
- `GET /v1/events`: `desk` and `colours` events are delivered only to principals of the same owner.
- `GET /v1/me` gains `"desk_owner": "<user id>"`, or the field is absent for the hub desk, so a client and the tests can tell which desk they are on.
- CLI: `muxway hub token create --user <email>`. `muxway hub token list` shows the owner. Removing a user removes their desk and colours and makes their tokens fall back to the hub desk.
- `by` stays the principal's name.

**Version impact:** compatible. No client must change. The visible difference is that a desk stops following a different person's clients.

## 4. Security analysis

- **Gain from abuse:** today any principal with a write grant can move every other person's view, for example to steer them into typing in a pane they did not mean to. This feature narrows that to one's own clients, so it tightens security.
- **Authorisation:** unchanged per desk. A write grant on any pane is needed to write, every pane named must be readable by the writer, a read-only principal reads and cannot write, and an observer of a share has no desk (`401`).
- **Owner resolution:** done by the hub from the authenticated principal only. No request field selects a desk, so nobody can read or write another person's desk by naming it. `--user` is an admin-socket command, and the user must exist.
- **Leak through events:** the desk and colours events name no pane and no path, but they reveal that someone is active. Restricting them to the owner's principals removes that signal across people.
- **Colours across people:** today one person's pinned paths (`/home/alice/…`) are readable by any other principal with a write grant. Per-owner maps stop that.
- **No fallback:** a new user gets an empty desk and an empty colour map, never the hub's, so nothing written by someone else (or by an ownerless token) reaches them.
- **Removed user:** their desk and colours are deleted with them. Their tokens keep working on the hub desk with their own grants; revoking them stays a separate, explicit step. *Open decision below.*
- **Input:** the same validation and limits per write: 8 KiB, the field checks, a burst of five then one a second per principal. The number of desks is bounded by the number of users.
- **Logging:** the audit line gains the desk owner's id. Still never pane names and never content.
- **Dependencies:** none new.

## 5. Privacy check

Examples use `alice@example.com`, `bob@example.com`, `alice-laptop` and `hub.example.com`. No real host, person, domain or secret appears in the plan, docs, fixtures or screenshots.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | Bob (SSO) `GET /v1/desk` after Alice writes | e2e-security | Bob's desk (empty before his first write), never Alice's nor the hub desk |
| 2 | Bob `PUT /v1/desk`, then Alice `GET` | e2e-security | Alice's desk unchanged, rev of hers unchanged |
| 3 | Bob's `GET /v1/events` after Alice writes | e2e-security | no `desk` event |
| 4 | A token minted `--user alice` with Bob's panes in the body | e2e-security | `403 not_yours`, as today |
| 4b | Bob `GET /v1/colours` after Alice pins a path | e2e-security | Bob's map (empty before his first write); no `colours` event for Bob |
| 5 | No way to address another desk (query, header, body field) | e2e-security | ignored; the caller's own desk |
| 6 | `--user` with an unknown e-mail | unit | refused |
| 7 | Audit line | unit | owner id, view and count; no addresses |
| 8 | Alice web (SSO) writes, Alice token `--user alice` reads | e2e | same desk |
| 9 | A token minted with no owner | e2e | hub desk, as before (regression) |
| 10 | A user's first read with no desk or colours of their own, while the hub desk and hub map hold data | e2e | `{"view": "panes"}` and `{"colours": {}, "rev": 0}` |
| 11 | A user removed | e2e | desk and colours gone; their tokens on the hub desk and map |
| 12 | `rev` stays monotonic across all desks | unit | one counter per hub |
| 12b | Alice web pins a colour, Alice token `--user alice` reads | e2e | same map |
| 13 | Two browsers, two SSO users, each opens tiles | UI (Playwright) | neither view moves; screenshots `alice-tiles`, `bob-tiles`, `alice-after-bob` |

## 7. Documentation

- `docs/features/desk.md`: a desk per person, desk owners, tokens with `--user`, a diagram; the security section rewritten (the "shared desk" warning goes).
- `docs/features/colours.md`: colours per person; the security section.
- `docs/protocol/v1.md`: `/v1/desk`, `/v1/colours`, `/v1/events` (desk and colours event scope), `/v1/me` (`desk_owner`).
- `docs/features/hub-and-agent.md` and `docs/features/sign-in.md`: `token create --user`.
- `docs/ui-guideline.md`: no change, since no client behaviour changes.

## 8. Implementation steps

1. Store: `desks` map, owner resolution, one `rev` counter; unit tests.
2. `GET`/`PUT /v1/desk` by owner; empty on first read.
3. Colours: the same store change, `/v1/colours` by owner, empty on first read.
4. Desk and colours events scoped to the owner.
5. `token create --user`, `token list` shows the owner, user removal drops the desk and colours.
6. `/v1/me` `desk_owner`.
7. e2e and e2e-security tests, the Playwright spec.
8. Docs.

## Decisions

**Decided by the owner, 2026-12-07:**
- **First read:** a user with no desk gets an empty one, never the hub desk. The same goes for colours.
- **Pinned colours:** moved per person in this change.

**Decided by the owner, 2026-12-07, as recommended:**
- **Tokens with no owner** keep the hub desk and the hub colour map. A single-person hub is exactly as it was.
- **Removing a user:** their tokens fall back to the hub desk and map; revoking them stays a separate, explicit step.

The test numbers: the hub tests are 293 onwards, the browser spec 152.

## Review (after implementation)

- [x] Diff matches the plan. Deviations: the admin API's `POST
  /v1/admin/tokens` takes `user` too, beside the CLI's `--user`, so the
  socket and the API mint the same tokens; the web admin page does not
  offer it yet. Spec 152 opens each desk from the list's desk row (`D`),
  as a client started on the list does.
- [x] Security rules (AGENTS.md section 2) hold: the desk and map are
  picked from the authenticated principal only; events are scoped to
  the owner; audit lines carry the owner's id, never a pane or a path.
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated: desk, colours, sign-in, hub and agent,
  protocol (desk, colours, events, `/v1/me`, admin tokens, feature
  detection)

## Test run

Link to the recorded run: result, commit, logs, screenshots.
