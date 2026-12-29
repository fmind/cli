# Context & Operational Budgets

Agreed defaults, non-goals, and operational budgets for `fmind` that sit alongside the executable specs in [README.md](README.md). Values proven quickly over loopback live in generated claim files, while live-network and unit guarantees live here.

## Operational Budgets & Defaults

| Setting                | Value                                                                                    | Where verified                                                                   |
| ---------------------- | ---------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| Default origin         | `https://www.fmind.dev/api/profile` (`--profile-url`, `FMIND_PROFILE_URL`)               | Live check (`mise run smoke`), unit (`internal/api/api_test.go`)                 |
| HTTP and MCP deadline  | `15s` default (`--timeout` overrides with positive duration)                             | Unit (`internal/api/api_test.go`, `internal/mcpbridge/bridge_test.go`)           |
| Max response payload   | `8 MiB` (`8,388,608` bytes)                                                              | Claim (`SAFE-BOUNDS`), unit (`internal/api/api_test.go`)                         |
| Max JSON nesting depth | `32` containers (scalars excluded)                                                       | Claim (`SAFE-BOUNDS`), unit (`internal/api/api_test.go`)                         |
| Max Markdown AST depth | `32` levels (`8 MiB` rendered output cap)                                                | Unit (`internal/render/render_test.go`)                                          |
| Max HTTP redirects     | `3` hops, same-origin only, no HTTPS downgrade, IP-pinned dialing                        | Claim (`SAFE-REDIRECT`), unit (`internal/api/api_test.go`)                       |
| List default limits    | `articles=6` (`10` when filtering), `news=1` (`10` when filtering)                       | Claim (`CONTENT-LIMITS`)                                                         |
| `--limit` bounds       | `1` to `200`                                                                             | Claims (`CONTENT-LIMITS`, `SAFE-USAGE`)                                          |
| Ambiguous slug preview | `10` candidates before `(+N more)`                                                       | Claim (`CONTENT-READ`)                                                           |
| JSON output contract   | Top-level objects, `total`/`truncated` on list commands, stderr JSON error envelope      | Claims (`CLI-JSON`, `CONTENT-LIMITS`, `SAFE-BOUNDS`), `internal/cli/cli_test.go` |
| Color and TTY control  | `--color=auto\|always\|never`, `--no-color`, `NO_COLOR`, `CLICOLOR=0`                    | Claim (`CLI-COLOR`), unit (`internal/render/render_test.go`)                     |
| Exit codes             | `0` ok, `1` runtime failure, `2` usage / invalid origin URL, `130` interrupt, `143` term | Claims (`CLI-*`, `SAFE-*`), `cmd/fmind/main_test.go`, `internal/cli/cli_test.go` |
| Merged coverage floors | `>= 80%` total, `>= 70%` per production package (`GOCOVERDIR`)                           | `internal/covcheck` (`mise run coverage`)                                        |
| Go runtime floor       | `>= 1.27` (static `CGO_ENABLED=0` binary)                                                | Module metadata (`go.mod`, `.goreleaser.yaml`)                                   |

## Scope & Non-Goals

- **Stateless live origin**: No local cache, no `--refresh` flag, and no portfolio facts stored in this repository.
- **No built-in pager**: Pipe `fmind read` to an external pager if desired.
- **Protocol-only MCP stdio**: `fmind mcp` is built into the single static binary and forwards tools, resources, templates, and prompts dynamically without cookies or caching (`--json` rejected).
