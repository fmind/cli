# System

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Boundaries

```mermaid
flowchart LR
  accTitle: System boundaries
  accDescr: Runtime-verified inbound actors, external services, and data stores grounded in passing claims.
  system["fmind"]
  in_User_Shell(["User / Shell"])
  in_User_Shell -->|"CLI"| system
  in_Coding_Agent(["Coding Agent"])
  in_Coding_Agent -->|"MCP Stdio"| system
  ext_www_fmind_dev["www.fmind.dev"]
  system -.->|"Origin API and MCP (HTTPS / Streamable HTTP)"| ext_www_fmind_dev
  style ext_www_fmind_dev fill:none,stroke-dasharray:5 3
```

| Kind       | Name             | Peer          | Transport                 | Proven by                                                                                                                                                                                                                   |
| ---------- | ---------------- | ------------- | ------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `inbound`  | CLI              | User / Shell  | `CLI`                     | [CLI-VERSION](../cli.md#cli-version-version-output-works-offline-without-contacting-the-origin), [SAFE-PROFILE-URL](../safety.md#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets) |
| `inbound`  | MCP Stdio        | Coding Agent  | `MCP stdio`               | [MCP-BRIDGE](../mcp.md#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-and-prompts), [MCP-NO-JSON](../mcp.md#mcp-no-json-mcp-command-rejects-json-mode-offline)                                                 |
| `outbound` | Origin API & MCP | www.fmind.dev | `HTTPS / Streamable HTTP` | [CLI-LIVE](../cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache), [SAFE-REDIRECT](../safety.md#safe-redirect-http-redirects-follow-safe-hops-and-block-unsafe-targets)                                    |

### Verified Rules

| Boundary         | Kind     | Rule                                                                                    |
| ---------------- | -------- | --------------------------------------------------------------------------------------- |
| CLI              | `accept` | prints version offline without touching origin                                          |
| CLI              | `reject` | invalid or credentialed origin URL exits 2 without leaking credentials                  |
| MCP Stdio        | `accept` | forwards tools, resources, templates, and prompts over stdio                            |
| MCP Stdio        | `reject` | rejects --json on protocol-only stdio bridge                                            |
| Origin API & MCP | `accept` | fetches live profile, news, and Markdown with zero local cache                          |
| Origin API & MCP | `reject` | blocks excess redirect hops, non-HTTP schemes, cross-origin, and credentialed redirects |
