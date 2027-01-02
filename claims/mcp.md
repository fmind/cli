# MCP Bridge

Stateless stdio forwarding to Streamable HTTP MCP upstreams and strict CLI boundaries.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     4 |           4 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                           | Title                                                                | Source                                                                |
| ------------- | -------------------------------------------------------------------------------------------- | -------------------------------------------------------------------- | --------------------------------------------------------------------- |
| [implemented] | [MCP-BRIDGE](#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-and-prompts)       | MCP stdio bridge forwards remote tools, resources, and prompts       | [`claim_mcp_test.go`](../claim_mcp_test.go) (`TestClaimMCPBridge`)    |
| [implemented] | [MCP-ERROR](#mcp-error-mcp-startup-failures-report-clean-errors-without-leaking-credentials) | MCP startup failures report clean errors without leaking credentials | [`claim_mcp_test.go`](../claim_mcp_test.go) (`TestClaimMCPError`)     |
| [implemented] | [MCP-ISOLATION](#mcp-isolation-upstream-mcp-errors-stay-isolated-without-closing-the-bridge) | Upstream MCP errors stay isolated without closing the bridge         | [`claim_mcp_test.go`](../claim_mcp_test.go) (`TestClaimMCPIsolation`) |
| [implemented] | [MCP-NO-JSON](#mcp-no-json-mcp-command-rejects-json-mode-offline)                            | MCP command rejects JSON mode offline                                | [`claim_mcp_test.go`](../claim_mcp_test.go) (`TestClaimMCPNoJSON`)    |

## Dependencies

```mermaid
flowchart LR
  accTitle: MCP Bridge Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  MCP_BRIDGE["MCP-BRIDGE"]
  MCP_ERROR["MCP-ERROR"]
  MCP_ISOLATION["MCP-ISOLATION"]
  MCP_NO_JSON["MCP-NO-JSON"]
  subgraph ext_cli["CLI"]
    CLI_JSON(["CLI-JSON"])
  end
  subgraph ext_safety["Safety"]
    SAFE_PROFILE_URL(["SAFE-PROFILE-URL"])
    SAFE_REDIRECT(["SAFE-REDIRECT"])
  end
  MCP_ISOLATION --> MCP_BRIDGE
  MCP_BRIDGE -.-> SAFE_REDIRECT
  MCP_ERROR -.-> SAFE_PROFILE_URL
  MCP_NO_JSON -.-> CLI_JSON
```

## MCP-BRIDGE: MCP stdio bridge forwards remote tools, resources, and prompts

Spawning fmind mcp forwards the upstream surface over protocol-only stdio with zero stderr output across auto and legacy MCP protocol modes.

| Case   | mode     | Status        |
| ------ | -------- | ------------- |
| auto   | `auto`   | [implemented] |
| legacy | `legacy` | [implemented] |

Case `auto`:

Steps:

- [x] boundary: MCP Stdio
  - [x] accept: forwards tools, resources, templates, and prompts over stdio
    - [x] Verify forwarded instructions plus list and call remote tools
    - [x] List and read remote resources and templates
    - [x] List and render remote prompts
    - [x] Verify zero stderr output after bridge shutdown

Records:

- `forwarded_tools_count`: `1`
- `forwarded_resources_count`: `1`
- `forwarded_templates_count`: `1`
- `forwarded_prompts_count`: `1`
- `stderr_bytes`: `0`

Case `legacy`:

Steps:

- [x] Verify forwarded instructions plus list and call remote tools
- [x] List and read remote resources and templates
- [x] List and render remote prompts
- [x] Verify zero stderr output after bridge shutdown

Records:

- `forwarded_tools_count`: `1`
- `forwarded_resources_count`: `1`
- `forwarded_templates_count`: `1`
- `forwarded_prompts_count`: `1`
- `stderr_bytes`: `0`

Metadata:

- Status: [implemented]
- Source: [`claim_mcp_test.go`](../claim_mcp_test.go) (`TestClaimMCPBridge`)
- Requires: [SAFE-REDIRECT](safety.md#safe-redirect-http-redirects-follow-safe-hops-and-block-unsafe-targets)
- Tags: `mcp`
- Diagrams: [MCP](diagrams/mcp.md), [System](diagrams/system.md)

## MCP-ERROR: MCP startup failures report clean errors without leaking credentials

Invalid and credentialed origin URLs fail offline with exit code 2, and unreachable MCP servers exit with code 1, always emitting empty stdout and one fmind: stderr line without tracebacks or userinfo.

| Case             | case               | Status        |
| ---------------- | ------------------ | ------------- |
| credentialed-url | `credentialed-url` | [implemented] |
| invalid-url      | `invalid-url`      | [implemented] |
| unreachable      | `unreachable`      | [implemented] |

Metadata:

- Status: [implemented]
- Source: [`claim_mcp_test.go`](../claim_mcp_test.go) (`TestClaimMCPError`)
- Requires: [SAFE-PROFILE-URL](safety.md#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets)
- Tags: `mcp` `security`

## MCP-ISOLATION: Upstream MCP errors stay isolated without closing the bridge

Failing tool or resource calls return protocol errors to the client without crashing the stdio session or polluting stderr.

Steps:

- [x] Trigger failing tool and resource requests against the upstream
- [x] Confirm subsequent calls still succeed on the same bridge session

Records:

- `stderr_bytes`: `0`

Metadata:

- Status: [implemented]
- Source: [`claim_mcp_test.go`](../claim_mcp_test.go) (`TestClaimMCPIsolation`)
- Requires: [MCP-BRIDGE](#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-and-prompts)
- Tags: `mcp` `security`

## MCP-NO-JSON: MCP command rejects JSON mode offline

Because fmind mcp owns stdout for JSON-RPC, passing --json before or after mcp exits with code 2, empty stdout, and zero tracebacks without touching the origin.

| Case       | invocation   | Status        |
| ---------- | ------------ | ------------- |
| --json mcp | `--json mcp` | [implemented] |
| mcp --json | `mcp --json` | [implemented] |

Steps:

- [x] boundary: MCP Stdio
  - [x] reject: rejects --json on protocol-only stdio bridge

Metadata:

- Status: [implemented]
- Source: [`claim_mcp_test.go`](../claim_mcp_test.go) (`TestClaimMCPNoJSON`)
- Requires: [CLI-JSON](cli.md#cli-json-piped-json-output-is-compact-and-preserves-extra-fields)
- Tags: `cli` `mcp`
- Diagrams: [System](diagrams/system.md)
