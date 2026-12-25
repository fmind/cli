package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/cli/v7/internal/api"
	"github.com/fmind/cli/v7/internal/content"
	"github.com/fmind/cli/v7/internal/mcpbridge"
	"github.com/fmind/cli/v7/internal/render"
)

func timeoutFlag(local bool) *cli.DurationFlag {
	return &cli.DurationFlag{
		Name:      "timeout",
		Local:     local,
		Value:     api.Timeout,
		Usage:     "Per-request timeout (e.g. 15s, 30s).",
		Validator: validateTimeout,
	}
}

func dataFlags() []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{
			Name:  "json",
			Usage: "Emit a top-level JSON object on stdout and JSON error envelopes on stderr.",
		},
		&cli.StringFlag{
			Name:      "color",
			Value:     "auto",
			Usage:     "Control ANSI color output (auto, always, never).",
			Validator: validateColorMode,
		},
		&cli.BoolFlag{
			Name:  "no-color",
			Usage: "Disable ANSI color output.",
		},
		timeoutFlag(false),
	}
}

func isNonJSONCommand(c *cli.Command) bool {
	if c == c.Root() {
		first := c.Args().First()
		if first == "completion" || first == "help" {
			return true
		}
	}
	return c.Name == "mcp" || c.Name == "completion" || c.Name == "help" || c.Bool("version")
}

func validateRootBefore(ctx context.Context, c *cli.Command, env *runEnv) (context.Context, error) {
	if c.Bool("version") {
		if c.Args().Len() > 0 {
			return ctx, cli.Exit(fmt.Errorf("unexpected argument with --version: %s", c.Args().First()), exitUsage)
		}
		if c.Bool("json") {
			return ctx, cli.Exit(errors.New("--json cannot be used with --version"), exitUsage)
		}
		if err := writeOut(env.stdout, fmt.Sprintf("fmind %s\n", env.version)); err != nil {
			return ctx, err
		}
		return ctx, errVersionPrinted
	}
	if c.Args().First() == "completion" {
		if c.IsSet("json") {
			return ctx, cli.Exit(errors.New("completion outputs shell scripts; --json applies to portfolio commands"), exitUsage)
		}
		if c.IsSet("color") || c.IsSet("no-color") {
			return ctx, cli.Exit(errors.New("completion outputs shell scripts; --color applies to portfolio commands"), exitUsage)
		}
	}
	return ctx, nil
}

func newRootCommand(env *runEnv, flags *runFlags) *cli.Command {
	capture := func(c *cli.Command) {
		if c == nil || flags == nil {
			return
		}
		flags.asJSON = !isNonJSONCommand(c) && effectiveBool(c, "json")
	}
	onUsage := func(_ context.Context, _ *cli.Command, err error, _ bool) error {
		return cli.Exit(err, exitUsage)
	}
	cmd := &cli.Command{
		Name:                  "fmind",
		Usage:                 "Read Médéric Hurier's (Fmind) portfolio and daily news from the terminal",
		Description:           "Every command is read-only and renders live documents from https://www.fmind.dev with no local cache. Without a command, show the whoami card. Use mcp for the stdio MCP bridge.\n\nData commands emit a top-level JSON object with --json and JSON error envelopes on stderr (error_code, message, optional hint). Environment: FMIND_PROFILE_URL overrides the origin; NO_COLOR, CLICOLOR=0, FORCE_COLOR, and CLICOLOR_FORCE control color.\n\nExit codes: 0 ok, 1 failure, 2 usage, 130 interrupt, 143 term.",
		HideVersion:           true,
		EnableShellCompletion: true,
		Writer:                env.stdout,
		ErrWriter:             env.stderr,
		ExitErrHandler:        func(_ context.Context, _ *cli.Command, _ error) {},
		OnUsageError:          onUsage,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "json",
				Local: true,
				Usage: "Emit a top-level JSON object on stdout and JSON error envelopes on stderr.",
			},
			&cli.StringFlag{
				Name:      "color",
				Local:     true,
				Value:     "auto",
				Usage:     "Control ANSI color output (auto, always, never).",
				Validator: validateColorMode,
			},
			&cli.BoolFlag{
				Name:  "no-color",
				Local: true,
				Usage: "Disable ANSI color output.",
			},
			timeoutFlag(true),
			&cli.BoolFlag{
				Name:  "version",
				Local: true,
				Usage: "Show the version.",
			},
		},
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			return validateRootBefore(ctx, c, env)
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() > 0 {
				return cli.Exit(fmt.Errorf("unknown command: %s", c.Args().First()), exitUsage)
			}
			if err := runWhoami(ctx, c, env); err != nil {
				return err
			}
			if !effectiveBool(c, "json") {
				colored := render.ResolveColor(env.stdout, effectiveColor(c), effectiveBool(c, "no-color"))
				return writeOut(env.stdout, "\n"+render.Dim("fmind --help lists every command.", colored)+"\n")
			}
			return nil
		},
	}

	cmd.Commands = allSubcommands(env, onUsage)
	attachFlagCapture(cmd, capture)
	return cmd
}

