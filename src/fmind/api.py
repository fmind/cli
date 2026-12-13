"""Fetch and validate the live documents published by www.fmind.dev."""

import functools
import http.client
import json
import math
import os
import queue
import re
import threading
import time
import types
import urllib.error
import urllib.parse
import urllib.request
from typing import IO, Any, cast, get_args, get_origin, get_type_hints, is_typeddict, override

from fmind.models import NewsArchive, Profile

__all__ = [
    "CONTROL_PATTERN",
    "MAX_BYTES",
    "MAX_DEPTH",
    "NEWS_PATH",
    "PROFILE_URL",
    "SLUG_PATTERN",
    "TIMEOUT_SECONDS",
    "FmindError",
    "article_url",
    "load_article",
    "load_news",
    "load_profile",
    "origin_url",
    "parse_profile",
    "user_agent",
]

PROFILE_URL = "https://www.fmind.dev/api/profile"
NEWS_PATH = "/api/news"
TIMEOUT_SECONDS = 15.0
# Bound memory use even when the origin serves an unexpected document.
MAX_BYTES = 8 * 1024 * 1024
# `--json` re-indents forwarded fields, so output grows quadratically with nesting.
MAX_DEPTH = 32
# Slugs reach a URL, so only the shape the site actually mints is accepted.
SLUG_PATTERN = re.compile(r"[a-z0-9]+(?:-[a-z0-9]+)*\Z")
# Keep tabs, LF, and CRLF, but never let website text issue terminal commands, bare CR overwrites, or bidi spoofing.
CONTROL_PATTERN = re.compile(
    r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f\u061c\u200e\u200f\u202a-\u202e\u2066-\u2069]|\r(?!\n)"
)
_SENSITIVE_REDIRECT_HEADERS = frozenset({"authorization", "proxy-authorization", "cookie"})


def user_agent() -> str:
    """Return the HTTP User-Agent string without importing package metadata at module import time."""
    from fmind import __version__

    return f"fmind/{__version__} (+https://github.com/fmind/cli)"


class FmindError(RuntimeError):
    """A document could not be obtained, or was not the document that was asked for."""


def _http_url(url: str) -> urllib.parse.SplitResult:
    """Reject malformed endpoints before urllib can expose a raw exception."""
    try:
        parts = urllib.parse.urlsplit(url)
        if (
            parts.scheme not in {"http", "https"}
            or not parts.hostname
            or parts.username is not None
            or parts.password is not None
            or CONTROL_PATTERN.search(url)
            or any(char.isspace() for char in url)
        ):
            raise ValueError("invalid endpoint")
        _ = parts.port  # accessing the port validates its syntax and range
    except ValueError as error:
        raise FmindError("FMIND_PROFILE_URL must be a valid http(s) URL without credentials") from error
    return parts


def article_url(slug: str) -> str:
    """Return the Markdown source URL of an article, on the same origin as the profile."""
    if not SLUG_PATTERN.match(slug):
        msg = f"not an article slug: {slug!r}"
        raise FmindError(msg)
    return origin_url(f"/articles/{slug}.md")


def _profile_url() -> str:
    """Return the configured profile endpoint, read at call time."""
    return os.environ.get("FMIND_PROFILE_URL", PROFILE_URL)


def origin_url(path: str) -> str:
    """Resolve a website endpoint on the configured profile origin."""
    parts = _http_url(_profile_url())
    return urllib.parse.urlunsplit((parts.scheme, parts.netloc, path, "", ""))


class _NoDrain:
    """Prevent stdlib redirect handling from draining an unbounded redirect body into memory."""

    def __init__(self, fp: IO[bytes]) -> None:
        self._fp = fp

    def read(self, _size: int = -1) -> bytes:
        return b""

    def close(self) -> None:
        self._fp.close()


