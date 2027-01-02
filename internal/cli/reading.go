package cli

import (
	"context"
	"encoding/json/jsontext"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/content"
	"github.com/fmind/cli/v9/internal/errs"
	"github.com/fmind/cli/v9/internal/render"
)

const filteredDefaultLimit = 10

func resolveListLimit(c *cli.Command, defaultUnfiltered int, filtered bool) (int, error) {
	if c.IsSet("limit") {
		limit := c.Int("limit")
		if err := validateLimit(limit); err != nil {
			return 0, err
		}
		return limit, nil
	}
	if filtered {
		return filteredDefaultLimit, nil
	}
	return defaultUnfiltered, nil
}

func stripExtraMarkdown(extra map[string]jsontext.Value) map[string]jsontext.Value {
	if extra == nil {
		return nil
	}
	cloned := maps.Clone(extra)
	delete(cloned, "markdown")
	return cloned
}

func emitMarkdownDoc(c *cli.Command, env *runEnv, markdown string, payload any) error {
	asJSON := effectiveBool(c, "json")
	if c.Bool("raw") && !asJSON {
		return writeOut(env.stdout, markdown)
	}
	return emit(env.stdout, asJSON, effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) (string, error) {
		return render.ArticleBody(markdown, opts)
	}, payload)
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

func rejectParentFilterFlags(parent string, flagNames []string) cli.BeforeFunc {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		first := c.Args().First()
		if first == "" || c.Command(first) == nil {
			return ctx, nil
		}
		for _, name := range flagNames {
			if c.IsSet(name) {
				return ctx, errs.Usage(fmt.Sprintf("%s %s does not accept parent flag --%s", parent, first, name))
			}
		}
		return ctx, nil
	}
}

func articlesCommand(env *runEnv) *cli.Command {
	listCmd := &cli.Command{
		Name:        "list",
		Usage:       "List or filter published writing, newest first.",
		Description: "Shows 6 recent articles by default or up to 10 matching articles with -q/--query or --tag. JSON keys: articles, total, truncated.\n\nExamples:\n  fmind articles list\n  fmind articles list -q 'agent security' --tag MLOps --limit 5\n  fmind articles list --json",
		Flags:       articleListFlags(false),
		Action: func(ctx context.Context, c *cli.Command) error {
			return runArticles(ctx, c, env)
		},
	}
	attachProfileURLFlag(listCmd, env)

	cmd := &cli.Command{
		Name:        "articles",
		Category:    categoryReading,
		Usage:       "Browse, filter, read, and list tags for published writing.",
		Description: "Shows 6 recent articles by default or up to 10 matching articles with -q/--query or --tag. Subcommands: list, read, tags. JSON keys: articles, total, truncated.\n\nExamples:\n  fmind articles\n  fmind articles -q 'agent security' --tag MLOps --limit 5\n  fmind articles read agents-md-speaks-unix\n  fmind articles tags",
		Before:      rejectParentFilterFlags("articles", []string{"query", "tag", "limit"}),
		Flags:       articleListFlags(true),
		Commands: []*cli.Command{
			listCmd,
			readCommand("", env),
			articlesTagsCommand(env),
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			return runArticles(ctx, c, env)
		},
	}
	attachDataFlags(cmd, env)
	return cmd
}

func articlesTagsCommand(env *runEnv) *cli.Command {
	return simpleCommand("tags", "", "The article tags that articles --tag accepts.", "JSON keys: tags (each with article_count).", env, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			doc, err := client.LoadProfileSections(ctx, api.SectionTags|api.SectionArticles)
			if err != nil {
				return err
			}
			counts := content.TagCounts(doc.Articles)
			enriched := make([]api.Tag, len(doc.Tags))
			for i, tag := range doc.Tags {
				count := counts[strings.ToLower(strings.TrimSpace(tag.Name))]
				tag.ArticleCount = new(count)
				enriched[i] = tag
			}
			return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
				return render.Tags(enriched, opts)
			}, struct {
				Tags []api.Tag `json:"tags"`
			}{Tags: enriched})
		})
	})
}

