package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/cli/v5/internal/api"
	"github.com/fmind/cli/v5/internal/content"
	"github.com/fmind/cli/v5/internal/mcpbridge"
	"github.com/fmind/cli/v5/internal/render"
)

func newRootCommand(env *runEnv, unknownCmd *string) *cli.Command {
	onUsage := func(_ context.Context, _ *cli.Command, err error, _ bool) error {
		return cli.Exit(err, exitUsage)
	}
	cmd := &cli.Command{
		Name:                  "fmind",
		Usage:                 "Read Médéric Hurier's (Fmind) portfolio and daily news from the terminal",
		Description:           "Every command is read-only and renders live documents published by https://www.fmind.dev. Without a command, show the whoami card. Use mcp for the stdio MCP bridge.\n\nEnvironment: FMIND_PROFILE_URL overrides the origin; NO_COLOR disables ANSI color. Exit codes: 0 ok, 1 failure, 2 usage, 130 interrupt, 143 term.",
		HideVersion:           true,
		EnableShellCompletion: true,
		Writer:                env.stdout,
		ErrWriter:             env.stderr,
		ExitErrHandler:        func(_ context.Context, _ *cli.Command, _ error) {},
		OnUsageError:          onUsage,
		CommandNotFound: func(_ context.Context, _ *cli.Command, name string) {
			if unknownCmd != nil && *unknownCmd == "" {
				*unknownCmd = name
			}
		},
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "json",
				Usage: "Print the command's data as JSON instead of prose.",
			},
			&cli.BoolWithInverseFlag{
				Name:  "color",
				Usage: "Force or suppress ANSI color; auto by default.",
			},
			&cli.BoolFlag{
				Name:  "version",
				Local: true,
				Usage: "Show the version.",
			},
		},
		Before: func(ctx context.Context, c *cli.Command) (context.Context, error) {
			if c.Bool("version") {
				if c.Args().Len() > 0 {
					return ctx, cli.Exit(fmt.Errorf("unexpected argument with --version: %s", c.Args().First()), exitUsage)
				}
				if err := writeOut(env.stdout, fmt.Sprintf("fmind %s\n", env.version)); err != nil {
					return ctx, err
				}
				return ctx, errVersionPrinted
			}
			return ctx, nil
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Args().Len() > 0 {
				return cli.Exit(fmt.Errorf("unknown command: %s", c.Args().First()), exitUsage)
			}
			if err := runWhoami(ctx, c, env); err != nil {
				return err
			}
			if !jsonEnabled(c) {
				colored := render.ResolveColor(env.stdout, colorOverrideFrom(c))
				return writeOut(env.stdout, "\n"+render.Dim("fmind --help lists every command.", colored)+"\n")
			}
			return nil
		},
	}

	cmd.Commands = allSubcommands(env, onUsage)
	return cmd
}

func allSubcommands(env *runEnv, onUsage cli.OnUsageErrorFunc) []*cli.Command {
	return []*cli.Command{
		simpleCommand("whoami", "Identity, location, experience, availability, and links.", onUsage, func(ctx context.Context, c *cli.Command) error {
			return runWhoami(ctx, c, env)
		}),
		sectionCommand("about", "The biography, as published on the site.", env, onUsage, render.About, func(doc *api.Profile) any { return doc.RawSlice("biography", -1) }),
		plainSectionCommand("skills", "Core expertise, as published on the site.", env, onUsage, render.Skills, func(doc *api.Profile) any { return doc.RawSlice("expertise", -1) }),
		plainSectionCommand("experiences", "Engagements in the order published by the website.", env, onUsage, render.Experiences, func(doc *api.Profile) any { return doc.RawSlice("experience", -1) }),
		plainSectionCommand("certifications", "Certifications, the PhD, and specializations.", env, onUsage, render.Certifications, func(doc *api.Profile) any {
			return map[string]any{
				"certifications":  doc.RawSlice("certifications", -1),
				"thesis":          doc.Raw["thesis"],
				"specializations": doc.RawSlice("specializations", -1),
			}
		}),
		plainSectionCommand("community", "Ambassador and advisory roles.", env, onUsage, render.Community, func(doc *api.Profile) any { return doc.RawSlice("leadership", -1) }),
		plainSectionCommand("papers", "Doctorate and peer-reviewed papers, with code links.", env, onUsage, render.Papers, func(doc *api.Profile) any {
			return map[string]any{
				"thesis": doc.Raw["thesis"],
				"papers": doc.RawSlice("papers", -1),
			}
		}),
		projectsCommand(env, onUsage),
		plainSectionCommand("sites", "Interactive tools published alongside the writing.", env, onUsage, render.Sites, func(doc *api.Profile) any { return doc.RawSlice("site_pages", -1) }),
		articlesCommand(env, onUsage),
		searchCommand(env, onUsage),
		readCommand(env, onUsage),
		plainSectionCommand("tags", "The article tags that search --tag accepts.", env, onUsage, render.Tags, func(doc *api.Profile) any { return doc.RawSlice("tags", -1) }),
		newsCommand(env, onUsage),
		plainSectionCommand("hire", "What can be booked right now.", env, onUsage, render.Hire, func(doc *api.Profile) any { return doc.RawSlice("services", -1) }),
		mcpCommand(env, onUsage),
	}
}

