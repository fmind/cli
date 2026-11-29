"""Live website compatibility checks, shared by local use, monitoring, and CD."""

import asyncio
import json
import os
import sys
from collections.abc import Awaitable, Callable
from typing import Any

from mcp import Client, StdioServerParameters
from mcp_types import TextResourceContents
from typer.testing import CliRunner

from fmind.api import _parse_profile, load_news, load_profile
from fmind.cli import app


async def _catalog(list_page: Callable[..., Awaitable[Any]], field: str) -> list[Any]:
    """Read every catalog page within the smoke run's shared deadline."""
    entries: list[Any] = []
    seen: set[str] = set()
    cursor = None
    while True:
        page = await list_page(cursor=cursor)
        entries.extend(getattr(page, field))
        cursor = page.next_cursor
        if cursor is None:
            return entries
        if cursor in seen:
            raise RuntimeError(f"MCP {field} repeated a pagination cursor")
        seen.add(cursor)


async def _tool_arguments(tool_name: str) -> dict[str, Any]:
    """Build read-only arguments from live documents instead of hardcoded portfolio facts."""
    if tool_name in {"search_articles", "search_news"}:
        return {"query": "compatibility", "limit": 1}
    if tool_name == "get_article":
        posts = (await asyncio.to_thread(load_profile))["articles"]
        if not posts:
            raise RuntimeError("the website lists no article for the MCP read check")
        return {"slug": posts[0]["slug"]}
    if tool_name == "get_news":
        editions = (await asyncio.to_thread(load_news))["editions"]
        if not editions:
            raise RuntimeError("the website lists no news edition for the MCP read check")
        return {"slug": editions[0]["slug"]}
    if tool_name == "compare_llm_hosting":
        return {"parameters": {}}
    return {}


async def _smoke_tools(client: Client, tools: list[Any]) -> None:
    for tool in tools:
        if not tool.annotations or not tool.annotations.read_only_hint:
            raise RuntimeError(f"MCP tool {tool.name} is no longer advertised as read-only")
        arguments = await _tool_arguments(tool.name)
        print(f"check MCP tools/call {tool.name}", flush=True)
        result = await client.call_tool(tool.name, arguments)
        if result.is_error or not result.content:
            raise RuntimeError(f"MCP tools/call {tool.name} failed")
        print(f"ok    MCP tools/call {tool.name}")


async def _smoke_resources(client: Client, resources: list[Any]) -> None:
    for resource in resources:
        result = await client.read_resource(str(resource.uri))
        if not result.contents:
            raise RuntimeError(f"MCP resources/read {resource.name} returned no content")
        if resource.name == "profile":
            content = result.contents[0]
            if not isinstance(content, TextResourceContents):
                raise RuntimeError("MCP resources/read profile is no longer text")
            _parse_profile(content.text.encode())
        print(f"ok    MCP resources/read {resource.name}")


async def _smoke_prompts(client: Client, prompts: list[Any]) -> None:
    for prompt in prompts:
        arguments = {arg.name: "Compatibility check" for arg in prompt.arguments or [] if arg.required}
        result = await client.get_prompt(prompt.name, arguments)
        if not result.messages:
            raise RuntimeError(f"MCP prompts/get {prompt.name} returned no messages")
        print(f"ok    MCP prompts/get {prompt.name}")


async def smoke_mcp() -> None:
    """Exercise the advertised read-only surface through the real stdio bridge."""
    params = StdioServerParameters(
        command=sys.executable,
        args=["-m", "fmind", "mcp"],
        env={key: value for key, value in os.environ.items() if key == "FMIND_PROFILE_URL"},
    )
    async with asyncio.timeout(180), Client(params, cache=None, read_timeout_seconds=30) as client:
        tools = await _catalog(client.list_tools, "tools")
        resources = await _catalog(client.list_resources, "resources")
        prompts = await _catalog(client.list_prompts, "prompts")
        await _catalog(client.list_resource_templates, "resource_templates")
        if not (tools and resources and prompts):
            raise RuntimeError("MCP discovery returned an empty tools, resources, or prompts catalog")
        await _smoke_tools(client, tools)
        await _smoke_resources(client, resources)
        await _smoke_prompts(client, prompts)


def smoke_portfolio() -> None:
    """Render every command and check both JSON placements and raw Markdown."""
    runner = CliRunner()
    latest = runner.invoke(app, ["articles", "--limit", "1", "--json"])
    if latest.exit_code != 0:
        raise RuntimeError(f"could not read the live profile: {latest.output.strip()}")
    posts = json.loads(latest.stdout)
    if not posts:
        raise RuntimeError("the website lists no article to read")
    # Discover commands from Typer so a new section cannot silently miss the check.
    # A command with neither name nor callback becomes "", which fails loudly below.
    sections = [[command.name or getattr(command.callback, "__name__", "")] for command in app.registered_commands]
    commands = [command for command in sections if command[0] not in {"mcp", "read", "search"}]
    commands += [["search", posts[0]["slug"]], ["read", posts[0]["slug"]]]
    # The latest edition's date selects it whole, so this search always has a result.
    latest_news = runner.invoke(app, ["news", "--json"])
    if latest_news.exit_code != 0:
        raise RuntimeError(f"could not read the live news archive: {latest_news.output.strip()}")
    editions = json.loads(latest_news.stdout)
    if not editions:
        raise RuntimeError("the website lists no news edition")
    commands.append(["news", editions[0]["slug"]])
    variants = [
        [],
        ["--json"],
        *commands,
        *([*command, "--json"] for command in commands),
        *(["--json", *command] for command in commands),
        ["read", posts[0]["slug"], "--raw"],
    ]
    failed: list[str] = []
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
            failed.append(label)
            # CLI errors are safe one-line messages; don't print remote documents.
            print(result.stderr.strip() or f"exit {result.exit_code}; empty or invalid output", file=sys.stderr)
    if failed:
        raise RuntimeError(f"{len(failed)} portfolio check(s) failed")
    print(f"all {len(variants)} portfolio checks passed")


def main() -> int:
    """Report API and MCP failures independently so one cannot hide the other."""
    failed = False
    try:
        smoke_portfolio()
    except Exception as error:  # noqa: BLE001 — isolate API failures from MCP check
        failed = True
        print(f"FAIL  API: {error}", file=sys.stderr)
    try:
        asyncio.run(smoke_mcp())
    except Exception as error:  # noqa: BLE001 — isolate MCP failures and redact diagnostics
        failed = True
        # Unexpected SDK/transport errors can carry private diagnostics.
        detail = str(error) if isinstance(error, RuntimeError) else type(error).__name__
        print(f"FAIL  MCP: {detail}", file=sys.stderr)
    return int(failed)


if __name__ == "__main__":
    raise SystemExit(main())
