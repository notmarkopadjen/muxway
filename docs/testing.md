# Testing

End-to-end tests are the main line of defence, and security tests come
first. See AGENTS.md section 6 for the rules; this page describes the
mechanics.

## Test environment

Tests never touch a real machine. Each run starts its own tmux server on a
private socket, a test hub and a test host agent on loopback with throwaway
certificates and tokens, and synthetic panes. Nothing from a developer's own
environment is read.

## A run

```mermaid
flowchart LR
    S[start run] --> E[throwaway tmux, hub, agent]
    E --> T[tests: security first, then features, then UI]
    T --> D[run directory: summary, logs, screenshots, traces]
    D --> R[record the run]
```

Every run writes `test-runs/<timestamp>-<commit>/` (ignored by git):

| File | Content |
|---|---|
| `summary.md` | date, commit, totals, result per test |
| `environment.txt` | tmux, Go and OS versions |
| `results.xml` | JUnit XML, for tools |
| `logs/<component>.log` | full log of hub, agent, tmux and test runner |
| `screens/<test>/<step>.png` | UI tests: a screenshot per step and on failure |
| `traces/<Go test>/<spec>/trace.zip` | UI tests: Playwright trace, opened with `npx playwright show-trace`; one directory per browser environment (`TestUI_WebClient`, `TestUI_Agents`, ...) |
| `report/index.html` | HTML report of the run |

UI tests drive the web client with Playwright. The specs live in
`web/e2e/`; a Go test (`e2e/s5_ui_test.go`) builds the environment, runs
`npx playwright test` against the production build the hub embeds, and
reports each spec as a subtest, so one `results.xml` covers everything.
Specs reach tmux, notifications and the hub through a small control
endpoint the Go test serves on loopback, and a second loopback origin
serves the cross-site attack page. A second Go test in the same file
starts a hub with the transcription tests' stand-in transcriber and
runs the microphone spec against it, with Chromium's fake microphone;
the control endpoint there also breaks the transcriber and counts its
calls. Further Go tests give a spec its own environment where it needs
one: closing panes, arranging a window, the keyboard, and the agents
environment for the inbox, questions with answers and the watcher, whose
control endpoint starts a `muxway ask` in a pane and runs a stand-in
harness under a real one's name. Screenshots land in `screens/<spec>/`,
traces in `traces/<Go test>/<spec>/`.

Locally the suite needs Node 22 and Chromium (`cd web && npm ci && npx
playwright install chromium`); without Node, `scripts/e2e.sh` skips the
web checks and the UI test. With Node it also lints, unit-tests and
rebuilds the client, and fails if `web/dist` differs from the committed
build. `MX_GREP=<pattern>` limits a run to matching specs.

## The smoke suite and the whole suite

The browser specs are two thirds of the suite's half hour. A pull
request does not wait for all of them:

| Run | When | What |
|---|---|---|
| **smoke** | every pull request; `make smoke` locally | lint, unit tests, the race detector, the `web/dist` check, **every** Go end-to-end test (the security tests among them), and of the browser specs those `web/e2e/smoke.list` names plus those the change itself touches |
| **whole** | every push to `main`, every night at 02:17 UTC, by hand (`workflow_dispatch`, any branch); `make e2e` locally | everything |

- `web/e2e/smoke.list` holds spec numbers, one a line: the browser
  security specs, and one spec for each thing nothing else works
  without (sign-in, a pane read and typed into, a read-only pane, a
  notification, the keyboard, the window view, tiles, the strip, a new
  pane). A spec is added to it when what it covers is of that kind, not
  because it is new.
- A spec file the pull request adds or changes runs in that pull
  request, in whichever environment it belongs to.
- A pull request that changes what the specs share (`web/e2e/fixtures.ts`
  and the other helpers, `web/playwright.config.ts`,
  `e2e/s5_ui_test.go`) runs every browser spec.
- A feature's own specs are run locally before its pull request is
  opened (`MX_GREP`), as before. What the smoke suite leaves out is run
  on `main` when the pull request is merged: a red run there is the
  next thing fixed, and its issue (below) stays open until it is.
- The night's run finds what a merge's run does not: a spec that fails
  one time in some, and what changed outside the repository (a browser,
  a tmux, a runner image).

In CI the smoke suite runs as **three parts side by side**, each a job
of its own with its own run directory, check run and artifact: the Go
end-to-end security tests (`MX_PART=security`), every other Go test
with the race detector (`flows`), and the web client's checks with the
browser specs (`browser`). The job named `e2e` waits for the parts and
is the one check a merge needs; the whole suite on `main` runs in one
piece (`all`), so that its record is one issue.

`MX_SMOKE=1` with `scripts/e2e.sh` is the smoke suite; `MX_SMOKE_BASE`
names what the change is compared with (`origin/main` by default; CI
gives the pull request's base). The run's `environment.txt` says which
suite ran and with which filter.

```mermaid
flowchart LR
    PR[pull request] --> S[smoke: all but the browser specs<br/>+ smoke.list + the specs it changes]
    S -->|green| M[merge]
    M --> W[whole suite on main]
    N[every night] --> W
    W --> R[recorded as a test-run issue]
    W -->|red| F[fixed before the next merge]
```

## Recording runs

Every run on `main`, after a merge and at night, is recorded as a **test
run**: a GitHub issue labelled `test-run`.

- Title: `Run <run id>: <passed|failed> @ <commit>`, labels `test-run` and
  `run:passed` or `run:failed`.
- Body: result, commit, totals, a link to the workflow run whose artifacts
  hold the logs, screenshots and traces, then the run's `summary.md`.
- A green run is closed at once; a red one stays open until the fix lands
  and links back to it. The issue list filtered by `label:test-run` is the
  run history.

`scripts/record-run.sh <run directory>` creates the entry. CI calls it after
every run outside pull requests; a local run can be recorded by hand.

In CI each run also gets a **check run** with a per-test table and failure
annotations on the commit (the test-reporter action reading
`results.xml`), and its run directory is kept as a workflow artifact for 90
days.

```mermaid
sequenceDiagram
    participant CI as CI workflow
    participant E as scripts/e2e.sh
    participant GH as GitHub
    CI->>E: run suite
    E-->>CI: test-runs/ID/ (summary, results.xml, logs, screens, traces)
    CI->>GH: upload run directory as artifact
    CI->>GH: check run from results.xml
    CI->>GH: issue "Run ID: result @ commit" (closed if passed)
```

### The suite's contract

Each repository provides `scripts/e2e.sh`. It builds the throwaway test
environment, runs the suite, writes one run directory under `test-runs/`
with at least `summary.md` and `results.xml` (JUnit), and exits non-zero if
any test failed. Until a repository has one, CI skips the test steps.

Considered and not used: an Allure report on GitHub Pages (needs a paid plan
while private; may be added for trends once public), and committing runs to
the repository (logs and screenshots would risk leaking private data into
permanent history).
