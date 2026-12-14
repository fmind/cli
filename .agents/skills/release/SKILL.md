---
name: release
description: "Release the fmind CLI to PyPI and GitHub Releases when the owner authorizes a release or vX.Y.Z tag."
---

# Release

Repo-specific checklist for **explicitly authorized** `fmind/cli` releases.

The CD workflow owns PyPI Trusted Publishing, PEP 740 provenance, and GitHub Releases.

## Workflow

### 1. Bump version and changelog

- Check the current published version on PyPI first.
- Run `uv version` to update `pyproject.toml` and `uv.lock`.
- Prepend a curated `## [X.Y.Z] - YYYY-MM-DD` section to `CHANGELOG.md` without running `git-cliff -o`.
- Add a migration note to `README.md` for breaking CLI, JSON, or Python version majors.

```bash
uv version X.Y.Z
```

### 2. Qualify and push main

- Run the full offline gate and live smoke check with zero warnings.
- Commit release metadata only as `chore(release): vX.Y.Z` and push to main.
- Wait for the CI gate workflow to pass on that exact commit before tagging.

```bash
mise run all
mise run smoke
```

### 3. Tag to publish

- Create an annotated tag pointing at HEAD and push it without `--force`.
- Watch the CD workflow rerun CI, build in isolation, attest artifacts, and publish.

```bash
git tag -m vX.Y.Z vX.Y.Z "$(git rev-parse HEAD)"
git push origin refs/tags/vX.Y.Z
```

### 4. Verify publication

- Confirm the peeled tag matches HEAD.
- Confirm the release and PEP 740 provenance appear on PyPI for `fmind`.
- Confirm the immutable GitHub Release and verify its attestation.
- Run the published CLI cleanly via `uvx`.
- On a transient CD failure, rerun only failed jobs (PyPI upload skips existing files).

```bash
release_sha="$(git rev-parse HEAD)"
git ls-remote --exit-code --tags origin "refs/tags/vX.Y.Z" "refs/tags/vX.Y.Z^{}"
tmp="$(mktemp -d)"
gh release download vX.Y.Z -R fmind/cli -D "$tmp"
for f in "$tmp"/*.whl "$tmp"/*.tar.gz; do
  gh attestation verify "$f" -R fmind/cli \
    --signer-workflow fmind/cli/.github/workflows/cd.yml \
    --source-ref refs/tags/vX.Y.Z \
    --source-digest "$release_sha"
done
rm -rf "$tmp"
UV_MALWARE_CHECK=1 uvx --refresh fmind@X.Y.Z --version
# on transient CD failure:
gh run rerun <run-id> --failed
```
