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

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/content"
	"github.com/fmind/cli/v9/internal/errs"
	"github.com/fmind/cli/v9/internal/mcpbridge"
	"github.com/fmind/cli/v9/internal/render"
)

const (
	categoryReading   = "Reading & News"
	categoryPortfolio = "Portfolio"
	categoryAgents    = "Agents"
)

func profileURLFlag(local bool) *cli.StringFlag {
	return &cli.StringFlag{
		Name:    "profile-url",
		Local:   local,
		Value:   api.DefaultProfileURL,
		Sources: cli.EnvVars("FMIND_PROFILE_URL"),
		Usage:   "Live portfolio API URL.",
	}
}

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
		profileURLFlag(false),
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

func effectiveProfileURL(c *cli.Command, env *runEnv) string {
	if env.explicitProfURLCmd != nil {
		return env.explicitProfURLCmd.String("profile-url")
	}
	return effectiveString(c, "profile-url")
}

func validateRootBefore(env *runEnv) func(context.Context, *cli.Command) (context.Context, error) {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if c.Bool("version") {
			if c.Args().Len() > 0 {
				return ctx, cli.Exit(fmt.Errorf("unexpected argument with --version: %s", c.Args().First()), exitUsage)
			}
			if env.explicitProfURLCmd == c.Root() {
				return ctx, cli.Exit(errors.New("--profile-url cannot be used with --version"), exitUsage)
			}
			return ctx, rejectDisallowedFlags(c,
				"--json cannot be used with --version",
				"--color cannot be used with --version",
				"--timeout cannot be used with --version",
			)
		}
		if c.Args().First() == "completion" {
			if env.explicitProfURLCmd == c.Root() {
				return ctx, cli.Exit(errors.New("completion outputs shell scripts; --profile-url applies to network commands"), exitUsage)
			}
			return ctx, rejectDisallowedFlags(c,
				"completion outputs shell scripts; --json applies to portfolio commands",
				"completion outputs shell scripts; --color applies to portfolio commands",
				"completion outputs shell scripts; --timeout applies to network commands",
			)
		}
		return ctx, nil
	}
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
		HideHelpCommand:       true,
		EnableShellCompletion: true,
		Writer:                env.stdout,
		ErrWriter:             env.stderr,
		ExitErrHandler:        func(_ context.Context, _ *cli.Command, _ error) {},
		OnUsageError:          onUsage,
		Flags: []cli.Flag{
			profileURLFlag(true),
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
				Name:    "version",
				Aliases: []string{"V"},
				Local:   true,
				Usage:   "Show the version.",
			},
		},
		Before: validateRootBefore(env),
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
	client := api.NewClient(effectiveProfileURL(c, env), effectiveDuration(c, "timeout"), env.version)
	defer client.Close()
	return fn(client)
}

