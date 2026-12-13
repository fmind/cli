"""Command surface, mirroring the sections of www.fmind.dev."""

import asyncio
import json
import shlex
import sys
from collections.abc import Callable
from typing import Annotated

import typer
from rich.console import Console, RenderableType

from fmind import api, articles, news, render
from fmind.models import Profile, ProjectsPayload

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
    color: Annotated[
        bool | None, typer.Option("--color/--no-color", help="Force or suppress ANSI colour; auto by default.")
    ] = None,
    _v: Annotated[bool, typer.Option("--version", callback=_version, is_eager=True, help="Show the version.")] = False,
) -> None:
    del color  # read via ctx.find_root().params["color"]
    if ctx.invoked_subcommand is None:
        # A bare `fmind` works like a business card; `--help` lists everything else.
        whoami(ctx)
        if not as_json:
            _console(ctx).print("\nfmind --help lists every command.", style="dim")


def _fail(message: str) -> typer.Exit:
    """Report a clear one-line error on stderr and end the command."""
    message = api.CONTROL_PATTERN.sub(lambda match: ascii(match.group())[1:-1], message)
    message = message.encode("utf-8", errors="backslashreplace").decode("utf-8")
    typer.echo(f"fmind: {' '.join(message.split())}", err=True)
    return typer.Exit(code=1)


def _doc() -> Profile:
    """Load the profile, reporting a clear error instead of a traceback."""
    try:
        return api.load_profile()
    except api.FmindError as error:
        raise _fail(str(error)) from error


def _console(ctx: typer.Context) -> Console:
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
) -> None:
    """Print either the rendered section or its JSON data."""
    if as_json or ctx.find_root().params["as_json"]:
        # json.dumps escapes C0 controls but not DEL or C1 (such as CSI); fields the
        # renderer does not validate still reach the terminal, so escape those too.
        compact = not bool(getattr(sys.stdout, "isatty", lambda: False)())
        separators = (",", ":") if compact else None
        text = json.dumps(
            payload,
            ensure_ascii=False,
            allow_nan=False,
            indent=None if compact else 2,
            separators=separators,
        )
        _write(api.CONTROL_PATTERN.sub(lambda match: f"\\u{ord(match.group()):04x}", text) + "\n")
        return
    # Trim on terminals too: forced colour (--color, FORCE_COLOR) makes Rich treat a
    # pipe or file as a terminal, and line-end padding is invisible on a real one.
    try:
        _console(ctx).print(render.Trimmed(body()), crop=False)
    except api.FmindError as error:
        raise _fail(str(error)) from error


