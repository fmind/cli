"""Bridge the website's read-only MCP surface from Streamable HTTP to stdio."""

import asyncio
import contextlib
import http.cookiejar
import logging
from collections.abc import AsyncIterator
from typing import Any, cast, override

import httpx2
import mcp_types as types
from mcp import Client
from mcp.client.streamable_http import streamable_http_client
from mcp.server.context import ServerRequestContext
from mcp.server.lowlevel import Server
from mcp.server.stdio import stdio_server
from mcp.shared.exceptions import MCPError

from fmind import __version__
from fmind.api import MAX_BYTES, TIMEOUT_SECONDS, FmindError, origin_url, user_agent

__all__ = ["create_bridge", "http_client", "serve"]


class _ResponseError(httpx2.StreamError):
    """A remote response broke a bound or the connection mid-body.

    The SDK turns a stream error into one JSON-RPC error for that request; any
    other exception escapes its transport task group and ends the whole bridge.
    """


class _BoundedStream(httpx2.AsyncByteStream):
    def __init__(self, stream: httpx2.AsyncByteStream, deadline: float) -> None:
        self.stream = stream
        self.deadline = deadline

    @override
    async def __aiter__(self) -> AsyncIterator[bytes]:
        size = 0
        try:
            async with asyncio.timeout_at(self.deadline):
                async for chunk in self.stream:
                    size += len(chunk)
                    if size > MAX_BYTES:
                        raise _ResponseError("the remote MCP response exceeded the size limit")
                    yield chunk
        except TimeoutError as error:
            raise _ResponseError("the remote MCP response exceeded its deadline") from error
        except httpx2.TransportError as error:
            raise _ResponseError("the remote MCP response was interrupted") from error

    @override
    async def aclose(self) -> None:
        await self.stream.aclose()


class _BoundedClient(httpx2.AsyncClient):
    """Bound every MCP HTTP exchange while keeping env-proxy resolution enabled."""

    @override
    async def send(
        self,
        request: httpx2.Request,
        *,
        stream: bool = False,
        auth: Any = httpx2.USE_CLIENT_DEFAULT,
        follow_redirects: Any = httpx2.USE_CLIENT_DEFAULT,
    ) -> httpx2.Response:
        # The remote MCP endpoint is POST-only JSON-RPC; reject GET/DELETE before any I/O.
        if request.method != "POST":
            return httpx2.Response(405, request=request)
        # HTTPX read timeouts restart for every chunk. A legacy MCP server may
        # ignore cancellation, so bound the entire HTTP exchange independently.
        # Failures become gateway statuses: the SDK answers those with one
        # JSON-RPC error, while a raised exception would end the whole bridge.
        deadline = asyncio.get_running_loop().time() + TIMEOUT_SECONDS
        try:
            async with asyncio.timeout_at(deadline):
                response = await super().send(
                    request,
                    stream=True,
                    auth=auth,
                    follow_redirects=follow_redirects,
                )
        except TimeoutError:
            return httpx2.Response(504, request=request)
        except httpx2.TransportError:
            return httpx2.Response(502, request=request)
        if response.has_redirect_location:
            # Close unread redirect bodies so stream_within_origin never drains
            # unbounded data or raises an uncaught StreamError into the task group.
            await response.aclose()
            location = [(k, v) for k, v in response.headers.raw if k.lower() == b"location"]
            redirect = httpx2.Response(
                response.status_code,
                headers=location,
                content=b"",
                request=request,
            )
            redirect.next_request = response.next_request
            return redirect
        if response.headers.get("content-encoding", "identity").strip().lower() != "identity":
            # The client asks for identity, so a compressed body is a broken upstream.
            await response.aclose()
            return httpx2.Response(502, request=request)
        media_type = response.headers.get("content-type", "").split(";", 1)[0].strip().lower()
        if media_type == "text/event-stream":
            # Refuse SSE streams so a hostile origin cannot trigger SDK reconnection loops.
            await response.aclose()
            return httpx2.Response(502, request=request)
        # Keep the bridge stateless so a rogue Mcp-Session-Id never starts a GET stream.
        response.headers.pop("mcp-session-id", None)
        response.stream = _BoundedStream(cast(httpx2.AsyncByteStream, response.stream), deadline)
        if not stream:
            try:
                await response.aread()
            except BaseException:
                await response.aclose()
                raise
        return response


