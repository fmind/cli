"""Render sections of the portfolio document as terminal output."""

import errno
import os
import shlex
from collections import Counter
from collections.abc import Iterable, Sequence
from typing import TYPE_CHECKING, Any, override

from rich.console import Console, ConsoleOptions, Group, RenderableType, RenderResult
from rich.segment import Segment
from rich.style import Style
from rich.table import Table
from rich.text import Text

from fmind import api

if TYPE_CHECKING:
    from fmind.models import Article, NewsEdition, Profile, ProjectsPayload

# Use the terminal palette so its light/dark theme owns colour contrast.
ACCENT = "bold blue"


class _Console(Console):
    """Route broken-pipe flushes to Click instead of Rich's fd-1 dup2 handler."""

    @override
    def on_broken_pipe(self) -> None:
        self.quiet = True
        raise BrokenPipeError(errno.EPIPE, "Broken pipe")


def console(*, color: bool | None = None) -> Console:
    """Detect terminal colour and NO_COLOR unless explicitly overridden."""
    # Rich's `no_color=True` only strips colours while still emitting SGR attributes
    # and OSC 8 links on TTYs or under FORCE_COLOR; disabling color_system suppresses all ANSI.
    suppress = color is False or (color is None and bool(os.environ.get("NO_COLOR")))
    return _Console(
        force_terminal=True if color is True else None,
        color_system="truecolor" if color is True else (None if suppress else "auto"),
        no_color=None if color is None else not color,
        highlight=False,
        markup=False,
    )


class Trimmed:
    """Drop trailing line padding and fail closed if decoded output still holds terminal controls."""

    def __init__(self, renderable: RenderableType) -> None:
        self.renderable = renderable

    def __rich_console__(self, console: Console, options: ConsoleOptions) -> RenderResult:
        lines = list(Segment.split_lines(console.render(self.renderable, options)))
        for line in lines:
            for segment in line:
                if not segment.control and api.CONTROL_PATTERN.search(segment.text):
                    raise api.FmindError("the website returned terminal control characters")
        for line in lines:
            yield from _rstrip(line)
            yield Segment.line()


def _check_tokens(tokens: Sequence[Any]) -> None:
    """Reject HTML entities decoded by markdown-it into terminal or bidi control characters."""
    for token in tokens:
        if token.content and api.CONTROL_PATTERN.search(token.content):
            raise api.FmindError("the website returned terminal control characters")
        if token.attrs:
            for value in token.attrs.values():
                if isinstance(value, str) and api.CONTROL_PATTERN.search(value):
                    raise api.FmindError("the website returned terminal control characters")
        if token.children:
            _check_tokens(token.children)


def _markdown(source: str, *, code_theme: str | None = None) -> RenderableType:
    """Parse Markdown with hyperlinks disabled and verify decoded tokens stay free of controls."""
    from rich.markdown import Markdown

    rendered = (
        Markdown(source, code_theme=code_theme, hyperlinks=False) if code_theme else Markdown(source, hyperlinks=False)
    )
    _check_tokens(rendered.parsed)
    return rendered


def _rstrip(line: list[Segment]) -> Iterable[Segment]:
    """Remove trailing whitespace from one rendered line, keeping control codes."""
    while line and not line[-1].control and not line[-1].text.rstrip():
        line.pop()
    if line and not line[-1].control:
        text, style, _ = line[-1]
        line[-1] = Segment(text.rstrip(), style)
    return line


def _link(url: str) -> Text:
    """A published URL on one logical line: folding it would break copying and clicking."""
    # Terminals that support OSC 8 make it clickable; fail closed at the sink to
    # printable non-whitespace ASCII per OSC 8 / RFC 3986.
    safe = url.startswith(("https://", "http://", "mailto:")) and all(0x21 <= ord(ch) <= 0x7E for ch in url)
    style = Style(underline=True, link=url) if safe else "underline"
    return Text(url, style=style, no_wrap=True, overflow="ignore")


def _entry(*lines: RenderableType) -> Group:
    """One stacked entry followed by a blank line, without padding that would crop links."""
    return Group(*lines, Text())


def _listing(blocks: Sequence[RenderableType], empty: str) -> RenderableType:
    """The entries, or one line saying so when the website publishes none."""
    return Group(*blocks) if blocks else Text(empty)


def _rows(pairs: Sequence[tuple[str, RenderableType]]) -> Table:
    """Lay out aligned key/value rows without visible borders."""
    table = Table.grid(padding=(0, 2))
    table.add_column(style=ACCENT, width=11, overflow="fold")
    table.add_column(overflow="fold")
    for key, value in pairs:
        table.add_row(key, value)
    return table


