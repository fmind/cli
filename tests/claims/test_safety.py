"""Safety

Untrusted-origin validation, bounded exchanges, redirect boundaries, terminal guards, and clean exits.
"""

import json
from typing import Any

import pytest
from pytest_claims import claim, record, step

from tests.claims.conftest import RunCLI, SiteFixture


@claim(id="SAFE-USAGE", tags=("cli", "security"))
@pytest.mark.parametrize(
    "invocation",
    ["articles --limit 0", "articles --limit 201", "read <empty>", "unknown-command"],
)
def test_invalid_usage_exits_two_offline_without_stdout(invoke_cli: RunCLI, invocation: str) -> None:
    """Invalid CLI usage fails offline without writing to stdout.

    Out-of-range `--limit` values, empty `read` slugs, and unknown subcommands exit with code 2, empty stdout,
    a helpful stderr diagnostic, and zero tracebacks without contacting the origin.
    """
    argv = ("read", "") if invocation == "read <empty>" else tuple(invocation.split())
    expected = {
        "articles --limit 0": "--limit",
        "articles --limit 201": "--limit",
        "read <empty>": "slug must not be empty",
        "unknown-command": "No such command",
    }[invocation]
    result = invoke_cli(*argv)
    assert result.returncode == 2
    assert result.stdout == ""
    assert expected in result.stderr
    assert "Traceback" not in result.stderr


@claim(id="SAFE-PROFILE-URL", tags=("cli", "security"))
@pytest.mark.parametrize("case", ["invalid-scheme", "credentialed"])
def test_invalid_or_credentialed_profile_url_fails_closed(invoke_cli: RunCLI, case: str) -> None:
    """Invalid or credentialed origin URLs fail offline without leaking secrets.

    Non-HTTP schemes and `FMIND_PROFILE_URL` values containing userinfo fail closed with exit code 1, empty
    stdout, and a single sanitized `fmind:` stderr line.
    """
    url = (
        "file:///etc/passwd"
        if case == "invalid-scheme"
        else "http://user:synth-pass@127.0.0.1/api/profile"  # betterleaks:allow (synthetic credential)
    )
    result = invoke_cli("--no-color", "whoami", profile_url=url)
    assert result.returncode == 1
    assert result.stdout == ""
    assert result.stderr.startswith("fmind: ")
    assert "valid http(s) URL" in result.stderr
    assert "synth-pass" not in result.stderr
    assert "Traceback" not in result.stderr
    assert len(result.stderr.splitlines()) == 1


@claim(id="SAFE-ORIGIN", tags=("cli", "security"))
@pytest.mark.parametrize("case", ["http-500", "malformed-json", "missing-fields", "html-article", "unreachable"])
def test_origin_failures_are_one_line_stderr(
    run_cli: RunCLI,
    site_server: SiteFixture,
    closed_profile_url: str,
    case: str,
) -> None:
    """Upstream origin failures report a clean error without tracebacks.

    HTTP errors, malformed JSON, missing required fields, HTML served instead of Markdown, and unreachable origins
    exit with code 1, empty stdout, and a single `fmind:` stderr line.
    """
    profile_url: str | None = None
    argv = ("--no-color", "whoami")
    if case == "http-500":
        site_server.status_overrides["/api/profile"] = 500
    elif case == "malformed-json":
        site_server.raw_overrides["/api/profile"] = b"{not valid json"
    elif case == "missing-fields":
        site_server.raw_overrides["/api/profile"] = b'{"metadata": {}}'
    elif case == "html-article":
        site_server.raw_overrides["/articles/newer.md"] = b"<!doctype html><p>404</p>"
        argv = ("--no-color", "read", "newer")
    elif case == "unreachable":
        profile_url = closed_profile_url

    expected = {
        "http-500": "HTTP 500",
        "malformed-json": "did not return JSON",
        "missing-fields": "invalid portfolio document",
        "html-article": "did not return Markdown",
        "unreachable": "could not read",
    }[case]
    result = run_cli(*argv, profile_url=profile_url)
    assert result.returncode == 1
    assert result.stdout == ""
    assert result.stderr.startswith("fmind: ")
    assert expected in result.stderr
    assert "Traceback" not in result.stderr
    assert len(result.stderr.splitlines()) == 1