class _RedirectHandler(urllib.request.HTTPRedirectHandler):
    """Allow only safe HTTP(S) redirects without credentials, HTTPS downgrades, or body drains."""

    max_redirections = 3
    max_repeats = 1

    @override
    def http_error_302(
        self,
        req: urllib.request.Request,
        fp: IO[bytes],
        code: int,
        msg: str,
        headers: http.client.HTTPMessage,
    ) -> IO[bytes] | None:
        raw = headers["location"] if "location" in headers else headers.get("uri")
        if raw is not None:
            try:
                urllib.parse.urlparse(raw)
            except ValueError as error:
                fp.close()
                raise FmindError("the website redirected to an unsafe URL") from error
        return super().http_error_302(req, _NoDrain(fp), code, msg, headers)  # ty: ignore[invalid-argument-type]

    http_error_301 = http_error_303 = http_error_307 = http_error_308 = http_error_302

    @override
    def redirect_request(
        self,
        req: urllib.request.Request,
        fp: IO[bytes],
        code: int,
        msg: str,
        headers: http.client.HTTPMessage,
        newurl: str,
    ) -> urllib.request.Request | None:
        source = _http_url(req.full_url)
        try:
            target = _http_url(newurl)
        except FmindError as error:
            fp.close()
            raise FmindError("the website redirected to an unsafe URL") from error
        if source.scheme == "https" and target.scheme != "https":
            fp.close()
            raise FmindError("the website redirected from HTTPS to plain HTTP")
        redirected = super().redirect_request(req, fp, code, msg, headers, newurl)
        for header_map in (getattr(redirected, "headers", {}), getattr(redirected, "unredirected_hdrs", {})):
            for key in [k for k in header_map if k.lower() in _SENSITIVE_REDIRECT_HEADERS]:
                del header_map[key]
        return redirected


def _open(request: urllib.request.Request, *, timeout: float) -> Any:
    """Open a request with a fresh opener so proxy environment changes apply at call time."""
    return urllib.request.build_opener(_RedirectHandler()).open(request, timeout=timeout)


def _read_bounded(response: Any, expected: int | None, deadline: float) -> bytes:
    """Read a response body within `MAX_BYTES` and `deadline`, stopping slowloris trickles."""
    payload = bytearray()
    while len(payload) <= MAX_BYTES:
        if time.monotonic() >= deadline:
            raise TimeoutError("website request deadline exceeded")
        chunk = response.read1(min(64 * 1024, MAX_BYTES + 1 - len(payload)))
        if not chunk:
            break
        payload.extend(chunk)
    if len(payload) > MAX_BYTES:
        raise FmindError(f"the website returned more than {MAX_BYTES} bytes")
    if expected is not None and len(payload) != expected:
        raise http.client.IncompleteRead(bytes(payload))
    return bytes(payload)


def _download(url: str, accept: str = "application/json") -> bytes:
    """Fetch a document within a wall-clock deadline, including DNS and headers."""
    _http_url(url)
    deadline = time.monotonic() + TIMEOUT_SECONDS
    result: queue.Queue[bytes | Exception] = queue.Queue(maxsize=1)

    def fetch() -> None:
        try:
            result.put(_fetch(url, accept, deadline))
        except Exception as error:  # noqa: BLE001
            result.put(error)

    # DNS and urllib's header reads cannot be cancelled portably. A daemon does
    # not hold the CLI open after the deadline; body reads stop cooperatively.
    threading.Thread(target=fetch, daemon=True).start()
    try:
        outcome = result.get(timeout=max(0.0, deadline - time.monotonic()))
    except queue.Empty as error:
        raise FmindError("the website request timed out; check your connection and FMIND_PROFILE_URL") from error
    if isinstance(outcome, Exception):
        raise outcome
    return outcome


def _fetch(url: str, accept: str, deadline: float) -> bytes:
    """Perform bounded I/O; never print or mutate caller state from the worker."""
    # Ask intermediary HTTP caches to revalidate too; no local copy is kept.
    headers = {"User-Agent": user_agent(), "Accept": accept, "Cache-Control": "no-cache"}
    try:
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            raise TimeoutError("website request deadline exceeded")
        request = urllib.request.Request(url, headers=headers)  # noqa: S310
        with _open(request, timeout=remaining) as response:
            length = response.headers.get("Content-Length")
            expected = int(length) if length is not None else None
            if expected is not None and expected < 0:
                raise ValueError("negative Content-Length")
            if expected is not None and expected > MAX_BYTES:
                raise FmindError(f"the website returned more than {MAX_BYTES} bytes")
            return _read_bounded(response, expected, deadline)
    except urllib.error.HTTPError as error:
        error.close()
        raise FmindError(f"the website returned HTTP {error.code}") from error
    except TimeoutError as error:
        raise FmindError("the website request timed out; check your connection and FMIND_PROFILE_URL") from error
    except urllib.error.URLError as error:
        if isinstance(error.reason, TimeoutError):
            raise FmindError("the website request timed out; check your connection and FMIND_PROFILE_URL") from error
        raise FmindError("could not read the website; check your connection and FMIND_PROFILE_URL") from error
    except (OSError, http.client.HTTPException, ValueError) as error:
        raise FmindError("could not read the website; check your connection and FMIND_PROFILE_URL") from error


# Each JSON endpoint by the name used in its error messages and the document it serves.
_DOCUMENTS = {"profile": "portfolio document", "news": "news archive"}


