# OpenCode Workflows and Dispatch

Delta rules for GitHub Actions OpenCode (`.github/workflows/opencode.yml`, `.github/workflows/opencode-doc-code-alignment.yml`) and `/oc` dispatch comments. Standard rules in `AGENTS.md`, [git-pr-ci.md](git-pr-ci.md), and [testing-and-server.md](testing-and-server.md) still apply unless narrowed below.

## GitHub Actions OpenCode

- **Invocation**: comment workflows require `/oc` or `/opencode`. Do not set a fixed `with.prompt` in `.github/workflows/opencode.yml`—it overrides the user's comment request; keep durable instructions in `AGENTS.md` and `docs/agents/`. For `opencode-doc-code-alignment.yml`, obey `allow_pr` (`false` = no file edits, no PRs).
- **Automatic push safety**: the Action checks for a dirty branch after responding and may auto-commit and push it—even on read-only requests. On read-only tasks, avoid formatters, tidy commands, or generated artifacts; restore any accidental drift before exiting (or stop and report dirty files if unsafe to restore). On write tasks, review the diff before finishing.
- **GitHub operation exceptions**:
  - OpenCode's GitHub integration may handle comments, pushes, and PR creation (waiving mandatory `gh pr create`). Still never substitute `/pull/new/...` URLs.
  - Use `gh issue create` when the workflow grants `issues: write` and requires issue creation (OpenCode lacks native issue creation there).
  - PR titles must still follow [git-pr-ci.md](git-pr-ci.md); if Action creation prevents reliable title control, fix it whenever editing PR metadata or when a title check fails. Discover the PR number via `gh`—do not guess it.
- **Git identity**: never set or derive `user.name`, `user.email`, `GIT_AUTHOR_*`, `GIT_COMMITTER_*`, or `EMAIL` (see issue #32 where a run used `opencode@users.noreply.github.com`). Stop and report if the workflow-provided identity is missing or wrong.
- **Verification**: follow the same completion gate in [testing-and-server.md](testing-and-server.md) before opening/updating a PR or reporting code changes complete.

## Writing `/oc` Dispatch Comments (Dispatcher-Only)

For humans/coordinators writing `/oc` comments on GitHub issues or PRs (the cloud agent only sees the comment, not this file):

- **Include**: the goal and issue(s) to close, dispatch-specific constraints not in the issue body, and relevant repo files by name.
- **Omit**: local filesystem paths to skills/tools/config, git checkout/submodule/branch setup instructions (the runner prepares the tree; re-invoking setup can trigger auto-commits or collide with runner steps), third-party skill names the runner may lack, and text already in the issue or docs.
