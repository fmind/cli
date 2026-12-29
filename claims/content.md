# Content

Default list limits, article search and reading, daily news filtering, and clean refusals.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     4 |           4 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                                                                 | Title                                                                                                   | Source                                              |
| ------------- | ---------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------- | --------------------------------------------------- |
| [implemented] | [CONTENT-LIMITS](#content-limits-list-commands-apply-bounded-defaults-and-accept-explicit-limits)                                  | List commands apply bounded defaults and accept explicit limits                                         | [`claim_content_test.go`](../claim_content_test.go) |
| [implemented] | [CONTENT-NEWS](#content-news-daily-news-shows-the-latest-edition-lists-taxonomies-filters-dynamically-and-opens-markdown-editions) | Daily news shows the latest edition, lists taxonomies, filters dynamically, and opens Markdown editions | [`claim_content_test.go`](../claim_content_test.go) |
| [implemented] | [CONTENT-READ](#content-read-article-reading-resolves-unique-partial-slugs-and-fails-cleanly-on-misses)                            | Article reading resolves unique partial slugs and fails cleanly on misses                               | [`claim_content_test.go`](../claim_content_test.go) |
| [implemented] | [CONTENT-SEARCH](#content-search-article-search-matches-terms-and-tags-case-insensitively-and-rejects-unknown-tags)                | Article search matches terms and tags case-insensitively and rejects unknown tags                       | [`claim_content_test.go`](../claim_content_test.go) |

## CONTENT-LIMITS: List commands apply bounded defaults and accept explicit limits

The articles and news commands return bounded default slices and accept explicit --limit values between the minimum and maximum bounds.

Steps:

- [x] Verify default JSON object counts and metadata for articles and news
- [x] Verify explicit --limit minimum and maximum boundary values succeed

Records:

- `articles_default_limit`: `6`
- `articles_filtered_default_limit`: `10`
- `news_default_editions`: `1`
- `news_search_default_editions`: `10`
- `limit_flag_min`: `1`
- `limit_flag_max`: `200`

Status: [implemented] | Source: [`claim_content_test.go`](../claim_content_test.go) | Tags: `cli` `content` `json`

## CONTENT-NEWS: Daily news shows the latest edition, lists taxonomies, filters dynamically, and opens Markdown editions

fmind news returns only the newest edition when unfiltered, lists published categories and mediums, filters by -q/--query, --category, and --medium (rejecting unknown taxonomy values), reads edition Markdown via news read, and exits cleanly when nothing matches.

Steps:

- [x] Show only the latest edition when called without filters
- [x] List published news categories and mediums with filter hints
- [x] Search older editions with -q terms and keep only matching links
- [x] Filter editions by category and medium and refuse unknown taxonomy values
- [x] Read one edition's Markdown in rendered, raw, and JSON modes
- [x] Exit cleanly with an empty-match notice when no news edition matches

Records:

- `news_default_editions`: `1`
- `empty_search_exit_code`: `0`

Status: [implemented] | Source: [`claim_content_test.go`](../claim_content_test.go) | Tags: `cli` `content`

## CONTENT-READ: Article reading resolves unique partial slugs and fails cleanly on misses

fmind read renders terminal prose or emits raw Markdown via --raw, suggests a shell-safe fmind articles command on misses, and truncates long ambiguous slug lists.

Steps:

- [x] Read a unique partial slug via read and articles read in rendered and --raw Markdown modes
- [x] Refuse a missing dash-prefixed slug with a flag-safe fmind articles -q hint
- [x] Refuse an ambiguous partial slug and truncate the candidate list

Records:

- `ambiguous_slug_max_listed`: `10`
- `missing_slug_exit_code`: `1`

Status: [implemented] | Source: [`claim_content_test.go`](../claim_content_test.go) | Tags: `cli` `content`

## CONTENT-SEARCH: Article search matches terms and tags case-insensitively and rejects unknown tags

fmind articles tags prints articles --tag hints, fmind articles filters by -q/--query terms and case-insensitive --tag, and an unknown --tag fails closed listing published tags.

Steps:

- [x] List published tags and filter articles by -q terms plus case-insensitive --tag
- [x] Reject an unknown --tag with a one-line stderr error listing valid tags

Records:

- `unknown_tag_exit_code`: `1`

Status: [implemented] | Source: [`claim_content_test.go`](../claim_content_test.go) | Tags: `cli` `content`
