# Release Workflow

Run this workflow only when the user explicitly asks for a release and the target version is known or confirmed.

## Required Secrets

Configure under `Settings → Secrets and variables → Actions` before pushing a release tag:

- `GPG_PRIVATE_KEY` — ASCII-armored GPG key to sign the Homebrew tap commit (imported by `.github/workflows/release.yml`, which derives `GPG_FINGERPRINT` at runtime).
- `HOMEBREW_TAP_SSH_KEY` — SSH key with push access to `xlionjuan/homebrew-tap`.

Missing either secret fails the release job (GPG import or tap push). `GITHUB_TOKEN` and `GPG_FINGERPRINT` are auto-provided by the workflow. The Cosign installer step in `release.yml` is currently unused; if enabling artifact signing, document key material, signing identity, and verification steps here.

## Version Rules

- Tag format: `v{major}.{minor}.{patch}` (no `-beta`, `-rc`, or other suffixes).
- Never infer the target version; ask if missing or ambiguous.

## Steps

1. Update the `version` variable in `main.go` to the target version.
2. Commit: `git commit -m "chore: bump version to vX.Y.Z"`
3. Tag: `git tag -a vX.Y.Z -m "Release vX.Y.Z"`
4. Push: `git push origin main && git push origin vX.Y.Z`

Pushing the tag triggers `.github/workflows/release.yml`, which runs pre-release `just` gates before GoReleaser publishes the release and Homebrew tap update.

## Build Tags & Ldflags

- Keep `CGO_ENABLED=0` with `netgo` and `osusergo` in `.goreleaser.yaml`: they force pure-Go DNS and OS user lookup without libc/`nsswitch` dependencies so binaries run in minimal containers (Alpine, distroless, scratch). Do not remove them without verifying target Linux distros.
- Only pass `-X` ldflags for variables actually declared in `main.go` (`version`, `commit`, `date`); Go silently ignores unknown `-X` targets.
