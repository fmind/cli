"""MCP Bridge

Stateless stdio forwarding to Streamable HTTP MCP upstreams and strict CLI boundaries.
"""

import asyncio
import sys
from pathlib import Path
from typing import Literal

import mcp_types as types
import pytest
from mcp import Client
from mcp.client.stdio import StdioServerParameters, stdio_client
from mcp.shared.exceptions import MCPError
from pytest_claims import claim, record, step

from tests.claims.conftest import RunCLI


def _extract_text(item: object) -> str:
    if isinstance(item, types.TextContent | types.TextResourceContents):
        return item.text
    raise TypeError(f"unexpected MCP content item: {type(item).__name__}")


@claim(id="MCP-BRIDGE", tags=("mcp",))
@pytest.mark.parametrize("mode", ["auto", "legacy"])
async def test_mcp_stdio_bridge_forwards_surface(
    mcp_profile_url: str,
    tmp_path: Path,
    mode: Literal["auto", "legacy"],
) -> None:
    """MCP stdio bridge forwards remote tools, resources, prompts, and instructions.

    Spawning `python -W error -m fmind mcp` forwards the upstream surface over protocol-only stdio with zero
    warnings or stderr output across `auto` and `legacy` MCP client modes.
    """
    with (tmp_path / f"mcp-stderr-{mode}.log").open("w+", encoding="utf-8") as stderr_log:
        params = StdioServerParameters(
            command=sys.executable,
            args=["-W", "error", "-m", "fmind", "mcp"],
            env={"FMIND_PROFILE_URL": mcp_profile_url, "TZ": "UTC"},
        )
        async with (
            asyncio.timeout(15),
            Client(stdio_client(params, errlog=stderr_log), mode=mode, cache=None) as client,
        ):
            with step("Verify forwarded instructions plus list and call remote tools"):
                assert client.instructions == "Use the published example data."
                tools = [tool.name for tool in (await client.list_tools()).tools]
                assert tools == ["echo"]
                tool_result = await client.call_tool("echo", {"value": "acceptance"})
                assert _extract_text(tool_result.content[0]) == "acceptance"

            with step("List and read remote resources and templates"):
                resources = [str(r.uri) for r in (await client.list_resources()).resources]
                assert resources == ["example://profile"]
                templates = [t.uri_template for t in (await client.list_resource_templates()).resource_templates]
                assert templates == ["example://articles/{slug}"]
                assert _extract_text((await client.read_resource("example://profile")).contents[0]) == (
                    "Synthetic profile"
                )
                assert _extract_text((await client.read_resource("example://articles/hello")).contents[0]) == (
                    "Article hello"
                )

            with step("List and render remote prompts"):
                prompts = [p.name for p in (await client.list_prompts()).prompts]
                assert prompts == ["brief"]
                prompt_result = await client.get_prompt("brief", {"audience": "engineers"})
                assert _extract_text(prompt_result.messages[0].content) == "Brief for engineers"

        with step("Verify zero warnings and empty stderr after bridge shutdown"):
            stderr_log.seek(0)
            stderr_text = stderr_log.read()
            assert stderr_text == ""

        record(
            forwards_server_instructions=True,
            forwarded_tools_count=len(tools),
            forwarded_resources_count=len(resources),
            forwarded_templates_count=len(templates),
            forwarded_prompts_count=len(prompts),
            stderr_bytes=len(stderr_text),
        )


@claim(id="MCP-ISOLATION", tags=("mcp", "security"))
async def test_mcp_bridge_isolates_per_request_errors(mcp_profile_url: str, tmp_path: Path) -> None:
    """Per-request upstream MCP errors stay isolated and keep the bridge alive.

    Failing tool or resource calls return protocol errors to the client without crashing the stdio session or
    polluting stderr.
    """
    with (tmp_path / "mcp-isolation-stderr.log").open("w+", encoding="utf-8") as stderr_log:
        params = StdioServerParameters(
            command=sys.executable,
            args=["-W", "error", "-m", "fmind", "mcp"],
            env={"FMIND_PROFILE_URL": mcp_profile_url, "TZ": "UTC"},
        )
        async with (
            asyncio.timeout(15),
            Client(stdio_client(params, errlog=stderr_log), mode="auto", cache=None) as client,
        ):
            with step("Trigger failing tool and resource requests against the upstream"):
                missing_tool = await client.call_tool("missing", {})
                assert missing_tool.is_error
                with pytest.raises(MCPError):
                    await client.read_resource("example://missing")

            with step("Confirm subsequent calls still succeed on the same bridge session"):
                ok = await client.call_tool("echo", {"value": "still-alive"})
                assert _extract_text(ok.content[0]) == "still-alive"

        stderr_log.seek(0)
        stderr_text = stderr_log.read()
        assert stderr_text == ""
        record(survives_tool_error=True, survives_resource_error=True, stderr_bytes=len(stderr_text))


@claim(id="MCP-NO-JSON", tags=("cli", "mcp"))
@pytest.mark.parametrize("invocation", ["--json mcp", "mcp --json"])
def test_mcp_rejects_json_flag(invoke_cli: RunCLI, invocation: str) -> None:
    """MCP command rejects JSON mode offline in any flag position.

    Because `fmind mcp` owns stdout for JSON-RPC, passing `--json` before or after `mcp` exits with code 2,
    empty stdout, and zero tracebacks without touching the origin.
    """
    result = invoke_cli(*invocation.split())
    assert result.returncode == 2
    assert result.stdout == ""
    assert "--json" in result.stderr
    assert "Traceback" not in result.stderr


@claim(id="MCP-ERROR", tags=("mcp", "security"))
@pytest.mark.parametrize("case", ["invalid-url", "credentialed-url", "unreachable"])
def test_mcp_startup_failures_are_one_line_stderr(invoke_cli: RunCLI, closed_profile_url: str, case: str) -> None:
    """MCP startup failures report a clean error without leaking credentials.

    Invalid URLs, credentialed origins, and unreachable MCP servers exit with code 1, empty stdout, and one
    `fmind:` stderr line without tracebacks or userinfo.
    """
    profile_url = {
        "invalid-url": "invalid",
        "credentialed-url": "http://user:synth-pass@127.0.0.1/api/profile",  # betterleaks:allow (synthetic credential)
        "unreachable": closed_profile_url,
    }[case]
    expected = {
        "invalid-url": "valid http(s) URL",
        "credentialed-url": "valid http(s) URL",
        "unreachable": "could not connect",
    }[case]
    result = invoke_cli("mcp", profile_url=profile_url)
    assert result.returncode == 1
    assert result.stdout == ""
    assert result.stderr.startswith("fmind: ")
    assert expected in result.stderr
    assert "synth-pass" not in result.stderr
    assert "Traceback" not in result.stderr
    assert len(result.stderr.splitlines()) == 1
