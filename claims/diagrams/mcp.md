# MCP

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Sequences

### MCP stdio bridge call

```mermaid
sequenceDiagram
  accTitle: MCP stdio bridge call
  accDescr: Single-branch runtime messages captured from real execution in passing claims.
  participant Agent
  participant fmind
  participant www_fmind_dev as www.fmind.dev
  Agent->>+fmind: spawn fmind mcp (stdio initialize)
  fmind->>+www_fmind_dev: POST /mcp
  www_fmind_dev-->>fmind: 200 application/json
  deactivate www_fmind_dev
  fmind-->>Agent: MCP session ready
  deactivate fmind
  Agent->>+fmind: tools/list
  fmind->>+www_fmind_dev: POST /mcp
  www_fmind_dev-->>fmind: 200 application/json
  deactivate www_fmind_dev
  fmind-->>Agent: 1 tool (echo)
  deactivate fmind
  Agent->>+fmind: tools/call echo
  fmind->>+www_fmind_dev: POST /mcp
  www_fmind_dev-->>fmind: 200 application/json
  deactivate www_fmind_dev
  fmind-->>Agent: JSON-RPC result (0 stderr)
  deactivate fmind
```

Metadata:

- Participants: `Agent`, `fmind`, `www.fmind.dev`
- Messages: 12
- Proven by: [MCP-BRIDGE](../mcp.md#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-and-prompts) ([`claim_mcp_test.go`](../../claim_mcp_test.go))
