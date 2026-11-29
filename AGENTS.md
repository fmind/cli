# AGENTS.md

Thin Python CLI (`typer`, `rich`; optional `mcp` extra) rendering live data from `www.fmind.dev` and bridging its `/mcp` server over stdio. Stateless with no local cache, and **no portfolio facts live in this repo** (publish new data on `fmind/www` first).

## Principles

- **Single live origin**: Fetch `/api/profile`, `/api/news`, and `/articles/<slug>.md` live (`Cache-Control: no-cache`, no cache or `--refresh`), rooted at `FMIND_PROFILE_URL`. `PROFILE_SHAPE` and `NEWS_SHAPE` check only rendered keys; newly consumed fields must be live (`mise run smoke`) before release.
- **Minimal dependencies**: Keep only `typer` and `rich` in base dependencies; only `fmind.mcp` imports `mcp`, `mcp_types`, or `httpx2` at module level (Ruff `TID253`). Raise lower bounds when `--resolution lowest-direct` fails.
- **Strict boundary validation**: Validate slugs, block unsafe redirects (no credentials, HTTPS downgrade, auth/cookie forwarding, or body drains), close `HTTPError` responses, enforce `15s` / `8 MiB` limits, parse strict JSON (bounded depth, finite numbers, no control/bidi characters), and use synthetic test fixtures only.
- **Stable CLI and terminal output**: Raise `FmindError` for one-line `fmind: ...` stderr errors (exit `1`, usage `2`, `SIGINT` `130`, `BrokenPipeError` `1` quietly; no tracebacks). Keep commands aligned with API sections (`fmind` runs `whoami`; `--json` works before or after commands and overrides `read --raw`), flush stdout, page `read` only on capable TTYs, avoid Rich `Padding`, and keep URLs unwrapped.
- **Stateless MCP bridge**: Keep stdio stdout protocol-only, forward remote tools/resources/prompts without caching, support POST-only upstream (`405` on GET/HEAD), cap redirects (`3`) and exchanges (`15s` / `8 MiB`), and propagate cancellation.

## Commands

- **Install**: `mise run install`
- **Focused test**: `uv run --locked pytest -q tests/<file>.py`
- **Format**: `mise run format`
- **Full gate**: `mise run all` (read-only offline checks, tests, build; list all via `mise tasks`).
- **Live smoke & releases**: `mise run smoke` (`tests/smoke.py`, kept out of offline CI); releases follow [release](.agents/skills/release/SKILL.md) with hand-curated `CHANGELOG.md`.

## Layout

- **`src/fmind/` & `tests/`**: CLI, HTTP/validation, Rich rendering, optional MCP stdio bridge, and offline/smoke tests.
- **`.agents/skills/` & docs**: Repo release workflow (`release`) and [README.md](README.md); community and security defaults inherit from `fmind/.github`.