@app.command()
def whoami(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Name, headline, location, featured experience, availability, and contact."""
    doc = _doc()
    _emit(
        ctx,
        lambda: render.whoami(doc),
        {"metadata": doc["metadata"], "experience": doc["experience"][:1], "services": doc["services"]},
        as_json=as_json,
    )


@app.command()
def about(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """The biography, as published on the site."""
    doc = _doc()
    _emit(ctx, lambda: render.about(doc), doc["biography"], as_json=as_json)


@app.command()
def skills(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Core expertise, as published on the site."""
    doc = _doc()
    _emit(ctx, lambda: render.skills(doc), doc["expertise"], as_json=as_json)


@app.command()
def experiences(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Engagements in the order published by the website."""
    doc = _doc()
    _emit(ctx, lambda: render.experiences(doc), doc["experience"], as_json=as_json)


@app.command()
def certifications(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Certifications, the PhD, and specializations."""
    doc = _doc()
    # Every credential is listed with its state spelled out, the way the website
    # spells it; `--json` and jq narrow the list better than a flag could.
    _emit(
        ctx,
        lambda: render.certifications(doc),
        {"certifications": doc["certifications"], "thesis": doc["thesis"], "specializations": doc["specializations"]},
        as_json=as_json,
    )


@app.command()
def community(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Ambassador and advisory roles."""
    doc = _doc()
    _emit(ctx, lambda: render.community(doc), doc["leadership"], as_json=as_json)


@app.command()
def papers(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """The doctorate and the peer-reviewed publications, with their code."""
    doc = _doc()
    _emit(ctx, lambda: render.papers(doc), {"thesis": doc["thesis"], "papers": doc["papers"]}, as_json=as_json)


@app.command()
def projects(ctx: typer.Context, limit: LimitOption = 6, as_json: JsonOption = False) -> None:
    """Open-source repositories and video series; --limit bounds each list."""
    doc = _doc()
    payload: ProjectsPayload = {
        "open_source": doc["open_source"][:limit],
        "youtube_series": doc["youtube_series"][:limit],
    }
    _emit(ctx, lambda: render.projects(payload), payload, as_json=as_json)


@app.command()
def sites(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """Interactive tools published alongside the writing."""
    doc = _doc()
    _emit(ctx, lambda: render.sites(doc), doc["site_pages"], as_json=as_json)


# Named for the command it is, not for the function: `articles` is the selection
# module this body reads.
@app.command("articles")
def list_articles(ctx: typer.Context, limit: LimitOption = 6, as_json: JsonOption = False) -> None:
    """The most recent writing."""
    doc = _doc()
    posts = articles.latest(doc["articles"], limit=limit)
    footer = f"{len(doc['articles'])} published"
    footer_url = f"{doc['metadata']['site_url'].rstrip('/')}/articles/"
    _emit(ctx, lambda: render.articles(posts, footer=footer, footer_url=footer_url), posts, as_json=as_json)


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
    doc = _doc()
    if tag is not None:
        names = [entry["name"] for entry in doc["tags"]]
        if tag.lower() not in {name.lower() for name in names}:
            raise _fail(f"unknown tag {tag!r}; choose one of: {', '.join(names)}")
    found = articles.search(doc["articles"], " ".join(query or []), tag=tag, limit=limit)
    footer = f"{len(found)} shown · {len(doc['articles'])} published · fmind read <slug> opens one"
    _emit(ctx, lambda: render.articles(found, footer=footer), found, as_json=as_json)


@app.command(epilog="Examples: fmind read <slug>  •  fmind read <slug> --raw  •  fmind read <slug> --json")
def read(
    ctx: typer.Context,
    slug: Annotated[str, typer.Argument(help="Article slug, or enough of it to be unambiguous.")],
    raw: Annotated[bool, typer.Option("--raw", help="Print the Markdown source instead of rendering it.")] = False,
    as_json: JsonOption = False,
) -> None:
    """Read one article in the terminal, from its published Markdown."""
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
        markdown = api.load_article(resolved)
    except api.FmindError as error:
        raise _fail(str(error)) from error
    post = articles.by_slug(doc["articles"], resolved)
    if raw and not (as_json or ctx.find_root().params["as_json"]):
        _write(markdown)
        return
    # The fetched article wins over any same-named field in the index entry.
    payload = {**(post or {}), "slug": resolved, "markdown": markdown}
    _emit(ctx, lambda: render.article_body(markdown), payload, as_json=as_json)


@app.command("tags")
def list_tags(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """The article tags that search --tag accepts."""
    doc = _doc()
    _emit(ctx, lambda: render.tags(doc), doc["tags"], as_json=as_json)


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
    try:
        archive = api.load_news()
    except api.FmindError as error:
        raise _fail(str(error)) from error
    terms = " ".join(query or [])
    # Today's edition is the common read; a search looks further back by default.
    count = limit if limit is not None else (10 if terms.strip() else 1)
    found = news.search(archive["editions"], terms, limit=count)
    footer = f"{len(found)} shown · {len(archive['editions'])} editions"
    _emit(ctx, lambda: render.news(found, footer=footer, footer_url=archive["url"]), found, as_json=as_json)


@app.command()
def hire(ctx: typer.Context, as_json: JsonOption = False) -> None:
    """What can be booked right now."""
    doc = _doc()
    _emit(ctx, lambda: render.hire(doc), doc["services"], as_json=as_json)


@app.command()
def mcp(ctx: typer.Context) -> None:
    """Serve the website's MCP tools, resources, and prompts over protocol-only stdio (uses FMIND_PROFILE_URL)."""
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
    except api.FmindError as error:
        raise _fail(str(error)) from error