def whoami(doc: Profile) -> RenderableType:
    """Identity, location, featured experience, availability, contact, and social profiles."""
    meta = doc["metadata"]
    experience = doc["experience"]
    mission = Text("—")
    if experience:
        featured = experience[0]
        mission = Text(f"{featured['company']} — {featured['title']}")
    services = doc["services"]
    status = Text()
    for index, service in enumerate(services):
        if index:
            status.append("\n")
        status.append(service["title"], style="bold")
        status.append(f" — {service['badge']}")
    return Group(
        _rows(
            [
                ("Name", Text(f"{meta['name']} ({meta['alternate_name']})", style="bold")),
                ("Role", Text(meta["job_title"])),
                ("Headline", Text("\n".join(filter(None, (meta["headline_primary"], meta["headline_secondary"]))))),
                ("Location", Text(meta["work_location"])),
                ("Experience", mission),
                ("Status", status),
            ]
        ),
        # Table cells crop even no-wrap links. Keep these outside the grid,
        # with the same 11-character label and two-space gap.
        *(
            Text.assemble((f"{label:<11}  ", ACCENT), _link(value), no_wrap=True, overflow="ignore")
            for label, value in (
                ("Contact", meta["email"]),
                ("Website", meta["site_url"]),
                *((social["name"], social["url"]) for social in meta["socials"]),
            )
        ),
    )


def about(doc: Profile) -> RenderableType:
    """The biography paragraphs."""
    blocks = [_entry(_markdown(p)) for p in doc["biography"]]
    return _listing(blocks, "no biography published")


def skills(doc: Profile) -> RenderableType:
    """Show expertise without inventing command-line options or local labels."""
    blocks = [_entry(Text(card["title"], style="bold"), Text(card["description"])) for card in doc["expertise"]]
    return _listing(blocks, "no expertise published")


def experiences(doc: Profile) -> RenderableType:
    """Engagements in the order published by the website."""
    blocks = [
        _entry(
            Text(job["company"].upper(), style=ACCENT),
            Text(job["title"], style="bold"),
            Text(job["description"]),
            Text("  ".join(job["tags"])),
        )
        for job in doc["experience"]
    ]
    return _listing(blocks, "no experience published")


def community(doc: Profile) -> RenderableType:
    """Ambassador and advisory roles, with their published links."""
    blocks = [
        _entry(
            Text(role["organization"], style=ACCENT),
            Text(role["role"], style="bold"),
            Text(role["description"]),
            _link(role["url"]),
        )
        for role in doc["leadership"]
    ]
    return _listing(blocks, "no community role published")


def certifications(doc: Profile) -> RenderableType:
    """Credentials, doctorate, and specializations with published evidence."""
    blocks: list[RenderableType] = []
    for badge in doc["certifications"]:
        state = "active" if badge["active"] else "past"
        blocks.append(
            _entry(Text(f"[{state}] {badge['title']}", style=ACCENT), Text(badge["issuer"]), _link(badge["url"]))
        )
    thesis = doc["thesis"]
    blocks.append(
        _entry(Text(thesis["title"], style=ACCENT), Text(thesis["institution_details"]), _link(thesis["url"]))
    )
    if doc["specializations"]:
        blocks += [Text("SPECIALIZATIONS", style=ACCENT), Text()]
    blocks += [
        _entry(Text(spec["title"], style="bold"), Text(spec["issuer_details"]), _link(spec["url"]))
        for spec in doc["specializations"]
    ]
    return Group(*blocks)


def projects(doc: ProjectsPayload) -> RenderableType:
    """Open-source repositories, then video series."""
    blocks: list[RenderableType] = []
    for project in doc["open_source"]:
        lines: list[RenderableType] = [
            Text(project["title"], style="bold"),
            Text(project["description"]),
            _link(project["href"]),
        ]
        repo = project.get("repo")
        if repo and repo != project["href"]:
            code = Text("  Code  ", no_wrap=True, overflow="ignore")
            code.append_text(_link(repo))
            lines.append(code)
        blocks.append(_entry(*lines))
    series = doc["youtube_series"]
    if series:
        blocks += [Text("VIDEO SERIES", style=ACCENT), Text()]
    blocks += [
        _entry(Text(video["title"], style="bold"), Text(video["description"]), _link(video["url"])) for video in series
    ]
    return _listing(blocks, "no project published")


def _shell_arg(value: str, *, positional: bool = False) -> str:
    """Quote a remote value for a copy-pasteable shell hint."""
    quoted = shlex.quote(value)
    return f"-- {quoted}" if positional and value.startswith("-") else quoted


