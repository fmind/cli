---
name: release
description: "Release the fmind CLI to PyPI and GitHub Releases when the owner authorizes a release or vX.Y.Z tag."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/cli/tree/main/.agents/skills/release
  created: "2026-10-31"
  updated: "2026-11-29"
---

# Release

Repo-specific checklist for **explicitly authorized** `fmind/cli` releases; generic SemVer, tag immutability, and verification rules live in global `git-delivery` (`release`). `cd.yml` owns PyPI Trusted Publishing, PEP 740 provenance, and GitHub Releases.

## Workflow

1. **Bump version and changelog**: check live PyPI (`fmind`), run `uv version X.Y.Z` (updates `pyproject.toml` and `uv.lock`), and prepend `## [X.Y.Z] - YYYY-MM-DD` to `CHANGELOG.md` (curate user-facing changes; never run `git-cliff -o`; add a `README.md` migration note on breaking CLI/`--json`/`requires-python` majors).
1. **Qualify locally**: run `mise run all` and `mise run smoke` with zero warnings.
1. **Commit, push, and gate CI**: commit `chore(release): vX.Y.Z` (release metadata only), push `origin main`, and wait for every `ci.yml` job (`gate`, `compat`, `lowest`, `smoke`) on exact `HEAD`.
1. **Tag to publish**: push signed/annotated `vX.Y.Z` without `--force` and watch `cd.yml` (reruns `ci.yml`, builds in isolation, attests, publishes):

   ```bash
   git tag -m vX.Y.Z vX.Y.Z "$(git rev-parse HEAD)"
   git push origin refs/tags/vX.Y.Z
   ```

1. **Verify publication**: confirm peeled tag matches `HEAD`, PyPI `fmind` + PEP 740 provenance (`fmind/cli`, `cd.yml`), immutable GitHub Release + `gh attestation verify`, and `uvx --refresh fmind@X.Y.Z --version`. On transient CD failures, rerun with `gh run rerun <run-id> --failed` (`skip-existing: true`).
