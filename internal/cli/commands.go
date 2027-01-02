package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/urfave/cli/v3"

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/errs"
	"github.com/fmind/cli/v9/internal/mcpbridge"
	"github.com/fmind/cli/v9/internal/render"
)

const (
	categoryReading   = "Reading & News"
	categoryPortfolio = "Portfolio"
	categoryAgents    = "Agents"
)

// envSourceProbe records when urfave/cli/v3 falls back to Sources (i.e. the flag was not set on CLI).
type envSourceProbe struct {
	hit *bool
}

func (p envSourceProbe) Lookup() (string, bool) {
	*p.hit = true
	return "", false
}

func (p envSourceProbe) String() string   { return "" }
func (p envSourceProbe) GoString() string { return "envSourceProbe{}" }

func profileURLFlag(fromEnv *bool) *cli.StringFlag {
	return &cli.StringFlag{
		Name:    "profile-url",
		Local:   true,
		Value:   api.DefaultProfileURL,
		Sources: cli.NewValueSourceChain(envSourceProbe{hit: fromEnv}, cli.EnvVar("FMIND_PROFILE_URL")),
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

func attachProfileURLFlag(cmd *cli.Command, env *runEnv) {
	var fromEnv bool
	cmd.Flags = append([]cli.Flag{profileURLFlag(&fromEnv)}, cmd.Flags...)
	cmd.Before = chainBefore(func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if fromEnv {
			env.profileFromEnv[cmd] = true
		}
		env.trackJSON(c)
		return ctx, nil
	}, cmd.Before)
}

func attachDataFlags(cmd *cli.Command, env *runEnv) {
	cmd.Flags = append(dataFlags(), cmd.Flags...)
	attachProfileURLFlag(cmd, env)
}

func chainBefore(first, second cli.BeforeFunc) cli.BeforeFunc {
	if second == nil {
		return first
	}
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		ctx, err := first(ctx, c)
		if err != nil {
			return ctx, err
		}
		return second(ctx, c)
	}
}

func rejectDisallowedFlags(c *cli.Command, jsonMsg, colorMsg, timeoutMsg string) error {
	if jsonMsg != "" && c.IsSet("json") {
		return errs.Usage(jsonMsg)
	}
	if colorMsg != "" && (c.IsSet("color") || c.IsSet("no-color")) {
		return errs.Usage(colorMsg)
	}
	if timeoutMsg != "" && c.IsSet("timeout") {
		return errs.Usage(timeoutMsg)
	}
	return nil
}

func effectiveProfileURL(c *cli.Command, env *runEnv) string {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet("profile-url") && !env.profileFromEnv[cmd] {
			return cmd.String("profile-url")
		}
	}
	return effectiveString(c, "profile-url")
}

func validateRootBefore(env *runEnv, rootFromEnv *bool) cli.BeforeFunc {
	return func(ctx context.Context, c *cli.Command) (context.Context, error) {
		if *rootFromEnv {
			env.profileFromEnv[c] = true
		}
		env.trackJSON(c)
		explicitProfileURL := c.IsSet("profile-url") && !*rootFromEnv
		if c.Bool("version") {
			if c.Args().Len() > 0 {
				return ctx, errs.Usage("unexpected argument with --version: " + c.Args().First())
			}
			if explicitProfileURL {
				return ctx, errs.Usage("--profile-url cannot be used with --version")
			}
			return ctx, rejectDisallowedFlags(c,
				"--json cannot be used with --version",
				"--color cannot be used with --version",
				"--timeout cannot be used with --version",
			)
		}
		if c.Args().First() == "completion" {
			if explicitProfileURL {
				return ctx, errs.Usage("completion outputs shell scripts; --profile-url applies to network commands")
			}
			return ctx, rejectDisallowedFlags(c,
				"completion outputs shell scripts; --json applies to data commands",
				"completion outputs shell scripts; --color applies to data commands",
				"completion outputs shell scripts; --timeout applies to network commands",
			)
		}
		return ctx, nil
	}
}

