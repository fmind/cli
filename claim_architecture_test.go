package fmind_test

import (
	"testing"

	"github.com/fmind/go-claims"
	"github.com/fmind/go-claims/packages"
)

var modArchitecture = claims.Module{
	Slug:        "architecture",
	Title:       "Architecture",
	Description: "Acyclic internal package layers, confined third-party dependencies, and verified system boundaries.",
}

func TestClaimArchitectureLayers(t *testing.T) {
	t.Parallel()
	modArchitecture.Test(t, claims.Spec{
		ID:          "ARCH-LAYERS",
		Title:       "Internal packages follow a strict one-way layer DAG with confined third-party dependencies",
		Description: "Production Go packages stay strictly acyclic from `cmd/fmind` down to `internal/errs` and `internal/textguard`, keeping transport, content, error, and terminal-guard packages stdlib-only.",
		Tags:        []string{"architecture", "cli"},
	}, func(c *claims.C) {
		packages.Check(c, packages.Spec{
			Group:          "packages",
			Title:          "Package Layers",
			SkipDirs:       []string{"docs"},
			IgnorePackages: []string{"."},
			ForbidExternal: []string{"internal/api", "internal/content", "internal/errs", "internal/textguard"},
			AllowExternal: []packages.EdgeRule{
				{From: "internal/cli", To: "github.com/urfave/cli/v3"},
				{From: "internal/mcpbridge", To: "github.com/modelcontextprotocol/go-sdk/..."},
				{From: "internal/render", To: "github.com/yuin/goldmark/..."},
				{From: "internal/render", To: "golang.org/x/term"},
			},
			Layers: []packages.Layer{
				{Level: 4, Name: "Entrypoint", Packages: []string{"cmd/fmind"}},
				{Level: 3, Name: "CLI Surface", Packages: []string{"internal/cli"}},
				{Level: 2, Name: "Domain, Render, and Bridge", Packages: []string{"internal/content", "internal/mcpbridge", "internal/render"}},
				{Level: 1, Name: "Transport", Packages: []string{"internal/api"}},
				{Level: 0, Name: "Primitives", Packages: []string{"internal/errs", "internal/textguard"}},
			},
		})
	})
}
