"""Manual live website compatibility check (`mise run smoke`)."""

import asyncio
import json
import os
import sys

from mcp import Client, StdioServerParameters
from mcp_types import TextResourceContents
from typer.testing import CliRunner

from fmind.api import parse_profile
from fmind.cli import app

_MCP_ENV = frozenset(
    {
        "FMIND_PROFILE_URL",
        "HTTP_PROXY",
        "http_proxy",
        "HTTPS_PROXY",
        "https_proxy",
        "ALL_PROXY",
        "all_proxy",
        "NO_PROXY",
        "no_proxy",
        "SSL_CERT_FILE",
        "SSL_CERT_DIR",
    }
)


async def smoke_mcp() -> None:
    """Verify live MCP discovery, read-only annotations, and profile resource over stdio."""
    params = StdioServerParameters(
        command=sys.executable,
        args=["-m", "fmind", "mcp"],
        env={k: v for k, v in os.environ.items() if k in _MCP_ENV},
    )
    async with asyncio.timeout(60), Client(params, cache=None, read_timeout_seconds=30) as client:
        tools = (await client.list_tools()).tools
        resources = (await client.list_resources()).resources
        prompts = (await client.list_prompts()).prompts
        if not (tools and resources and prompts):
            raise RuntimeError("MCP discovery returned an empty tools, resources, or prompts catalog")
        for tool in tools:
            if not tool.annotations or not tool.annotations.read_only_hint:
                raise RuntimeError(f"MCP tool {tool.name} is not advertised as read-only")
        checked_profile = False
        for resource in resources:
            result = await client.read_resource(str(resource.uri))
            if not result.contents:
                raise RuntimeError(f"MCP resources/read {resource.name} returned no content")
            if resource.name == "profile":
                content = result.contents[0]
                if not isinstance(content, TextResourceContents):
                    raise RuntimeError("MCP resources/read profile is not text")
                parse_profile(content.text.encode())
                checked_profile = True
        if not checked_profile:
            raise RuntimeError("MCP discovery omitted the profile resource")
        print(f"ok    MCP ({len(tools)} tools, {len(resources)} resources, {len(prompts)} prompts)")


def smoke_portfolio() -> None:
    """Exercise every CLI command against the live site in prose, JSON, and raw Markdown."""
    runner = CliRunner()
    latest = runner.invoke(app, ["articles", "--limit", "1", "--json"])
    if latest.exit_code != 0 or not (posts := json.loads(latest.stdout)):
        raise RuntimeError(f"could not read live articles: {latest.output.strip()}")
    slug = posts[0]["slug"]

    sections = [cmd.name or getattr(cmd.callback, "__name__", "") for cmd in app.registered_commands]
    commands = [[name] for name in sections if name not in {"mcp", "read", "search"}]
    commands += [["search", slug], ["read", slug]]
    variants = [[], ["--json"], *commands, *([*c, "--json"] for c in commands), ["read", slug, "--raw"]]

    failed = 0
    for command in variants:
        result = runner.invoke(app, ["--no-color", *command])
        ok = result.exit_code == 0 and bool(result.stdout.strip()) and not result.stderr
        if ok and "--json" in command:
            try:
                json.loads(result.stdout)
            except ValueError:
                ok = False
        label = " ".join(command) or "(default)"
        print(f"{'ok  ' if ok else 'FAIL'}  fmind {label}")
        if not ok:
            failed += 1
            print(result.stderr.strip() or f"exit {result.exit_code}; empty or invalid output", file=sys.stderr)
    if failed:
        raise RuntimeError(f"{failed} portfolio check(s) failed")
    print(f"all {len(variants)} portfolio checks passed")


def main() -> int:
    """Report portfolio and MCP failures independently."""
    failed = False
    try:
        smoke_portfolio()
    except Exception as error:  # noqa: BLE001
        failed = True
        print(f"FAIL  API: {error}", file=sys.stderr)
    try:
        asyncio.run(smoke_mcp())
    except Exception as error:  # noqa: BLE001
        failed = True
        print(f"FAIL  MCP: {error}", file=sys.stderr)
    return int(failed)


if __name__ == "__main__":
    raise SystemExit(main())
