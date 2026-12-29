# Safety

Untrusted-origin validation, bounded exchanges, redirect boundaries, terminal guards, and clean exits.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     6 |           6 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                                              | Title                                                                           | Source                                            |
| ------------- | --------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------- | ------------------------------------------------- |
| [implemented] | [SAFE-BOUNDS](#safe-bounds-oversized-responses-and-overly-deep-json-fail-closed-at-documented-bounds)           | Oversized responses and overly deep JSON fail closed at documented bounds       | [`claim_safety_test.go`](../claim_safety_test.go) |
| [implemented] | [SAFE-ORIGIN](#safe-origin-upstream-origin-failures-report-a-clean-error-without-tracebacks)                    | Upstream origin failures report a clean error without tracebacks                | [`claim_safety_test.go`](../claim_safety_test.go) |
| [implemented] | [SAFE-PROFILE-URL](#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets)  | Invalid or credentialed origin URLs fail offline without leaking secrets        | [`claim_safety_test.go`](../claim_safety_test.go) |
| [implemented] | [SAFE-REDIRECT](#safe-redirect-http-redirects-follow-safe-hops-and-block-unsafe-or-excessive-targets)           | HTTP redirects follow safe hops and block unsafe or excessive targets           | [`claim_safety_test.go`](../claim_safety_test.go) |
| [implemented] | [SAFE-TERMINAL](#safe-terminal-terminal-control-sequences-are-rejected-in-prose-and-escaped-in-json-and-errors) | Terminal control sequences are rejected in prose and escaped in JSON and errors | [`claim_safety_test.go`](../claim_safety_test.go) |
| [implemented] | [SAFE-USAGE](#safe-usage-invalid-cli-usage-fails-offline-without-writing-to-stdout)                             | Invalid CLI usage fails offline without writing to stdout                       | [`claim_safety_test.go`](../claim_safety_test.go) |

## SAFE-BOUNDS: Oversized responses and overly deep JSON fail closed at documented bounds

Responses exceeding the response byte ceiling or JSON nesting limit fail closed with exit code 1, empty stdout, and a single fmind: stderr line.

Steps:

- [x] Reject a response whose Content-Length exceeds the byte ceiling
- [x] Accept JSON at the maximum nesting depth and reject one level deeper with a JSON error envelope

Records:

- `max_response_bytes`: `8388608`
- `max_json_nesting_depth`: `32`
- `rejected_exit_code`: `1`

Status: [implemented] | Source: [`claim_safety_test.go`](../claim_safety_test.go) | Tags: `cli` `security`

## SAFE-ORIGIN: Upstream origin failures report a clean error without tracebacks

HTTP errors, malformed JSON, missing required fields, HTML served instead of Markdown, and unreachable origins exit with code 1, empty stdout, and a single fmind: stderr line.

| Case           | case             | Status        |
| -------------- | ---------------- | ------------- |
| html-article   | `html-article`   | [implemented] |
| http-500       | `http-500`       | [implemented] |
| malformed-json | `malformed-json` | [implemented] |
| missing-fields | `missing-fields` | [implemented] |
| unreachable    | `unreachable`    | [implemented] |

Status: [implemented] | Source: [`claim_safety_test.go`](../claim_safety_test.go) | Tags: `cli` `security`

## SAFE-PROFILE-URL: Invalid or credentialed origin URLs fail offline without leaking secrets

Non-HTTP schemes and --profile-url / FMIND_PROFILE_URL values containing userinfo fail closed with exit code 2, empty stdout, and a single sanitized fmind: stderr line.

| Case           | case             | Status        |
| -------------- | ---------------- | ------------- |
| credentialed   | `credentialed`   | [implemented] |
| invalid-scheme | `invalid-scheme` | [implemented] |

Status: [implemented] | Source: [`claim_safety_test.go`](../claim_safety_test.go) | Tags: `cli` `security`

## SAFE-REDIRECT: HTTP redirects follow safe hops and block unsafe or excessive targets

Safe same-origin redirects succeed up to the hop cap, while excess hops, ftp://, file://, and credentialed redirect targets fail closed with one stderr line and no leaked userinfo.

Steps:

- [x] Follow a safe same-origin redirect chain at the maximum hop limit
- [x] Reject a redirect chain that exceeds the hop cap
- [x] Reject ftp://, file://, cross-origin, and live-loopback credentialed redirects without leaking userinfo

Records:

- `max_redirect_hops`: `3`
- `rejected_exit_code`: `1`

Status: [implemented] | Source: [`claim_safety_test.go`](../claim_safety_test.go) | Tags: `security`

## SAFE-TERMINAL: Terminal control sequences are rejected in prose and escaped in JSON and errors

Control characters fail closed in validated profile fields and fetched Markdown, while unvalidated --json fields and echoed CLI error messages escape C0, C1, DEL, and bidi codes.

Steps:

- [x] Escape C0, C1 CSI, DEL, and bidi controls in unvalidated pass-through --json fields
- [x] Reject control sequences in validated profile fields and fetched article Markdown
- [x] Escape raw control sequences when untrusted CLI input is echoed in stderr errors

Records:

- `json_escapes_controls`: `true`
- `rendered_text_rejects_controls`: `true`
- `stderr_errors_escape_controls`: `true`

Status: [implemented] | Source: [`claim_safety_test.go`](../claim_safety_test.go) | Tags: `cli` `json` `security`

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

Status: [implemented] | Source: [`claim_safety_test.go`](../claim_safety_test.go) | Tags: `cli` `security`