func runArticles(ctx context.Context, c *cli.Command, env *runEnv) error {
	env.trackJSON(c)
	if err := rejectExtraArgs(c); err != nil {
		return err
	}
	tag := c.String("tag")
	tagSet := c.IsSet("tag")
	terms := c.String("query")
	filtered := tagSet || strings.TrimSpace(terms) != ""
	count, err := resolveListLimit(c, 6, filtered)
	if err != nil {
		return err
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
		if tagSet {
			names := make([]string, len(doc.Tags))
			for i, t := range doc.Tags {
				names[i] = t.Name
			}
			if err := validateTaxonomy(true, tag, names, "tag"); err != nil {
				return err
			}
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

func validateTaxonomy(set bool, value string, valid []string, label string) error {
	if !set {
		return nil
	}
	want := strings.TrimSpace(value)
	if slices.ContainsFunc(valid, func(v string) bool { return strings.EqualFold(strings.TrimSpace(v), want) }) {
		return nil
	}
	hint := "No " + label + " values published."
	if len(valid) > 0 {
		hint = "Choose one of: " + strings.Join(valid, ", ")
	}
	return errs.NotFound(fmt.Sprintf("unknown %s '%s'", label, value), hint)
}

func parseSlugArg(c *cli.Command) (slug, wanted string, err error) {
	if c.Args().Len() == 0 {
		return "", "", errs.Usage("missing <slug> argument")
	}
	if c.Args().Len() > 1 {
		return "", "", errs.Usage("unexpected argument: " + c.Args().Get(1))
	}
	slug = c.Args().First()
	wanted = strings.ToLower(strings.TrimSpace(slug))
	if wanted == "" {
		return "", "", errs.Usage("slug must not be empty")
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

func readCommand(category string, env *runEnv) *cli.Command {
	prefix := "fmind read"
	if category == "" {
		prefix = "fmind articles read"
	}
	cmd := &cli.Command{
		Name:        "read",
		Category:    category,
		Usage:       "Read one article from its published Markdown.",
		ArgsUsage:   "<slug>",
		Description: fmt.Sprintf("Resolves an exact or unique partial slug. --json overrides --raw and emits article metadata plus slug and markdown.\n\nExamples:\n  %s agents-md-speaks-unix\n  %s agents-md --raw\n  %s agents-md --json", prefix, prefix, prefix),
		Flags: []cli.Flag{&cli.BoolFlag{
			Name:  "raw",
			Usage: "Print the Markdown source instead of rendering it.",
		}},
		Action: func(ctx context.Context, c *cli.Command) error {
			return runRead(ctx, c, env)
		},
	}
	if category != "" {
		attachDataFlags(cmd, env)
	} else {
		attachProfileURLFlag(cmd, env)
	}
	return cmd
}

func runRead(ctx context.Context, c *cli.Command, env *runEnv) error {
	env.trackJSON(c)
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
		post, _ := content.ArticleBySlug(doc.Articles, resolved)
		post.Slug = resolved
		post.Extra = stripExtraMarkdown(post.Extra)
		payload := struct {
			api.Article

			Markdown string `json:"markdown"`
		}{Article: post, Markdown: markdown}
		return emitMarkdownDoc(c, env, markdown, payload)
	})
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

func newsCommand(env *runEnv) *cli.Command {
	listCmd := &cli.Command{
		Name:        "list",
		Usage:       "List or filter daily curated links, newest edition first.",
		Description: "Shows 1 edition by default or up to 10 matching editions with -q/--query, --category, or --medium. JSON keys: url, editions, total, truncated.\n\nExamples:\n  fmind news list\n  fmind news list -q agent --category security --medium article\n  fmind news list --json",
		Flags:       newsListFlags(false),
		Action: func(ctx context.Context, c *cli.Command) error {
			return runNews(ctx, c, env)
		},
	}
	attachProfileURLFlag(listCmd, env)

	cmd := &cli.Command{
		Name:        "news",
		Category:    categoryReading,
		Usage:       "Browse, filter, read, and list categories or mediums for daily links.",
		Description: "Shows 1 edition by default or up to 10 matching editions with -q/--query, --category, or --medium. Subcommands: list, read, categories, mediums. JSON keys: url, editions, total, truncated.\n\nExamples:\n  fmind news\n  fmind news -q agent --category security --medium article\n  fmind news read 2026-12-23\n  fmind news categories",
		Before:      rejectParentFilterFlags("news", []string{"query", "category", "medium", "limit"}),
		Flags:       newsListFlags(true),
		Commands: []*cli.Command{
			listCmd,
			newsReadCommand(env),
			newsCategoriesCommand(env),
			newsMediumsCommand(env),
		},
		Action: func(ctx context.Context, c *cli.Command) error {
			return runNews(ctx, c, env)
		},
	}
	attachDataFlags(cmd, env)
	return cmd
}

func toRenderTaxonomy(items []content.TaxonomyCount) []render.TaxonomyItem {
	out := make([]render.TaxonomyItem, len(items))
	for i, item := range items {
		out[i] = render.TaxonomyItem{Name: item.Name, Count: item.LinkCount}
	}
	return out
}

func newsTaxonomyCommand(name, flag, usage, desc, empty string, env *runEnv, countFn func([]api.NewsEdition) []content.TaxonomyCount) *cli.Command {
	return simpleCommand(name, "", usage, desc, env, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			archive, err := client.LoadNews(ctx)
			if err != nil {
				return err
			}
			items := countFn(archive.Editions)
			return emitPlain(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) string {
				return render.NewsTaxonomy(flag, empty, toRenderTaxonomy(items), opts)
			}, map[string][]content.TaxonomyCount{name: items})
		})
	})
}

