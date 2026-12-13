"""Live-only fetching, website input validation, redirects, and transport failures."""

import contextlib
import email.message
import http.client
import http.server
import io
import json
import re
import threading
import urllib.error
import urllib.request
import urllib.response
from collections.abc import Callable, Generator
from typing import Any, override

import pytest

import fmind
from fmind import api
from tests.conftest import loopback_server

_REAL_OPENER_OPEN = urllib.request.OpenerDirector.open


class _Response(io.BytesIO):
    """What urlopen returns: a byte stream with headers."""

    msg = "OK"

    def __init__(self, body: bytes, headers: dict[str, str] | None = None) -> None:
        super().__init__(body)
        self.headers = headers or {}


@contextlib.contextmanager
def _loopback_server(
    handler: Callable[[http.server.BaseHTTPRequestHandler], None],
) -> Generator[str]:
    """Run a disposable loopback HTTP server exercising the real urllib opener."""

    class _Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self) -> None:
            handler(self)

        @override
        def log_message(self, format: str, *args: object) -> None:
            del format, args

    with loopback_server(_Handler) as base:
        yield base


@pytest.mark.usefixtures("offline")
def test_every_call_fetches_the_current_profile(document: dict[str, Any]) -> None:
    assert api.load_profile() == document
    document["experience"][0]["company"] = "Changed upstream"
    assert api.load_profile()["experience"][0]["company"] == "Changed upstream"


def test_environment_is_read_at_call_time(monkeypatch: pytest.MonkeyPatch, document: dict[str, Any]) -> None:
    calls: list[str] = []

    def download(url: str, accept: str = "application/json") -> bytes:
        calls.append(url)
        return b"# Article" if accept == "text/markdown" else json.dumps(document).encode()

    monkeypatch.setattr("fmind.api._download", download)
    monkeypatch.setenv("FMIND_PROFILE_URL", "http://127.0.0.1:8080/api/profile/?preview=1")
    api.load_profile()
    api.load_article("newer")
    monkeypatch.setenv("FMIND_PROFILE_URL", "https://example.test/api/profile")
    api.load_profile()
    assert calls == [
        "http://127.0.0.1:8080/api/profile/?preview=1",
        "http://127.0.0.1:8080/articles/newer.md",
        "https://example.test/api/profile",
    ]


@pytest.mark.parametrize(
    "payload",
    [
        b"<html>nope</html>",
        b"\xff",
        b"[" * 2000,  # unterminated
        # Balanced, under MAX_BYTES, and deep enough for the decoder's RecursionError.
        b"[" * 10**6 + b"]" * 10**6,
        b'{"metadata": NaN}',
        b'{"metadata": -Infinity}',
    ],
)
def test_rejects_invalid_json(payload: bytes) -> None:
    with pytest.raises(api.FmindError, match="did not return JSON"):
        api.parse_profile(payload)


@pytest.mark.parametrize("extra", [0, 1])
def test_bounds_the_nesting_that_json_output_forwards(document: dict[str, Any], extra: int) -> None:
    nested: list[Any] = []
    for _ in range(api.MAX_DEPTH - 2 + extra):
        nested = [nested]
    document["metadata"]["future"] = nested
    payload = json.dumps(document).encode()
    if extra:
        with pytest.raises(api.FmindError, match="nested over 32 levels"):
            api.parse_profile(payload)
    else:
        assert api.parse_profile(payload) == document


@pytest.mark.parametrize("number", ["1e999", "-1e999"])
@pytest.mark.parametrize("location", ["metadata", "nested"])
def test_rejects_overflowing_json_numbers(document: dict[str, Any], number: str, location: str) -> None:
    if location == "metadata":
        document["metadata"]["future"] = "NUMBER"
    else:
        document["future"] = [{"values": ["NUMBER"]}]
    payload = json.dumps(document).replace('"NUMBER"', number).encode()
    with pytest.raises(api.FmindError, match="non-finite number"):
        api.parse_profile(payload)


