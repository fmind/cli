# Context & Operational Budgets

Agreed defaults, non-goals, and operational budgets for `fmind` that sit alongside the executable specs in [README.md](README.md). Values that can be proven quickly over loopback live in the generated claim files; slow or live-network budgets live here and in fast unit or smoke checks.

## Operational Budgets & Defaults

| Setting                | Value                                | Where verified                                               |
| ---------------------- | ------------------------------------ | ------------------------------------------------------------ |
| Default origin         | `https://www.fmind.dev/api/profile`  | Live check (`mise run smoke`), unit (`tests/test_api.py`)    |
| HTTP and MCP deadline  | `15s` wall-clock per call            | Unit (`tests/test_api.py`, `tests/test_mcp.py`)              |
| Max response payload   | `8 MiB` (`8,388,608` bytes)          | Claim (`SAFE-BOUNDS`), unit (`tests/test_api.py`, `test_mcp.py`) |
| Max JSON nesting depth | `32` levels                          | Claim (`SAFE-BOUNDS`), unit (`tests/test_api.py`)            |
| Max HTTP redirects     | `3` hops, no HTTPS-to-HTTP downgrade | Claim (`SAFE-REDIRECT`), unit (`tests/test_api.py`, `test_mcp.py`) |
| List default limits    | `articles=6`, `search=10`, `projects=6`, `news=1` (`10` with query) | Claim (`CONTENT-LIMITS`)                                         |
| `--limit` bounds       | `1` to `200`                         | Claims (`CONTENT-LIMITS`, `SAFE-USAGE`)                          |
| Ambiguous slug preview | `10` candidates before `(+N more)`   | Claim (`CONTENT-READ`)                                           |
| Exit codes             | `0` ok, `1` error, `2` usage, `130` interrupt | Claims (`CLI-*`, `SAFE-*`), unit (`tests/test_cli.py`)       |
| Python runtime floor   | `>= 3.15`                            | Package metadata (`pyproject.toml`)                          |

## Scope & Non-Goals

- **Stateless live origin**: No local cache, no `--refresh` flag, and no portfolio facts stored in this repository.
- **No built-in pager**: Dropped in v4.0; pipe `fmind read` to an external pager if desired.
- **Protocol-only MCP stdio**: `fmind mcp` forwards tools, resources, templates, and prompts dynamically without cookies or caching (`--json` rejected).
