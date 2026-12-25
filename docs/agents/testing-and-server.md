# Testing, Verification, and Local Test Server

See `justfile` for exact recipe definitions and `docs/MCP_TESTING.md` for test layers, `E2E_MCP_BINARY`, and `SEARXNG_MAX_RETRIES=2`.

## Verification Gates

- **Run `just verify`** before committing or reporting completion for Go code, Go tests, dependencies, Go-related scripts, or workflows that alter Go setup/tests/lint/release/env. Pure `.md` and non-Go workflow metadata changes are exempt (inspect diff, run `git diff --check`, and parse YAML or run `actionlint`). Coordinating agents must review and verify subagent code changes before committing.
- **Missing `golangci-lint`**: fall back to `go vet ./...`, skip lint variants, and note the gap in the PR body/final response. If a missing tool blocks `just verify`, do not claim full verification. Fix failures caused by your change before opening/updating a PR; for pre-existing or environment-specific failures, record the exact command, failure summary, and why it is unrelated.
- **CI-only checks**: live E2E workflows and CodeQL are GitHub Actions checks, not local pre-completion gates.
- **Exit-code tests**: `e2e_exitcode_test.go` runs in default `go test ./...` (no live server required). `TestMCPExitCode_StdinValidation` and `TestMCPExitCode_SIGINTCancelsInFlightSearch` also match the E2E workflow's `-run 'TestMCP'` filter, while `TestValidationExitCode` runs under `just verify` only.

## Lightweight Fuzzing Policy

- `just fuzz` runs short mutation budgets for `FuzzDecodeSearchResponse` and `FuzzValidateSearchArgs` (not part of `just verify`). `FuzzUnescapeIfNeeded` stays seed-only because it wraps `html.UnescapeString`.
- `.github/workflows/fuzz.yml` runs weekly and on manual dispatch (not on push/PR). On failure, reproduce from the minimized corpus artifact and commit the minimized input with the fix only when it captures a real regression.

## E2E Test Boundaries

- Core functional tests (`TestMCPFunctional_*`, `TestMCPStdioE2E_*`, `TestCLISmoke`, and live edge cases in `TestMCPErrors_DebugMode`) assert non-zero results and route live-server infobox-only/empty anomalies into a `WARNING SUMMARY` block.
- **Do not broaden owner-approved exceptions** without approval:
  - `files` category excluded from `TestMCPFunctional_Categories`
  - `TestMCPFunctional_TimeRanges/all` (`time_range=""`) downgrades zero results to `WARNING SUMMARY`
  - `TestMCPStdioE2E_NewsCategoryTimeRange` routes missing `publishedDate` through `WARNING SUMMARY` (among default `news` engines supporting `time_range`, `bing news` omits it and `reuters` returns HTTP 401/gets suspended)
  - `TestMCPStdioE2E_PublishedDate` (`duckduckgo news`, no `time_range`) skips when upstream returns empty; deterministic MCP stdio propagation is enforced on every run by `TestMCPStdioMockServer_PublishedDatePropagation`
  - `time_range="day"`, `"month"`, and `"year"` may return zero results logged as `(persistent, expected)` (not part of the warning/exception list)
- **No masked shell smoke checks**: live-server assertions belong in Go E2E tests. Shell steps in `.github/workflows/e2e.yml` stay limited to deterministic exit-code/structural checks—never `|| echo`, `grep -Eq "A|B"`, or swallowed `python3 -c` assertions.
- **CI retries & `-race`**: `e2e.yml` wraps `just test-e2e-mcp` and `just test-e2e-cli-smoke` in a 3-attempt shell retry loop (10s delay) to recover from whole-instance upstream rate-limiting (library-level `SEARXNG_MAX_RETRIES=2` handles single-request flakes). E2E workflows run with `-race` (typically 2–5× slower); raise `-timeout` if runs become timeout-bound.

## Local SearXNG Test Server

```bash
# One-time setup
git submodule update --init --depth 1 searxng-server-test/searxng
just test-server-setup

# Day-to-day
just test-server-start
export SEARXNG_URL=http://127.0.0.1:8888
go test -tags=e2e -run TestMCPStdioE2E -count=1 .
just test-server-stop
```

See `justfile` for the other `test-server-*` recipes and `searxng-server-test/searxng` logs at `searxng-server-test/searxng.log` first on connection/timeout failures.

- **Key `apply-settings.py` rationale**: generates a random `secret_key`, enables JSON format, caps `outgoing.max_request_timeout: 5.0` (below the Go client's `8s` default so one slow engine cannot stall the query past client deadline), sets `general.contact_url` (required for engines like Wikipedia/Wikidata/OpenStreetMap to load), enables `yahoo`/`bing`/`ddg definitions`, and injects an offline `empty engine` (`dummy` engine in custom `empty` category) for deterministic empty-result E2E tests. (Bot-detection bypass relies on default `limiter: false`, not `link_token` edits in `apply-settings.py`.)
- **Stress testing**: run internal concurrency tests with `go test -tags=stress -race ./...` (no server required) and live-server stress tests with `just test-e2e-stress` (`-tags='e2e stress'`). `.github/workflows/e2e-stress.yml` is manual dispatch only.

### Pitfalls

- **Never run `searxng-server-test/01-start-fg.sh`** from agents or CI—it blocks the calling shell until killed. Use `just test-server-start` (polls readiness up to 30s) and `just test-server-restart` (duplicate start is rejected).
- `searxng-server-test/searxng/` is a git submodule; do not run `git init` or `git submodule add` inside it.
- Keep `limiter: false` and `valkey.url: false` (do not copy production `searx/limiter.toml` or `utils/templates/etc/searxng/settings.yml`).
- When invoking `granian` directly, pass `--interface wsgi`.
- `.bg-pid` can go stale or be recycled; the start/stop/status scripts verify argv contains `searx/webapp.py` or `searx.webapp:app`. Do not bypass that ownership check; use `just test-server-stop` or `02-stop.sh --force` after inspecting with `pgrep -f 'searx/webapp\\.py|searx\\.webapp:app'`.
