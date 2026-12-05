#!/usr/bin/env bash
# Runs unit and end-to-end tests and writes a run directory under test-runs/:
# summary.md, results.xml, test.json, logs/<test>/<component>.log.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
command -v tmux >/dev/null || { echo "e2e tests need tmux" >&2; exit 1; }

# MX_PART runs one part of the suite, so that a pull request's parts can
# run side by side: security (the Go end-to-end security tests), flows
# (every other Go test, the race detector), browser (the web client's
# checks and the browser specs). Without it, everything.
part="${MX_PART:-all}"
case "$part" in
    all) tests=(./...) ;;
    security) tests=(-run '^TestSec[0-9]' ./e2e/) ;;
    flows) tests=(-skip '^(TestSec[0-9]|TestUI_)' ./...) ;;
    browser) tests=(-run '^TestUI_' ./e2e/) ;;
    *) echo "MX_PART is all, security, flows or browser" >&2; exit 1 ;;
esac

# MX_SMOKE=1 is the short run a pull request gets: everything but the
# browser specs as always, and of those the ones web/e2e/smoke.list names
# plus the ones the change itself touches (against MX_SMOKE_BASE, by
# default origin/main). A change to what the specs share runs them all.
suite=full
if [ -n "${MX_SMOKE:-}" ] && [ -z "${MX_GREP:-}" ]; then
    base="${MX_SMOKE_BASE:-origin/main}"
    changed="$(git diff --name-only "$base"...HEAD -- web/e2e web/playwright.config.ts e2e/s5_ui_test.go)" \
        || { echo "smoke: cannot compare with $base" >&2; exit 1; }
    if printf '%s\n' "$changed" | grep -qv -e '\.spec\.ts$' -e '^web/e2e/smoke\.list$' -e '^$'; then
        echo "smoke: the change touches what the browser specs share; running all of them" >&2
    else
        numbers="$( { sed -e 's/#.*//' web/e2e/smoke.list; printf '%s\n' "$changed" | sed -n 's#^web/e2e/\([0-9][0-9]*\)-.*\.spec\.ts$#\1#p'; } \
            | tr -s ' \t' '\n' | grep -E '^[0-9]+$' | sort -un | paste -sd'|' -)"
        [ -n "$numbers" ] || { echo "smoke: web/e2e/smoke.list names no spec" >&2; exit 1; }
        # A spec's number as its file name starts with it, or alone.
        export MX_GREP="(^|[^0-9])($numbers)(-|\$)"
        suite=smoke
    fi
fi

id="$(date -u +%Y%m%d-%H%M%S)-$(git rev-parse --short HEAD)"
run="$PWD/test-runs/$id"
mkdir -p "$run/logs"
{ tmux -V; go version; uname -sm; node --version 2>/dev/null || echo "node: none"
  echo "suite: $suite, part: $part${MX_GREP:+, browser specs matching $MX_GREP}"; } > "$run/environment.txt"
go build -o "$run/gojunit" ./tools/gojunit

# The web client: lint, unit tests, and a build that must match the
# committed dist/ byte for byte. Without Node the UI suite is skipped.
if [ "$part" = security ] || [ "$part" = flows ]; then
    export MUXWAY_SKIP_UI=1
elif command -v npm >/dev/null; then
    ( cd web && { [ -d node_modules ] || npm ci --no-fund --no-audit; } ) > "$run/logs/npm.log" 2>&1
    fresh="$(mktemp -d)"
    ( cd web && npm run -s lint && npx vitest run && npx tsc -b && npx vite build --outDir "$fresh" --emptyOutDir && node scripts/stamp-sw.mjs "$fresh" ) \
        >> "$run/logs/npm.log" 2>&1 \
        || { rm -rf "$fresh"; echo "web: lint, unit tests or build failed, see $run/logs/npm.log" >&2; exit 1; }
    if ! diff -rq web/dist "$fresh" > "$run/logs/dist-diff.log" 2>&1; then
        rm -rf "$fresh"
        echo "web/dist does not match the sources: run (cd web && npm run build) and commit the result" >&2
        cat "$run/logs/dist-diff.log" >&2
        exit 1
    fi
    rm -rf "$fresh"
else
    echo "npm not found: skipping the web client checks and UI tests" >&2
    export MUXWAY_SKIP_UI=1
fi

# The agent and the hub serve requests concurrently: their unit tests run
# under the race detector too.
if [ "$part" = all ] || [ "$part" = flows ]; then
    go test -race -count=1 ./internal/agent/ ./internal/hub/ > "$run/logs/race.log" 2>&1 \
        || { echo "race detector: see $run/logs/race.log" >&2; exit 1; }
fi

set +e
# The timeout is a watchdog for a hung test, not a budget: the suite
# itself takes about half an hour, and a run that reaches the watchdog
# dies with no result for the tests it had not reached yet.
MUXWAY_RUN_DIR="$run" go test -tags e2e -count=1 -json -timeout 60m "${tests[@]}" > "$run/test.json"
set -e
"$run/gojunit" "$run" < "$run/test.json" && status=0 || status=$?
rm -f "$run/gojunit"
head -3 "$run/summary.md" | tail -1
echo "run directory: test-runs/$id"
exit "$status"
