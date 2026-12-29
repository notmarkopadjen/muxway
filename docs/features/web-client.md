# Web client

Open the hub's address in a browser. The hub serves the client itself,
from files embedded in its binary, so there is nothing to install and
nothing but the hub to talk to.

![sign-in](images/web-signin.png)

## Using it

1. **Sign in**: with the identity provider the hub owner configured, or by
   pasting a token once. The token is sent to the hub and forgotten; a
   session cookie takes its place. See [signing in](sign-in.md).
2. **Panes**: every host you may reach, its panes under their session
   and window in the listing's order. A row starts with its directory's
   `▌` and the directory itself, shortened, both in that directory's own
   [colour](colours.md) (a pane with no directory has a faint `│` and
   no path), and has a pick
   box, `*` when you may type there, what runs in the pane with its
   state, and the address;
   offline hosts are dimmed. A click on a row's `▌` pins that
   directory's colour, which the hub keeps for every client. The filter
   reads the name, the address and the directory. A badge marks a pane
   that needs you: `?` question, `!` permission, `z` idle, `✓` done, and
   the word follows (`! permission`); an AI agent's pane that is busy
   shows `⟳ working` (see [the lens](#the-lens)). A click opens the pane.
   `I` opens the [inbox](inbox.md), every waiting pane oldest first, and
   `o` the oldest of them; `⚑ n` beside the brand counts them. `d` on
   the selected row minimises its pane, parked for
   [later](notifications.md#later): the row keeps its place with
   `☾ later`, the pane's tab leaves every strip for the minimised row,
   and it stops calling; `d` again or opening the pane wakes it.
   The pick box, `space` on the highlighted row, or a click while
   something is picked gathers up to eight panes; a bar under the list
   then offers **open N side by side**. Each window has a button, `▦ 0:
   main · 2 panes · mirror layout ▸`, that opens the
   [window view](#the-window-view). Under a window where you may type, a
   dim `+ pane` row adds a pane to it (beside on a wide pane, below on a
   tall one): the pane view opens with an empty tile that asks where
   the pane starts, and the pick opens the new pane (see [new
   panes](new-panes.md)). At the right of a host's line,
   `+ session` asks for a name and opens the new session's pane, on hosts
   whose agent allows it (see [new panes and sessions](new-panes.md)).
   An online host that lists nothing says so and how to change it: the
   `muxway expose` command for the host, the standing mark that keeps a
   session marked across tmux restarts (`--expose <session>=write`), and
   `+ session` once more, as the way to a pane from here; a host whose
   agent does not start sessions says that instead.
   Type `/` to filter.
3. **Tiles**: one to eight panes on one screen, with a strip of every pane
   above them; see [tiles](#tiles-the-android-view). Each pane's content
   comes with its colours, refreshed every second, drawn the moment a
   key you typed is answered (the answer carries the screen), and one input line
   serves the focused tile. The screen opens at its bottom and follows
   new output; scroll up to read back, and it stays put until you scroll
   down again. The input line is a small editor: text wraps, `Enter`
   sends, `Shift+Enter` starts a new line, and the field grows upward to
   six rows before it scrolls inside. The rows it takes are not a
   resize: the pane keeps its size while you write and the
   screen scrolls under the line instead. What the line sends to one
   pane goes one request after another, so keys pressed in a burst
   arrive in the order pressed, and the screen is read back once per
   burst rather than once per key, so the burst stays under the hub's
   rate. A text with several lines is
   pasted into the pane as one block (bracketed, when the program asked
   for it), so Claude Code takes it as one message and a shell as one
   editable block; then `Enter` is sent. A text longer than the 4096
   bytes one request takes goes in pieces, one request after another,
   each cut after the last newline that fits so lines stay whole where
   they can; the program takes the pieces appended (Claude Code shows a
   long paste as a few pasted blocks). The same holds for a paste while
   typing direct. While the first word is typed a
   list opens above the line: Claude Code's slash commands, or a shell's
   starters and the lines sent before from this browser; `↑` `↓` pick,
   `Tab` or a click takes one, `Esc` closes it, and `Enter` sends the
   highlighted one, so the pane's own menu never gets a half-typed word.
   Any word, two letters in, is also completed from the words on the
   pane's screen, a path a program printed, a name from an `ls`, newest
   first, after the commands and marked `⇥`: `Tab` or a click takes
   one, and `Enter` sends the line as typed. Nothing from another pane
   or from the hub is ever offered.
   From an empty line the console keys
   (`↑` `↓` `←` `→`, `PageUp` `PageDown` `Home` `End`, `Tab`) go to the
   pane, so a menu in it is driven without leaving the line; with text
   they move the caret. `:` focuses the line, `Esc` leaves it, and
   `Shift+Esc` sends `Escape` to the pane while typing goes on. The key
   bar sends the named keys the protocol allows. A click on the screen of
   a pane whose program asked for the mouse, Claude Code among them, is a
   click at that cell on the host, so an option shown can be chosen by
   clicking it; in a pane that did not ask, a click only focuses. The
   wheel follows the same rule. In a shell it scrolls the browser's box
   through what the hub sent: the screen and up to a few hundred lines of
   history. A program that asked for the mouse scrolls itself: Claude
   Code, `htop` and `vim` run on the terminal's alternate screen, which
   has no history of its own, so the wheel over such a pane goes to the
   host as wheel notches at the cell under the pointer, one per row of
   travel, the notches of a movement gathered into one request while the
   last one is answered, and the program moves its own view. Any shell history above it
   is still there, reachable by the box's scrollbar. The box never
   scrolls sideways: a fitted pane has the columns the box holds, any
   other pane is drawn at the font that fits, and the few pixels a wide
   fallback glyph adds are clipped rather than given a bar. The tab strip keeps
   its tabs at their width and scrolls sideways: the wheel over it moves
   it, `‹ ›` at its ends appear when there is more than fits, and
   with one tile open `]` `[` show the next and previous pane in it.
   A web address in the pane's text, `http` or `https`, is a link with a
   dotted underline: a click opens it in a new tab, and the pane hears
   nothing of it, even when its program has the mouse. The punctuation
   after an address stays text, a bracket the address opened stays in,
   and an address wrapped onto a second row opens up to the row's end.
   A program may name the address itself, the way Claude Code marks a
   work item or a file (the OSC 8 sequence, which tmux 3.6 keeps): the
   label is the link, in its own colours, and the address shows when
   you hover it, since the label may say anything; the same two schemes
   and nothing else.
   In a pane whose program has the mouse, a numbered choice (Claude
   Code's `❯ 1. Yes`, `2. No`) shows the hand, since a click picks it.
   Where the host's agent has an inbox and the pane is writable, `⇪` sits
   on the line too: a file picked with it, pasted (a screenshot, a
   text file) or dropped anywhere on the view goes to the host, and its path lands on
   the line, focused and unsent (see [attachments](attachments.md)).
   A path of the inbox printed in the pane is a link as well, and on a
   host with preview roots any path of a file the host shows: a click
   opens a window over the page with the file, text, image or PDF, its
   size and a `⤓` download (`Escape`, `×` or a click outside closes it;
   see [preview](preview.md)). In a writable shell pane on such a host
   the names of the pane's directory on the screen are links too, shown
   under the pointer: a directory click types `cd` into the pane, a file
   click opens the preview window, types `cat` or your own command as
   the help overlay's *a file opens with* says, Shift+click only puts
   the quoted name on the pane's line; *names* there turns it off. While
   such a pane is typed into, direct or on the line, a dim ghost word
   after the cursor goes on from a line sent before, a command the
   screen shows or a name of the directory; `Right` accepts it,
   `Ctrl+Right` one word, *suggest* in the overlay turns it off and
   *forget* empties the sent lines (see [shell helper](shell-helper.md)).
   When the hub has a transcriber (see [transcription](transcription.md))
   and the pane is writable, a `◉` button sits between the field and
   *send*: a click or `v` records a clip, a level meter and the seconds
   take the field's place, `■` or `v` again stops it, and the words the
   hub heard land on the line, focused, for you to read and send with
   `Enter`; `Esc` or *cancel* drops the clip. Without a transcriber there
   is no button. Read-only panes say so.

![panes](images/web-panes.png)

![pane](images/web-pane.png)

Green and paper, and the phone layout:

![the green theme](images/web-green.png)
![the paper theme](images/web-paper.png)
![the phone layout](images/web-phone.png)

## Status cards

With many agents open the question is not *which panes exist* but
*which ones want me*. Below the list, the panes it shows are read once
more by status, one card per status that has panes:

```
┌─ ! waiting · 1 ───────┐ ┌─ ⟳ working · 1 ────────┐ ┌─ ☾ sleeping · 2 ──────┐ ┌─ · quiet · 3 ─────────┐
│ ▌ * ? claude  alice-… │ │ ▌ * ⟳ fixing…  alice-… │ │ ▌ * ☾ deploy  alice-… │ │ ▌ * claude    alice-… │
└───────────────────────┘ └────────────────────────┘ │   * ☾ · ! logs  bob-… │ │ ▌ * codex     alice-… │
                                                     └───────────────────────┘ │   * claude    bob-…   │
                                                                               └───────────────────────┘
```

- **waiting**: a pane asking for something, the longest wait first;
  **working**: a turn running; **sleeping**: the panes parked for
  [later](notifications.md#later), the longest parked first; **quiet**:
  a pane with a harness that is neither running nor asking. A plain
  shell is in no card, and a status with no panes has no card.
- The cards follow the filter, since they read the list as it is shown.
- **A click on a card** opens its panes as tiles in an even split: side
  by side up to three (stacked on a tall screen), a grid from four. It
  replaces the view. **`Shift`+click** keeps the panes the desk holds
  and brings the card's in after them.
- Eight panes open at most, either way. A bigger card opens its first
  eight, says so on its heading and names the rest in a toast.
- **A click on a row** opens that pane alone.
- The **sleeping** card wakes what it opens, as opening a parked pane
  from the list does; with a read-only token the tiles open with their
  `☾` mark and nothing is sent.
- There is no key for the cards: `I` already answers *what wants me*
  from anywhere. `Tab` and `Enter` reach them as they reach any button.

The click is a shortcut and not a mode: the route is the panes joined
and the arrangement the even one for their count, so from there the
tiles are dragged, split and closed as in any view.

```mermaid
sequenceDiagram
    participant O as owner
    participant L as list page
    participant V as pane view
    participant H as hub
    O->>L: click the card "waiting" (3 panes)
    L->>L: first eight of the card, even arrangement for 3
    opt the card is "sleeping", write grant
        L->>H: POST /v1/panes/{address}/later {"later": false} (one per pane)
    end
    L->>V: navigate /p/a,b,c carrying the arrangement
    V->>H: reads, fits, desk (as for any view)
    O->>V: drags, splits, closes as always
```

```mermaid
stateDiagram-v2
    [*] --> list: the cards read the listing
    list --> view: click (replace)
    list --> view: Shift+click (the desk's panes + the card's)
    list --> view: click on a row (that pane alone)
    view --> list: back, and the cards are read again
```

Nothing here reaches the hub that the list does not already send: the
cards hold only panes the token lists, and the one write, the wake, is
the request a click on a parked row sends, under the same grant.

## What a pane is called

Everywhere a pane is named, in the list, the pane header, the tab title,
the window view and the selector, it is named by what runs in
it, not by tmux: the command, and after it what the program says about
itself in the pane title when that adds something (`vim · notes.md`).
A pane you named goes by that name first (see *Naming a pane* below),
and what the program says about itself becomes its status.
A tile's header names its pane, and a notification names the pane the same way: the mark,
the name upright, the folder the pane works in and what the program
says about itself in italics, all on one line. The header carries what
is read at a glance and nothing else: the address, the size and the
mode (and, for a named pane, what the program calls itself) wait in the
tooltip on the name, and the size also shows beside *held* and *sync*.
A read-only pane says `read-only`; a writable one says nothing. A
notice's text shows for a question or a permission, not for idle or
done, whose word says it all.
A pane running **Claude Code** is named *Claude*, with its mark, and the
status Claude writes into the title follows (`Claude · fixing the
build`); it is recognised by its command, or by the spark Claude Code
puts first in its title when it runs under another command. The tmux
address, session and window names come second, dimmed, so you can still
tell panes apart. The other AI CLIs are named too (Codex, Gemini,
Antigravity, OpenCode, Copilot, aider, goose, Amp, Cursor), and Codex
and Antigravity carry marks of their own, a hexagon and a lifted
chevron, in the list, the tabs, the headers and the add menu, as
Claude's spark does.

![a pane running Claude](images/web-titles.png)

### Naming a pane

Four Claude sessions on one subject read like four copies of the same
codename. Give a pane a name: press `N` with it focused, or click its
tab, or the name in its header, a second time, slowly (between half a
second and three after the click that focused it; a quick double-click
still zooms). The name becomes a field in the header; `Enter` saves,
`Esc` leaves it, an empty name takes it away. What you type becomes an
alias as you go: lower case, `a-z`, `0-9` and `-`, a space to a dash,
up to 32. The name is the pane's **alias**, the same one `muxway
expose --name` sets: it shows first on the tab, the header, the list,
the messages window and the selector, with the program's mark and its
codename after it in italics, and agents address the pane by it
(`alice-laptop/@review`), which the agent playbook asks for. A name
another pane of the host already has is refused and the field says
so. It needs a write grant on the pane and a host whose agent names
panes (`hosts[].rename`); elsewhere the key and the click do nothing.

### The folder

On a host with preview roots the header shows, after the name and in
italics, the last segment of the directory the pane works in: the
checkout a Claude session was started in, the directory a shell is
in. The whole path is under the pointer, and on the tab's tooltip.
Nothing is shown for a pane outside the roots, for a reader, or on a
host without roots: a path on the host is for its writers, under the
roots the owner named.

When an AI CLI in a pane calls for you (see
[notifications](notifications.md)) the badge appears, a toast slides in,
the tab title flashes until you come back, and, if you turned them on, a
browser notification names the pane while the tab is hidden. Typing into
the pane clears it; a click on the pane does not.

A request the hub refuses is a toast too, with its code: `read_only`,
`not_found`, `hub unreachable`. A rate limit is not. Keys or clicks
faster than the hub takes trip its limit, and that says nothing you can
act on: the page's edge flashes red-orange instead, slowly and mildly,
once per burst, with the scanlines and a faint flicker of the tube (a
plain fade with effects off), and nothing covers the pane.

## Talk and mail

Panes that wrote to each other in the last ten minutes, or mailed each
other in the last day (mail is slow by nature: a hook delivers it at the
end of a turn), form a group (see [talk](talk.md)): their tabs sit side by side in one frame in
the talk hue, their rows on the list and their tiles are framed the
same, the header of a grouped tile carries a chain, and the divider
between two of them side by side is painted with it. `L`, or a click on
the chain, lays the partner beside the focused tile: swapped next to it
when open, opened there when not. A pane whose process has unread
[mail](mail.md) carries `✉ n` after its name, on its tab, its header
and its row; the count beside `⚑ n` by the brand counts the messages
not looked at.

`T` opens the **messages window**: what panes said to panes, mail and
typed, across hosts, oldest at the top, each with who, to whom, the
time and the token on one line and the text's first 200 characters
under it, a reply indented under what it answers; `Enter` or `⇆` on a
row lays the two panes side by side, a click on a mail row opens the
mail window on that mail. `M`, or the `✉ n` on a tab, a header or a row,
opens the **mail window** for one pane: what came in (`←`, the sender,
`unread` until the process read it, `replied`) and what it sent (`→`),
merged by time, and a line at the bottom that mails the pane's process,
or whoever wrote to it (*mail back*), never typing into the pane;
`Esc` closes, `L` lays the pane beside the line's target. Nothing pops
up for a message: the frame, the counts and the windows carry it.

## Sharing a pane

`s`, or `⇗` among the pane buttons, opens the share window on a writable
pane: a link and a password for one person to watch the pane read-only
in their browser, with the link drawn as a code and copy buttons for
the link, the password and the code as an image. The observer's page,
`/s/<id>`, shows the pane's screen at the host's size, scaled, with the
web links in it and the file or diff you open over it, and nothing
else; the tile's header carries `⇗ n` while a share lives. See
[share](share.md).

## The host follows the browser

A terminal tells tmux its size; the browser does the same, always, for
every pane it may write. There is nothing to turn on: a pane the token
cannot write is drawn scaled instead, since nothing may size it. A tile that is the **only open
one of its window** — alone in the view, or beside tiles of other
windows — sizes its *window* to the box and is zoomed in it with tmux's
own zoom, so its neighbours are not squeezed, and the floor holds under
the zoom: a neighbour the proportions would leave under 20 columns or 5
rows takes the difference from the zoomed pane's own cell underneath, so
the zoomed pane stays the size of its box; a pane that is alone in its
window sizes the window without a zoom. A zoom moves no pane, so this
needs the write grant on the shown pane only: it holds where a sibling
is read-only, which laying the window out does not. The host takes the four fits a grid of
tiles sends at once, then one more a second. With several tiles, each *pane* on the
host becomes the columns and rows that fit its tile: where it spans its
window, the window is sized; where it shares the window with neighbours,
the host remembers the size each pane of the window was given and sizes
the window from all of those asks at once: **the window is what the
asks of its panes need**, never what an earlier fit left behind, so the
panes nobody asked for give what the asks need and take what they give
up, no neighbour is squeezed under 20 columns or 5 rows, and the window
grows only where the asks and that floor leave it no room. The same
asks give the same window in any order, so three tiles of one window
settle on a size instead of walking the window outward a fit at a time.
A fitted pane is never left wider or taller than its tile asked on an
axis it shares (a zoom, or a neighbour's fit, may have given it room):
the window shrinks by the excess, so a tile is never drawn scaled for
room nobody asked for, while a pane nobody fitted keeps what it has. Tiles that are every pane of
one window fit the window as one, laid out as the tiles are, the way the
window view does, so each pane is exactly its tile and a divider dragged
moves the host's split. The layout sent is exact: each pane gets as many
cells as its tile's screen holds, so no pane has rows its tile cannot
show; the tiles of a stack lose a header each, and a tile across from
them keeps that much spare at its bottom. Where only some of a window's panes are open as
tiles, two or more, the window is fitted as one as well, when every
pane of it is writable for you: the open panes laid out as the tiles
are, exact, and the panes not open first in the places of the other
windows' tiles, each at that tile's cells, then, those places taken, in
a stack at the right, 20 columns wide, each at least 5 rows. A place of
another window left empty would close up, and in a grid of three over
two whose last tile is another window's, the tile of this window under
the top row would set that row's width on the host (a stack's panes
share one), squeezing the three into about half their tiles; a hidden
pane in that place keeps the row as wide as the screen has it. Where
the window has no pane left to put there the place closes up, and the
tiles' own shape may no longer hold them; the host's window need not
look like the screen, only give each pane its tile's cells, so the same
panes in one row and in one column are tried as well, and the layout
that costs the tiles the fewest cells is the one sent (the tiles' own
shape on a tie, and never a window past 500 columns or 300 rows). Three
panes that are a whole window, open two over one beside a tile of
another window, stand in a row on the host, each exactly its tile. The host shows a window shaped for the tiles, which is the point, and the arrangement stays there when the
view is left, as one of a whole window does. Every window
of the view is fitted this way, not only one: four tiles of two windows
lay out both. The window with the most tiles (the first tile's on a
tie) is the one whose layout the tiles also follow back from the host.
The tiles of a window with a pane you may not write fall back to
fitting their own pane, and the host sorts the neighbours out, as above;
the tile's *held* says so in its tooltip, since laying a window out
moves its panes and that needs every one of them writable. A size the host would not give, because another tile's fit
shares the axis (two tiles whose panes are stacked ask for different
widths: the later one sets both), leaves that tile saying *held* in its
header, drawn scaled to its box, until its box changes. *Held* is the
host's own word — the answer to a fit says whether the size was given —
or, from an older agent, a size that came back other than the one
asked, or a later fit of a tile sharing the axis that moved the pane
after it. A tile whose ask is still in flight is **never** held,
however long the answer takes: a slow host, or a hub that was away, is
nobody holding the window, and the tile waits at the chosen font rather
than saying a window is held when none is. Only the answer
to the last size asked says what a tile has: with two fits in flight,
the one overtaken is dropped, or a tile would read the difference as a
size the host kept and stay drawn scaled for good. A tile drawn scaled
never goes below **half the chosen font**: a pane too big for its box
at that size is drawn at it and what does not fit is clipped, and the
size in the header says so (*wider than the tile*) — the font is a
setting, and scaling may bend it, not erase it. When the size
the host kept is **another client's** fit (the listing's `sized_by`
names it: the token's name and the label the client gave itself), the
header says *held by phone · Pixel 9* instead, and **the client touched
last wins**. The host sees to most of it: it keeps what each client
last asked a window to be, and typing into the pane, sending it a key
or clicking in it takes the window back to the size that client is
showing it at, with nothing sent. Clicking a tile into focus or coming
back to the page sends this browser's size once more (at most once every
two seconds) for the same reason. So the pane the owner is using here
takes its size back, while a tab left open elsewhere, which nobody
touches, keeps still and says who has it; and a client that has never
sized the window — a feature phone, a pair of glasses — moves nothing,
however much it is used. A tile whose size nobody
holds (the host's floor, a terminal at the host) says *held* alone and
sends nothing. This browser's own label is its family (*Chrome*,
*Firefox*, *Safari*, else *browser*). While a tile
waits for the host to give the size it asked (after a zoom, say) it
keeps its last picture and says *sync* in its header, the picture a
little dim with a soft band rolling down it; the live picture snaps
back when the pane is at size. The focus plays
no part in any of this: moving it between tiles sends nothing. Every
fitted pane is released when the view is left. In the
window view, fit sizes the whole
*window* to the area and lays it out as the browser shows it: the panes
keep their proportions until you drag a divider, and then the host's
split follows the divider (the window is fitted through one writable
pane of it, the same one while it is shown, so moving the focus between
the cells sends nothing); a pane zoomed here is zoomed on the host too,
with tmux's own zoom, so it gets the whole window. A pane is
read at the font you chose (the help overlay, `?`, cycles it from 11 to
20 px, remembered by the browser) and the host is sized by that cell, so
every pane is shown one to one.
**A window keeps the size it was given.** Leaving the view, closing the
tab or signing out hands nothing back: a session carries the size it is
being shown at, so coming back finds it as it was, with nothing to send
and nothing to settle, and the host never resizes a window twice over a
tab being closed. A window goes back to tmux's own sizing only when
something asks it to: `muxway` on the command line, the MCP tool, or any
client that sends `fit: auto`. Moving between
panes inside the pane view (`]` `[`, a tab, a swap) is not leaving: a
pane shown in a tile stays at the size it was given, and when it comes
back at that size nothing is sent, so switching back and forth does not
resize the host (a pane zoomed here is the exception: the fit that
brings its tiles back is always sent, since the listing may not have
seen the zoom yet); the tile shows the last frame it had of the pane
until the host's next one. A pane the token may not write keeps the
host's size and is scaled to the box instead.

Several clients can fit the same window, and the last one to send a size
wins; a client sends its size only when it changes, so after a phone has
sized the window the browser shows it small. `r` sends this client's
size once more.

![fit](images/web-fit.png)
![fit in the window view, a divider dragged](images/web-window-fit.png)

## Tiles: the Android view

`/p/<address>` opens one pane; `/p/<a>,<b>,<c>` opens up to eight, side
by side, **from any hosts, sessions and windows**: the build on your
workstation, the logs on a server and an AI agent on your laptop in one
view, each live and typable. The page is the Android client's pane view:

```
┌─ muxway ─┐ [⟳ fixing the build][! review][bash][tail · build.log] [+]   [▦][⊞][↺][▮][⎇][⊡][≡]  [alice ▾]
┌─ ✳ Claude · fixing the build · work/0.0 · 96×28 · write · ⟳ working ─ _ × ┐
│ $ make test                                                                   │
│ ok                                                                            │
└───────────────────────────────────────────────────────────────────────────────┘
[☾ deploy][☾ · ! hub.log]                                    ← the minimised row: the parked panes
> ________________________________________________________________________ [send]
[Enter][Tab][BSpace][Escape]…
✳ [/clear][/exit][/compact][/rename][/model][/resume][/usage][/context][/help]…
```

- The **header** is one row. The brand at its left goes back to the
  list. After it the tab strip, and right after the last tab `+`, which
  opens the [add menu](#the-add-menu) (the `+` key opens it too). At
  the right the pane buttons, 32 px squares with a label under
  the pointer: `▦` arrangement, `⊞` equal shares, `↺` the host's
  layout (the window view's; off here), `▮` direct typing,
  `⎇` changes, `⇗` share, `⊡` zoom, `≡` go to a pane. The row is the same in
  every view, the window view included: a button whose action does not
  apply is disabled, never left out, so nothing moves under the
  pointer; on a narrow screen (640 px and under) they fold into one
  `⋯` button that opens a menu with the same entries. Last, the profile
  button with who you are, holding *hubs*, *help*, *admin* (for an
  admin) and *logout*; on a narrow screen it shows only its caret. In a
  window 960 px wide or narrower the tabs would be squeezed between the
  brand and the buttons, so the strip and its `+` take a second row of
  their own, the whole width, while the brand, the counts, the pane
  buttons and the profile button keep the first. The browser tab's icon
  is drawn in the theme's colours.
- The **tab strip** lists every pane you may read, in listing order,
  named by what Claude wrote into the title or by what runs there. Each
  tab says three things, none of them with a filled tab or a bold name.
  A pane **in the view** is a box: a border and a ground in its
  directory's [colour](colours.md), the ink where it has none. A pane
  **not in the view** has no box, only its mark and name, stepped back
  to six tenths. A pane that **waits for you** (`!` `?` `z` `✓`) glows
  in the theme's ink, in the view or not: a glow around the tab and
  inside its edges, its name in the theme's brightest ink, its glyph a
  filled chip; it never dims, and its edge flashes twice every seven
  seconds, never with effects off. A working pane has its turning ring
  (`⟳`) and the word. The focused tab has a bar in the accent under
  it. A click on
  an open tab focuses its tile; a click on a closed tab swaps it into
  the focused tile, and a Shift+click opens it beside the others, up to
  eight, so a second pane and the `▦` arrangements are one click away.
  The strip scrolls and keeps the focused tab in view. **Drag a tab**
  along the strip to put it where you want it: a mark on the nearer
  edge of the tab under the pointer shows where it lands, and `}` `{`
  move the focused pane's tab one place. The order is kept in the
  browser: the dragged tabs come first in that order, every other pane
  follows in listing order, a new pane comes last, and a pane that goes
  away takes its place back when the same address returns. A talk
  group draws its tabs together without writing that order, and the
  strip holds still under a pressed tab (see [talk](talk.md)). The window
  view keeps the host's order. **Drag a tab down onto the view** and it
  lays its pane out as a dragged header does (below): with one tile
  open, drop it on the right part of the screen for two columns or the
  lower part for two rows, the dropped pane there and focused. A tab of
  a pane not open dropped on a tile's middle takes that tile's place,
  as a click on it takes the focused tile's; from an edge the pane
  comes in as one more tile on that side, the others keeping their
  places; on a divider it goes across the split. With eight tiles open
  the whole tile is its middle, and the pane takes its place.
- A tile shows **its own pane or nothing**. An address is a position
  (`work/1.1`), and the host renumbers panes when one closes, so a tile
  learns which pane it is for by the pane's id when it opens and draws
  no frame of any other pane: not a frame the page kept for the address,
  not a read the hub answered a second late. While it has nothing of its
  own to draw yet, the tile **warms up** like the tube: a bright line
  across the middle of the box opens into it with a bloom and settles
  through scanlines, in the theme's ink, and the first frame comes up
  under it; with effects off (`m`) the box is simply blank until the
  frame arrives. When the host renumbers a tile's pane, the tile
  **follows it** to its new address (the route changes, the focus and
  the arrangement stay); when the pane is gone, the tile closes with a
  word, and no other tile changes pane: one pane killed closes one
  tile. What says which pane a tile is for is something fetched since
  the tile opened: a frame, a listing, or the host's answer to a fit. A
  tile added to a view that already held a listing takes that listing's
  word provisionally, and the next listing settles it; a frame the page
  kept for an address says nothing, since it may be of the pane that
  sat there before. A view opened on a place the host has renumbered
  since (the desk, the browser's history or a row drawn a moment
  before still naming it) follows its pane the same way: once the
  tile's read, or a listing fetched since it opened, says nothing is
  numbered there any more, the tile goes to wherever the listing has
  its pane, and closes only when the pane is in no listing; it never
  stays on the empty place saying there is no such pane. All of this belongs to the pane view and not to one
  layout of its tiles, so it is still known after the number of tiles
  changes (the rules are `web/src/term/follow.ts`).
- **Tiles** share the area in one of the Android arrangements: two panes
  have a `row` and a `column`; three add `main-left` (a main pane with
  the others stacked beside it) and `main-top`; four add a `grid`. `▦`,
  or `l`, cycles the ones that make sense for the count. A wide window
  starts with the row, a tall one with the column. **With one tile, `▦`
  (or `l`) lays out the strip**: every pane of the strip opens as a
  tile, the pane you were looking at keeping the focus. The panes
  parked for later are not the strip's: they stay in their row and are
  not woken. The arrangement is the one the view last had for that many
  tiles, else an even one: a grid from four tiles, below that the row
  or the column. A strip of more than eight opens the eight along it
  from the pane shown, coming round past the end as `]` does; the rest
  stay tabs. This is not the zoom: `z` from one tile brings back the
  tiles the zoom came from, or the panes of the pane's own window; `▦`
  is the whole strip. The button is off with one tile only when the
  strip holds no other pane, and its label says so. Nothing is written
  by it, so a reader has it too; as with any tile, a writable pane's
  window is then sized to its tile (see *Size*).

  ```mermaid
  stateDiagram-v2
      one: one tile
      several: two or more tiles
      [*] --> one: a pane opened alone, or z on a tile
      one --> several: ▦ / l · the strip's panes, up to eight, the shown one focused
      one --> one: ▦ / l · nothing else in the strip (button disabled)
      several --> several: ▦ / l · next arrangement
      several --> one: z
      one --> several: z · the tiles the zoom came from, or the window's panes
  ```
 The bar between two
  tiles drags, and no tile goes under fifteen percent. Drag a tile's
  header, or a tab from the strip, onto another tile: its middle swaps the two; its upper, lower,
  left or right part splits that tile's place that way, the dragged pane
  on that side, and the half it will take lights up while you hover. The
  dragged pane's old place closes up, every share is equal again, and
  `▦` goes back to the presets. Dropped on a **divider** instead, the
  pane goes across that divider's split: a divider between columns lays
  it across the split's whole width, as a row on top or at the bottom by
  the divider's half you drop on; one between rows, down its whole
  height, left or right. While a header is dragged the dividers widen
  and the half the pane will span lights up with *across* or *full
  height*. Along each **inner edge** of a tile, just inside the divider's
  grip, is a strip: under the pointer it shows `»` (`«` `˄` `˅`), the
  pointer becomes a one-way arrow and a label says what a click does,
  which is laying the tile across the whole view, its width from a side
  edge, its height from a top or bottom one, on the side its middle is;
  `e` and `E` do the same for the focused tile. A tile already across has
  no strips on that axis; `×` in a header, or `x`, closes
  the pane on its host after asking `y` / `n` on the header, where the
  agent allows it and the pane is writable (see
  [new panes and sessions](new-panes.md#closing-a-pane)), and otherwise
  closes the tile. The arrangement is the browser's own, except for one
  window's panes (below).
- **One window's panes stay in step with it.** When the tiles are every
  pane of one window, they open as the host has the window, and a change
  there (a split resized at the host, another client's arrangement)
  shows here within a few seconds. What you change here goes to the host
  as the window's layout: a divider dragged, a swap, a drop, `▦`. The
  agent swaps the panes into the order you made, because tmux fills a
  layout's places in its own pane order, and lays the window out; with
  it is also sized to the view where the token may write it.
  Moving panes changes their indexes, so their addresses: the view
  follows its panes by id and rewrites its address. Moving them needs a
  write grant on every pane of the window; with a read-only one among
  them the tiles follow the host, `▦` is off and a drop says why.
  This fit is the one that **means to move panes**, and says so
  (`"move": true`, on a host that lists `move`): a fit without that
  word never moves a pane.

```mermaid
sequenceDiagram
    participant V as View
    participant H as Hub
    participant A as Agent
    participant T as tmux
    V->>H: GET /v1/panes (window_layout)
    Note over V: every pane of one window: the tiles take the host's layout
    V->>H: POST resize {scope: window, layout by pane id, move}
    H->>A: resize, arrange (write on every pane of the window)
    A->>T: swap-pane into the layout's order, select-layout
    A-->>H: ok, audit line
    H-->>V: 200, the window's panes at their new addresses
    Note over V: the route follows the panes by id
```
- A tile's **header** follows its tab's rules and names the pane, its
  address, its size, its mode and the lens's word: a waiting pane's
  header glows in the ink with the name bright and the glyph a chip,
  never a filled bar; the focused tile has the accent bar along its
  header's top, the same bar as under its tab, and its name in bold. **A tile shows its directory's
  [colour](colours.md)** in three places: a rule at the header's left,
  a tint on the header's ground with a line of the colour under it,
  and a glow of the colour inside
  the screen's edges, which leaves the middle of the screen the theme's
  ground so a program's own colours read as they are. A waiting header
  keeps the colour under its glow, a working pane's colour steps back
  (a fainter header and a fainter glow), and a pane without a
  directory, or with its
  colour taken away, is drawn plain. The window view's cells are drawn
  the same way. At its right, before `_` and `×`,
  a writable tile on a host with preview roots counts the repository's
  changes (`⎇ +3 ~5 −1`, `⎇ ✓` when clean, nothing outside a
  repository); a click on the count opens the changes window (see
  [changes](changes.md)). `_` minimises the tile: its pane is parked for
  [later](notifications.md#later) and its tab goes to the row above the
  keys (below); on the last tile the next awake pane takes its place.
  It is disabled, with the reason, on a read-only pane and on a host
  whose agent is older than the mark. The controls sit in the top row,
  at the right, as icons: `▦` the next arrangement (with one tile, the
  strip laid out) and `⊞` equal shares (with several tiles), `▮` direct typing (see [direct](direct.md)), `⎇` the
  changes window over the tile on a host with preview roots (see
  [changes](changes.md)), `⊡` zoom.
- **Size**: a writable pane always follows its tile (see [the host
  follows the browser](#the-host-follows-the-browser)); there is
  nothing to turn on. The header shows the pane's size, which is the
  tile's. `⊞` or `=` gives every split equal shares; with the tiles
  every pane of one window, the host follows.
- A click on a cell the pane no longer has, right of or below its size
  on a frame the host has since shrunk, is not sent; a wheel notch there
  turns at the nearest cell the pane has.
- A click on the row the program waits on, the cursor's row as the
  listing reports it (or the last row with text, from an older agent),
  focuses the input line, after whatever the click did in a pane that
  has the mouse: so clicking Claude Code's `❯` box or a shell's prompt
  means *type here*.
- **Copy a block.** The screen is made of blocks, as Claude Code prints
  them: the rows down one bar (`│`, `┃`, `|`, `>`), a `●` or `❯` row with
  the rows indented under it, a `⎿` result with its rows. Under the
  pointer a block shows `⧉` over its first row's marker; a click on it
  puts the block's text on the clipboard, without the bar, the marker
  and the indent, and a toast says how many rows. The click reaches the
  pane as nothing, mouse mode or not.

  ![a block's mark under the pointer](images/web-copy-block.png)
- <a id="the-add-menu"></a>The **add menu**, `+` after the last tab or
  the `+` key, is built from the listing the page already holds and
  offers, in this order: **+ pane**, one more pane beside the focused
  one on its host, where you may type there; **+ session** on the
  focused pane's host, where its agent starts sessions; a rule; the
  **minimised** panes; a rule; every other readable pane the view is not
  showing, grouped by host and session in the listing's order, each as
  its glyph and name with the place dimmed after it. The focused pane
  and the open tiles are not listed. An entry the token or the host does
  not allow is dimmed with the reason, *read only* or *no sessions
  here*. `+ pane` closes the menu and puts an **empty tile** where the
  new pane will stand — one more tile, or the focused tile's place when
  eight are open — with nothing made on the host yet. In its middle the
  tile asks where the pane starts: *here* first, where the focused pane
  stands; the host's other directories and the ones this browser
  started a pane in lately, each as a folder in its own colour; and
  last, a little apart, `~  home`. `1`–`9` or a click picks a
  directory, `0` picks home, `↑` `↓` and `Enter` walk the rows, and the
  tile becomes the pane; `Esc` or its `×` takes the tile away and
  nothing was made. Where the host names the AI CLIs it has, the tile
  also shows what the pane begins with: cards to the left of the rows,
  a shell and each CLI with its mark, the ones not installed set back.
  One card is chosen, by a click or its letter, and the browser
  remembers it; a pick of a row starts the pane there with it (see
  [new panes](new-panes.md)).
  `+ session` asks the hub and opens the new pane
  beside the others; a pick of a listed pane asks nothing and becomes
  one more tile, focused. With four tiles open the menu's heading says *four open: a
  pick replaces <the focused pane>* and the pick swaps into the focused
  tile, as a tab does. `Esc` closes the menu. The menu never scrolls
  sideways: a long place after a name is cut with an ellipsis, as is a
  long name or place in the go-to dialog.

  ![the add menu](images/web-add-menu.png)
- The **minimised row** is the panes parked for
  [later](notifications.md#later), less the tiles: every parked pane the
  page lists, oldest parking first, as a tab right above the key row
  with `☾`, its name and, dimmed, the glyph of what waits underneath
  (`☾ · !`), painted from the listing as the strip is. `_` on a tile's
  header, or `-` or `d` on the focused tile, parks the pane on its host
  and takes the tile out of the arrangement; its tab leaves the strip for
  the row. So does a pane parked from anywhere else, the list's `d`, the
  inbox row, the phone, `muxway client later` or the MCP tool: a tile
  whose pane another client parked leaves for the row within a listing's
  read, on every client. **A mark is its pane's, not its address's:**
  the host renumbers a window's panes when the view arranges it, and a
  parked pane numbered onto an address a tile held closes no tile and
  is not woken; a mark asked for here stays with the pane it was asked
  for, wherever it is numbered next. A click on the row's tab wakes the pane and
  brings the tile back, focused, as does its entry in the add menu; with
  four tiles open it takes the focused tile's place. The row's tab also
  drags into the view, as a tab of the strip does, and the drop wakes
  the pane and places it in one action: the middle of a tile gives it
  that tile's place, an edge brings it in beside while there is room for
  one more, a divider lays it across that split. The wake is the one
  request a click sends, and it goes only when the pane is placed: a
  drop on its own row or the keys, or one refused (a divider
  with eight tiles open), leaves the pane parked, so no tile ever holds
  a pane that is still parked and not being woken. A tab the token
  cannot wake (a read-only pane, or a host whose agent does not park)
  does not drag, and its title says so; the hub refuses a reader's wake
  whatever a page draws.

  ```mermaid
  sequenceDiagram
      participant O as owner
      participant R as minimised row
      participant V as view (tile or divider)
      participant H as hub
      participant A as host agent
      O->>R: press a tab of the row and drag
      R->>V: dragging = its address
      O->>V: drop on a middle, an edge or a divider
      alt the drop places the pane
          V->>H: POST /v1/panes/{address}/later {"later": false}
          H->>A: forward (write grant checked)
          A-->>H: 204
          V->>V: the tile takes its place, focused
          H-->>V: listing: later gone, the tab leaves the row
      else refused, or dropped where nothing takes it
          V->>R: dragging = null, the pane stays parked
      end
  ```

  **The strip and the row take each other's drags.** Drag a tab of the
  strip, or a tile's header, onto the minimised row and its pane is
  parked, exactly as `_` parks it: a tile leaves the arrangement, the
  tab leaves the strip, and it joins the row last, the row being oldest
  parking first. A pane that waits is parked all the same, and the last
  tile makes way as it does for `_`. While such a drag is on, the row
  is drawn as the target (`☾ park for later`); with no parked pane it
  is not drawn otherwise, so for the length of the drag it is laid over
  the lower edge of the tiles, where nothing moves under the pointer.
  The other way, drag a tab of the row onto the strip: a mark shows
  where it lands, as for a tab of the strip's own, and the drop wakes
  the pane and makes it a tab there. **No tile opens:** the view, its
  focus and its arrangement stay as they are, which is the one state a
  click on the row's tab cannot give. The place is kept as a dragged
  tab's is. Each drop is one request, the one `_` or a click on the
  row's tab sends. The row is no target for a pane the token cannot
  park, and a tab's title says so; the address a drop acts on is the
  one its drag started from in this page, so a drop from another page
  or program does nothing.

  ```mermaid
  sequenceDiagram
      participant O as owner
      participant S as strip
      participant R as minimised row
      participant P as pane page
      participant H as hub
      participant A as host agent
      Note over O,A: strip → row
      O->>S: press a tab and drag
      S->>P: dragging = the tab's address
      P->>R: dropping = address (the token may park it)
      R->>R: draws the zone, also when it has no tabs
      O->>R: drop
      R->>P: onPark(address)
      P->>H: POST /v1/panes/{address}/later {"later": true}
      H->>A: forward (write grant checked)
      A-->>H: 204
      P->>P: the tile, if there was one, leaves; the tab is last in the row
      Note over O,A: row → strip
      O->>R: press a tab of the row and drag
      R->>P: dragging = its address
      P->>S: incoming = address
      S->>S: insertion mark between two tabs
      O->>S: drop
      S->>P: onIncoming(address, before)
      P->>H: POST /v1/panes/{address}/later {"later": false}
      H->>A: forward (write grant checked)
      A-->>H: 204
      P->>P: the tab stands at the mark; no tile opens, focus and arrangement stay
  ```

  ```mermaid
  stateDiagram-v2
      [*] --> tab: awake, in the strip
      [*] --> parked: in the row
      tab --> tile: click, or a drop into the view
      tile --> tab: the tile is closed
      tab --> parked: dropped on the row
      tile --> parked: `_`, or its tab or header dropped on the row
      parked --> tile: click, or a drop into the view (wakes)
      parked --> tab: dropped on the strip (wakes, no tile)
      parked --> parked: the hub refuses the wake (toast)
      tab --> tab: the hub refuses the mark (toast)
  ```

  A parked pane
  opened from the list, the inbox or a link is woken as it opens. The
  last tile minimises too: the next awake pane of the strip takes the
  tile, the one `]` would show, or, with none awake, the view goes back
  to the list, the desk saying so (`view: "list"`, see [the
  desk](desk.md)). The row is not drawn while it is empty. Because the
  row is the host's mark, every client shows the same one and a reload,
  a hub restart or an agent restart keeps it, with nothing in the desk;
  the fit of a parked pane is kept and released like a closed tile's,
  when the view is left. Minimising is a write under the write grant: a
  reader sees the row and the marks, `_` is off for them with the
  reason, and a parked pane they open stays a tile, its name leaning
  under `☾ later`.

  ![a minimised pane](images/web-minimised.png)
- **Zoom** is one view at two distances, not two views: `⊡`, `z` or a
  double-click on a tile's header or its tab open that pane alone,
  and the same again bring back the tiles it came from, in their places,
  arrangement and shares, focused on it. A double-click on the screen
  is the browser's, it picks the word under the pointer to copy, and
  zooms nothing. A pane opened alone brings the
  window's panes side by side in the window's order, up to eight, less
  the ones parked for later, which stay in the row above the keys (a
  window of one pane, or one whose other panes are all parked, shows
  its mirror layout instead); a pane parked while it was shown alone
  does not come back with the others either. `w` opens the
  window's mirror layout. The zoom is drawn like a channel change: the
  tile switches off to a bright line that travels to its new place and
  opens there (see *Look and motion*).
- A pane that exits (`exit` in its shell, say) leaves the view by
  itself within a second, with a toast saying which: among tiles the
  others close up, alone it takes you back to the list.
- While a fit is on its way to the host, a tile keeps the last frame it
  had instead of the host's answers at the old size, for three seconds
  at most, so switching panes does not flash a smaller screen.
- `]` and `[` go to the next or previous pane: the next tile, or with
  one tile open the strip's neighbour shown in it (the phone's swipe),
  coming round at either end; a parked pane (`☾`, see
  [later](notifications.md#later)) is not on the way, being the
  minimised row's, and only its tab there, the add menu, the list or the
  inbox brings it back;
  `1` to `4` focus a tile by number, `Enter` opens it alone.
- The **command row** under the key bar is for the program in the
  focused pane, one row that scrolls sideways. When the pane is Claude
  Code's it carries the slash commands typed most: `/clear`, `/compact`,
  `/rename`, `/model`, `/resume`, `/usage`, `/context`, `/help`, behind
  Claude's spark. When it is a shell it carries starters, `exit`,
  `htop`, `claude`, `claude -c`, `codex`, `gemini`, `git status`, `ls`,
  `clear`, behind a `$`, and after a bar the last eight lines sent to a
  shell from this browser, newest first, kept by the browser. A button
  sends its command and `Enter`, as the input line does; `/rename` fills
  the input line and leaves the name to you. Any other program gets no
  row. The window view has the same row for its focused pane.

![the command row for a shell](images/web-command-row-shell.png)
![the command row for Claude Code](images/web-command-row-claude.png)

![tiles](images/web-tiles.png)
![the list with two panes picked](images/web-list-picked.png)

## The lens

An `idle` notice while the pane's screen still moves, in the last ten
seconds, counts as working: Claude is at its prompt but its background
tasks still print, so the pane is not waiting on you and no toast is
shown for it. The working mark is a turning ring, drawn rather than
typed, the same in every font. A toast names the pane as its tab does,
with the place after it, and sits level with the key row while an input
line is on the page.

A lens knows one AI coding agent's screen and tells the rest of the
client what its pane is up to. The client names Claude Code as
[above](#what-a-pane-is-called) and the other harnesses by their command
(Codex, Gemini, Antigravity, OpenCode, Copilot, aider, goose, Amp,
Cursor; Gemini, Antigravity and Copilot by their names in the title when
they run under `node`); the
Claude Code lens, which reshapes the screen, is the one there is. A pane
of any named agent is **waiting for you** when the listing carries a
notification; **working** when the last event the hub sent for it was
`working` (the hook on a submitted prompt, or the host's watcher seeing
the screen move) or, while a tile reads it, its screen changed in the
last ten seconds; **done** when it does neither and its listing carries
`done_at`, a turn that ended and was not set to work again (see
[notifications](notifications.md#a-turn-that-ended)); **quiet** otherwise.

**Which tile needs you.** With several tiles open, the status is the
first thing in each header: a filled chip while the pane waits, the
ring while it works, a check in the ink for a turn that ended. The tile
that waits glows whole, its frame and the edges of its screen, and is
the only frame that glows: the focused tile has the accent's bar and
the bold name. While a tile waits the others step back, the focused one
not at all, a done one a little, the rest to a half; when nothing waits
nothing is dimmed. A header too narrow for everything gives up the
notice's text first and never the status or the name.

A change this client caused does not count: the first read of
a tile, the reflow after its own resize, the echo of its own input. On
load the client reads the hub's recent events, so a pane that was
working before the page opened shows so at once. Panes that are not
an agent's show notifications the same way and never show "working".
tmux's own activity flag is not used: it is the window's, shared by
every pane in it.

```mermaid
stateDiagram-v2
    [*] --> Quiet
    Quiet --> Working: working event, or the open pane's screen changes
    Working --> Quiet: a later event that is not a notification, 10 s without a change
    Quiet --> Waiting: notification arrives
    Working --> Waiting: notification arrives
    Waiting --> Quiet: notification cleared (working hook, or input from a client)
```

The lens reads three fields the client already renders as text (title,
command, notification kind) and one number. A pane can at most make
itself look like an agent or look busy.

![the lens](images/web-lens.png)

![a Codex pane in the list, marked, working through the host's watcher](images/web-lens-codex.png)

A question asked with fixed answers (`muxway ask`, see
[notifications](notifications.md#questions-with-fixed-answers)) shows
its choices as buttons: on the pane's header after the kind and text, in
the toast that announces it, and in the inbox row. A click sends the
choice to the asking process through `POST .../answer`; nothing is typed
into the pane, and the attention goes. On a pane you may not write to the
buttons are disabled.

## The window view

A window's `▦ … mirror layout ▸` button in the list, the `▦` entries in
the selector, or `window ▸` above the tiles open the **window view**: every pane of the window you
may read, in tmux's own layout, each scaled to its box. The row above
is the pane view's: `‹` back to the list, then a **tab per pane of the
window** in layout order, drawn as the pane view's tabs are, the
focused one with the accent bar under it; a click
focuses that pane. The
controls at the right are the pane view's ten, in its order, each
disabled where it does not apply here, the tooltip naming each with
its key:

```
[‹] [✳ Claude · fixing the build][bash][! review][ logs ]      [▦][⊞][↺][▮][⎇][⊡][≡]
┌ ✳ Claude · fixing the build · work/0.0 · 98×40 · ⟳ working              × ┐
```

| Icon | Does | Key |
|---|---|---|
| `+` | one more pane: split here, or a new session on a host that starts them (as in the pane view) | `+` |
| `▦` | the next arrangement of the window's panes, on the host: row, column, then main-left, main-top and grid by count, over the shown panes, the hidden ones kept in a thin stack at the right; off while any pane of the window is read-only, since the host's panes move only with the write grant on all of them, above four panes, and with one pane shown | `l` |
| `⊞` | equal shares in every split (the host follows: the way to put a squeezed window right) | `=` |
| `↺` | the host's own layout again | `0` |
| `▮` | direct typing into the focused pane, every key as pressed, as in the pane view (see [direct](direct.md)); off for a read-only pane | `i`, a click on the cell |
| `⎇` | the changes window over the focused cell, as in the pane view (see [changes](changes.md)); the count stands in every writable cell's header; off for a read-only pane or a host without preview roots | `g` |
| `⊡` | the focused pane alone, in the pane view with everything it has | `z`, `Enter`, double-click the header |
| `≡` | go to a pane or window | `p` |

**The window view's own fit never moves a pane.** It sizes the window
to this box and sends the host's own tree with the browser's
proportions; `▦` and `l` are what move panes here, with a request of
their own. A fit is measured against the window as the page last read
it, so one sent just before `▦` could arrive after it: the host then
takes its size, drops its layout (the window has another shape now) and
says so, and the page reads the window again at once. Before
2026-12-04 such a fit laid the window out the old way again, and the
window turned, turned back and turned once more
([protocol](../protocol/v1.md#post-v1panesaddressresize)).

One pane is focused (its tab, a click on its header, or `]` and `[`);
the input line and key bar go to it, and a key's echo is drawn in its
cell the moment the input is answered, as in the pane view. **Zoom is the pane view**: `⊡`,
`z`, `Enter` or a double-click on a cell's header open the
focused pane alone there, with the strip, the input line, the
completions and the command row; from the pane view `⊡`, `z` or a
double-click on the tile's header bring the window's panes back side by side as tiles, and
`w` returns to this mirror layout. Then, in the browser only (a dragged
divider reaches the host, see above):

- drag a divider to change the split,
- `+` and `-` to make the focused pane's text bigger or smaller,
- `x`, or the header's `×`, to hide the focused pane: its tab stays,
  dimmed with a dashed border, and a click on it brings the pane back.

Each cell's header carries the pane's state as a tab does, with
the lens word after the size (`⟳ working`, `! permission: run it?`), and
a pane that waits for you glows in the theme's ink, a shadow around
its cell that moves nothing else.

The arrangement is remembered per window in your browser, and dropped
whenever tmux's own layout changes, so the view never shows a stale
picture; a change of sizes alone is the browser's own
doing and keeps the arrangement. A pane you may not read shows as a
gap. A window that is gone, or not yours to see (its session ended, and
with it every mark on it), says so and offers `‹ pane list` and, where
the host's agent starts sessions and you may write there, `+ session on
<host>`: the same form as the list's, and the new session's pane opens.

![window](images/web-window.png)
![window, rearranged](images/web-window-local.png)

## The selector

`p`, or `≡` in the header, opens the selector over any view: type part
of an address, alias, command or title; panes that need you come first;
`Enter` jumps. Windows with more than one pane are listed too.

![selector](images/web-selector.png)

## One view, no boards

Until 2026-10-25 a **board** (`/b/…`) kept a free arrangement of panes
in the browser. The owner chose one view: the tiles took the board's
free arrangement (drag a header onto a tile's edge) and the board went.
A bookmark of a board opens its panes as tiles once, up to four, and the
board kept in the browser is forgotten with it.

![tiles: one dropped below another](images/web-drop.png)

## Several hubs

A hub gathers hosts; a person with a hub at home and one at work has two
addresses and two sign-ins. The browser remembers the other hubs in the
**hubs** box (`H`, or *hubs* in the profile menu), signs in on each
hub's own page once, and from then on **this page lists and opens the
panes of every hub it is signed in on**: the list groups them by hub,
and a pane of another hub opens as a tile beside this hub's, is read
from, typed into, resized and watched on its own hub.

```
┌ hubs ────────────────────────────────────┐
│ ▸ home   https://hub.example.com   here   │
│   work   https://work.example.com  [go] × │
│ name: ______  url: https://______  [add]  │
└──────────────────────────────────────────┘
```

![hubs](images/web-hubs.png)

The hub serving the page is the first entry, shown by its host until you
name it (click the name to rename; `Enter` keeps it). **add** takes a
name (`a-z`, `0-9`, `-`, up to 32) and an address, which must be an
`https://` origin, or `http://` to this machine, with nothing after the
host and no credentials in it; nothing is fetched to check it. **go** is a
plain navigation to that hub's own page, where that hub signs you in
itself and sets its own session cookie; with more than one hub known, the
header shows the current one's name beside the brand. **×** removes a
link.

**The list with several hubs.** Each hub has its line, `═══ work ═══`,
above its hosts; with one hub the line is not drawn. A hub the page is
not signed in on says *not signed in* beside its name, with a **sign
in** link to that hub's own page, and nothing under it; one that cannot
be reached says *unreachable*. Once signed in there, come back: its
hosts, sessions, windows and panes are listed under its line, refreshed
like this hub's, with `+ pane` and `+ session` where that hub's grants
allow them. The window view (mirror layout) is this hub's own: a pane of
another hub has no window button and `w` does nothing for it.

![two hubs listed](images/web-every-hub.png)

**Naming a pane of another hub.** Everywhere the page keys panes by
address (the route, the tiles, the strip, the selector, the add menu) a
pane of another hub is `<hub name>~<address>`: `/p/alice-laptop/work/0.0,work~bob-server/ops/0.0`
opens one pane of each side by side. This hub's panes keep their bare
addresses, so every bookmark stands. Renaming a hub in the box renames
its panes' addresses in your bookmarks too.

![one pane of each hub, side by side](images/web-side-by-side.png)

**How it works: peers.** A browser keeps a session cookie per origin and
the hub's cookie stays on its site, so a page on hub A could not call hub
B. The hub owner names the other hub as a **peer**: `muxway hub serve
--peer https://work.example.com` on each, naming the other. A hub with
peers sets its cookie `SameSite=None` (still `Secure`, `HttpOnly`), so
the browser sends it from a peer's page, and answers a peer's preflight
with that origin echoed, credentials allowed and `X-Muxway-Client` among
the allowed headers; its web page's content security policy lets it
connect to the peers. The page asks every hub of the box for `/v1/hosts`
and `/v1/panes` with the browser's cookie for each, keeps one event long
poll per hub, and sends every call for a pane to the hub it belongs to.
Nothing is relayed: no hub ever holds another's credential.

```mermaid
sequenceDiagram
    participant B as browser on hub A's page
    participant A as hub A (--peer B)
    participant W as hub B (--peer A)
    B->>A: GET /v1/panes (same origin, cookie)
    A-->>B: panes
    B->>W: OPTIONS /v1/panes, Origin: A
    W-->>B: allow A, credentials, X-Muxway-Client
    B->>W: GET /v1/panes, Origin: A, cookie (SameSite=None)
    W-->>B: panes (signed in on B before), or 401 → the "sign in" link
```

The list lives in the browser's storage under the origin of the hub
whose page you added it on, so each hub's page has the hubs added
there. To have the same list on both, leave *carry this list along when
going* on: **go** then puts the names and addresses in the address's
fragment (`#hubs=…`). The other hub's page reads it once, strips it from
the address bar, and keeps what is well shaped and new to it **apart
from the list**, in the tab, until you decide: once signed in there,
the hubs box shows each carried entry with **add** and **ignore**, and
nothing is a link until you add it. Before sign-in the box only says how
many wait. That is all that ever travels: no token, no cookie, no
referrer.

```
┌ hubs ────────────────────────────────────────────┐
│ ▸ work   https://work.example.com   here          │
│ ┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄┄ │
│ carried in the link you opened, not in your list  │
│ until you add them:                               │
│ ? home   https://hub.example.com   [add] [ignore] │
│ name: ______  url: https://______  [add]          │
└──────────────────────────────────────────────────┘
```

**The decision.** On 2026-10-24 the owner had hubs stay separate: one
hub per page, one sign-in each, no page talking to two hubs. On
2026-10-27 he reversed it ("I mean all the hubs on all servers. Go and
implement all of that"), with the consequence in front of him: a peer's
page that is compromised can act on this hub as the signed-in person,
because the browser sends the cookie there and the hub lets that page
add the header. So peers are hubs the same owner runs, named one by one
on the command line; a hub with no `--peer` behaves exactly as before,
and a page on any other origin still gets nothing (see
[security](#security-considerations)). On Android the app holds a token
per hub in its keystore and lists every hub's panes together; see
[muxway-android/docs/features/connect.md](https://github.com/notmarkopadjen/muxway-android/blob/main/docs/features/connect.md).

## Admin

For a principal with the admin grant, *admin* in the profile menu opens
`/admin`: the hub's log tailing live, tokens and users with *create* and
*revoke*, connected clients with *end*, and the address lists. Anyone
else sees no entry, and `/admin` says *not yours to see*. See
[the admin overview](admin.md).

## Keyboard

The pane view has three states, one at a time, said in the input row:
the **page**, where a key is one of the shortcuts below; the **line**,
where keys write the input line (`:` or a click on it); and **direct
typing**, where every key goes to the focused pane as pressed (`i` or a
click on the tile; the prompt shows `▮`, the status bar says so and the
pane's cursor is a block). See [direct typing](direct.md).

| Key | Does |
|---|---|
| `j` / `k` | move the selection down / up |
| `space` | pick the selected pane, up to four |
| `Enter` | open the selected pane, or the picked ones side by side |
| `Esc` | back to the panes; or leave the input line (first closing its completion list) |
| `/` | filter panes |
| `i` | direct typing: every key goes to the focused pane as pressed, `Esc` included; `Shift+Esc`, a click on the line or the `▮` button leaves; a click on the tile turns it on too (see [direct typing](direct.md)) |
| `:` | focus the input line |
| `Enter` / `Shift+Enter` | input line: send / a new line |
| `Tab` | input line: take the highlighted completion; from an empty line, `Tab` goes to the pane |
| `↑` `↓` | input line: pick a completion; from an empty line, the key goes to the pane, as do `←` `→` `PageUp` `PageDown` `Home` `End` |
| `Shift+Esc` | input line: send `Escape` to the pane and keep typing; direct typing: leave it |
| `K` | the keyboard: a window with a full terminal board for the focused pane (see [the keyboard](keyboard.md)); `Esc` closes it |
| `v` | speak: record a clip for the hub's transcriber, onto the input line; held, it records until released; tapped, `v` again stops; `Esc` drops it |
| `p` | selector: go to a pane or window, or start a session on a host |
| `I` / `o` | the [inbox](inbox.md): every pane that waits for you, oldest first, the parked ones last; `Enter` opens the selected one (and wakes it) / open the oldest waiting pane that is not parked |
| `d` | minimise: park the focused tile's pane, or the selected row's, for [later](notifications.md#later); the tile leaves for the row above the keys and its tab for the row's, with `☾`, and no toast, flash or notification calls for it; a click on it there, opening it, typing, an answer or a mail wakes it; off on a read-only pane and on a host older than the mark. The window view: park or wake the focused cell's pane, whose cell stays |
| `+` | the list: one more pane in the selected row's window, asked for in an empty tile that opens alone. Tiles: the add menu |
| `1`–`9`, `0`, `↑` `↓`, `Enter`, `Esc` | on the empty tile of a new pane, while it has the focus: a directory by its number, home, walk the rows, pick the one they stand on, no new pane |
| `s` `c` `x` `a` `g` `p` `o` | on the empty tile, where the host names its starters: choose what the next pick begins with, a shell, Claude, Codex, Antigravity, Gemini, Copilot or OpenCode, when the host has it; nothing is made |
| `-` | tiles: minimise the focused tile, as `d` does; a click on its tab in the row, or its entry in the add menu, wakes it and brings it back; on the last tile the next awake pane takes the tile, or, with none, the view goes back to the list |
| `S` | a new session on the selected row's host (or the first that allows it): a one-line form, `Enter` starts, `Esc` cancels |
| `f` | fit: the host pane (window view: the window) follows the box |
| `r` | fit again: this client's size, after another client sized the window |
| `]` / `[` | next / previous pane: the tile, or with one tile open the strip's neighbour shown in it (window view: pane), coming round at either end; a parked pane is passed over |
| `Ctrl+]` / `Ctrl+[`, `Cmd+]` / `Cmd+[` | the same from anywhere: the line, direct typing (which stays on) and the window view; never sent to the pane (see [direct typing](direct.md)) |
| `}` / `{` | move the focused pane's tab one place right / left along the strip as it is drawn (or drag it); the order is kept in the browser |
| `1`–`4`, `l`, `=`, `x`, `F`, `z`, `w` | tiles: focus one, next arrangement (with one tile: the strip's panes laid out as tiles), equal shares, close (the pane on its host, asking, where allowed), fit all, zoom (one pane alone, or the window's panes side by side; or double-click the header or the tab), the mirror layout |
| `Enter` | tiles: with several open, the focused one alone (as `z`) |
| `N` | name the focused pane: its alias, `a-z 0-9 -` up to 32, the name everywhere and an address for agents (`host/@name`); `Enter` saves, `Esc` leaves, empty takes it away (see [what a pane is called](#what-a-pane-is-called)) |
| `T` | the messages window: what panes said to panes, mail and typed, across hosts; `Enter` or `⇆` lays the two side by side, a click on a mail row opens the mail window (see [talk and mail](#talk-and-mail)) |
| `M` | the mail window for the open pane with its line focused: its mail in full, and a message for its process or its partners, never typed; `L` inside it lays the pane beside the line's target |
| `L` | lay the pane the focused tile talks with beside it (the header's chain does the same) |
| `e` / `E` | tiles: lay the focused tile across the whole view's width / height, on the side its middle is |
| `g` | tiles: the changes window over the focused tile, git's view of its repository, on a writable pane of a host with preview roots; `g`, `Esc` or `×` closes it, `_` folds it to its bar (see [changes](changes.md)) |
| `s` | the share window for the focused pane: its live shares with *revoke*, and a link and a password for one person to watch it read-only, with the link as a code to send (see [share](share.md)); `Esc` closes |
| click, Shift+click on a name | a writable shell pane on a host with preview roots: a name of the pane's directory on the screen; a directory is entered, a file opens as *a file opens with* says / only the quoted name goes onto the pane's line (see [shell helper](shell-helper.md)) |
| `Right`, `Ctrl+Right` | with a ghost word after the cursor, direct or on the line: accept it whole / its first word; without one, the pane's keys (direct) or the caret's move (line) |
| `x`, `z`, `0`, `=`, `+`, `-` | window view: hide, this pane alone (or `Enter`, double-click the header), host layout, equal shares, bigger, smaller |
| `g` then a letter | jump to the first host starting with it |
| `t` | next theme: amber, green, paper |
| `H` | hubs: the other hubs this browser knows; `go` is that hub's own page and sign-in, once; the list then shows every hub's panes |
| `?` then `font` | screen font: 11 to 20 px, the cell fit sizes the host by; changing it fits every pane shown again, since the same box holds other columns and rows at it |
| `m` | effects on / off |
| `?` then `notifications`, `names`, `suggest`, `narrow`, `forget`, `a file opens with` | the settings in the help overlay: browser notifications on / off, the shell helper's names and ghost word, the footer narrowing to the buttons used last week, forgetting the lines this browser sent, and what a click on a file name does |
| `?` | help |

Everything is reachable by touch too; on a phone the list and the pane
stack and the key bar wraps.

## Look and motion

Three themes, chosen with `t` and remembered by the browser: amber, the
default, phosphor green, and paper for daylight. The page powers on like
a tube, and so does every window over it (help, the hubs, go to a pane,
the keyboard), which powers off the same way backwards; scanlines and a faint vignette stay, glow sits on borders,
headings and anything focused, new lines in a pane burn in, badges for
questions and permissions pulse, and a theme switch re-syncs the
picture. Every move of the tiles is drawn as the browser's view
transition (`web/src/term/drawn.ts`): while a move is on each tile, or
each cell of the window view, carries a `view-transition-name` (the
zoomed tile `mx-zoom`), and the stylesheet animates the snapshots: a
tile that moves slides to its place with a brightness retrace, one that
leaves switches off to a line, one that comes powers on, and the zoomed
tile switches off, travels as a line and opens where it lands. That
covers the zoom, a header dropped on a tile or a divider, `l`, `=`,
`e` / `E`, a tile minimised or restored, and in the window view `=`,
`↺`, a pane hidden or brought back and `▦` (the host's new layout is
drawn when it arrives). Divider drags follow the pointer and are not
drawn. A tile waiting for its size says *sync* with a band rolling down
its picture. All of it is CSS driven by tokens in `web/src/styles/tokens.css`
and `motion.css`.
`m` turns the effects off, and the operating system's reduced-motion
preference does the same: moves then cut, and *sync* is the word alone.

```mermaid
sequenceDiagram
    participant U as owner
    participant V as pane view
    participant B as browser
    participant H as host
    U->>V: double-click a tile's header
    V->>V: every tile named, this one mx-zoom
    V->>B: startViewTransition(change)
    B->>B: picture of the named tiles
    V->>V: change: one tile in the view
    B->>B: picture again, 360 ms of switch off, travel, tune in
    V->>H: resize (fit), as before
    Note over V: the tile says sync, a band rolls over its last picture
    H-->>V: the pane at size, with the next listing
    Note over V: sync gone, the live picture
```

## Installing it

The client is an installable app: the hub serves a manifest and a
service worker beside the client's files. In Chrome or Edge on a
desktop or an Android phone, the address bar offers *Install muxway*
(or the browser menu does); on an iPhone or iPad, Safari's share sheet
has *Add to Home Screen*. The app then opens in a window of its own,
without browser chrome, with the muxway icon and the theme's background
as its window colour (the colour follows `t`).

The worker keeps the client's own files on the device, the page, the
scripts, the styles, the fonts and the icons, so the app opens at once,
and with no network the shell still opens and its status bar says the
hub is unreachable. It never reads, stores or answers a request to the
API: panes, listings, files, tokens and the session cookie go to the
hub as they always did, and nothing of them lands in any cache.

![the shell opened with no network, the status bar says the hub is unreachable](images/web-pwa-offline.png)

A new build of the client installs in the background and waits; the
status bar then shows `new version · reload`, and a click reloads with
it. Closing every window of the app and opening it again does the same.

```mermaid
sequenceDiagram
    participant B as browser
    participant SW as service worker
    participant H as hub
    B->>H: GET / (first open)
    H-->>B: index.html, the policy allows worker-src self
    B->>H: GET /sw.js
    B->>SW: install
    SW->>H: the page, the assets, the manifest, the icons
    SW->>SW: cache mx-<stamp>
    B->>H: GET /v1/panes (never through the cache)
    Note over B: later, with no network
    B->>SW: GET /p/alice-laptop/work/0.0
    SW-->>B: the cached page and assets
    B->>H: GET /v1/me
    H-->>B: no answer, the shell says hub unreachable
```

## Running without it

`muxway hub serve --no-web` leaves `/` to native clients: with a sign-in
provider configured it still sends a browser to sign in, otherwise it is a
404.

## Building it

The client lives in `web/` (React, TypeScript, Vite; see
`web/package.json`). `make web` rebuilds `web/dist`, which is committed
and embedded by `go build`, so `go install` needs no Node. CI rebuilds it
and fails if the committed output differs from the sources.

## Security considerations

- The service worker is script of the client's own origin under the
  same policy (`worker-src 'self'`); it caches the client's files only
  and steps aside for every request under `/v1/`, so no pane content,
  listing, file, token or cookie is read by it or written to a cache.
  A test reads the cache storage after a session and finds no such
  entry. The hub serves `/sw.js` and the manifest with `no-cache`, so a
  new build replaces the worker at the next open.

- A shared pane's observer holds a cookie of its own, scoped by its
  path to that share's six endpoints, and the page gives the observer no
  input, no file links and no download; what the owner shows over the
  pane reaches the observer from the owner's browser through the hub,
  never from the host. See [share](share.md).
- The client is a consumer of the API with the session cookie; it adds no
  endpoint. Its own risks are in the browser, and the hub's headers close
  them: a content security policy that allows only the client's own
  scripts, styles and fonts, no inline code and no other origin;
  `frame-ancestors 'none'`; `Referrer-Policy: no-referrer`;
  `X-Content-Type-Options: nosniff`.
- Another hub is a link: a name and an `https://` origin (or `http://` to
  this machine) with no path, query, fragment or credentials, checked
  before it is stored and again when a list arrives in a fragment, so a
  `javascript:` or `data:` entry never becomes a link. Going there is a
  navigation the browser makes with no cookie of this hub (a cookie is per
  origin), no referrer (`Referrer-Policy: no-referrer`) and no token (the
  page never has one). The content security policy is unchanged: the
  page still connects to its own origin alone.
- A list carried in a link is a list anyone can write: a crafted link
  could plant a lookalike hub that you later **go** to and hand a token.
  So a carried entry never enters the list by itself. It waits in the
  tab (session storage, gone with the tab), is offered only to a
  signed-in person, and becomes a link only through its own **add**,
  under the same checks as a typed one; **ignore** drops it. Until then
  it is not shown as a hub and has no **go**.
- A click is sent as a button and a cell, never as bytes; the hub checks
  the cell against the pane's size and the agent refuses a pane whose
  program did not ask for the mouse, so nothing is typed by accident.
- Pane content, titles, session and window names and event text are
  rendered as text. The colour renderer turns escape sequences into class
  names and drops everything else. Lint forbids injecting markup.
- A resize is a write on the host: it needs the write grant and the write
  mark, is audited with its size, and is limited to one per second per
  window. A browser arrangement reaches the host as a window's layout:
  as the proportions and the zoom of a window resize. The hub
  parses the layout and the agent accepts one that names exactly the
  window's panes, nothing else. A layout that moves panes, not only
  sizes them, needs the write grant on every pane of the window, checked
  by the hub and, against the live window, by the agent; both audit it
  with `arrange=true`.
- The cookie is `SameSite=Strict` and useless without the client header,
  so a page on another origin can neither read nor use the session. The
  suite proves it from a second origin. On a hub with peers the cookie is
  `SameSite=None`: the browser then sends it to this hub from a peer's
  page, and the hub lets a peer's page add the client header, through the
  preflight it answers for peer origins alone; every other origin keeps
  the credential-less wildcard and the same refusal, which the suite
  proves from the second origin on a hub with peers (specs 41 and 94,
  tests 170 to 172). A peer is therefore trusted with the session: a
  peer's page that is compromised can act here as the signed-in person.
  Peers are hubs the same owner runs, named on the command line; without
  `--peer` nothing changes.
- No request leaves the hub's origin but to the hubs of the hubs box, each
  asked with the browser's cookie for it and nothing of this hub's: no
  fonts, scripts or analytics from elsewhere, and the content security
  policy names the peers and nothing else. A hub that answers 401 is shown
  as not signed in; its refusal moves nothing on this page. Browser
  notifications carry kind and address only.
- A text with newlines is the one new thing the line sends. The hub
  admits the newline and no other control character; the agent delivers
  it through a tmux buffer, never a shell, and the bracketed-paste marks
  around it are written by tmux when the program asked for them, never
  accepted from a client (`ESC` stays refused). A shell without bracketed
  paste runs each line at its newline, as a local paste would.
- Completion is a list in the client plus your own recent shell lines;
  nothing from a pane, a title or the hub enters it, and it never sends by
  itself: `Enter` sends what is typed.
- The narrowed footer cannot be made to send anything new. `mx-used` is
  read back as a filter over the client's own lists: a name in it that
  is not one of the keys or one of that program's commands is dropped
  when it is read and never becomes a button. It holds the names of
  buttons and times, never a typed or sent line, a pane, a host or a
  token; someone at the same browser can read from it which buttons
  were clicked in the last week. A reader's buttons are disabled and
  count nothing.
- The command row sends what you could type: a fixed string from the
  client's own list, or a line you sent before, and `Enter`, to the
  focused pane, under the same write grant and audit as the input line.
  Nothing from a pane, a title or the hub reaches the list; a pane that
  dresses as Claude Code or a shell only chooses which row shows. The
  last eight lines sent to a shell are kept in the browser's storage,
  like boards: do not send a secret as a shell line on a shared
  browser, or clear the site's data afterwards.
- A link's target is pane content, so it is untrusted. Only `http://` and
  `https://` runs become links; `javascript:`, `data:` and every other
  scheme stay text. The address is set as an attribute from the match,
  never built as markup, and the anchor opens with `noopener noreferrer`,
  so the page it opens gets neither this window nor its address. A click
  on a link sends nothing to the host, so a program cannot use one to
  provoke a click at a cell. A pane can print a misleading address, as any
  terminal can; the browser's own address bar shows where it went.
- A spoken clip goes to the hub only, over the session the page has, and
  the hub's checks stand in front of the transcriber: the write grant,
  the WAV header, the size, one clip per five seconds. The clip is kept
  in memory for the request and dropped; the microphone is closed the
  moment recording stops. The transcript is shown on the line before
  anything is sent, so a hostile transcriber gets words on a line you
  read, nothing more, and the input endpoint's own checks apply when
  they go. Recording starts only from a click or a key on the page,
  behind the browser's permission prompt, and the worklet is a file of
  the client's own: the content security policy is unchanged.
- A new pane or session is a shell started on the host, under the write
  grant the hub checks (and, for a split, re-checks on the new pane's
  address); the client sends a direction or a name it validated, nothing
  else, and shows the rows only where the account has a write grant on
  the host and the host allows it. The hub's answer, not the click,
  decides. See [new panes and sessions](new-panes.md).
- Node dependencies are pinned exactly with a committed lockfile and
  installed with `npm ci`. They are a build-time concern: the hub binary
  carries only the built files.

## The key bar and the command row

Under the input line, one row of named keys and one row of commands for
the program in the focused pane. Each is a single row that scrolls
sideways, with no scrollbar to take the room; the wheel over it moves
it. The keys are tinted by group, discreetly, on the border and the
ground only: editing keys (`Enter` `Tab` `BTab` `BSpace` `Escape`
`Space` `Insert` `Delete`), the directions (`Up` `Down` `Left` `Right`
`PageUp` `PageDown` `Home` `End`), the control keys (`C-c` to `C-f`)
and `F1` to `F12`. Commands are tinted by tone the same way: red for
what throws work away (`/clear`, `/exit`, `exit`), green for what
begins something (`/init`, `/resume`, `/plan`, `claude`, `codex`,
`gemini`), blue for what only tells (`/help`, `/status`, `git status`,
`ls`, …), amber for the rest. A starter that launches an AI CLI
(`claude`, `codex`, `agy`) carries that CLI's mark, on the row and in the
completion list above the line; a Codex or an Antigravity pane gets its
slash commands as a Claude pane does, with the mark at the row's head,
and the completion list offers them while the first word is typed. The tints are theme tokens
(`--mx-tint-*` in `web/src/styles/themes.css`), one set per theme.

### After a week the footer narrows

Two rows are some seventy buttons, and most are never pressed. A
browser's first week shows them all. From then on the footer is **one
row** of the buttons clicked in the last seven days: the commands of
the program in the focused pane first, a bar, then the keys. `Escape`
and `Enter` are always there.

![the narrowed footer on a Claude Code pane](images/web-footer-narrowed.png)

`…` at the end of the row brings back both rows in full, and they stay
until `…` is clicked again. A button clicked there is in the row
afterwards, so nothing is ever more than one click away.

![both rows again after …](images/web-footer-show-all.png)

- Commands count per program: `/clear` clicked in Claude Code says
  nothing for Codex or a shell. A pane with a program the client has no
  commands for shows the keys alone.
- The lines sent to a shell (the buttons after the bar of the shell's
  row) are not counted: they are under `…`.
- A week in which nothing was clicked shows everything again.
- The week is read when the view opens or the program in the pane
  changes. While the view stays open the row only grows.
- Only clicks on the two rows count: not the keyboard window (`⌨`), the
  completions above the line, or keys typed on a keyboard.
- *narrow* in the help overlay (`?`) turns it off: both rows, always.
  Clicks are still counted meanwhile.

What was clicked is kept in the browser's local storage as `mx-used`:
when this browser first ran a client that narrows, and for each button
the time of its last click. It is never sent to the hub, and signing
out leaves it, so a sign-in does not start the week again.

```json
{
  "since": 1796256000000,
  "keys": { "Tab": 1796688000000, "C-c": 1796774400000 },
  "commands": {
    "claude": { "/clear": 1796688000000 },
    "codex": {},
    "antigravity": {},
    "shell": { "git status": 1796601600000 }
  }
}
```

```mermaid
stateDiagram-v2
    full: full · two rows, no …
    narrowed: narrowed · one row, commands │ keys …
    all: all · two rows, … lit
    [*] --> full: first week, narrow off, or nothing clicked in the week
    [*] --> narrowed: a week has passed and something was clicked
    narrowed --> all: click …
    all --> narrowed: click …
    all --> all: a click · its button joins the narrowed row
    narrowed --> full: narrow set off
    all --> full: narrow set off
    full --> narrowed: narrow set on, a week passed, something clicked
```

```mermaid
sequenceDiagram
    participant O as owner
    participant F as footer
    participant S as local storage (mx-used)
    participant H as hub
    O->>F: open a pane view
    F->>F: narrowed(what was read from S at start, the pane's program, now)
    F-->>O: one row: commands │ keys …
    O->>F: click …
    F-->>O: both rows in full
    O->>F: click F5
    F->>S: keys.F5 = now
    F->>H: the key, as any key of the row is sent
    H-->>F: accepted
    O->>F: click …
    F-->>O: one row, F5 in it
```

The microphone button `◉` on the input line works two ways: hold it and
release to stop, or click it and click again. It and the *send* button,
which reads *cancel* while a clip records, keep their width, so nothing
under the pointer moves while recording.