def test_accepts_finite_json_numbers(document: dict[str, Any]) -> None:
    document["future"] = [1.5, -1e308, 10**100]
    assert api.parse_profile(json.dumps(document).encode()) == document


@pytest.mark.parametrize("payload", [b"null", b"[]", b'{"metadata": {}}'])
def test_rejects_non_portfolio_documents(payload: bytes) -> None:
    with pytest.raises(api.FmindError, match="portfolio document"):
        api.parse_profile(payload)


@pytest.mark.parametrize(
    ("section", "value"),
    [
        ("metadata", {"name": []}),
        ("biography", [None]),
        ("experience", [{"company": "Example"}]),
        ("experience", "wrong shape"),
        ("expertise", [None]),
        ("services", None),
    ],
)
def test_rejects_malformed_sections(document: dict[str, Any], section: str, value: object) -> None:
    document[section] = value
    with pytest.raises(api.FmindError, match=f"profile.{section}"):
        api.parse_profile(json.dumps(document).encode())


@pytest.mark.parametrize(
    ("section", "key", "value"),
    [
        ("experience", "tags", [None]),
        ("certifications", "active", "false"),
        ("certifications", "url", None),
        ("leadership", "url", 42),
        ("specializations", "url", "\x1b]52;c;payload\x07"),
        ("articles", "reading_minutes", True),
        ("articles", "date", 2026),
    ],
)
def test_rejects_invalid_nested_values(document: dict[str, Any], section: str, key: str, value: object) -> None:
    document[section][0][key] = value
    with pytest.raises(api.FmindError):
        api.parse_profile(json.dumps(document).encode())


def test_optional_thesis_links_are_validated(document: dict[str, Any]) -> None:
    document["thesis"]["links"] = [{"label": "Missing URL"}]
    with pytest.raises(api.FmindError, match=r"thesis\.links"):
        api.parse_profile(json.dumps(document).encode())
    document["thesis"]["links"] = None
    assert api.parse_profile(json.dumps(document).encode()) == document
    del document["thesis"]["links"]
    document["future_section"] = {"new": "content"}
    assert api.parse_profile(json.dumps(document).encode()) == document


def test_optional_project_repo_is_validated(document: dict[str, Any]) -> None:
    document["open_source"][0]["repo"] = 42
    with pytest.raises(api.FmindError, match=r"open_source\[0\]\.repo"):
        api.parse_profile(json.dumps(document).encode())
    document["open_source"][0]["repo"] = "https://code.example.test/\x1b[2J"
    with pytest.raises(api.FmindError, match=r"terminal control characters at profile\.open_source\[0\]\.repo"):
        api.parse_profile(json.dumps(document).encode())
    document["open_source"][0]["repo"] = None
    assert api.parse_profile(json.dumps(document).encode()) == document
    document["open_source"][0]["repo"] = "https://code.example.test/repo"
    assert api.parse_profile(json.dumps(document).encode()) == document


def test_empty_sections_are_valid(document: dict[str, Any]) -> None:
    for key, value in document.items():
        if isinstance(value, list):
            document[key] = []
    assert api.parse_profile(json.dumps(document).encode()) == document


@pytest.mark.parametrize(
    "url",
    [
        "file:///etc/passwd",
        "https://",
        "http://[bad",
        "http://example.test:bad/api/profile",
        "http://example.test:99999/api/profile",
        "http://example.test/a b",
        "http://example.test/\nprofile",
        "http://example.test/\x00profile",
        "http://example.test/\x7fprofile",
        "http://example.test/\x9bprofile",
        "http://example.test/\rprofile",
        "https://user@example.test/profile",
        "https://:secret@example.test/profile",  # betterleaks:allow (synthetic credential)
        "https://user:secret@example.test/profile",  # betterleaks:allow (synthetic credential)
    ],
)
def test_rejects_invalid_http_urls(monkeypatch: pytest.MonkeyPatch, url: str) -> None:
    monkeypatch.setattr("fmind.api._profile_url", lambda: url)
    with pytest.raises(api.FmindError, match="http") as error:
        api.load_profile()
    assert "secret" not in str(error.value)


