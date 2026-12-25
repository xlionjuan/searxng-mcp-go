# Git, Pull Requests, CI, and Code Review

Repo-specific rules beyond standard Git/GitHub practice. Use the `gh` CLI for all GitHub operations.

## Git Identity & Tainted Commits

- Treat all Git config and commit env vars (`user.name`, `user.email`, `GIT_AUTHOR_*`, `GIT_COMMITTER_*`, `EMAIL`) as read-only across every scope unless the human explicitly names the key to change. Use the existing identity with a plain `git commit`. If identity is missing, unsafe, wrong, or disputed, stop and report.
- A **tainted commit** is any commit whose author/committer metadata is disputed or known wrong. Never leave one at a branch tip, and never restore, reset, cherry-pick, rebase onto, or copy author values from it. After human confirmation—and verifying the configured identity is undisputed—reapply the patch onto a clean base using the configured identity.
- Workflows that can commit must use an explicit, reviewed bot/app identity owned by the provider or repo owner—never derived or generic `<tool>@users.noreply.github.com`. Leave workflows whose commit identity cannot be verified disabled or blocked for human review. For Actions OpenCode runs, see [opencode.md](opencode.md).

## Pull Requests

- **Create via `gh pr create`**: never stop after pushing a branch or return a `/pull/new/...` URL. Discover the current PR number with `gh pr view --json number --jq '.number'` (fallback: `gh pr list --head <branch> --json number --jq '.[0].number'`); never guess it.
- **Language & title**: PR titles and bodies must be in English (reply to comments in the user's language). Format titles as `<type>: <sentence-case summary>` without trailing period, where `<type>` is `fix`, `feat`, `docs`, `test`, `ci`, `refactor`, or `chore`. Exclude agent prefixes (`agent:`, `opencode:`, `bot:`), execution status, session IDs, or model names.
- **Required body sections**: `## Summary`, `## Documentation` (matching doc/ADR updates or why none were needed), `## Tests` (exact commands run), and `## Risks / Follow-up`. Give each closing issue its own `Closes #N` line (combined forms like `Closes #22, #23` close only the first). Omit `/pull/new/` URLs and pasted transcripts.
- **Existing PR CI policy**: When reviewing or following up on a PR you did not modify, trust green CI on the latest commit and skip re-running local tests. On red or pending CI, inspect `gh pr checks <number>` and `gh run view <run-id> --log-failed` first; re-run locally only if logs are insufficient or reproduction is requested. Record CI evidence (commit SHA + job state). Fix failures caused by your PR before opening/updating it; for pre-existing or environment-specific failures, record the exact command, failure summary, and why it is unrelated.
- **Docs & ADRs**: Read `GLOSSARY.md` and relevant ADRs in `docs/adr/README.md` before changing behavior. Flag or update any contradicting ADR in the same PR.

## Issue Triage Labels

Always run `gh label list` before applying or removing labels; live GitHub labels are authoritative.

- **Human-only decision labels** (`accepted`, `needs-explain`, `rejected`, `wontfix`): never apply, remove, or change unless the human explicitly requests that exact label operation.
- Map generic workflow roles: `needs-triage` → leave unlabeled or apply a topical label; `needs-info` → `question`; `ready-for-agent` / `ready-for-human` → state in the comment (no dedicated label).

## CI Workflow Rules

- Pin GitHub Actions `uses:` entries to a full commit SHA with a `# vX.Y.Z` comment when upstream publishes tags/releases; otherwise pin to a SHA with `# main` (or the upstream branch name) so Renovate tracks digests cleanly.
- Use a fixed `go-version` (never `stable`), keep version numbers out of job/step names, and use minimal `permissions:`. Agent workflows must not grant write permissions without a documented reason.
- Keep MCP stdin mode env-only; see [ADR-004](../adr/004-mcp-stdin-env-only.md).

## Code Review Red Lines

Lead with severity-ordered findings (`[P0]`–`[P3]`) referencing file, line, broken invariant, and minimal trigger. Check repo-specific invariants generic Go reviews miss:

- **Formatting lock**: `golden_capture_test.go` locks `formatResults()` byte-for-byte; intentional changes must update its inline golden string.
- **Error chains & redaction**: `SearXNGError`, `HTMLResponseError`, and `ValidationError` preserve `%w` chains and contract fields without leaking sensitive queries or weakening GET-fallback default-off ([ADR-009](../adr/009-disable-get-fallback-by-default.md)) or terminal control sanitization ([ADR-010](../adr/010-cli-terminal-control-sanitization.md)).
- **Protected boundaries & ADRs**: `.gitignore` untouched unless asked; MCP handler `User-Agent` unchanged; MCP stdin env-only ([ADR-004](../adr/004-mcp-stdin-env-only.md)); `UnresponsiveEngines` debug-only ([ADR-006](../adr/006-unresponsive-engines-debug-only.md)); `MaxContentRunes` CLI-only ([ADR-011](../adr/011-max-content-runes-cli-only.md)); `Close()` cancels in-flight searches ([ADR-012](../adr/012-close-cancels-inflight-searches.md)).
- **`//nolint` directives**: must name the exact linter, give a specific reason, use the smallest scope, and never hide correctness, lifecycle, security, or error-handling defects (`errcheck`, `govet`, `staticcheck`, `bodyclose`, etc.) without verifiable justification.
- **Tests**: verify observable behavior (not internals), named table-driven cases, error/boundary/cancellation coverage, no sleeps/network/order dependence, and matching regression coverage for CLI/MCP/format changes.
- **Optional Go skill corpus**: if `cc-skills-golang` is already installed locally (CI Actions installs it at `~/.agents/skills/cc-skills-golang`), read domain-matching skills before editing or reviewing; repository rules override generic advice.
