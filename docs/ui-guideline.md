# UI guideline: one product on every client

muxway has several clients, and a person moves between them during one
day: the browser at the desk, the phone on the way, the glasses, the
feature phone. They must feel like one product. This page is the single
place that says what every client shows and how, which parts are shared
and which belong to one device, and what to change where when a feature
moves.

**The rule**: a change to anything in the *shared* section is made in
every client that has the feature, in the same change set, with each
repository's docs updated. A change that only one client can make
belongs in that client's section and says why. Before touching a tab
strip, a header, a key binding or a layout in one client, open this page
and the matching table.

Repositories: the web client lives in the core (`web/`); the Android
client in [muxway-android](https://github.com/notmarkopadjen/muxway-android);
the iPhone and Apple Watch client in
[muxway-ios](https://github.com/notmarkopadjen/muxway-ios);
the glasses and MIDP clients in
[muxway-glasses-even](https://github.com/notmarkopadjen/muxway-glasses-even)
and [muxway-midp](https://github.com/notmarkopadjen/muxway-midp). Each
client's `AGENTS.md` points here.

## 1. Shared: what every client shows

### 1.1 Naming a pane

| Where | Content |
|---|---|
| name | what runs in the pane: the command, then what the program says about itself in the title when that adds something (`vim · notes.md`) |
| alias | the owner's name for the pane (`muxway expose --name`, or set from a client, see §1.6 *name the pane*); when set it **is** the name, in bold, with the program's mark, and what the program says about itself follows as the status: `review · fixing the build`, `notes · vim · notes.md` |
| Claude Code | recognised by its command or by the spark it puts first in its title, and never under a known shell's command (`bash`, `zsh`, `fish`, `sh`, `dash`, `ash`, `ksh`, `tcsh`, `csh`): a title outlives the program that wrote it, and a shell Claude has exited to is a shell (iOS since muxway-ios#58; the web follows with #518); named *Claude*, with its mark; the status it writes (the "codename") follows: `Claude · fixing the build` |
| the other AI CLIs | recognised by their command (Codex, Gemini, Antigravity `agy`, OpenCode, Copilot, aider, goose, Amp, Cursor) or their name in the title under an interpreter; named, and Codex and Antigravity have marks of their own (a hexagon, a lifted chevron) wherever Claude's spark shows; the title follows as the status |
| tab | the alias; else the codename alone for Claude Code, else the name |
| folder | the last segment of the directory the pane works in (`cwd`: under a preview root, for a writer, every program), in *italics*, dimmer than the name, after it and before the status; the whole path under the pointer (web) or in the name sheet (Android); nothing when the host gives none. the glasses and MIDP: after the name with a slash in front (`review /muxway · fixing the build`), MIDP on the 2.0 build only |
| place | the tmux address `host/session/window.pane`, dimmed, second to the name; on the web the tile's header keeps it under the pointer, not in the row; the glasses show it in the pane page's state while following |
| status style | the codename, any program status and the folder are set in *italics*, dimmer than the name |

Web: `web/src/term/describe.ts`, `components/PaneTitle.tsx`.
Android: `Lens.name`, `Pane.name`.

### 1.2 The lens

A lens knows one AI coding agent's screen and says what its pane is up
to. Every client names the same harnesses from the pane's command and
title (Claude, Codex, Gemini, Antigravity, OpenCode, Copilot, aider,
goose, Amp, Cursor; the Claude Code lens, which reshapes the screen, is the one
there is) and paints with the same three states and the same marks,
one quiet mark for a turn that ended (done), and one more state that
is the owner's own: later.

| State | When | Glyph | Word | Paint |
|---|---|---|---|---|
| waiting | the listing carries a notification, except an `idle` one while the screen still moves (then: working) | `!` permission, `?` question, `z` idle, `✓` done | the kind | the theme's ink, never a filled ground: a glow of the ink around the tab or header and inside its edges, the pane's name in the theme's brightest ink, the glyph a filled chip (ink ground, background letter) |
| working | a named harness: last event `working`, or the open pane's screen changed in the last 10 s; a change the client caused (first read, its own resize or input) does not count; on start the client reads the hub's recent events | `⟳`: a turning ring, drawn, the same in every font | `working` | plain: the ring and the word carry it (decided by the owner on 2026-11-02; dim before) |
| done | a named harness that neither waits nor works, whose listing carries `done_at`: its turn ended and it was not set to work again (the notice was looked at, a key cleared it; see [features/notifications.md](features/notifications.md#a-turn-that-ended)) | `✓` | `done` | the check in an outlined chip in the **full ink**, never filled, where a waiting pane has its filled chip; nothing else: no glow, no flash, no toast, and the status cards count it under *quiet* (decided by the owner on 2026-12-03) |
| quiet | otherwise | none | none | plain |
| later | the listing carries `later`: the owner parked the pane (see [features/notifications.md](features/notifications.md#later)); whatever waits underneath is shown after the word, dimmed (`☾ later · ! permission`), and never calls: no toast, no pulse, no glow, no flash, no buzz, no banner | `☾`; `zz` where the font has no moon (MIDP, the glasses' own set) | `later` | plain, like quiet; for a writer a parked pane is never a tile, it is the *minimised row*'s (§1.4); where a cell or a reader's tile shows one, the pane's name in its header in italics: the mark and the slant are the only signs |

Selection is never the state's colour, and no tab is bold (decided by the
owner on 2026-12-03: a filled or bold tab among plain ones could not be
read). On the web's strip a tab says three things, each its own way.
**In the view**: a box, its border and its ground (at 34 %) in the
directory's colour (§1.5), the ink where there is none. **Not in the
view**: no box and no ground, the mark and the name only, stepped back
to six tenths. **Waiting**, in the view or not: the glow of the table
above, which never dims, with its edge flashing twice every seven
seconds (not at all with effects off), so a pane that waits outside the
view is the loudest thing on the strip. The focused pane has a bar in
the theme's accent under its tab and along the top of its tile's
header. tmux's own activity flag is not used.

**Talk** is beside the state, not one of them: panes whose listing
carries `talk` (they wrote or mailed to each other in the last ten
minutes, partners of partners included, see
[features/talk.md](features/talk.md)) form a group, drawn as one frame
in the talk hue (§1.5) around their tabs, their tiles and their rows,
like a browser's tab group, with the rows and tabs of a group drawn
together: a group changes where a tab is drawn, never an order the
owner made. A pane whose process has unread [mail](features/mail.md)
carries `✉ n` after its name, in the hue, on a waiting header too. Where there is no colour or no glyph the mark is still
there: the glasses draw a bar (`│`) before a group's rows and the word
`mail n` after the name; the keypad phone an edge column (`[`, `|`,
`]`) at the row's left and `✉ n`, or `M n` in a charset without the
envelope.

Wherever a pane is shown in a cell among others (tiles, the window
view), its header carries the state as its tab does (the glow, the
bright name, the chip), **with the status as the first thing in the
header**, before the mark: the filled chip, the ring, the check, or
the cell's place kept empty so names line up. A **waiting** pane's
cell glows in the theme's ink: a shadow around it, pulsing with
effects on, drawn outside the layout so no neighbour moves or resizes,
its screen's border in the ink and the glow inside its screen's edges
the ink's (38 %, 60 px deep) in place of the directory's. On paper,
which has no glow, the frame is a line of the ink twice as thick.

**Among several tiles, one look says which pane needs the owner**
(decided by the owner on 2026-12-03, from stills of four tiles). The
waiting tile's is the only frame that glows: the focused tile has the
accent's bar and the bold name, a border in the dim ink, and no ring
around its screen. While any tile of the view waits, the others step
back, in three steps: the focused tile not at all; a *done* tile's
screen to eight tenths, its header whole; every other tile's screen to
a half and its header to seven tenths; and every tile that does not
wait takes the tints a working pane has (12 % on the header, 14 % in
the screen). Opacity only, so nothing moves. Nothing is dimmed when
nothing waits, nor with one tile, which is never framed either. With
effects off the steps are the same and nothing pulses. The window
view's cells carry the status cell and the ink inside a waiting
screen; the steps are the tiles' alone.

Web: `web/src/term/lens.ts`, `components/Lens.tsx`. Android:
`protocol/Lens.kt`. Feature pages: core `web-client.md` (The lens),
Android `lenses.md`.

The glasses draw the same states with the glyphs their font has (it
draws no check, no ring and no flag, found on the device on
2026-11-03): `★` for a question and a permission, `√` done, `○` idle,
`◐` and `◑` turned once a second for working, `◌` for a pane with
nothing reported, and `◆` for the inbox where the other clients fly
`⚑`. Glasses `screens.md`.

### 1.3 The pane list

```
── alice-laptop ───────────────────────────── + session · online ──
  work
  ├─ ▦ 0: main · 3 panes · mirror layout ▸
    ▌ ~/src/muxway  [ ] * ⟳ fixing the build   alice-laptop/work/0.0   working
    ▌ ~/src/muxway  [ ]   bash                 alice-laptop/work/0.1
    ▌ ~/src/app     [ ] * claude               alice-laptop/work/0.2   waiting
    │  + pane
  ├─ ▦ 1: logs · 1 pane · mirror layout ▸
    │               [ ]   bash                 alice-laptop/work/1.0

┌─ ! waiting · 1 ───────┐ ┌─ ⟳ working · 1 ────────┐ ┌─ ☾ sleeping · 2 ──────┐
│ ▌ * ? claude  alice-… │ │ ▌ * ⟳ fixing…  alice-… │ │ ▌ * ☾ deploy  alice-… │
└───────────────────────┘ └────────────────────────┘ │   * ☾ · ! logs  bob-… │
                                                     └───────────────────────┘
```

| Element | Shared behaviour |
|---|---|
| grouping | by hub, then by host, host state (`online`, `offline`, `nothing exposed`) on the group's line; offline hosts dimmed. With one hub the hub level is not drawn; with several every hub the client holds a credential for is listed, its name on its own line (`═══ work ═══`), a hub that cannot be reached or is not signed in with the reason beside its name and nothing under it (web: a *sign in* link to that hub's own page). Panes of two hubs never mix inside a host group: a host is listed under the hub it belongs to. The glasses draw a line per online host (`── name · state ──`) and keep offline hosts in the hint; MIDP a line per host (`= name state`) on the 2.0 build |
| row | the directory's mark `▌` in its colour (§1.5; a faint `│` for a pane without a directory), the directory (below), the write mark `*`, the lens glyph, the name, `✉ n` while mail waits, the place, the lens word; the rows of a group of §1.2 kept together, framed (web, Android), behind a bar (glasses) or an edge column (MIDP) |
| directory | **the list is not grouped by directory: every row says its own** (decided by the owner on 2026-12-22, taking back the groups of 2026-12-01 and their first level of 2026-12-17: on a real listing a row under a window said no path while a directory with one pane said it inline, and the owner found that the grouping made no sense). Inside a host the rows stand under their session line and their window row, in the order the listing gives; a window is drawn once, with all its panes and its `+ pane`. After its mark a row carries the directory the pane works in (`cwd` in the listing), shortened as a folder is shortened elsewhere (`~` for the home directory, the last segments when it is long, the whole path under the pointer), drawn in the directory's colour. The directories of a host stand in one column, as wide as its longest and no wider than 36 characters, so the names stand in one column too; on a narrow screen the column holds the last segment only. Two rows of one directory say the same path in the same colour, which is what ties them together. A pane with no directory (a pane you may not write, or one on a host whose agent is older than 2026-12-08 and outside its preview roots) leaves the cell empty and keeps the ink it has; where no pane of a host has one the column is not there. The filter reads the directory, the whole path, with the name and the address, so a path narrows the list to one project. The strip is never grouped either: it stays in the owner's order, and the colour is what ties a tab back to its directory there. Every client draws it, each to its screen. **Web:** as above, with the session line and the window row. **Android, iOS:** no session line or window row, which their lists never drew (the row's place says both); the directory after the `▌`, the last segment on a phone's width (`~/…/muxway`, 14 characters at most) and the last three at 600 dp or wider on Android; the whole path in the name sheet (Android) or the rename sheet (iOS). Android holds the pick on a row's mark and directory; iOS draws the hub's pins and has no pick, and its filter reads the directory. On iOS's paper theme a path whose hue falls under 4.5:1 as text is written in the theme's ink, the mark keeping the hue. **Glasses, MIDP:** no column; the row is the folder element's (`review /muxway · fixing the build`) behind its directory's mark, in the order the list had before the groups (the glasses: what needs the owner first, parked last; MIDP 2.0: as listed), a talk group's rows kept together; a pane with no directory has no mark there, and MIDP 1.0 draws neither folder nor mark |
| colour | a directory's colour is worked out from its path alone (§1.5), so every client paints the same pane the same colour with nothing stored and nothing agreed. The owner may pin a directory's colour by hand (`GET`/`PUT /v1/colours`, one map per hub): the pick is on a row's `▌`, is the directory's and not the row's — it names the path, and every row of that directory takes the pin — and offers the twelve entries by name in their hue, *as the path says*, and *no colour* (the mark then stays, dim, so the pick can be opened again). A client whose hub answers `404` draws the formula's colours and offers no pick |
| open | a tap or click opens the pane alone |
| pick | several panes, up to four, open side by side: Android hold, web `[ ]` box or `space`, the glasses hold then a tap per pane (three at most, their columns); a bar under the list offers *clear* and *open N side by side* (the glasses: two rows); with a pick on, a tap adds or removes |
| status cards | below the list, one card per status of §1.2 that has panes, in the order they are read: **waiting**, **working**, **sleeping** (the panes parked for later) and **quiet** — a pane with a harness that is neither running nor asking, so a plain shell is in no card. A status with no panes has no card, so the row is what is happening and never a fixed legend of four; with no card it is not drawn. The cards read the panes the list shows, on every hub and host, so the filter narrows them as it narrows the list. A card's heading is the status glyph, the word and the count (`! waiting · 3`); under it one row per pane: the directory's `▌` in its colour (§1.5), the write mark, the badge the pane carries (a sleeping pane's with what waits underneath, dimmed), the name as the list names it, and the host. Waiting panes are in the inbox's order (waiting longest first), sleeping ones in the minimised row's (parked longest first), the others as listed. **A click on a card opens its panes as tiles in an even split** — side by side up to three (stacked on a screen taller than wide), a grid from four — and replaces the view; with Shift the panes the desk holds stay and the card's come in after them. Up to eight open either way: a card that would overflow opens the first eight, says so on its heading (`· opens the first 8`) and names the rest in a toast. A click on a row of a card opens that pane alone. The click is a shortcut for a view the owner could have built by hand, and nothing about the view remembers where it came from. The sleeping card wakes what it opens, as every opening of a parked pane does, where the token may (a reader's tiles keep the mark). No key is bound to the cards (decided by the owner on 2026-12-01: `I` already answers *what wants me*). Web only so far |
| `+ pane` | a dim row under a window's panes when one of them is writable: one more pane in that window (beside on a wide pane, below on a tall one). The pane list has no tile, so the row opens the pane view with the *empty tile* alone (§1.4), which asks where the pane starts; a pick opens the new pane alone and leaving without one comes back to the list. On a host that has nothing to ask (see *where*) the row splits at once and opens the new pane |
| where | where a new pane starts, which the *empty tile* (§1.4) asks. The rows, in this order: **here**, where the pane being split stands — its directory when the client was told it, *where it stands* with no path when it was not — so the question never takes the old answer away; the host's other directories, in the order the listing's `activity` gives (the newest first), the parked panes' among them; the directories this client started a pane in lately on that host, which the listing no longer names once their panes are closed; each directory once, fourteen rows at most, *here* among them, the first nine numbered; and last, a little apart, **home**, the home directory of the host's user, drawn as `~  home` and never as a path, because the client is not told where it is. A directory is drawn as a folder: `▌` in its own colour (§1.5), the path shortened as a row's directory is. A pick makes the pane there: `dir` on the split, which the host resolves under its preview roots; `home` for home, which the host's agent finds itself; *here* with no path sends neither. The directories are the **host's**, not the window's, so a pane may start in any of them; they are read from the listing the client holds — the panes of that host it may type into, the only ones whose directory it is told. The last picks are the client's own memory and nobody else's: kept on the device per hub and host, the last fourteen, written only after the host made the pane, read back through the shape the hub asks of a `dir`, forgotten on sign-out and one by one when the host refuses one. A directory is offered only on a host whose `GET /v1/hosts` entry has `cwd`, home only where it has `home`; a host with neither, or with `cwd` alone and nothing but *here*, has nothing to ask and `+ pane` splits at once. Web only for now; the other clients split as they did until their own issues land |
| `+ session` | at the right of the host's line, for a host whose agent allows it (`sessions` in `GET /v1/hosts`; the web also wants a write pattern of `/v1/me` naming the host); asks for a name (web: a one-line form, Android: a dialog) and opens the session's first pane; the hub's answer decides |
| empty host | an online host that lists nothing says `nothing exposed` on its line; under it the web says how to expose from the host (`muxway expose`, the standing mark) and offers `+ session` once more where the agent starts sessions, or says that the agent does not; the other clients show the host line with `+ session` on it and nothing under. A window view of a window that is gone says so and offers the list and `+ session` on the host (web) |
| refresh | re-read every 5 s (web), 15 s (Android), 10 s (the glasses), and at once on any event; MIDP by its *Auto refresh* setting, 10 s by default, since it has no events |
| desk | the view the owner's clients share, kept by the hub (`GET /v1/desk`): a `desk` row at the top of the list opens it (the open panes in their arrangement and the focus, or the window view; the minimised row is the host's marks, see §1.4, and not the desk's); a client that was closed in a view and is started on its list opens the desk at once when it holds panes, a link to a view goes where it points, a client closed on the list starts there; a desk may say `list`: nothing open, written when the last tile is minimised with no other pane awake, and opening nothing (its row reads *desk · the list*); the pane view and the window view write the desk half a second after a change of the tiles, the arrangement, the focus or the tab order, and follow another client's `desk` event within a second, the focus excepted (restored on opening only); **a view in use is not moved**, the way the client touched last keeps a window's size: a key the view handles (the line's typing included) or a press in the tiles marks it used, and another client's desk is not applied within half a minute of the last of them, so the pane being worked in is never taken away under the owner's hands and the view follows again once it is quiet; the web has the `desk` row and `D` on the list and writes and follows as a writer, Android reads and writes the desk the same way, the glasses and MIDP open the desk's focused pane from their lists |

Web adds the tmux tree (session, window) and a button per window that
opens the window view; see §2.

### 1.4 The pane view: strip, tiles, input

```
┌─ muxway ─┐ [⟳ build][! review][logs] [+]   [▦][⊞][↺][▮][⎇][⇗][⊡][≡]  [alice ▾]
┌ header: glyph name · command · mode   word  size   _ × ┐
│ content                                                │
└────────────────────────────────────────────────────────┘
[☾ deploy][☾ · ! hub.log]                  ← the minimised row: the parked panes
[Esc] [Tab][S-Tab][^C][↑][↓]…           [Enter]
$ [exit][htop][claude][codex]…  │ [make test]
> ______________________________ [type] [send]
```

| Element | Shared behaviour |
|---|---|
| back | the brand at the left of the header row returns to the list (web); `‹` (Android) |
| header row | web: one row, the brand, the strip, `+` right after the last tab (see *add menu*), the pane buttons at the right as 32 px squares with a label under the pointer (`▦` `⊞` `↺` `▮` `⎇` `⇗` `⊡` `≡`: the same eight in the pane view and the window view, in that order, a button disabled where its action does not apply rather than left out, so nothing moves under the pointer), and the profile button with the principal's name (*hubs*, *help*, *admin* for an admin, *logout*); nothing in it repeats the pane's name. In a window 960 px wide or narrower the strip and its `+` take a second row of their own, the whole width, under the brand, the counts, the pane buttons and the profile button. On a narrow screen (640 px and under) the pane buttons fold into one `⋯` button that opens a menu with the same entries, and the profile button shows only its caret. Android keeps its own top row: `‹`, the strip, `+` after the last tab, `▦` `⊡` `abc` `⚙` |
| add menu | `+` after the last tab opens a menu, built from the listing the client holds, in this order: **+ pane** (one more pane beside the focused one on its host, where the token may type there: the menu closes and the *empty tile* takes the pane's place and asks where it starts), **+ session** (on the focused pane's host, where its agent starts sessions), a rule, the **minimised** panes (see *minimised row*), a rule, every other readable pane the client is not showing, grouped by hub (with several), host and session in listing order, each as its glyph and name with its place dimmed after it, the place cut with an ellipsis before the name is, the menu never scrolling sideways. The focused pane and the open tiles are not listed. An entry the token or the host does not allow is dimmed with the reason (*read only*, *no sessions here*). A pane picked becomes one more tile, focused; with four tiles the menu's heading says *four open: a pick replaces <focused>* and the pick swaps into the focused tile, as a tab does. `+ pane` and `+ session` ask the hub; a pick asks nothing. Web: `+` key opens it, `Esc` closes; Android: a tap, back closes |
| empty tile | a new pane before it is one. `+ pane` puts a tile into the view at once, where the made pane will stand — one more tile beside the others (below them in a column), or, with the tiles at their cap, in the focused tile's place — and **nothing is made on the host**: the tile is the client's alone, in no route and on no desk, and no other client sees it. Its header says `new pane` and the host, with `×`; in its middle, centred across and down, the rows of *where* (§1.3), the directories scrolling in a short tile and home staying in sight. It takes the focus: the input line is nobody's while it has it, a press on another tile moves the focus and leaves it standing, a press on it takes the focus back. On a host that names its *starters* (the AI CLIs installed on it) the tile says a second thing to the **left** of the rows, **what the pane begins with**: under `start`, a card for a **shell** and one for each AI CLI the clients know (Claude, Codex, Antigravity, Gemini, Copilot, OpenCode), each with its mark, its name and its key; a CLI the host has not got is set back and dead, and says so in its title. **One card is chosen, and stays chosen**: a click on a card chooses it and makes nothing, the client remembers the choice for the next empty tile on any host (the shell until one was made; the shell on a host that has not got the remembered CLI), and every pick of a row starts the pane there with what the chosen card names. In a tile too low or too narrow the cards are a row of small squares over the rows. The tile's ground is an unlit screen: lit in the middle, black toward the corners, with a grid of dots fading out the same way; on paper the dots alone. A pick that the hub answers `rate limited` is tried once more after its two seconds, the tile still saying `starting…`, before the refusal is said. A pick sends the split and the tile becomes that pane; while the host answers the tile says `starting…` and takes no other pick. A refusal (`too many`, `rate limited`, `bad input`) is one line under the rows and the tile stays, so another pick is one key away. `Esc`, `×` and leaving the view take the tile away, and nothing was made; so does the pane it would split going away. One at a time: `+ pane` while one asks gives it the focus. Opened from the pane list or the window view, which have no tile, it stands alone and leaving it goes back there. Web only for now |
| strip | every readable pane in listing order, or on the web in the order the owner dragged them into (kept in the browser; the dragged tabs first, the rest in listing order, a new pane last; the window view keeps the host's order), without the parked panes (§1.2, later), which are the *minimised row*'s until they are woken, named as §1.1 says, painted as §1.2 says, Claude's mark on every Claude pane with the state glyph beside it, the tabs of a group of §1.2 side by side inside one frame in the talk hue, a joining tab drawn next to the group's earliest while the group lasts (the pull is drawn only: the owner's order is never rewritten by it, and the tabs are back in it when the group ends; nothing on the strip moves under a pressed or dragged tab), a tab dragged out let go until the group's next message, air between two frames, `✉ n` after the name while the pane's process has unread mail (web, Android); open tabs bordered, the focused one thick and bold (web: a 4 px bar in the accent under it, the other tabs at seven tenths, a waiting tab never dimmed and its edge flashing twice every seven seconds); a closed tab tapped swaps into the focused tile; tabs keep their width, the strip scrolls sideways and keeps the focused tab in view; on the web the wheel over it moves it and `‹ ›` at its ends appear while there is more than fits; on the web a tab dragged down onto the view lays its pane out as a dragged header does (see *tiles*), so one tile becomes two columns or two rows by a drop on its right or lower part; on the web the strip also takes a tab of the *minimised row* dragged onto it: the pane is woken and its tab stands where the mark showed, with no tile opened, the view, its focus and its arrangement as they were (the window view's strip takes no drag) |
| tiles | one to four panes; a pane that exits leaves the view by itself (the others close up; alone, back to the list); arrangements by count: 2 → row, column; 3 → + main-left, main-top; 4 → + grid; `▦` cycles, and from one tile lays out the strip (§3, *next arrangement*); wide screens start with row, tall with column; splits drag with a 15 % floor; a header dragged onto another tile's middle swaps the two, onto its upper, lower, left or right part splits that tile's place that way with the dragged pane on that side, its old place closing up and every share equal again; on the web a tab from the strip drops the same way, as does a tab of the minimised row (its pane woken by the drop), and a tab of a pane not open takes the tile's place from its middle or comes in as one more tile from its edge (with four open the whole tile is its middle and the pane takes its place); `▦` goes back to the presets; tiles may come from any hosts, sessions and windows; the arrangement is the client's own, except when the tiles are every pane of one window: then they open as the host has it, follow it, and what is changed here moves the panes on the host (needs every pane writable, otherwise they only follow); a header (web: or a tab) dropped on a divider lays the pane across that split; a click on the strip inside a tile's inner edge lays it across the whole view (web); every tile of a group of §1.2 is edged in the talk hue, one thin dimmed line (the strip carries the full frame, the pane keeps the eye), the divider between two of them beside each other painted with the chain at its middle (web, Android), and `L` or the header's chain lays the partner beside the focused tile; tiles never move by themselves (web, see §1.6); a tile shows its own pane or nothing: it knows its pane by id from the listing (`pane_id` in JSON, the last column in text mode), draws no frame of another pane (an address is a position, and the host renumbers panes when one closes; a read's `Muxway-Pane` header says which pane answered, so a frame of another pane is never drawn), follows its pane to its new address when the host renumbers it, and closes when the pane is gone; while it has nothing of its own to draw, the web shows a short CRT warm-up in the theme's ink in the box (blank with effects off), never a borrowed screen or a spinner (web, Android; the glasses and MIDP start blank) |
| header | painted like its tab, the status first (§1.2: the chip of a waiting pane, the ring of a working one, the check of a turn that ended, else its place kept): then the mark, the name (the alias, else as §1.1), the folder in italics, the status in italics, `read-only` when the token cannot write (nothing for write), the chain when the pane is in a group (web; a click lays the partner beside) and `✉ n` while its process has unread mail, the state's word (its glyph is at the header's start), the notice's text only for a question or a permission; a header too narrow gives up the notice's text first, then the word, then the folder and the status, and never the status cell or the name (the glasses: as the first line under the title, `read-only` in the state), then `_` (minimise, see *minimised row*: it parks the pane, so it is disabled with the reason on a read-only pane and on a host whose agent does not park) and `×`; the address, the size, the mode and, for a named pane, the program's own name live in the tooltip on the name (web) or in the name sheet a tap on the name opens (Android), the size also beside *held* and *sync*; the focused tile has the bold name and the accent bar along its header's top, matching its tab's, and among several tiles no frame of its own (§1.2: the frame that glows is a waiting tile's); on the web the header is a 36 px row (twice a line) and carries, at its right before `×`, the count of the repository's changes for a writable pane of a host with preview roots (`⎇ +3 ~5 −1`, `⎇ ✓` when clean, nothing outside a repository; asked every ten seconds), a click on which opens the changes window. Controls live in the header row (web) or the top row (Android), not in tile headers: `▦` arrangement, `⊞` equal shares, `↺` the host's layout (web: the window view's, disabled here), `▮` direct typing, `⎇` changes, `⇗` share (web; §1.6), `⊡` zoom, `≡` go to; on the web a button is disabled where its action does not apply (one tile: `⊞`, and `▦` only when the strip holds no other pane to lay out; the tiles being every pane of one window with a pane the token cannot write: `▦` `⊞`; the pane view: `↺`; a read-only pane: `▮` `⎇` `⇗`; a host without preview roots: `⎇`), never left out; a tile whose pane the principal shared carries `⇗ n`, dim, before the changes count (web), a click on which opens the share window; on a narrow web screen (640 px and under) they fold into one `⋯` button whose menu has the same entries |
| minimised row | the panes parked for later (§1.2), read from the listing like the strip: every parked pane the client lists and is not showing as a tile, oldest parking first (`later_at`, then address), each as a tab right above the key row with `☾`, the name and what waits underneath dimmed (`☾ · !`), painted from the listing (no reads of its own). `_` on a tile's header parks the pane: the tile leaves the arrangement and its tab the strip for the row; so does a pane parked from any other client, the inbox, a script or the MCP tool, and a tile whose pane another client parked goes the same way. The mark is the pane's, not its address's: a parked pane the host renumbers onto an address a tile held closes no tile and is not woken, and no tile is judged by another pane's mark. A tap or click on a row's tab wakes the pane and brings it back as a tile, focused (with four open it takes the focused tile's place); on the web a row's tab also drags into the view as a tab of the strip does (see *tiles*): the drop wakes the pane and places it in one action, the middle of a tile giving it that tile's place, an edge bringing it in beside, a divider laying it across; a drop nothing takes, or one refused, leaves it parked, and a tab the token cannot wake does not drag; dropped on the strip instead, it is woken and becomes a tab there and no tile (see *strip*); the other way, on the web the row takes a tab of the strip or a tile's header dragged onto it and parks that pane, exactly as `_` does (a waiting pane too, with no question; the last tile as `_` on the last tile), its tab joining the row last, the row being oldest parking first: while such a drag is on, the row is drawn as the target (`☾ park for later`), also when it is empty, laid over the lower edge of the tiles so that nothing moves under the pointer, and it is no target for a pane the token cannot park; the add menu lists the row under **minimised** and a pick does the same; a parked pane opened from the list, the inbox or a link is woken as it opens. The last tile minimises too: the next awake pane of the strip takes the tile (the one *next* would show), or, with none awake, the client goes back to the list, the desk saying `list`. The row is not drawn while it is empty. It is the host's mark, so every client shows the same row with nothing kept in the desk, and it survives a reload and a restart with the pane; a parked pane's window keeps the size it was given, as a closed tile's does. Minimising is a write (§1.6): a reader sees the row and cannot move a pane into or out of it |
| size | **A writable pane always follows the box it is drawn in.** There is no fit to turn on or off: the client sizes the host to the cells its box holds at the person's chosen font, and a pane the token cannot write is drawn scaled instead, since nothing may size it. **One size per window:** a window is sized once, never pane by pane. Open tiles that are every pane of one tmux window fit the window as one, with the arrangement as its layout, as the window view does, so each pane is its tile; the layout is exact, each pane as many cells as its tile's screen holds, so no pane is given rows its tile cannot show: the tiles of a stack lose a header each, and a tile across from them keeps that much spare. Where only some of a window's panes are open as tiles (two or more), the window is fitted as one too, when every pane of it is writable: the open panes laid out as the tiles are, exact, and the panes not open first in the places of the other windows' tiles at those tiles' cells (a place left empty would close up, and a tile alone in its row would set the width of the row across from it, squeezing that row), the rest in a stack at the right, 20 columns wide, so the host shows a window shaped for the tiles and no tile is held; the arrangement stays on the host when the view is left, as one of a whole window does. **Every window of the view is fitted this way, not only one:** tiles of two windows, two each, lay out both. The window with the most tiles (the first tile's on a tie) is the one whose layout the tiles also follow back from the host. **A tile alone of its window** — the only open one of that window, whether or not other tiles are open beside it — fits its *window* with the pane zoomed over its siblings (tmux's own zoom), so no neighbour is squeezed, nothing is held and the window is never grown for a pane the view does not show. A zoom moves no pane, so this holds where a sibling may not be written, which laying the window out cannot. Where a pane of the window is not writable (and on Android), each tile sizes its own pane, and the host sorts the neighbours out: **the window is what the asks of its panes need**, never what an earlier fit left behind, so the panes nobody asked for give and take, the window grows only where the asks and the floor leave no room, and three tiles of one window settle instead of walking it outward. A tile whose size the host would not give says *held* in its header and is drawn scaled to its box until its box changes. *Held* is the **host's own word** (`held` on the resize answer), or, with an agent that does not send it, a size that came back other than the one asked, or a later fit of a tile sharing the axis that moved the pane after it; only the answer to the size asked last may say it (an answer a newer ask overtook is dropped, or a tile would stay held on a size the host did give), and **an ask still in flight is never held**, however long the answer takes: a slow host or a hub that was away is nobody holding the window, and that tile waits, drawn at the chosen font, saying *sync* once the pane is on its way. **A tile is never drawn below half the chosen font**: a pane too big for its box at that size is drawn at it and what does not fit is clipped, which the size in the header says in its tooltip (*wider than the tile*). Where the tiles of a window could have been fitted as one and were not, the header's *held* says why (a pane of the window is read-only, so its panes cannot be laid out as the tiles are); the chosen font is part of the measurement, so changing it fits every pane shown again, the same box holding other columns and rows at it; when another client sized the window (the listing's `sized_by`), the header says *held by <token> · <client>*, and **the client touched last wins**: the host keeps what each client last asked a window to be and puts it back when a command from that client lands there (typing, a key, a click), so nothing need be sent; the tile focused or the view opened sends that client's size once more, at most once every two seconds. A client nobody touches keeps still, and a client that has never sized the window moves nothing however much it is used. Each client sends its own label with its size (web: the browser's family; Android: the device's model). A tile whose size is in flight says *sync* until the pane is at size (web). The focus plays no part in the sizing itself: moving it sends nothing. **A window keeps the size the view gave it**: leaving the view, closing the tab or signing out hands nothing back, so a session carries the size it is being shown at and coming back finds it as it was. `fit: auto` on the protocol gives a window back to tmux; no client sends it. A pane left for another in the view stays at size and is not sent again when it comes back at that size; a pane zoomed here is sent all the same when its tiles come back, since the listing may not have seen the zoom yet |
| input | a text line and one key row for the focused tile; `Esc` pinned left and `Enter` right on a phone; *type* sends text, *send* sends text then Enter; read-only panes show `read-only` and no way to type. The line is a small editor: text wraps and the field grows upward, to six rows, then scrolls inside; Enter (web) or the keyboard's send key (Android) sends, Shift+Enter starts a new line; a text with several lines reaches the pane as one paste, bracketed when the program asked; a text longer than the 4096 bytes one request takes goes in pieces, one request after another, each cut after the last newline that fits, and so does a paste while typing direct. While the first word is typed, and nothing follows it, a list above the line offers the agent's slash commands (Claude Code's, Codex's, Antigravity's) or a shell's starters, each AI starter with its mark, and the lines sent before; any word two letters in is also completed from the words on the pane's screen, newest first, after the commands and marked `⇥`; eight at most, never anything from another pane or the hub; the web picks with `↑` `↓`, takes with `Tab` or a click, closes with `Esc` and sends a highlighted command with Enter (a screen word is only taken, Enter sends the line as typed), Android offers a row and takes with a tap. **Microphone**: when the hub has a transcriber (`GET /v1/transcribe` is 204, asked once per sign-in) and the focused pane is writable, a `◉` button sits between the field and *send*; without a transcriber, or on a read-only pane, there is nothing. A press opens the mic and the field's place shows a level meter in block characters and the seconds; `■`, a press on the meter, or sixty seconds stops the clip, which goes to the hub as a WAV and comes back as words on the line, after a space when something is typed there, with the caret at the end and the line focused: nothing is sent until Enter. `✕` (cancel), in the place of `⏎`, or `Esc` drops the clip. The mic is closed the moment recording stops. Refusals are toasts: `microphone refused`, `no microphone`, `too short`, `one clip every five seconds`, `transcriber unavailable` **Files**: where the host's agent has an inbox (`GET /v1/panes/{address}/files` is 204) and the pane is writable, `⇪` sits beside the microphone; a file picked, pasted or dropped goes to the host and its path lands on the line with a space after it, focused, unsent; while it goes the line reads `⇪ name · size…` **Icons**: right of the line, in this order, `⌨` keyboard, `⇪` files (where there is an inbox), `◉` microphone (where there is a transcriber), `⏎` send; square buttons of one size, titled. **Keyboard**: `⌨` opens a window over the view for the focused pane (its title names the pane and follows the focus), with a big terminal board of the old kind and no brand: F1–F24 in two rows (F13–F24 go as Shift+F1–F12), the main block with every printable ASCII key and its shifted legend, both Shifts, Ctrls and Alts, Caps Lock, the navigation keys, the arrows in an inverted T, a keypad with Num Lock, and a column of command keys (*Attn* `C-c`, *Clr* `C-l`, *EOF* `C-d`, *Susp* `C-z`, *Kill* `C-u`, *Word* `C-w`, *Home* `C-a`, *End* `C-e`, *Rev* `C-r`, *Back* Shift+Tab). A click sends at once; Shift, Ctrl and Alt latch for the next key and a double click locks them; a cap lights when pressed and shakes when refused. Keys a terminal cannot carry (Super, Fn, Print Screen, media keys) are not drawn; Ctrl or Alt with `;` is dimmed; on a host whose agent lists no `keys: 2`, the keys only the grammar has are dimmed. The window drags by its bar and folds to it (web); on a phone it takes the bottom of the screen. Read-only panes: the icon is off |
| refusals | a request the hub refuses is a toast with its code (`read_only`, `not_found`, `hub unreachable`), bottom right, gone after a while or on a click; a rate limit (`rate_limited`, a burst of keys or clicks too fast for the hub) is not: the web flashes the whole page's edge red-orange once per burst, slowly and mildly, with the CRT's scanlines and a faint flicker (a plain fade with effects off), covering nothing; Android says it on the status line |
| key row | one row, scrolling sideways, never wrapping, no scrollbar; keys tinted by group, discreetly (border and ground, never the ink): editing, direction, control, function. Web: after a week the row is narrowed to the keys pressed and joined with the command row (§2, *the footer narrows*) |
| command row | one row under the key row, scrolling sideways, never wrapping, no scrollbar, tinted by tone the same way (danger red, start green, info blue, the rest amber), for the program in the focused pane. Claude Code (the lens decides): `/clear` `/exit` `/compact` `/rename` `/model` `/resume` `/usage` `/context` `/help` and fifteen more of its slash commands (`web/src/term/commands.ts`), marked with Claude's spark. A shell (`bash`, `zsh`, `fish`, `sh`, …): `exit` `htop` `claude` `claude -c` `codex` `gemini` `git status` `ls` `clear` and the git, make, npm, docker and tmux starters beside them, marked `$`, then after a bar the last eight lines sent to a shell from this client, newest first. A button sends its command then Enter; `/rename` fills the input line and waits. Any other program: no row. A read-only pane cannot use it. Web: after a week the row is narrowed to the commands pressed and joined with the key row (§2, *the footer narrows*) |
| status bar | the bottom line (web): `● hub`, or `○ hub unreachable, retrying` while the hub does not answer (also with no network, when the installed app's worker opened the shell from the device); the hints `? help · t theme · / filter`, or the direct-typing line; `new version · reload` while a new build of the client waits, a click reloads with it. Android: the status line of the view |
| mouse | a tap or click on a pane whose program asked for the mouse is a left click at that cell; otherwise it only focuses. The same program gets the wheel: a notch per row of travel (web: the wheel; Android: a vertical drag), the notches of one movement gathered into one `wheelup` / `wheeldown` request with a `count` (50 at most) at the cell under the pointer, the next movement's waiting for it, so a long scroll is a few requests and the program keeps up with the hand. A pane without the mouse scrolls in the client, through the history the hub sent |
| links | a web address in a pane's text, `http` or `https` and nothing else, is a link: underlined dotted, in the colours the pane gave it; a program may name the address itself (OSC 8, as Claude Code does for a work item or a file): the label is the link, the address shows on hover, and the same schemes and nothing else; a click (web) or a tap (Android) opens it in the browser in a new tab and sends nothing to the host, mouse mode or not; the punctuation after it stays text, a bracket it opened stays in; an address wrapped onto a second row opens up to the row's end; a path of the host's inbox (`…/20261025-102235-56fwge.png`) is a link too, and on a host with preview roots any path with a slash or from `~` ending in a shown extension, in a writable pane: the file opens in a window over the page (web) or a sheet (Android) with its size and a download, text as text, an image as itself, a PDF framed; the host serves an inbox file by name only and a path only from under its roots |
| names | in a writable shell pane (by its program: `bash`, `zsh`, `fish`, `sh` and their kind) on a host with preview roots, every name of an entry of the pane's current directory that appears on the screen, after `ls`, `tree`, `git status` or in prose, set off by the row's edge, blank space, a bar, a quote or a bracket, is a link, shown under the pointer only; only a name the host listed, never a word a program made up, and never an entry that is neither a directory nor a file; the link's title says what a click types; a web address, a program's link, an inbox file and a path with a slash come first where they overlap. Off by the setting *names* |
| suggestion | while a writable shell pane is typed into, direct or on the input line, the rest of a known line is drawn dim after the cursor: a line this browser sent before (kept per browser, never a line that looks like a secret, emptied by *forget* and by signing out), a command the screen shows was typed at a prompt, a starter of the command row, or after a command that takes a file a name of the pane's directory (a directory with its slash); only where the screen's cursor row confirms the typed part, never with text right of the cursor, never for a program that is no shell, never from the hub or another pane; accepted whole by Right, a word by Ctrl+Right, ignored by every other key, never sent by Enter. Off by the setting *suggest* |
| reading | the focused pane every second, the others every two (web); Android every 2 s and 4 s by its *every* setting; the glasses the open pane every 3 s by their *follow* setting; MIDP by *Auto refresh*, 10 s by default, over GPRS. The minimised row is painted from the listing, like the strip: its panes are not read. A key the client sent is echoed from the input's own answer (`?read=1`, the screen comes back with it) the moment it is in, in every view that shows the pane; the next scheduled read follows as usual (web; the other clients may take it up the same way) |

Web: `web/src/pages/Pane.tsx`, `term/tiles.ts`, `term/commands.ts`,
`term/complete.ts`, `components/InputPanel.tsx`, `components/CommandBar.tsx`. Android: `ui/ViewScreen.kt`, `Layout`,
`protocol/Commands.kt`. Feature pages: core `web-client.md`
(Tiles), Android `pane-view.md`.

### 1.5 Look

Tokens are shared; the values are in the core at
`web/src/styles/tokens.css` and mirrored in Android's `ui/Theme.kt`.

| Token | Amber | Green | Paper | Blue |
|---|---|---|---|---|
| background | `#0a0603` | `#050806` | `#f1ead8` | `#123a8c` |
| panel | `#140b05` | `#0a120c` | `#e8dfc8` | `#1a4aa6` |
| ink | `#ffb000` | `#39ff14` | `#1f2a1f` | `#e6eeff` |
| dim · faint | `#a06c00` · `#4a3200` | `#1f8f14` · `#0f4a0c` | `#5a6a5a` · `#b9b39f` | `#a9c1f0` · `#4a6cb8` |
| attention · alert | the ink, as a glow · `#ff3b3b` | the ink, as a glow · `#ff3b3b` | the ink, as a glow · `#a3161b` | the ink, as a glow · `#ff8f8f` |
| bright (a waiting pane's name) | `#fff3c4` | `#e9ffe0` | `#000000` | `#ffffff` |
| Claude | `#d97757` | same | same | same |
| talk | `#ff5c3a` | `#ff6b5e` | `#b4301e` | `#ff8a70` |

Amber is the default on every client (the owner prefers it for the
eyes); the web cycles amber, green, paper with `t`. The browser tab's
icon is drawn in the theme's colours: `icon.svg` is the amber one,
`icon-green.svg` and `icon-paper.svg` the others.
**Blue** is the fourth set (added by the owner on 2026-12-07), for a
client whose device draws its own chrome in blue, as a Symbian-era
phone does its title and soft key bars: a flat deep-blue ground and a
pale ink, about 9:1, and no gradient, so the app reads as part of the
phone it runs on rather than as a black window between two blue bars.
It is a choice like green and paper, never the default. The Java ME
client has it today (its canvas takes the background and the ink, and
the dark set of the directory hues); the web and Android do not, and
`tokens.css` gains the column when a client there takes it.

**On Apple's platforms the system says where; the app draws what**
(decided by the owner on 2026-12-06, look D2, picked from screenshots
of a prototype). Every bar of the iOS client is its own, drawn retro:
square cells in the theme's ink, a glyph, a caps label under a
section's glyph, the selected cell inverted, a count as `[2]`. Each
stands on the edge the system reports for its own bars (a column at the
trailing side on iPhone Duo's outer display and in inner landscape, a
row elsewhere), never where the app guesses from a device name or a
pose. What the system's bars would have given, the app's owe: the back
swipe, VoiceOver labels and values, Dynamic Type, 44 pt targets, a
pressed state, Increase Contrast, Reduce Motion. Sheets, menus,
alerts, the keyboard and the status bar stay the system's. The themes
are amber (the default), green and paper, a setting as elsewhere, with
this table's values.

**Dim text on iOS is lifted** to meet the 4.5:1 Apple asks: the table's
`dim` is 4.46:1 on amber's background and 4.34:1 on paper's panel, so
iOS draws dim *text* in the same hue lifted just over the line
(`#a87100` in amber, `#566656` on paper; green's `dim` passes as it is)
and keeps the table's `dim` for rules and marks. With Increase Contrast
dim text takes the ink. The lift is iOS's own: the other clients keep
the table's `dim`, until a client there finds it short too.
No theme has a second hue for states: a waiting pane is the theme's own
ink, as a glow and a brighter name (inverted until 2026-12-03), working
and quiet are plain (decided by the owner
on 2026-10-25, the working dim dropped on 2026-11-02: the ring says it). The alert colour is for errors only; the key and command
rows keep their group tints.

**The watch is the exception** (decided by the owner on 2026-10-25): its
face, its complications and its app draw a waiting pane in an attention
hue — `#ffd36b` in amber, `#ffb000` in green, `#9a5b00` on paper — and
not inverted. A watch face is always on, where a filled ink bar is
burn-in and battery, and a complication is drawn by whatever face it sits
in, which muxway does not own and which honours no inversion of ours. The
glyph carries the state there; the hue follows it. On Apple Watch a
complication is drawn by whatever face holds it, in the face's tint, so
there the meaning is in the glyph and the word alone, never in a
colour. Working stays dim and
quiet plain, so the three states stay apart. The exception is the watch's
alone: every screen that is looked at on purpose inverts.

**Code is the other exception** (decided by the owner on 2026-10-30):
in a file shown over the pane and in a fenced block of rendered
Markdown, strings, numbers, keywords and names each carry a hue of
their own, per theme, and glow in it; comments and punctuation stay the
dim ink, keywords bold as well. The hues are the key rows' tints
(amber: strings pale green `#a8e6a0`, numbers cyan `#3ad6ff`, keywords
orange `#ff7a1a`, names violet `#c68cff`; green: strings yellow
`#ffd36b`, the rest the same; paper: `#0b5d1e`, `#0b4f8a`, `#9a5b00`,
`#5b2d8a`, no glow). The screen's filters lie over the window as over
everything. Nothing else on a page is coloured by the hue.

**Talk is the third exception** (decided by the owner on 2026-10-31,
"reddish but in theme", and on 2026-11-01, "grouped in one border, like
a group in Chrome tabs"): panes that talked lately (typed talk within
ten minutes, mail within a day, the mail's own lifetime) are framed as one
group in the talk hue, a red that leans toward each theme's ink and
stays apart from the alert red, which keeps meaning an error. It is a
relation between panes, not a state of one, which a glyph alone cannot
draw across a divider: the frame around a group's tabs, tiles and rows,
the chain on the header and the divider, the mail counts, the messages
window's names and the count beside the brand carry it, and nothing
else does. No message is a notification: nothing pops up for one.

**The directory is the fourth exception** (decided by the owner on
2026-12-01 and 2026-12-02): a pane takes a colour from the directory it
runs in, so several agent sessions tell themselves apart at a glance.
The colour is worked out from the path alone, by this formula, and
nothing is stored for it — two clients that never met agree:

```
colour(path):
    p = path with one trailing "/" removed, unless p is "/"
    h = FNV-1a, 32-bit, over the UTF-8 bytes of p
    entry = TABLE[h mod 12]
```

FNV-1a, 32 bit: `h = 2166136261`; for each byte `b`: `h ^= b`,
`h = (h * 16777619) mod 2^32`. Nothing else is normalised: no case
folding, no `~` expansion, no symbolic link resolved. The path is the
listing's `cwd` as it stands.

| # | Name | Amber and green | Paper |
|---|---|---|---|
| 0 | `gold` | `#ffc247` | `#8a6b00` |
| 1 | `lemon` | `#e8e24a` | `#6f6a00` |
| 2 | `lime` | `#9ee04a` | `#4e7a12` |
| 3 | `green` | `#4ad07a` | `#0b5d2a` |
| 4 | `mint` | `#3fd6b0` | `#0a5f55` |
| 5 | `cyan` | `#3ad6ff` | `#0b5f73` |
| 6 | `azure` | `#4aa8ff` | `#0b4f8a` |
| 7 | `blue` | `#7a8cff` | `#33408f` |
| 8 | `violet` | `#b07aff` | `#5b2d8a` |
| 9 | `magenta` | `#e36bd8` | `#8a2a7a` |
| 10 | `pink` | `#ff7ab0` | `#9a2a55` |
| 11 | `tan` | `#c8a06a` | `#6b4f1f` |

The two dark themes share one set: both are a bright ink on near-black.
Paper takes the dark set of the same hues, at the contrast the rest of
the page keeps. The band from red to red-orange is left out on purpose:
the talk hue means two panes chained and the alert red means an error,
and neither may be read as a directory; no entry is a theme's own ink
either, so *no colour* stays legible as itself.

Worked examples, which every client's tests check:

| Path | FNV-1a | `mod 12` | Entry |
|---|---|---|---|
| `/home/alice/src/muxway` | `0x97146dcd` | 5 | `cyan` |
| `/home/alice/src/muxway/web` | `0xb9a82070` | 8 | `violet` |
| `/home/alice/src/app` | `0x6d61a597` | 3 | `green` |
| `/home/alice` | `0x9b3a5b7a` | 6 | `azure` |
| `/` | `0x2a0c975e` | 2 | `lime` |
| `/srv/www` | `0x3128c48f` | 11 | `tan` |
| `/home/bob/notes` | `0x6312890b` | 7 | `blue` |

The colour is drawn as tinted **ink**, never the only sign of
anything: a pane list row's `▌` and the directory after it, both
before the row's write mark, a `▌` before a tab's name and before a parked
chip's, and the left edge of a tile header and of a window view's cell
header as a rule two pixels wide. It is not a block of ground, with one
exception: a tile and a window view's cell also carry it as a tint on
the header's ground (the colour at 34 %, with a line of it under the
header) and as a glow inside the
screen's edges (an inner shadow of the colour, 35 px deep, 30 % at the
edge and fading to nothing), so the middle of the screen is the theme's
ground and a program's own colours are as they are; a tab of a pane in
the view carries the same ground (§1.2). A waiting header keeps its
tint under the state's glow, and a working pane steps back, to 12 % on
the header and 14 % in the screen, so what waits is what the eye finds
(web; Android follows in
its own repository). The lens glyph and word, the talk frame and the
alert are untouched; a talk
frame and a colour mark sit on one row without fighting, the frame being
the border and the mark a glyph inside it. A pane with no directory
keeps the ink it has. The glasses, which have no colour, show the
entry's letter (`a`…`l`) where a hue would be and read no pins. MIDP
draws the table's hue on its 2.0 build and the letter on its 1.0
build, pins included, from the colour the hub names in the text
listing's last column: a text client does not work the colour out,
since its directory column is rewritten for its charset (decided by
the owner on 2026-12-05). The owner may pin a directory's colour
by hand, or take its colour away (`none`); the map is the hub's, one per
hub, and follows the person to every client (§1.3).

Pixel font (Press Start 2P) for the brand and panel titles, monospace
for everything else. Effects, on by default and off by a setting: glow,
scanlines, vignette, power-on, pulsing marks, inverted selection, and on
the web every move of the tiles drawn as a CRT change (a tile that
moves slides with a retrace, one that leaves switches off to a line, one
that comes powers on, the zoomed tile switches off, travels and opens
where it lands; the window view's cells the same). A tile waiting for the
host to give its size says *sync* in its header, its last picture a
little dim with a band rolling down it; off, the word alone. Sharp
corners, box drawing, no gradients.

### 1.6 Actions and their triggers

The same action on every client, triggered the way the device does it.
The iOS column is filled as the client's features land: `— (not yet)`
is a feature it has still to build, `—` one it does not take.

| Action | Web key | Android | iOS | Glasses / MIDP |
|---|---|---|---|---|
| back to the list | `Esc`, the brand | `‹`, system back | `<` in the bar, the swipe from the leading edge; with the list beside the view (regular width, not full screen) there is no back | back |
| open the selected pane | `Enter` | tap | tap | select |
| open a status card (§1.3): its panes as tiles in an even split, the first eight of a bigger one; adding them to the desk's panes instead; one of its rows alone | click on the card; `Shift`+click; click on the row. No key | — (not yet) | — (not yet) | — (not yet) |
| pick several | `space`, `[ ]`; Shift+click a tab opens it beside | hold; a tab held and let go in place (the drag's long press without a move), or dragged and let go where nothing takes it, opens its menu, *open beside* first | `[]` in the list's bar, then *open N side by side*, four at most; a row, a tab or a header held: *open beside* | glasses: hold, then a tap per pane, three at most, *open N side by side* and *clear* as rows under the list; MIDP: — |
| name the pane: the focused pane's alias, `a-z 0-9 -` up to 32, shown first everywhere and an address for agents (`host/@name`); `Enter` saves, `Esc` leaves it, empty takes the name away; needs a write grant and a host that names (`hosts[].rename`); `POST /v1/panes/{address}/alias` | `N`; a second click on its tab or its header name between half a second and three after the click that focused it (a double-click still zooms) | a tap on the focused pane's tab, or on the name in its header, opens the name sheet (the program and its status, the address, the size, the mode, the folder's path, the field); *name* or Enter saves, *clear* takes the name away, *cancel* or back leaves it | *rename* in the pane menu (a row, a tab or a header held) or `n` in the bar's `..`: the name sheet; empty takes the name away | — (both show the alias as the name; MIDP reads it from the text listing's `alias` column) |
| next / previous pane: the tile, or with one tile open the strip's neighbour shown in it, coming round at either end | `]` / `[`; `Ctrl+]` / `Ctrl+[` (`Cmd+]` / `Cmd+[` as well, for a Mac) from anywhere, the line, direct typing and the window view included, direct typing staying on so the next pane is typed into at once; the chords never reach the pane, the keys themselves come from the virtual keyboard; with one tile open the parked panes (§1.2, later) are not on the way, being the *minimised row*'s and not the strip's, as on Android | tap the tile, swipe; the swipe passes no parked pane (§1.2, later), which is the row's | tap a tab, swipe across the tiles; `Ctrl+]` / `Ctrl+[` on a hardware keyboard; *Next pane* / *Previous pane* in the bar's menu, no cell in the bar | glasses: the scroll moves between the columns; on a single pane the menu's *next pane* / *previous pane*, parked panes skipped; MIDP: D-pad left / right (the 2.0 build; the 1.0 build where the bytes allow) |
| move the strip | wheel over it, `‹ ›` | drag | drag | — |
| reorder the strip: a tab to another place, kept across reloads | drag a tab along the strip (a mark shows where it lands; the mark shows for a tab of the minimised row too, see *wake into the strip*); `}` / `{` move the focused pane's tab one place right / left along the strip as it is drawn | — | — | — |
| scroll a program that has the mouse | wheel over it | drag | — (not yet) | — |
| copy a block of the screen (a bar's rows, a bullet and its rows, a result), without its markers | hover it, click `⧉` at its first row | long press | — (not yet) | — |
| type into the pane: with a fine pointer a click on the screen turns direct typing on; a tap on the row its program waits on (the cursor's row) focuses the line | click (direct typing), tap (the line) | tap | tap the line; a tap on a tile focuses it, and is a click where the program has the mouse | — |
| direct typing: every key to the focused pane as pressed, `Esc` included, but `Ctrl+V` and `Shift+Insert`, which paste as in a terminal (text to the pane, a file to the inbox), and `Ctrl+]` / `Ctrl+[` (or `Cmd` for `Ctrl`), which go to the next / previous pane; the prompt shows `▮`, the status bar says so, the cursor is drawn as a block; a read-only tile focused ends it | `i`, a click on the tile (the window view: on the cell), `▮`; `Shift+Esc`, a click on the line or `▮` leaves | a hardware keyboard with the *hardware keyboard* setting on, while the line is not focused (the status line says `direct`); a tap on the line leaves, back from the line returns | — (not yet) | — |
| next arrangement; with one tile, the strip laid out: its panes open as tiles (the parked ones of §1.2 stay in the minimised row and are not woken), the pane shown focused, in the arrangement the view last had for that many tiles, else an even one (a grid from four, below that a row on a wide screen and a column on a tall one); with more than eight in the strip, the eight along it from the pane shown, coming round past the end, the rest staying tabs | `l`, `▦` | `▦` | `▦` in the bar's menu; with one tile — (not yet) | — |
| equal shares in every split (the host follows for one window's tiles) | `=`, `⊞` | `▦` held | *equal shares* `=` in the bar's menu | — |
| close the pane on its host, asking on the header (`y` / `n`; `close the pane on <host>?`, or `end session <session> on <host>?` for the last pane of its session), where the agent allows it and the pane is writable; elsewhere close the tile | `x`, `×` | `×`, the same two questions | `×` in the bar's `..`, through the system's confirmation (*close pane on host*, *end session*); `×` on a tile's header closes the tile | glasses: *close pane* in the pane page's menu, through the confirm page; MIDP: *Close* on a writable pane's menu, confirmed, where the host's text flags say `close` |
| zoom: one pane alone, then back to the tiles it came from, in their places and arrangement (or, opened alone, the window's panes side by side in the window's order, the parked ones of §1.2 left in the minimised row, and the window view where none of them is awake); on the web the tile switches off to a line that travels to its new place and opens there, unless effects are off | `z`, `⊡`, double-click a tile's header or its tab (the screen's double-click is the browser's: it picks a word) | `⊡`, double-tap a header | `⊡` in the bar, double-tap a header | — |
| full screen: put the pane list away so the view has the whole width, and bring it back; a split puts it away by itself, and the choice holds while the view stays a split or one tile ([#478](https://github.com/notmarkopadjen/muxway/issues/478)) | — (no list beside the view) | — (its own layout) | `↔`, the first cell of the bar, in regular width; `f` on a hardware keyboard; out of it also `<` or the swipe from the leading edge | — |
| the window view (mirror layout) | `w` | — | — | — |
| go to a pane | `p`, `≡` among the pane buttons | the strip | the strip; in regular width the list beside the view | — |
| the inbox: every pane that waits, oldest first, with its kind, text and a question's choices, then the parked panes (§1.2, later), oldest parking first, counted with the rest; `Enter` opens the pane, and wakes a parked one | `I`, the `⚑ n` count beside the brand | `⚑ n` in the header of the list and the view opens the inbox sheet; a tap on a row opens the pane | the *Inbox* cell of the section bar, with its count `[n]`; `[open]` on a row opens the pane | glasses: the `⚑ n` row at the top of the pane list opens the inbox page, its rows with the notice's text and a question's choices, a tap opens the pane; MIDP: `Inbox` on the list's menu, `9` on the pane, `GET /v1/inbox` in text mode |
| open the oldest waiting pane, parked panes skipped | `o` | `oldest`, the inbox sheet's first row | `1` in the inbox's bar | glasses: the menu's *Go to*, the inbox's oldest; MIDP: the inbox's first row |
| minimise: park the pane for later, the mark of §1.2 on the host, seen by every client; its tab leaves the strip for the *minimised row* (§1.4) and it stops calling. Bring it back: wakes it and opens it as a tile; typing into it, an answer or a mail wakes it too, a notification does not. Write grant only, on a host whose agent parks; a reader sees the mark and the row and cannot move it | `_` on the tile's header, `-` or `d` on the focused tile, `d` on the list's selected row and in the window view on the focused cell (the cell stays: the mirror is the host's); *later* / *wake* on the inbox row; a click on the row's tab, the add menu's entry, the list's row or the inbox's `Enter` wakes and opens; the row's tab dragged onto a tile or a divider wakes it and places it there; a tab of the strip or a tile's header dragged onto the minimised row parks it | `_` on the tile's header; *later* / *wake* in the watch's reply menu; a tap on the row's tab, the add menu, the list or the inbox wakes and opens | `_` on the tile's header, `z` *later* in the bar, a list row swiped left (*later* / *wake*), *later* / *wake* in the pane menu, `[later]` / `[wake]` on an inbox row, *later* / *wake* in the watch's reply menu; a tap on a *later* chip above the line wakes and opens | glasses: *later* / *wake* in the pane page's menu, and in the inbox page's menu for the entry under the cursor; MIDP: *Later* / *Wake* on a writable pane's menu, a parked pane woken as it opens from the list or the inbox; both read what waits underneath from the listing's `pending` column (`zz · !`; the MIDP 1.0 build shows `zz` alone); `POST /v1/panes/{address}/later` |
| wake into the strip: a parked pane becomes a tab again and no tile opens; the view stays as it is. Write grant only | drag the minimised row's tab onto the strip (a mark shows where it lands) | — | — | — |
| messages: what panes said to panes, mail and typed, across hosts, oldest at the top, each with who, to whom, the time and the token on one line and the text's first 200 characters wrapping under it (web: a 960 px box), a reply indented under what it answers; `Enter` lays the two panes side by side, a click on a mail row opens the mail window on that mail; opening it clears the `✉ n` count of messages not looked at | `T`, the `✉ n` count beside `⚑ n`; `⇆` on a row lays the two side by side | `✉` beside `⚑ n` in the header of the list and the view, with the count, opens the messages sheet; a tap on a mail row opens the mail sheet on that mail, on a typed row lays the two side by side; `⇆` on every row lays them side by side; a reply indented under what it answers, the text wrapping to its 200 characters | the *Mail* cell of the section bar: the talk of every hub, counted until looked at; a tap on an entry lays its panes side by side | glasses: the `» messages · mail n` row under the inbox row opens the messages page, oldest at the top, who → whom and the time on a row and the text wrapped under it, a tap on a typed entry lays the two side by side, on a mail entry opens the mail page, opening it clears the count; MIDP: *Messages* on the list's menu, `7` on the pane, a `List` like the inbox; `GET /v1/talk` in text mode |
| the mail window: one pane's mail in full, what came in (`←`, the sender, `unread` until the process read it, `replied`) and what it sent (`→`, whole where the token reads the recipient, else the first 200 characters marked *cut*), merged by time, oldest at the top; reading it takes nothing from the process; mail is text, never markup | the `✉ n` on a tab, a header or a list row; a mail row in the messages window (that mail framed); `M` for the open pane with the line focused; `Esc` closes, `L` lays the pane beside the line's target or its latest partner | a sheet: the `✉ n` on a tab, a tile header or a list row; a mail row in the messages sheet (that mail framed); *✉ mail* in the pane menu (a tab or a header held still) with the line focused; `×` or back closes | a sheet: *mail* in the pane menu, or `@` in the bar; *close* | glasses: *mail* in the pane page's menu, and a mail entry in the messages page, open the mail page (`←` `→`, `unread`, `replied`, as rows; what went out from the feed, 200 characters, *cut*); MIDP: *Mail* on the pane's menu opens the mail list; `GET /v1/panes/{address}/mail` in text mode |
| mail the open pane, or mail back whoever wrote to it: a message for its process, never typed, from the line at the bottom of the mail window; the picker names the target (the pane and its partners, a pane you may not write disabled), `mail back` on a received mail aims it at the sender; the messages window keeps a line for the open pane | `M` (the mail window with the line focused), `Enter` on the line | the line at the bottom of the mail sheet: the picker, *mail back*, Enter or *send* | the line at the bottom of the mail sheet, `[mail]` | glasses: *mail <name>* in the mail page's menu, or a tap on a received mail (mail back); the text by *say it* or the phone pane's *mail* button, through the confirm page like every answer; MIDP: a text box like Reply, *mail back* aimed at the sender, where the host's text flags say `mail`; `POST /v1/panes/{address}/mail` |
| lay the pane the focused tile talks with beside it: swapped next to it when open, opened there when not, in the place of the tile focused longest ago when four are open | `L`, a click on the header's chain | *⇆ beside <partner>* in the pane menu (a tab or a header held still) | *beside <partner>* in the pane menu | glasses: *beside: <name>* in the pane page's menu opens the columns with the two; MIDP: — |
| answer a question asked with fixed choices (`muxway ask`): the choice goes to the asking process, nothing is typed into the pane; disabled where you may not write | a button on the pane's header, in the toast, in the inbox row | a button on the tile's header, in the inbox row, on the system notification, in the watch's reply menu | a button under the tile's header, on the inbox row, on the system notification, in the watch's reply menu | glasses: the choices lead the answers page, confirmed as every answer; MIDP: the inbox row's choices |
| one more pane beside the focused one, a new session, or an existing pane as one more tile: the add menu | `+` after the tabs (and the `+` key) | `+` after the tabs; `+ pane`, `+ session` in the list too | `+` in the bar: a new pane beside the focused one, a new session, the parked panes, the others | glasses: *+ pane* in the pane page's menu (the list's eight containers leave no row for it), through the confirm page, and no new session (decided by the owner on 2026-12-24); MIDP: `+ pane` and `+ session` on the list's menu where the host's text flags say so, confirmed |
| swap two tiles, or split a tile's place; a pane not open takes the place, or comes in beside | drag a header, a tab from the strip or a tab of the minimised row (the drop wakes it), onto a tile's middle, or its edge | long-press a header and drop it onto a tile's middle, or its edge; let go on its own tile, the strip or the keys, it opens the pane menu instead | — (not yet) | — |
| lay a tile across: the whole width of a split side by side, or the whole height of a stacked one, on the pointer's side | drag a header, a tab from the strip or a tab of the minimised row (the drop wakes it), onto the divider | drop a header onto the bar, on the half it should take | — (not yet) | — |
| lay the focused tile across the whole view: its width, its height, on the side its middle is | `e`, `E`, a click on the strip inside a tile's inner edge (`»` with a one-way arrow pointer) | *⬌ across the width* / *⬍ across the height* in a tile header's menu | — (not yet) | — |
| hubs, help, admin, logout | the profile button | Settings | the *Settings* cell of the section bar | — |
| one more pane in a window | `+ pane` row, `+` on the selected row; on the *empty tile* (§1.4) while it has the focus: `1`–`9` pick one of the first nine directories, `0` picks home, `↑` `↓` walk the rows and `Enter` picks the one they stand on; where the host names its starters a card's letter **chooses** that card and makes nothing (`s` shell, `c` Claude, `x` Codex, `a` Antigravity, `g` Gemini, `p` Copilot, `o` OpenCode), and the picks start what is chosen; `Esc` takes the tile away | `+ pane` row | `+ pane` under a host's rows | glasses: *+ pane* in the pane page's menu; MIDP: `+ pane` on the list's menu |
| a new session on a host | `+ session`, `S`; the selector lists it | `+ session` | `[+ session]` on the host's heading | glasses: none, the list is too small a place to start sessions from (decided by the owner on 2026-12-24); MIDP: `+ session` on the list's menu |
| a command of the row | click | tap | tap | glasses: the answers page's *→ commands* list (Claude Code's by the lens, a shell's starters; those that only fill the line left out), each through the confirm page; MIDP: a *Commands* list on the pane's menu (the 2.0 build) |
| open a link printed in a pane | click | tap | tap, for a link the program names (OSC 8); a bare address — (not yet) | — |
| see a file printed in a pane (inbox, or under the host's preview roots; the types are the protocol's list, sources, markup, config and templates, `Makefile` and such without an extension, images, PDF, anything else under a root as a download, never a secret) | click: a window over the page with `⤓` download, `Esc` closes; Markdown rendered with a `rendered` / `plain` switch, code with its colours, a `.diff` as a diff; when the host found a relative path elsewhere in the pane's repository (above the pane's directory, or in another worktree), the bar names the file after the printed path, dim: `found /home/alice/src/feature/docs/a.md` | tap: a sheet; Markdown rendered as the terminal would draw it, with a *plain* switch; code with its colours; the host's paths in it are links; when the host found the file elsewhere, a dim row under the bar: `found /home/alice/src/feature/docs/a.md` | — (not yet) | — |
| enter a directory printed in a shell pane: `cd -- 'name'` and Enter typed into the pane, the name single-quoted whole | click on the name | tap on the name | — (not yet) | — |
| open a file printed in a shell pane the way the person set: the preview window (nothing typed), `cat -- 'name'` and Enter, or their own command with `{}` for the quoted name (setting *a file opens with*) | click on the name | tap on the name | — (not yet) | — |
| put a name printed in a shell pane on the pane's line, quoted, with a space after, nothing sent | Shift+click on the name | long press on the name | — (not yet) | — |
| accept the suggestion after the cursor: whole, or its first word | `Right`, `Ctrl+Right` (direct typing: sent as text; the line: into the field) | tap on the suggestion, or swipe right on the line (whole); `→` in the key row while a ghost is drawn on the line (whole, into the field; `Right` to the pane when none is); `Right`, `Ctrl+Right` with a hardware keyboard (direct typing: sent as text; the line, its caret at the end: into the field) | — (not yet) | — |
| the changes window: git's view of the pane's repository over the tile, docked to its right edge, the tile's size kept; a folder tree with `+` added or untracked (ok colour), `~` modified, `−` deleted (dim, struck), `→` renamed, `!` conflict (warn, bold), `●` staged; the branch and counts in its bar; a click on a file opens the file window with a `diff` / `file` switch | `g`, `⎇` or the count in the tile's header opens and closes (the window view: the same, over the focused cell, the count in every writable cell's header), `Esc` or `×` closes, `_` folds it to its bar | the count in the tile's header opens it as a sheet; back or `×` closes; a file opens the file sheet with its `diff` / `file` switch | — (not yet) | — |
| a new line in the input | `Shift+Enter` | `Shift+Enter` on a hardware keyboard | — (not yet): Return sends | — |
| take a completion | `Tab`, click | tap | — (not yet) | — |
| focus the input line, leave it | `:`, `Esc` | tap, back | tap; the system's keyboard dismissal | — |
| a console key from an empty input line | `↑` `↓` `←` `→` `PageUp` `PageDown` `Home` `End` `Tab` | the key row (its `→` takes the line's ghost while one is drawn, see *accept the suggestion*) | the key row, `esc` and `⏎` pinned at its ends; `K` in the bar hides and shows it | glasses: the answers page's *→ keys* list (Up, Down, Left, Right, PageUp, PageDown, Home, End, Tab, Shift-Tab, Enter, Esc); MIDP: the Keys list (`0`), the D-pad scrolls |
| Escape to the pane while typing | `Shift+Esc` | `Esc` in the key row | `esc` in the key row | — |
| a file for the pane's program: its path onto the input line | `⇪`, paste, drop anywhere on the view | paste into the line, `⇪` (system picker), share to muxway | the line's menu: *Paste*, *Send a file* (system picker), *Send a photo or video* (system photo picker, one item) | — |
| the keyboard: open and close the window, a key; the click sound | `K` or `⌨`, `Esc` or `×` on the window; a click on a cap; the sound toggles in the window's bar | `⌨`, back; a tap on a cap | — (not yet) | — |
| speak: record a clip, stop it, drop it | `v` or `◉`: held, records until released; tapped, the next tap, `■` or the meter stops; `Esc` drops | `◉` the same: held records until the finger lifts, tapped the next tap or `■` stops; back drops | `◉` in the deck the same: held records until the finger lifts, tapped the next tap, `■` or the meter stops; `✕` drops; the watch's *type…* takes the system's dictation | the glasses' own mic |
| answer from the watch: a key of its pane screen, or a spoken line confirmed there | — | a tap on the watch's pane screen; the phone validates and sends | the watch's pane screen: a tap opens the reply menu, a row of it sends; the phone checks and sends | — |
| another hub | `H`; `⇄` while nobody is signed in, else the profile menu's *hubs*: a link to its own page and sign-in | every hub with a token is in use at once; the connect screen's hubs list adds one | every hub with a token is in use at once; *Settings → hubs*: `[+ hub]`, `[scan a code]`, a `muxway://connect` link | — |
| share the pane read-only: a link and a password for one person, the link as a code to send; the window lists the pane's live shares with *revoke*; it asks a password of eight characters or more and a lifetime, shows how many watch each share, and copies or saves the code as an image | `s`, `⇗` among the pane buttons, the `⇗ n` count on the tile's header | *⇗ share* in the pane menu (a tab or a header held still) opens the share sheet, the same form and the once-shown link, password and code, which the system share sheet carries on; the `⇗ n` count on the tile's header opens it too; observing stays in a browser | *share* in the pane menu or `⇗` in the bar: the share sheet, the link and password shown once, the code, the system share sheet, *revoke*; the `⇗ n` count on a tile | — |
| the admin page (an admin principal only) | *admin* in the profile menu | Settings → *admin* | *Settings → admin* | — |
| deny the address of a log line | `deny` on the row | — | — | — |
| end a client's session | `end` on the row | `end` on the row | `[end]` on the row | — |
| theme: amber, green, paper, in that order | `t` | setting | setting | glasses: the phone pane's setting, amber by default (the glass itself has four greys); MIDP: a setting on the 2.0 build, with blue as a fourth (§1.5; the 1.0 build is monochrome) |
| effects | `m` | setting | setting (also off with Reduce Motion) | — |
| help | `?` | *help* in Settings, a sheet listing the gestures | *help: gestures and keys* in Settings | glasses: the hint on every page but the pane's, whose last row is the pane's newest line, or the proposed reply in a box (decided by the owner on 2026-12-24); MIDP: the Keys line in Settings |
| focus a tile by its place; open the focused tile alone | `1`–`4`; `Enter` with several tiles | — | — | — |
| move the selection in the list; jump to a host; filter the list | `j` / `k` (and the arrows); `g` then the host's first letter; `/` | — | `/` in the list's bar filters; the rest — | — |
| brief answers: a text sent to a pane that runs an AI CLI, on a host that lists `hosts[].brief`, carries `"brief": true`, so the answer comes in two or three sentences where that is enough ([features/brief-answers.md](features/brief-answers.md)). A setting of the small clients, *brief answers*, **on by default**; nothing is added to the text and nothing on the screen changes. The setting is not offered for a host that does not list the flag, and the flag is sent to no other pane | — (not a small client; no setting) | the phone: — ; the watch: every text sent from the wrist, by the phone-side setting *brief answers from the watch*, on by default | the phone: — ; the watch: the phone-side setting *brief answers from the watch* | glasses: the phone pane's setting; MIDP: a line in Settings |
| settings in the help overlay: *font*, *notifications*, *names*, *suggest*, *narrow*, *forget N sent lines*, *a file opens with* | `?`, then the setting | Settings: *names*, *suggest*, *forget*, *a file opens with* | Settings: *names*, *suggest*, *forget* | — |

A new action gets a row here before it gets a key anywhere.

## 2. Web only

| Feature | Why only here |
|---|---|
| window view (`/w/…`, "mirror layout") | the host's own arrangement needs the room of a screen; the list's window buttons and `w` open it; zoom out from a single tile goes to the window's tiles instead, so the one pane view keeps its controls. Its row is the pane view's (§1.4): the brand, a tab per pane of the window, and the same eight buttons in the same order, each disabled where it does not apply here: `▦` the next arrangement of the window's panes on the host (`l`; the pane view's presets by count, the hidden panes kept in a thin stack at the right; off while any pane is read-only, above four panes or with one shown), `⊞` equal shares (on the host too), `↺` the host's layout, `▮` direct typing into the focused pane (§1.6; `i`, or a click on its cell), `⎇` the changes window over the focused cell (§1.6), `⇗` share (§1.6), `⊡` the pane alone in the pane view (zoom in; `z`, `Enter`, a double-click on the cell's header), `≡` go to; a hidden pane's tab stays, dimmed, and brings it back; `0` asks the host's layout again, `x` hides the focused pane, `+` / `-` give its cell more or less |
| selector (`p`) | a keyboard is at hand |
| sign-in with an identity provider | a browser has the flow |
| browser notifications, tab title flash | the browser's own channels |
| font size (`?` then *font*) | the cell the host is sized by; Android uses its *text* setting |
| hubs as peers (`H`, `⇄`) | a browser keeps a session per origin, so every hub in the hubs box signs the person in on its own page, once; the page then lists and opens the panes of every hub it is signed in on, through the hubs' peer rule (`--peer`, see `docs/features/web-client.md`, *Several hubs*); the list is kept per hub page and carried along only as names and addresses |
| the observer's view of a shared pane (`/s/<id>`): the password once, then the pane's screen at the host's size scaled to the window, the web links in it, the changes window the owner opens docked to its edge (no fold, close or click) and the file or diff the owner opens over it; no input, strip, buttons or profile, `t`, `m` and `?` the only keys, the status bar names those and the help lists them alone with the theme and effects toggles (see `docs/features/share.md`) | a share is a link, and a link opens in a browser; Android makes shares from its share sheet (§1.6), the glasses and MIDP make none; every client observes in a browser |
| the full admin page (`/admin`): access log, tokens and users with *create* (the new secret shown once, with its connect code for the phone to scan) and *revoke*, clients, shares with *revoke*, address lists with *save* and *unlock* | minting a token means typing grant patterns, and a wrong address list shuts the owner out: both want a keyboard and a large screen; the phones have the read side (§3.1) |
| keyboard shortcuts as the primary interface | keyboard first |
| the footer narrows: a browser's first week shows the key row and the command row in full; from then on they are **one row** of the buttons clicked in the last seven days, the commands of the program in the focused pane first (with its mark), a bar `│`, then the keys, `Escape` and `Enter` always among them, each button as it is in its own row (tint, title, what it sends). `…` at the row's end, which stays in place while the row scrolls, brings back both rows in full until it is clicked again (lit meanwhile); a button clicked there is in the row afterwards. Commands count per program: a `/clear` clicked in Claude Code says nothing for Codex or a shell, and a pane with no known program has the keys alone. The shell row's sent lines are not counted and are found under `…`. A week in which nothing of the row was clicked shows everything, as does the setting *narrow: off*. The week is read when the view opens or the program in the pane changes, so no button leaves while the row is looked at. What was clicked is kept per browser (`mx-used`: the client's own button names and the time of the last click of each, never a typed line), is not sent anywhere, and stays through a sign-out. Only clicks on the two rows count: not the keyboard window, the completions or a hardware keyboard | a mouse or a finger on a wide page has two long rows to hunt through; Android's rows are its own to decide (§4) |
| direct typing (`i`, a click on the tile): keys to the pane as pressed | a soft keyboard composes words, so Android keeps the line and its key row; with its *hardware keyboard* setting on, a hardware keyboard's keys go direct while the line is not focused (§1.6) |

Feature page: `docs/features/web-client.md`.

## 3. Phones: Android and iOS

### 3.1 Both phones

| Feature | Why only on a phone |
|---|---|
| connect screen, connect code (QR; drawn by the web admin page when a token is created, or by `scripts/connect-qr.py`); iOS also takes a `muxway://connect` link | a phone has a camera and no keyboard worth typing a token on |
| hubs list with a token per hub, all in use | the app holds the tokens itself (Android: the keystore; iOS: the Keychain) and lists every hub's panes together (§1.3); a connect code adds a hub |
| settings screen (both: *every*, *lines*, *text*, *reflow*, *effects*; Android also *block screenshots* and *hardware keyboard*; iOS also *cover the app in the app switcher*) | the device's own constraints |
| swipe between panes, pinch zoom (Android: also a drag to page a full-screen program; iOS: a list row swiped left parks or wakes it) | touch |
| reflow a pane nothing may size | small screens |
| watch and notifications | the phone's own channels (on iOS local notifications only, until there is push) |
| the watch's pane screen: the pane's tail, with *reply* and the microphone above it and nothing below, every request through the phone. The reply menu holds every answer (Claude's own choices, `Enter`, `y`, `n`, `Esc`, `Ctrl-C`, `Tab`, `Shift-Tab`, `Up`, `Down`, the watch's keyboard, and the way to the phone). On a round watch every band is inset to the chord of the glass; the menu and the pane list centre the row they are on, take the bezel and the crown, and show a position indicator, so every answer can be reached. Apple Watch: the last lines in colour, the crown scrolls, the same reply menu, the system's dictation for *type…* | the wrist has no keyboard and holds no token; the phone checks each request against its listing and the key whitelist, and a phone-side setting, off by default, allows writes at all |
| the admin section is read and end only: the log tail (last 200, pull to refresh) and the clients with *end* | tokens and address lists are made on the web or with the CLI (§2) |

### 3.2 Android only

| Feature | Why only here |
|---|---|
| hardware keys and D-pad, and the *hardware keyboard* setting's direct typing | glasses touchpads and keyboards reaching the phone |
| the ear (*speak*): with the setting on, the phone says in the headset what starts to wait — the pane's name as §1.1 gives it, the kind in a sentence (`deploy asks: …`, `wants a permission`, `is done`, `is idle`), the notice's text and a question's choices; a parked pane is silent, a hub's first listing is one count (`Two panes wait.`). A headset only unless the owner allows the loudspeaker; **hush** on the ongoing notification stops it. It only speaks for now ([#422](https://github.com/notmarkopadjen/muxway/issues/422)) | the phone has the earbud and a speech engine of its own; iOS has it still to build |
| `FLAG_SECURE` | the platform's screenshot block; iOS has none and covers the app instead (§3.3) |
| background notifications from a service that keeps running | Android lets an app keep a service; iOS does not (§3.3) |

Feature pages: [muxway-android/docs/features/](https://github.com/notmarkopadjen/muxway-android/tree/main/docs/features).

### 3.3 iOS only

| Feature | Why only here |
|---|---|
| the section bar the app draws: *Panes*, *Inbox*, *Mail*, *Settings* as square cells with their counts (`[2]`, spoken as *2 waiting*), standing wherever a section's own screen is in front and away while the pane view has the screen (compact width; full screen in regular width) | the system's tab and navigation bars cannot be made square, opaque and monospaced through public API (§1.5) |
| bars at the side: the app's bars stand on the edge the system reports for its own, a column at the trailing side on iPhone Duo's outer display and in inner landscape, a row elsewhere | the system says where (§1.5) |
| the split view on iPhone Duo's inner display (regular width): the list stands beside the pane view and is the strip; **full screen** (`↔`, `f`; §1.6) puts it away so the tiles have the width, a split puts it away by itself | the open Duo has a tablet's width; laid out by size class, never by device name or pose |
| the fold and the poses: the root divider sits on an active fold, a tile that cannot split there spans it with its header's controls kept clear; seated like a laptop the tiles go above the fold and the line below; the dividers are not dragged while the fold is active | the system reports the fold as a division region, where nothing is drawn |
| the Smart Stack widget and the complications in place of a watch face | watchOS has no faces of other makers; the complications say how many panes wait in the glyph and the word (§1.5) |
| the widget on the Home Screen, the Lock Screen and in StandBy: the summary as §1.5 gives it for a small face (how many wait, else how many work, in the glyph and the word) and, where there is room, the first rows of the board with each pane's name as §1.1 gives it; a row opens its pane in the app. It shows the app's last listing with its age and says so once that is stale; a pane's text is hidden on a locked phone unless the notifications' *text* setting shows it | a charging phone on its side, or iPhone Duo stood like a tent, is a glanceable display; the widget holds no token and makes no request, and is only as fresh as the app's last listing until there is push ([#464](https://github.com/notmarkopadjen/muxway/issues/464)) |
| Siri and Shortcuts: four actions, *what is waiting*, *a pane's status*, *open a pane*, *answer a pane*, each behind a setting that is off by default (*read*, and *answer* only with *read*). Reading is spoken as the ear speaks (§3.2); opening and answering need the phone unlocked; an answer is one of the question's own choices, confirmed aloud, checked against a fresh listing and the write grant, and limited in rate | iOS lets no app listen for a wake word of its own, and Siri is the one voice the system starts hands-free; it answers when asked and tells nothing by itself ([#422](https://github.com/notmarkopadjen/muxway/issues/422)) |
| a cover over the app in the app switcher, and over the panes while the screen is recorded or mirrored (setting *cover*), in place of a screenshot block | iOS cannot refuse a screenshot |
| panes followed in the background only while the app is open or was a moment ago (about 25 s), and at background refresh | iOS keeps no service running; a question asked while the phone was pocketed is heard when the app opens, until there is push ([#464](https://github.com/notmarkopadjen/muxway/issues/464)) |

Feature pages: [muxway-ios/docs/features/](https://github.com/notmarkopadjen/muxway-ios/tree/main/docs/features).

## 4. Changing a shared feature

1. Change this page first: the row in the table, the sketch if the shape
   changes.
2. Change every client that has the feature, in the same change set when
   one person does both, or with a tracking issue in the other repository
   when not. Name the other repository's issue in the commit message.
3. Update each repository's feature page and its tests: web specs in
   `web/e2e/`, Android tests in `app/src/androidTest` and the protocol
   module's unit tests.
4. Screenshots come from the test runs, never from a real machine.

A pull request that changes a shared feature in one client alone is not
done until the others have theirs or an issue says when.
