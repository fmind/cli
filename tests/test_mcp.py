"""Remote forwarding, proxy/redirect hardening, failure isolation, and stdio protocol contracts."""

import asyncio
import gzip
import http.server
import json
import sys
import threading
from collections.abc import AsyncGenerator
from contextlib import asynccontextmanager
from pathlib import Path
from typing import Any
from unittest.mock import AsyncMock

import httpx2
import mcp_types as types
import pytest
from mcp import Client, StdioServerParameters
from mcp.client.streamable_http import streamable_http_client
from mcp.shared.exceptions import MCPError
from typer.testing import CliRunner

from fmind import mcp
from fmind.api import origin_url
from fmind.cli import app
from tests.mcp_upstream import upstream

_REAL_TRANSPORT_HANDLE = httpx2.AsyncHTTPTransport.handle_async_request


def _text(content: object) -> str:
    assert isinstance(content, types.TextContent | types.TextResourceContents)
    return content.text


def test_endpoint_follows_profile_origin(monkeypatch: pytest.MonkeyPatch) -> None:
    assert origin_url("/mcp") == "https://www.fmind.dev/mcp"
    monkeypatch.setenv("FMIND_PROFILE_URL", "http://127.0.0.1:8123/custom/profile?ignored=yes")
    assert origin_url("/mcp") == "http://127.0.0.1:8123/mcp"


def test_forwarding() -> None:
    async def run() -> None:
        async with (
            Client(upstream(), cache=None) as remote,
            Client(mcp.create_bridge(remote), cache=None) as client,
        ):
            assert client.instructions == remote.instructions
            assert (await client.list_tools()).tools == (await remote.list_tools()).tools
            assert (await client.list_resources()).resources == (await remote.list_resources()).resources
            assert (await client.list_prompts()).prompts == (await remote.list_prompts()).prompts
            templates = (await client.list_resource_templates()).resource_templates
            assert [template.uri_template for template in templates] == ["example://articles/{slug}"]
            assert _text((await client.call_tool("echo", {"value": "example"})).content[0]) == "example"
            assert _text((await client.read_resource("example://profile")).contents[0]) == "Synthetic profile"
            assert _text((await client.read_resource("example://articles/demo")).contents[0]) == "Article demo"
            prompt = await client.get_prompt("brief", {"audience": "testers"})
            assert _text(prompt.messages[0].content) == "Brief for testers"
            assert (await client.call_tool("missing", {})).is_error
            assert (await client.call_tool("echo", {})).is_error
            with pytest.raises(MCPError):
                await client.read_resource("example://missing")

        from mcp.server.lowlevel import Server

        async with (
            Client(Server("Empty"), cache=None) as empty_remote,
            Client(mcp.create_bridge(empty_remote), cache=None) as empty_client,
        ):
            assert empty_client.server_capabilities.tools is None
            assert empty_client.server_capabilities.resources is None
            assert empty_client.server_capabilities.prompts is None

    asyncio.run(run())


def test_cursor_errors_and_cache_hints(monkeypatch: pytest.MonkeyPatch) -> None:
    async def run() -> None:
        async with Client(upstream(), cache=None) as remote:
            send = AsyncMock(
                return_value=types.ListToolsResult(tools=[], next_cursor="next", ttl_ms=1000, cache_scope="public")
            )
            monkeypatch.setattr(remote.session, "send_request", send)
            async with Client(mcp.create_bridge(remote)) as client:
                for _ in range(2):
                    result = await client.list_tools(cursor="page-two")
                    assert result.next_cursor == "next"
                    assert result.ttl_ms == 0
                    assert result.cache_scope == "private"
                assert send.await_count == 2
                assert send.call_args.args[0].params.cursor == "page-two"
                send.side_effect = MCPError(types.INVALID_PARAMS, "invalid example arguments")
                with pytest.raises(MCPError, match="invalid example arguments"):
                    await client.list_tools()
                send.side_effect = OSError("private diagnostic")
                with pytest.raises(MCPError, match="could not read the remote MCP server") as caught:
                    await client.list_tools()
                assert "private diagnostic" not in str(caught.value)

    asyncio.run(run())


