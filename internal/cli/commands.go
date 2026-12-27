package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/cli/v8/internal/api"
	"github.com/fmind/cli/v8/internal/content"
	"github.com/fmind/cli/v8/internal/mcpbridge"
	"github.com/fmind/cli/v8/internal/render"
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

func rejectDisallowedFlags(c *cli.Command, jsonMsg, colorMsg, timeoutMsg string) error {
	if jsonMsg != "" && c.IsSet("json") {
		return cli.Exit(errors.New(jsonMsg), exitUsage)
	}
	if colorMsg != "" && (c.IsSet("color") || c.IsSet("no-color")) {
		return cli.Exit(errors.New(colorMsg), exitUsage)
	}
	if timeoutMsg != "" && c.IsSet("timeout") {
		return cli.Exit(errors.New(timeoutMsg), exitUsage)
	}
	return nil
}

func validateRootBefore(ctx context.Context, c *cli.Command) (context.Context, error) {
	if c.Bool("version") {
		if c.Args().Len() > 0 {
			return ctx, cli.Exit(fmt.Errorf("unexpected argument with --version: %s", c.Args().First()), exitUsage)
		}
		return ctx, rejectDisallowedFlags(c,
			"--json cannot be used with --version",
			"--color cannot be used with --version",
			"--timeout cannot be used with --version",
		)
	}
	if c.Args().First() == "completion" {
		return ctx, rejectDisallowedFlags(c,
			"completion outputs shell scripts; --json applies to portfolio commands",
			"completion outputs shell scripts; --color applies to portfolio commands",
			"completion outputs shell scripts; --timeout applies to network commands",
		)
	}
	return ctx, nil
}

func newRootCommand(env *runEnv) *cli.Command {
	onUsage := func(_ context.Context, _ *cli.Command, err error, _ bool) error {
		return cli.Exit(err, exitUsage)
	}
	cmd := &cli.Command{
		Name:                  "fmind",
		Usage:                 "Read Médéric Hurier's (Fmind) portfolio and daily news from the terminal",
		Description:           "Every command is read-only and renders live documents from https://www.fmind.dev with no local cache. Without a command, show the whoami card. Use mcp for the stdio MCP bridge.\n\nData commands emit a top-level JSON object with --json and JSON error envelopes on stderr (error_code, message, optional hint). Color env vars: NO_COLOR, CLICOLOR=0, FORCE_COLOR, and CLICOLOR_FORCE.\n\nExit codes: 0 ok, 1 failure, 2 usage, 130 interrupt, 143 term.",
		HideVersion:           true,
		EnableShellCompletion: true,
		Writer:                env.stdout,
		ErrWriter:             env.stderr,
		ExitErrHandler:        func(_ context.Context, _ *cli.Command, _ error) {},
		OnUsageError:          onUsage,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "profile-url",
				Value:   api.DefaultProfileURL,
				Sources: cli.EnvVars("FMIND_PROFILE_URL"),
				Usage:   "Live portfolio API URL.",
			},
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
		Before: validateRootBefore,
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Bool("version") {
				return writeOut(env.stdout, fmt.Sprintf("fmind %s\n", env.version))
			}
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
	return cmd
}

func withClient(c *cli.Command, env *runEnv, fn func(*api.Client) error) error {
	client := api.NewClient(c.String("profile-url"), effectiveDuration(c, "timeout"), env.version)
	defer client.Close()
	return fn(client)
}