@claim(id="SAFE-BOUNDS", tags=("cli", "security"))
def test_payload_size_and_json_depth_limits_fail_closed(run_cli: RunCLI, site_server: SiteFixture) -> None:
    """Oversized responses and overly deep JSON fail closed at documented bounds.

    Responses exceeding the response byte ceiling or JSON nesting limit fail closed with exit code 1, empty
    stdout, and a single `fmind:` stderr line.
    """
    max_bytes = 8 * 1024 * 1024
    max_depth = 32

    with step("Reject a response whose `Content-Length` exceeds the byte ceiling"):
        site_server.content_length_overrides["/api/profile"] = max_bytes + 1
        too_big = run_cli("--no-color", "whoami")
        assert too_big.returncode == 1
        assert too_big.stdout == ""
        assert too_big.stderr.startswith("fmind: ")
        assert f"more than {max_bytes} bytes" in too_big.stderr
        assert "Traceback" not in too_big.stderr
        assert len(too_big.stderr.splitlines()) == 1
        site_server.content_length_overrides.clear()

    with step("Accept JSON at the maximum nesting depth and reject one level deeper"):
        ok_nested: list[Any] = []
        for _ in range(max_depth - 2):
            ok_nested = [ok_nested]
        site_server.profile["metadata"]["future_nested"] = ok_nested
        within = run_cli("--json", "whoami")
        assert within.returncode == 0, within.stderr
        assert within.stderr == ""

        site_server.profile["metadata"]["future_nested"] = [ok_nested]
        too_deep = run_cli("--json", "whoami")
        assert too_deep.returncode == 1
        assert too_deep.stdout == ""
        assert too_deep.stderr.startswith("fmind: ")
        assert f"nested over {max_depth} levels" in too_deep.stderr
        assert "Traceback" not in too_deep.stderr
        assert len(too_deep.stderr.splitlines()) == 1

    record(
        max_response_bytes=max_bytes,
        max_json_nesting_depth=max_depth,
        rejected_exit_code=too_big.returncode,
    )


@claim(id="SAFE-REDIRECT", tags=("security",))
def test_redirects_follow_up_to_three_safe_hops_and_reject_unsafe_targets(
    run_cli: RunCLI, site_server: SiteFixture
) -> None:
    """HTTP redirects follow safe hops and block unsafe or excessive targets.

    Safe same-origin redirects succeed up to the hop cap, while excess hops, `ftp://`, `file://`, and
    credentialed redirect targets fail closed with one stderr line and no leaked userinfo.
    """
    with step("Follow a safe same-origin redirect chain at the maximum hop limit"):
        site_server.redirects["/hop/0"] = "/hop/1"
        site_server.redirects["/hop/1"] = "/hop/2"
        site_server.redirects["/hop/2"] = "/api/profile"
        ok = run_cli("--no-color", "whoami", profile_url=f"{site_server.base_url}/hop/0")
        assert ok.returncode == 0, ok.stderr
        assert ok.stderr == ""
        assert "Alex Example" in ok.stdout

    with step("Reject a redirect chain that exceeds the hop cap"):
        site_server.redirects["/over/0"] = "/over/1"
        site_server.redirects["/over/1"] = "/over/2"
        site_server.redirects["/over/2"] = "/over/3"
        site_server.redirects["/over/3"] = "/api/profile"
        too_many = run_cli("--no-color", "whoami", profile_url=f"{site_server.base_url}/over/0")
        assert too_many.returncode == 1
        assert too_many.stdout == ""
        assert too_many.stderr.startswith("fmind: ")
        assert "HTTP 302" in too_many.stderr
        assert "Traceback" not in too_many.stderr
        assert len(too_many.stderr.splitlines()) == 1

    with step("Reject `ftp://`, `file://`, and live-loopback credentialed redirects without leaking userinfo"):
        site_server.redirects["/bad-ftp"] = "ftp://127.0.0.1/api/profile"
        bad_ftp = run_cli("--no-color", "whoami", profile_url=f"{site_server.base_url}/bad-ftp")
        assert bad_ftp.returncode == 1
        assert bad_ftp.stdout == ""
        assert bad_ftp.stderr.startswith("fmind: ")
        assert "unsafe URL" in bad_ftp.stderr
        assert "Traceback" not in bad_ftp.stderr
        assert len(bad_ftp.stderr.splitlines()) == 1

        # Stdlib urllib rejects non-http/https/ftp redirect schemes before redirect_request, surfacing HTTP 302.
        site_server.redirects["/bad-file"] = "file:///etc/passwd"
        bad_file = run_cli("--no-color", "whoami", profile_url=f"{site_server.base_url}/bad-file")
        assert bad_file.returncode == 1
        assert bad_file.stdout == ""
        assert bad_file.stderr.startswith("fmind: ")
        assert "HTTP 302" in bad_file.stderr
        assert "Traceback" not in bad_file.stderr
        assert len(bad_file.stderr.splitlines()) == 1

        # Point at the live loopback origin with synthetic userinfo so unguarded redirects would succeed.
        cred_prefix = "http://user:synth-pass@"  # betterleaks:allow (synthetic credential)
        site_server.redirects["/bad-cred"] = site_server.base_url.replace("http://", cred_prefix, 1) + "/api/profile"
        bad_cred = run_cli("--no-color", "whoami", profile_url=f"{site_server.base_url}/bad-cred")
        assert bad_cred.returncode == 1
        assert bad_cred.stdout == ""
        assert bad_cred.stderr.startswith("fmind: ")
        assert "unsafe URL" in bad_cred.stderr
        assert "synth-pass" not in bad_cred.stderr
        assert "Traceback" not in bad_cred.stderr
        assert len(bad_cred.stderr.splitlines()) == 1

    record(max_redirect_hops=3, rejected_exit_code=too_many.returncode)


