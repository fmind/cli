# CLI

Identity card, offline version, live origin fetching, JSON piping, and terminal color control.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     5 |           5 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                                   | Title                                                                        | Source                                      |
| ------------- | ---------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- | ------------------------------------------- |
| [implemented] | [CLI-COLOR](#cli-color-color-suppression-strips-all-ansi-escapes-even-when-color-is-forced)          | Color suppression strips all ANSI escapes even when color is forced          | [`claim_cli_test.go`](../claim_cli_test.go) |
| [implemented] | [CLI-IDENTITY](#cli-identity-bare-invocation-renders-the-identity-card-and-omits-hints-in-json-mode) | Bare invocation renders the identity card and omits hints in JSON mode       | [`claim_cli_test.go`](../claim_cli_test.go) |
| [implemented] | [CLI-JSON](#cli-json-piped-json-output-is-compact-preserves-extra-fields-and-overrides-raw-mode)     | Piped JSON output is compact, preserves extra fields, and overrides raw mode | [`claim_cli_test.go`](../claim_cli_test.go) |
| [implemented] | [CLI-LIVE](#cli-live-commands-fetch-live-origin-data-with-no-local-cache)                            | Commands fetch live origin data with no local cache                          | [`claim_cli_test.go`](../claim_cli_test.go) |
| [implemented] | [CLI-VERSION](#cli-version-version-output-works-offline-without-contacting-the-origin)               | Version output works offline without contacting the origin                   | [`claim_cli_test.go`](../claim_cli_test.go) |

## CLI-COLOR: Color suppression strips all ANSI escapes even when color is forced

Passing --no-color or setting NO_COLOR disables all terminal escape sequences even when FORCE_COLOR=1 is set.

Steps:

- [x] Confirm FORCE_COLOR=1 emits ANSI escapes without suppression
- [x] Confirm --no-color, --color=never, and NO_COLOR=1 strip all escapes while preserving content

Records:

- `force_color_emits_ansi`: `true`
- `suppressed_color_emits_ansi`: `false`

Status: [implemented] | Source: [`claim_cli_test.go`](../claim_cli_test.go) | Tags: `cli`

## CLI-IDENTITY: Bare invocation renders the identity card and omits hints in JSON mode

Running fmind without a subcommand renders the whoami card with the featured role and a fmind --help footer, while bare fmind --json emits compact single-line JSON without the footer.

Steps:

- [x] Run bare fmind --color=never and check identity, featured role, and help hint
- [x] Run bare fmind --json and confirm single-line JSON with no help hint

Records:

- `whoami_featured_experiences`: `1`
- `bare_json_output_lines`: `1`

Status: [implemented] | Source: [`claim_cli_test.go`](../claim_cli_test.go) | Tags: `cli`

## CLI-JSON: Piped JSON output is compact, preserves extra fields, and overrides raw mode

--json works before or after subcommands, preserves unknown upstream fields, overrides read --raw, and never emits ANSI escape sequences even when color is forced.

Steps:

- [x] Emit compact single-line JSON before the subcommand under FORCE_COLOR=1 with pass-through fields
- [x] Emit compact single-line JSON after read --raw under --color=always

Records:

- `piped_json_lines`: `1`
- `ansi_escapes_in_json`: `false`
- `json_overrides_raw_flag`: `true`

Status: [implemented] | Source: [`claim_cli_test.go`](../claim_cli_test.go) | Tags: `cli` `json`

## CLI-LIVE: Commands fetch live origin data with no local cache

Changes to /api/profile, /api/news, and article Markdown at FMIND_PROFILE_URL appear immediately on the next command with no refresh flag.

Steps:

- [x] Mutate /api/profile and verify fmind experiences updates immediately
- [x] Mutate /api/news and verify fmind news updates immediately
- [x] Mutate /articles/newer.md and verify fmind read updates immediately

Records:

- `uses_local_cache`: `false`
- `live_endpoints`: `["/api/profile","/api/news","/articles/<slug>.md"]`

Status: [implemented] | Source: [`claim_cli_test.go`](../claim_cli_test.go) | Tags: `cli`

## CLI-VERSION: Version output works offline without contacting the origin

Passing --version or -V prints the fmind version and exits cleanly without reading FMIND_PROFILE_URL.

Records:

- `version_exit_code`: `0`
- `requires_network`: `false`

Status: [implemented] | Source: [`claim_cli_test.go`](../claim_cli_test.go) | Tags: `cli`
