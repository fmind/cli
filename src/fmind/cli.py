"""Command surface, mirroring the sections of www.fmind.dev."""

import os
import sys
from collections.abc import Callable, Sequence
from typing import TYPE_CHECKING, Annotated

import typer
from rich.pager import Pager

if TYPE_CHECKING:
    from rich.console import Console, RenderableType

    from fmind.api import Profile, ProjectsPayload

app = typer.Typer(
    name="fmind",
    help="Read Médéric Hurier's (Fmind) portfolio and daily news from the terminal. Every command is read-only "
    "and renders live documents published by https://www.fmind.dev. Without a command, show the whoami card. "
    "Use mcp for the stdio MCP bridge.",
    epilog="Environment: FMIND_PROFILE_URL overrides the origin; NO_COLOR disables ANSI colour. "
    "Exit codes: 0 ok, 1 failure, 2 usage, 130 interrupt. "
    "Examples: fmind articles --json | jq '.[0].slug'  •  fmind news agent",
    context_settings={"help_option_names": ["-h", "--help"]},
    add_completion=False,
    rich_markup_mode=None,
    pretty_exceptions_enable=False,
)

JsonOption = Annotated[bool, typer.Option("--json", help="Print the command's data as JSON instead of prose.")]
# One option name for "how many", on every command that prints a list.
LimitOption = Annotated[int, typer.Option("--limit", min=1, max=200, help="How many entries to show.")]


def _version(value: bool) -> None:
    if value:
        from fmind import __version__

        typer.echo(f"fmind {__version__}")
        raise typer.Exit


@app.callback(invoke_without_command=True)
def main(
    ctx: typer.Context,
    as_json: JsonOption = False,
    color: Annotated[  # noqa: ARG001 — read via ctx.find_root().params["color"]
        bool | None, typer.Option("--color/--no-color", help="Force or suppress ANSI colour; auto by default.")
    ] = None,
    _v: Annotated[bool, typer.Option("--version", callback=_version, is_eager=True, help="Show the version.")] = False,
) -> None:
    if ctx.invoked_subcommand is None:
        # A bare `fmind` works like a business card; `--help` lists everything else.
        whoami(ctx)
        if not as_json:
            _console(ctx).print("\nfmind --help lists every command.", style="dim")


def _fail(message: str) -> typer.Exit:
    """Report a clear one-line error on stderr and end the command."""
    from fmind.api import CONTROL_PATTERN

    message = CONTROL_PATTERN.sub(lambda match: ascii(match.group())[1:-1], message)
    message = message.encode("utf-8", errors="backslashreplace").decode("utf-8")
    typer.echo(f"fmind: {' '.join(message.split())}", err=True)
    return typer.Exit(code=1)


def _doc() -> Profile:
    """Load the profile, reporting a clear error instead of a traceback."""
    from fmind.api import FmindError, load_profile

    try:
        return load_profile()
    except FmindError as error:
        raise _fail(str(error)) from error


class _SystemPager(Pager):
    """Page through the user's pager with colour, quitting at once when the text fits one screen."""

    def __init__(self, command: Sequence[str]) -> None:
        self.command = list(command)

    def show(self, content: str) -> None:
        import contextlib
        import signal
        import subprocess

        from fmind.api import FmindError

        # Like Git: respect an explicit LESS, otherwise keep colours (-R), skip
        # paging for short output (-F), and leave the text on screen (-X).
        environment = {**os.environ, "LESS": os.environ.get("LESS", "FRX")}
        message = "could not display the article with PAGER; check PAGER or use PAGER=cat"
        try:
            process = subprocess.Popen(self.command, stdin=subprocess.PIPE, stderr=subprocess.DEVNULL, env=environment)  # noqa: S603
        except OSError as error:
            raise FmindError(message) from error
        # Like the standard library's pager: Ctrl-C belongs to the pager. subprocess.run
        # would kill it, leaving the terminal in raw mode, so wait for it to quit instead.
        # Guard pipe close too so a Ctrl-C during flush still waits for the pager.
        if process.stdin is not None:
            with contextlib.suppress(OSError, KeyboardInterrupt), process.stdin as pipe:
                pipe.write(content.encode())
        while True:
            try:
                code = process.wait()
                break
            except KeyboardInterrupt:
                pass
        if code in {-signal.SIGINT, 128 + signal.SIGINT}:
            raise KeyboardInterrupt
        if code != 0:
            raise FmindError(message)


