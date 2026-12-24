# Verification

- Verify code changes with the narrowest meaningful build/test commands before
  committing. Broaden verification for shared behavior, public interfaces, test
  infrastructure, or release/CI changes.
- If a subagent made code changes, the coordinating agent must review and verify
  those changes before committing.
- Never trust your own knowledge of version numbers, release dates, or
  specification statuses. Verify time-sensitive external facts against a current
  authoritative source before stating them as fact; if verification is
  unavailable, avoid the claim or state the verification gap.

## Completion Gate for AI Agents

Before opening a PR, updating a PR, or reporting a code-changing task
complete, run the gate matching the touched surface:

- **Go code, Go tests, Go dependencies, Go-related scripts, or workflows that
  alter Go setup, commands, tests, linting, release artifacts, generated files,
  or required environment**: run `just verify`. This runs `deps`, `fmt-check`,
  `vet`, `lint`, `mod-tidy`, `build`, `test-cover`, and `test-stress`, mirroring
  `.github/workflows/test.yml` and `.github/workflows/lint.yml` (CI-only steps
  such as coverage-artifact upload excluded).
- **Pure documentation or non-Go workflow metadata** (triggers, concurrency
  groups, non-mutating permissions, dispatch inputs, OpenCode prompts, labels,
  comments, job names): do not run `just verify`. Inspect the diff and run
  `git diff --check`; also run `actionlint` or a YAML parser when available.
- **Unavailable tools**: if `golangci-lint` is unavailable, run `go vet ./...`
  as the fallback static check, skip the lint variants, and state in the PR
  body or final response that the linter could not be run. If a missing tool
  prevents running `just verify`, do not claim the task is fully verified.
- **CI-only checks**: do not treat the E2E workflow (requires the SearXNG test
  server) or CodeQL as pre-completion requirements for AI agents; they remain
  GitHub Actions status checks.

## Individual Recipes

The build and test commands are also available as individual `just` recipes for
targeted use. Root benchmarks live in `bench_test.go`; internal benchmarks live
in `internal/searxng/bench_internal_test.go`.

| Recipe | Command | Scope |
|--------|---------|-------|
| `build` | `go build -o searxng-mcp-go .` | Build the repository binary |
| `deps` | `go mod download` + `go mod verify` | Download and verify module dependencies |
| `test` | `go test -race -shuffle=on ./...` | Unit tests, excluding e2e and stress |
| `test-cover` | `go test -race -shuffle=on -coverprofile=coverage.out ./...` | CI-style test run with race detector |
| `test-stress` | `go test -race -tags=stress -shuffle=on ./...` | Include stress/concurrency tests |
| `fuzz` | Two bounded `go test -fuzz` runs | Actively fuzz response decoding for 30 seconds and search-argument validation for 15 seconds |
| `test-e2e` | `go test -race -tags='e2e stress' -count=1 -timeout=900s .` | E2E test; requires `SEARXNG_URL` and a running test server. `E2E_MCP_BINARY` skips the MCP E2E package-level build; see `docs/MCP_TESTING.md`. |
| `test-e2e-stress` | `go test -v -tags='e2e stress' -run 'TestMCPStress' -race -count=1 -timeout=900s .` | E2E stress subset used by the manual stress workflow |
| `test-e2e-mcp` | `go test -v -tags=e2e -run 'TestMCP' -race -count=1 -timeout=600s .` | MCP stdio E2E subset used with the CI retry wrapper |
| `test-e2e-cli-smoke` | `go test -v -tags=e2e -run 'TestCLISmoke' -race -count=1 -timeout=600s .` | CLI smoke E2E subset used with the CI retry wrapper |
| `lint` | `golangci-lint run --timeout 5m` (+ `stress` + `e2e` + `e2e,stress` build tags) | Full lint suite (4 tag variants) |
| `vet` | `go vet ./...` | Static analysis fallback |

## Lightweight Fuzzing Policy

`just fuzz` runs `FuzzDecodeSearchResponse` and `FuzzValidateSearchArgs` in
active mutation mode with four workers (`-parallel=4`) and short local budgets.
The `FuzzUnescapeIfNeeded` target remains seed-only because it primarily checks
a thin fast-path wrapper against `html.UnescapeString`; ordinary `go test` still
replays its seeds and any committed corpus entries.

The dedicated fuzz workflow runs weekly and on manual dispatch, using two
minutes for response decoding and one minute for argument validation. It does
not run for pushes or pull requests, and active fuzzing is deliberately not
part of `just verify`; it supplements the deterministic race, stress, lint,
and E2E gates.

When CI finds a failure, download the minimized corpus artifact and reproduce
the input locally using the command reported by `go test`. Fix the bug or an
incorrect invariant, then commit the minimized input with the fix only when it
represents a meaningful regression. Ordinary Go tests will replay committed
corpus entries; generated corpus is not otherwise synchronized or persisted.

## E2E Exit-Code Tests

E2E retry tweaks and the `e2eMCPEnv` helper live in `docs/MCP_TESTING.md`;
do not duplicate them here. The CLI and MCP exit-code tests in
`e2e_exitcode_test.go` are part of the default `go test ./...` set (they
do not require a live server), so they are exercised by `just verify`.
Of those, `TestMCPExitCode_StdinValidation` and
`TestMCPExitCode_SIGINTCancelsInFlightSearch` (which uses a local blocking mock
server) also match the E2E workflow's `-run 'TestMCP'` filter, while
`TestValidationExitCode` runs under `just verify` only.
