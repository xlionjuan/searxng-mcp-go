# SearXNG MCP Server

A Model Context Protocol (MCP) server providing web search via the SearXNG meta-search engine.

## Orientation

- Entry points: `main.go`, `cli.go`, `mcp.go`, `format.go`; core package: `internal/searxng/` (answer types and deduplication in `internal/searxng/answer/`).
- Test build tags: untagged tests (including `e2e_cli_test.go`, `e2e_exitcode_test.go`, and `e2e_mockserver_test.go`) run by default; `e2e` gates `e2e_error_test.go`, `e2e_functional_test.go`, `e2e_helper_test.go`, `e2e_lifecycle_test.go`, and `e2e_mcp_test.go`; `stress` gates `concurrency_test.go`; `e2e && stress` gates `e2e_stress_test.go`.
- `golden_capture_test.go` is a byte-for-byte lock on `formatResults()` output; update its inline golden string for any intentional formatting change.

## Agent skills

### Issue tracker

GitHub Issues via the `gh` CLI. See [docs/agents/issue-tracker.md](docs/agents/issue-tracker.md).

### Triage labels

GitHub labels with `accepted`, `needs-explain`, and `rejected` reserved for humans. See [docs/agents/triage-labels.md](docs/agents/triage-labels.md).

### Domain docs

Single-context layout (`GLOSSARY.md` and `docs/adr/`). See [docs/agents/domain.md](docs/agents/domain.md).

## When to Read What

| When your task involves… | Read |
|---|---|
| Verifying Go code, tests, dependencies, or Go scripts/workflows | [docs/agents/verification.md](docs/agents/verification.md) |
| Preparing a branch, opening/updating a PR, or checking PR CI | [docs/agents/pull-requests.md](docs/agents/pull-requests.md) |
| Missing/disputed commit author metadata (tainted commits) or committing workflows | [docs/agents/git-identity.md](docs/agents/git-identity.md) |
| Reviewing a PR, branch, commit, or diff | [docs/agents/code-review.md](docs/agents/code-review.md) |
| Writing or modifying E2E tests or owner-approved exceptions | [docs/agents/e2e-tests.md](docs/agents/e2e-tests.md) |
| Starting or configuring the local SearXNG test server | [docs/agents/test-server.md](docs/agents/test-server.md) |
| Editing CI workflows in `.github/workflows/` | [docs/agents/ci.md](docs/agents/ci.md) |
| Cutting an explicitly requested release | [docs/agents/release.md](docs/agents/release.md) |
| Running inside GitHub Actions OpenCode workflows | [docs/agents/opencode-github-actions.md](docs/agents/opencode-github-actions.md) |
| Writing `/oc` dispatch comments on GitHub issues or PRs | [docs/agents/opencode-dispatch.md](docs/agents/opencode-dispatch.md) |
| Writing an explicitly requested local report (`REPORT.md`) | [docs/agents/local-reports.md](docs/agents/local-reports.md) |

## Rules

### Protected Surface & Editing

- Keep `.gitignore` untouched unless explicitly asked, and keep the MCP handler's `User-Agent` header unchanged.
- Use patch-style edits for existing files and file-write primitives for new files (avoid `sed -i`, shell heredocs, or output redirection).
- Remove untracked junk files such as `*~` before committing. Treat `REPORT.md` as local-only scratch.
- Write all documentation (`docs/**/*.md`, `README.md`, `GLOSSARY.md`, `AGENTS.md`) in English, and update related docs in every PR.

### Go Toolchain, Skills & Verification

- Run `which go` before any Go command; if it fails, stop and report — never install, download, or work around a missing Go toolchain.
- When `cc-skills-golang` is available, locate and read the skill files matching the task's implementation or review domains (do not restrict coding work to review skills) before editing, reviewing, or claiming completion. Repository rules override generic skill advice.
- Run `just verify` locally before every commit touching Go code, tests, dependencies, or Go-related scripts/workflows (covers `deps`, `fmt-check`, `vet`, `lint`, `mod-tidy`, `build`, `test-cover`, and `test-stress`). Pure `.md` changes are exempt.
- Start the local test server with `just test-server-start` — never run `searxng-server-test/01-start-fg.sh`. Core functional E2E tests assert non-zero results (with a WARNING SUMMARY path for live-server edge cases); never broaden owner-approved exceptions without approval.

### Git, GitHub & Releases

- Use the `gh` CLI for all GitHub operations. Create requested PRs with `gh pr create` (never stop after pushing a branch) using an English semantic title and English body.
- Run the release workflow only when the user explicitly asks for a release and the target version is known or confirmed.
- In GitHub Actions OpenCode, keep the working tree clean on read-only requests because the action infrastructure may auto-commit and push dirty trees.
- Treat all Git configuration as read-only across every scope (repo, worktree, global, system, file, submodule, `git -c`) unless the current human explicitly names the config key to change; stop and report if config or identity is missing, unsafe, or wrong.
- Use the existing Git identity as-is (`git config --get user.name` / `user.email`); never set, override, or hard-code author/committer identity, and never place a tainted commit (known wrong author metadata) at the tip of any branch.