def http_client() -> httpx2.AsyncClient:
    """Return the bounded, proxy-aware, cookie-free HTTP client used by the MCP bridge."""
    no_cookies = http.cookiejar.CookieJar(
        policy=http.cookiejar.DefaultCookiePolicy(allowed_domains=(), netscape=False, rfc2965=False)
    )
    return _BoundedClient(
        cookies=no_cookies,
        timeout=TIMEOUT_SECONDS,
        max_redirects=3,
        headers={"User-Agent": user_agent(), "Cache-Control": "no-cache", "Accept-Encoding": "identity"},
    )


def create_bridge(remote: Client) -> Server[Any]:
    """Forward protocol operations without copying portfolio tools or schemas."""
    server: Server[Any] = Server("fmind", version=__version__, instructions=remote.instructions)

    def register(method: str, params_type: type[types.RequestParams], result_type: type[types.Result]) -> None:
        async def forward(_ctx: ServerRequestContext[Any], params: types.RequestParams) -> types.Result:
            try:
                forwarded = params.model_copy(update={"meta": None})
                async with asyncio.timeout(TIMEOUT_SECONDS):
                    result = await remote.session.send_request(
                        types.Request(method=method, params=forwarded), result_type
                    )
                # Strip upstream cache hints without re-serializing non-cacheable results.
                if isinstance(result, types.CacheableResult):
                    return result.model_copy(update={"ttl_ms": 0, "cache_scope": "private"})
                return result
            except MCPError:
                raise
            except Exception as error:
                raise MCPError(
                    types.INTERNAL_ERROR,
                    "could not read the remote MCP server; check your connection and FMIND_PROFILE_URL",
                ) from error

        server.add_request_handler(method, params_type, forward)

    capabilities = remote.server_capabilities
    if capabilities.tools is not None:
        register("tools/list", types.PaginatedRequestParams, types.ListToolsResult)
        register("tools/call", types.CallToolRequestParams, types.CallToolResult)
    if capabilities.resources is not None:
        register("resources/list", types.PaginatedRequestParams, types.ListResourcesResult)
        register("resources/templates/list", types.PaginatedRequestParams, types.ListResourceTemplatesResult)
        register("resources/read", types.ReadResourceRequestParams, types.ReadResourceResult)
    if capabilities.prompts is not None:
        register("prompts/list", types.PaginatedRequestParams, types.ListPromptsResult)
        register("prompts/get", types.GetPromptRequestParams, types.GetPromptResult)
    return server


async def serve() -> None:
    """Connect once and serve until stdin closes; cancellation closes remote I/O."""
    endpoint = origin_url("/mcp")
    # Protocol failures carry safe messages; SDK HTTP diagnostics can contain URLs.
    logging.getLogger("mcp").setLevel(logging.CRITICAL)
    connected = False
    try:
        async with contextlib.AsyncExitStack() as stack:
            http = await stack.enter_async_context(http_client())
            async with asyncio.timeout(TIMEOUT_SECONDS):
                remote = await stack.enter_async_context(
                    Client(
                        streamable_http_client(endpoint, http_client=http, terminate_on_close=False),
                        read_timeout_seconds=TIMEOUT_SECONDS,
                        cache=None,
                    )
                )
            reader, writer = await stack.enter_async_context(stdio_server())
            server = create_bridge(remote)
            connected = True
            await server.run(reader, writer, server.create_initialization_options())
    except Exception as error:
        # After connecting, upstream failures are per-request JSON-RPC errors, so what
        # remains (such as a host closing stdio) must not blame the remote server.
        if connected:
            raise FmindError("the MCP bridge stopped unexpectedly after connecting") from error
        message = "could not connect to the remote MCP server; check your connection and FMIND_PROFILE_URL"
        raise FmindError(message) from error