def _footer(prefix: str, url: str = "") -> Text:
    """Render a section footer, keeping any trailing URL unwrapped and OSC-8 safe."""
    if not url:
        return Text(prefix)
    return Text.assemble(f"{prefix} · ", _link(url), no_wrap=True, overflow="ignore")


def articles(posts: Sequence[Article], *, footer: str = "", footer_url: str = "") -> RenderableType:
    """A list of articles, one block each, with `fmind read` slugs kept visible."""
    blocks: list[RenderableType] = []
    for post in posts:
        head = Text(post["date"][:10], style=ACCENT)
        head.append(f"  {post['reading_minutes']} min")
        head.append(f"  {'  '.join(post['tags'])}")
        body = Text("fmind read ")
        body.append(_shell_arg(post["slug"], positional=True), style="bold")
        blocks.append(_entry(head, Text(post["title"], style="bold"), body))
    if not blocks:
        return Text("no article matches")
    return Group(*blocks, _footer(footer, footer_url)) if footer else Group(*blocks)


def tags(doc: Profile) -> RenderableType:
    """The site's article tags, each with its article count and the search that lists them."""
    # Case-insensitive, like `fmind search --tag`, computed in one pass.
    counts = Counter(name for post in doc["articles"] for name in {t.lower() for t in post["tags"]})
    blocks: list[RenderableType] = []
    for tag in doc["tags"]:
        count = counts[tag["name"].lower()]
        hint = Text(f"{count} article{'' if count == 1 else 's'} · fmind search --tag ")
        hint.append(_shell_arg(tag["name"]), style="bold")
        blocks.append(_entry(Text(tag["name"], style=ACCENT), Text(tag["description"]), hint))
    return _listing(blocks, "no tag published")


def news(editions: Sequence[NewsEdition], *, footer: str = "", footer_url: str = "") -> RenderableType:
    """Daily news editions, each with its curated links."""
    blocks: list[RenderableType] = []
    for edition in editions:
        blocks += [Text(edition["title"], style=ACCENT), _link(edition["url"]), Text()]
        blocks += [
            _entry(Text(item["title"], style="bold"), Text(item["description"]), _link(item["url"]))
            for item in edition["items"]
        ]
    if not blocks:
        return Text("no news edition matches")
    return Group(*blocks, _footer(footer, footer_url)) if footer else Group(*blocks)


def article_body(markdown: str) -> RenderableType:
    """One article, rendered from its published Markdown source.

    The source already opens with the title, summary, date, reading time, tags and
    canonical URL, so nothing is prepended here.
    """
    return _markdown(markdown, code_theme="ansi_light")


def papers(doc: Profile) -> RenderableType:
    """The doctorate and the peer-reviewed record behind it."""
    thesis = doc["thesis"]
    thesis_lines: list[RenderableType] = [
        Text(thesis["title"], style="bold"),
        Text(thesis["institution_details"]),
        Text(thesis["description"]),
        _link(thesis["url"]),
    ]
    for link in thesis.get("links") or []:
        row = Text(f"  {link['label']}  ", no_wrap=True, overflow="ignore")
        row.append_text(_link(link["url"]))
        thesis_lines.append(row)
    parts: list[RenderableType] = [_entry(*thesis_lines)]
    if doc["papers"]:
        parts += [Text("PUBLICATIONS", style=ACCENT), Text()]
    for paper in doc["papers"]:
        lines: list[RenderableType] = [Text(paper["title"], style="bold"), Text(paper["venue"]), _link(paper["url"])]
        if paper["code"]:
            code = Text(f"  {paper['code_label'] or 'Code'}  ", no_wrap=True, overflow="ignore")
            code.append_text(_link(paper["code"]))
            lines.append(code)
        parts.append(_entry(*lines))
    return Group(*parts)


def sites(doc: Profile) -> RenderableType:
    """Interactive tools published alongside the writing."""
    blocks = [
        _entry(
            Text(page["title"], style="bold"),
            Text(page["description"]),
            Text(f"for {page['audience']}"),
            _link(page["url"]),
        )
        for page in doc["site_pages"]
    ]
    return _listing(blocks, "no interactive site published")


def hire(doc: Profile) -> RenderableType:
    """What can be booked right now."""
    blocks = [
        _entry(
            Text(service["title"], style="bold"),
            Text(service["description"]),
            Text(service["badge"], style="bold"),
            _link(service["cta_url"]),
        )
        for service in doc["services"]
    ]
    return _listing(blocks, "no service published")