func allSubcommands(env *runEnv, onUsage cli.OnUsageErrorFunc) []*cli.Command {
	return []*cli.Command{
		simpleCommand("whoami", "Identity, location, experience, availability, and links.", "Read-only. --json keys: metadata, experience (featured entry), services.\n\nExamples: fmind whoami · fmind whoami --json · fmind whoami --color=never", onUsage, func(ctx context.Context, c *cli.Command) error {
			return runWhoami(ctx, c, env)
		}),
		sectionCommand("profile", "Full identity card and section summary, or the complete JSON document.", "Read-only. Validates all sections and emits the complete /api/profile document in --json.\n\nExamples: fmind profile · fmind profile --json", env, onUsage, api.SectionAll, render.Profile, func(doc *api.Profile) any { return doc.Raw }),
		simpleCommand("about", "The biography, as published on the site.", "Read-only. --json keys: biography.\n\nExamples: fmind about · fmind about --json", onUsage, func(ctx context.Context, c *cli.Command) error {
			return withClient(c, env, func(client *api.Client) error {
				doc, err := client.LoadProfileSections(ctx, api.SectionBiography)
				if err != nil {
					return err
				}
				return emit(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) (string, error) {
					return render.About(doc, opts)
				}, struct {
					Biography []any `json:"biography"`
				}{Biography: doc.RawSlice("biography", -1)})
			})
		}),
		sectionCommand("skills", "Core expertise, as published on the site.", "Read-only. --json keys: expertise.\n\nExamples: fmind skills · fmind skills --json", env, onUsage, api.SectionExpertise, render.Skills, func(doc *api.Profile) any {
			return struct {
				Expertise []any `json:"expertise"`
			}{Expertise: doc.RawSlice("expertise", -1)}
		}),
		sectionCommand("experiences", "Engagements in the order published by the website.", "Read-only. --json keys: experience.\n\nExamples: fmind experiences · fmind experiences --json", env, onUsage, api.SectionExperience, render.Experiences, func(doc *api.Profile) any {
			return struct {
				Experience []any `json:"experience"`
			}{Experience: doc.RawSlice("experience", -1)}
		}),
		sectionCommand("certifications", "Certifications, the PhD, and specializations.", "Read-only. --json keys: certifications, thesis, specializations.\n\nExamples: fmind certifications · fmind certifications --json", env, onUsage, api.SectionCertifications|api.SectionThesis|api.SectionSpecializations, render.Certifications, func(doc *api.Profile) any {
			return struct {
				Certifications  []any `json:"certifications"`
				Thesis          any   `json:"thesis"`
				Specializations []any `json:"specializations"`
			}{
				Certifications:  doc.RawSlice("certifications", -1),
				Thesis:          doc.Raw["thesis"],
				Specializations: doc.RawSlice("specializations", -1),
			}
		}),
		sectionCommand("community", "Ambassador and advisory roles.", "Read-only. --json keys: leadership.\n\nExamples: fmind community · fmind community --json", env, onUsage, api.SectionLeadership, render.Community, func(doc *api.Profile) any {
			return struct {
				Leadership []any `json:"leadership"`
			}{Leadership: doc.RawSlice("leadership", -1)}
		}),
		sectionCommand("papers", "Doctorate and peer-reviewed papers, with code links.", "Read-only. --json keys: thesis, papers.\n\nExamples: fmind papers · fmind papers --json", env, onUsage, api.SectionThesis|api.SectionPapers, render.Papers, func(doc *api.Profile) any {
			return struct {
				Thesis any   `json:"thesis"`
				Papers []any `json:"papers"`
			}{
				Thesis: doc.Raw["thesis"],
				Papers: doc.RawSlice("papers", -1),
			}
		}),
		sectionCommand("projects", "Open-source repositories and video series.", "Read-only. --json keys: open_source, youtube_series.\n\nExamples: fmind projects · fmind projects --json", env, onUsage, api.SectionOpenSource|api.SectionYoutubeSeries, render.Projects, func(doc *api.Profile) any {
			return struct {
				OpenSource    []any `json:"open_source"`
				YouTubeSeries []any `json:"youtube_series"`
			}{
				OpenSource:    doc.RawSlice("open_source", -1),
				YouTubeSeries: doc.RawSlice("youtube_series", -1),
			}
		}),
		sectionCommand("sites", "Interactive tools published alongside the writing.", "Read-only. --json keys: site_pages.\n\nExamples: fmind sites · fmind sites --json", env, onUsage, api.SectionSitePages, render.Sites, func(doc *api.Profile) any {
			return struct {
				SitePages []any `json:"site_pages"`
			}{SitePages: doc.RawSlice("site_pages", -1)}
		}),
		articlesCommand(env, onUsage),
		readCommand(env, onUsage),
		tagsCommand(env, onUsage),
		newsCommand(env, onUsage),
		sectionCommand("hire", "What can be booked right now.", "Read-only. --json keys: services.\n\nExamples: fmind hire · fmind hire --json", env, onUsage, api.SectionServices, render.Hire, func(doc *api.Profile) any {
			return struct {
				Services []any `json:"services"`
			}{Services: doc.RawSlice("services", -1)}
		}),
		mcpCommand(env, onUsage),
	}
}

