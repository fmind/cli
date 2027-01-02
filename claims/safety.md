# Safety

Untrusted-origin validation, bounded exchanges, redirect boundaries, terminal guards, and clean exits.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     6 |           6 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                                              | Title                                                                           | Source                                                                        |
| ------------- | --------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| [implemented] | [SAFE-BOUNDS](#safe-bounds-oversized-responses-and-deep-json-fail-closed)                                       | Oversized responses and deep JSON fail closed                                   | [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeBounds`)     |
| [implemented] | [SAFE-ORIGIN](#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks)                     | Upstream origin failures report clean errors without tracebacks                 | [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeOrigin`)     |
| [implemented] | [SAFE-PROFILE-URL](#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets)  | Invalid or credentialed origin URLs fail offline without leaking secrets        | [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeProfileURL`) |
| [implemented] | [SAFE-REDIRECT](#safe-redirect-http-redirects-follow-safe-hops-and-block-unsafe-targets)                        | HTTP redirects follow safe hops and block unsafe targets                        | [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeRedirect`)   |
| [implemented] | [SAFE-TERMINAL](#safe-terminal-terminal-control-sequences-are-rejected-in-prose-and-escaped-in-json-and-errors) | Terminal control sequences are rejected in prose and escaped in JSON and errors | [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeTerminal`)   |
| [implemented] | [SAFE-USAGE](#safe-usage-invalid-cli-usage-fails-offline-without-writing-to-stdout)                             | Invalid CLI usage fails offline without writing to stdout                       | [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeUsage`)      |

## Dependencies

```mermaid
flowchart LR
  accTitle: Safety Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  SAFE_BOUNDS["SAFE-BOUNDS"]
  SAFE_ORIGIN["SAFE-ORIGIN"]
  SAFE_PROFILE_URL["SAFE-PROFILE-URL"]
  SAFE_REDIRECT["SAFE-REDIRECT"]
  SAFE_BOUNDS --> SAFE_ORIGIN
  SAFE_ORIGIN --> SAFE_PROFILE_URL
  SAFE_REDIRECT --> SAFE_PROFILE_URL
```

## SAFE-BOUNDS: Oversized responses and deep JSON fail closed

Responses exceeding the response byte ceiling or JSON nesting limit fail closed with exit code 1, empty stdout, and a single-line stderr error (fmind: in text mode or a JSON error envelope under --json).

Steps:

- [x] Reject a response whose Content-Length exceeds the byte ceiling
- [x] Accept JSON at the maximum nesting depth and reject one level deeper with a JSON error envelope

Records:

- `max_response_bytes`: `8388608`
- `max_json_nesting_depth`: `32`
- `rejected_exit_code`: `1`

Metadata:

- Status: [implemented]
- Source: [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeBounds`)
- Requires: [SAFE-ORIGIN](#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks)
- Tags: `cli` `security`

## SAFE-ORIGIN: Upstream origin failures report clean errors without tracebacks

HTTP errors, malformed JSON, missing required fields, HTML served instead of Markdown, and unreachable origins exit with code 1, empty stdout, and a single fmind: stderr line.

| Case           | case             | Status        |
| -------------- | ---------------- | ------------- |
| html-article   | `html-article`   | [implemented] |
| http-500       | `http-500`       | [implemented] |
| malformed-json | `malformed-json` | [implemented] |
| missing-fields | `missing-fields` | [implemented] |
| unreachable    | `unreachable`    | [implemented] |

Metadata:

- Status: [implemented]
- Source: [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeOrigin`)
- Requires: [SAFE-PROFILE-URL](#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets)
- Tags: `cli` `security`

## SAFE-PROFILE-URL: Invalid or credentialed origin URLs fail offline without leaking secrets

Non-HTTP schemes and --profile-url / FMIND_PROFILE_URL values containing userinfo fail closed with exit code 2, empty stdout, and a single sanitized fmind: stderr line.

| Case           | case             | Status        |
| -------------- | ---------------- | ------------- |
| credentialed   | `credentialed`   | [implemented] |
| invalid-scheme | `invalid-scheme` | [implemented] |

Steps:

- [x] boundary: CLI
  - [x] reject: invalid or credentialed origin URL exits 2 without leaking credentials

Metadata:

- Status: [implemented]
- Source: [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeProfileURL`)
- Tags: `cli` `security`
- Diagrams: [System](diagrams/system.md)

## SAFE-REDIRECT: HTTP redirects follow safe hops and block unsafe targets

Safe same-origin redirects succeed up to the hop cap, while excess hops, ftp://, file://, and credentialed redirect targets fail closed with one stderr line and no leaked userinfo.

Steps:

- [x] Follow a safe same-origin redirect chain at the maximum hop limit
- [x] boundary: Origin API & MCP
  - [x] reject: blocks excess redirect hops, non-HTTP schemes, cross-origin, and credentialed redirects

Records:

- `max_redirect_hops`: `3`
- `rejected_exit_code`: `1`

Metadata:

- Status: [implemented]
- Source: [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeRedirect`)
- Requires: [SAFE-PROFILE-URL](#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets)
- Tags: `security`
- Diagrams: [System](diagrams/system.md)

## SAFE-TERMINAL: Terminal control sequences are rejected in prose and escaped in JSON and errors

Control characters fail closed in validated profile fields and fetched Markdown, while unvalidated --json fields and echoed CLI error messages escape C0, C1, DEL, and bidi codes.

Steps:

- [x] Escape C0, C1 CSI, DEL, and bidi controls in unvalidated pass-through --json fields
- [x] Reject control sequences in validated profile fields and fetched article Markdown
- [x] Escape raw control sequences when untrusted CLI input is echoed in stderr errors

Metadata:

- Status: [implemented]
- Source: [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeTerminal`)
- Tags: `cli` `json` `security`

## SAFE-USAGE: Invalid CLI usage fails offline without writing to stdout

Out-of-range --limit values, empty read slugs, and unknown subcommands exit with code 2, empty stdout, and a helpful stderr diagnostic without contacting the origin.

| Case                 | invocation             | Status        |
| -------------------- | ---------------------- | ------------- |
| articles --limit 0   | `articles --limit 0`   | [implemented] |
| articles --limit 201 | `articles --limit 201` | [implemented] |
| invalid --color      | `invalid --color`      | [implemented] |
| invalid --timeout    | `invalid --timeout`    | [implemented] |
| read &lt;empty>      | `read <empty>`         | [implemented] |
| unknown-command      | `unknown-command`      | [implemented] |

Metadata:

- Status: [implemented]
- Source: [`claim_safety_test.go`](../claim_safety_test.go) (`TestClaimSafeUsage`)
- Tags: `cli` `security`
