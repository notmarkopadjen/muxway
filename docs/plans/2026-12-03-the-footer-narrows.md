# Feature: the footer narrows to the buttons used last week

> Issue [#383](https://github.com/notmarkopadjen/muxway/issues/383). The
> owner, 2026-12-02: the two rows under the input line are too many
> buttons; show only the ones used in the previous week, in one row, the
> program's commands first, then the keys, with a way to show all of
> them. The open questions of the issue were answered on 2026-12-03 and
> are written into the design below.

## 1. Goal

Under the input line the web client draws the **key row** (42 keys) and
the **command row** (up to 29 commands and eight sent lines). Most are
never pressed, and the few that are get lost among the rest.

After this change the footer starts in full, as today, and after one
week shows **one row** holding only the buttons clicked in the last
seven days: the commands of the program in the focused pane first, then
the keys. A `…` at the end of the row brings back both rows in full
until it is closed again, so every button stays one press away, and a
button pressed there is back in the row.

Decided (the owner, 2026-12-03):

- `…` opens the full two rows and they stay until `…` is clicked again.
- The window is a rolling seven days. With nothing in it the footer
  shows everything.
- What was pressed is kept per browser, in local storage: the name of a
  button and when it was last pressed. Nothing goes to the hub.
- Commands are counted per program. A pane with no known program shows
  the keys alone.
- `Esc` and `Enter` stay in the row whatever was pressed.
- One setting turns the narrowing off.
- Web only for now.

Out of scope: the keyboard window (`⌨`), the completions above the
line, keys pressed on a hardware keyboard (none of them is a button of
the footer, none is counted); Android, the glasses and MIDP; sharing
the counts between browsers.

## 2. Design

All of it is in the web client. Nothing new is sent to the hub.

**What is kept.** `web/src/term/used.ts`, new. One value in local
storage, `mx-used`:

```json
{
  "since": 1796256000000,
  "keys": { "Tab": 1796688000000, "C-c": 1796774400000 },
  "commands": {
    "claude": { "/clear": 1796688000000 },
    "shell": { "git status": 1796601600000 }
  }
}
```

- `since` is when this browser first ran a client with the feature. It
  is written once. A browser that already has the client starts its
  week on the day it gets this version: everything is shown until then.
- `keys` and `commands[kind]` map a button's name to the time of its
  **last** press. One time per button is all a rolling window needs, so
  no counts and no history are kept.
- A name is stored only if it is one of `KEYS`, or the `text` of a
  command in the fixed list of that kind (`CLAUDE_COMMANDS`,
  `CODEX_COMMANDS`, `AGY_COMMANDS`, `SHELL_COMMANDS`). The shell row's
  sent lines (the buttons after the bar) are **not** counted and not
  stored here: they are text a person typed. They are reached through
  `…`, where they sit as today.
- Reading is defensive, as `parseOrder` is: anything that is not this
  shape, a name not in the lists, a time that is not a finite number,
  or a value over 16 KiB is dropped; a time in the future (a clock set
  back) counts as now. Entries older than seven days are dropped at
  each write.
- A browser without storage keeps the value for the page's life, so it
  never reaches its week and always shows everything.

**What is shown.** Pure functions in `used.ts`, tested on their own:

- `narrowed(used, row, now)` returns `null` (show everything) when the
  setting is off, when `now - since` is under seven days, or when no
  key and no command of this row's kind was pressed in the window.
  Otherwise it returns `{ commands, keys }`:
  - `commands`: the row's fixed commands pressed in the window, in the
    order of their list.
  - `keys`: the keys pressed in the window plus `Escape` and `Enter`,
    in the order of `KEYS`.
- The window is read when the view opens and when the focused pane's
  program changes. While the view stays open the row only **grows** (a
  press under `…` adds its button): a button never leaves from under
  the pointer because its week ran out at that minute.

**What is drawn.** `web/src/components/InputPanel.tsx` picks one of
three states for `mx-below`:

- **full**: `KeyBar` and `CommandBar` as today, untouched, no `…`.
- **narrowed**: one row, new component `web/src/components/Footer.tsx`
  (class `mx-footrow`, `data-testid="footrow"`): the program's mark,
  its commands, a bar `│`, the keys, then `…`. It scrolls sideways,
  never wraps and has no scrollbar, like the rows it replaces. The
  buttons are the same buttons: same tints by tone and by group, same
  titles, same press flash, same `data-testid`s. With no command in
  the window, or a pane with no known program, the mark and the bar
  are not drawn and the row is the keys.
- **all** (after `…`): both rows in full as today, and `…` lit at the
  end of the key row, titled *show only the buttons used this week*. A
  click closes it. The state is the page's, not stored: a reload
  starts narrowed.

`KeyBar` and `CommandBar` get an optional list of what to draw, so the
narrowed row is built from them and nothing about a button is written
twice. A click records the press (`pressed(kind, name)`) before it does
what it does today. A disabled button (a read-only pane) records
nothing.

The footer's height is part of the view: narrowed, the tiles get one
row more, and `…` gives it back. A writable pane's window follows the
tile as it does when the minimised row appears (§1.4, *size*).

**The setting.** `mx-narrow` in `settings.ts` (`getNarrow`,
`toggleNarrow`, default on), in the help overlay beside *suggest*:
*narrow: on / off*. Off draws both rows in full, always. Presses are
still recorded while it is off, so turning it on has a week to show.

**Signing out** does not empty `mx-used`: it holds no line, no pane
and no host, and emptying it would start the week again at every
sign-in. *forget N sent lines* is about lines and leaves it alone too.

```mermaid
stateDiagram-v2
    full: full · two rows, no …
    narrowed: narrowed · one row, commands │ keys …
    all: all · two rows, … lit
    [*] --> full: first week, setting off, or nothing pressed in the window
    [*] --> narrowed: a week has passed and something was pressed
    narrowed --> all: click …
    all --> narrowed: click …
    all --> all: a press · its button joins the narrowed row
    narrowed --> full: narrow set off
    all --> full: narrow set off
    full --> narrowed: narrow set on, a week passed, something pressed
```

```mermaid
sequenceDiagram
    participant O as owner
    participant F as footer
    participant S as local storage (mx-used)
    participant H as hub
    O->>F: open a pane view
    F->>S: read mx-used
    S-->>F: since, last presses
    F->>F: narrowed(used, row, now)
    F-->>O: one row: commands │ keys …
    O->>F: click …
    F-->>O: both rows in full
    O->>F: click F5
    F->>S: keys.F5 = now (old entries dropped)
    F->>H: POST /v1/panes/<address>/input {key: F5} (as today)
    H-->>F: 204
    O->>F: click …
    F-->>O: one row, F5 in it
```

## 3. Protocol and API changes

None. No new message, endpoint or field; compatible. The buttons send
what they send today, through the same call.

## 4. Security analysis

- An attacker gains nothing over the network: the feature sends
  nothing new and reads nothing new. It only chooses which of the
  client's own fixed buttons are drawn.
- Authorisation: unchanged. A button's press is the token's write on
  that pane, checked by the hub and audit-logged on the host as today.
  A reader's buttons are disabled and record nothing.
- Input crossing a trust boundary: `mx-used` is read back from local
  storage, which a script on the same origin or a person at the
  browser can write. It is only ever used as a **filter** over the
  fixed lists: a stored name that is not in `KEYS` or in the row's own
  list is dropped at parse and can never become a button, so storage
  cannot make the footer send a key or a text the client does not
  already offer. Stored names are compared, never rendered and never
  sent.
- What is kept: the names of the client's own buttons and one time
  each. Never a typed line, a sent line, pane content, an address, a
  host or a token. The sent-line buttons are left out of the counting
  for that reason.
- What it tells someone at the same browser: which footer buttons were
  pressed in the last week and when each was pressed last. That
  survives a sign-out, by the decision above.
- Logging: nothing new, in the client or on the hub.
- Dependencies: none.

## 5. Privacy check

The spec uses the suite's synthetic hosts and panes and seeds
`mx-used` with made-up times; the screenshots are of the test
environment. No real host, person, service or secret.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | Type a line and send it, click a sent-line button, click keys and commands; read `mx-used` | e2e-security | only names from `KEYS` and the fixed lists, each with a number; the typed line appears nowhere in it; no request other than today's input calls was made |
| 2 | `mx-used` seeded with garbage, with a value over 16 KiB, with `__proto__`, and with names not in the lists (a text with markup, a command of another program) dated today | e2e-security | no button exists that the full rows do not have; nothing unknown is drawn or sent; no page error; the footer is full or narrowed by the valid entries alone |
| 3 | A reader's token, `mx-used` seeded eight days old with presses | e2e-security | the narrowed row is drawn, every button disabled; clicks record nothing and send nothing; `…` still opens and closes |
| 4 | `narrowed`: under a week, exactly a week, setting off, nothing in the window, keys only, commands of another kind only, an entry seven days and a minute old, a time in the future | unit | `null` or the lists described in §2; `Escape` and `Enter` always among the keys |
| 5 | The parser: wrong shapes, unknown names, bad times, oversize; pruning at write | unit | dropped as §2 says; the valid rest kept |
| 6 | A fresh browser, a Claude pane | UI | both rows in full, no `…`; a click writes `since` and the press. Screenshot `full` |
| 7 | `mx-used` seeded: `since` eight days ago, `/clear`, `/compact`, `Tab`, `C-c` pressed yesterday, `F5` nine days ago | UI | one row: Claude's mark, `/clear` `/compact`, `│`, `Enter` `Tab` `Escape` `C-c`, `…`; no `F5`; no second row. Screenshot `narrowed` |
| 8 | Click `…`, click `F5`, click `…` | UI | both rows in full with `…` lit; the key reaches the pane; closed, the row has `F5`. Screenshot `show-all` |
| 9 | The same seed, focus a shell pane, then a pane with no known program | UI | the shell: no Claude command, its own pressed commands or the keys alone; the sent lines only under `…`; the other pane: keys and `…`, no mark, no bar. Screenshot `narrowed-shell` |
| 10 | `since` eight days ago and nothing pressed in the window | UI | both rows in full |
| 11 | *narrow* set off in the help overlay, then on | UI | off: both rows in full, no `…`; on: narrowed again; the setting survives a reload |
| 12 | Narrowed row on a phone-sized window | UI | one row, scrolls sideways, does not wrap; `Esc` and `Enter` in it. Screenshot `narrowed-phone` |
| 13 | Specs that use the key row and the command row today (87-commands and the rest) | UI | pass unchanged: a fresh browser is in its first week |

## 7. Documentation

- `docs/ui-guideline.md`: the *key row* and *command row* rows of §1.4
  say what the web does after a week and point to §2; §2 (*Web only*)
  gains the row *the footer narrows*; §1.6's settings row gains
  *narrow* for the web. No key or gesture is added: `…` is a button.
- `docs/features/web-client.md`, *The key bar and the command row*:
  the behaviour in prose, what is kept and where, the setting, both
  diagrams above, the screenshots `narrowed` and `show-all`; the
  security list gains the line about `mx-used`.

## 8. Implementation steps

1. `used.ts`: the parser, `pressed`, `narrowed`, the store and its
   hook, with unit tests.
2. `settings.ts`: `mx-narrow`; the help overlay's *narrow*.
3. `KeyBar` and `CommandBar` take a list; `Footer.tsx`; the three
   states in `InputPanel.tsx`; the styles.
4. Spec `148-narrow.spec.ts`; `make web`.
5. Docs.
6. Review, the touched specs locally, the pre-push check, one PR; the
   run recorded.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
  - `…` is not the last button inside the scrolling row: it sits at the
    row's end outside the scroller, so it stays in place while the row
    scrolls, in the narrowed row and at the end of the full key row
    alike. Its test id is `footmore` (`more` is the header's).
  - Presses older than a week are dropped when the record is read, at
    the client's start, not at each write: a write that pruned would
    take a button out of a row that is being looked at.
  - `since` is written when the client first starts, not at the first
    click, so the week runs from the first visit.
  - A press made after the view read its week joins a narrowed row but
    never narrows a full one: a full footer does not collapse under the
    pointer at the first click of a week.
  - The narrowed row is built from `KeyBar` and `CommandBar` drawn
    inside one scroller (`display: contents`) in `InputPanel.tsx`; no
    `Footer.tsx` was needed.
- [ ] Security rules (AGENTS.md section 2) hold
- [ ] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [ ] Docs and diagrams updated

## Test run

Link to the recorded run: result, commit, logs, screenshots.
