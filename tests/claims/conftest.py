"""Black-box claim fixtures: loopback HTTP site, MCP upstream, CLI runners, and boundary guards."""

import json
import os
import socket
import subprocess
import sys
import threading
import time
from collections.abc import Callable, Iterator
from dataclasses import dataclass, field
from http.server import BaseHTTPRequestHandler
from typing import Any, override
from urllib.parse import urlparse

import pytest
import uvicorn

from tests.conftest import ENV_STRIP, MARKDOWN, loopback_server
from tests.mcp_upstream import upstream


@pytest.fixture(autouse=True)
def no_network() -> None:
    """Keep pytest-socket as the offline guard in claims without injecting monkeypatch into every claim item."""


@dataclass
class SiteFixture:
    """Mutable synthetic website served over loopback HTTP for black-box CLI runs."""

    profile: dict[str, Any]
    news: dict[str, Any]
    articles: dict[str, str]
    base_url: str
    redirects: dict[str, str] = field(default_factory=dict)
    status_overrides: dict[str, int] = field(default_factory=dict)
    content_length_overrides: dict[str, int] = field(default_factory=dict)
    raw_overrides: dict[str, bytes] = field(default_factory=dict)

    @property
    def profile_url(self) -> str:
        return f"{self.base_url}/api/profile"


@pytest.fixture(scope="module")
def closed_profile_url() -> Iterator[str]:
    """Reserve an ephemeral loopback port without listening so connection attempts deterministically fail."""
    sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    try:
        sock.bind(("127.0.0.1", 0))
        port = int(sock.getsockname()[1])
    except BaseException:
        sock.close()
        raise
    try:
        yield f"http://127.0.0.1:{port}/api/profile"
    finally:
        sock.close()


def _make_handler(site: SiteFixture) -> type[BaseHTTPRequestHandler]:
    class Handler(BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            path = urlparse(self.path).path
            if path in site.redirects:
                self.send_response(302)
                self.send_header("Location", site.redirects[path])
                self.send_header("Content-Length", "0")
                self.end_headers()
                return
            if path in site.status_overrides:
                self._send(site.status_overrides[path], "text/plain; charset=utf-8", b"error\n")
                return
            if path in site.content_length_overrides:
                self.send_response(200)
                self.send_header("Content-Type", "application/json; charset=utf-8")
                self.send_header("Content-Length", str(site.content_length_overrides[path]))
                self.end_headers()
                return
            if path in site.raw_overrides:
                content_type = (
                    "text/markdown; charset=utf-8"
                    if path.startswith("/articles/")
                    else "application/json; charset=utf-8"
                )
                self._send(200, content_type, site.raw_overrides[path])
                return
            if path == "/api/profile":
                self._send(200, "application/json; charset=utf-8", json.dumps(site.profile).encode("utf-8"))
                return
            if path == "/api/news":
                self._send(200, "application/json; charset=utf-8", json.dumps(site.news).encode("utf-8"))
                return
            if path.startswith("/articles/") and path.endswith(".md"):
                slug = path.removeprefix("/articles/").removesuffix(".md")
                if slug in site.articles:
                    self._send(200, "text/markdown; charset=utf-8", site.articles[slug].encode("utf-8"))
                    return
            self._send(404, "text/plain; charset=utf-8", b"not found\n")

        def _send(self, status: int, content_type: str, body: bytes) -> None:
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        @override
        def log_message(self, format: str, *args: object) -> None:
            del format, args

    return Handler


@pytest.fixture
def site_server(document: dict[str, Any], news_archive: dict[str, Any]) -> Iterator[SiteFixture]:
    """Serve synthetic profile, news, and article documents over loopback HTTP."""
    site = SiteFixture(
        profile=document,
        news=news_archive,
        articles={"newer": MARKDOWN, "older": "# Older\n\nOlder body.\n"},
        base_url="",
    )
    with loopback_server(_make_handler(site)) as base_url:
        site.base_url = base_url
        yield site


type RunCLI = Callable[..., subprocess.CompletedProcess[str]]


def _run_subprocess(
    *args: str,
    profile_url: str,
    env_overrides: dict[str, str] | None = None,
) -> subprocess.CompletedProcess[str]:
    env = {k: v for k, v in os.environ.items() if k not in ENV_STRIP}
    env["FMIND_PROFILE_URL"] = profile_url
    env["COLUMNS"] = "120"
    env["TZ"] = "UTC"
    if env_overrides:
        env.update(env_overrides)
    return subprocess.run(
        [sys.executable, "-W", "error", "-m", "fmind", *args],
        env=env,
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        timeout=15,
        check=False,
    )


@pytest.fixture
def invoke_cli(closed_profile_url: str) -> RunCLI:
    """Invoke the real `fmind` subprocess offline with `FMIND_PROFILE_URL` pointed at a closed loopback port."""

    def _run(
        *args: str,
        env_overrides: dict[str, str] | None = None,
        profile_url: str | None = None,
    ) -> subprocess.CompletedProcess[str]:
        return _run_subprocess(
            *args,
            profile_url=closed_profile_url if profile_url is None else profile_url,
            env_overrides=env_overrides,
        )

    return _run


@pytest.fixture
def run_cli(site_server: SiteFixture) -> RunCLI:
    """Invoke the real `fmind` subprocess against the loopback site."""

    def _run(
        *args: str,
        env_overrides: dict[str, str] | None = None,
        profile_url: str | None = None,
    ) -> subprocess.CompletedProcess[str]:
        return _run_subprocess(
            *args,
            profile_url=site_server.profile_url if profile_url is None else profile_url,
            env_overrides=env_overrides,
        )

    return _run


@pytest.fixture(scope="module")
def mcp_profile_url() -> Iterator[str]:
    """Serve the synthetic Streamable HTTP MCP upstream on a real loopback socket."""
    http_app = upstream().streamable_http_app(stateless_http=True, json_response=True)
    sock = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    try:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        sock.bind(("127.0.0.1", 0))
        sock.listen(16)
        port = int(sock.getsockname()[1])

        config = uvicorn.Config(
            http_app,
            host="127.0.0.1",
            port=port,
            log_level="error",
            access_log=False,
            timeout_graceful_shutdown=1,
        )
        server = uvicorn.Server(config)
        thread = threading.Thread(target=server.run, kwargs={"sockets": [sock]}, daemon=True)
        thread.start()
    except BaseException:
        sock.close()
        raise

    deadline = time.monotonic() + 10.0
    while not server.started:
        if not thread.is_alive():
            sock.close()
            raise RuntimeError("loopback MCP upstream exited before startup")
        if time.monotonic() >= deadline:
            server.should_exit = True
            thread.join(timeout=3)
            if thread.is_alive():
                server.force_exit = True
                thread.join(timeout=2)
            sock.close()
            raise RuntimeError("loopback MCP upstream timed out waiting for startup")
        time.sleep(0.02)

    try:
        yield f"http://127.0.0.1:{port}/api/profile"
    finally:
        server.should_exit = True
        thread.join(timeout=3)
        if thread.is_alive():
            server.force_exit = True
            thread.join(timeout=2)
        sock.close()
        assert not thread.is_alive(), "loopback MCP upstream thread did not stop cleanly"