@claim(id="SAFE-TERMINAL", tags=("cli", "security", "json"))
def test_terminal_controls_fail_closed_in_rendered_text_and_escape_in_json_and_errors(
    run_cli: RunCLI, site_server: SiteFixture
) -> None:
    """Terminal control sequences are rejected in prose and escaped in JSON and errors.

    Control characters fail closed in validated profile fields and fetched Markdown, while unvalidated `--json`
    fields and echoed CLI error messages escape C0, C1, DEL, and bidi codes.
    """
    with step("Escape C0, C1 CSI, DEL, and bidi controls in unvalidated pass-through `--json` fields"):
        dirty_value = "safe\x1b[31m\x9b2J\x7f\u202e"
        site_server.profile["metadata"]["future_field"] = dirty_value
        as_json = run_cli("--json", "whoami")
        assert as_json.returncode == 0, as_json.stderr
        assert as_json.stderr == ""
        assert len(as_json.stdout.splitlines()) == 1
        for ctrl in ("\x1b", "\x9b", "\x7f", "\u202e"):
            assert ctrl not in as_json.stdout
        assert json.loads(as_json.stdout)["metadata"]["future_field"] == dirty_value

    with step("Reject control sequences in validated profile fields and fetched article Markdown"):
        original_name = site_server.profile["metadata"]["name"]
        site_server.profile["metadata"]["name"] = "Alex\x1b]52;c;bad\x07"
        rejected_profile = run_cli("--no-color", "whoami")
        assert rejected_profile.returncode == 1
        assert rejected_profile.stdout == ""
        assert rejected_profile.stderr.startswith("fmind: ")
        assert "terminal control characters" in rejected_profile.stderr
        assert "\x1b" not in rejected_profile.stderr
        assert "\x07" not in rejected_profile.stderr
        assert "Traceback" not in rejected_profile.stderr
        assert len(rejected_profile.stderr.splitlines()) == 1

        site_server.profile["metadata"]["name"] = original_name
        site_server.articles["newer"] = "# Newer\n\nBody with \x1b]52;c;bad\x07 control.\n"
        rejected_article = run_cli("--no-color", "read", "newer")
        assert rejected_article.returncode == 1
        assert rejected_article.stdout == ""
        assert rejected_article.stderr.startswith("fmind: ")
        assert "terminal control characters" in rejected_article.stderr
        assert "\x1b" not in rejected_article.stderr
        assert "\x07" not in rejected_article.stderr
        assert "Traceback" not in rejected_article.stderr
        assert len(rejected_article.stderr.splitlines()) == 1

        site_server.articles["newer"] = "# Newer\n\nBody with &#x202e; entity control.\n"
        rejected_entity = run_cli("--no-color", "read", "newer")
        assert rejected_entity.returncode == 1
        assert rejected_entity.stdout == ""
        assert rejected_entity.stderr.startswith("fmind: ")
        assert "terminal control characters" in rejected_entity.stderr
        assert "\u202e" not in rejected_entity.stderr
        assert "Traceback" not in rejected_entity.stderr
        assert len(rejected_entity.stderr.splitlines()) == 1

    with step("Escape raw control sequences when untrusted CLI input is echoed in stderr errors"):
        echoed = run_cli("read", "bad\x1b]52;c;bad\x07\x9b2J\x7f\u202e")
        assert echoed.returncode == 1
        assert echoed.stdout == ""
        assert echoed.stderr.startswith("fmind: ")
        for ctrl in ("\x1b", "\x07", "\x9b", "\x7f", "\u202e"):
            assert ctrl not in echoed.stderr
        assert "Traceback" not in echoed.stderr
        assert len(echoed.stderr.splitlines()) == 1

    record(
        json_escapes_controls=True,
        rendered_text_rejects_controls=True,
        stderr_errors_escape_controls=True,
    )