func newRootCommand(env *runEnv) *cli.Command {
	var rootFromEnv bool
	cmd := &cli.Command{
		Name:                  "fmind",
		Usage:                 "Read Médéric Hurier's (Fmind) portfolio and daily news from the terminal",
		Description:           "Every command is read-only and fetches live documents from https://www.fmind.dev with no local cache. Without a command, show the whoami card. Use mcp for the stdio MCP bridge.\n\nColor env vars: NO_COLOR, CLICOLOR=0, FORCE_COLOR, and CLICOLOR_FORCE.\nExit codes: 0 ok, 1 failure, 2 usage, 130 interrupt, 143 term.",
		HideVersion:           true,
		HideHelpCommand:       true,
		EnableShellCompletion: true,
		Writer:                env.stdout,
		ErrWriter:             env.stderr,
		ExitErrHandler:        func(_ context.Context, _ *cli.Command, _ error) {},
		OnUsageError: func(_ context.Context, c *cli.Command, err error, _ bool) error {
			env.trackJSON(c)
			return errs.Usage(err.Error())
		},
		Flags: []cli.Flag{
			profileURLFlag(&rootFromEnv),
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
		Before: validateRootBefore(env, &rootFromEnv),
		Action: func(ctx context.Context, c *cli.Command) error {
			if c.Bool("version") {
				return writeOut(env.stdout, fmt.Sprintf("fmind %s\n", env.version))
			}
			if c.Args().Len() > 0 {
				return errs.Usage("unknown command: " + c.Args().First())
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

	cmd.Commands = allSubcommands(env)
	return cmd
}

func withClient(c *cli.Command, env *runEnv, fn func(*api.Client) error) error {
	client := api.NewClient(effectiveProfileURL(c, env), effectiveDuration(c, "timeout"), env.version)
	defer client.Close()
	return fn(client)
}

func allSubcommands(env *runEnv) []*cli.Command {
	return []*cli.Command{
		articlesCommand(env),
		readCommand(categoryReading, env),
		newsCommand(env),
		simpleCommand("whoami", categoryPortfolio, "Identity, location, experience, availability, and links.", "JSON keys: metadata, experience (featured entry), services.", env, func(ctx context.Context, c *cli.Command) error {
			return runWhoami(ctx, c, env)
		}),
		sectionCommand("profile", "Full identity card and section summary, or the complete JSON document.", "Validates all sections and emits the complete /api/profile document in --json.", env, api.SectionAll, render.Profile, func(doc *api.Profile) any { return doc.Raw }),
		sectionCommandErr("about", "The biography, as published on the site.", "JSON keys: biography.", env, api.SectionBiography, render.About, func(doc *api.Profile) any {
			return struct {
				Biography []string `json:"biography"`
			}{Biography: doc.Biography}
		}),
		sectionCommand("skills", "Core expertise, as published on the site.", "JSON keys: expertise.", env, api.SectionExpertise, render.Skills, func(doc *api.Profile) any {
			return struct {
				Expertise []api.Expertise `json:"expertise"`
			}{Expertise: doc.Expertise}
		}),
		sectionCommand("experiences", "Engagements in the order published by the website.", "JSON keys: experience.", env, api.SectionExperience, render.Experiences, func(doc *api.Profile) any {
			return struct {
				Experience []api.Experience `json:"experience"`
			}{Experience: doc.Experience}
		}),
		sectionCommand("certifications", "Certifications, the PhD, and specializations.", "JSON keys: certifications, thesis, specializations.", env, api.SectionCertifications|api.SectionThesis|api.SectionSpecializations, render.Certifications, func(doc *api.Profile) any {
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
		sectionCommand("community", "Ambassador and advisory roles.", "JSON keys: leadership.", env, api.SectionLeadership, render.Community, func(doc *api.Profile) any {
			return struct {
				Leadership []api.Leadership `json:"leadership"`
			}{Leadership: doc.Leadership}
		}),
		sectionCommand("papers", "Doctorate and peer-reviewed papers, with code links.", "JSON keys: thesis, papers.", env, api.SectionThesis|api.SectionPapers, render.Papers, func(doc *api.Profile) any {
			return struct {
				Thesis api.Thesis  `json:"thesis"`
				Papers []api.Paper `json:"papers"`
			}{
				Thesis: doc.Thesis,
				Papers: doc.Papers,
			}
		}),
		sectionCommand("projects", "Open-source repositories and video series.", "JSON keys: open_source, youtube_series.", env, api.SectionOpenSource|api.SectionYoutubeSeries, render.Projects, func(doc *api.Profile) any {
			return struct {
				OpenSource    []api.OpenSourceProject `json:"open_source"`
				YouTubeSeries []api.YoutubeSeries     `json:"youtube_series"`
			}{
				OpenSource:    doc.OpenSource,
				YouTubeSeries: doc.YoutubeSeries,
			}
		}),
		sectionCommand("sites", "Interactive tools published alongside the writing.", "JSON keys: site_pages.", env, api.SectionSitePages, render.Sites, func(doc *api.Profile) any {
			return struct {
				SitePages []api.SitePage `json:"site_pages"`
			}{SitePages: doc.SitePages}
		}),
		sectionCommand("hire", "What can be booked right now.", "JSON keys: services.", env, api.SectionServices, render.Hire, func(doc *api.Profile) any {
			return struct {
				Services []api.Service `json:"services"`
			}{Services: doc.Services}
		}),
		mcpCommand(env),
	}
}

func sectionCommand(name, usage, desc string, env *runEnv, sections api.ProfileSection, renderFn func(*api.Profile, render.Options) string, payloadFn func(*api.Profile) any) *cli.Command {
	return sectionCommandErr(name, usage, desc, env, sections, func(doc *api.Profile, opts render.Options) (string, error) {
		return renderFn(doc, opts), nil
	}, payloadFn)
}

func sectionCommandErr(name, usage, desc string, env *runEnv, sections api.ProfileSection, renderFn func(*api.Profile, render.Options) (string, error), payloadFn func(*api.Profile) any) *cli.Command {
	return simpleCommand(name, categoryPortfolio, usage, desc, env, func(ctx context.Context, c *cli.Command) error {
		return withClient(c, env, func(client *api.Client) error {
			doc, err := client.LoadProfileSections(ctx, sections)
			if err != nil {
				return err
			}
			return emit(env.stdout, effectiveBool(c, "json"), effectiveColor(c), effectiveBool(c, "no-color"), func(opts render.Options) (string, error) {
				return renderFn(doc, opts)
			}, payloadFn(doc))
		})
	})
}

func simpleCommand(name, category, usage, desc string, env *runEnv, action func(context.Context, *cli.Command) error) *cli.Command {
	cmd := &cli.Command{
		Name:        name,
		Category:    category,
		Usage:       usage,
		Description: desc,
		Action: func(ctx context.Context, c *cli.Command) error {
			env.trackJSON(c)
			if err := rejectExtraArgs(c); err != nil {
				return err
			}
			return action(ctx, c)
		},
	}
	if category != "" {
		attachDataFlags(cmd, env)
	} else {
		attachProfileURLFlag(cmd, env)
	}
	return cmd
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

func mcpCommand(env *runEnv) *cli.Command {
	cmd := &cli.Command{
		Name:        "mcp",
		Category:    categoryAgents,
		Usage:       "Bridge website MCP tools, resources, and prompts.",
		Description: "Protocol-only stdio bridge to the upstream /mcp endpoint with no caching or cookies. --json is not supported.\n\nExamples:\n  fmind mcp\n  fmind mcp --timeout 30s",
		Flags:       []cli.Flag{timeoutFlag(false)},
	}
	attachProfileURLFlag(cmd, env)
	cmd.Action = func(ctx context.Context, c *cli.Command) error {
		env.trackJSON(c)
		if err := rejectDisallowedFlags(c.Root(),
			"mcp uses protocol-only stdio; --json applies to data commands",
			"mcp uses protocol-only stdio; --color applies to data commands",
			"",
		); err != nil {
			return err
		}
		if err := rejectExtraArgs(c); err != nil {
			return err
		}
		return mcpbridge.Serve(ctx, effectiveProfileURL(c, env), env.version, effectiveDuration(c, "timeout"), nil)
	}
	return cmd
}
