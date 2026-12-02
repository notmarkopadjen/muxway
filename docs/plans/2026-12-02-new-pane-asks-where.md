# Feature: a new pane asks where, and starts in the directory picked

> Issue [#373](https://github.com/notmarkopadjen/muxway/issues/373).

## 1. Goal

`+ pane` splits the source pane and tmux starts the new shell in the
source's directory, always, with nothing asked. The next pane is usually
for another piece of work, so the first thing typed into it is a `cd`.

The owner, 2026-12-02: *"When the new pane is being opened, it shows me
the new and empty console inside of the directory that was last used. I
don't want that. I want a choice from, for example, five last used
directories and when I click it should `cd` automatically to them."*

So: where there is a choice to make, `+ pane` offers up to five
directories, most recently used first, and the pane it makes starts in
the one picked. The pane starts there — nothing is typed into a shell.

Out of scope, and why:

- **`+ session`.** A session starts where the agent stands and has no
  source pane to inherit from; the ask here is about the split.
- **A directory that is not already on the page**: browsing the host's
  tree or typing a path. The client offers what the listing gave it and
  nothing more, which is what keeps the security analysis short.
- **The other clients.** Android, the glasses and MIDP follow in their
  own repositories, from the guideline this change writes.

## 2. Design

### 2.1 The directories are a reading of the listing

The hub already tells a pane's **writers** its directory (`cwd`), and
only its writers, and only when it lies under one of the agent's
`--preview` roots. The choice is drawn from exactly that:

```
recentDirs(panes of the host, source pane, max = 5):
    first row: here — the source pane's own directory, or no path at
        all when the client was never told it (a split with no dir)
    then the panes the token may type into that have a cwd,
        by window activity, newest first, each directory once
    cut to max
```

The directories are the **host's**, not the window's: a pane may start in
any of them, and a window whose own pane stands outside the roots still
offers them, with *where it stands* as its *here*.

Nothing is stored, nowhere: no history file on the host, no browser
storage, no new state on the hub. A host with no preview roots reports
no directory at all and therefore offers no choice; so does a host whose
writable panes all stand in one place. In both cases `+ pane` is the
single click it is today.

### 2.2 The split carries the directory

```mermaid
sequenceDiagram
    participant C as Client
    participant H as Hub
    participant A as Host agent
    C->>C: + pane → the directories of this host's writable panes
    C->>H: POST /v1/windows/{host}/{session}/{window}/panes {"direction":"v","dir":"/home/alice/src/other"}
    H->>H: shape of dir, agent takes it, write grant on the source
    H->>A: split {pane, direction, path}
    A->>A: the path resolves under a --preview root?
    A->>A: split-window -d -c <path>
    A-->>H: the new pane as listed
    H->>H: write grant covers its address? else kill-pane
    H-->>C: 201 {"pane": {...}}
```

A split with no `dir` is what it was: the new pane starts where the
source pane stands.

### 2.3 Where it is shown

One menu, two places, built from one function and drawn by one
component:

- **The pane list.** The `+ pane` row opens the list in place, under the
  window it belongs to.
- **The add menu.** The `+ pane` entry opens the list inside the menu,
  the way `+ session` opens its form there.

```
+ pane in…
  ▌ ~/src/app/docs      here
  ▌ ~/src/other
  ▌ ~/src/app
  esc
```

Each row is the directory shortened as a project heading is (`~`, the
last segments, the whole path in the title), with `▌` in that
directory's colour (§1.5). The first row is the source pane's own
directory, marked *here*: picking it is today's behaviour. A click,
`Enter` or the row's number (`1`–`5`) makes the pane; `Esc` closes the
list and makes nothing.

## 3. Protocol and API changes

Compatible additions to v1.

**`POST /v1/windows/{host}/{session}/{window}/panes`** takes an optional
`dir`:

```json
{"direction": "v", "dir": "/home/alice/src/other"}
```

An absolute, clean path of at most 4096 bytes, under one of the host
agent's `--preview` roots. The new pane starts there instead of in the
source pane's directory. `400 bad_input` when the shape is wrong, when
the host's agent does not take a directory, or when the agent does not
resolve it under a root; nothing is made.

**`GET /v1/hosts`** gains the flag `cwd`, present and true when the
host's agent takes a directory with a split, so a client never thinks a
pane opened somewhere it did not. Text mode gains `cwd` to its flags,
after `dir`.

**Hub → agent (`split`)** gains `path`, the directory, alongside
`pane` and `direction`; the agent's listing answer gains `cwd: true`.

## 4. Security analysis

- **What an attacker gains.** Nothing a write grant did not already
  give: the pane is a shell in a window the token may already type into,
  and `tmux split-window` from that pane could reach any directory
  anyway. The cap, the rate limit, the mark copy and the undo of a pane
  outside the grant are untouched.
- **Authorisation.** As today: a read grant on the host, a write grant
  on a pane of the window, a writable mark, and a write grant covering
  the new pane's address or the hub closes it again. The directory adds
  one bound of its own: it must resolve under a `--preview` root, the
  same consent that decides which directories the agent names to a
  client at all. An agent with no roots takes no directory.
- **Input across the boundary.** `dir` is validated twice. The hub:
  absolute, `wire.ValidPath` (UTF-8, no control bytes, no `..`
  segment), at most 4096 bytes, and refused outright when the agent does
  not advertise `cwd`. The agent: resolved with the same
  `resolveDir` the preview reads use — symbolic links followed, the
  result required to be a directory under a root, hidden directories
  refused unless the owner allowed them. It is passed to tmux as the
  argument of `-c`, never through a shell, and nothing is typed into any
  pane.
- **Disclosure.** A refusal is the code `bad_input` and nothing else, so
  a probe learns only what the preview endpoints already answer to the
  same token.
- **Logged.** The hub's `audit split` gains the directory asked for; the
  agent's audit of a split gains the directory it resolved. A path of
  the host, as the preview audit already records, never pane content and
  never a secret.
- **Dependencies.** None added.

## 5. Privacy check

Paths in docs, tests and fixtures are `/home/alice/...` or the test
environment's own temporary root. Screenshots are taken against the test
environment. Nothing of a real machine.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 231 | A directory outside the roots, a relative one, `..`, a control byte, one longer than a path may be, a file, one that does not exist, a link out, an empty one, and bodies of the wrong shape | e2e-security | `400 bad_input`, no pane made, nothing of the path in the answer |
| 232 | A read-only token, and a one-pane grant, with a `dir` under the roots | e2e-security | `403 read_only`, the undo still closes the pane, both audits record the directory |
| 233 | An agent with no preview roots | e2e-security | no `cwd` flag on the host in JSON or text, `400 bad_input` for a split with `dir`, and a split without one still works |
| 234 | A split with a directory under a root, one deeper than the source's, and one with no directory | e2e | `201`, and tmux says each new pane's `pane_current_path` is the directory asked for, or the source's when none was |
| — | `recentDirs`: source first, order by activity, duplicates once, the cap, panes without `cwd` and read-only panes left out | unit (vitest) | the list the spec describes |
| — | The hub's shape check of `dir` | unit (Go) | absolute, clean, bounded |
| — | The agent's resolve of a split's directory | unit (Go) | under a root resolves, outside refuses |
| 139 | The browser: `+ pane` in the list offers *here* and the host's other directory, each in its colour; `Esc` makes nothing; a pick sends `dir` and the pane stands there; the add menu asks the same and a row's number picks; a window whose pane has no directory offers *where it stands*; with nothing but *here* the row splits at once | UI | screenshots `139-where`, `139-picked`, `139-add-menu` |

## 7. Documentation

- `docs/protocol/v1.md`: `dir` on the split, `cwd` on `GET /v1/hosts`,
  the `split` request of the agent channel, the text flags.
- `docs/features/new-panes.md`: the ask, the diagram, the security
  considerations.
- `docs/ui-guideline.md`: the `+ pane` row and the add menu entry, the
  key table for `1`–`5` and `Esc`, what the other clients do not have
  yet.
- This plan, with the run recorded at the end.

## 8. Implementation steps

1. Wire and agent: `split` takes a path, resolved under the roots; the
   listing advertises `cwd`. Unit tests.
2. Hub: `dir` on the split body, the shape check, the capability flag on
   `GET /v1/hosts` and in text mode, the audit.
3. Web: `recentDirs` and its unit tests.
4. Web: the where menu in the pane list and in the add menu, the keys.
5. Docs: protocol, feature page, guideline.
6. Tests: the Go e2e tests and the browser spec; `make e2e`.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Three deviations, all found while writing the tests:

1. **The directories are the host's, not the window's.** The plan read
   as though the choice belonged to the window being split. It does not:
   a pane may start in any directory the client was told about on that
   host, so a window whose own panes stand outside the roots offers them
   too.
2. **The first row is always *here*.** Where the client was told no
   directory for the source pane, *here* is drawn as `where it stands`
   with no path and splits without a `dir`. Without it the question
   would have taken away the one answer `+ pane` always had.
3. **`dir` is read as a pointer on the hub**, so `"dir": ""` is
   `bad_input` rather than silently the old behaviour. `null` is as if
   absent.

The second of these made `+ pane` ask in four browser specs that made a
pane from a pane standing outside the roots (90, 98, 105, 134); each now
picks *here*, which is what they always meant.

## Test run

[Run 20261202-140258-4f3e4d2](https://github.com/notmarkopadjen/muxway/issues/376):
327 tests, 0 failed, at `4f3e4d2`, with the three screenshots of the
question — the list under `+ pane`, the pane standing where it was
picked, and the same question inside the add menu.

Two earlier full runs failed and neither was this feature's doing. The
first lost spec 63, which fails the same way on `main` when it is run
alone (a fraction compared against a 0.001 bound), and spec 136 behind
it. The second lost ten specs to two panes left alive in `work:1` after
a kill through the test's control server did not land under load; spec
139 now polls the listing until the panes it made are gone, and asks
again for any that are not, so it cannot be the spec that leaves one.