func allSubcommands(env *runEnv, onUsage cli.OnUsageErrorFunc) []*cli.Command {
	return []*cli.Command{
		articlesCommand(env, onUsage),
		readCommand("read", categoryReading, env, onUsage),
		newsCommand(env, onUsage),
		simpleCommand("whoami", categoryPortfolio, "Identity, location, experience, availability, and links.", "Read-only. --json keys: metadata, experience (featured entry), services.\n\nExamples: fmind whoami · fmind whoami --json · fmind whoami --color=never", onUsage, func(ctx context.Context, c *cli.Command) error {
			return runWhoami(ctx, c, env)
		}),
		sectionCommand("profile", "Full identity card and section summary, or the complete JSON document.", "Read-only. Validates all sections and emits the complete /api/profile document in --json.\n\nExamples: fmind profile · fmind profile --json", env, onUsage, api.SectionAll, render.Profile, func(doc *api.Profile) any { return doc.Raw }),
		simpleCommand("about", categoryPortfolio, "The biography, as published on the site.", "Read-only. --json keys: biography.\n\nExamples: fmind about · fmind about --json", onUsage, func(ctx context.Context, c *cli.Command) error {
			return withClient(c, env, func(client *api.Client) error {
				doc, err := client.LoadProfileSections(ctx, api.SectionBiography)
				if err != nil {
					return err
				}
				return emit(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) (string, error) {
					return render.About(doc, opts)
				}, struct {
					Biography []string `json:"biography"`
				}{Biography: doc.Biography})
			})
		}),
		sectionCommand("skills", "Core expertise, as published on the site.", "Read-only. --json keys: expertise.\n\nExamples: fmind skills · fmind skills --json", env, onUsage, api.SectionExpertise, render.Skills, func(doc *api.Profile) any {
			return struct {
				Expertise []api.Expertise `json:"expertise"`
			}{Expertise: doc.Expertise}
		}),
		sectionCommand("experiences", "Engagements in the order published by the website.", "Read-only. --json keys: experience.\n\nExamples: fmind experiences · fmind experiences --json", env, onUsage, api.SectionExperience, render.Experiences, func(doc *api.Profile) any {
			return struct {
				Experience []api.Experience `json:"experience"`
			}{Experience: doc.Experience}
		}),
		sectionCommand("certifications", "Certifications, the PhD, and specializations.", "Read-only. --json keys: certifications, thesis, specializations.\n\nExamples: fmind certifications · fmind certifications --json", env, onUsage, api.SectionCertifications|api.SectionThesis|api.SectionSpecializations, render.Certifications, func(doc *api.Profile) any {
			return struct {
				Certifications  []api.Certification  `json:"certifications"`
				Thesis          api.Thesis           `json:"thesis"`
				Specializations []api.Specialization `json:"specializations"`
			}{
				Certifications:  doc.Certifications,
				Thesis:          doc.Thesis,
				Specializations: doc.Specializations,
			}
		}),
		sectionCommand("community", "Ambassador and advisory roles.", "Read-only. --json keys: leadership.\n\nExamples: fmind community · fmind community --json", env, onUsage, api.SectionLeadership, render.Community, func(doc *api.Profile) any {
			return struct {
				Leadership []api.Leadership `json:"leadership"`
			}{Leadership: doc.Leadership}
		}),
		sectionCommand("papers", "Doctorate and peer-reviewed papers, with code links.", "Read-only. --json keys: thesis, papers.\n\nExamples: fmind papers · fmind papers --json", env, onUsage, api.SectionThesis|api.SectionPapers, render.Papers, func(doc *api.Profile) any {
			return struct {
				Thesis api.Thesis  `json:"thesis"`
				Papers []api.Paper `json:"papers"`
			}{
				Thesis: doc.Thesis,
				Papers: doc.Papers,
			}
		}),
		sectionCommand("projects", "Open-source repositories and video series.", "Read-only. --json keys: open_source, youtube_series.\n\nExamples: fmind projects · fmind projects --json", env, onUsage, api.SectionOpenSource|api.SectionYoutubeSeries, render.Projects, func(doc *api.Profile) any {
			return struct {
				OpenSource    []api.OpenSourceProject `json:"open_source"`
				YouTubeSeries []api.YoutubeSeries     `json:"youtube_series"`
			}{
				OpenSource:    doc.OpenSource,
				YouTubeSeries: doc.YoutubeSeries,
			}
		}),
		sectionCommand("sites", "Interactive tools published alongside the writing.", "Read-only. --json keys: site_pages.\n\nExamples: fmind sites · fmind sites --json", env, onUsage, api.SectionSitePages, render.Sites, func(doc *api.Profile) any {
			return struct {
				SitePages []api.SitePage `json:"site_pages"`
			}{SitePages: doc.SitePages}
		}),
		sectionCommand("hire", "What can be booked right now.", "Read-only. --json keys: services.\n\nExamples: fmind hire · fmind hire --json", env, onUsage, api.SectionServices, render.Hire, func(doc *api.Profile) any {
			return struct {
				Services []api.Service `json:"services"`
			}{Services: doc.Services}
		}),
		mcpCommand(env, onUsage),
	}
}

