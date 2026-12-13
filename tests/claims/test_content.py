"""Content

Default list limits, article search and reading, daily news filtering, and clean refusals.
"""

import json

from pytest_claims import claim, record, step

from tests.claims.conftest import RunCLI, SiteFixture


@claim(id="CONTENT-LIMITS", tags=("cli", "content", "json"))
def test_default_limits_and_bounds(run_cli: RunCLI, site_server: SiteFixture) -> None:
    """List commands apply bounded defaults and accept explicit limits.

    The `articles`, `search`, `projects`, and `news` commands return bounded default slices and accept explicit
    `--limit` values between the minimum and maximum bounds.
    """
    base_article = site_server.profile["articles"][0]
    site_server.profile["articles"] = [
        {
            **base_article,
            "slug": f"post-{i:02d}",
            "title": f"Agent Post {i:02d}",
            "date": f"2024-08-{i + 1:02d}T00:00:00Z",
        }
        for i in range(12)
    ]
    base_repo = site_server.profile["open_source"][0]
    base_series = site_server.profile["youtube_series"][0]
    site_server.profile["open_source"] = [{**base_repo, "title": f"repo-{i}"} for i in range(8)]
    site_server.profile["youtube_series"] = [{**base_series, "title": f"series-{i}"} for i in range(8)]

    base_edition = site_server.news["editions"][0]
    site_server.news["editions"] = [
        {
            **base_edition,
            "slug": f"2024-08-{i + 1:02d}",
            "date": f"2024-08-{i + 1:02d}",
            "title": f"August {i + 1}, 2024",
        }
        for i in range(12)
    ]

    with step("Verify default JSON counts for `articles`, `search`, `projects`, and `news`"):
        articles_res = run_cli("articles", "--json")
        assert articles_res.returncode == 0, articles_res.stderr
        assert articles_res.stderr == ""
        articles_default = len(json.loads(articles_res.stdout))
        assert articles_default == 6

        search_res = run_cli("search", "agent", "--json")
        assert search_res.returncode == 0, search_res.stderr
        assert search_res.stderr == ""
        search_default = len(json.loads(search_res.stdout))
        assert search_default == 10

        projects_res = run_cli("projects", "--json")
        assert projects_res.returncode == 0, projects_res.stderr
        assert projects_res.stderr == ""
        projects_payload = json.loads(projects_res.stdout)
        assert len(projects_payload["open_source"]) == 6
        assert len(projects_payload["youtube_series"]) == 6

        news_res = run_cli("news", "--json")
        assert news_res.returncode == 0, news_res.stderr
        assert news_res.stderr == ""
        news_default = len(json.loads(news_res.stdout))
        assert news_default == 1

        news_search_res = run_cli("news", "agent", "--json")
        assert news_search_res.returncode == 0, news_search_res.stderr
        assert news_search_res.stderr == ""
        news_search_default = len(json.loads(news_search_res.stdout))
        assert news_search_default == 10

    with step("Verify explicit `--limit` minimum and maximum boundary values succeed"):
        low = run_cli("articles", "--limit", "1", "--json")
        assert low.returncode == 0, low.stderr
        assert low.stderr == ""
        assert len(json.loads(low.stdout)) == 1

        high = run_cli("articles", "--limit", "200", "--json")
        assert high.returncode == 0, high.stderr
        assert high.stderr == ""
        assert len(json.loads(high.stdout)) == 12

    record(
        articles_default_limit=articles_default,
        search_default_limit=search_default,
        projects_default_limit_per_list=len(projects_payload["open_source"]),
        news_default_editions=news_default,
        news_search_default_editions=news_search_default,
        limit_flag_min=1,
        limit_flag_max=200,
    )


