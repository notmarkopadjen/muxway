# Feature: a tile shows its directory's colour

> Issue [#405](https://github.com/notmarkopadjen/muxway/issues/405). The
> owner, 2026-12-03, after mock-ups of a tint, a border, a filled header,
> an edge bar and vignettes of several strengths: **the soft vignette at
> half its reach, a little brighter**, and *write the plan and
> implement*.

## 1. Goal

The directory's colour on a tile is a rule two pixels wide at the
header's left edge. With several tiles open it is hard to tell at a
glance which tile is which project.

After this change a tile of a pane whose directory has a colour shows
it in two more places: an inner glow of the colour from the screen's
edges, and a light tint on the header's ground. The middle of the
screen stays the theme's ground, so what a program prints keeps its
own colours and contrast.

Out of scope: the palette, the formula and the pins; the list, the
tabs and the chips, which keep their `▌`; the other clients (Android
has tiles and follows from the guideline in its own repository; the
glasses and MIDP are monochrome).

## 2. Design

The web client's styles only.

- `Pane.tsx`, `Window.tsx`: the colour variable (`--mx-dir`, from
  `colourStyle`) moves from the header to the tile and the cell, so the
  header and the screen both inherit it. `data-colour` stays on the
  header, where the specs read it.
- `pages.css`:
  - `.mx-screen` draws `box-shadow: <its glow>, inset 0 0 35px
    color-mix(in srgb, var(--mx-dir, transparent) 30%, transparent)`.
    The inset shadow is painted over the screen's ground and under its
    text. Without a colour it is transparent, so every other screen is
    drawn as today. The focused screen's own rule keeps the vignette
    beside its stronger glow.
  - `.mx-tile-head, .mx-cell-head` take `background: color-mix(in srgb,
    var(--mx-dir, transparent) 18%, transparent)`. The waiting header's
    paint is a later, more specific rule and wins.
  - The two-pixel rule at the header's left stays.
- Both themes' palettes are used as they are: the dark themes' bright
  entries, the paper theme's dark ones.
- It is not an effect of motion: it is drawn with effects off too.

```mermaid
flowchart TD
    A["a tile's pane"] --> B{"directory with a colour?<br/>(pin, else the formula; not none)"}
    B -- no --> C["drawn as before: no tint, no glow"]
    B -- yes --> D["--mx-dir on the tile"]
    D --> E["header: 2 px rule at the left"]
    D --> F{"header waiting?"}
    F -- yes --> G["the warning's paint, no tint"]
    F -- no --> H["header ground tinted 18 %"]
    D --> I["screen: inner glow, 35 px, 30 %"]
```

## 3. Protocol and API changes

None; compatible. `docs/ui-guideline.md` §1.5 changes: the colour was
*never a block of ground* and *the screen untouched*; the tile's header
tint and the screen's edge glow are now the stated exceptions.

## 4. Security analysis

- Nothing to gain: no request, no data, no input. The colour is what
  the client already works out from a `cwd` the listing gave it, and a
  pin is one of twelve fixed names turned into a fixed CSS variable, so
  no value from the hub or a host reaches a style.
- Authorisation: none new. A reader has no `cwd` and so no colour.
- Logging: none. Dependencies: none.

## 5. Privacy check

The spec's screenshots are of the test environment's synthetic panes.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | A pane without a directory (the read-only one) beside a coloured one | e2e-security | its header has no tint and its screen no coloured glow: nothing is drawn for a pane whose `cwd` the token was not given |
| 2 | A tile whose directory has a colour | UI | the screen's shadow has an inset in the colour; the header's ground is the colour at 18 %; the left rule is still there. Screenshot `tile-colour` |
| 3 | The colour pinned to another entry, then to `none` | UI | the glow and tint follow the pin; `none` draws nothing |
| 4 | The header waiting | UI | the header is the warning's paint; the screen keeps its glow |
| 5 | The paper theme | UI | the same in the paper palette. Screenshot `tile-colour-paper` |
| 6 | The window view's cell | UI | the same on a cell. Screenshot `cell-colour` |

## 7. Documentation

- `docs/ui-guideline.md` §1.5: where the colour is drawn.
- `docs/features/colours.md`: the same paragraph.
- `docs/features/web-client.md`: the tile's entry.

## 8. Implementation steps

1. The variable on the tile and the cell; the two CSS rules; `make web`.
2. Spec `147-tile-colour.spec.ts`.
3. Docs.
4. Review, `make e2e`, the run recorded, the pre-push check.
5. A parity issue in muxway-android.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
  - The header's tint is a layer (`background-image`) over the header's
    own raised ground, not a `background` of its own: the header's
    ground rule comes later in the stylesheet and would have replaced
    it, and mixing into the ground would have changed a header without
    a colour.
  - The screen's glow is kept in a variable (`--mx-vignette`) so the
    focused screen's stronger glow carries it too.
- [x] Security rules (AGENTS.md section 2) hold: styles only, no value
  from the hub or a host reaches a style
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated
- Android parity: [muxway-android#127](https://github.com/notmarkopadjen/muxway-android/issues/127)

## Test run

Spec 147 passed on its own in the main environment at `3747b02` (three
tests; screenshots `147-tile-colour`, `147-tile-colour-paper`,
`147-cell-colour`). The whole suite is run by the `e2e` workflow on
[pull request #407](https://github.com/notmarkopadjen/muxway/pull/407),
and recorded as a test run on main after the merge.