func resolveProfileURL() string {
	if v, ok := os.LookupEnv("FMIND_PROFILE_URL"); ok {
		return v
	}
	return api.DefaultProfileURL
}

func withClient(c *cli.Command, env *runEnv, fn func(*api.Client) error) error {
	client := api.NewClient(resolveProfileURL(), effectiveDuration(c, "timeout"), env.version)
	defer client.Close()
	return fn(client)
}

func allSubcommands(env *runEnv, onUsage cli.OnUsageErrorFunc) []*cli.Command {
	return []*cli.Command{
		simpleCommand("whoami", "Identity, location, experience, availability, and links.", "Read-only. --json keys: metadata, experience (featured entry), services.\n\nExamples: fmind whoami · fmind whoami --json · fmind whoami --color=never", onUsage, func(ctx context.Context, c *cli.Command) error {
			return runWhoami(ctx, c, env)
		}),
		simpleCommand("about", "The biography, as published on the site.", "Read-only. --json keys: biography.\n\nExamples: fmind about · fmind about --json", onUsage, func(ctx context.Context, c *cli.Command) error {
			return withClient(c, env, func(client *api.Client) error {
				doc, err := client.LoadProfile(ctx)
				if err != nil {
					return err
				}
				return emit(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) (string, error) {
					return render.About(doc, opts)
				}, map[string]any{"biography": doc.RawSlice("biography", -1)})
			})
		}),
		sectionCommand("skills", "Core expertise, as published on the site.", "Read-only. --json keys: expertise.\n\nExamples: fmind skills · fmind skills --json", env, onUsage, render.Skills, func(doc *api.Profile) any { return map[string]any{"expertise": doc.RawSlice("expertise", -1)} }),
		sectionCommand("experiences", "Engagements in the order published by the website.", "Read-only. --json keys: experience.\n\nExamples: fmind experiences · fmind experiences --json", env, onUsage, render.Experiences, func(doc *api.Profile) any { return map[string]any{"experience": doc.RawSlice("experience", -1)} }),
		sectionCommand("certifications", "Certifications, the PhD, and specializations.", "Read-only. --json keys: certifications, thesis, specializations.\n\nExamples: fmind certifications · fmind certifications --json", env, onUsage, render.Certifications, func(doc *api.Profile) any {
			return map[string]any{
				"certifications":  doc.RawSlice("certifications", -1),
				"thesis":          doc.Raw["thesis"],
				"specializations": doc.RawSlice("specializations", -1),
			}
		}),
		sectionCommand("community", "Ambassador and advisory roles.", "Read-only. --json keys: leadership.\n\nExamples: fmind community · fmind community --json", env, onUsage, render.Community, func(doc *api.Profile) any { return map[string]any{"leadership": doc.RawSlice("leadership", -1)} }),
		sectionCommand("papers", "Doctorate and peer-reviewed papers, with code links.", "Read-only. --json keys: thesis, papers.\n\nExamples: fmind papers · fmind papers --json", env, onUsage, render.Papers, func(doc *api.Profile) any {
			return map[string]any{
				"thesis": doc.Raw["thesis"],
				"papers": doc.RawSlice("papers", -1),
			}
		}),
		projectsCommand(env, onUsage),
		sectionCommand("sites", "Interactive tools published alongside the writing.", "Read-only. --json keys: site_pages.\n\nExamples: fmind sites · fmind sites --json", env, onUsage, render.Sites, func(doc *api.Profile) any { return map[string]any{"site_pages": doc.RawSlice("site_pages", -1)} }),
		articlesCommand(env, onUsage),
		readCommand(env, onUsage),
		sectionCommand("tags", "The article tags that articles --tag accepts.", "Read-only. --json keys: tags.\n\nExamples: fmind tags · fmind tags --json", env, onUsage, render.Tags, func(doc *api.Profile) any { return map[string]any{"tags": doc.RawSlice("tags", -1)} }),
		newsCommand(env, onUsage),
		sectionCommand("hire", "What can be booked right now.", "Read-only. --json keys: services.\n\nExamples: fmind hire · fmind hire --json", env, onUsage, render.Hire, func(doc *api.Profile) any { return map[string]any{"services": doc.RawSlice("services", -1)} }),
		mcpCommand(env, onUsage),
	}
}

