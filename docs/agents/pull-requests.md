# Pull Requests

Use this guide when preparing a branch, opening or updating a pull request, or reviewing an existing PR's CI state.

## GitHub Operations

Use the `gh` CLI for all GitHub operations (never browser tools).

<a id="opencode"></a>

**OpenCode**: GitHub issue and PR comments must include `/oc` or `/opencode` to invoke `.github/workflows/opencode.yml`. The manual `.github/workflows/opencode-doc-code-alignment.yml` workflow runs a doc/code alignment audit; see the workflow files for inputs and permissions. For OpenCode runs inside GitHub Actions, also follow [docs/agents/opencode-github-actions.md](opencode-github-actions.md) (defines narrow exceptions for Action-managed PR creation, best-effort PR title control, and workflow-provided git identity).

Common commands:

- **Inspect PR**: `gh pr view --json number,title,body,labels,files,reviewDecision,statusCheckRollup`
- **Discover PR number** (not injected into agent context; verify title and head branch before editing):
  - Primary: `gh pr view --json number --jq '.number'`
  - Fallback: `gh pr list --head "$(git rev-parse --abbrev-ref HEAD)" --json number --jq '.[0].number'`
- **Create / edit PR**: `gh pr create --title "..." --body "..."` / `gh pr edit <number> --title "..." --body "..."`
- **Check CI / comments**: `gh pr checks <number>` / `gh pr view <number> --comments` / `gh pr comment <number> --body "..."`

When asked to create a PR, creating it is part of the task: run `gh pr create` instead of stopping after pushing a branch or returning a `/pull/new/...` URL. If `gh pr create` fails, report the exact failure and leave the task blocked.

## Git Identity

Use the existing Git identity as-is without modifying Git config or commit environment variables. Never place a tainted commit at the tip of any branch or enable committing workflows with unverified identities. See [docs/agents/git-identity.md](git-identity.md) for full identity, tainted-commit recovery, and workflow-identity rules.

## Local Reports

Ignore `REPORT.md` unless explicitly asked for a local report, and never commit it. Put handoff context (what/why changed, commands run, risks/follow-up, docs impact) in the PR body or GitHub comments; see [docs/agents/local-reports.md](local-reports.md).

## Documentation Updates

Update related documentation in the same PR whenever the change affects:

- CLI flags, environment variables, defaults, exit codes, or examples
- MCP tool schema, parameters, response fields, or error behavior
- Output formatting, truncation, warning text, or JSON field presence
- Build, CI, lint, E2E, release, or local test workflows
- Domain terminology in `GLOSSARY.md`
- Agent instructions in `AGENTS.md` or `docs/agents/`
- Accepted or challenged decisions in `docs/adr/`

If a code change deliberately needs no documentation updates, state why in the PR body.

## ADR Awareness

Read `GLOSSARY.md` and the ADRs referenced in [docs/agents/domain.md](domain.md) before opening a PR. If the PR contradicts an accepted ADR, update or supersede the ADR in the same PR or explicitly frame the PR as an ADR challenge.

## Verification

Run local verification before opening or updating a PR rather than relying on CI as the first pass.

- For Go code, tests, dependencies, or Go-related scripts/workflows, run `just verify` (pure `.md` and non-Go workflow metadata changes are exempt). See [docs/agents/verification.md](verification.md) for surface rules and individual recipes, and [docs/agents/test-server.md](test-server.md) for E2E server setup.
- If `golangci-lint` is unavailable, run `go vet ./...` as the fallback static check, skip the lint variants, and state in the PR body that the linter could not be run.
- Fix failures caused by the PR before opening or updating it. For pre-existing or environment-specific failures, record the exact command, failure summary, and why it is unrelated.

## Reviewing Existing PRs

Follow [docs/agents/code-review.md](code-review.md) for the review standard. When reviewing or following up on a PR you did not create or modify, treat CI as the source of truth rather than re-running local tests by default.

Start by inspecting CI:

- `gh pr view <number> --json statusCheckRollup,reviewDecision`
- `gh pr checks <number>`
- `gh run view <run-id> --log-failed`

Policy:

- **Green CI on latest commit**: Trust it and skip re-running `go test`, `golangci-lint`, or `just verify` locally.
- **Red or pending CI**: Read the CI log with `gh` first; re-run locally only if the log is insufficient, the failure looks environment-specific, or the user asks for local reproduction.
- **Adding new commits**: Run local verification per `## Verification` above before pushing.

Record CI evidence in the PR comment or body (e.g., `CI: green on abcdef (test, lint)` or the failing job summary + run link).

## PR Title Policy

PR titles are persistent repository records, not agent progress messages. Use a concise English title with a semantic prefix:

```text
<type>: <concise change summary>
```

Allowed `type` values: `fix` (user-visible bugs, CI failures, flaky tests, broken behavior), `feat` (new user-visible functionality), `docs` (documentation-only), `test` (test-only without runtime change), `ci` (GitHub Actions, release, or CI config), `refactor` (behavior-preserving restructuring), `chore` (other maintenance).

Write the summary in sentence case without a trailing period, naming the user-visible or reviewer-visible change (e.g., `ci: move CLI smoke checks into Go E2E`, `docs: document PR title requirements for agents`, `fix: route news E2E zero results through warning summary`).

Exclude:

- Agent execution state (`PR pushed`, `branch pushed`, `created PR`, `ready`)
- Agent-describing prefixes (`agent:`, `opencode:`, `codex:`, `bot:`)
- Session names, run IDs, timestamps, model names, or tool names unless the PR directly changes that tool
- Decorative arrows/symbols as status shorthand, non-English discussion text, or vague titles (`fix: issue`, `docs: update docs`, `chore: changes`)

Re-read the final title as a reviewer before `gh pr create` or `gh pr edit`. If a title check fails, inspect its message and bring the title into full semantic compliance.

## PR Body Checklist

Include: summary of code changes, documentation changes (or "No documentation changes needed" with reason), exact tests/commands run, linked issue(s), and known limitations or follow-up work. Default structure:

```markdown
## Summary
- ...

## Documentation
- ...

## Tests
- ...

## Risks / Follow-up
- ...

Closes #...
```

Supplemental agent session cards, social cards, HTML embeds, session links, and GitHub Actions run links are allowed but must not replace the standard sections above.

Exclude:

- `/pull/new/...` URLs after PR creation
- Combined closing keywords (`Closes #22 and #23`, `Closes #22, #23` — only the first closes; give each issue its own `Closes #N` line) or duplicated `Closes #N` lines
- Long pasted chat transcripts, hidden reasoning, or test claims without the exact commands run

When superseding another branch or PR, state it plainly in `## Summary` (e.g., `Supersedes #42 by ...`) while keeping all standard sections.

## Metadata Self-Check

Before running `gh pr create` or `gh pr edit`, verify:

- Title is English, uses an allowed semantic prefix, and describes the change rather than the agent workflow
- Body is English with summary, documentation impact, tests, linked issues, and risks/follow-up
- Body has no `/pull/new/` URL, combined/duplicated closing keywords, or branch-only handoff language
- Any non-English user instructions are translated or summarized in English rather than copied verbatim
- When asked to create a PR, the final output is an actual PR URL from `gh pr create`, not a pushed branch URL

## PR Title and Body Language

PR titles and bodies must be in English even when the change was discussed in another language. Reply to PR comments and reviews in the user's language.