def test_non_cacheable_results_pass_through(monkeypatch: pytest.MonkeyPatch) -> None:
    async def run() -> None:
        async with Client(upstream(), cache=None) as remote:
            explicit = types.CallToolResult(
                content=[types.TextContent(type="text", text="ok")],
                structured_content={"result": "ok"},
            )
            real_send = remote.session.send_request

            async def fake_send(request: Any, result_type: Any) -> Any:
                if request.method == "tools/call":
                    return explicit
                return await real_send(request, result_type)

            monkeypatch.setattr(remote.session, "send_request", fake_send)
            async with Client(mcp.create_bridge(remote), cache=None) as client:
                returned = await client.call_tool("echo", {"value": "ignored"})
                assert _text(returned.content[0]) == "ok"
                assert returned.structured_content == {"result": "ok"}

    asyncio.run(run())


def test_timeout_and_cancellation(monkeypatch: pytest.MonkeyPatch) -> None:
    async def run() -> None:
        started = asyncio.Event()
        stopped = asyncio.Event()

        async def stall(*_args: object, **_kwargs: object) -> None:
            started.set()
            try:
                await asyncio.Event().wait()
            finally:
                stopped.set()

        async with Client(upstream(), cache=None) as remote:
            monkeypatch.setattr(remote.session, "send_request", stall)
            async with Client(mcp.create_bridge(remote), cache=None) as client:
                monkeypatch.setattr(mcp, "TIMEOUT_SECONDS", 0.02)
                with pytest.raises(MCPError, match="could not read"):
                    await client.list_tools()
                assert stopped.is_set()
                started.clear()
                stopped.clear()
                monkeypatch.setattr(mcp, "TIMEOUT_SECONDS", 15)
                task = asyncio.create_task(client.list_tools())
                await asyncio.wait_for(started.wait(), 1)
                task.cancel()
                with pytest.raises(asyncio.CancelledError):
                    await task
                await asyncio.wait_for(stopped.wait(), 1)

    asyncio.run(run())


@pytest.mark.parametrize("encoding", ["identity", " IDENTITY ", "gzip"])
def test_http_client_enforces_identity_encoding_size_and_stateless_cookies(
    monkeypatch: pytest.MonkeyPatch, encoding: str
) -> None:
    async def run() -> None:
        class Chunks(httpx2.AsyncByteStream):
            def __init__(self, parts: list[bytes]) -> None:
                self.parts = parts

            async def __aiter__(self):
                for part in self.parts:
                    yield part

        seen_cookies: list[str | None] = []

        async def respond(_transport: object, request: httpx2.Request) -> httpx2.Response:
            seen_cookies.append(request.headers.get("cookie"))
            if request.url.path == "/exact":
                return httpx2.Response(
                    200,
                    headers={"content-encoding": encoding, "set-cookie": "session=secret"},
                    stream=Chunks([b"abc", b"de"]),
                )
            return httpx2.Response(
                200,
                headers={"content-encoding": encoding},
                stream=Chunks([b"abc", b"def"]),
            )

        monkeypatch.setattr(httpx2.AsyncHTTPTransport, "handle_async_request", respond)
        monkeypatch.setattr(mcp, "MAX_BYTES", 5)
        async with mcp.http_client() as client:
            if encoding.strip().lower() == "identity":
                first = await client.get("https://example.test/exact")
                assert first.content == b"abcde"
                with pytest.raises(httpx2.StreamError, match="size limit"):
                    await client.get("https://example.test/over")
                assert seen_cookies == [None, None], "stateless bridge must not persist Set-Cookie"
            else:
                res = await client.get("https://example.test/over")
                assert res.status_code == 502

    asyncio.run(run())


def test_http_headers_have_a_total_deadline(monkeypatch: pytest.MonkeyPatch) -> None:
    async def run() -> None:
        stopped = asyncio.Event()

        async def stalled(*_args: object) -> None:
            try:
                await asyncio.Event().wait()
            finally:
                stopped.set()

        monkeypatch.setattr(httpx2.AsyncHTTPTransport, "handle_async_request", stalled)
        monkeypatch.setattr(mcp, "TIMEOUT_SECONDS", 0.02)
        async with mcp.http_client() as client:
            async with asyncio.timeout(1):
                assert (await client.get("https://example.test/mcp")).status_code == 504
                assert stopped.is_set()

    asyncio.run(run())


def test_http_client_respects_environment_proxy(monkeypatch: pytest.MonkeyPatch) -> None:
    """Verify http_client() keeps httpx2 env-proxy resolution enabled (parity with fmind.api)."""
    seen_targets: list[str] = []

    class _Proxy(http.server.BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            seen_targets.append(self.path)
            self.send_response(503)
            self.send_header("Content-Length", "0")
            self.end_headers()

        def log_message(self, format: str, *args: object) -> None:  # noqa: A002
            del format, args

    server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), _Proxy)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    try:
        monkeypatch.setattr(httpx2.AsyncHTTPTransport, "handle_async_request", _REAL_TRANSPORT_HANDLE)
        monkeypatch.setenv("HTTP_PROXY", f"http://127.0.0.1:{server.server_port}")

        async def run() -> int:
            async with mcp.http_client() as client:
                return (await client.post("http://example.test/mcp", content=b"{}")).status_code

        assert asyncio.run(run()) == 503
        assert seen_targets == ["http://example.test/mcp"]
    finally:
        server.shutdown()
        server.server_close()
        thread.join(timeout=5)