func sectionCommand(name, usage string, env *runEnv, onUsage cli.OnUsageErrorFunc, renderFn func(*api.Profile, render.Options) (string, error), payloadFn func(*api.Profile) any) *cli.Command {
	return simpleCommand(name, usage, onUsage, func(ctx context.Context, c *cli.Command) error {
		doc, err := api.LoadProfile(ctx, env.version)
		if err != nil {
			return err
		}
		return emit(env.stdout, jsonEnabled(c), colorOverrideFrom(c), func(opts render.Options) (string, error) {
			return renderFn(doc, opts)
		}, payloadFn(doc))
	})
}

func plainSectionCommand(name, usage string, env *runEnv, onUsage cli.OnUsageErrorFunc, renderFn func(*api.Profile, render.Options) string, payloadFn func(*api.Profile) any) *cli.Command {
	return sectionCommand(name, usage, env, onUsage, func(doc *api.Profile, opts render.Options) (string, error) {
		return renderFn(doc, opts), nil
	}, payloadFn)
}

func simpleCommand(name, usage string, onUsage cli.OnUsageErrorFunc, action func(context.Context, *cli.Command) error) *cli.Command {
	return &cli.Command{
		Name:         name,
		Usage:        usage,
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			return action(ctx, c)
		},
	}
}

func emitPlain(stdout io.Writer, asJSON bool, colorOverride *bool, bodyFn func(render.Options) string, payload any) error {
	return emit(stdout, asJSON, colorOverride, func(opts render.Options) (string, error) {
		return bodyFn(opts), nil
	}, payload)
}

func runWhoami(ctx context.Context, c *cli.Command, env *runEnv) error {
	doc, err := api.LoadProfile(ctx, env.version)
	if err != nil {
		return err
	}
	payload := map[string]any{
		"metadata":   doc.Raw["metadata"],
		"experience": doc.RawSlice("experience", 1),
		"services":   doc.RawSlice("services", -1),
	}
	return emitPlain(env.stdout, jsonEnabled(c), colorOverrideFrom(c), func(opts render.Options) string {
		return render.Whoami(doc, opts)
	}, payload)
}

func projectsCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "projects",
		Usage:        "Open-source repositories and video series.",
		OnUsageError: onUsage,
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:  "limit",
				Value: 6,
				Usage: "How many entries to show.",
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			limit := c.Int("limit")
			if err := validateLimit(limit); err != nil {
				return err
			}
			doc, err := api.LoadProfile(ctx, env.version)
			if err != nil {
				return err
			}
			oss := doc.OpenSource[:min(limit, len(doc.OpenSource))]
			yt := doc.YoutubeSeries[:min(limit, len(doc.YoutubeSeries))]
			rawPayload := map[string]any{
				"open_source":    doc.RawSlice("open_source", limit),
				"youtube_series": doc.RawSlice("youtube_series", limit),
			}
			return emitPlain(env.stdout, jsonEnabled(c), colorOverrideFrom(c), func(opts render.Options) string {
				return render.Projects(api.ProjectsPayload{OpenSource: oss, YoutubeSeries: yt}, opts)
			}, rawPayload)
		},
	}
}

func articlesCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "articles",
		Usage:        "The most recent writing.",
		OnUsageError: onUsage,
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:  "limit",
				Value: 6,
				Usage: "How many entries to show.",
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			limit := c.Int("limit")
			if err := validateLimit(limit); err != nil {
				return err
			}
			doc, err := api.LoadProfile(ctx, env.version)
			if err != nil {
				return err
			}
			posts := content.LatestArticles(doc.Articles, limit)
			footer := fmt.Sprintf("%d published", len(doc.Articles))
			footerURL := strings.TrimRight(doc.Metadata.SiteURL, "/") + "/articles/"
			return emitPlain(env.stdout, jsonEnabled(c), colorOverrideFrom(c), func(opts render.Options) string {
				return render.Articles(posts, footer, footerURL, opts)
			}, rawArticles(posts))
		},
	}
}

func searchCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "search",
		Usage:        "Find articles by term, newest match first.",
		ArgsUsage:    "[query...]",
		OnUsageError: onUsage,
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "tag",
				Usage: "Restrict to one of the site's tags, such as Agent.",
			},
			&cli.IntFlag{
				Name:  "limit",
				Value: 10,
				Usage: "How many entries to show.",
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			limit := c.Int("limit")
			if err := validateLimit(limit); err != nil {
				return err
			}
			tag := c.String("tag")
			terms := c.Args().Slice()
			doc, err := api.LoadProfile(ctx, env.version)
			if err != nil {
				return err
			}
			if c.IsSet("tag") && !knownTag(doc.Tags, tag) {
				names := make([]string, len(doc.Tags))
				for i, t := range doc.Tags {
					names[i] = t.Name
				}
				return &api.Error{Msg: fmt.Sprintf("unknown tag '%s'; choose one of: %s", tag, strings.Join(names, ", "))}
			}
			found := content.SearchArticles(doc.Articles, strings.Join(terms, " "), tag, limit)
			footer := fmt.Sprintf("%d shown · %d published · fmind read <slug> opens one", len(found), len(doc.Articles))
			return emitPlain(env.stdout, jsonEnabled(c), colorOverrideFrom(c), func(opts render.Options) string {
				return render.Articles(found, footer, "", opts)
			}, rawArticles(found))
		},
	}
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
		OnUsageError: onUsage,
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "raw",
				Usage: "Print the Markdown source instead of rendering it.",
			},
		},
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
	doc, err := api.LoadProfile(ctx, env.version)
	if err != nil {
		return err
	}
	resolved, err := resolveArticleSlug(doc.Articles, slug, wanted)
	if err != nil {
		return err
	}
	markdown, err := api.LoadArticle(ctx, resolved, env.version)
	if err != nil {
		return err
	}
	asJSON := jsonEnabled(c)
	if c.Bool("raw") && !asJSON {
		return writeOut(env.stdout, markdown)
	}
	payload := make(map[string]any)
	if post, ok := content.ArticleBySlug(doc.Articles, resolved); ok && post.Raw != nil {
		maps.Copy(payload, post.Raw)
	}
	payload["slug"] = resolved
	payload["markdown"] = markdown
	return emit(env.stdout, asJSON, colorOverrideFrom(c), func(opts render.Options) (string, error) {
		return render.ArticleBody(markdown, opts)
	}, payload)
}

func resolveArticleSlug(articles []api.Article, slug, wanted string) (string, error) {
	matches := content.ArticleCandidates(articles, wanted)
	if len(matches) == 0 {
		return "", &api.Error{Msg: fmt.Sprintf("no article matches '%s'; try: fmind %s", slug, missingSlugHint(slug))}
	}
	if len(matches) > 1 {
		listed := strings.Join(matches[:min(10, len(matches))], ", ")
		suffix := ""
		if len(matches) > 10 {
			suffix = fmt.Sprintf(", … (+%d more)", len(matches)-10)
		}
		return "", &api.Error{Msg: fmt.Sprintf("'%s' matches %d articles: %s%s", slug, len(matches), listed, suffix)}
	}
	return matches[0], nil
}

func missingSlugHint(slug string) string {
	terms := strings.Fields(slug)
	parts := make([]string, 0, len(terms)+2)
	parts = append(parts, "search")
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
		OnUsageError: onUsage,
		Flags: []cli.Flag{
			&cli.IntFlag{
				Name:  "limit",
				Usage: "How many editions to show: 1 by default, 10 with terms.",
			},
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			limitSet := c.IsSet("limit")
			limit := c.Int("limit")
			if limitSet {
				if err := validateLimit(limit); err != nil {
					return err
				}
			}
			archive, err := api.LoadNews(ctx, env.version)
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
			found := content.SearchNews(archive.Editions, terms, count)
			footer := fmt.Sprintf("%d shown · %d editions", len(found), len(archive.Editions))
			return emitPlain(env.stdout, jsonEnabled(c), colorOverrideFrom(c), func(opts render.Options) string {
				return render.News(found, footer, archive.URL, opts)
			}, rawEditions(found))
		},
	}
}

func mcpCommand(env *runEnv, onUsage cli.OnUsageErrorFunc) *cli.Command {
	return &cli.Command{
		Name:         "mcp",
		Usage:        "Bridge website MCP tools, resources, and prompts.",
		OnUsageError: onUsage,
		Action: func(ctx context.Context, c *cli.Command) error {
			if jsonEnabled(c) {
				return cli.Exit(errors.New("mcp uses protocol-only stdio; --json applies to portfolio commands"), exitUsage)
			}
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			return mcpbridge.Serve(ctx, env.version, nil)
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
