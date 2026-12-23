# E2E Tests

- Core functional tests assert non-zero results. If the live server returns only
  an infobox with 0 web results, tests log a warning instead of failing, and
  warnings are collected in a `WARNING SUMMARY` block at the end of the test
  group (`TestMCPFunctional_*`, `TestMCPStdioE2E_*`, `TestCLISmoke`;
  `TestMCPErrors_DebugMode` also uses `WARNING SUMMARY` when live-server edge
  cases occur).
- Exceptions are owner-approved and documented. Known limitations of the CI
  SearXNG instance — for example, the `files` category being excluded from
  `TestMCPFunctional_Categories`, or the `time_range=""` subtest
  (`TestMCPFunctional_TimeRanges/all`) downgrading zero-result outcomes to a
  `WARNING SUMMARY` entry — must not be broadened without approval. The
  `time_range="day"`, `"month"`, and `"year"` subtests are expected to
  potentially return zero results and log the outcome as
  `(persistent, expected)`; they are not downgraded to warnings and are not
  part of the exception list.
- Adding strict assertions is preferred when a test can meaningfully assert
  non-zero results with a better query or parameter combination.
- Live-server assertions belong in Go E2E tests (`TestMCPFunctional_*`,
  `TestMCPStdioE2E_*`, `TestCLISmoke`) so they can use the shared
  warning-summary path. Shell smoke in `.github/workflows/e2e.yml` must stay limited to
  deterministic exit-code or structural checks and must not use `|| echo`,
  `grep -Eq "A|B"`, swallowed `python3 -c` assertions, or similar patterns that
  mask missing live-server evidence.
- For local server setup, use `just test-server-start`; never run
  `searxng-server-test/01-start-fg.sh` from agents or CI. See
  `docs/agents/test-server.md`.

## CI Retry Wrapper

`.github/workflows/e2e.yml` wraps all E2E test suites — those matching
`-run 'TestMCP'` (which covers the `TestMCPFunctional_*`, `TestMCPStdioE2E_*`,
`TestMCPErrors_*`, `TestMCPLifecycle_*`, `TestMCPFirstMessage_*`, and
`TestMCPExitCode_StdinValidation` families) and `-run 'TestCLISmoke'` — in
`Wandalen/wretry.action` with `attempt_limit=3`. `.github/workflows/e2e.yml:87`
and `:104` delegate the `go test` invocations to the root `justfile` via
`just test-e2e-mcp` and `just test-e2e-cli-smoke` (which run
`go test -v -tags=e2e -run 'TestMCP' -race -count=1 -timeout=600s .` and
`go test -v -tags=e2e -run 'TestCLISmoke' -race -count=1 -timeout=600s .`,
respectively).
This is because upstream search engines probabilistically rate-limit or ban
the CI SearXNG instance during automated runs — a characteristic inherent to
meta-search against live third-party engines, not a code or SearXNG bug.

Library-level retry (`SEARXNG_MAX_RETRIES=2`) covers single-request flakes;
the CI retry wrapper recovers from whole-instance throttling by retrying the
entire test run to land on a clean window. See the inline comment in
`e2e.yml` for the worst-case budget.

## Race Detector

E2E workflows (`e2e.yml`, `e2e-stress.yml`) run with `-race`. The race
detector adds non-trivial wall-clock overhead (typically 2–5× for a given
test binary), but this is the expected cost of catching data races at the
live-server layer — the only layer that exercises the real subprocess stdio
boundary, real SearXNG integration, and real MCP `CommandTransport` lifecycle.
The existing `-timeout` values include sufficient headroom for this overhead;
if runs become timeout-limited, increase them as needed.
