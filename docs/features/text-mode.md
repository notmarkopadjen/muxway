# Text mode

Text mode is the hub's answer for clients too small for JSON and colour: a
feature phone, a pair of glasses, a script with `curl`. Ask for it with
`Accept: text/plain`; these answer in it:

| Endpoint | One line per | Columns, tab-separated |
|---|---|---|
| `GET /v1/hosts` | host | name, `online` or `offline`, the flags that are on joined by `\|` (`sessions`, `close`, `preview`, `repeat`, `ask`, `mail`, `later`, `dir`, `rename`, `brief`, `keys2`) |
| `GET /v1/panes` | pane | address, mode, command, title, kind, unread mail, talk partners joined by `\|`, alias, folder, pending (what waits under a parked pane), pane id, when its harness last ended a turn (`done_at`), the directory's colour by name |
| `GET /v1/panes/{address}` | row of the screen | the text, see below; the `Muxway-Pane` header names the pane that answered |
| `GET /v1/inbox` | waiting pane, oldest first, parked last | address, kind, when, the text, choices joined by `\|`, pending, pane id |
| `GET /v1/events` | event | seq, when, address, kind, text; then `next` and the cursor |
| `GET /v1/panes/{address}/mail` | mail | id, when, from, actor, read at (or 0), the text, `1` when the pane answered it |
| `GET /v1/talk` | message | seq, when, from, to, kind, the text |
| `POST /v1/panes/{address}/alias` | the answer | address, alias |
| `POST /v1/transcribe` | the answer | the text heard, one line |

The details and the examples are in the [protocol](../protocol/v1.md).

## What it does

- Pane listings come one pane per line, tab-separated: address, mode,
  command, title, pending attention, unread mail, talk partners, alias,
  the folder the pane works in (for a writer, under a preview root),
  for a parked pane what waits underneath, so the row can say `zz · !`,
  the pane's id, `%<digits>`, what a client knows the pane by, when its
  harness last ended a turn (empty until one did, and again once it
  works), and last the colour of its directory by name (`cyan`, `none`,
  empty without a directory): the owner's pin, else the formula's. The
  hub says the colour here, because the folder column is rewritten for
  the client's charset and the [formula](colours.md) runs over the
  path's own bytes; a text client hashes nothing and reads no map.
  Columns were added at the end over time, so a client reads the ones it
  knows and ignores the rest; that holds for every text-mode row, the
  hosts' too.
- Hosts come one per line with their state and the features the host's
  agent takes, so a small client offers `+ session`, close, mail or a
  name only where the host allows it, without a probe.
- The inbox comes one waiting pane per line, oldest first: address, kind,
  when, the text, a question's choices joined by `|`, so a feature
  phone can offer them as a numbered menu (see [the inbox](inbox.md)),
  what waits under a parked one, and the pane's id. There is no count row: a client
  counts the rows, or the listing's non-empty `kind` column, which counts
  parked panes with the rest as the inbox does.
- Pane content comes as the last `lines` rows, escape sequences and
  control characters removed, tabs expanded, trailing blanks trimmed,
  rewrapped to `width` columns, one row per line.
- Responses carry an `ETag`; `If-None-Match` gets a `304` when the pane
  has not changed, so polling costs a few bytes.
- A pane read, `200` or `304`, says whose rows these are: the
  `Muxway-Pane` header carries the id of the pane that answered. An
  address is a position, and the host renumbers panes when one closes,
  so a client that opened a pane by its id checks every answer against
  it, the cheap `304` too; when another pane answers, it draws nothing
  of it and lists again to find its own pane at its new address. That is
  how a tile on a feature phone shows its own pane or nothing, as the
  [guideline](../ui-guideline.md) asks of every client.

```mermaid
sequenceDiagram
    participant P as feature phone
    participant H as Hub
    participant A as Host agent
    P->>H: GET /v1/panes, Accept text/plain
    H-->>P: rows ending in …<TAB>pending<TAB>%3<TAB>done_at<TAB>colour
    P->>P: holds the pane as host + %3, at work/0.1
    Note over A: work/0.0 closes, the host renumbers: %3 is now work/0.0
    P->>H: GET /v1/panes/host/work/0.1, If-None-Match
    H->>A: read the pane now at work/0.1
    A-->>H: rows
    H-->>P: 200 or 304, Muxway-Pane: %7
    P->>P: %7 is not %3: draw nothing, list again, follow %3 to work/0.0
```

```mermaid
flowchart LR
    A[agent: pane content] --> S[strip escapes and control characters]
    S --> F{charset}
    F -- utf-8 --> W[wrap to width]
    F -- latin1 / ascii --> T[fold: lines, symbols, letters] --> W
    W --> E[encode, Content-Type names the charset]
```

## Charsets

The smallest phones cannot show Unicode: a 2002 Nokia has no glyph for
`─` and decodes bytes as Latin-1 unless told otherwise, so a rule drawn
by Claude Code arrives as rows of odd glyphs, three bytes per character.
`charset=latin1` or `charset=ascii` makes the hub rewrite the content
before wrapping (and, on the pane list, each pane's command and title), and the answer's `Content-Type` says what was sent:
`text/plain; charset=iso-8859-1` or `charset=us-ascii`. Without the
parameter, or with `charset=utf-8`, nothing changes.

| Characters | Become |
|---|---|
| horizontal lines `─ ━` and dashed variants | `-`; the double line `═` becomes `=` |
| vertical lines `│ ┃ ║` and dashed variants | `\|` |
| corners, tees and crosses | `+` |
| diagonals `╱ ╲ ╳` | `/ \ X` |
| block elements `▀ ▄ █ ░ ▒ ▓` | `#` |
| `❯ › » ▶ ▸ ⏵ ➜ →` | `>`; `‹ « ◀ ←` `<`; `↑` `^`; `↓` `v` |
| bullets `● • ○ ◦ ■ □ ▪ ◆ ★ ☆`, braille spinners, Claude Code's marks `✳ ✻ ✽ ✶ ✢ ✦ ✧` | `*`; its tool-result connector `⎿` `+` |
| `·` | `.`; `…` `...`; `— – ‐ −` `-`; `×` `x`; `✓ ✔` `v`; `✗ ✘ ✖` `x`; `⚠` `!` |
| curly quotes, no-break space | `'`, `"`, a space |
| letters with marks (Latin-1 Supplement, Latin Extended-A) | the base letter; `ß` `ss`, `æ` `ae`, `œ` `oe`, `þ` `th`, `ĳ` `ij` |
| anything else the charset lacks | `?` |

In `latin1` the characters Latin-1 has (`ä`, `é`, `ñ`, `»`, `·`) stay as
they are; only those beyond it are folded. `…` becomes three characters
and `─` one, so folding runs before wrapping and rows still fit `width`.

## Security considerations

The parameter changes how content the token may already read is encoded.
It is matched against three fixed values and refused otherwise with
`400 bad_parameter`, before the agent is asked. Folding maps each
character to a fixed short string, at most three bytes, so a body cannot
grow past three times the agent's cap. Nothing about it is logged.
