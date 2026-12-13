"""CLI

Identity card, offline version, live origin fetching, JSON piping, and terminal color control.
"""

import json
from importlib.metadata import version

from pytest_claims import claim, record, step

from tests.claims.conftest import RunCLI, SiteFixture


@claim(id="CLI-IDENTITY", tags=("cli",))
def test_bare_cli_renders_whoami_card_and_bare_json(run_cli: RunCLI) -> None:
    """Bare invocation renders the identity card and omits hints in JSON mode.

    Running `fmind` without a subcommand renders the `whoami` card with the featured role and a `fmind --help`
    footer, while bare `fmind --json` emits compact single-line JSON without the footer.
    """
    with step("Run bare `fmind --no-color` and check identity, featured role, and help hint"):
        bare = run_cli("--no-color")
        assert bare.returncode == 0, bare.stderr
        assert bare.stderr == ""
        assert "Alex Example" in bare.stdout
        assert "Current Company" in bare.stdout
        assert "Past Company" not in bare.stdout
        assert bare.stdout.rstrip().endswith("fmind --help lists every command.")

    with step("Run bare `fmind --json` and confirm single-line JSON with no help hint"):
        bare_json = run_cli("--json")
        assert bare_json.returncode == 0, bare_json.stderr
        assert bare_json.stderr == ""
        assert len(bare_json.stdout.splitlines()) == 1
        assert "fmind --help" not in bare_json.stdout
        payload = json.loads(bare_json.stdout)
        assert payload["metadata"]["name"] == "Alex Example"
        assert len(payload["experience"]) == 1

    record(
        whoami_featured_experiences=len(payload["experience"]),
        bare_json_output_lines=len(bare_json.stdout.splitlines()),
    )


@claim(id="CLI-VERSION", tags=("cli",))
def test_version_flag_stays_offline(invoke_cli: RunCLI) -> None:
    """Version output works offline without contacting the origin.

    Passing `--version` prints the installed `fmind` package version and exits cleanly without reading
    `FMIND_PROFILE_URL`.
    """
    ver = invoke_cli("--version")
    assert ver.returncode == 0, ver.stderr
    assert ver.stderr == ""
    assert ver.stdout.strip() == f"fmind {version('fmind')}"
    record(version_exit_code=ver.returncode, requires_network=False)


@claim(id="CLI-LIVE", tags=("cli",))
def test_live_origin_has_no_local_cache(run_cli: RunCLI, site_server: SiteFixture) -> None:
    """Commands fetch live origin data with no local cache.

    Changes to `/api/profile`, `/api/news`, and article Markdown at `FMIND_PROFILE_URL` appear immediately on the
    next command with no refresh flag.
    """
    with step("Mutate `/api/profile` and verify `fmind experiences` updates immediately"):
        before = run_cli("--no-color", "experiences")
        assert before.returncode == 0, before.stderr
        assert before.stderr == ""
        assert "CURRENT COMPANY" in before.stdout

        site_server.profile["experience"][0]["company"] = "Updated Company"
        after = run_cli("--no-color", "experiences")
        assert after.returncode == 0, after.stderr
        assert after.stderr == ""
        assert "UPDATED COMPANY" in after.stdout
        assert "CURRENT COMPANY" not in after.stdout

    with step("Mutate `/api/news` and verify `fmind news` updates immediately"):
        news_before = run_cli("--no-color", "news")
        assert news_before.returncode == 0, news_before.stderr
        assert news_before.stderr == ""
        assert "Agents" in news_before.stdout

        site_server.news["editions"][0]["items"][0]["title"] = "Fresh Agents"
        news_after = run_cli("--no-color", "news")
        assert news_after.returncode == 0, news_after.stderr
        assert news_after.stderr == ""
        assert "Fresh Agents" in news_after.stdout
        assert "\nAgents\n" not in news_after.stdout

    with step("Mutate `/articles/newer.md` and verify `fmind read` updates immediately"):
        article_before = run_cli("read", "newer", "--raw")
        assert article_before.returncode == 0, article_before.stderr
        assert article_before.stderr == ""
        assert "The body of the article." in article_before.stdout

        site_server.articles["newer"] = "# Newer\n\nUpdated article body.\n"
        article_after = run_cli("read", "newer", "--raw")
        assert article_after.returncode == 0, article_after.stderr
        assert article_after.stderr == ""
        assert "Updated article body." in article_after.stdout
        assert "The body of the article." not in article_after.stdout

    record(uses_local_cache=False, live_endpoints=["/api/profile", "/api/news", "/articles/<slug>.md"])