def test_legacy_http_body_stops_after_request_timeout(monkeypatch: pytest.MonkeyPatch) -> None:
    stopped = asyncio.Event()

    async def run() -> None:
        class Endless(httpx2.AsyncByteStream):
            async def __aiter__(self):
                while True:
                    yield b" "
                    await asyncio.sleep(0.005)

            async def aclose(self) -> None:
                stopped.set()

        async def handle(_transport: object, request: httpx2.Request) -> httpx2.Response:
            body = json.loads(request.content)
            if body["method"] == "initialize":
                return httpx2.Response(
                    200,
                    json={
                        "jsonrpc": "2.0",
                        "id": body["id"],
                        "result": {
                            "protocolVersion": "2025-11-25",
                            "capabilities": {"tools": {}},
                            "serverInfo": {"name": "example", "version": "1"},
                        },
                    },
                )
            if body["method"].startswith("notifications/"):
                return httpx2.Response(202)
            return httpx2.Response(200, headers={"content-type": "application/json"}, stream=Endless())

        monkeypatch.setattr(httpx2.AsyncHTTPTransport, "handle_async_request", handle)
        async with (
            mcp.http_client() as http,
            Client(
                streamable_http_client("https://example.test/mcp", http_client=http),
                mode="legacy",
                cache=None,
                read_timeout_seconds=1,
            ) as remote,
            Client(mcp.create_bridge(remote), cache=None) as client,
        ):
            monkeypatch.setattr(mcp, "TIMEOUT_SECONDS", 0.03)
            with pytest.raises(MCPError):
                await client.list_tools()
            # The caller timing out must not leave a slow response running until
            # bridge shutdown, even when a legacy server ignores cancellation.
            await asyncio.wait_for(stopped.wait(), 0.5)

    asyncio.run(run())
    assert stopped.is_set()


