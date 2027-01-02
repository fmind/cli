# AGENTS.md

`fmind/cli` is a thin static Go CLI that renders live data from `www.fmind.dev` and bridges its `/mcp` server over stdio.

It stays stateless with no local cache, and no portfolio facts belong in this repository (publish new data on `fmind/www` first).

## Principles

- **Forward-compatible live client**: Fetch all data live from the configured origin and validate only rendered fields so upstream schema additions pass through.
- **Fail-closed security boundary**: Treat remote responses, redirects, and CLI inputs as untrusted and fail closed within the budgets in [claims/CONTEXT.md](claims/CONTEXT.md).
- **Predictable CLI and MCP bridge**: Keep commands symmetric and pipe-safe, and keep `fmind mcp` dynamic and protocol-only over stdio per [claims/README.md](claims/README.md).
- **Synthetic fixtures and living specs**: Keep test and demo fixtures synthetic, edit tests or [claims/CONTEXT.md](claims/CONTEXT.md) rather than generated `claims/` files, and verify newly consumed fields live before release.

## Commands

- **Full gate**: `mise run all` runs static checks, offline race tests, `claims/` drift, and build (list all tasks via `mise tasks`).
- **Focused test and specs**: `TZ=UTC go test -race -count=1 -run TestName ./...` for one test, and `mise run claims` to regenerate `claims/`.
- **Online checks**: `mise run smoke` (live `www.fmind.dev` and MCP) and `mise run secure` (vulnerability and link audits).
- **Pre-release**: Run `mise run all`, `mise run vuln`, `mise run smoke`, and `goreleaser release --snapshot --clean` before tagging.

## Layout

- **`cmd/fmind/` and `internal/`**: Thin CLI entrypoint and layered packages governed by [claim_architecture_test.go](claim_architecture_test.go).
- **`claims/`, `claim_*_test.go`, and `tests/smoke/`**: Living specs and grounded diagrams ([claims/README.md](claims/README.md)), operational budgets ([claims/CONTEXT.md](claims/CONTEXT.md)), and live smoke tests.
- **Docs and tooling**: [README.md](README.md) for usage, [SKILL.md](skills/fmind-cli/SKILL.md) for agent CLI guidance, and `mise.toml` for tasks and pins.
