# AGENTS.md

`fmind/cli` is a thin static Go CLI that renders live data from `www.fmind.dev` and bridges its `/mcp` server over stdio.

It stays stateless with no local cache, and no portfolio facts live in this repository (publish new data on `fmind/www` first).

## Principles

- **Live stateless origin**: Fetch all endpoints live from `--profile-url` / `FMIND_PROFILE_URL` with no local cache, validating only rendered fields so unknown upstream fields pass through via `encoding/json/v2` `json:",embed"`.
- **Fail-closed validation**: Validate inputs and remote responses strictly, enforcing bounded exchanges, same-origin redirects (no HTTPS downgrades), IP-pinned dialing (loopback allowed only for explicit loopback origins), and terminal control-sequence guards.
- **Symmetric CLI surface**: Use noun-verb namespaces (`articles [list|read|tags]`, `news [list|read|categories|mediums]`) with `-q`/`--query`, keeping top-level `read <slug>` as an article shortcut.
- **Pipe-safe output and errors**: Keep stdout pipe-safe with top-level JSON objects under `--json`, emitting `fmind: ...` one-line stderr errors in text mode and JSON error envelopes (`error_code`, `message`, optional `hint`) in JSON mode.
- **Protocol-only MCP stdio**: Keep MCP stdio stdout protocol-only, forwarding tools, resources, and prompts dynamically for a POST-only upstream without caching or cookies while respecting proxies, timeouts, and cancellation.
- **Layered static packages**: Build a static binary (`CGO_ENABLED=0`), obey the package import DAG in [architecture_test.go](architecture_test.go), forbid `func init()`, and restrict `os.Exit` to `cmd/fmind`.
- **Synthetic fixtures and living specs**: Keep test and demo fixtures synthetic, edit tests or [claims/CONTEXT.md](claims/CONTEXT.md) rather than generated files under `claims/`, and verify newly consumed fields live before release.

## Commands

- **Full CI gate**: `mise run all` (runs `check`, `test`, and `build`). List tasks via `mise tasks`.
- **Install & format**: `mise run install` (modules and Git hooks) and `mise run format`.
- **Tests & claims**: `mise run test` (offline race tests, coverage, and `claims/` drift) or `mise run claims` to regenerate specs.
- **Focused test**: Run one test via `TZ=UTC go test -race -count=1 -run TestName ./...`.
- **Online checks**: `mise run vuln` (`govulncheck`), `mise run secure` (online audits), and `mise run smoke` (live `www.fmind.dev` and MCP).
- **Release**: Qualify, tag, and publish via [release](.agents/skills/release/SKILL.md).

## Layout

- **`cmd/fmind/` & `internal/`**: Thin CLI entrypoint and layered runtime packages (`errs`, `textguard`, `api`, `content`, `render`, `mcpbridge`, `cli`).
- **`claims/`, `claim_*_test.go` & `tests/smoke/`**: Executable acceptance tests, committed living specs ([claims/README.md](claims/README.md)), and `-tags=smoke` live tests.
- **`.agents/skills/`, `tools/` & `docs/`**: Repo workflows ([release](.agents/skills/release/SKILL.md)), isolated tool modules (`govulncheck`), and demo assets (`docs/assets/`).
- **Docs & policy**: [README.md](README.md) for user usage, [claims/CONTEXT.md](claims/CONTEXT.md) for operational budgets, `mise.toml` for tasks and pins, and `fmind/.github` for community and security defaults.
