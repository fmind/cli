# MCP Bridge

Stateless stdio forwarding to Streamable HTTP MCP upstreams and strict CLI boundaries.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     4 |           4 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                                      | Title                                                                        | Source                                      |
| ------------- | ------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- | ------------------------------------------- |
| [implemented] | [MCP-BRIDGE](#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-prompts-and-instructions)     | MCP stdio bridge forwards remote tools, resources, prompts, and instructions | [`claim_mcp_test.go`](../claim_mcp_test.go) |
| [implemented] | [MCP-ERROR](#mcp-error-mcp-startup-failures-report-a-clean-error-without-leaking-credentials)           | MCP startup failures report a clean error without leaking credentials        | [`claim_mcp_test.go`](../claim_mcp_test.go) |
| [implemented] | [MCP-ISOLATION](#mcp-isolation-per-request-upstream-mcp-errors-stay-isolated-and-keep-the-bridge-alive) | Per-request upstream MCP errors stay isolated and keep the bridge alive      | [`claim_mcp_test.go`](../claim_mcp_test.go) |
| [implemented] | [MCP-NO-JSON](#mcp-no-json-mcp-command-rejects-json-mode-offline-in-any-flag-position)                  | MCP command rejects JSON mode offline in any flag position                   | [`claim_mcp_test.go`](../claim_mcp_test.go) |

## MCP-BRIDGE: MCP stdio bridge forwards remote tools, resources, prompts, and instructions

Spawning fmind mcp forwards the upstream surface over protocol-only stdio with zero stderr output across auto and legacy MCP protocol modes.

| Case   | mode     | Status        |
| ------ | -------- | ------------- |
| auto   | `auto`   | [implemented] |
| legacy | `legacy` | [implemented] |

Steps:

- [x] Verify forwarded instructions plus list and call remote tools
- [x] List and read remote resources and templates
- [x] List and render remote prompts
- [x] Verify zero stderr output after bridge shutdown

Records:

- `forwards_server_instructions`: `true`
- `forwarded_tools_count`: `1`
- `forwarded_resources_count`: `1`
- `forwarded_templates_count`: `1`
- `forwarded_prompts_count`: `1`
- `stderr_bytes`: `0`

Status: [implemented] | Source: [`claim_mcp_test.go`](../claim_mcp_test.go) | Tags: `mcp`

## MCP-ERROR: MCP startup failures report a clean error without leaking credentials

Invalid and credentialed origin URLs fail offline with exit code 2, and unreachable MCP servers exit with code 1, always emitting empty stdout and one fmind: stderr line without tracebacks or userinfo.

| Case             | case               | Status        |
| ---------------- | ------------------ | ------------- |
| credentialed-url | `credentialed-url` | [implemented] |
| invalid-url      | `invalid-url`      | [implemented] |
| unreachable      | `unreachable`      | [implemented] |

Status: [implemented] | Source: [`claim_mcp_test.go`](../claim_mcp_test.go) | Tags: `mcp` `security`

## MCP-ISOLATION: Per-request upstream MCP errors stay isolated and keep the bridge alive

Failing tool or resource calls return protocol errors to the client without crashing the stdio session or polluting stderr.

Steps:

- [x] Trigger failing tool and resource requests against the upstream
- [x] Confirm subsequent calls still succeed on the same bridge session

Records:

- `survives_tool_error`: `true`
- `survives_resource_error`: `true`
- `stderr_bytes`: `0`

Status: [implemented] | Source: [`claim_mcp_test.go`](../claim_mcp_test.go) | Tags: `mcp` `security`

## MCP-NO-JSON: MCP command rejects JSON mode offline in any flag position

Because fmind mcp owns stdout for JSON-RPC, passing --json before or after mcp exits with code 2, empty stdout, and zero tracebacks without touching the origin.

| Case       | invocation   | Status        |
| ---------- | ------------ | ------------- |
| --json mcp | `--json mcp` | [implemented] |
| mcp --json | `mcp --json` | [implemented] |

Status: [implemented] | Source: [`claim_mcp_test.go`](../claim_mcp_test.go) | Tags: `cli` `mcp`
