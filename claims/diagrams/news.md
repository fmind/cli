# News

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Entities

```mermaid
erDiagram
  accTitle: News entities
  accDescr: Verified domain entities, proven keys, and relationships grounded in passing claims.
  NewsArchive ||--o{ NewsEdition : "editions"
  NewsEdition ||--o{ NewsItem : "items"
  NewsArchive {
    string url
  }
  NewsEdition {
    string slug PK
    string date
    string title
    string topic
    string description
    string url
    string markdown_url
  }
  NewsItem {
    string title
    string url
    string domain
    string description
    string medium
    string[] categories
  }
```

| Entity        | Description                          | Proven by                                                                                                                                                                                                           |
| ------------- | ------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `NewsArchive` | Validated /api/news archive document | [CONTENT-NEWS](../content.md#content-news-daily-news-filters-editions-lists-taxonomies-and-reads-markdown)                                                                                                          |
| `NewsEdition` |                                      | [CONTENT-LIMITS](../content.md#content-limits-list-commands-apply-bounded-defaults-and-explicit-limits), [CONTENT-NEWS](../content.md#content-news-daily-news-filters-editions-lists-taxonomies-and-reads-markdown) |
| `NewsItem`    |                                      | [CONTENT-NEWS](../content.md#content-news-daily-news-filters-editions-lists-taxonomies-and-reads-markdown)                                                                                                          |

### Verified Constraints

| Entity        | Fields                 | Key  | Kind     | Rule                                          |
| ------------- | ---------------------- | ---- | -------- | --------------------------------------------- |
| `NewsArchive` |                        |      | `accept` | returns newest edition first                  |
| `NewsEdition` |                        |      | `accept` | --limit 1..200, default 1 (10 when filtering) |
| `NewsEdition` | `slug`                 | `PK` | `reject` | missing edition slug fails closed             |
| `NewsItem`    | `categories`, `medium` |      | `accept` | filters editions by category and medium       |
| `NewsItem`    | `categories`, `medium` |      | `reject` | unknown --category or --medium fails closed   |
