"""Pure Rich rendering: OSC 8 link guard, shell-quoted hints, empty states, ANSI slots, and console flags."""

import re
from typing import Any

import pytest

from fmind import api, render
from fmind.models import Profile


def _captured(renderable: Any, *, color: bool = False) -> str:
    out = render.console(color=color)
    with out.capture() as captured:
        out.print(render.Trimmed(renderable), crop=False)
    return captured.get()


@pytest.mark.parametrize("url", ["https://example.test/a", "http://127.0.0.1:8080/x", "mailto:alex@example.test"])
def test_link_attaches_osc8_for_safe_schemes(document: Profile, url: str) -> None:
    document["services"] = [{**document["services"][0], "cta_url": url}]
    rendered = _captured(render.hire(document), color=True)
    assert "\x1b]8;id=" in rendered
    assert f";{url}\x1b\\" in rendered


@pytest.mark.parametrize(
    "url",
    [
        "javascript:alert(1)",
        "relative/path",
        "https://example.test/has space",
        "https://example.test/has\nnewline",
        "https://example.test/has\ttab",
        "https://example.test/\x1b]8;;",
        "https://example.test/\x07bel",
        "https://example.test/\x9cst",
        "https://example.test/\u202ebidi",
        "https://example.test/café",
    ],
)
def test_link_omits_osc8_for_unsafe_or_whitespace_urls(document: Profile, url: str) -> None:
    document["services"] = [{**document["services"][0], "cta_url": url}]
    # Render directly without Trimmed to prove _link itself never emits OSC 8 for unsafe URLs.
    out = render.console(color=True)
    with out.capture() as captured:
        out.print(render.hire(document), crop=False)
    rendered = captured.get()
    assert "\x1b]8;id=" not in rendered
    assert "\x1b[4m" in rendered


def test_shell_hints_quote_special_and_dash_prefixed_values(document: Profile) -> None:
    document["articles"] = [
        {**document["articles"][0], "slug": "--draft"},
        {**document["articles"][1], "slug": "odd;slug"},
    ]
    articles_out = _captured(render.articles(document["articles"]))
    assert "fmind read -- --draft\n" in articles_out
    assert "fmind read 'odd;slug'\n" in articles_out

    document["tags"] = [
        {"name": "Agent", "description": "d"},
        {"name": "AI & ML", "description": "d"},
    ]
    tags_out = _captured(render.tags(document))
    assert "fmind search --tag Agent\n" in tags_out
    assert "fmind search --tag 'AI & ML'\n" in tags_out


def test_about_renders_markdown_and_empty_state(document: Profile) -> None:
    document["biography"] = ["A **bold** introduction."]
    rendered = _captured(render.about(document))
    assert "A bold introduction." in rendered
    assert "**" not in rendered

    document["biography"] = []
    assert _captured(render.about(document)) == "no biography published\n"


def test_whoami_and_certifications_handle_empty_optional_lists(document: Profile) -> None:
    document["experience"] = []
    document["services"] = []
    identity = _captured(render.whoami(document))
    assert re.search(r"^Experience +—$", identity, re.MULTILINE)

    document["specializations"] = []
    certs = _captured(render.certifications(document))
    assert "SPECIALIZATIONS" not in certs
    assert "Ground truth" in certs

    document["papers"] = []
    pubs = _captured(render.papers(document))
    assert "PUBLICATIONS" not in pubs
    assert "Ground truth" in pubs


def test_article_body_uses_standard_ansi_slots_for_code() -> None:
    rendered = _captured(render.article_body("```python\ndef greet() -> str:\n    return 'hi'\n```\n"), color=True)
    assert "\x1b[34mdef\x1b[0m" in rendered
    assert "\x1b[94m" not in rendered


@pytest.mark.parametrize("entity", ["&#x202e;", "&#8238;", "&#x2066;", "&rlm;", "&lrm;"])
def test_markdown_rejects_html_entity_bidi_controls_but_allows_code_literals(document: Profile, entity: str) -> None:
    with pytest.raises(api.FmindError, match="terminal control characters"):
        render.article_body(f"# Heading\n\nSafe {entity}spoof\n")
    document["biography"] = [f"Bio {entity}spoof"]
    with pytest.raises(api.FmindError, match="terminal control characters"):
        render.about(document)
    # Code blocks keep entities literal and never emit raw bidi controls.
    code_out = _captured(render.article_body(f"```html\n{entity}\n```\n"))
    assert entity in code_out
    assert not api.CONTROL_PATTERN.search(code_out)


def test_trimmed_sink_rejects_raw_terminal_controls() -> None:
    from rich.text import Text

    with pytest.raises(api.FmindError, match="terminal control characters"):
        _captured(Text("bad\u202etext"))


@pytest.mark.parametrize("term", ["xterm-256color", "dumb"])
def test_console_respects_no_color_and_explicit_overrides(monkeypatch: pytest.MonkeyPatch, term: str) -> None:
    monkeypatch.setenv("TERM", term)
    monkeypatch.setenv("NO_COLOR", "1")
    assert render.console().no_color
    assert render.console().color_system is None
    assert render.console(color=False).no_color
    assert render.console(color=False).color_system is None
    assert not render.console(color=True).no_color
    assert render.console(color=True).color_system == "truecolor"
    assert render.console(color=True).is_terminal


@pytest.mark.parametrize(
    ("env", "color"),
    [
        ({"FORCE_COLOR": "1", "TERM": "xterm-256color"}, False),
        ({"FORCE_COLOR": "1", "NO_COLOR": "1", "TERM": "xterm-256color"}, None),
    ],
)
def test_no_color_suppresses_sgr_and_osc8_under_force_color(
    monkeypatch: pytest.MonkeyPatch, document: Profile, env: dict[str, str], color: bool | None
) -> None:
    for key, value in env.items():
        monkeypatch.setenv(key, value)
    document["services"] = [{**document["services"][0], "cta_url": "https://example.test/docs"}]
    out = render.console(color=color)
    assert out.color_system is None
    with out.capture() as captured:
        out.print(render.Trimmed(render.hire(document)), crop=False)
    assert "\x1b" not in captured.get()
    assert "https://example.test/docs\n" in captured.get()