func sectionCommand(name, usage, desc string, env *runEnv, onUsage cli.OnUsageErrorFunc, renderFn func(*api.Profile, render.Options) string, payloadFn func(*api.Profile) any) *cli.Command {
	return simpleCommand(name, usage, desc, onUsage, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			doc, err := client.LoadProfile(ctx)
			if err != nil {
				return err
			}
			return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
				return renderFn(doc, opts)
			}, payloadFn(doc))
		})
	})
}

func simpleCommand(name, usage, desc string, onUsage cli.OnUsageErrorFunc, action func(context.Context, *cli.Command) error) *cli.Command {
	return &cli.Command{
		Name:         name,
		Usage:        usage,
		Description:  desc,
		Flags:        dataFlags(),
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			return action(ctx, c)
		},
	}
}

func emitPlain(stdout io.Writer, asJSON bool, colorMode string, noColor bool, bodyFn func(render.Options) string, payload any) error {
	return emit(stdout, asJSON, colorMode, noColor, func(opts render.Options) (string, error) {
		return bodyFn(opts), nil
	}, payload)
}

func runWhoami(ctx context.Context, c *cli.Command, env *runEnv) error {
	return withClient(c, env, func(client *api.Client) error {
		doc, err := client.LoadProfile(ctx)
		if err != nil {
			return err
		}
		payload := map[string]any{
			"metadata":   doc.Raw["metadata"],
			"experience": doc.RawSlice("experience", 1),
			"services":   doc.RawSlice("services", -1),
		}
		return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
			return render.Whoami(doc, opts)
		}, payload)
	})
}

func projectsCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "projects",
		Usage:        "Open-source repositories and video series.",
		Description:  "Read-only. --json keys: open_source, open_source_total, youtube_series, youtube_series_total, truncated.\n\nExamples: fmind projects · fmind projects --limit 10 · fmind projects --json",
		OnUsageError: onUsage,
		Flags: append(dataFlags(), &cli.IntFlag{
			Name:      "limit",
			Value:     6,
			Usage:     "How many entries to show.",
			Validator: validateLimit,
		}),
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			limit := c.Int("limit")
			return withClient(c, env, func(client *api.Client) error {
				doc, err := client.LoadProfile(ctx)
				if err != nil {
					return err
				}
				oss := doc.OpenSource[:min(limit, len(doc.OpenSource))]
				yt := doc.YoutubeSeries[:min(limit, len(doc.YoutubeSeries))]
				var footerParts []string
				if len(doc.OpenSource) > 0 {
					footerParts = append(footerParts, fmt.Sprintf("%d/%d open source", len(oss), len(doc.OpenSource)))
				}
				if len(doc.YoutubeSeries) > 0 {
					footerParts = append(footerParts, fmt.Sprintf("%d/%d video series", len(yt), len(doc.YoutubeSeries)))
				}
				footer := strings.Join(footerParts, " · ")
				rawPayload := map[string]any{
					"open_source":          doc.RawSlice("open_source", limit),
					"open_source_total":    len(doc.OpenSource),
					"youtube_series":       doc.RawSlice("youtube_series", limit),
					"youtube_series_total": len(doc.YoutubeSeries),
					"truncated":            len(oss) < len(doc.OpenSource) || len(yt) < len(doc.YoutubeSeries),
				}
				return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
					return render.Projects(api.ProjectsPayload{OpenSource: oss, YoutubeSeries: yt}, footer, opts)
				}, rawPayload)
			})
		},
	}
}

func articlesCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "articles",
		Usage:        "Browse and filter published writing, newest first.",
		ArgsUsage:    "[query...]",
		Description:  "Read-only. Shows 6 recent articles by default or up to 10 matching articles when query terms or --tag are supplied. --json keys: articles, total, truncated.\n\nExamples: fmind articles · fmind articles agent security --tag MLOps --limit 5 · fmind articles --json",
		OnUsageError: onUsage,
		Flags: append(dataFlags(),
			&cli.StringFlag{
				Name:  "tag",
				Usage: "Restrict to one of the site's tags, such as Agent.",
			},
			&cli.IntFlag{
				Name:        "limit",
				HideDefault: true,
				Usage:       "How many entries to show: 6 by default, 10 when filtering.",
			},
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return runArticles(ctx, c, env)
		},
	}
}