func sectionCommand(name, usage, desc string, env *runEnv, onUsage cli.OnUsageErrorFunc, sections api.ProfileSection, renderFn func(*api.Profile, render.Options) string, payloadFn func(*api.Profile) any) *cli.Command {
	return simpleCommand(name, usage, desc, onUsage, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			doc, err := client.LoadProfileSections(ctx, sections)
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
		doc, err := client.LoadProfileSections(ctx, api.SectionMetadata|api.SectionExperience|api.SectionServices)
		if err != nil {
			return err
		}
		payload := struct {
			Metadata   any   `json:"metadata"`
			Experience []any `json:"experience"`
			Services   []any `json:"services"`
		}{
			Metadata:   doc.Raw["metadata"],
			Experience: doc.RawSlice("experience", 1),
			Services:   doc.RawSlice("services", -1),
		}
		return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
			return render.Whoami(doc, opts)
		}, payload)
	})
}

func tagsCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return simpleCommand("tags", "The article tags that articles --tag accepts.", "Read-only. --json keys: tags (each with article_count).\n\nExamples: fmind tags · fmind tags --json", onUsage, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			doc, err := client.LoadProfileSections(ctx, api.SectionTags|api.SectionArticles)
			if err != nil {
				return err
			}
			counts := content.TagCounts(doc.Articles)
			rawTags := doc.RawSlice("tags", -1)
			enriched := make([]any, len(rawTags))
			for i, entry := range rawTags {
				tagMap, ok := entry.(map[string]any) //allow:dynamic-map forward-compatible /api/profile JSON passthrough
				if ok {
					cloned := maps.Clone(tagMap)
					if i < len(doc.Tags) {
						cloned["article_count"] = counts[strings.ToLower(doc.Tags[i].Name)]
					}
					enriched[i] = cloned
				} else {
					enriched[i] = entry
				}
			}
			return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
				return render.Tags(doc, counts, opts)
			}, struct {
				Tags []any `json:"tags"`
			}{Tags: enriched})
		})
	})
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
	sections := api.SectionArticles
	if tagSet {
		sections |= api.SectionTags
	}
	if !filtered {
		sections |= api.SectionMetadata
	}
	return withClient(c, env, func(client *api.Client) error {
		doc, err := client.LoadProfileSections(ctx, sections)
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
		payload := struct {
			Articles  []any `json:"articles"`
			Total     int   `json:"total"`
			Truncated bool  `json:"truncated"`
		}{
			Articles:  rawArticles(posts),
			Total:     total,
			Truncated: len(posts) < total,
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

func parseSlugArg(c *cli.Command) (slug, wanted string, err error) {
	if c.Args().Len() == 0 {
		return "", "", cli.Exit(errors.New("slug must not be empty"), exitUsage)
	}
	if c.Args().Len() > 1 {
		return "", "", cli.Exit(fmt.Errorf("unexpected argument: %s", c.Args().Get(1)), exitUsage)
	}
	slug = c.Args().First()
	wanted = strings.ToLower(strings.TrimSpace(slug))
	if wanted == "" {
		return "", "", cli.Exit(errors.New("slug must not be empty"), exitUsage)
	}
	return slug, wanted, nil
}

func resolveSlug(matches []string, kind, hintCmd, slug string) (string, error) {
	if len(matches) == 0 {
		hint := "Try: fmind " + missingSlugHint(hintCmd, slug)
		return "", &api.Error{Code: "not_found", Msg: fmt.Sprintf("no %s matches '%s'", kind, slug), Hint: hint}
	}
	if len(matches) > 1 {
		listed := strings.Join(matches[:min(10, len(matches))], ", ")
		suffix := ""
		if len(matches) > 10 {
			suffix = fmt.Sprintf(", … (+%d more)", len(matches)-10)
		}
		return "", &api.Error{Code: "conflict", Msg: fmt.Sprintf("'%s' matches %d %ss: %s%s", slug, len(matches), kind, listed, suffix)}
	}
	return matches[0], nil
}

func missingSlugHint(cmdName, slug string) string {
	terms := strings.Fields(slug)
	parts := make([]string, 0, len(terms)+2)
	parts = append(parts, cmdName)
	needsDash := cmdName == "news" && len(terms) > 0 && terms[0] == "read"
	for _, t := range terms {
		if strings.HasPrefix(t, "-") {
			needsDash = true
			break
		}
	}
	if needsDash {
		parts = append(parts, "--")
	}
	for _, t := range terms {
		parts = append(parts, render.ShellArg(t, false))
	}
	return strings.Join(parts, " ")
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
	slug, wanted, err := parseSlugArg(c)
	if err != nil {
		return err
	}
	return withClient(c, env, func(client *api.Client) error {
		doc, err := client.LoadProfileSections(ctx, api.SectionArticles)
		if err != nil {
			return err
		}
		resolved, err := resolveSlug(content.ArticleCandidates(doc.Articles, wanted), "article", "articles", slug)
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
		payload := make(map[string]any) //allow:dynamic-map forward-compatible article metadata passthrough merged with slug/markdown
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

func validateNewsTaxonomy(set bool, value string, valid []string, label string) error {
	if !set || slices.Contains(valid, strings.ToLower(strings.TrimSpace(value))) {
		return nil
	}
	hint := "No " + label + " values published."
	if len(valid) > 0 {
		hint = "Choose one of: " + strings.Join(valid, ", ")
	}
	return &api.Error{
		Code: "not_found",
		Msg:  fmt.Sprintf("unknown %s '%s'", label, value),
		Hint: hint,
	}
}

func newsCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "news",
		Usage:        "Daily curated links, newest edition first.",
		ArgsUsage:    "[query...]",
		Description:  "Read-only. Shows 1 edition by default or up to 10 matching editions when query terms, --category, or --medium are supplied. Use 'fmind news read <slug>' to open one edition's Markdown. --json keys: url, editions, total, truncated.\n\nExamples: fmind news · fmind news agent --category security --medium article · fmind news read 2026-12-23",
		OnUsageError: onUsage,
		Commands:     []*cli.Command{newsReadCommand(env, onUsage)},
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			if c.Command("read") == nil || c.Args().First() != "read" {
				return ctx, nil
			}
			for _, name := range []string{"category", "medium", "limit"} {
				if c.IsSet(name) {
					return ctx, cli.Exit(fmt.Errorf("news read does not accept --%s", name), exitUsage)
				}
			}
			return ctx, nil
		},
		Flags: append(dataFlags(),
			&cli.StringFlag{
				Name:  "category",
				Local: true,
				Usage: "Restrict to a published news category, such as agents.",
			},
			&cli.StringFlag{
				Name:  "medium",
				Local: true,
				Usage: "Restrict to a published news medium, such as article.",
			},
			&cli.IntFlag{
				Name:        "limit",
				Local:       true,
				HideDefault: true,
				Usage:       "How many editions to show: 1 by default, 10 when filtering.",
			},
		),
		Action: func(ctx context.Context, c *cli.Command) error {
			return runNews(ctx, c, env)
		},
	}
}

func runNews(ctx context.Context, c *cli.Command, env *runEnv) error {
	limitSet := c.IsSet("limit")
	limit := c.Int("limit")
	if limitSet {
		if err := validateLimit(limit); err != nil {
			return err
		}
	}
	category := c.String("category")
	catSet := c.IsSet("category")
	medium := c.String("medium")
	medSet := c.IsSet("medium")
	terms := strings.Join(c.Args().Slice(), " ")
	filtered := catSet || medSet || strings.TrimSpace(terms) != ""
	count := limit
	if !limitSet {
		if filtered {
			count = 10
		} else {
			count = 1
		}
	}
	return withClient(c, env, func(client *api.Client) error {
		archive, err := client.LoadNews(ctx)
		if err != nil {
			return err
		}
		if err := validateNewsTaxonomy(catSet, category, content.NewsCategories(archive.Editions), "category"); err != nil {
			return err
		}
		if err := validateNewsTaxonomy(medSet, medium, content.NewsMediums(archive.Editions), "medium"); err != nil {
			return err
		}
		found, total := content.SearchNews(archive.Editions, terms, category, medium, count)
		footer := fmt.Sprintf("%d shown · %d editions", len(found), len(archive.Editions))
		if filtered {
			footer = fmt.Sprintf("%d shown · %d matched", len(found), total)
		}
		payload := struct {
			URL       string `json:"url"`
			Editions  []any  `json:"editions"`
			Total     int    `json:"total"`
			Truncated bool   `json:"truncated"`
		}{
			URL:       archive.URL,
			Editions:  rawEditions(found),
			Total:     total,
			Truncated: len(found) < total,
		}
		return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
			return render.News(found, footer, archive.URL, opts)
		}, payload)
	})
}

func newsReadCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "read",
		Usage:        "Read one news edition from its published Markdown.",
		ArgsUsage:    "<slug>",
		Description:  "Read-only. Resolves an exact or unique partial edition slug. --json overrides --raw and emits edition metadata plus slug and markdown.\n\nExamples: fmind news read 2026-12-23 · fmind news read 2026-12-23 --raw · fmind news read 2026-12-23 --json",
		OnUsageError: onUsage,
		Flags: append(dataFlags(), &cli.BoolFlag{
			Name:  "raw",
			Usage: "Print the Markdown source instead of rendering it.",
		}),
		Action: func(ctx context.Context, c *cli.Command) error {
			slug, wanted, err := parseSlugArg(c)
			if err != nil {
				return err
			}
			return withClient(c, env, func(client *api.Client) error {
				archive, err := client.LoadNews(ctx)
				if err != nil {
					return err
				}
				resolved, err := resolveSlug(content.NewsEditionCandidates(archive.Editions, wanted), "news edition", "news", slug)
				if err != nil {
					return err
				}
				edition, _ := content.NewsEditionBySlug(archive.Editions, resolved)
				markdown, err := client.LoadNewsMarkdown(ctx, edition)
				if err != nil {
					return err
				}
				asJSON := effectiveBool(c, "json")
				if c.Bool("raw") && !asJSON {
					return writeOut(env.stdout, markdown)
				}
				payload := make(map[string]any) //allow:dynamic-map forward-compatible article metadata passthrough merged with slug/markdown
				if edition.Raw != nil {
					maps.Copy(payload, edition.Raw)
				}
				payload["slug"] = resolved
				payload["markdown"] = markdown
				return emit(env.stdout, asJSON, effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) (string, error) {
					return render.ArticleBody(markdown, opts)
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
			if err := rejectDisallowedFlags(c.Root(),
				"mcp uses protocol-only stdio; --json applies to portfolio commands",
				"mcp uses protocol-only stdio; --color applies to portfolio commands",
				"",
			); err != nil {
				return err
			}
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			return mcpbridge.Serve(ctx, c.String("profile-url"), env.version, effectiveDuration(c, "timeout"), nil)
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
