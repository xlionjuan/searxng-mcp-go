# E2E Tests

- Core functional tests assert non-zero results. If the live server returns only
  an infobox with 0 web results, tests log a warning instead of failing, and
  warnings are collected in a `WARNING SUMMARY` block at the end of the test
  group (`TestMCPFunctional_*`, `TestMCPStdioE2E_*`, `TestCLISmoke`;
  `TestMCPErrors_DebugMode` also uses `WARNING SUMMARY` when live-server edge
  cases occur).
- Exceptions are owner-approved and documented. Known limitations of the CI
  SearXNG instance — for example, the `files` category being excluded from
  `TestMCPFunctional_Categories`, the `time_range=""` subtest
  (`TestMCPFunctional_TimeRanges/all`) downgrading zero-result outcomes to a
  `WARNING SUMMARY` entry, or `TestMCPStdioE2E_NewsCategoryTimeRange` routing
  missing `publishedDate` through `WARNING SUMMARY` (because among default
  `news` engines supporting `time_range`, `bing news` omits `publishedDate` by
  design, `reuters` returns HTTP 401 and gets suspended, and other default
  `news` engines do not support `time_range`) — must not be broadened without
  approval. Against the live server, `TestMCPStdioE2E_PublishedDate`
  (`duckduckgo news` without `time_range`) verifies `publishedDate` when
  results are returned, while still tolerating empty upstream results (logging
  a skip rather than falsely claiming verification). Deterministic end-to-end
  `publishedDate` propagation over MCP stdio is guaranteed on every run by
  `TestMCPStdioMockServer_PublishedDatePropagation` in
  `e2e_mockserver_test.go`. The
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
`TestMCPStdioMockServer_PublishedDatePropagation` (from
`e2e_mockserver_test.go`), `TestMCPErrors_*`, `TestMCPLifecycle_*`,
`TestMCPFirstMessage_*`, `TestMCPExitCode_StdinValidation`, and
`TestMCPExitCode_SIGINTCancelsInFlightSearch` families) and `-run 'TestCLISmoke'` — in a
native 3-attempt shell retry loop (`10s` delay between failed attempts). The
`E2E test — MCP stdio (with retry)` and `E2E test — CLI smoke (with retry)`
steps delegate the `go test` invocations to the root `justfile` via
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