func runArticles(ctx context.Context, c *cli.Command, env *runEnv) error {
	limitSet := c.IsSet("limit")
	limit := c.Int("limit")
	if limitSet {
		if err := validateLimit(limit); err != nil {
			return err
		}
	}
	tag := c.String("tag")
	tagSet := c.IsSet("tag")
	terms := strings.Join(c.Args().Slice(), " ")
	filtered := tagSet || strings.TrimSpace(terms) != ""
	count := limit
	if !limitSet {
		if filtered {
			count = 10
		} else {
			count = 6
		}
	}
	return withClient(c, env, func(client *api.Client) error {
		doc, err := client.LoadProfile(ctx)
		if err != nil {
			return err
		}
		if tagSet && !knownTag(doc.Tags, tag) {
			names := make([]string, len(doc.Tags))
			for i, t := range doc.Tags {
				names[i] = t.Name
			}
			return &api.Error{
				Code: "not_found",
				Msg:  fmt.Sprintf("unknown tag '%s'", tag),
				Hint: "Choose one of: " + strings.Join(names, ", "),
			}
		}
		posts, total, footer, footerURL := selectArticles(doc, terms, tag, count, filtered)
		payload := map[string]any{
			"articles":  rawArticles(posts),
			"total":     total,
			"truncated": len(posts) < total,
		}
		return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
			return render.Articles(posts, footer, footerURL, opts)
		}, payload)
	})
}

func selectArticles(doc *api.Profile, terms, tag string, count int, filtered bool) (posts []api.Article, total int, footer, footerURL string) {
	if filtered {
		posts, total = content.SearchArticles(doc.Articles, terms, tag, count)
		return posts, total, fmt.Sprintf("%d shown · %d matched · fmind read <slug> opens one", len(posts), total), ""
	}
	posts = content.LatestArticles(doc.Articles, count)
	return posts, len(doc.Articles), fmt.Sprintf("%d published", len(doc.Articles)), strings.TrimRight(doc.Metadata.SiteURL, "/") + "/articles/"
}

func knownTag(tags []api.Tag, want string) bool {
	for _, t := range tags {
		if strings.EqualFold(t.Name, want) {
			return true
		}
	}
	return false
}

func readCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "read",
		Usage:        "Read one article from its published Markdown.",
		ArgsUsage:    "<slug>",
		Description:  "Read-only. Resolves an exact or unique partial slug. --json overrides --raw and emits article metadata plus slug and markdown.\n\nExamples: fmind read agents-md-speaks-unix · fmind read agents-md --raw · fmind read agents-md --json",
		OnUsageError: onUsage,
		Flags: append(dataFlags(), &cli.BoolFlag{
			Name:  "raw",
			Usage: "Print the Markdown source instead of rendering it.",
		}),
		Action: func(ctx context.Context, c *cli.Command) error {
			return runRead(ctx, c, env)
		},
	}
}

func runRead(ctx context.Context, c *cli.Command, env *runEnv) error {
	if c.Args().Len() == 0 {
		return cli.Exit(errors.New("slug must not be empty"), exitUsage)
	}
	if c.Args().Len() > 1 {
		return cli.Exit(fmt.Errorf("unexpected argument: %s", c.Args().Get(1)), exitUsage)
	}
	slug := c.Args().First()
	wanted := strings.ToLower(strings.TrimSpace(slug))
	if wanted == "" {
		return cli.Exit(errors.New("slug must not be empty"), exitUsage)
	}
	return withClient(c, env, func(client *api.Client) error {
		doc, err := client.LoadProfile(ctx)
		if err != nil {
			return err
		}
		resolved, err := resolveArticleSlug(doc.Articles, slug, wanted)
		if err != nil {
			return err
		}
		markdown, err := client.LoadArticle(ctx, resolved)
		if err != nil {
			return err
		}
		asJSON := effectiveBool(c, "json")
		if c.Bool("raw") && !asJSON {
			return writeOut(env.stdout, markdown)
		}
		payload := make(map[string]any)
		if post, ok := content.ArticleBySlug(doc.Articles, resolved); ok && post.Raw != nil {
			maps.Copy(payload, post.Raw)
		}
		payload["slug"] = resolved
		payload["markdown"] = markdown
		return emit(env.stdout, asJSON, effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) (string, error) {
			return render.ArticleBody(markdown, opts)
		}, payload)
	})
}

