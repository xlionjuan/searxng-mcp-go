# Code Review

Use this guide when reviewing a pull request, branch, commit, or working-tree diff. Review means finding defects and review-blocking risks — not summarizing, nitpicking style, or rubber-stamping.

## Review Standard

Assume the change can be wrong in ways that compile. Read the full diff and the adjacent code it calls, mutates, or depends on; reviewing only changed lines is incomplete.

Answer four questions:

- Does the patch preserve existing behavior that callers rely on?
- Does the new behavior match the PR title, body, issue, tests, and docs?
- Does the patch integrate cleanly with nearby types, helpers, tests, CI, docs, and ADRs?
- Does it introduce a correctness, reliability, security, or maintainability risk that should block merge?

Do not approve a change merely because tests are green. Tests are evidence, not proof — use CI to calibrate risk, then inspect the code.

## Required Inputs

For GitHub PRs, inspect PR title/body, changed files and full diff, latest commit SHA and CI status, existing review comments (for follow-ups), and any linked issue or ADR via `gh`:

- `gh pr view <number> --json number,title,body,headRefOid,files,statusCheckRollup,reviewDecision`
- `gh pr diff <number>`
- `gh pr checks <number>`
- `gh pr view <number> --comments`

For local branches or commits, inspect the merge base and full patch:

- `git status --short --branch`
- `git diff --stat <base>...HEAD` / `git diff <base>...HEAD`
- `git show --stat --oneline <commit>` / `git show <commit>`

## Scope Discipline

Review the patch and its integration surface until you can explain how changed code is reached, what invariants it depends on, and what tests should fail if it breaks. Do not expand into a repo-wide audit unless asked; mention unrelated issues only when they make the patch unsafe or misleading. Produce actionable findings rather than unsolicited code rewrites unless fixes were explicitly requested.

## Findings

Lead with findings ordered by severity. Each finding must include:

- Severity: `[P0]`, `[P1]`, `[P2]`, or `[P3]`
- File and line reference
- Broken invariant or concrete failure mode
- Why this patch introduces or exposes the problem
- Minimal triggering condition

Severity definitions:

- `[P0]` blocks everything: data loss, credential exposure, remote code execution, or guaranteed production outage.
- `[P1]` must fix before merge: incorrect public behavior, CI/release breakage, security boundary weakening, panic on valid input, race, leak, or broken compatibility.
- `[P2]` should fix before merge: missing edge-case handling, incomplete tests for risky logic, unclear API contract, brittle workflow, or misleading documentation.
- `[P3]` non-blocking: cleanup, clarity, naming, or local maintainability.

Never invent findings. State assumptions and needed evidence when uncertain; if no actionable findings exist, say so directly and name any residual risk or test gap.

## Output Format

1. Findings
2. Open questions or assumptions
3. Brief summary
4. Tests or CI evidence inspected

Keep summaries short; the review's value is in the findings.

## Go Review Focus

For general Go defect patterns (error wrapping, shadowing, nil/slice/map safety, goroutine and channel lifecycle, context propagation, HTTP timeouts, loop-deferred cleanup), consult the review skills listed in `## Optional Go Skill Corpus`.

Focus repo-specific review on invariants generic Go skills do not know:

- **Formatting lock**: `golden_capture_test.go` is a byte-for-byte lock on `formatResults()` output; intentional format changes must update the inline golden string and accidental drift must be caught.
- **Error chain and redaction**: `SearXNGError`, `HTMLResponseError`, and `ValidationError` preserve `%w` chains and contract fields without leaking sensitive queries or weakening sanitization/redaction boundaries (e.g., GET fallback default-off per ADR-009, terminal control sanitization per ADR-010).
- **Protected boundaries and ADRs**: `.gitignore` untouched unless explicitly asked, MCP handler `User-Agent` header unchanged, MCP stdin env-only contract (ADR-004), `UnresponsiveEngines` debug-only exposure (ADR-006), `MaxContentRunes` CLI-only scope (ADR-011), and `SearXNGSearcher.Close()` cancelling in-flight searches (ADR-012).
- **Public surface area**: flag unrequested exported APIs, positional literals on non-local structs, or undocumented MCP schema changes.

## Tests in Review

Verify that tests constrain observable behavior rather than just inflating coverage. Flag tests that:

- Assert implementation details instead of observable behavior
- Cover only the happy path while missing error, boundary, cancellation, or malformed-input cases
- Use table-driven tests without named cases
- Depend on execution order, wall-clock sleeps, external network, or shared mutable state, or introduce nondeterministic flakiness
- Change CLI, MCP schema, formatting, warnings, or defaults without regression coverage (or omit the `golden_capture_test.go` update on intentional format changes)

## `//nolint` Review Rules

Treat every new or modified `//nolint` as suspicious until justified. A directive is acceptable only when all hold:

- Names the exact linter (e.g., `//nolint:gocyclo`) and includes a specific reason explaining why fixing the root cause is worse or why the linter is a false positive
- Scoped to the smallest possible line or declaration
- Does not hide correctness, resource lifecycle, security, or error-handling defects

Flag bare `//nolint`, missing or vague reasons (`needed`, `ignore`, `false positive` without evidence, `AI generated`, `lint`), file/function-wide suppressions where line-level works, code that could simply be made clearer, and suppressions of `errcheck`, `govet`, `staticcheck`, `bodyclose`, `sqlclosecheck`, `rowserrcheck`, or security linters without exceptional verifiable justification.

## Documentation and Workflow Review

Verify matching documentation updates whenever behavior visible to users, agents, or CI changes (CLI flags, env vars, defaults, MCP schema, output formatting, warnings, test commands, release process, GitHub Actions, agent instructions, `GLOSSARY.md`, ADRs).

For workflow changes, verify:

- `uses:` entries are pinned to SHA with `# vX.Y.Z` (or `# main` / upstream branch when the action publishes no tags/releases; see [docs/agents/ci.md](ci.md))
- Fixed Go version (never `stable`), and no version numbers in job or step names
- Minimal permissions matching the operation; agent workflows do not grant write permissions without a documented reason
- Any workflow that can commit uses an explicit, verified identity (see [docs/agents/git-identity.md](git-identity.md))

## Optional Go Skill Corpus

GitHub Actions OpenCode workflows install a pinned checkout of `samber/cc-skills-golang` at `~/.agents/skills/cc-skills-golang` outside the working tree. On developer machines, use the corpus only if already available locally — do not assume a fixed path or clone into `/tmp`.

When available, read these review-relevant skills before producing findings:

- `golang-troubleshooting/references/code-review-flags.md`
- `golang-lint/references/nolint-directives.md`
- `golang-error-handling/SKILL.md`
- `golang-concurrency/SKILL.md`
- `golang-safety/SKILL.md`
- `golang-testing/SKILL.md`
- `golang-code-style/SKILL.md`

Read additional `cc-skills-golang` skills when the patch touches their domain (context propagation, CLI, dependencies, security, performance). For coding tasks, choose skills matching the implementation work rather than this review subset. Repository rules override generic skill advice, and the PR diff always takes priority over background reading.
