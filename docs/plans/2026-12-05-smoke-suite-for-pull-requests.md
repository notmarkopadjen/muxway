# Feature: a smoke suite for pull requests, the whole suite on main and at night

## 1. Goal

A pull request's checks finish in about a quarter of an hour instead of
well over half an hour; nothing stops being tested, it is tested later.

The owner, 2026-12-05: *"These PR e2e tests are taking way too long. Can
we make a short smoke-test suite for PRs and then nightly for all e2e
tests?"*

Decided by the owner on 2026-12-05:

- The whole suite keeps running on every push to `main`, **and** every
  night.
- A pull request runs a **smoke** suite, not the whole suite split over
  parallel jobs.
- AGENTS.md sections 5 and 6 change with it: a feature is done when its
  own end-to-end tests pass locally and in the pull request's smoke run;
  the whole suite is the run on `main`.

The owner, the same day, of the smoke suite as first built: *"Can we
reduce the PR runtime a bit more?"* So the smoke suite also runs as
three jobs side by side.

Out of scope: making the tests themselves faster (parallel workers
inside one job).

## 2. Design

A CI run of the whole suite took 34 minutes on 2026-12-05; the browser
specs (99 files, one worker) were 21 of them. Everything else stays in a
pull request's run: lint, unit tests, the race detector, the `web/dist`
check and every Go end-to-end test, which is where most security tests
are.

Of the browser specs a pull request runs:

- those `web/e2e/smoke.list` names: the browser security specs (40, 41,
  42) and one spec for each thing nothing else works without (43, 45,
  46, 47, 48, 62, 84, 85, 98);
- those the pull request itself adds or changes;
- all of them, when it changes what the specs share (the helpers in
  `web/e2e`, `web/playwright.config.ts`, `e2e/s5_ui_test.go`).

`scripts/e2e.sh` does this with `MX_SMOKE=1`: it builds the `MX_GREP`
pattern the Go tests already pass to Playwright, from the list and the
diff against `MX_SMOKE_BASE`. An `MX_GREP` given by hand wins.

```mermaid
flowchart LR
    PR[pull request] --> S[smoke: all but the browser specs<br/>+ smoke.list + the specs it changes]
    S -->|green| M[merge]
    M --> W[whole suite on main]
    N[every night] --> W
    W --> R[recorded as a test-run issue]
    W -->|red| F[fixed before the next merge]
```

**Three parts.** `MX_PART` makes `scripts/e2e.sh` run one part:
`security` (the Go tests named `TestSec…`), `flows` (every other Go
test, unit tests and the race detector included) or `browser` (lint,
vitest, the `web/dist` check, the browser environments). A pull
request's run is a matrix of the three; the two Go parts install
neither Node nor Chromium. A last job named `e2e` needs them all and
fails unless each passed: it is the status check `main` requires, under
the name it has today. On `main` and at night the matrix has the one
part `all`.

The workflow: `schedule` at 02:17 UTC beside `push`, `pull_request` and
`workflow_dispatch`; `MX_SMOKE=1` for `pull_request` alone, with the
merge's first parent as the base (the checkout fetches two commits for
that); a newer push to a pull request cancels the run of the one before.

## 3. Protocol and API changes

None.

## 4. Security analysis

- **What is tested later.** A browser spec outside the smoke list that a
  pull request breaks without touching it is found on `main`, after the
  merge, not before. All Go end-to-end security tests and the browser
  security specs 40 to 42 still run before the merge. The security
  cases inside other specs (a read-only account in spec 87, say) run
  after it, unless the spec is changed.
- **The workflow.** No new permission, no new action, no secret. The
  scheduled run has the rights the run on `main` has. `fetch-depth: 2`
  fetches one more commit of the same repository.
- **The pattern** is built from digits read out of file names of the
  repository and a list in it; nothing else reaches the command line.

## 5. Privacy check

Nothing personal: a list of spec numbers, a script, a workflow, docs.

## 6. Test plan

| # | Test | Kind | Expected |
|---|------|------|----------|
| 1 | `MX_SMOKE=1 scripts/e2e.sh` on a branch that changes no spec | by hand | the Go tests all run; the browser environments run the smoke list's specs; the environments with none of them are skipped |
| 2 | The pattern against the names the Go tests ask about (`127-`, `93`, `89-`) and against titles (`145-…`, `960 px`) | by hand | a number matches its own file names alone |
| 3 | The same on a branch that changes a spec outside the list | by hand | that spec runs too |
| 4 | The same on a branch that changes `web/e2e/fixtures.ts` | by hand | every browser spec runs |
| 5 | This pull request's own run | CI | smoke, with its time written here |
| 6 | The run on `main` after the merge | CI | the whole suite, recorded |

No end-to-end test of its own: this changes which tests run, and is
itself checked by the runs it produces.

## 7. Documentation

- `docs/testing.md`: the two suites, the list, the diagram.
- `AGENTS.md`: sections 5, 6 and 7.

## 8. Implementation steps

1. `web/e2e/smoke.list`, `MX_SMOKE` in `scripts/e2e.sh`, `make smoke`.
2. The workflow.
3. Docs and AGENTS.md.
4. Tests 1 to 4 by hand, then the pull request.

---

## Review (after implementation)

- [x] Diff matches the plan, deviations explained here
- [x] Security rules (AGENTS.md section 2) hold
- [x] Privacy check passed: `scripts/prepush-check.sh` clean and diff read
- [x] Docs and diagrams updated

Deviations and what the plan did not say:

- Rows 3 and 4 of the test plan were not run by hand: the choice
  between the list, a changed spec and every spec is a `git diff` and a
  `grep` in `scripts/e2e.sh`, read and not exercised. The first pull
  request that changes a spec, and the first that changes a helper,
  show it.
- The whole-suite path through the matrix (`all`) and the nightly
  schedule first run on `main` after the merge.
- The night's run is recorded like any run on `main`, so a `main` that
  did not change gets a second issue for the same commit.

## Test run

Locally, 2026-12-05, `MX_SMOKE=1 scripts/e2e.sh` in one piece: passed in
10 min 41 s, 375 tests, 6 skipped (the six browser environments none of
whose specs is in the list); the twelve smoke specs took 2 min 27 s.

Pull request #450, at commit `98d7b62`
([run 47568123535](https://github.com/notmarkopadjen/muxway/actions/runs/47568123535)),
the first run in three parts, all passed:

| Part | Tests | Time |
|---|---|---|
| security | 153 | 3.2 min |
| flows | 228 | 4.9 min |
| browser | 7 environments, 6 skipped | 3.5 min |

The pull request's checks took 5 minutes from start to end; the whole
suite took 34 that day.