def _full_screen_terminal() -> bool:
    """Whether TERM describes a terminal that a full-screen pager can drive."""
    # Otherwise less stops at a "terminal is not fully functional" prompt that the
    # hidden stderr turns into a blank screen: TERM unset or dumb, or missing from
    # terminfo (TERM=xterm-kitty over SSH). setupterm also rejects generic and
    # hardcopy entries such as `unknown`.
    if os.environ.get("TERM", "") in {"", "dumb"}:
        return False
    try:
        import curses  # only the pager needs it, and Windows lacks it
    except ImportError:
        return True
    try:
        curses.setupterm()
    except curses.error:
        return False
    return True


def _pager_command() -> list[str] | None:
    """Return the pager for an interactive terminal, or None to print directly."""
    import shlex
    import shutil
    from pathlib import Path

    if not (sys.stdin.isatty() and sys.stdout.isatty() and _full_screen_terminal()):
        return None
    try:
        command = shlex.split(os.environ.get("PAGER", "less"))
    except ValueError:
        return None
    if not command or Path(command[0]).name == "cat" or shutil.which(command[0]) is None:
        return None
    return command


def _console(ctx: typer.Context) -> Console:
    from fmind import render

    return render.console(color=ctx.find_root().params["color"])


def _write(text: str) -> None:
    """Write and flush, so a closed reader (`| head`) fails inside Click's EPIPE handling, not at exit."""
    sys.stdout.write(text)
    sys.stdout.flush()


def _emit(
    ctx: typer.Context,
    body: Callable[[], RenderableType],
    payload: object,
    *,
    as_json: bool,
    page: bool = False,
) -> None:
    """Print either the rendered section or its JSON data."""
    if as_json or ctx.find_root().params["as_json"]:
        import json

        from fmind.api import CONTROL_PATTERN

        # json.dumps escapes C0 controls but not DEL or C1 (such as CSI); fields the
        # renderer does not validate still reach the terminal, so escape those too.
        compact = not bool(getattr(sys.stdout, "isatty", lambda: False)())
        separators = (",", ":") if compact else None
        text = json.dumps(payload, ensure_ascii=False, indent=None if compact else 2, separators=separators)
        _write(CONTROL_PATTERN.sub(lambda match: f"\\u{ord(match.group()):04x}", text) + "\n")
        return
    from fmind import render
    from fmind.api import FmindError

    out = _console(ctx)
    # Trim on terminals too: forced colour (--color, FORCE_COLOR) makes Rich treat a
    # pipe or file as a terminal, and line-end padding is invisible on a real one.
    trimmed = render.Trimmed(body())
    command = _pager_command() if page and out.is_terminal else None
    if command is None:
        out.print(trimmed, crop=False)
        return
    try:
        with out.pager(pager=_SystemPager(command), styles=out.color_system is not None):
            out.print(trimmed, crop=False)
    except FmindError as error:
        raise _fail(str(error)) from error