func sectionCommand(name, usage, desc string, env *runEnv, onUsage cli.OnUsageErrorFunc, sections api.ProfileSection, renderFn func(*api.Profile, render.Options) string, payloadFn func(*api.Profile) any) *cli.Command {
	return simpleCommand(name, categoryPortfolio, usage, desc, onUsage, func(ctx context.Context, c *cli.Command) error {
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

func simpleCommand(name, category, usage, desc string, onUsage cli.OnUsageErrorFunc, action func(context.Context, *cli.Command) error) *cli.Command {
	return &cli.Command{
		Name:         name,
		Category:     category,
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
		exp := doc.Experience
		if len(exp) > 1 {
			exp = exp[:1]
		}
		payload := struct {
			Metadata   api.Metadata     `json:"metadata"`
			Experience []api.Experience `json:"experience"`
			Services   []api.Service    `json:"services"`
		}{
			Metadata:   doc.Metadata,
			Experience: exp,
			Services:   doc.Services,
		}
		return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
			return render.Whoami(doc, opts)
		}, payload)
	})
}

func articleListFlags(local bool) []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "query",
			Aliases: []string{"q"},
			Local:   local,
			Usage:   "Filter articles matching all whitespace-separated terms.",
		},
		&cli.StringFlag{
			Name:  "tag",
			Local: local,
			Usage: "Restrict to one of the site's tags, such as Agent.",
		},
		&cli.IntFlag{
			Name:        "limit",
			Local:       local,
			HideDefault: true,
			Usage:       "How many entries to show: 6 by default, 10 when filtering.",
		},
	}
}

func rejectParentFilterFlags(parent string, flagNames []string) func(context.Context, *cli.Command) (context.Context, error) {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		first := c.Args().First()
		if first == "" || c.Command(first) == nil {
			return ctx, nil
		}
		for _, name := range flagNames {
			if c.IsSet(name) {
				return ctx, cli.Exit(fmt.Errorf("%s %s does not accept --%s before subcommand", parent, first, name), exitUsage)
			}
		}
		return ctx, nil
	}
}

func articlesCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "articles",
		Category:     categoryReading,
		Usage:        "Browse, filter, read, and list tags for published writing.",
		Description:  "Read-only. Shows 6 recent articles by default or up to 10 matching articles with -q/--query or --tag. Subcommands: list, read, tags. --json keys: articles, total, truncated.\n\nExamples: fmind articles · fmind articles -q 'agent security' --tag MLOps --limit 5 · fmind articles read agents-md-speaks-unix · fmind articles tags",
		OnUsageError: onUsage,
		Before:       rejectParentFilterFlags("articles", []string{"query", "tag", "limit"}),
		Flags:        append(dataFlags(), articleListFlags(true)...),
		Commands: []*cli.Command{
			{
				Name:         "list",
				Usage:        "List or filter published writing, newest first.",
				Description:  "Read-only. Shows 6 recent articles by default or up to 10 matching articles with -q/--query or --tag. --json keys: articles, total, truncated.\n\nExamples: fmind articles list · fmind articles list -q 'agent security' --tag MLOps --limit 5 · fmind articles list --json",
				OnUsageError: onUsage,
				Flags:        append(dataFlags(), articleListFlags(false)...),
				Action: func(ctx context.Context, c *cli.Command) error {
					return runArticles(ctx, c, env)
				},
			},
			readCommand("read", "", env, onUsage),
			articlesTagsCommand(env, onUsage),
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			return runArticles(ctx, c, env)
		},
	}
}

func articlesTagsCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return simpleCommand("tags", "", "The article tags that articles --tag accepts.", "Read-only. --json keys: tags (each with article_count).\n\nExamples: fmind articles tags · fmind articles tags --json", onUsage, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			doc, err := client.LoadProfileSections(ctx, api.SectionTags|api.SectionArticles)
			if err != nil {
				return err
			}
			counts := content.TagCounts(doc.Articles)
			enriched := make([]api.Tag, len(doc.Tags))
			for i, tag := range doc.Tags {
				count := counts[strings.ToLower(tag.Name)]
				tag.ArticleCount = new(count)
				enriched[i] = tag
			}
			return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
				return render.Tags(doc, counts, opts)
			}, struct {
				Tags []api.Tag `json:"tags"`
			}{Tags: enriched})
		})
	})
}

