# SearXNG MCP Server

A Model Context Protocol (MCP) server providing web search via SearXNG.

- Entry points: `main.go`, `cli.go`, `mcp.go`, `format.go`; core package: `internal/searxng/` (answer types and dedup in `internal/searxng/answer/`).
- `golden_capture_test.go` locks `formatResults()` output byte-for-byte; update its inline golden string for intentional format changes.

## When to Read What

| When your task involves… | Read |
|---|---|
| Domain vocabulary or architecture decisions (before changing behavior) | [GLOSSARY.md](GLOSSARY.md), [docs/adr/README.md](docs/adr/README.md) |
| Verifying Go code, fuzzing, E2E/stress tests, or the local SearXNG server | [docs/agents/testing-and-server.md](docs/agents/testing-and-server.md) |
| Git identity, tainted commits, PRs, CI workflows, code review, or triage labels | [docs/agents/git-pr-ci.md](docs/agents/git-pr-ci.md) |
| Running in GitHub Actions OpenCode or writing `/oc` dispatch comments | [docs/agents/opencode.md](docs/agents/opencode.md) |
| Cutting an explicitly requested release | [docs/agents/release.md](docs/agents/release.md) |

## Hard Rules

- **Protected surface**: keep `.gitignore` untouched unless explicitly asked, and keep the MCP handler's `User-Agent` header unchanged.
- **Docs & editing**: write all documentation (`docs/**/*.md`, `README.md`, `GLOSSARY.md`, `AGENTS.md`) in English and update related docs in every PR. Use patch-style edits for existing files and file-write primitives for new files.
- **Scratch & cleanup**: treat `REPORT.md` as local-only scratch (never commit it; put PR handoff context in the PR body/comments). Only create or update it when explicitly requested; preserve prior report sections. Remove untracked junk (`*~`) before committing.
- **Go toolchain**: run `which go` before any Go command; if it fails, stop and report—never install or work around a missing Go toolchain.
- **Verification**: run `just verify` before every commit touching Go code, tests, dependencies, or Go-related scripts/workflows (pure `.md` and non-Go workflow metadata are exempt). If `cc-skills-golang` is available locally, read domain-matching skills first.
- **Test server**: start with `just test-server-start`—never run `searxng-server-test/01-start-fg.sh`. Do not broaden owner-approved E2E exceptions without approval.
- **Git identity**: treat all Git config and commit env vars as read-only unless explicitly instructed to change a named key. Use the existing identity as-is; stop and report if it is missing, unsafe, wrong, or disputed, and never place a tainted commit at a branch tip.
- **GitHub & releases**: use `gh` CLI for GitHub operations and `gh pr create` for requested PRs (English semantic title and body). Cut releases only when explicitly requested with a confirmed version.
