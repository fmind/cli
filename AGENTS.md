# AGENTS.md

Thin Python CLI (`typer`, `rich`; optional `mcp` extra) rendering live data from `www.fmind.dev` and bridging its `/mcp` server over stdio. Stateless with no local cache, and **no portfolio facts live in this repo** (publish new data on `fmind/www` first).

## Principles

- **Single live origin**: Fetch profile, news, and Markdown articles live (`Cache-Control: no-cache`, no cache or `--refresh`), rooted at `FMIND_PROFILE_URL`. Validate only rendered keys so new website fields pass through; newly consumed fields must be live (`mise run smoke`) before release.
- **Minimal dependencies**: Keep only `typer` and `rich` in base dependencies; only `fmind.mcp` imports `mcp`, `mcp_types`, or `httpx2` at module level (Ruff `TID253`). Raise lower bounds when `--resolution lowest-direct` fails.
- **Strict boundary validation**: Validate slugs, block unsafe redirects (no credentials, HTTPS downgrade, auth/cookie forwarding, or body drains), close HTTP error responses, bound requests to `15s` / `8 MiB`, parse strict JSON (bounded depth, finite numbers, no control/bidi characters), and use synthetic test fixtures only.
- **Stable CLI and terminal output**: Raise `FmindError` for one-line `fmind: ...` stderr errors (exit `1`, usage `2`, `SIGINT` `130`, `BrokenPipeError` `1` quietly; no tracebacks). Keep commands aligned with API sections (`fmind` runs `whoami`; `--json` works before or after commands and overrides `read --raw`), flush stdout, page `read` only on capable TTYs, avoid Rich `Padding`, quote shell hints, and keep URLs unwrapped.
- **Stateless MCP bridge**: Keep stdio stdout protocol-only, forward remote tools/resources/prompts without caching or cookies, support POST-only upstream (`405` on GET/HEAD), respect environment proxies, cap redirects (`3`) without draining redirect bodies, enforce the exchange bounds, and propagate cancellation.

## Commands

- **Install**: `mise run install`
- **Focused test**: `TZ=UTC uv run --locked --extra mcp pytest -q tests/<file>.py`
- **Format**: `mise run format`
- **Full gate**: `mise run all` (checks, tests, build, isolated wheel smoke; list all via `mise tasks`).
- **Live smoke & releases**: `mise run smoke` (`tests/smoke.py`, kept out of PR CI); releases follow [release](.agents/skills/release/SKILL.md) with hand-curated `CHANGELOG.md`.

## Layout

- **`src/fmind/` & `tests/`**: CLI, HTTP/validation, Rich rendering, optional MCP stdio bridge, and offline/smoke tests.
- **`.agents/skills/` & docs**: Repo release workflow (`release`) and [README.md](README.md); community and security defaults inherit from `fmind/.github`.
