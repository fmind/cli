# MCP Bridge

Stateless stdio forwarding to Streamable HTTP MCP upstreams and strict CLI boundaries.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     4 |           4 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                             | Source                                                    |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------- |
| [implemented] | [MCP-BRIDGE: MCP stdio bridge forwards remote tools, resources, prompts, and instructions](#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-prompts-and-instructions) | [`tests/claims/test_mcp.py`](../tests/claims/test_mcp.py) |
| [implemented] | [MCP-ERROR: MCP startup failures report a clean error without leaking credentials](#mcp-error-mcp-startup-failures-report-a-clean-error-without-leaking-credentials)              | [`tests/claims/test_mcp.py`](../tests/claims/test_mcp.py) |
| [implemented] | [MCP-ISOLATION: Per-request upstream MCP errors stay isolated and keep the bridge alive](#mcp-isolation-per-request-upstream-mcp-errors-stay-isolated-and-keep-the-bridge-alive)  | [`tests/claims/test_mcp.py`](../tests/claims/test_mcp.py) |
| [implemented] | [MCP-NO-JSON: MCP command rejects JSON mode offline in any flag position](#mcp-no-json-mcp-command-rejects-json-mode-offline-in-any-flag-position)                                | [`tests/claims/test_mcp.py`](../tests/claims/test_mcp.py) |

## MCP-BRIDGE: MCP stdio bridge forwards remote tools, resources, prompts, and instructions

Status: [implemented]

Spawning `python -W error -m fmind mcp` forwards the upstream surface over protocol-only stdio with zero warnings or stderr output across `auto` and `legacy` MCP client modes.

| mode     | Status        |
| -------- | ------------- |
| `auto`   | [implemented] |
| `legacy` | [implemented] |

Steps:

- [x] Verify forwarded instructions plus list and call remote tools
- [x] List and read remote resources and templates
- [x] List and render remote prompts
- [x] Verify zero warnings and empty stderr after bridge shutdown

Records:

- `forwards_server_instructions`: `true`
- `forwarded_tools_count`: `1`
- `forwarded_resources_count`: `1`
- `forwarded_templates_count`: `1`
- `forwarded_prompts_count`: `1`
- `stderr_bytes`: `0`

Metadata:

- Source: [`tests/claims/test_mcp.py`](../tests/claims/test_mcp.py)
- Tags: `mcp`

## MCP-ERROR: MCP startup failures report a clean error without leaking credentials

Status: [implemented]

Invalid URLs, credentialed origins, and unreachable MCP servers exit with code 1, empty stdout, and one `fmind:` stderr line without tracebacks or userinfo.

| case               | Status        |
| ------------------ | ------------- |
| `credentialed-url` | [implemented] |
| `invalid-url`      | [implemented] |
| `unreachable`      | [implemented] |

Metadata:

- Source: [`tests/claims/test_mcp.py`](../tests/claims/test_mcp.py)
- Tags: `mcp` `security`

## MCP-ISOLATION: Per-request upstream MCP errors stay isolated and keep the bridge alive

Status: [implemented]

Failing tool or resource calls return protocol errors to the client without crashing the stdio session or polluting stderr.

Steps:

- [x] Trigger failing tool and resource requests against the upstream
- [x] Confirm subsequent calls still succeed on the same bridge session

Records:

- `survives_tool_error`: `true`
- `survives_resource_error`: `true`
- `stderr_bytes`: `0`

Metadata:

- Source: [`tests/claims/test_mcp.py`](../tests/claims/test_mcp.py)
- Tags: `mcp` `security`

## MCP-NO-JSON: MCP command rejects JSON mode offline in any flag position

Status: [implemented]

Because `fmind mcp` owns stdout for JSON-RPC, passing `--json` before or after `mcp` exits with code 2, empty stdout, and zero tracebacks without touching the origin.

| invocation   | Status        |
| ------------ | ------------- |
| `--json mcp` | [implemented] |
| `mcp --json` | [implemented] |

Metadata:

- Source: [`tests/claims/test_mcp.py`](../tests/claims/test_mcp.py)
- Tags: `cli` `mcp`