@claim(id="CONTENT-SEARCH", tags=("cli", "content"))
def test_search_matches_terms_and_tags_and_rejects_unknown_tag(run_cli: RunCLI) -> None:
    """Article search matches terms and tags case-insensitively and rejects unknown tags.

    `fmind tags` prints `search --tag` hints, `fmind search` requires all query terms and matches `--tag`
    case-insensitively, and an unknown `--tag` fails closed listing published tags.
    """
    with step("List published tags and filter articles by multiple terms plus case-insensitive `--tag`"):
        tags_out = run_cli("--no-color", "tags")
        assert tags_out.returncode == 0, tags_out.stderr
        assert tags_out.stderr == ""
        assert "fmind search --tag LLM" in tags_out.stdout

        found = run_cli("--no-color", "search", "older", "llm", "--tag", "llm")
        assert found.returncode == 0, found.stderr
        assert found.stderr == ""
        assert "Older" in found.stdout
        assert "Newer" not in found.stdout

    with step("Reject an unknown `--tag` with a one-line stderr error listing valid tags"):
        bad = run_cli("--no-color", "search", "--tag", "UnknownTag")
        assert bad.returncode == 1
        assert bad.stdout == ""
        assert bad.stderr.startswith("fmind: ")
        assert "unknown tag 'UnknownTag'" in bad.stderr
        assert "Agent, LLM" in bad.stderr
        assert "Traceback" not in bad.stderr
        assert len(bad.stderr.splitlines()) == 1

    record(unknown_tag_exit_code=bad.returncode)


@claim(id="CONTENT-READ", tags=("cli", "content"))
def test_read_resolves_partial_slugs_and_refuses_missing_or_ambiguous_slugs(
    run_cli: RunCLI, site_server: SiteFixture
) -> None:
    """Article reading resolves unique partial slugs and fails cleanly on misses.

    `fmind read` renders terminal prose or emits raw Markdown via `--raw`, suggests a shell-safe `fmind search`
    command on misses, and truncates long ambiguous slug lists.
    """
    with step("Read a unique partial slug in both rendered terminal and `--raw` Markdown modes"):
        rendered = run_cli("--no-color", "read", "new")
        assert rendered.returncode == 0, rendered.stderr
        assert rendered.stderr == ""
        assert "The body of the article." in rendered.stdout

        raw = run_cli("read", "new", "--raw")
        assert raw.returncode == 0, raw.stderr
        assert raw.stderr == ""
        assert raw.stdout.startswith("# Newer")
        assert "The body of the article." in raw.stdout

    with step("Refuse a missing dash-prefixed slug with a shell-safe `fmind search --` hint"):
        miss = run_cli("read", "--", "--draft")
        assert miss.returncode == 1
        assert miss.stdout == ""
        assert miss.stderr.startswith("fmind: ")
        assert "fmind search -- --draft" in miss.stderr
        assert "Traceback" not in miss.stderr
        assert len(miss.stderr.splitlines()) == 1

    with step("Refuse an ambiguous partial slug and truncate the candidate list"):
        base_article = site_server.profile["articles"][0]
        site_server.profile["articles"] = [{**base_article, "slug": f"newer-{i:02d}"} for i in range(12)]
        ambiguous = run_cli("read", "newer")
        assert ambiguous.returncode == 1
        assert ambiguous.stdout == ""
        assert ambiguous.stderr.startswith("fmind: ")
        assert "matches 12 articles" in ambiguous.stderr
        assert "(+2 more)" in ambiguous.stderr
        assert "Traceback" not in ambiguous.stderr
        assert len(ambiguous.stderr.splitlines()) == 1

    record(ambiguous_slug_max_listed=10, missing_slug_exit_code=miss.returncode)


@claim(id="CONTENT-NEWS", tags=("cli", "content"))
def test_news_shows_latest_by_default_and_filters_older_editions(run_cli: RunCLI) -> None:
    """Daily news shows the latest edition by default and filters older editions by query.

    `fmind news` returns only the newest edition when unfiltered, searches older editions keeping only links
    matching all terms, and exits cleanly when nothing matches.
    """
    with step("Show only the latest edition when called without query terms"):
        latest = run_cli("--no-color", "news")
        assert latest.returncode == 0, latest.stderr
        assert latest.stderr == ""
        assert "August 16, 2024" in latest.stdout
        assert "Summit" not in latest.stdout
        assert "July 1, 2024" not in latest.stdout

    with step("Search older editions with multiple terms and keep only matching links"):
        filtered = run_cli("--no-color", "news", "supply", "chain")
        assert filtered.returncode == 0, filtered.stderr
        assert filtered.stderr == ""
        assert "July 1, 2024" in filtered.stdout
        assert "Security" in filtered.stdout
        assert "Agents" not in filtered.stdout

    with step("Exit cleanly with an empty-match notice when no news edition matches"):
        empty = run_cli("--no-color", "news", "nonexistent-topic")
        assert empty.returncode == 0, empty.stderr
        assert empty.stderr == ""
        assert empty.stdout == "no news edition matches\n"

    record(news_default_editions=1, empty_search_exit_code=empty.returncode)
