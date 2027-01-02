# Packages

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Package Layers

Metadata:

- Packages: 8
- Direct imports: 15 (9 shown after transitive reduction)
- External deps: 9
- Proven by: [ARCH-LAYERS](../architecture.md#arch-layers-internal-packages-follow-a-strict-one-way-layer-dag-with-confined-third-party-dependencies) ([`claim_architecture_test.go`](../../claim_architecture_test.go))
- Verified policies:
  - `forbid external in internal/api`
  - `forbid external in internal/content`
  - `forbid external in internal/errs`
  - `forbid external in internal/textguard`
  - `scoped external dependencies`
  - `strict acyclic layers`
- Ignored packages: `.`
- Skipped directories: `docs`

```mermaid
flowchart TB
  accTitle: Package Layers
  accDescr: Transitive reduction of the verified acyclic Go package dependency graph.
  cmd_fmind["L4: cmd/fmind"]
  internal_cli["L3: internal/cli"]
  internal_content["L2: internal/content"]
  internal_mcpbridge["L2: internal/mcpbridge"]
  internal_render["L2: internal/render"]
  internal_api["L1: internal/api"]
  internal_errs["L0: internal/errs"]
  internal_textguard["L0: internal/textguard"]
  cmd_fmind --> internal_cli
  internal_cli --> internal_content
  internal_cli --> internal_mcpbridge
  internal_cli --> internal_render
  internal_content --> internal_api
  internal_mcpbridge --> internal_api
  internal_render --> internal_api
  internal_api --> internal_errs
  internal_api --> internal_textguard
```

| Layer                           | Package              | Description                                                                                                                                  |
| ------------------------------- | -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| L4 (Entrypoint)                 | `cmd/fmind`          | Command fmind renders live data from https://www.fmind.dev and bridges its /mcp server over stdio.                                           |
| L3 (CLI Surface)                | `internal/cli`       | Package cli implements the urfave/cli/v3 command surface for fmind.                                                                          |
| L2 (Domain, Render, and Bridge) | `internal/content`   | Package content filters, counts, and resolves articles and daily news editions.                                                              |
| L2 (Domain, Render, and Bridge) | `internal/mcpbridge` | Package mcpbridge forwards stdio MCP sessions to bounded Streamable HTTP upstreams.                                                          |
| L2 (Domain, Render, and Bridge) | `internal/render`    | Package render formats terminal cards, ANSI styles, and bounded Markdown output.                                                             |
| L1 (Transport)                  | `internal/api`       | Package api fetches bounded, validated live documents from the configured origin over IP-pinned HTTPS.                                       |
| L0 (Primitives)                 | `internal/errs`      | Package errs defines typed user-safe CLI errors with stable snake_case codes, hints, and exit codes.                                         |
| L0 (Primitives)                 | `internal/textguard` | Package textguard detects and escapes terminal control, bare carriage-return, Unicode line-separator, and bidirectional spoofing characters. |

### External Dependencies

| Package              | External Import                                  |
| -------------------- | ------------------------------------------------ |
| `internal/cli`       | `github.com/urfave/cli/v3`                       |
| `internal/mcpbridge` | `github.com/modelcontextprotocol/go-sdk/jsonrpc` |
| `internal/mcpbridge` | `github.com/modelcontextprotocol/go-sdk/mcp`     |
| `internal/render`    | `github.com/yuin/goldmark`                       |
| `internal/render`    | `github.com/yuin/goldmark/ast`                   |
| `internal/render`    | `github.com/yuin/goldmark/extension`             |
| `internal/render`    | `github.com/yuin/goldmark/extension/ast`         |
| `internal/render`    | `github.com/yuin/goldmark/text`                  |
| `internal/render`    | `golang.org/x/term`                              |
