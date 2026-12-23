# Git Identity and Tainted Commits

Use this guide whenever commit author/committer identity is missing, disputed,
or configured by a workflow that can create commits.

## Existing Git Identity

Use the git author and committer identity that already exists in the execution
environment. It is safe to inspect it with `git config --get user.name` and
`git config --get user.email`, but do not change it as part of normal PR work.
In particular, do not run:

- `git config user.name ...`
- `git config user.email ...`
- `git config --global user.name ...`
- `git config --global user.email ...`
- `git -c user.name=... -c user.email=... commit`
- `git commit --author=...`

Do not set `GIT_AUTHOR_NAME`, `GIT_AUTHOR_EMAIL`, `GIT_COMMITTER_NAME`,
`GIT_COMMITTER_EMAIL`, or `EMAIL` to influence commits. A generic instruction
such as "use the default git identity", "recreate the commit", or "fix the
author" means to use the currently configured identity with a plain
`git commit ...`; it is not permission to hard-code values such as
`opencode-agent`, `opencode@anomaly.co`, or guessed `*@users.noreply.github.com`
addresses.

If a commit fails because git does not know the author identity, stop and report
the error instead of inventing an identity. If the user explicitly asks you to
investigate missing git identity behavior, use an isolated temporary repository;
do not change global config, this repo's local config, or the commit environment
for this project.

## Tainted Commits

A commit is tainted for publishing when any user message, review comment, PR
metadata, repository instruction, or local evidence says its author or committer
metadata may be wrong. Treat disputed identity as a stop condition, even if the
commit's code changes are otherwise correct.

Do not make a tainted commit the tip of any local or remote branch. Do not
restore, reset to, cherry-pick, revert back to, rebase onto, force-push, or
otherwise republish that commit. This applies even when the request says
"restore the original commit", "try again", "preserve the author", "use the
default identity", or "fix the author".

Do not copy author or committer values from a tainted commit into a new commit,
command-line config, environment variable, workflow setting, or PR explanation as
the intended identity. Those values are evidence of the dispute, not a source of
truth.

To keep the code changes from a tainted commit, first stop and state the metadata
conflict. After the user confirms that the code changes should be recreated,
reapply the patch onto a clean base and create a new commit with a plain
`git commit` using the already configured identity. If the configured identity is
missing or appears to be the disputed identity, stop and ask for human guidance
before committing or pushing.

## Committing Workflows

When a PR adds or changes a GitHub Actions workflow or agent workflow that can
commit, verify the exact author and committer identity used by the workflow or
action. Do not enable workflows that commit as generic or unverified GitHub
noreply identities such as `<tool>@users.noreply.github.com`. Never derive a
commit email from a tool name, action name, repository name, or package name
unless that exact identity is verified. The identity must be an explicit,
reviewed bot/app identity owned by the workflow provider or this repo owner. If
the action config does not make that clear, document the risk and leave the
workflow disabled or blocked for human review.

For OpenCode runs inside GitHub Actions, also see
[docs/agents/opencode-github-actions.md](opencode-github-actions.md#git-identity).