func newsCategoriesCommand(env *runEnv) *cli.Command {
	return newsTaxonomyCommand("categories", "--category", "The news categories that news --category accepts.", "JSON keys: categories (each with name and link_count).", "no category published", env, content.NewsCategoryCounts)
}

func newsMediumsCommand(env *runEnv) *cli.Command {
	return newsTaxonomyCommand("mediums", "--medium", "The news mediums that news --medium accepts.", "JSON keys: mediums (each with name and link_count).", "no medium published", env, content.NewsMediumCounts)
}

func runNews(ctx context.Context, c *cli.Command, env *runEnv) error {
	env.trackJSON(c)
	if err := rejectExtraArgs(c); err != nil {
		return err
	}
	category := c.String("category")
	catSet := c.IsSet("category")
	medium := c.String("medium")
	medSet := c.IsSet("medium")
	terms := c.String("query")
	filtered := catSet || medSet || strings.TrimSpace(terms) != ""
	count, err := resolveListLimit(c, 1, filtered)
	if err != nil {
		return err
	}
	return withClient(c, env, func(client *api.Client) error {
		var (
			archive *api.NewsArchive
			err     error
		)
		if !filtered && count <= 100 {
			archive, err = client.LoadNewsPage(ctx, count)
		} else {
			archive, err = client.LoadNews(ctx)
		}
		if err != nil {
			return err
		}
		if err := validateTaxonomy(catSet, category, content.NewsCategories(archive.Editions), "category"); err != nil {
			return err
		}
		if err := validateTaxonomy(medSet, medium, content.NewsMediums(archive.Editions), "medium"); err != nil {
			return err
		}
		found, total := content.SearchNews(archive.Editions, terms, category, medium, count)
		if !filtered && archive.Total > total {
			total = archive.Total
		}
		footer := fmt.Sprintf("%d shown · %d editions", len(found), total)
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

func newsReadCommand(env *runEnv) *cli.Command {
	cmd := &cli.Command{
		Name:        "read",
		Usage:       "Read one news edition from its published Markdown.",
		ArgsUsage:   "<slug>",
		Description: "Resolves an exact or unique partial edition slug. --json overrides --raw and emits edition metadata plus slug and markdown.\n\nExamples:\n  fmind news read 2026-12-23\n  fmind news read 2026-12-23 --raw\n  fmind news read 2026-12-23 --json",
		Flags: []cli.Flag{&cli.BoolFlag{
			Name:  "raw",
			Usage: "Print the Markdown source instead of rendering it.",
		}},
		Action: func(ctx context.Context, c *cli.Command) error {
			env.trackJSON(c)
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
				edition.Slug = resolved
				edition.Extra = stripExtraMarkdown(edition.Extra)
				payload := struct {
					api.NewsEdition

					Markdown string `json:"markdown"`
				}{NewsEdition: edition, Markdown: markdown}
				return emitMarkdownDoc(c, env, markdown, payload)
			})
		},
	}
	attachProfileURLFlag(cmd, env)
	return cmd
}
