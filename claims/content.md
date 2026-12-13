# Content

Default list limits, article search and reading, daily news filtering, and clean refusals.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     4 |           4 |    0 |       0 |      0 |

## Overview

| Status        | Claim                                                                                                                                                                                                  | Source                                                            |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------- |
| [implemented] | [CONTENT-LIMITS: List commands apply bounded defaults and accept explicit limits](#content-limits-list-commands-apply-bounded-defaults-and-accept-explicit-limits)                                     | [`tests/claims/test_content.py`](../tests/claims/test_content.py) |
| [implemented] | [CONTENT-NEWS: Daily news shows the latest edition by default and filters older editions by query](#content-news-daily-news-shows-the-latest-edition-by-default-and-filters-older-editions-by-query)   | [`tests/claims/test_content.py`](../tests/claims/test_content.py) |
| [implemented] | [CONTENT-READ: Article reading resolves unique partial slugs and fails cleanly on misses](#content-read-article-reading-resolves-unique-partial-slugs-and-fails-cleanly-on-misses)                     | [`tests/claims/test_content.py`](../tests/claims/test_content.py) |
| [implemented] | [CONTENT-SEARCH: Article search matches terms and tags case-insensitively and rejects unknown tags](#content-search-article-search-matches-terms-and-tags-case-insensitively-and-rejects-unknown-tags) | [`tests/claims/test_content.py`](../tests/claims/test_content.py) |

## CONTENT-LIMITS: List commands apply bounded defaults and accept explicit limits

Status: [implemented]

The `articles`, `search`, `projects`, and `news` commands return bounded default slices and accept explicit `--limit` values between the minimum and maximum bounds.

Steps:

- [x] Verify default JSON counts for `articles`, `search`, `projects`, and `news`
- [x] Verify explicit `--limit` minimum and maximum boundary values succeed

Records:

- `articles_default_limit`: `6`
- `search_default_limit`: `10`
- `projects_default_limit_per_list`: `6`
- `news_default_editions`: `1`
- `news_search_default_editions`: `10`
- `limit_flag_min`: `1`
- `limit_flag_max`: `200`

Metadata:

- Source: [`tests/claims/test_content.py`](../tests/claims/test_content.py)
- Tags: `cli` `content` `json`

## CONTENT-NEWS: Daily news shows the latest edition by default and filters older editions by query

Status: [implemented]

`fmind news` returns only the newest edition when unfiltered, searches older editions keeping only links matching all terms, and exits cleanly when nothing matches.

Steps:

- [x] Show only the latest edition when called without query terms
- [x] Search older editions with multiple terms and keep only matching links
- [x] Exit cleanly with an empty-match notice when no news edition matches

Records:

- `news_default_editions`: `1`
- `empty_search_exit_code`: `0`

Metadata:

- Source: [`tests/claims/test_content.py`](../tests/claims/test_content.py)
- Tags: `cli` `content`

## CONTENT-READ: Article reading resolves unique partial slugs and fails cleanly on misses

Status: [implemented]

`fmind read` renders terminal prose or emits raw Markdown via `--raw`, suggests a shell-safe `fmind search` command on misses, and truncates long ambiguous slug lists.

Steps:

- [x] Read a unique partial slug in both rendered terminal and `--raw` Markdown modes
- [x] Refuse a missing dash-prefixed slug with a shell-safe `fmind search --` hint
- [x] Refuse an ambiguous partial slug and truncate the candidate list

Records:

- `ambiguous_slug_max_listed`: `10`
- `missing_slug_exit_code`: `1`

Metadata:

- Source: [`tests/claims/test_content.py`](../tests/claims/test_content.py)
- Tags: `cli` `content`

## CONTENT-SEARCH: Article search matches terms and tags case-insensitively and rejects unknown tags

Status: [implemented]

`fmind tags` prints `search --tag` hints, `fmind search` requires all query terms and matches `--tag` case-insensitively, and an unknown `--tag` fails closed listing published tags.

Steps:

- [x] List published tags and filter articles by multiple terms plus case-insensitive `--tag`
- [x] Reject an unknown `--tag` with a one-line stderr error listing valid tags

Records:

- `unknown_tag_exit_code`: `1`

Metadata:

- Source: [`tests/claims/test_content.py`](../tests/claims/test_content.py)
- Tags: `cli` `content`