def test_article_url_follows_the_profile_origin(monkeypatch: pytest.MonkeyPatch) -> None:
    assert api.article_url("a-slug") == "https://www.fmind.dev/articles/a-slug.md"
    monkeypatch.setenv("FMIND_PROFILE_URL", "http://127.0.0.1:8080/api/profile")
    assert api.article_url("a-slug") == "http://127.0.0.1:8080/articles/a-slug.md"


@pytest.mark.parametrize("slug", ["../../etc/passwd", "a/b", "Upper", "", "a--b", "-lead", "trail-"])
def test_article_url_rejects_anything_that_is_not_a_slug(slug: str) -> None:
    with pytest.raises(api.FmindError, match="not an article slug"):
        api.article_url(slug)


def test_article_fetches_every_time(monkeypatch: pytest.MonkeyPatch) -> None:
    responses = iter([b"# First", b"# Updated"])
    monkeypatch.setattr("fmind.api._download", lambda *_args: next(responses))
    assert api.load_article("newer") == "# First"
    assert api.load_article("newer") == "# Updated"


@pytest.mark.parametrize("payload", [b"<!doctype html><p>404", b"  \n<html>404", b"", b"  "])
def test_article_rejects_empty_or_html_responses(monkeypatch: pytest.MonkeyPatch, payload: bytes) -> None:
    monkeypatch.setattr("fmind.api._download", lambda *_args: payload)
    with pytest.raises(api.FmindError, match="did not return Markdown"):
        api.load_article("newer")


