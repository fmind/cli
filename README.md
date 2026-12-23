# fmind

[![CI](https://github.com/fmind/cli/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/fmind/cli/actions/workflows/ci.yml) [![Go Reference](https://pkg.go.dev/badge/github.com/fmind/cli/v5.svg)](https://pkg.go.dev/github.com/fmind/cli/v5) [![Release](https://img.shields.io/github/v/release/fmind/cli)](https://github.com/fmind/cli/releases/latest) [![Go Version](https://img.shields.io/github/go-mod/go-version/fmind/cli)](go.mod) [![License: MIT](https://img.shields.io/badge/license-MIT-174EA6)](LICENSE)

Read [Médéric Hurier's](https://www.fmind.dev/) portfolio and daily tech news from the terminal, or bridge its `/mcp` server over stdio.

<img src="https://raw.githubusercontent.com/fmind/cli/main/docs/assets/preview.png" alt="Terminal output of running fmind, showing Médéric Hurier's profile card with role, headline, location, availability status, and links." width="760">

## Installation

Install with [Homebrew](https://brew.sh/) (macOS / Linux) or [Scoop](https://scoop.sh/) (Windows):

```bash
# macOS / Linux
brew install fmind/tap/fmind

# Windows
scoop bucket add fmind https://github.com/fmind/scoop-bucket
scoop install fmind/fmind
```

Or use `mise`, `go install`, or a static Linux, macOS, or Windows binary (`amd64` or `arm64`) with `checksums.txt` from [GitHub Releases](https://github.com/fmind/cli/releases/latest):

```bash
mise use -g github:fmind/cli
go install github.com/fmind/cli/v5/cmd/fmind@latest
```

Requires Go 1.27+ to build from source, and HTTPS access to `www.fmind.dev`.

Every command fetches live data with no local cache.

> **Migration note (v5.0.0)**: `fmind` was rewritten from Python to a single static Go 1.27 binary (`CGO_ENABLED=0`) with the stdio MCP bridge built in. Replace `uv tool install 'fmind[mcp]'` with Homebrew (`brew install fmind/tap/fmind`), Scoop (`scoop install fmind/fmind`), `mise use -g github:fmind/cli`, `go install github.com/fmind/cli/v5/cmd/fmind@latest`, or a release archive, and invoke `fmind mcp` directly.

## Commands

Running `fmind` with no subcommand shows `whoami`.

**Reading and news**

| Command                                               | Shows                                                 |
| ----------------------------------------------------- | ----------------------------------------------------- |
| `fmind articles [--limit <n>]`                        | Recent articles                                       |
| `fmind search [query...] [--tag <tag>] [--limit <n>]` | Articles matching all terms, newest first             |
| `fmind read <slug> [--raw]`                           | One article rendered in the terminal, or raw Markdown |
| `fmind tags`                                          | Article tags with counts and search hints             |
| `fmind news [query...] [--limit <n>]`                 | Daily curated links, newest edition first             |

**Portfolio**

| Command                        | Shows                                                         |
| ------------------------------ | ------------------------------------------------------------- |
| `fmind whoami`                 | Name, headline, location, experience, availability, and links |
| `fmind about`                  | Biography                                                     |
| `fmind skills`                 | Core expertise                                                |
| `fmind experiences`            | Engagements in website order                                  |
| `fmind certifications`         | Certifications, PhD, and specializations                      |
| `fmind community`              | Ambassador and advisory roles                                 |
| `fmind papers`                 | Doctorate and peer-reviewed papers, with code links           |
| `fmind projects [--limit <n>]` | Open-source projects and video series, with code links        |
| `fmind sites`                  | Interactive tools published alongside the writing             |
| `fmind hire`                   | Services available to book                                    |

**MCP and shell completions**

| Command                                    | Shows                                                        |
| ------------------------------------------ | ------------------------------------------------------------ |
| `fmind mcp`                                | Built-in stdio MCP bridge to `www.fmind.dev/mcp`             |
| `fmind completion <bash\|zsh\|fish\|pwsh>` | Shell completion script for `bash`, `zsh`, `fish`, or `pwsh` |

**Shared options**

- `--limit <n>` accepts `1` to `200` (defaults: `6` for `articles` and `projects`, `10` for `search`, `1` edition for `news` or `10` with terms).
- `--json` works before or after any command except `mcp`, and overrides `read --raw`.
- `--color` / `--no-color` (respecting `NO_COLOR`) work before or after any command; `--version` goes before the command, and `-h` / `--help` works everywhere.

## Examples

```bash
fmind news                                         # today's curated tech links
fmind news agent security                          # filter recent editions by keyword or date
fmind search agent security --tag MLOps --limit 3  # filter articles by terms and tag
fmind read <slug>                                  # read an article by exact or unique partial slug
```

Pass `--json` for raw JSON on stdout, or `--raw` on `fmind read` for plain Markdown:

```bash
fmind articles --limit 20 --json | jq -r '.[] | "\(.date[:10])  \(.title)"'
fmind news --limit 7 --json | jq -r '.[].items[] | "\(.domain)  \(.title)"'
fmind read "$(fmind articles --limit 1 --json | jq -r '.[0].slug')" --raw | glow -
```

## MCP over stdio

Add `fmind` to any MCP host to expose the read-only tools, resources, and prompts from `https://www.fmind.dev/mcp` over stdio:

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

The built-in bridge uses the [official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk) with no local cache.

## Development

```bash
mise install && mise run install  # toolchain, Go modules, and git hooks
mise run test                     # offline test suite and claims verification
mise run claims                   # regenerate claims/ living specifications
mise run all                      # static checks, tests, claims check, and build
mise run format                   # format Go, JSON, Markdown, TOML, YAML
mise run vuln                     # online govulncheck vulnerability scan
mise run smoke                    # live API, article, and MCP check
```

Set `FMIND_PROFILE_URL` to target another origin for all endpoints (for example, `FMIND_PROFILE_URL=http://127.0.0.1:8080/api/profile fmind whoami`).

Browse [claims/README.md](claims/README.md) for committed living specifications and [AGENTS.md](AGENTS.md) for repo invariants.

## Security

Report vulnerabilities via the [security policy](https://github.com/fmind/cli/security/policy).

## License

[MIT](LICENSE) © Médéric Hurier (Fmind)
