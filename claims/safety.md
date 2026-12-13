# Safety

Untrusted-origin validation, bounded exchanges, redirect boundaries, terminal guards, and clean exits.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     6 |           6 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                                            | Source                                                          |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------- |
| [implemented] | [SAFE-BOUNDS: Oversized responses and overly deep JSON fail closed at documented bounds](#safe-bounds-oversized-responses-and-overly-deep-json-fail-closed-at-documented-bounds)                 | [`tests/claims/test_safety.py`](../tests/claims/test_safety.py) |
| [implemented] | [SAFE-ORIGIN: Upstream origin failures report a clean error without tracebacks](#safe-origin-upstream-origin-failures-report-a-clean-error-without-tracebacks)                                   | [`tests/claims/test_safety.py`](../tests/claims/test_safety.py) |
| [implemented] | [SAFE-PROFILE-URL: Invalid or credentialed origin URLs fail offline without leaking secrets](#safe-profile-url-invalid-or-credentialed-origin-urls-fail-offline-without-leaking-secrets)         | [`tests/claims/test_safety.py`](../tests/claims/test_safety.py) |
| [implemented] | [SAFE-REDIRECT: HTTP redirects follow safe hops and block unsafe or excessive targets](#safe-redirect-http-redirects-follow-safe-hops-and-block-unsafe-or-excessive-targets)                     | [`tests/claims/test_safety.py`](../tests/claims/test_safety.py) |
| [implemented] | [SAFE-TERMINAL: Terminal control sequences are rejected in prose and escaped in JSON and errors](#safe-terminal-terminal-control-sequences-are-rejected-in-prose-and-escaped-in-json-and-errors) | [`tests/claims/test_safety.py`](../tests/claims/test_safety.py) |
| [implemented] | [SAFE-USAGE: Invalid CLI usage fails offline without writing to stdout](#safe-usage-invalid-cli-usage-fails-offline-without-writing-to-stdout)                                                   | [`tests/claims/test_safety.py`](../tests/claims/test_safety.py) |

## SAFE-BOUNDS: Oversized responses and overly deep JSON fail closed at documented bounds

Status: [implemented]

Responses exceeding the response byte ceiling or JSON nesting limit fail closed with exit code 1, empty stdout, and a single `fmind:` stderr line.

Steps:

- [x] Reject a response whose `Content-Length` exceeds the byte ceiling
- [x] Accept JSON at the maximum nesting depth and reject one level deeper

Records:

- `max_response_bytes`: `8388608`
- `max_json_nesting_depth`: `32`
- `rejected_exit_code`: `1`

Metadata:

- Source: [`tests/claims/test_safety.py`](../tests/claims/test_safety.py)
- Tags: `cli` `security`

## SAFE-ORIGIN: Upstream origin failures report a clean error without tracebacks

Status: [implemented]

HTTP errors, malformed JSON, missing required fields, HTML served instead of Markdown, and unreachable origins exit with code 1, empty stdout, and a single `fmind:` stderr line.

| case             | Status        |
| ---------------- | ------------- |
| `html-article`   | [implemented] |
| `http-500`       | [implemented] |
| `malformed-json` | [implemented] |
| `missing-fields` | [implemented] |
| `unreachable`    | [implemented] |

Metadata:

- Source: [`tests/claims/test_safety.py`](../tests/claims/test_safety.py)
- Tags: `cli` `security`

## SAFE-PROFILE-URL: Invalid or credentialed origin URLs fail offline without leaking secrets

Status: [implemented]

Non-HTTP schemes and `FMIND_PROFILE_URL` values containing userinfo fail closed with exit code 1, empty stdout, and a single sanitized `fmind:` stderr line.

| case             | Status        |
| ---------------- | ------------- |
| `credentialed`   | [implemented] |
| `invalid-scheme` | [implemented] |

Metadata:

- Source: [`tests/claims/test_safety.py`](../tests/claims/test_safety.py)
- Tags: `cli` `security`

## SAFE-REDIRECT: HTTP redirects follow safe hops and block unsafe or excessive targets

Status: [implemented]

Safe same-origin redirects succeed up to the hop cap, while excess hops, `ftp://`, `file://`, and credentialed redirect targets fail closed with one stderr line and no leaked userinfo.

Steps:

- [x] Follow a safe same-origin redirect chain at the maximum hop limit
- [x] Reject a redirect chain that exceeds the hop cap
- [x] Reject `ftp://`, `file://`, and live-loopback credentialed redirects without leaking userinfo

Records:

- `max_redirect_hops`: `3`
- `rejected_exit_code`: `1`

Metadata:

- Source: [`tests/claims/test_safety.py`](../tests/claims/test_safety.py)
- Tags: `security`

## SAFE-TERMINAL: Terminal control sequences are rejected in prose and escaped in JSON and errors

Status: [implemented]

Control characters fail closed in validated profile fields and fetched Markdown, while unvalidated `--json` fields and echoed CLI error messages escape C0, C1, DEL, and bidi codes.

Steps:

- [x] Escape C0, C1 CSI, DEL, and bidi controls in unvalidated pass-through `--json` fields
- [x] Reject control sequences in validated profile fields and fetched article Markdown
- [x] Escape raw control sequences when untrusted CLI input is echoed in stderr errors

Records:

- `json_escapes_controls`: `true`
- `rendered_text_rejects_controls`: `true`
- `stderr_errors_escape_controls`: `true`

Metadata:

- Source: [`tests/claims/test_safety.py`](../tests/claims/test_safety.py)
- Tags: `cli` `json` `security`

## SAFE-USAGE: Invalid CLI usage fails offline without writing to stdout

Status: [implemented]

Out-of-range `--limit` values, empty `read` slugs, and unknown subcommands exit with code 2, empty stdout, a helpful stderr diagnostic, and zero tracebacks without contacting the origin.

| invocation             | Status        |
| ---------------------- | ------------- |
| `articles --limit 0`   | [implemented] |
| `articles --limit 201` | [implemented] |
| `read <empty>`         | [implemented] |
| `unknown-command`      | [implemented] |

Metadata:

- Source: [`tests/claims/test_safety.py`](../tests/claims/test_safety.py)
- Tags: `cli` `security`