@functools.cache
def _typeddict_fields(schema: type[Any]) -> tuple[dict[str, Any], frozenset[str]]:
    """Resolve a TypedDict's field types and required keys once."""
    return get_type_hints(schema), frozenset(schema.__required_keys__)


def _unwrap_optional(value: object, schema: Any) -> tuple[bool, Any]:
    """Handle `T | None` annotations: return `(True, None)` when None is allowed, else `(False, inner)`."""
    if not isinstance(schema, types.UnionType):
        return False, schema
    members = get_args(schema)
    if value is None and type(None) in members:
        return True, None
    non_none = [member for member in members if member is not type(None)]
    return False, non_none[0] if len(non_none) == 1 else schema


def _invalid(path: str) -> FmindError:
    name = path.split(".", 1)[0].split("[", 1)[0]
    return FmindError(f"the {name} endpoint returned an invalid {_DOCUMENTS[name]} at {path}")


def _validate(value: object, schema: Any, path: str) -> None:
    """Validate rendered fields against a TypedDict schema, passing extra upstream fields through."""
    done, schema = _unwrap_optional(value, schema)
    if done:
        return
    if is_typeddict(schema) and isinstance(value, dict):
        fields, required = _typeddict_fields(schema)
        for key, expected in fields.items():
            if key not in value:
                if key in required:
                    raise _invalid(f"{path}.{key}")
                continue
            _validate(value[key], expected, f"{path}.{key}")
        return
    if get_origin(schema) is list and isinstance(value, list):
        item_schema = get_args(schema)[0]
        for index, item in enumerate(value):
            _validate(item, item_schema, f"{path}[{index}]")
        return
    if isinstance(schema, type) and type(value) is schema:
        if isinstance(value, str) and CONTROL_PATTERN.search(value):
            raise FmindError(f"the website returned terminal control characters at {path}")
        return
    raise _invalid(path)


def _reject_constant(name: str) -> None:
    """Refuse NaN and Infinity: they are not JSON, so `--json` could not forward them."""
    raise ValueError(name)


def _check_json_safety(document: object, name: str) -> None:
    """Reject deep nesting, overflowing floats, and lone surrogates across forwarded fields."""
    pending: list[tuple[object, int]] = [(document, 0)]
    while pending:
        value, depth = pending.pop()
        if depth > MAX_DEPTH:
            raise FmindError(f"the {name} endpoint returned a {_DOCUMENTS[name]} nested over {MAX_DEPTH} levels")
        if isinstance(value, float) and not math.isfinite(value):
            raise FmindError(f"the {name} endpoint returned a non-finite number")
        if isinstance(value, str):
            try:
                value.encode("utf-8")
            except UnicodeEncodeError as error:
                raise FmindError(f"the {name} endpoint returned invalid Unicode") from error
        elif isinstance(value, dict):
            pending.extend((item, depth + 1) for item in (*value, *value.values()))
        elif isinstance(value, list):
            pending.extend((item, depth + 1) for item in value)


def _parse_json(payload: bytes, schema: type[Any], name: str) -> Any:
    """Decode one of the website's JSON documents, rejecting anything that is not one."""
    try:
        document = json.loads(payload, parse_constant=_reject_constant)
    except (ValueError, RecursionError) as error:
        raise FmindError(f"the {name} endpoint did not return JSON") from error
    _check_json_safety(document, name)
    _validate(document, schema, name)
    return document


def parse_profile(payload: bytes) -> Profile:
    """Decode and validate the portfolio document behind every section command."""
    return cast(Profile, _parse_json(payload, Profile, "profile"))


def _parse_markdown(payload: bytes) -> str:
    """Decode an article, rejecting an HTML error page served with a 200."""
    try:
        text = payload.decode("utf-8")
    except UnicodeDecodeError as error:
        raise FmindError("the article was not UTF-8 text") from error
    if not text.strip() or text.lstrip().startswith("<"):
        raise FmindError("the article endpoint did not return Markdown")
    if CONTROL_PATTERN.search(text):
        raise FmindError("the article contained terminal control characters")
    return text


def load_profile() -> Profile:
    """Return the portfolio document behind every section command."""
    return parse_profile(_download(_profile_url()))


def load_news() -> NewsArchive:
    """Return the daily news archive, on the same origin as the profile."""
    return cast(NewsArchive, _parse_json(_download(origin_url(NEWS_PATH)), NewsArchive, "news"))


def load_article(slug: str) -> str:
    """Return the Markdown source of one published article."""
    return _parse_markdown(_download(article_url(slug), "text/markdown"))