@app.command()
def whoami(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Name, headline, location, featured experience, availability, and contact."""
    doc = _doc()
    _emit(
        ctx,
        lambda: _render().whoami(doc),
        {"metadata": doc["metadata"], "experience": doc["experience"][:1], "services": doc["services"]},
        as_json=as_json,
    )


def _render():
    from fmind import render

    return render


@app.command()
def about(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """The biography, as published on the site."""
    doc = _doc()
    _emit(ctx, lambda: _render().about(doc), doc["biography"], as_json=as_json)


@app.command()
def skills(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Core expertise, as published on the site."""
    doc = _doc()
    _emit(ctx, lambda: _render().skills(doc), doc["expertise"], as_json=as_json)


@app.command()
def experiences(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Engagements in the order published by the website."""
    doc = _doc()
    _emit(ctx, lambda: _render().experiences(doc), doc["experience"], as_json=as_json)


@app.command()
def certifications(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Certifications, the PhD, and specializations."""
    doc = _doc()
    # Every credential is listed with its state spelled out, the way the website
    # spells it; `--json` and jq narrow the list better than a flag could.
    _emit(
        ctx,
        lambda: _render().certifications(doc),
        {"certifications": doc["certifications"], "thesis": doc["thesis"], "specializations": doc["specializations"]},
        as_json=as_json,
    )


@app.command()
def community(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Ambassador and advisory roles."""
    doc = _doc()
    _emit(ctx, lambda: _render().community(doc), doc["leadership"], as_json=as_json)


@app.command()
def papers(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """The doctorate and the peer-reviewed publications, with their code."""
    doc = _doc()
    _emit(ctx, lambda: _render().papers(doc), {"thesis": doc["thesis"], "papers": doc["papers"]}, as_json=as_json)


@app.command()
def projects(ctx: typer.Context, limit: LimitOption = 6, as_json: JsonOption = False) -> None:
    """Open-source repositories and video series; --limit bounds each list."""
    doc = _doc()
    payload: ProjectsPayload = {
        "open_source": doc["open_source"][:limit],
        "youtube_series": doc["youtube_series"][:limit],
    }
    _emit(ctx, lambda: _render().projects(payload), payload, as_json=as_json)


@app.command()
def sites(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Interactive tools published alongside the writing."""
    doc = _doc()
    _emit(ctx, lambda: _render().sites(doc), doc["site_pages"], as_json=as_json)


# Named for the command it is, not for the function: `articles` is the selection
# module this body reads.
@app.command("articles")
def list_articles(ctx: typer.Context, limit: LimitOption = 6, as_json: JsonOption = False) -> None:
    """The most recent writing."""
    from fmind import articles

    doc = _doc()
    posts = articles.latest(doc["articles"], limit=limit)
    footer = f"{len(doc['articles'])} published · {doc['metadata']['site_url'].rstrip('/')}/articles/"
    _emit(ctx, lambda: _render().articles(posts, footer=footer), posts, as_json=as_json)


@app.command(epilog="Examples: fmind search agent security  •  fmind search --tag MLOps --limit 5 --json")
def search(
    ctx: typer.Context,
    # Optional, so filtering by tag alone needs no empty positional argument; several
    # words need no quotes, so the hint printed by `read` runs as written.
    query: Annotated[
        list[str] | None, typer.Argument(help="Terms to match against titles, summaries, tags and slugs.")
    ] = None,
    tag: Annotated[str | None, typer.Option("--tag", help="Restrict to one of the site's tags, such as Agent.")] = None,
    limit: LimitOption = 10,
    as_json: JsonOption = False,
) -> None:
    """Find articles by term, newest match first."""
    from fmind import articles

    doc = _doc()
    if tag is not None:
        names = [entry["name"] for entry in doc["tags"]]
        if tag.lower() not in {name.lower() for name in names}:
            raise _fail(f"unknown tag {tag!r}; choose one of: {', '.join(names)}")
    found = articles.search(doc["articles"], " ".join(query or []), tag=tag, limit=limit)
    footer = f"{len(found)} shown · {len(doc['articles'])} published · fmind read <slug> opens one"
    _emit(ctx, lambda: _render().articles(found, footer=footer), found, as_json=as_json)


@app.command(epilog="Examples: fmind read <slug>  •  fmind read <slug> --raw  •  fmind read <slug> --json")
def read(
    ctx: typer.Context,
    slug: Annotated[str, typer.Argument(help="Article slug, or enough of it to be unambiguous.")],
    raw: Annotated[bool, typer.Option("--raw", help="Print the Markdown source instead of rendering it.")] = False,
    as_json: JsonOption = False,
) -> None:
    """Read one article in the terminal, from its published Markdown. Pages via $PAGER (default less, LESS=FRX)."""
    import shlex

    from fmind import articles
    from fmind.api import FmindError, load_article

    wanted = slug.strip().lower()
    if not wanted:
        raise typer.BadParameter("slug must not be empty", param_hint="SLUG")
    doc = _doc()
    matches = articles.candidates(doc["articles"], wanted)
    if not matches:
        # Quote only what the shell would split or expand, and separate leading `-` tokens.
        terms = slug.split()
        hint_args = ["search", "--", *terms] if any(term.startswith("-") for term in terms) else ["search", *terms]
        raise _fail(f"no article matches {slug!r}; try: fmind {shlex.join(hint_args)}")
    if len(matches) > 1:
        listed = ", ".join(matches[:10])
        suffix = f", … (+{len(matches) - 10} more)" if len(matches) > 10 else ""
        raise _fail(f"{slug!r} matches {len(matches)} articles: {listed}{suffix}")
    resolved = matches[0]
    try:
        markdown = load_article(resolved)
    except FmindError as error:
        raise _fail(str(error)) from error
    post = articles.by_slug(doc["articles"], resolved)
    if raw and not (as_json or ctx.find_root().params["as_json"]):
        _write(markdown)
        return
    # The fetched article wins over any same-named field in the index entry.
    payload = {**(post or {}), "slug": resolved, "markdown": markdown}
    _emit(ctx, lambda: _render().article_body(markdown), payload, as_json=as_json, page=True)


@app.command("tags")
def list_tags(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """The article tags that search --tag accepts."""
    doc = _doc()
    _emit(ctx, lambda: _render().tags(doc), doc["tags"], as_json=as_json)


@app.command("news", epilog="Examples: fmind news --limit 7  •  fmind news agent security --json")
def list_news(
    ctx: typer.Context,
    query: Annotated[
        list[str] | None,
        typer.Argument(help="Terms to match against link titles, domains, summaries, URLs, and edition dates/topics."),
    ] = None,
    limit: Annotated[
        int | None,
        typer.Option("--limit", min=1, max=200, help="How many editions to show: 1 by default, 10 with terms."),
    ] = None,
    as_json: JsonOption = False,
) -> None:
    """Daily curated links, newest edition first; terms keep only matching links."""
    from fmind import news
    from fmind.api import FmindError, load_news

    try:
        archive = load_news()
    except FmindError as error:
        raise _fail(str(error)) from error
    terms = " ".join(query or [])
    # Today's edition is the common read; a search looks further back by default.
    count = limit if limit is not None else (10 if terms.strip() else 1)
    found = news.search(archive["editions"], terms, limit=count)
    footer = f"{len(found)} shown · {len(archive['editions'])} editions · {archive['url']}"
    _emit(ctx, lambda: _render().news(found, footer=footer), found, as_json=as_json)


@app.command()
def hire(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """What can be booked right now."""
    doc = _doc()
    _emit(ctx, lambda: _render().hire(doc), doc["services"], as_json=as_json)


@app.command()
def mcp(ctx: typer.Context) -> None:
    """Serve the website's MCP tools, resources, and prompts over protocol-only stdio (uses FMIND_PROFILE_URL)."""
    import asyncio

    from fmind.api import FmindError

    if ctx.find_root().params["as_json"]:
        raise typer.BadParameter("mcp uses protocol-only stdio; --json applies to portfolio commands")
    try:
        from fmind.mcp import serve
    except ImportError as error:
        root = error.name.split(".", 1)[0] if isinstance(error, ModuleNotFoundError) and error.name else ""
        if isinstance(error, ModuleNotFoundError) and (
            error.name == "fmind.mcp" or root in {"httpx2", "mcp", "mcp_types"}
        ):
            raise _fail("MCP support is not installed; run: uv tool install --upgrade 'fmind[mcp]'") from error
        raise _fail(
            "MCP support could not be loaded; reinstall with: uv tool install --upgrade 'fmind[mcp]'"
        ) from error
    try:
        asyncio.run(serve())
    except FmindError as error:
        raise _fail(str(error)) from error
