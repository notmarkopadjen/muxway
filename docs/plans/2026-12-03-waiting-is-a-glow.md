# Feature: waiting is a glow, and a tab says whether its pane is in the view

> Issue [#409](https://github.com/notmarkopadjen/muxway/issues/409). The
> owner, 2026-12-03, after mock-ups of four strips, six ways to make a
> waiting tab louder and the whole screen with waiting panes inside and
> outside the layout: **the glow on the boxed-or-bare strip, the headers
> by the same rules**, and *implement it like this*.

## 1. Goal

A waiting tab is filled with the theme's ink and the focused tab is
bold. Among plain tabs the owner could not tell what a filled or a bold
tab means, the directory's colour is lost under the fill, and a tab
with a border on a filled ground does not say whether its pane is in
the view.

After this change the strip says three things, each its own way:

- **in the view**: a box, its border and ground in the directory's
  colour;
- **not in the view**: no box, the mark and the name, stepped back;
- **waiting**, in the view or not: a glow in the theme's ink, the name
  in the theme's brightest ink, the glyph a filled chip. It never dims.

No tab is bold; the focused one keeps the accent's bar. A tile's and a
cell's header follow the same rules: a waiting header glows and keeps
its directory tint, the tint is stronger, and a working pane steps
back.

Out of scope: the pane list, the minimised row's own rules, the toast,
the watch, the other clients (Android follows from the guideline in its
own repository; the glasses and MIDP are monochrome).

## 2. Design

The web client's styles only; no component changes.

- `tokens.css`, `themes.css`: one token, `--mx-ink-bright`, the name of
  a waiting pane: `#fff3c4` amber, `#e9ffe0` green, `#000000` paper.
- `pages.css`:
  - `.mx-tabs .mx-tab`: transparent ground and border. `[data-open]`:
    the raised ground under a 34 % layer of `--mx-dir`, a border of
    `--mx-dir` (the ink without one). Not open and not waiting:
    opacity 0.6. `[data-focused]`: a 4 px bottom border in the accent,
    no bold, no second glow.
  - `[data-state='waiting']` on a tab, a tile's header and a cell's
    header: no ground of its own; `box-shadow: 0 0 10px 1px
    var(--mx-warn), inset 0 0 8px` of the same at 45 %. The name
    (`.mx-tab-name`, `.mx-title-name`) in `--mx-ink-bright` with a
    glow (none on paper). The badge: ink ground, background letter.
    Everything else on the header keeps its own ink, so the rules that
    drew a painted header's marks in the background colour go.
  - The header's tint goes from 18 % to 34 % with a line of the colour
    under it; `[data-state='working']`: 12 %, and its screen's glow
    14 % instead of 30 %.
- `motion.css` is untouched: the waiting tab's edge still flashes.

```mermaid
stateDiagram-v2
  direction LR
  state "bare, 0.6" as bare
  state "box in the directory's colour" as box
  state "bare, glowing" as bareglow
  state "box, glowing" as boxglow
  bare --> box: opened as a tile
  box --> bare: closed
  bare --> bareglow: waits
  box --> boxglow: waits
  bareglow --> bare: answered
  boxglow --> box: answered
  bareglow --> boxglow: opened as a tile
```

## 3. Protocol and API changes

None.

## 4. Security analysis

Styles only. No value from the hub, a host or a pane reaches a style:
the state and the colour name are the attributes the client already
sets from its own tables. No new input, no new request.

## 5. Privacy check

Fixtures and screenshots are the test environment's (`alice-laptop`).

## 6. Test plan

- Spec 88, rewritten: in each theme a waiting tab and header are not
  filled with the ink, glow, carry the bright name and the chip; the
  waiting tab flashes and is at full strength, not bold; a tab in the
  view has a border at full strength; a tab not in the view has no
  border, no ground and opacity 0.6. No amber in the green theme.
- Spec 147: the header's tint is 34 %; a waiting header keeps it and
  glows; a working pane's header is 12 % and its screen's glow 14 %.
- Security: spec 147's existing case (a pane whose directory the token
  was not given is drawn without tint or glow) still holds; nothing
  else is reachable, the change has no input.

## 7. Documentation

`docs/ui-guideline.md` §1.2 (paint, selection) and §1.5 (palette,
colour), `docs/features/web-client.md`, `docs/features/colours.md`.

## 8. Implementation steps

1. Styles and the token.
2. Specs 88 and 147.
3. Docs, the Android issue.

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
  - The focused tile's header keeps its name in bold: the owner's rule
    was about the strip, and the approved mock-up has it.
- [x] Security rules (AGENTS.md section 2) hold: styles only
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated
- Android parity: [muxway-android#128](https://github.com/notmarkopadjen/muxway-android/issues/128)

## Test run

Specs 88 and 147 passed on their own in the main environment. The whole
suite is run by the `e2e` workflow on the pull request, and recorded as
a test run on main after the merge.
