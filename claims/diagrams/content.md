# Content

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Entities

```mermaid
erDiagram
  accTitle: Content entities
  accDescr: Verified domain entities, proven keys, and relationships grounded in passing claims.
  Article }o..o{ Tag : "tagged with (name)"
  Metadata ||--o{ Social : "socials"
  Profile ||--o{ Article : "articles"
  Profile ||--|| Metadata : "metadata"
  Profile ||--o{ Tag : "tags"
  Article {
    string slug PK
    string title
    string description
    string date
    string[] tags FK
    int reading_minutes
  }
  Metadata {
    string name
    string alternate_name
    string job_title
    string headline_primary
    string headline_secondary
    string work_location
    string email
    string site_url
  }
  Profile {
    string[] biography
  }
  Social {
    string name
    string url
  }
  Tag {
    string name
    string description
    int article_count "nullable"
  }
```

| Entity     | Description                          | Proven by                                                                                                                                                                                                                                                                                                               |
| ---------- | ------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Article`  |                                      | [CONTENT-LIMITS](../content.md#content-limits-list-commands-apply-bounded-defaults-and-explicit-limits), [CONTENT-READ](../content.md#content-read-article-reading-resolves-unique-slugs-and-refuses-misses), [CONTENT-SEARCH](../content.md#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns) |
| `Metadata` |                                      | [CONTENT-SEARCH](../content.md#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns)                                                                                                                                                                                                               |
| `Profile`  | Validated /api/profile root document | [CONTENT-SEARCH](../content.md#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns)                                                                                                                                                                                                               |
| `Social`   |                                      | [CONTENT-SEARCH](../content.md#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns)                                                                                                                                                                                                               |
| `Tag`      |                                      | [CONTENT-SEARCH](../content.md#content-search-article-search-matches-terms-and-tags-and-rejects-unknowns)                                                                                                                                                                                                               |

### Verified Constraints

| Entity     | Fields             | Key  | Kind     | Rule                                              |
| ---------- | ------------------ | ---- | -------- | ------------------------------------------------- |
| `Article`  | `tags`, `title`    |      | `accept` | case-insensitive -q and --tag matching            |
| `Article`  |                    |      | `accept` | --limit 1..200, default 6 (10 when filtering)     |
| `Article`  | `tags`             | `FK` | `reject` | unknown --tag fails closed listing published tags |
| `Article`  | `slug`             | `PK` | `reject` | missing or ambiguous slug fails closed            |
| `Metadata` | `name`, `site_url` |      | `accept` | publishes verified identity metadata              |
| `Profile`  | `biography`        |      | `accept` | renders validated /api/profile biography          |
| `Social`   | `name`, `url`      |      | `accept` | exposes published social links                    |
| `Tag`      | `name`             |      | `accept` | lists published tags with articles --tag hints    |

## Sequences

### CLI live article read

```mermaid
sequenceDiagram
  accTitle: CLI live article read
  accDescr: Single-branch runtime messages captured from real execution in passing claims.
  participant User
  participant fmind
  participant www_fmind_dev as www.fmind.dev
  User->>+fmind: fmind --no-color read new
  fmind->>+www_fmind_dev: GET /api/profile
  www_fmind_dev-->>fmind: 200 application/json
  deactivate www_fmind_dev
  fmind->>+www_fmind_dev: GET /articles/newer.md
  www_fmind_dev-->>fmind: 200 text/markdown
  deactivate www_fmind_dev
  fmind-->>User: exit 0 (rendered Markdown)
  deactivate fmind
```

Metadata:

- Participants: `User`, `fmind`, `www.fmind.dev`
- Messages: 6
- Proven by: [CONTENT-READ](../content.md#content-read-article-reading-resolves-unique-slugs-and-refuses-misses) ([`claim_content_test.go`](../../claim_content_test.go))
