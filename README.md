<p align="center">
  <img src="docs/assets/banner.svg" alt="fmind: Portfolio, tech news, and MCP server in your terminal" width="760">
</p>

# fmind

[![CI](https://github.com/fmind/cli/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/fmind/cli/actions/workflows/ci.yml) [![Go Reference](https://pkg.go.dev/badge/github.com/fmind/cli/v8.svg)](https://pkg.go.dev/github.com/fmind/cli/v8) [![Release](https://img.shields.io/github/v/release/fmind/cli)](https://github.com/fmind/cli/releases/latest) [![Go Version](https://img.shields.io/github/go-mod/go-version/fmind/cli)](go.mod) [![License: MIT](https://img.shields.io/badge/license-MIT-174EA6)](LICENSE)

Read [Médéric Hurier's](https://www.fmind.dev/) portfolio and daily tech news straight from your terminal.

Bridge the read-only `www.fmind.dev/mcp` server over stdio for any MCP-capable coding agent.

Every command runs as a single static Go binary (`CGO_ENABLED=0`) fetching live data with **no local cache**.

```mermaid
mindmap
  root((fmind))
    Reading
      articles
      read
      tags
      news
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

- **Curated news and writing**: Search articles, read Markdown in the terminal, and browse daily curated tech links.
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
go install github.com/fmind/cli/v8/cmd/fmind@latest
```

> **Migration note (v8)**: `fmind projects` drops `--limit` and emits `open_source` and `youtube_series` without total/truncated keys, `fmind news` adds dynamic `--category`/`--medium` filters plus `fmind news read <slug>`, `fmind tags --json` adds `article_count`, `fmind profile` exports the full validated document, `--profile-url` surfaces `$FMIND_PROFILE_URL`, and the Go module path is `github.com/fmind/cli/v8`. Replace legacy `uv tool install 'fmind[mcp]'` with one of the installs above and invoke `fmind mcp` directly.

## Usage

<img src="docs/assets/demo.gif" alt="fmind CLI terminal demo showing profile card, article search, and categorized daily news." width="760">

Running `fmind` with no subcommand shows `whoami`.

### Reading and news

| Command                                                                   | Shows                                             |
| :------------------------------------------------------------------------ | :------------------------------------------------ |
| `fmind articles [query...] [--tag <tag>] [--limit <n>]`                   | Recent or filtered articles, newest first         |
| `fmind read <slug> [--raw]`                                               | One article rendered in terminal, or raw Markdown |
| `fmind tags`                                                              | Article tags with counts and filter hints         |
| `fmind news [query...] [--category <cat>] [--medium <med>] [--limit <n>]` | Daily curated links, newest edition first         |
| `fmind news read <slug> [--raw]`                                          | One news edition rendered in terminal or raw      |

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
fmind news                                         # Today's curated tech links
fmind news agent security                          # Filter recent editions by keyword
fmind articles agent security --tag MLOps --limit 3  # Filter articles by terms and tag
fmind read <slug>                                  # Read an article by exact or partial slug
```

Pipe `--json` into `jq` or `--raw` into `glow`:

```bash
fmind articles --limit 20 --json | jq -r '.articles[] | "\(.date[:10])  \(.title)"'
fmind read "$(fmind articles --limit 1 --json | jq -r '.articles[0].slug')" --raw | glow -
```

Shared flags: `--profile-url <url>` (`FMIND_PROFILE_URL`), `--limit <n>` (`1` to `200`), `--json`, `--color=auto|always|never`, `--no-color`, `--timeout <duration>`, `--version`, and `-h` / `--help`.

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

| Task                | Purpose                                           |
| :------------------ | :------------------------------------------------ |
| `mise run install`  | Download Go modules and install Git hooks         |
| `mise run format`   | Format Go, JSON, Markdown, TOML, and YAML         |
| `mise run claims`   | Regenerate `claims/` living specifications        |
| `mise run test`     | Run offline tests and verify `claims/` drift      |
| `mise run coverage` | Run unit and black-box tests with coverage floors |
| `mise run all`      | Run static checks, tests, coverage, and build     |
| `mise run vuln`     | Online `govulncheck` vulnerability scan           |
| `mise run caps`     | Online Capslock dependency capability audit       |
| `mise run smoke`    | Live API, article, and MCP check                  |

Set `FMIND_PROFILE_URL` to target another origin (for example `http://127.0.0.1:8080/api/profile`).

Browse [claims/README.md](claims/README.md) for living specifications and [AGENTS.md](AGENTS.md) for invariants.

## Security

Report vulnerabilities via the [security policy](https://github.com/fmind/cli/security/policy).

## License

[MIT](LICENSE) © Médéric Hurier (Fmind)