@claim(id="CLI-JSON", tags=("cli", "json"))
def test_piped_json_preserves_extra_fields_overrides_raw_and_omits_ansi(
    run_cli: RunCLI, site_server: SiteFixture
) -> None:
    """Piped JSON output is compact, preserves extra fields, and overrides raw mode.

    `--json` works before or after subcommands, preserves unknown upstream fields, overrides `read --raw`, and
    never emits ANSI escape sequences even when color is forced.
    """
    site_server.profile["metadata"]["future_field"] = "v2-extra"

    with step("Emit compact single-line JSON before the subcommand under `FORCE_COLOR=1` with pass-through fields"):
        identity = run_cli("--json", "whoami", env_overrides={"FORCE_COLOR": "1", "TERM": "xterm-256color"})
        assert identity.returncode == 0, identity.stderr
        assert identity.stderr == ""
        assert "\x1b" not in identity.stdout
        assert len(identity.stdout.splitlines()) == 1
        assert json.loads(identity.stdout)["metadata"]["future_field"] == "v2-extra"

    with step("Emit compact single-line JSON after `read --raw` under `--color`"):
        article_json = run_cli("--color", "read", "newer", "--raw", "--json")
        assert article_json.returncode == 0, article_json.stderr
        assert article_json.stderr == ""
        assert "\x1b" not in article_json.stdout
        assert len(article_json.stdout.splitlines()) == 1
        payload = json.loads(article_json.stdout)
        assert payload["slug"] == "newer"
        assert payload["markdown"].startswith("# Newer")

    record(
        piped_json_lines=len(identity.stdout.splitlines()),
        ansi_escapes_in_json=False,
        json_overrides_raw_flag=True,
    )


@claim(id="CLI-COLOR", tags=("cli",))
def test_no_color_and_env_suppress_ansi_under_force_color(run_cli: RunCLI) -> None:
    """Color suppression strips all ANSI escapes even when color is forced.

    Passing `--no-color` or setting `NO_COLOR` disables all terminal escape sequences even when `FORCE_COLOR=1`
    is set.
    """
    forced_env = {"FORCE_COLOR": "1", "TERM": "xterm-256color"}

    with step("Confirm `FORCE_COLOR=1` emits ANSI escapes without suppression"):
        coloured = run_cli("whoami", env_overrides=forced_env)
        assert coloured.returncode == 0, coloured.stderr
        assert coloured.stderr == ""
        assert "Alex Example" in coloured.stdout
        assert "\x1b[" in coloured.stdout

    with step("Confirm `--no-color` and `NO_COLOR=1` strip all escapes while preserving content"):
        flag_off = run_cli("--no-color", "whoami", env_overrides=forced_env)
        assert flag_off.returncode == 0, flag_off.stderr
        assert flag_off.stderr == ""
        assert "Alex Example" in flag_off.stdout
        assert "\x1b" not in flag_off.stdout

        env_off = run_cli("whoami", env_overrides={**forced_env, "NO_COLOR": "1"})
        assert env_off.returncode == 0, env_off.stderr
        assert env_off.stderr == ""
        assert "Alex Example" in env_off.stdout
        assert "\x1b" not in env_off.stdout

    record(force_color_emits_ansi=True, suppressed_color_emits_ansi=False)