def test_redirects_skip_body_drains_enforce_cap_and_block_cross_origin_or_downgrade(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    """Same-origin 307 redirects must not drain bodies or crash the bridge; unsafe/excess redirects fail per call."""
    closed_redirects = 0

    class _UnreadRedirectBody(httpx2.AsyncByteStream):
        async def __aiter__(self):
            raise AssertionError("redirect body must not be drained")
            yield b""  # pragma: no cover

        async def aclose(self) -> None:
            nonlocal closed_redirects
            closed_redirects += 1

    http_app = upstream().streamable_http_app(stateless_http=True, json_response=True)
    asgi = httpx2.ASGITransport(app=http_app)
    mode = "none"

    async def handle(_transport: object, request: httpx2.Request) -> httpx2.Response:
        assert request.headers.get("cookie") is None, "redirect Set-Cookie must never be forwarded"
        if mode == "safe-307" and request.url.path == "/mcp":
            return httpx2.Response(
                307,
                headers={"location": "/mcp/", "content-encoding": "gzip", "set-cookie": "r=1"},
                stream=_UnreadRedirectBody(),
                request=request,
            )
        if mode == "loop":
            return httpx2.Response(
                307,
                headers={"location": request.url.path},
                stream=_UnreadRedirectBody(),
                request=request,
            )
        if mode == "cross-origin":
            return httpx2.Response(
                307,
                headers={"location": "https://other.example/mcp"},
                stream=_UnreadRedirectBody(),
                request=request,
            )
        if mode == "downgrade":
            return httpx2.Response(
                307,
                headers={"location": "http://127.0.0.1:8000/mcp"},
                stream=_UnreadRedirectBody(),
                request=request,
            )
        if mode == "non-ascii-location":
            return httpx2.Response(
                307,
                headers=[(b"location", b"https://other.example/mcp/\xe9")],
                stream=_UnreadRedirectBody(),
                request=request,
            )
        # Forward normalized /mcp/ path to the ASGI upstream mounted at /mcp.
        forwarded = httpx2.Request(
            request.method,
            request.url.copy_with(path="/mcp"),
            headers=request.headers,
            content=await request.aread(),
        )
        return await asgi.handle_async_request(forwarded)

    monkeypatch.setattr(httpx2.AsyncHTTPTransport, "handle_async_request", handle)

    async def run() -> None:
        nonlocal closed_redirects, mode
        async with (
            http_app.router.lifespan_context(http_app),
            mcp.http_client() as http,
            Client(streamable_http_client("https://127.0.0.1:8000/mcp", http_client=http), cache=None) as remote,
            Client(mcp.create_bridge(remote), cache=None) as client,
        ):
            mode = "safe-307"
            assert _text((await client.call_tool("echo", {"value": "redirected"})).content[0]) == "redirected"
            assert closed_redirects == 2  # tools/list + tools/call each followed a 307 without draining

            closed_redirects = 0
            mode = "loop"
            with pytest.raises(MCPError):
                await client.call_tool("echo", {"value": "blocked"})
            assert closed_redirects == 4  # initial request + max_redirects=3 hops

            for bad_mode in ("cross-origin", "downgrade", "non-ascii-location"):
                closed_redirects = 0
                mode = bad_mode
                with pytest.raises(MCPError):
                    await client.call_tool("echo", {"value": "blocked"})
                assert closed_redirects == 1  # unfollowed: closed immediately without hopping

            mode = "none"
            assert _text((await client.call_tool("echo", {"value": "still-alive"})).content[0]) == "still-alive"

    asyncio.run(run())


@pytest.mark.parametrize("failure", ["size", "encoding", "connect", "reset"])
def test_one_failed_exchange_leaves_the_bridge_serving(monkeypatch: pytest.MonkeyPatch, failure: str) -> None:
    class Body(httpx2.AsyncByteStream):
        """A network-like body: unlike `content=`, httpx2 has not read it in advance."""

        def __init__(self, data: bytes, *, reset: bool = False) -> None:
            self.data = data
            self.reset = reset

        async def __aiter__(self):
            yield self.data
            if self.reset:
                raise httpx2.ReadError("private diagnostic")

    http_app = upstream().streamable_http_app(stateless_http=True, json_response=True)
    asgi = httpx2.ASGITransport(app=http_app)
    broken = False

    async def handle(_transport: object, request: httpx2.Request) -> httpx2.Response:
        # Only the network hop is replaced; the bridge's own bounds still run.
        if broken and failure == "connect":
            raise httpx2.ConnectError("private diagnostic", request=request)
        response = await asgi.handle_async_request(request)
        if not broken:
            return response
        body = await response.aread()
        json_type = {"content-type": "application/json"}
        if failure == "size":
            # Valid JSON-RPC with trailing whitespace, past the bound set below.
            return httpx2.Response(200, headers=json_type, stream=Body(body + b" " * 2048), request=request)
        if failure == "encoding":
            headers = {**json_type, "content-encoding": "gzip"}
            return httpx2.Response(200, headers=headers, stream=Body(gzip.compress(body)), request=request)
        return httpx2.Response(200, headers=json_type, stream=Body(body[:10], reset=True), request=request)

    monkeypatch.setattr(httpx2.AsyncHTTPTransport, "handle_async_request", handle)

    async def run() -> None:
        nonlocal broken
        async with (
            http_app.router.lifespan_context(http_app),
            mcp.http_client() as http,
            Client(streamable_http_client("http://127.0.0.1:8000/mcp", http_client=http), cache=None) as remote,
            Client(mcp.create_bridge(remote), cache=None) as client,
        ):
            monkeypatch.setattr(mcp, "MAX_BYTES", 1024)
            broken = True
            with pytest.raises(MCPError) as caught:
                await client.call_tool("echo", {"value": "lost"})
            assert "private" not in str(caught.value)
            broken = False
            assert _text((await client.call_tool("echo", {"value": "served"})).content[0]) == "served"

    asyncio.run(run())


@pytest.mark.parametrize("mode", ["auto", "legacy"])
def test_stdio_subprocess(mode: str, tmp_path: Path) -> None:
    async def run() -> None:
        with (tmp_path / "stderr").open("w+", encoding="utf-8") as errors:
            params = StdioServerParameters(
                command=sys.executable,
                args=["-W", "error", "-m", "tests.mcp_upstream"],
                env={"FMIND_PROFILE_URL": "http://127.0.0.1:8000/api/profile"},
            )
            from mcp.client.stdio import stdio_client

            async with (
                asyncio.timeout(15),
                Client(stdio_client(params, errlog=errors), mode=mode, cache=None) as client,
            ):
                assert [tool.name for tool in (await client.list_tools()).tools] == ["echo"]
                assert _text((await client.call_tool("echo", {"value": "stdio"})).content[0]) == "stdio"
                assert _text((await client.read_resource("example://profile")).contents[0]) == "Synthetic profile"
                assert (await client.get_prompt("brief", {"audience": "hosts"})).messages
            errors.seek(0)
            assert errors.read() == ""

    asyncio.run(run())


def test_startup_failure_is_one_line(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("FMIND_PROFILE_URL", "invalid")
    result = CliRunner().invoke(app, ["mcp"])
    assert result.exit_code == 1
    assert result.stdout == ""
    assert result.stderr.startswith("fmind: FMIND_PROFILE_URL")
    assert len(result.stderr.splitlines()) == 1


def test_connection_failure_is_safe_and_sends_required_headers(monkeypatch: pytest.MonkeyPatch) -> None:
    seen: list[httpx2.Headers] = []

    async def fail(_transport: object, request: httpx2.Request) -> httpx2.Response:
        seen.append(request.headers)
        raise httpx2.ConnectError("private diagnostic")

    monkeypatch.setattr(httpx2.AsyncHTTPTransport, "handle_async_request", fail)
    result = CliRunner().invoke(app, ["mcp"])
    assert result.exit_code == 1
    assert result.stdout == ""
    assert (
        result.stderr
        == "fmind: could not connect to the remote MCP server; check your connection and FMIND_PROFILE_URL\n"
    )
    assert seen
    assert seen[0]["user-agent"].startswith("fmind/")
    assert seen[0]["cache-control"] == "no-cache"
    assert seen[0]["accept-encoding"] == "identity"


def test_failure_after_connecting_does_not_blame_the_remote(monkeypatch: pytest.MonkeyPatch) -> None:
    @asynccontextmanager
    async def connected(*_args: object, **_kwargs: object) -> AsyncGenerator[tuple[None, None]]:
        yield None, None

    class Bridge:
        def create_initialization_options(self) -> None:
            return None

        async def run(self, *_args: object) -> None:
            # What the SDK's stdio writer raises once the host closes stdout.
            raise BrokenPipeError(32, "Broken pipe")

    monkeypatch.setattr(mcp, "Client", connected)
    monkeypatch.setattr(mcp, "stdio_server", connected)
    monkeypatch.setattr(mcp, "create_bridge", lambda _remote: Bridge())
    result = CliRunner().invoke(app, ["mcp"])
    assert result.exit_code == 1
    assert result.stdout == ""
    assert result.stderr == "fmind: the MCP bridge stopped unexpectedly after connecting\n"


def test_startup_handshake_is_bounded(monkeypatch: pytest.MonkeyPatch) -> None:
    @asynccontextmanager
    async def stalled_client(*_args: object, **_kwargs: object) -> AsyncGenerator[None]:
        await asyncio.Event().wait()
        yield  # pragma: no cover

    monkeypatch.setattr(mcp, "Client", stalled_client)
    monkeypatch.setattr(mcp, "TIMEOUT_SECONDS", 0.03)
    result = CliRunner().invoke(app, ["mcp"])
    assert result.exit_code == 1
    assert result.stdout == ""
    assert "could not connect to the remote MCP server" in result.stderr


def test_missing_extra(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setitem(sys.modules, "fmind.mcp", None)
    result = CliRunner().invoke(app, ["mcp"])
    assert result.exit_code == 1
    assert "MCP support is not installed; run: uv tool install --upgrade 'fmind[mcp]'" in result.stderr
    assert not result.stdout

    monkeypatch.delitem(sys.modules, "fmind.mcp")
    monkeypatch.setitem(sys.modules, "httpx2", None)
    missing_dep = CliRunner().invoke(app, ["mcp"])
    assert missing_dep.exit_code == 1
    assert "MCP support is not installed; run: uv tool install --upgrade 'fmind[mcp]'" in missing_dep.stderr

    real_import = __import__

    def broken_import(name: str, *args: object, **kwargs: object) -> object:
        if name == "fmind.mcp":
            raise ImportError("corrupted binary symbol")
        return real_import(name, *args, **kwargs)  # ty: ignore[invalid-argument-type]

    monkeypatch.setattr("builtins.__import__", broken_import)
    broken = CliRunner().invoke(app, ["mcp"])
    assert broken.exit_code == 1
    assert "MCP support could not be loaded; reinstall with: uv tool install --upgrade 'fmind[mcp]'" in broken.stderr
    assert not broken.stdout


def test_json_is_rejected() -> None:
    assert CliRunner().invoke(app, ["--json", "mcp"]).exit_code == 2
