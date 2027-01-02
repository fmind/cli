# Requirements

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Claim Requirements

Metadata:

- Modules: 5
- Claims: 20
- Dependencies: 17

Showing 4 of 5 modules with cross-module dependencies.

```mermaid
flowchart LR
  accTitle: Claim Requirements
  accDescr: Cross-module requirement dependencies aggregated by module.
  cli["CLI"]
  content["Content"]
  mcp["MCP Bridge"]
  safety["Safety"]
  cli -->|"1"| safety
  content -->|"4"| cli
  content -->|"2"| safety
  mcp -->|"1"| cli
  mcp -->|"2"| safety
```

| Status | Claim | Module | Title | Requires | Required by |
| --- | --- | --- | --- | --- | --- |
| [implemented] | [ARCH-LAYERS](../architecture.md#arch-layers-internal-packages-follow-a-strict-one-way-layer-dag-with-confined-third-party-dependencies) | [Architecture](../architecture.md) | Internal packages follow a strict one-way layer DAG with confined third-party dependencies |  |  |
| [implemented] | [CLI-COLOR](../cli.md#cli-color-color-suppression-strips-all-ansi-escapes-even-when-color-is-forced) | [CLI](../cli.md) | Color suppression strips all ANSI escapes even when color is forced |  | [CLI-JSON](../cli.md#cli-json-piped-json-output-is-compact-and-preserves-extra-fields) |
| [implemented] | [CLI-IDENTITY](../cli.md#cli-identity-bare-invocation-renders-the-identity-card-and-omits-hints-in-json-mode) | [CLI](../cli.md) | Bare invocation renders the identity card and omits hints in JSON mode |  | [CLI-JSON](../cli.md#cli-json-piped-json-output-is-compact-and-preserves-extra-fields) |
| [implemented] | [CLI-JSON](../cli.md#cli-json-piped-json-output-is-compact-and-preserves-extra-fields) | [CLI](../cli.md) | Piped JSON output is compact and preserves extra fields | [CLI-COLOR](../cli.md#cli-color-color-suppression-strips-all-ansi-escapes-even-when-color-is-forced), [CLI-IDENTITY](../cli.md#cli-identity-bare-invocation-renders-the-identity-card-and-omits-hints-in-json-mode) | [CONTENT-LIMITS](../content.md#content-limits-list-commands-apply-bounded-defaults-and-explicit-limits), [MCP-NO-JSON](../mcp.md#mcp-no-json-mcp-command-rejects-json-mode-offline) |
| [implemented] | [CLI-LIVE](../cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache) | [CLI](../cli.md) | Commands fetch live origin data with no local cache | [SAFE-ORIGIN](../safety.md#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks) | [CONTENT-LIMITS](../content.md#content-limits-list-commands-apply-bounded-defaults-and-explicit-limits), [CONTENT-NEWS](../content.md#content-news-daily-news-filters-editions-lists-taxonomies-and-reads-markdown), [CONTENT-SEARCH](../content.md#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns) |
| [implemented] | [CLI-VERSION](../cli.md#cli-version-version-output-works-offline-without-contacting-the-origin) | [CLI](../cli.md) | Version output works offline without contacting the origin |  |  |
| [implemented] | [CONTENT-LIMITS](../content.md#content-limits-list-commands-apply-bounded-defaults-and-explicit-limits) | [Content](../content.md) | List commands apply bounded defaults and explicit limits | [CLI-JSON](../cli.md#cli-json-piped-json-output-is-compact-and-preserves-extra-fields), [CLI-LIVE](../cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache) |  |
| [implemented] | [CONTENT-NEWS](../content.md#content-news-daily-news-filters-editions-lists-taxonomies-and-reads-markdown) | [Content](../content.md) | Daily news filters editions, lists taxonomies, and reads Markdown | [CLI-LIVE](../cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache), [SAFE-ORIGIN](../safety.md#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks) |  |
| [implemented] | [CONTENT-READ](../content.md#content-read-article-reading-resolves-unique-slugs-and-refuses-misses) | [Content](../content.md) | Article reading resolves unique slugs and refuses misses | [CONTENT-SEARCH](../content.md#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns), [SAFE-TERMINAL](../safety.md#safe-terminal-terminal-control-sequences-are-rejected-in-prose-and-escaped-in-json-and-errors) |  |
| [implemented] | [CONTENT-SEARCH](../content.md#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns) | [Content](../content.md) | Article search matches terms and tags and rejects unknowns | [CLI-LIVE](../cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache) | [CONTENT-READ](../content.md#content-read-article-reading-resolves-unique-slugs-and-refuses-misses) |
| [implemented] | [MCP-BRIDGE](../mcp.md#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-and-prompts) | [MCP Bridge](../mcp.md) | MCP stdio bridge forwards remote tools, resources, and prompts | [SAFE-REDIRECT](../safety.md#safe-redirect-http-redirects-follow-safe-hops-and-block-unsafe-targets) | [MCP-ISOLATION](../mcp.md#mcp-isolation-upstream-mcp-errors-stay-isolated-without-closing-the-bridge) |
| [implemented] | [MCP-ERROR](../mcp.md#mcp-error-mcp-startup-failures-report-clean-errors-without-leaking-credentials) | [MCP Bridge](../mcp.md) | MCP startup failures report clean errors without leaking credentials | [SAFE-PROFILE-URL](../safety.md#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets) |  |
| [implemented] | [MCP-ISOLATION](../mcp.md#mcp-isolation-upstream-mcp-errors-stay-isolated-without-closing-the-bridge) | [MCP Bridge](../mcp.md) | Upstream MCP errors stay isolated without closing the bridge | [MCP-BRIDGE](../mcp.md#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-and-prompts) |  |
| [implemented] | [MCP-NO-JSON](../mcp.md#mcp-no-json-mcp-command-rejects-json-mode-offline) | [MCP Bridge](../mcp.md) | MCP command rejects JSON mode offline | [CLI-JSON](../cli.md#cli-json-piped-json-output-is-compact-and-preserves-extra-fields) |  |
| [implemented] | [SAFE-BOUNDS](../safety.md#safe-bounds-oversized-responses-and-deep-json-fail-closed) | [Safety](../safety.md) | Oversized responses and deep JSON fail closed | [SAFE-ORIGIN](../safety.md#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks) |  |
| [implemented] | [SAFE-ORIGIN](../safety.md#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks) | [Safety](../safety.md) | Upstream origin failures report clean errors without tracebacks | [SAFE-PROFILE-URL](../safety.md#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets) | [CLI-LIVE](../cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache), [CONTENT-NEWS](../content.md#content-news-daily-news-filters-editions-lists-taxonomies-and-reads-markdown), [SAFE-BOUNDS](../safety.md#safe-bounds-oversized-responses-and-deep-json-fail-closed) |
| [implemented] | [SAFE-PROFILE-URL](../safety.md#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets) | [Safety](../safety.md) | Invalid or credentialed origin URLs fail offline without leaking secrets |  | [MCP-ERROR](../mcp.md#mcp-error-mcp-startup-failures-report-clean-errors-without-leaking-credentials), [SAFE-ORIGIN](../safety.md#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks), [SAFE-REDIRECT](../safety.md#safe-redirect-http-redirects-follow-safe-hops-and-block-unsafe-targets) |
| [implemented] | [SAFE-REDIRECT](../safety.md#safe-redirect-http-redirects-follow-safe-hops-and-block-unsafe-targets) | [Safety](../safety.md) | HTTP redirects follow safe hops and block unsafe targets | [SAFE-PROFILE-URL](../safety.md#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets) | [MCP-BRIDGE](../mcp.md#mcp-bridge-mcp-stdio-bridge-forwards-remote-tools-resources-and-prompts) |
| [implemented] | [SAFE-TERMINAL](../safety.md#safe-terminal-terminal-control-sequences-are-rejected-in-prose-and-escaped-in-json-and-errors) | [Safety](../safety.md) | Terminal control sequences are rejected in prose and escaped in JSON and errors |  | [CONTENT-READ](../content.md#content-read-article-reading-resolves-unique-slugs-and-refuses-misses) |
| [implemented] | [SAFE-USAGE](../safety.md#safe-usage-invalid-cli-usage-fails-offline-without-writing-to-stdout) | [Safety](../safety.md) | Invalid CLI usage fails offline without writing to stdout |  |  |
