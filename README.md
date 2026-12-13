# fmind

Read [Médéric Hurier's](https://www.fmind.dev/) portfolio and daily tech news from the terminal, or bridge its `/mcp` server over stdio.

[![CI](https://github.com/fmind/cli/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/fmind/cli/actions/workflows/ci.yml) [![PyPI](https://img.shields.io/pypi/v/fmind?color=174EA6)](https://pypi.org/project/fmind/) [![Python](https://img.shields.io/python/required-version-toml?tomlFilePath=https%3A%2F%2Fraw.githubusercontent.com%2Ffmind%2Fcli%2Fmain%2Fpyproject.toml)](https://pypi.org/project/fmind/) [![License: MIT](https://img.shields.io/badge/license-MIT-174EA6)](https://github.com/fmind/cli/blob/main/LICENSE)

<img src="https://raw.githubusercontent.com/fmind/cli/main/docs/assets/preview.png" alt="Terminal output of running fmind, showing Médéric Hurier's profile card with role, headline, location, availability status, and links." width="760">

## Install

Try it without installing using [uv](https://docs.astral.sh/uv/), which fetches Python 3.15+ automatically:

```bash
uvx fmind                     # run once (shows the whoami card)
uv tool install fmind         # install portfolio and news commands
uv tool install 'fmind[mcp]'  # include the stdio MCP bridge
```

Requires Python 3.15+ and HTTPS access to `www.fmind.dev`. Every command fetches live data with no local cache.

## Commands

### Reading and news

| Command                                               | Shows                                                 |
| ----------------------------------------------------- | ----------------------------------------------------- |
| `fmind articles [--limit <n>]`                        | Recent articles                                       |
| `fmind search [query...] [--tag <tag>] [--limit <n>]` | Articles matching all terms, newest first             |
| `fmind read <slug> [--raw]`                           | One article rendered in the terminal, or raw Markdown |
| `fmind tags`                                          | Article tags with counts and search hints             |
| `fmind news [query...] [--limit <n>]`                 | Daily curated links, newest edition first             |

### Portfolio

Running `fmind` with no subcommand shows `whoami`.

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

### MCP

| Command     | Shows                                                           |
| ----------- | --------------------------------------------------------------- |
| `fmind mcp` | Stdio MCP bridge to `www.fmind.dev/mcp` (requires `fmind[mcp]`) |

### Shared options

- `--limit <n>` accepts `1` to `200` (defaults: `6` for `articles` and `projects`, `10` for `search`, `1` edition for `news` or `10` with terms).
- `--json` works before or after any command except `mcp`, and overrides `read --raw`.
- `--color` / `--no-color` (respecting `NO_COLOR`) and `--version` go before the command; `-h` / `--help` works everywhere.

## Examples

```bash
fmind news                                         # today's curated tech links
fmind news agent security                          # filter recent editions by keyword or date
fmind search agent security --tag MLOps --limit 3  # filter articles by terms and tag
fmind read <slug>                                  # read an article by exact or unique partial slug
```

### Piping

Pass `--json` for raw JSON on stdout, or `--raw` on `fmind read` for plain Markdown:

```bash
fmind articles --limit 20 --json | jq -r '.[] | "\(.date[:10])  \(.title)"'
fmind news --limit 7 --json | jq -r '.[].items[] | "\(.domain)  \(.title)"'
fmind read "$(fmind articles --limit 1 --json | jq -r '.[0].slug')" --raw | glow -
```

## MCP over stdio

Add `fmind` to any MCP host with `uvx` to expose the read-only tools, resources, and prompts from `https://www.fmind.dev/mcp` over stdio:

```json
{
  "mcpServers": {
    "fmind": {
      "command": "uvx",
      "args": ["--from", "fmind[mcp]", "fmind", "mcp"]
    }
  }
}
```

The optional `mcp` extra uses the [official MCP Python SDK](https://py.sdk.modelcontextprotocol.io/) with no local cache.

## Development

```bash
mise install && mise run install  # toolchain, locked venv, and git hooks
mise run test                     # offline test suite and claims verification
mise run claims                   # regenerate claims/ living specifications
mise run all                      # static checks, tests, claims check, and build
mise run format                   # format Python, JSON, Markdown, TOML, YAML
mise run smoke                    # live API, article, and MCP check
```

Set `FMIND_PROFILE_URL` to target another origin for all endpoints (for example, `FMIND_PROFILE_URL=http://127.0.0.1:8080/api/profile fmind whoami`). See [AGENTS.md](https://github.com/fmind/cli/blob/main/AGENTS.md) for invariants and release details.

[Website](https://www.fmind.dev/) · [PyPI](https://pypi.org/project/fmind/) · [Claims](https://github.com/fmind/cli/blob/main/claims/README.md) · [Changelog](https://github.com/fmind/cli/blob/main/CHANGELOG.md) · [Issues](https://github.com/fmind/cli/issues) · [Security](https://github.com/fmind/cli/security/policy) · [MIT License](https://github.com/fmind/cli/blob/main/LICENSE)
