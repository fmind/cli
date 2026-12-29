---
name: release
description: "Prepare, tag, publish, and verify an fmind Go release via GoReleaser, GitHub Releases, and the Go module proxy."
---

# Release

Repo-specific checklist for explicitly authorized `fmind` releases.

The `cd.yml` workflow gates every version tag on `ci.yml`, publishes static binaries with provenance, and warms `proxy.golang.org`.

## Workflow

### 1. Qualify locally

- Run the full offline gate, live smoke check, vulnerability scan, and GoReleaser snapshot build before committing.

```bash
mise run format
mise run all
mise run vuln
mise run smoke
goreleaser release --snapshot --clean
mise run clean
```

### 2. Commit, push, and tag

- Commit `chore(release): vX.Y.Z` with Lefthook enabled, push `origin main`, and wait for exact-HEAD CI to pass.
- Create and verify a signed annotated tag (explicit `-a` skips signing even with `tag.forceSignAnnotated=true`), then push it to trigger `cd.yml`.

```bash
git tag -s "vX.Y.Z" -m "vX.Y.Z" "$(git rev-parse HEAD)"
git verify-tag "vX.Y.Z"
git push origin "refs/tags/vX.Y.Z"
```

### 3. Verify publication

- Confirm GitHub Release assets and `checksums.txt` are published.
- Confirm `Casks/fmind.rb` is updated by `fmind/homebrew-tap`'s `update.yml` workflow (dispatched with `HOMEBREW_TAP_TOKEN` using `Actions: Read and write` only) and `bucket/fmind.json` is updated by `fmind/scoop-bucket`'s `update.yml` workflow (dispatched with `SCOOP_BUCKET_TOKEN` using `Actions: Read and write` only) in the `release` GitHub environment.
- Confirm `fmind` is listed accurately in both `fmind/homebrew-tap` and `fmind/scoop-bucket` `README.md` tables when onboarding or changing its description.
- Verify release immutability, checksums, and provenance in a temp directory (`gh release verify vX.Y.Z -R fmind/cli`, `gh release verify-asset vX.Y.Z checksums.txt -R fmind/cli`, `shasum -a 256 -c checksums.txt`, and `gh attestation verify <archive> --repo fmind/cli --deny-self-hosted-runners --signer-workflow fmind/cli/.github/workflows/cd.yml --source-ref refs/tags/vX.Y.Z --source-digest <release_sha>`), then test installation via `go install github.com/fmind/cli/v9/cmd/fmind@vX.Y.Z`.

## Gotchas

### Release boundaries

- **Never bypass hooks or CI**: Leave Lefthook checks enabled and wait for exact-HEAD CI before pushing tags.
- **Keep tags immutable**: Never move or delete a published release tag once pushed.

## Documentation

- [CD workflow](../../../.github/workflows/cd.yml)
- [GoReleaser config](../../../.goreleaser.yaml)
