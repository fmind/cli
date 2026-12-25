# AGENTS.md

Thin Go CLI rendering live data from `www.fmind.dev` and bridging its `/mcp` server over stdio.

Stateless with no local cache, and no portfolio facts live in this repository (publish new data on `fmind/www` first).

## Principles

- **Live stateless origin**: Fetch all endpoints live from `FMIND_PROFILE_URL` with no local cache, validating only rendered fields so new upstream fields pass through.
- **Fail-closed validation**: Validate inputs and remote responses strictly, enforcing bounded exchanges, same-origin redirects (no HTTPS downgrades), IP-pinned dialing (loopback allowed only for explicit loopback origins), and terminal control-sequence guards.
- **Clean CLI contract**: Emit `fmind: ...` one-line stderr errors in text mode and JSON error envelopes (`error_code`, `message`, optional `hint`) when `--json` is active, keeping stdout pipe-safe with top-level JSON objects.
- **Protocol-only MCP stdio**: Keep MCP stdio stdout protocol-only, forwarding tools, resources, and prompts dynamically for a POST-only upstream without caching or cookies while respecting proxies, timeouts, and cancellation.
- **Synthetic fixtures and living specs**: Keep test and demo fixtures synthetic, edit tests or [claims/CONTEXT.md](claims/CONTEXT.md) rather than generated files under `claims/`, and verify newly consumed fields live before release.

## Commands

- **Install**: `mise run install`
- **Format**: `mise run format`
- **Test and claims check**: `mise run test`
- **Merged coverage gate**: `mise run coverage`
- **Focused test**: `TZ=UTC go test -race -count=1 -run TestName ./...`
- **Regenerate claims**: `mise run claims`
- **Full gate**: `mise run all`
- **Vulnerability scan**: `mise run vuln`
- **Capability audit**: `mise run caps`
- **Live smoke**: `mise run smoke`
- **Release**: follow [release](.agents/skills/release/SKILL.md).

## Layout

- **Go packages**: thin CLI entrypoint under `cmd/fmind/` and cohesive `internal/` packages (including build-tagged `smoke`).
- **Specs**: `claim_*_test.go` acceptance tests and committed living specs under `claims/`.
- **Skills and docs**: `.agents/skills/` for repo workflows, [README.md](README.md) for usage, and `fmind/.github` for community and security defaults.
