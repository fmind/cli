# CLI

Identity card, offline version, live origin fetching, JSON piping, and terminal color control.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     5 |           5 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                                   | Title                                                                  | Source                                                               |
| ------------- | ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------- | -------------------------------------------------------------------- |
| [implemented] | [CLI-COLOR](#cli-color-color-suppression-strips-all-ansi-escapes-even-when-color-is-forced)          | Color suppression strips all ANSI escapes even when color is forced    | [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLIColor`)    |
| [implemented] | [CLI-IDENTITY](#cli-identity-bare-invocation-renders-the-identity-card-and-omits-hints-in-json-mode) | Bare invocation renders the identity card and omits hints in JSON mode | [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLIIdentity`) |
| [implemented] | [CLI-JSON](#cli-json-piped-json-output-is-compact-and-preserves-extra-fields)                        | Piped JSON output is compact and preserves extra fields                | [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLIJSON`)     |
| [implemented] | [CLI-LIVE](#cli-live-commands-fetch-live-origin-data-with-no-local-cache)                            | Commands fetch live origin data with no local cache                    | [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLILive`)     |
| [implemented] | [CLI-VERSION](#cli-version-version-output-works-offline-without-contacting-the-origin)               | Version output works offline without contacting the origin             | [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLIVersion`)  |

## Dependencies

```mermaid
flowchart LR
  accTitle: CLI Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  CLI_COLOR["CLI-COLOR"]
  CLI_IDENTITY["CLI-IDENTITY"]
  CLI_JSON["CLI-JSON"]
  CLI_LIVE["CLI-LIVE"]
  subgraph ext_safety["Safety"]
    SAFE_ORIGIN(["SAFE-ORIGIN"])
  end
  CLI_JSON --> CLI_COLOR
  CLI_JSON --> CLI_IDENTITY
  CLI_LIVE -.-> SAFE_ORIGIN
```

## CLI-COLOR: Color suppression strips all ANSI escapes even when color is forced

Passing --no-color or setting NO_COLOR disables all terminal escape sequences even when FORCE_COLOR=1 is set.

Steps:

- [x] Confirm FORCE_COLOR=1 emits ANSI escapes without suppression
- [x] Confirm --no-color, --color=never, and NO_COLOR=1 strip all escapes while preserving content

Metadata:

- Status: [implemented]
- Source: [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLIColor`)
- Tags: `cli`

## CLI-IDENTITY: Bare invocation renders the identity card and omits hints in JSON mode

Running fmind without a subcommand renders the whoami card with the featured role and a fmind --help footer, while bare fmind --json emits compact single-line JSON without the footer.

Steps:

- [x] Run bare fmind --color=never and check identity, featured role, and help hint
- [x] Run bare fmind --json and confirm single-line JSON with no help hint

Records:

- `whoami_featured_experiences`: `1`
- `bare_json_output_lines`: `1`

Metadata:

- Status: [implemented]
- Source: [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLIIdentity`)
- Tags: `cli`

## CLI-JSON: Piped JSON output is compact and preserves extra fields

--json works before or after subcommands, preserves unknown upstream fields, overrides read --raw, and never emits ANSI escape sequences even when color is forced.

Steps:

- [x] Emit compact single-line JSON before the subcommand under FORCE_COLOR=1 with pass-through fields
- [x] Emit compact single-line JSON after read --raw under --color=always

Records:

- `piped_json_lines`: `1`

Metadata:

- Status: [implemented]
- Source: [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLIJSON`)
- Requires: [CLI-COLOR](#cli-color-color-suppression-strips-all-ansi-escapes-even-when-color-is-forced), [CLI-IDENTITY](#cli-identity-bare-invocation-renders-the-identity-card-and-omits-hints-in-json-mode)
- Tags: `cli` `json`

## CLI-LIVE: Commands fetch live origin data with no local cache

Changes to /api/profile, /api/news, and article Markdown at FMIND_PROFILE_URL appear immediately on the next command with no refresh flag.

Steps:

- [x] boundary: Origin API & MCP
  - [x] accept: fetches live profile, news, and Markdown with zero local cache

Records:

- `live_endpoints`: `["/api/profile","/api/news","/articles/<slug>.md"]`

Metadata:

- Status: [implemented]
- Source: [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLILive`)
- Requires: [SAFE-ORIGIN](safety.md#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks)
- Tags: `cli`
- Diagrams: [System](diagrams/system.md)

## CLI-VERSION: Version output works offline without contacting the origin

Passing --version or -V prints the fmind version and exits cleanly without reading FMIND_PROFILE_URL.

Steps:

- [x] boundary: CLI
  - [x] accept: prints version offline without touching origin

Records:

- `version_exit_code`: `0`

Metadata:

- Status: [implemented]
- Source: [`claim_cli_test.go`](../claim_cli_test.go) (`TestClaimCLIVersion`)
- Tags: `cli`
- Diagrams: [System](diagrams/system.md)