func resolveArticleSlug(articles []api.Article, slug, wanted string) (string, error) {
	matches := content.ArticleCandidates(articles, wanted)
	if len(matches) == 0 {
		hint := "Try: fmind " + missingSlugHint(slug)
		return "", &api.Error{Code: "not_found", Msg: fmt.Sprintf("no article matches '%s'", slug), Hint: hint}
	}
	if len(matches) > 1 {
		listed := strings.Join(matches[:min(10, len(matches))], ", ")
		suffix := ""
		if len(matches) > 10 {
			suffix = fmt.Sprintf(", … (+%d more)", len(matches)-10)
		}
		return "", &api.Error{Code: "conflict", Msg: fmt.Sprintf("'%s' matches %d articles: %s%s", slug, len(matches), listed, suffix)}
	}
	return matches[0], nil
}

func missingSlugHint(slug string) string {
	terms := strings.Fields(slug)
	parts := make([]string, 0, len(terms)+2)
	parts = append(parts, "articles")
	for _, t := range terms {
		if strings.HasPrefix(t, "-") {
			parts = append(parts, "--")
			break
		}
	}
	for _, t := range terms {
		parts = append(parts, render.ShellArg(t, false))
	}
	return strings.Join(parts, " ")
}

func newsCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "news",
		Usage:        "Daily curated links, newest edition first.",
		ArgsUsage:    "[query...]",
		Description:  "Read-only. Shows 1 edition by default or up to 10 matching editions when query terms are supplied. --json keys: url, editions, total, truncated.\n\nExamples: fmind news · fmind news agent security · fmind news --limit 5 --json",
		OnUsageError: onUsage,
		Flags: append(dataFlags(), &cli.IntFlag{
			Name:        "limit",
			HideDefault: true,
			Usage:       "How many editions to show: 1 by default, 10 with terms.",
		}),
		Action: func(ctx context.Context, c *cli.Command) error {
			limitSet := c.IsSet("limit")
			limit := c.Int("limit")
			if limitSet {
				if err := validateLimit(limit); err != nil {
					return err
				}
			}
			return withClient(c, env, func(client *api.Client) error {
				archive, err := client.LoadNews(ctx)
				if err != nil {
					return err
				}
				terms := strings.Join(c.Args().Slice(), " ")
				count := limit
				if !limitSet {
					if strings.TrimSpace(terms) != "" {
						count = 10
					} else {
						count = 1
					}
				}
				found, total := content.SearchNews(archive.Editions, terms, count)
				footer := fmt.Sprintf("%d shown · %d editions", len(found), len(archive.Editions))
				payload := map[string]any{
					"url":       archive.URL,
					"editions":  rawEditions(found),
					"total":     total,
					"truncated": len(found) < total,
				}
				return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
					return render.News(found, footer, archive.URL, opts)
				}, payload)
			})
		},
	}
}

func mcpCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "mcp",
		Usage:        "Bridge website MCP tools, resources, and prompts.",
		Description:  "Read-only protocol-only stdio bridge to the upstream /mcp endpoint with no caching or cookies. --json is not supported.\n\nExamples: fmind mcp · fmind mcp --timeout 30s",
		OnUsageError: onUsage,
		Flags:        []cli.Flag{timeoutFlag(false)},
		Action: func(ctx context.Context, c *cli.Command) error {
			if effectiveBool(c, "json") {
				return cli.Exit(errors.New("mcp uses protocol-only stdio; --json applies to portfolio commands"), exitUsage)
			}
			if c.Root().IsSet("color") || c.Root().IsSet("no-color") {
				return cli.Exit(errors.New("mcp uses protocol-only stdio; --color applies to portfolio commands"), exitUsage)
			}
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			return mcpbridge.Serve(ctx, resolveProfileURL(), env.version, effectiveDuration(c, "timeout"), nil)
		},
	}
}

func rawArticles(posts []api.Article) []any {
	out := make([]any, len(posts))
	for i, p := range posts {
		out[i] = p.Raw
	}
	return out
}

func rawEditions(editions []api.NewsEdition) []any {
	out := make([]any, len(editions))
	for i, e := range editions {
		out[i] = e.Raw
	}
	return out
}
