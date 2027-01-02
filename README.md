<p align="center">
  <img src="docs/assets/banner.svg" alt="fmind: Portfolio, tech news, and MCP server in your terminal" width="760">
</p>

# fmind

[![CI](https://github.com/fmind/cli/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/fmind/cli/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/fmind/cli)](https://github.com/fmind/cli/releases/latest) [![Go Version](https://img.shields.io/github/go-mod/go-version/fmind/cli)](go.mod) [![License: MIT](https://img.shields.io/badge/license-MIT-174EA6)](LICENSE)

Read [Médéric Hurier's](https://www.fmind.dev/) portfolio and daily tech news from your terminal.

Bridge the read-only www.fmind.dev MCP server over stdio for coding agents.

```mermaid
mindmap
  root((fmind))
    Reading
      Articles
      Daily news
      Search and filters
    Profile
      Identity
      Skills
      Experience
      Credentials
    Work
      Projects
      Papers
      Tools
      Hiring
    Agents and Shell
      mcp("`MCP (stdio)`")
      JSON output
      Raw Markdown
      Completions
```

## Features

- **Terminal reading**: Search and filter articles or daily links, then read rendered Markdown inline.
- **MCP stdio bridge**: Expose upstream tools, resources, and prompts via the [official MCP Go SDK](https://github.com/modelcontextprotocol/go-sdk).
- **Scriptable output**: Emit structured JSON, raw Markdown, and shell completions for terminal pipelines.
- **Live and stateless**: Fetch every document live from www.fmind.dev as a single static binary with no local cache.

## Install

Install with [Homebrew](https://github.com/fmind/homebrew-tap) or [Scoop](https://github.com/fmind/scoop-bucket):

```bash
# macOS / Linux
brew install fmind/tap/fmind

# Windows
scoop bucket add fmind https://github.com/fmind/scoop-bucket
scoop install fmind/fmind
```

Or install with `mise`, Go, Linux packages (`.deb`, `.rpm`, `.apk`, `.pkg.tar.zst`), or a static archive from [GitHub Releases](https://github.com/fmind/cli/releases/latest):

```bash
mise use -g github:fmind/cli
go install github.com/fmind/cli/v9/cmd/fmind@latest
fmind --version
```

## Usage

<img src="docs/assets/demo.gif" alt="fmind CLI terminal demo showing profile card, article search, and categorized daily news." width="760">

Run `fmind` with no subcommand for the `whoami` card and get the main information about [www.fmind.dev](https://www.fmind.dev).

Or run `fmind --help` and `fmind <command> --help` for every portfolio, reading, and news command, flag, and default.

```bash
fmind                                                    # Identity card (whoami)
fmind news                                               # Today's curated tech links
fmind news -q "mcp" --category agents                    # Filter recent editions by terms and category
fmind articles -q "agent security" --tag MLOps --limit 3 # Filter articles by terms and tag
fmind read <slug>                                        # Read an article by exact or partial slug
```

Pipe `--json` into `jq`, pass `--raw` to an external pager or Markdown viewer, or generate shell completions:

```bash
fmind articles --limit 20 --json | jq -r '.articles[] | "\(.date[:10])  \(.title)"'
fmind read "$(fmind articles --limit 1 --json | jq -r '.articles[0].slug')" --raw
fmind completion bash
```

### MCP over stdio

Register `fmind mcp` in any MCP host configuration:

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

For shell-based coding agents, install the [bundled agent skill](skills/fmind-cli/SKILL.md) with the GitHub CLI:

```bash
gh skill install fmind/cli fmind-cli
```

## Development

| Task               | Purpose                                         |
| :----------------- | :---------------------------------------------- |
| `mise run install` | Download Go modules and install Git hooks       |
| `mise run format`  | Format Go, JSON, Markdown, TOML, and YAML       |
| `mise run claims`  | Regenerate `claims/` living specifications      |
| `mise run test`    | Run offline tests with coverage and check drift |
| `mise run all`     | Run static checks, tests, and build             |
| `mise run vuln`    | Run online `govulncheck` vulnerability scan     |
| `mise run smoke`   | Run live API, article, and MCP smoke tests      |

Browse [executable claims and generated diagrams](claims/README.md) for behavioral contracts and architecture views, and [repository invariants](AGENTS.md) for contributor rules.

## AI Agents

- **Skill**: Install the project skill [skills/fmind-cli/SKILL.md](skills/fmind-cli/SKILL.md) via `gh skill install fmind/cli fmind-cli`.
- **CLI and MCP**: Use `fmind --help` (`--json`) for shell agents, or register `fmind mcp` over stdio.
- **Specs and rules**: Read [claims/README.md](claims/README.md) (`claims/json/`) and contributor [AGENTS.md](AGENTS.md).

## Security

Report vulnerabilities via the [security policy](https://github.com/fmind/cli/security/policy).

## License

[MIT](LICENSE) © Médéric Hurier (Fmind)
