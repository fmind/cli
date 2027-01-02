# Context & Operational Budgets

`fmind` is a stateless Go CLI and MCP stdio bridge serving live portfolio, article, and daily news content from `www.fmind.dev` with zero local cache.

Agreed non-goals and unit or runtime budgets below complement [claims/README.md](README.md) and `fmind --help`, while values proven over loopback live in the generated claim specs (`claims/*.md`).

## Unit & Runtime Budgets

| Setting               | Value                                                                                        | Where verified                                                           |
| :-------------------- | :------------------------------------------------------------------------------------------- | :----------------------------------------------------------------------- |
| Default origin        | `https://www.fmind.dev/api/profile` (`--profile-url`, `FMIND_PROFILE_URL`)                   | Live smoke (`mise run smoke`), unit (`internal/api/api_test.go`)         |
| HTTP and MCP deadline | `15s` default (`--timeout` overrides with a positive duration)                               | Unit (`internal/api/api_test.go`, `internal/mcpbridge/bridge_test.go`)   |
| Markdown AST & output | `32` nesting levels and `8 MiB` rendered output and AST scan cap                             | Unit (`internal/render/render_test.go`)                                  |
| Signal exit codes     | `130` on `SIGINT`, `143` on `SIGTERM`, `0` on broken stdout pipe (`EPIPE`)                   | Subprocess (`cmd/fmind/main_test.go`), unit (`internal/cli/cli_test.go`) |
| Proxy resolution      | Standard `HTTP_PROXY`, `HTTPS_PROXY`, and `NO_PROXY` via `net/http` (loopback always direct) | Unit (`internal/api/api_test.go`)                                        |
| Go runtime floor      | `>= 1.27` static binary (`CGO_ENABLED=0`)                                                    | Module and release metadata (`go.mod`, `.goreleaser.yaml`)               |

## Scope & Non-Goals

- **Stateless live origin**: No local cache, no `--refresh` flag, and no portfolio facts stored in this repository.
- **No built-in pager**: Pipe `fmind read` or `fmind news read` to an external pager if desired.
- **Protocol-only MCP stdio**: `fmind mcp` forwards tools, resources, templates, and prompts dynamically without cookies or caching (`--json`, `--color`, and `--no-color` rejected).
