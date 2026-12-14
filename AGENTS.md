# AGENTS.md

Thin Python CLI rendering live data from `www.fmind.dev` and bridging its `/mcp` server over stdio.

Stateless with no local cache, and **no portfolio facts live in this repo** (publish new data on `fmind/www` first).

## Principles

### Single live origin

- Fetch all endpoints live from `FMIND_PROFILE_URL` with no local cache.
- Validate only rendered fields so new upstream fields pass through.
- Verify newly consumed fields live (`mise run smoke`) before release.

### Untrusted-origin boundary

- Validate user inputs and remote responses strictly.
- Enforce bounded HTTP exchanges and safe redirects (no scheme or HTTPS downgrades).
- Guard terminal output against control sequences.
- Keep test fixtures strictly synthetic.

### Clean CLI and terminal UX

- Surface failures as one-line `fmind: ...` stderr errors with no tracebacks.
- Keep commands aligned with upstream sections with composable `--json`.
- Keep output pipe- and copy-paste-safe (unwrapped URLs, quoted shell hints).

### Stateless MCP bridge

- Keep stdio stdout protocol-only.
- Forward remote tools, resources, and prompts dynamically for a POST-only upstream without caching or cookies.
- Respect environment proxies and propagate cancellation.

## Commands

- **Install**: `mise run install`
- **Unified test suite + claims check**: `mise run test`
- **Focused test**: `TZ=UTC uv run --locked --all-extras pytest -q tests/<file>.py`
- **Preview claims to stdout**: `TZ=UTC uv run --locked --all-extras pytest tests/claims/<file>.py --claims-preview`
- **Regenerate claims**: `mise run claims`
- **Format**: `mise run format`
- **Full gate**: `mise run all` (static checks, tests with claims check, build; CI sets `UV_NO_EDITABLE=1` to test the installed wheel; list all via `mise tasks`).
- **Live smoke**: `mise run smoke` (`tests/smoke.py`, manual pre-release check).
- **Release**: Follow [release](.agents/skills/release/SKILL.md).

## Layout

- **`src/fmind/`**: CLI, HTTP/validation, Rich rendering, and optional MCP stdio bridge.
- **`tests/` & `tests/claims/`**: Offline unit tests, live smoke (`tests/smoke.py`), and black-box `@claim` specs rendered into `claims/`.
- **`.agents/skills/`**: Repo release workflow (`release`).
- **Docs and defaults**: [README.md](README.md) and [claims/README.md](claims/README.md); community and security defaults inherit from `fmind/.github`.
