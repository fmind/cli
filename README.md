<p align="center">
  <img src="docs/assets/banner.svg" alt="fmind: Portfolio, tech news, and MCP server in your terminal" width="760">
</p>

# fmind

[![CI](https://github.com/fmind/cli/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/fmind/cli/actions/workflows/ci.yml) [![Go Reference](https://pkg.go.dev/badge/github.com/fmind/cli/v9.svg)](https://pkg.go.dev/github.com/fmind/cli/v9) [![Release](https://img.shields.io/github/v/release/fmind/cli)](https://github.com/fmind/cli/releases/latest) [![Go Version](https://img.shields.io/github/go-mod/go-version/fmind/cli)](go.mod) [![License: MIT](https://img.shields.io/badge/license-MIT-174EA6)](LICENSE)

Read [Médéric Hurier's](https://www.fmind.dev/) portfolio and daily tech news straight from your terminal.

Bridge the read-only `www.fmind.dev/mcp` server over stdio for any MCP-capable coding agent.

Every command runs as a single static Go binary (`CGO_ENABLED=0`) fetching live data with **no local cache**.

```mermaid
mindmap
  root((fmind))
    Reading
      articles list/read/tags
      read
      news list/read/categories/mediums
    Portfolio
      whoami
      profile
      about
      skills
      experiences
      certifications
      community
      projects
      papers
      sites
      hire
    Agents
      mcp stdio bridge
    Shell
      JSON output
      Completions
```

## Features

- **Curated news and writing**: Search articles, read Markdown in the terminal, inspect published tags, categories, and mediums, and browse daily curated tech links.
- **Live portfolio data**: Query biography, skills, engagements, certifications, papers, projects, tools, and hiring services.
- **Built-in MCP bridge**: Expose `https://www.fmind.dev/mcp` tools, resources, and prompts over stdio via the [official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk).
- **Scriptable CLI**: Emit top-level `--json` objects with stderr error envelopes for `jq`, `--raw` Markdown for `glow`, and completions for `bash`, `zsh`, `fish`, and `pwsh`.

## Install

Install with **Homebrew** (macOS / Linux) or **Scoop** (Windows):

```bash
# macOS / Linux
brew install fmind/tap/fmind

# Windows
scoop bucket add fmind https://github.com/fmind/scoop-bucket
scoop install fmind/fmind
```

On macOS, allow unsigned binaries in _System Settings > Privacy & Security_ or run `xattr -dr com.apple.quarantine "$(brew --prefix)/Caskroom/fmind"`.

Or install via `mise`, Go, or a static archive from [GitHub Releases](https://github.com/fmind/cli/releases/latest):

```bash
mise use -g github:fmind/cli
go install github.com/fmind/cli/v9/cmd/fmind@latest
```

> **Migration note (v9)**: `fmind articles` and `fmind news` now use symmetric noun-verb namespaces (`articles [list|read|tags]` and `news [list|read|categories|mediums]`) with `-q`/`--query` for term filtering, while top-level `fmind read <slug>` stays as an article shortcut. Root adds `-V` for `--version`, syntactically invalid `--profile-url` or `FMIND_PROFILE_URL` values now exit with code `2` (`usage_error`), and the Go module path is `github.com/fmind/cli/v9`.

## Usage

<img src="docs/assets/demo.gif" alt="fmind CLI terminal demo showing profile card, article search, and categorized daily news." width="760">

Running `fmind` with no subcommand shows `whoami`.

### Reading and news

| Command                                                                            | Shows                                             |
| :--------------------------------------------------------------------------------- | :------------------------------------------------ |
| `fmind articles [list] [-q <query>] [--tag <tag>] [--limit <n>]`                   | Recent or filtered articles, newest first         |
| `fmind articles read <slug> [--raw]` / `fmind read <slug> [--raw]`                 | One article rendered in terminal, or raw Markdown |
| `fmind articles tags`                                                              | Article tags with counts and filter hints         |
| `fmind news [list] [-q <query>] [--category <cat>] [--medium <med>] [--limit <n>]` | Daily curated links, newest edition first         |
| `fmind news read <slug> [--raw]`                                                   | One news edition rendered in terminal or raw      |
| `fmind news categories`                                                            | Published news categories with link counts        |
| `fmind news mediums`                                                               | Published news mediums with link counts           |

### Portfolio

| Command                | Shows                                               |
| :--------------------- | :-------------------------------------------------- |
| `fmind whoami`         | Name, headline, location, availability, and links   |
| `fmind profile`        | Full identity card and section summary (`--json`)   |
| `fmind about`          | Biography                                           |
| `fmind skills`         | Core expertise                                      |
| `fmind experiences`    | Engagements in website order                        |
| `fmind certifications` | Certifications, PhD, and specializations            |
| `fmind community`      | Ambassador and advisory roles                       |
| `fmind papers`         | Doctorate and peer-reviewed papers, with code links |
| `fmind projects`       | Open-source projects and video series               |
| `fmind sites`          | Interactive decision tools                          |
| `fmind hire`           | Services available to book                          |

### Examples

```bash
fmind news                                               # Today's curated tech links
fmind news -q "agent security"                           # Filter recent editions by keyword
fmind news categories                                    # List published news categories
fmind articles -q "agent security" --tag MLOps --limit 3 # Filter articles by terms and tag
fmind read <slug>                                        # Read an article by exact or partial slug
```

Pipe `--json` into `jq` or `--raw` into `glow`:

```bash
fmind articles --limit 20 --json | jq -r '.articles[] | "\(.date[:10])  \(.title)"'
fmind read "$(fmind articles --limit 1 --json | jq -r '.articles[0].slug')" --raw | glow -
```

Global flags: `--profile-url <url>` (`FMIND_PROFILE_URL`), `--timeout <duration>`, and `-h` / `--help`. Data commands add `--json`, `--color=auto|always|never`, and `--no-color`. List commands (`articles` and `news`) add `-q` / `--query` and `--limit <n>` (`1` to `200`), and root `fmind` accepts `--version` / `-V`.

Generate shell completions with `fmind completion <bash|zsh|fish|pwsh>`.

### MCP over stdio

Add `fmind` to any MCP host to expose the read-only `www.fmind.dev/mcp` server over stdio:

```json
{
  "mcpServers": {
    "fmind": {
      "command": "fmind",
      "args": ["mcp"]
    }
  }
}
```

## Development

| Task                | Purpose                                                     |
| :------------------ | :---------------------------------------------------------- |
| `mise run install`  | Download Go modules and install Git hooks                   |
| `mise run format`   | Format Go, JSON, Markdown, TOML, and YAML                   |
| `mise run claims`   | Regenerate `claims/` living specifications                  |
| `mise run test`     | Run offline tests and verify `claims/` drift                |
| `mise run coverage` | Run tests, `claims/` check, and coverage floors in one pass |
| `mise run all`      | Run static checks, unified coverage gate, and build         |
| `mise run vuln`     | Online `govulncheck` vulnerability scan                     |
| `mise run caps`     | Online Capslock capability audit against baseline           |
| `mise run smoke`    | Live API, article, and MCP check                            |

Set `FMIND_PROFILE_URL` to target another origin (for example `http://127.0.0.1:8080/api/profile`).

Browse [claims/README.md](claims/README.md) for living specifications and [AGENTS.md](AGENTS.md) for invariants.

## Security

Report vulnerabilities via the [security policy](https://github.com/fmind/cli/security/policy).

## License

[MIT](LICENSE) © Médéric Hurier (Fmind)
