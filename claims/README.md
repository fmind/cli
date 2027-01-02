# Claims

`fmind` is a stateless Go CLI and MCP stdio bridge serving live portfolio, article, and daily news content from `www.fmind.dev` with zero local cache.

See [CONTEXT.md](CONTEXT.md) for background context and agreed assumptions.

| Total | Implemented | Todo | Skipped | Broken |
| ----: | ----------: | ---: | ------: | -----: |
|    20 |          20 |    0 |       0 |      0 |

## Modules

| Module                          | Summary                                                                                                | Total | Implemented | Todo | Skipped | Broken |
| ------------------------------- | ------------------------------------------------------------------------------------------------------ | ----: | ----------: | ---: | ------: | -----: |
| [Architecture](architecture.md) | Acyclic internal package layers, confined third-party dependencies, and verified system boundaries.    |     1 |           1 |    0 |       0 |      0 |
| [CLI](cli.md)                   | Identity card, offline version, live origin fetching, JSON piping, and terminal color control.         |     5 |           5 |    0 |       0 |      0 |
| [Content](content.md)           | Default list limits, article search and reading, daily news filtering, and clean refusals.             |     4 |           4 |    0 |       0 |      0 |
| [MCP Bridge](mcp.md)            | Stateless stdio forwarding to Streamable HTTP MCP upstreams and strict CLI boundaries.                 |     4 |           4 |    0 |       0 |      0 |
| [Safety](safety.md)             | Untrusted-origin validation, bounded exchanges, redirect boundaries, terminal guards, and clean exits. |     6 |           6 |    0 |       0 |      0 |

## Diagrams

Visual diagrams compiled from verified claims and requirement links.

| Group                                    | Kinds                   | Summary                                             | Claims |
| ---------------------------------------- | ----------------------- | --------------------------------------------------- | -----: |
| [Content](diagrams/content.md)           | `entities`, `sequences` | 5 entities, 8 constraints, 1 sequence (6 messages)  |      3 |
| [MCP](diagrams/mcp.md)                   | `sequences`             | 1 sequence (12 messages)                            |      1 |
| [News](diagrams/news.md)                 | `entities`              | 3 entities, 5 constraints                           |      2 |
| [Packages](diagrams/packages.md)         | `packages`              | 8 packages, 15 imports, 9 external deps, 6 policies |      1 |
| [Requirements](diagrams/requirements.md) | `requirements`          | 20 claims, 5 modules, 17 dependencies               |     20 |
| [System](diagrams/system.md)             | `boundaries`            | 3 boundaries                                        |      6 |

## Tags

| Tag            | Total | Implemented | Todo | Skipped | Broken |
| -------------- | ----: | ----------: | ---: | ------: | -----: |
| `architecture` |     1 |           1 |    0 |       0 |      0 |
| `cli`          |    16 |          16 |    0 |       0 |      0 |
| `content`      |     4 |           4 |    0 |       0 |      0 |
| `json`         |     3 |           3 |    0 |       0 |      0 |
| `mcp`          |     4 |           4 |    0 |       0 |      0 |
| `security`     |     8 |           8 |    0 |       0 |      0 |