func runArticles(ctx context.Context, c *cli.Command, env *runEnv) error {
	if err := rejectExtraArgs(c); err != nil {
		return err
	}
	limitSet := c.IsSet("limit")
	limit := c.Int("limit")
	if limitSet {
		if err := validateLimit(limit); err != nil {
			return err
		}
	}
	tag := c.String("tag")
	tagSet := c.IsSet("tag")
	terms := c.String("query")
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
			return errs.NotFound(fmt.Sprintf("unknown tag '%s'", tag), "Choose one of: "+strings.Join(names, ", "))
		}
		posts, total, footer, footerURL := selectArticles(doc, terms, tag, count, filtered)
		payload := struct {
			Articles  []api.Article `json:"articles"`
			Total     int           `json:"total"`
			Truncated bool          `json:"truncated"`
		}{
			Articles:  posts,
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
		return "", errs.NotFound(fmt.Sprintf("no %s matches '%s'", kind, slug), hint)
	}
	if len(matches) > 1 {
		listed := strings.Join(matches[:min(10, len(matches))], ", ")
		suffix := ""
		if len(matches) > 10 {
			suffix = fmt.Sprintf(", … (+%d more)", len(matches)-10)
		}
		return "", errs.Conflict(fmt.Sprintf("'%s' matches %d %ss: %s%s", slug, len(matches), kind, listed, suffix))
	}
	return matches[0], nil
}

func missingSlugHint(cmdName, slug string) string {
	query := strings.Join(strings.Fields(slug), " ")
	quoted := render.ShellArg(query, false)
	if strings.HasPrefix(query, "-") {
		return cmdName + " -q=" + quoted
	}
	return cmdName + " -q " + quoted
}

func readCommand(name, category string, env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	desc := "Read-only. Resolves an exact or unique partial slug. --json overrides --raw and emits article metadata plus slug and markdown.\n\nExamples: fmind read agents-md-speaks-unix · fmind read agents-md --raw · fmind read agents-md --json"
	if category == "" {
		desc = "Read-only. Resolves an exact or unique partial slug. --json overrides --raw and emits article metadata plus slug and markdown.\n\nExamples: fmind articles read agents-md-speaks-unix · fmind articles read agents-md --raw · fmind articles read agents-md --json"
	}
	return &cli.Command{
		Name:         name,
		Category:     category,
		Usage:        "Read one article from its published Markdown.",
		ArgsUsage:    "<slug>",
		Description:  desc,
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
		post, _ := content.ArticleBySlug(doc.Articles, resolved)
		post.Slug = resolved
		if post.Extra != nil {
			post.Extra = maps.Clone(post.Extra)
			delete(post.Extra, "markdown")
		}
		payload := struct {
			api.Article

			Markdown string `json:"markdown"`
		}{Article: post, Markdown: markdown}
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
	return errs.NotFound(fmt.Sprintf("unknown %s '%s'", label, value), hint)
}

func newsListFlags(local bool) []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:    "query",
			Aliases: []string{"q"},
			Local:   local,
			Usage:   "Filter news links matching all whitespace-separated terms.",
		},
		&cli.StringFlag{
			Name:  "category",
			Local: local,
			Usage: "Restrict to a published news category, such as agents.",
		},
		&cli.StringFlag{
			Name:  "medium",
			Local: local,
			Usage: "Restrict to a published news medium, such as article.",
		},
		&cli.IntFlag{
			Name:        "limit",
			Local:       local,
			HideDefault: true,
			Usage:       "How many editions to show: 1 by default, 10 when filtering.",
		},
	}
}

func newsCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "news",
		Category:     categoryReading,
		Usage:        "Browse, filter, read, and list categories or mediums for daily links.",
		Description:  "Read-only. Shows 1 edition by default or up to 10 matching editions with -q/--query, --category, or --medium. Subcommands: list, read, categories, mediums. --json keys: url, editions, total, truncated.\n\nExamples: fmind news · fmind news -q agent --category security --medium article · fmind news read 2026-12-23 · fmind news categories",
		OnUsageError: onUsage,
		Before:       rejectParentFilterFlags("news", []string{"query", "category", "medium", "limit"}),
		Flags:        append(dataFlags(), newsListFlags(true)...),
		Commands: []*cli.Command{
			{
				Name:         "list",
				Usage:        "List or filter daily curated links, newest edition first.",
				Description:  "Read-only. Shows 1 edition by default or up to 10 matching editions with -q/--query, --category, or --medium. --json keys: url, editions, total, truncated.\n\nExamples: fmind news list · fmind news list -q agent --category security --medium article · fmind news list --json",
				OnUsageError: onUsage,
				Flags:        append(dataFlags(), newsListFlags(false)...),
				Action: func(ctx context.Context, c *cli.Command) error {
					return runNews(ctx, c, env)
				},
			},
			newsReadCommand(env, onUsage),
			newsCategoriesCommand(env, onUsage),
			newsMediumsCommand(env, onUsage),
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			return runNews(ctx, c, env)
		},
	}
}

func newsCategoriesCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return simpleCommand("categories", "", "The news categories that news --category accepts.", "Read-only. --json keys: categories (each with name and link_count).\n\nExamples: fmind news categories · fmind news categories --json", onUsage, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			archive, err := client.LoadNews(ctx)
			if err != nil {
				return err
			}
			items := content.NewsCategoryCounts(archive.Editions)
			return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
				return render.NewsTaxonomy("--category", "no category published", items, opts)
			}, struct {
				Categories []content.TaxonomyCount `json:"categories"`
			}{Categories: items})
		})
	})
}

func newsMediumsCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return simpleCommand("mediums", "", "The news mediums that news --medium accepts.", "Read-only. --json keys: mediums (each with name and link_count).\n\nExamples: fmind news mediums · fmind news mediums --json", onUsage, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			archive, err := client.LoadNews(ctx)
			if err != nil {
				return err
			}
			items := content.NewsMediumCounts(archive.Editions)
			return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
				return render.NewsTaxonomy("--medium", "no medium published", items, opts)
			}, struct {
				Mediums []content.TaxonomyCount `json:"mediums"`
			}{Mediums: items})
		})
	})
}

func runNews(ctx context.Context, c *cli.Command, env *runEnv) error {
	if err := rejectExtraArgs(c); err != nil {
		return err
	}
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
	terms := c.String("query")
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
			URL       string            `json:"url"`
			Editions  []api.NewsEdition `json:"editions"`
			Total     int               `json:"total"`
			Truncated bool              `json:"truncated"`
		}{
			URL:       archive.URL,
			Editions:  found,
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
				edition.Slug = resolved
				if edition.Extra != nil {
					edition.Extra = maps.Clone(edition.Extra)
					delete(edition.Extra, "markdown")
				}
				payload := struct {
					api.NewsEdition

					Markdown string `json:"markdown"`
				}{NewsEdition: edition, Markdown: markdown}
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
		Category:     categoryAgents,
		Usage:        "Bridge website MCP tools, resources, and prompts.",
		Description:  "Read-only protocol-only stdio bridge to the upstream /mcp endpoint with no caching or cookies. --json is not supported.\n\nExamples: fmind mcp · fmind mcp --timeout 30s",
		OnUsageError: onUsage,
		Flags:        []cli.Flag{profileURLFlag(false), timeoutFlag(false)},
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
			return mcpbridge.Serve(ctx, effectiveProfileURL(c, env), env.version, effectiveDuration(c, "timeout"), nil)
		},
	}
}
