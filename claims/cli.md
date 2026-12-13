# CLI

Identity card, offline version, live origin fetching, JSON piping, and terminal color control.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     5 |           5 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                          | Source                                                    |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------- |
| [implemented] | [CLI-COLOR: Color suppression strips all ANSI escapes even when color is forced](#cli-color-color-suppression-strips-all-ansi-escapes-even-when-color-is-forced)               | [`tests/claims/test_cli.py`](../tests/claims/test_cli.py) |
| [implemented] | [CLI-IDENTITY: Bare invocation renders the identity card and omits hints in JSON mode](#cli-identity-bare-invocation-renders-the-identity-card-and-omits-hints-in-json-mode)   | [`tests/claims/test_cli.py`](../tests/claims/test_cli.py) |
| [implemented] | [CLI-JSON: Piped JSON output is compact, preserves extra fields, and overrides raw mode](#cli-json-piped-json-output-is-compact-preserves-extra-fields-and-overrides-raw-mode) | [`tests/claims/test_cli.py`](../tests/claims/test_cli.py) |
| [implemented] | [CLI-LIVE: Commands fetch live origin data with no local cache](#cli-live-commands-fetch-live-origin-data-with-no-local-cache)                                                 | [`tests/claims/test_cli.py`](../tests/claims/test_cli.py) |
| [implemented] | [CLI-VERSION: Version output works offline without contacting the origin](#cli-version-version-output-works-offline-without-contacting-the-origin)                             | [`tests/claims/test_cli.py`](../tests/claims/test_cli.py) |

## CLI-COLOR: Color suppression strips all ANSI escapes even when color is forced

Status: [implemented]

Passing `--no-color` or setting `NO_COLOR` disables all terminal escape sequences even when `FORCE_COLOR=1` is set.

Steps:

- [x] Confirm `FORCE_COLOR=1` emits ANSI escapes without suppression
- [x] Confirm `--no-color` and `NO_COLOR=1` strip all escapes while preserving content

Records:

- `force_color_emits_ansi`: `true`
- `suppressed_color_emits_ansi`: `false`

Metadata:

- Source: [`tests/claims/test_cli.py`](../tests/claims/test_cli.py)
- Tags: `cli`

## CLI-IDENTITY: Bare invocation renders the identity card and omits hints in JSON mode

Status: [implemented]

Running `fmind` without a subcommand renders the `whoami` card with the featured role and a `fmind --help` footer, while bare `fmind --json` emits compact single-line JSON without the footer.

Steps:

- [x] Run bare `fmind --no-color` and check identity, featured role, and help hint
- [x] Run bare `fmind --json` and confirm single-line JSON with no help hint

Records:

- `whoami_featured_experiences`: `1`
- `bare_json_output_lines`: `1`

Metadata:

- Source: [`tests/claims/test_cli.py`](../tests/claims/test_cli.py)
- Tags: `cli`

## CLI-JSON: Piped JSON output is compact, preserves extra fields, and overrides raw mode

Status: [implemented]

`--json` works before or after subcommands, preserves unknown upstream fields, overrides `read --raw`, and never emits ANSI escape sequences even when color is forced.

Steps:

- [x] Emit compact single-line JSON before the subcommand under `FORCE_COLOR=1` with pass-through fields
- [x] Emit compact single-line JSON after `read --raw` under `--color`

Records:

- `piped_json_lines`: `1`
- `ansi_escapes_in_json`: `false`
- `json_overrides_raw_flag`: `true`

Metadata:

- Source: [`tests/claims/test_cli.py`](../tests/claims/test_cli.py)
- Tags: `cli` `json`

## CLI-LIVE: Commands fetch live origin data with no local cache

Status: [implemented]

Changes to `/api/profile`, `/api/news`, and article Markdown at `FMIND_PROFILE_URL` appear immediately on the next command with no refresh flag.

Steps:

- [x] Mutate `/api/profile` and verify `fmind experiences` updates immediately
- [x] Mutate `/api/news` and verify `fmind news` updates immediately
- [x] Mutate `/articles/newer.md` and verify `fmind read` updates immediately

Records:

- `uses_local_cache`: `false`
- `live_endpoints`: `["/api/profile", "/api/news", "/articles/<slug>.md"]`

Metadata:

- Source: [`tests/claims/test_cli.py`](../tests/claims/test_cli.py)
- Tags: `cli`

## CLI-VERSION: Version output works offline without contacting the origin

Status: [implemented]

Passing `--version` prints the installed `fmind` package version and exits cleanly without reading `FMIND_PROFILE_URL`.

Records:

- `version_exit_code`: `0`
- `requires_network`: `false`

Metadata:

- Source: [`tests/claims/test_cli.py`](../tests/claims/test_cli.py)
- Tags: `cli`