def test_article_requires_utf8(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setattr("fmind.api._download", lambda *_args: b"\xff")
    with pytest.raises(api.FmindError, match="UTF-8"):
        api.load_article("newer")


def test_package_getattr_exposes_version_and_rejects_unknown(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delattr(fmind, "__version__", raising=False)
    assert isinstance(fmind.__version__, str)
    missing = "nonexistent"
    with pytest.raises(AttributeError, match="no attribute"):
        getattr(fmind, missing)


def test_transport_revalidates_http_caches_and_bounds_reads(monkeypatch: pytest.MonkeyPatch) -> None:
    reads = 0

    class TrackedResponse(_Response):
        @override
        def read1(self, size: int | None = -1, /) -> bytes:
            nonlocal reads
            reads += 1
            return super().read1(size)

    def open_url(request: Any, *, timeout: float) -> TrackedResponse:
        assert request.get_header("Cache-control") == "no-cache"
        assert request.get_header("Accept") == "text/markdown"
        assert request.get_header("User-agent").startswith("fmind/")
        assert 0 < timeout <= 15.0
        return TrackedResponse(b"# Article", {"Content-Length": "9"})

    monkeypatch.setattr("fmind.api._open", open_url)
    monkeypatch.setattr(api, "MAX_BYTES", 9)
    assert api.load_article("newer") == "# Article"
    assert reads >= 1
    monkeypatch.setattr("fmind.api._open", lambda *_args, **_kwargs: TrackedResponse(b"# Article"))
    assert api.load_article("newer") == "# Article"

    reads = 0
    monkeypatch.setattr(api, "MAX_BYTES", 8)
    monkeypatch.setattr("fmind.api._open", open_url)
    with pytest.raises(api.FmindError, match="more than 8 bytes"):
        api.load_article("newer")
    assert reads == 0, "oversized Content-Length is rejected before reading the body"
    monkeypatch.setattr("fmind.api._open", lambda *_args, **_kwargs: TrackedResponse(b"# Article"))
    with pytest.raises(api.FmindError, match="more than 8 bytes"):
        api.load_article("newer")


def test_loopback_redirects_follow_safe_targets_and_reject_unsafe(
    monkeypatch: pytest.MonkeyPatch, document: dict[str, Any]
) -> None:
    seen_headers: list[tuple[str, str | None, str | None]] = []
    body_bytes = json.dumps(document).encode()

    def handle(req: http.server.BaseHTTPRequestHandler) -> None:
        seen_headers.append((req.path, req.headers.get("Cache-Control"), req.headers.get("Accept")))
        if req.path == "/api/profile":
            req.send_response(302)
            req.send_header("Location", "/v2/profile")
            req.send_header("Content-Length", "0")
            req.end_headers()
        elif req.path == "/v2/profile":
            req.send_response(200)
            req.send_header("Content-Type", "application/json")
            req.send_header("Content-Length", str(len(body_bytes)))
            req.end_headers()
            req.wfile.write(body_bytes)
        elif req.path == "/unsafe-file":
            req.send_response(302)
            req.send_header("Location", "file:///etc/passwd")
            req.end_headers()
        elif req.path == "/unsafe-ftp":
            req.send_response(302)
            req.send_header("Location", "ftp://example.test/profile")
            req.end_headers()
        elif req.path == "/unsafe-cred":
            req.send_response(302)
            req.send_header(
                "Location",
                "https://user:secret@example.test/profile",  # betterleaks:allow (synthetic credential)
            )
            req.end_headers()
        elif req.path == "/unsafe-malformed":
            req.send_response(302)
            req.send_header("Location", "http://[bad/api/profile")
            req.end_headers()
        elif req.path.startswith("/hop/"):
            hop = int(req.path.removeprefix("/hop/"))
            req.send_response(302)
            req.send_header("Location", f"/hop/{hop + 1}")
            req.send_header("Content-Length", "0")
            req.end_headers()
        elif req.path == "/loop":
            req.send_response(302)
            req.send_header("Location", "/loop")
            req.send_header("Content-Length", "0")
            req.end_headers()
        elif req.path in {"/cycle-a", "/cycle-b"}:
            req.send_response(302)
            req.send_header("Location", "/cycle-b" if req.path == "/cycle-a" else "/cycle-a")
            req.send_header("Content-Length", "0")
            req.end_headers()

    monkeypatch.setattr(urllib.request.OpenerDirector, "open", _REAL_OPENER_OPEN)
    with _loopback_server(handle) as base:
        monkeypatch.setenv("FMIND_PROFILE_URL", f"{base}/api/profile")
        assert api.load_profile() == document
        assert seen_headers == [
            ("/api/profile", "no-cache", "application/json"),
            ("/v2/profile", "no-cache", "application/json"),
        ]
        for path, pattern in (
            ("/unsafe-file", "HTTP 302"),
            ("/unsafe-ftp", "unsafe URL"),
            ("/unsafe-cred", "unsafe URL"),
            ("/unsafe-malformed", "unsafe URL"),
        ):
            monkeypatch.setenv("FMIND_PROFILE_URL", f"{base}{path}")
            with pytest.raises(api.FmindError, match=pattern) as caught:
                api.load_profile()
            assert "secret" not in str(caught.value)

        seen_headers.clear()
        monkeypatch.setenv("FMIND_PROFILE_URL", f"{base}/hop/0")
        with pytest.raises(api.FmindError, match="HTTP 302"):
            api.load_profile()
        assert len(seen_headers) == 4, "redirects must cap at 3 hops after the initial request"

        seen_headers.clear()
        monkeypatch.setenv("FMIND_PROFILE_URL", f"{base}/loop")
        with pytest.raises(api.FmindError, match="HTTP 302"):
            api.load_profile()
        assert len(seen_headers) == 2, "self-loop must stop on the first repeated redirect"

        seen_headers.clear()
        monkeypatch.setenv("FMIND_PROFILE_URL", f"{base}/cycle-a")
        with pytest.raises(api.FmindError, match="HTTP 302"):
            api.load_profile()
        assert len(seen_headers) == 3, "2-URL redirect cycle must stop on the first repeated target"


@pytest.mark.parametrize("status", [301, 302, 303, 307, 308])
def test_opener_blocks_https_downgrade_strips_auth_and_skips_redirect_body_drain(
    monkeypatch: pytest.MonkeyPatch, document: dict[str, Any], status: int
) -> None:
    """Exercise the real urllib opener wired in fmind.api end-to-end across HTTPS redirects."""

    class _UntouchedBody(_Response):
        @override
        def read(self, _size: int | None = -1, /) -> bytes:
            raise AssertionError("redirect body must not be drained into memory")

    real_request = urllib.request.Request
    sent_requests: list[urllib.request.Request] = []
    redirect_fps: list[_Response] = []
    profile_bytes = json.dumps(document).encode()
    next_location = "https://www.example.test/profile"

    def request_with_auth(url: str, *args: Any, **kwargs: Any) -> urllib.request.Request:
        req = real_request(url, *args, **kwargs)
        req.add_header("Authorization", "Bearer synthetic")
        req.add_header("Proxy-Authorization", "Basic synthetic")
        req.add_unredirected_header("Cookie", "session=synthetic")
        return req

    def fake_https_open(_self: object, req: urllib.request.Request) -> urllib.response.addinfourl:
        sent_requests.append(req)
        if req.full_url == "https://example.test/api/profile":
            hdrs = http.client.HTTPMessage()
            hdrs["Location"] = next_location
            fp = _UntouchedBody(b"x" * 1024)
            redirect_fps.append(fp)
            return urllib.response.addinfourl(fp, hdrs, req.full_url, code=status)
        hdrs = http.client.HTTPMessage()
        hdrs["Content-Length"] = str(len(profile_bytes))
        return urllib.response.addinfourl(_Response(profile_bytes), hdrs, req.full_url, code=200)

    monkeypatch.setattr(urllib.request.OpenerDirector, "open", _REAL_OPENER_OPEN)
    monkeypatch.setattr(urllib.request.HTTPSHandler, "https_open", fake_https_open)
    monkeypatch.setattr(urllib.request, "Request", request_with_auth)
    monkeypatch.setenv("FMIND_PROFILE_URL", "https://example.test/api/profile")

    assert api.load_profile() == document
    assert redirect_fps[-1].closed
    assert len(sent_requests) == 2
    assert sent_requests[1].full_url == "https://www.example.test/profile"
    assert sent_requests[1].get_header("Accept") == "application/json"
    for secret_header in ("Authorization", "Proxy-authorization", "Cookie"):
        assert sent_requests[1].get_header(secret_header) is None

    next_location = "http://www.example.test/profile"
    with pytest.raises(api.FmindError, match="HTTPS to plain HTTP"):
        api.load_profile()
    assert redirect_fps[-1].closed

    next_location = "http://[bad/api/profile"
    with pytest.raises(api.FmindError, match="unsafe URL"):
        api.load_profile()
    assert redirect_fps[-1].closed


@pytest.mark.parametrize(
    ("error", "expected"),
    [
        (
            urllib.error.HTTPError(
                "https://example.test", 503, "maintenance", email.message.Message(), _Response(b"err")
            ),
            "HTTP 503",
        ),
        (urllib.error.URLError("private transport detail"), "could not read the website"),
        (urllib.error.URLError(TimeoutError("private connect timeout")), "timed out"),
        (TimeoutError("private timeout detail"), "timed out"),
        (http.client.IncompleteRead(b"private partial body"), "could not read the website"),
        (ValueError("private malformed URL detail"), "could not read the website"),
    ],
)
def test_transport_errors_are_safe_keep_the_cause_and_close_http_error(
    monkeypatch: pytest.MonkeyPatch, error: Exception, expected: str
) -> None:
    def fail(*_args: object, **_kwargs: object) -> bytes:
        raise error

    monkeypatch.setattr("fmind.api._open", fail)
    with pytest.raises(api.FmindError, match=expected) as caught:
        api.load_profile()
    assert caught.value.__cause__ is error
    assert "private" not in str(caught.value)
    if isinstance(error, urllib.error.HTTPError):
        assert error.fp is not None
        assert error.fp.closed


@pytest.mark.parametrize("blocked_phase", ["open", "body"])
def test_total_deadline_bounds_blocking_io(monkeypatch: pytest.MonkeyPatch, blocked_phase: str) -> None:
    entered = threading.Event()
    release = threading.Event()
    closed = threading.Event()

    class Response(_Response):
        @override
        def read1(self, size: int | None = -1, /) -> bytes:
            if blocked_phase == "body":
                entered.set()
                release.wait(5)
            return super().read1(size)

        @override
        def close(self) -> None:
            super().close()
            closed.set()

    def open_url(*_args: object, **_kwargs: object) -> Response:
        if blocked_phase == "open":
            entered.set()
            release.wait(5)
        return Response(b"# Article")

    real_thread = threading.Thread

    class _SyncThread(real_thread):
        @override
        def start(self) -> None:
            super().start()
            assert entered.wait(5), "the worker must reach the blocked I/O phase"

    monkeypatch.setattr("fmind.api._open", open_url)
    monkeypatch.setattr(api.threading, "Thread", _SyncThread)
    monkeypatch.setattr(api, "TIMEOUT_SECONDS", 0.05)
    try:
        with pytest.raises(api.FmindError, match="timed out"):
            api.load_article("newer")
        assert entered.is_set(), "the worker must reach the blocked I/O phase"
        assert not closed.is_set(), "the caller returned before blocked I/O completed"
    finally:
        release.set()
        assert closed.wait(5), "the worker must close the response once blocking I/O returns"


def test_expired_worker_does_not_start_network_io(monkeypatch: pytest.MonkeyPatch) -> None:
    main_thread = threading.current_thread()
    monkeypatch.setattr(api, "TIMEOUT_SECONDS", 1.0)
    monkeypatch.setattr(api.time, "monotonic", lambda: 0.0 if threading.current_thread() is main_thread else 2.0)
    with pytest.raises(api.FmindError, match="timed out") as caught:
        api.load_article("newer")
    assert isinstance(caught.value.__cause__, TimeoutError)


def test_download_stops_a_progressing_body_at_deadline(monkeypatch: pytest.MonkeyPatch) -> None:
    now = 0.0
    main_thread = threading.current_thread()

    class SlowResponse(_Response):
        @override
        def read1(self, _size: int | None = -1, /) -> bytes:
            nonlocal now
            now += 0.4
            return super().read1(1)

    response = SlowResponse(b"a slowly progressing response")
    monkeypatch.setattr("fmind.api._open", lambda *_args, **_kwargs: response)
    monkeypatch.setattr(api, "TIMEOUT_SECONDS", 1.0)
    monkeypatch.setattr(api.time, "monotonic", lambda: 0.0 if threading.current_thread() is main_thread else now)
    with pytest.raises(api.FmindError, match="timed out") as caught:
        api.load_article("newer")
    assert isinstance(caught.value.__cause__, TimeoutError)
    assert response.closed


@pytest.mark.parametrize("length", ["4", "20", "invalid", "-1"])
def test_transport_rejects_incomplete_documents(monkeypatch: pytest.MonkeyPatch, length: str) -> None:
    response = _Response(b"# Partial", {"Content-Length": length})
    monkeypatch.setattr("fmind.api._open", lambda *_args, **_kwargs: response)
    with pytest.raises(api.FmindError, match="could not read the website"):
        api.load_article("example")


@pytest.mark.parametrize(
    "control",
    ["\x1b[2J", "\x1b]52;c;payload\x07", "\x9b2J", "\x00", "a\rb", "end\r", "\u202e", "\u2066", "\u061c"],
)
def test_rejects_terminal_controls_and_bare_cr(
    monkeypatch: pytest.MonkeyPatch, document: dict[str, Any], control: str
) -> None:
    document["metadata"]["name"] = f"Example {control}"
    with pytest.raises(api.FmindError, match="terminal control characters"):
        api.parse_profile(json.dumps(document).encode())
    monkeypatch.setattr("fmind.api._download", lambda *_args: f"# Article\n{control}".encode())
    with pytest.raises(api.FmindError, match="terminal control characters"):
        api.load_article("newer")


def test_accepts_crlf_line_endings(monkeypatch: pytest.MonkeyPatch, document: dict[str, Any]) -> None:
    document["biography"] = ["Line 1\r\nLine 2"]
    assert api.parse_profile(json.dumps(document).encode()) == document
    monkeypatch.setattr("fmind.api._download", lambda *_args: b"# Title\r\n\r\nBody\r\n")
    assert api.load_article("newer") == "# Title\r\n\r\nBody\r\n"


@pytest.mark.parametrize("location", ["name", "extra-value", "extra-key", "nested"])
@pytest.mark.parametrize("codepoint", [0xD800, 0xDFFF], ids=["high-surrogate", "low-surrogate"])
def test_rejects_invalid_unicode_everywhere(document: dict[str, Any], location: str, codepoint: int) -> None:
    surrogate = chr(codepoint)
    if location == "name":
        document["metadata"]["name"] = surrogate
    elif location == "extra-value":
        document["metadata"]["future"] = surrogate
    elif location == "extra-key":
        document["metadata"][surrogate] = "future"
    else:
        document["future"] = [{"values": [surrogate]}]
    with pytest.raises(api.FmindError, match="invalid Unicode") as caught:
        api.parse_profile(json.dumps(document).encode())
    assert isinstance(caught.value.__cause__, UnicodeEncodeError)


def test_accepts_valid_surrogate_pairs(document: dict[str, Any]) -> None:
    document["metadata"]["name"] = "Example 🐍"
    assert api.parse_profile(json.dumps(document).encode()) == document


def test_news_follows_the_profile_origin(monkeypatch: pytest.MonkeyPatch, news_archive: dict[str, Any]) -> None:
    calls: list[tuple[str, str]] = []

    def download(url: str, accept: str = "application/json") -> bytes:
        calls.append((url, accept))
        return json.dumps(news_archive).encode()

    monkeypatch.setattr("fmind.api._download", download)
    assert api.load_news() == news_archive
    monkeypatch.setenv("FMIND_PROFILE_URL", "http://127.0.0.1:8080/api/profile?preview=1")
    api.load_news()
    assert calls == [
        ("https://www.fmind.dev/api/news", "application/json"),
        ("http://127.0.0.1:8080/api/news", "application/json"),
    ]


@pytest.mark.parametrize(
    ("change", "location"),
    [
        (lambda archive: archive.pop("editions"), "news.editions"),
        (lambda archive: archive["editions"][1].pop("slug"), "news.editions[1].slug"),
        (lambda archive: archive["editions"][0]["items"][1].update(url=None), "news.editions[0].items[1].url"),
    ],
)
def test_news_rejects_malformed_archives(
    monkeypatch: pytest.MonkeyPatch, news_archive: dict[str, Any], change: Any, location: str
) -> None:
    change(news_archive)
    monkeypatch.setattr("fmind.api._download", lambda _url, _accept="": json.dumps(news_archive).encode())
    with pytest.raises(api.FmindError) as caught:
        api.load_news()
    assert str(caught.value) == f"the news endpoint returned an invalid news archive at {location}"


@pytest.mark.parametrize(
    ("payload", "message"),
    [
        (b"<html>nope</html>", "the news endpoint did not return JSON"),
        (b"[]", "the news endpoint returned an invalid news archive at news"),
        (b'{"url": "u", "editions": [], "x": 1e999}', "the news endpoint returned a non-finite number"),
        (b'{"url": "\\ud800", "editions": []}', "the news endpoint returned invalid Unicode"),
        (b'{"url": "\\u009b2J", "editions": []}', "terminal control characters at news.url"),
    ],
)
def test_news_applies_the_profile_safety_checks(monkeypatch: pytest.MonkeyPatch, payload: bytes, message: str) -> None:
    monkeypatch.setattr("fmind.api._download", lambda _url, _accept="": payload)
    with pytest.raises(api.FmindError, match=re.escape(message)):
        api.load_news()
