# Content

Default list limits, article search and reading, daily news filtering, and clean refusals.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|     4 |           4 |    0 |       0 |      0 |

## Overview

| Status        | ID                                                                                            | Title                                                             | Source                                                                         |
| ------------- | --------------------------------------------------------------------------------------------- | ----------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| [implemented] | [CONTENT-LIMITS](#content-limits-list-commands-apply-bounded-defaults-and-explicit-limits)    | List commands apply bounded defaults and explicit limits          | [`claim_content_test.go`](../claim_content_test.go) (`TestClaimContentLimits`) |
| [implemented] | [CONTENT-NEWS](#content-news-daily-news-filters-editions-lists-taxonomies-and-reads-markdown) | Daily news filters editions, lists taxonomies, and reads Markdown | [`claim_content_test.go`](../claim_content_test.go) (`TestClaimContentNews`)   |
| [implemented] | [CONTENT-READ](#content-read-article-reading-resolves-unique-slugs-and-refuses-misses)        | Article reading resolves unique slugs and refuses misses          | [`claim_content_test.go`](../claim_content_test.go) (`TestClaimContentRead`)   |
| [implemented] | [CONTENT-SEARCH](#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns)  | Article search matches terms and tags and rejects unknowns        | [`claim_content_test.go`](../claim_content_test.go) (`TestClaimContentSearch`) |

## Dependencies

```mermaid
flowchart LR
  accTitle: Content Dependencies
  accDescr: Local claim dependencies and direct external prerequisites.
  CONTENT_LIMITS["CONTENT-LIMITS"]
  CONTENT_NEWS["CONTENT-NEWS"]
  CONTENT_READ["CONTENT-READ"]
  CONTENT_SEARCH["CONTENT-SEARCH"]
  subgraph ext_cli["CLI"]
    CLI_JSON(["CLI-JSON"])
    CLI_LIVE(["CLI-LIVE"])
  end
  subgraph ext_safety["Safety"]
    SAFE_ORIGIN(["SAFE-ORIGIN"])
    SAFE_TERMINAL(["SAFE-TERMINAL"])
  end
  CONTENT_READ --> CONTENT_SEARCH
  CONTENT_LIMITS -.-> CLI_JSON
  CONTENT_LIMITS -.-> CLI_LIVE
  CONTENT_NEWS -.-> CLI_LIVE
  CONTENT_NEWS -.-> SAFE_ORIGIN
  CONTENT_READ -.-> SAFE_TERMINAL
  CONTENT_SEARCH -.-> CLI_LIVE
```

## CONTENT-LIMITS: List commands apply bounded defaults and explicit limits

The articles and news commands return bounded default slices and accept explicit --limit values between the minimum and maximum bounds.

Steps:

- [x] entity: Article
  - [x] accept: --limit 1..200, default 6 (10 when filtering)
- [x] entity: NewsEdition
  - [x] accept: --limit 1..200, default 1 (10 when filtering)

Records:

- `articles_default_limit`: `6`
- `articles_filtered_default_limit`: `10`
- `news_default_editions`: `1`
- `news_search_default_editions`: `10`
- `limit_flag_min`: `1`
- `limit_flag_max`: `200`

Metadata:

- Status: [implemented]
- Source: [`claim_content_test.go`](../claim_content_test.go) (`TestClaimContentLimits`)
- Requires: [CLI-JSON](cli.md#cli-json-piped-json-output-is-compact-and-preserves-extra-fields), [CLI-LIVE](cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache)
- Tags: `cli` `content` `json`
- Diagrams: [Content](diagrams/content.md), [News](diagrams/news.md)

## CONTENT-NEWS: Daily news filters editions, lists taxonomies, and reads Markdown

fmind news returns only the newest edition when unfiltered, lists published categories and mediums, filters by -q/--query, --category, and --medium (rejecting unknown taxonomy values), reads edition Markdown via news read, and exits cleanly when nothing matches.

Steps:

- [x] entity: NewsArchive
  - [x] accept: returns newest edition first
- [x] List published news categories and mediums with filter hints
- [x] Search older editions with -q terms and keep only matching links
- [x] entity: NewsItem
  - [x] accept: filters editions by category and medium
  - [x] reject: unknown --category or --medium fails closed
- [x] entity: NewsEdition
  - [x] reject: missing edition slug fails closed
- [x] Read one edition's Markdown in rendered, raw, and JSON modes
- [x] Exit cleanly with an empty-match notice when no news edition matches

Records:

- `news_default_editions`: `1`
- `empty_search_exit_code`: `0`

Metadata:

- Status: [implemented]
- Source: [`claim_content_test.go`](../claim_content_test.go) (`TestClaimContentNews`)
- Requires: [CLI-LIVE](cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache), [SAFE-ORIGIN](safety.md#safe-origin-upstream-origin-failures-report-clean-errors-without-tracebacks)
- Tags: `cli` `content`
- Diagrams: [News](diagrams/news.md)

## CONTENT-READ: Article reading resolves unique slugs and refuses misses

fmind read renders terminal prose or emits raw Markdown via --raw, suggests a shell-safe fmind articles command on misses, and truncates long ambiguous slug lists.

Steps:

- [x] Read a unique partial slug via read and articles read in rendered and --raw Markdown modes
- [x] entity: Article
  - [x] reject: missing or ambiguous slug fails closed

Records:

- `ambiguous_slug_max_listed`: `10`
- `missing_slug_exit_code`: `1`

Metadata:

- Status: [implemented]
- Source: [`claim_content_test.go`](../claim_content_test.go) (`TestClaimContentRead`)
- Requires: [CONTENT-SEARCH](#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns), [SAFE-TERMINAL](safety.md#safe-terminal-terminal-control-sequences-are-rejected-in-prose-and-escaped-in-json-and-errors)
- Tags: `cli` `content`
- Diagrams: [Content](diagrams/content.md)

## CONTENT-SEARCH: Article search matches terms and tags and rejects unknowns

fmind articles tags prints articles --tag hints, fmind articles filters by -q/--query terms and case-insensitive --tag, and an unknown --tag fails closed listing published tags.

Steps:

- [x] entity: Profile
  - [x] accept: renders validated /api/profile biography
- [x] entity: Metadata
  - [x] accept: publishes verified identity metadata
- [x] entity: Social
  - [x] accept: exposes published social links
- [x] entity: Tag
  - [x] accept: lists published tags with articles --tag hints
- [x] entity: Article
  - [x] accept: case-insensitive -q and --tag matching
  - [x] reject: unknown --tag fails closed listing published tags

Records:

- `unknown_tag_exit_code`: `1`

Metadata:

- Status: [implemented]
- Source: [`claim_content_test.go`](../claim_content_test.go) (`TestClaimContentSearch`)
- Requires: [CLI-LIVE](cli.md#cli-live-commands-fetch-live-origin-data-with-no-local-cache)
- Tags: `cli` `content`
- Diagrams: [Content](diagrams/content.md)
