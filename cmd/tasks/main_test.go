package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCollectCovDirs(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	dirs, err := collectCovDirs(root)
	if err != nil || len(dirs) != 0 {
		t.Fatalf("collectCovDirs(empty) = (%v, %v), want empty", dirs, err)
	}

	subA := filepath.Join(root, "run-a")
	subB := filepath.Join(root, "nested", "main-b")
	for _, dir := range []string{subA, subB} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "covmeta.1"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "empty-dir"), 0o750); err != nil {
		t.Fatal(err)
	}

	got, err := collectCovDirs(root)
	want := []string{subB, subA}
	slices.Sort(want)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("collectCovDirs() = (%v, %v), want (%v, nil)", got, err, want)
	}
	if _, err := collectCovDirs(filepath.Join(root, "missing")); err == nil {
		t.Fatal("collectCovDirs(missing) expected error")
	}
}

func TestParseCovdataOutputs(t *testing.T) {
	t.Parallel()

	pctRaw := "github.com/fmind/cli/v9/cmd/fmind\tcoverage: 90.0% of statements\n\ngithub.com/fmind/cli/v9/internal/api\tcoverage: 91.5% of statements\n"
	pkgs, err := parseCovdataPercent(pctRaw)
	if err != nil || len(pkgs) != 2 || pkgs[0].percent != 90.0 || pkgs[1].percent != 91.5 {
		t.Fatalf("parseCovdataPercent() = (%+v, %v)", pkgs, err)
	}
	for _, bad := range []string{"", "   \n", "not a valid line\n"} {
		if _, err := parseCovdataPercent(bad); err == nil {
			t.Errorf("parseCovdataPercent(%q) expected error", bad)
		}
	}

	funcRaw := "pkg/a.go:1:\tfoo\t100.0%\ntotal\t(statements)\t91.0%\n"
	total, err := parseCovdataTotal(funcRaw)
	if err != nil || total != 91.0 {
		t.Fatalf("parseCovdataTotal() = (%v, %v), want (91.0, nil)", total, err)
	}
	for _, bad := range []string{"", "   \n", "invalid total\n"} {
		if _, err := parseCovdataTotal(bad); err == nil {
			t.Errorf("parseCovdataTotal(%q) expected error", bad)
		}
	}
}

func TestParseModuleAndPackages(t *testing.T) {
	t.Parallel()

	raw := "github.com/fmind/cli/v9\tgithub.com/fmind/cli/v9/cmd/fmind" + "\n" +
		"github.com/fmind/cli/v9\tgithub.com/fmind/cli/v9/internal/api"
	mod, pkgs, err := parseModuleAndPackages(raw)
	want := []string{"github.com/fmind/cli/v9/cmd/fmind", "github.com/fmind/cli/v9/internal/api"}
	if err != nil || mod != "github.com/fmind/cli/v9" || !slices.Equal(pkgs, want) {
		t.Fatalf("parseModuleAndPackages() = (%q, %v, %v), want (%q, %v, nil)", mod, pkgs, err, "github.com/fmind/cli/v9", want)
	}
	if _, _, err := parseModuleAndPackages("   \n"); err == nil {
		t.Fatal("parseModuleAndPackages(empty) expected error")
	}
}

func TestSummarizeTestJSONAndUnknownTask(t *testing.T) {
	t.Parallel()

	raw := `{"Action":"pass","Package":"github.com/fmind/cli/v9/internal/api","Test":"TestFoo","Elapsed":0.1}` + "\n" +
		`{"Action":"pass","Package":"github.com/fmind/cli/v9/internal/api","Elapsed":0.5}`
	var out, errBuf bytes.Buffer
	summarizeTestJSON("github.com/fmind/cli/v9", []byte(raw), false, &out, &errBuf)
	if !strings.Contains(out.String(), "internal/api") || !strings.Contains(out.String(), "1 passed across 1 packages") || errBuf.Len() != 0 {
		t.Fatalf("summarize pass got out=%q err=%q", out.String(), errBuf.String())
	}

	failRaw := `{"Action":"build-output","ImportPath":"github.com/fmind/cli/v9/internal/api","Output":"./parse.go:1:1: syntax error\n"}` + "\n" +
		`{"Action":"build-fail","ImportPath":"github.com/fmind/cli/v9/internal/api"}` + "\n" +
		`{"Action":"output","Package":"github.com/fmind/cli/v9","Test":"TestBad","Output":"boom\n"}` + "\n" +
		`{"Action":"fail","Package":"github.com/fmind/cli/v9","Elapsed":0.2}`
	out.Reset()
	errBuf.Reset()
	summarizeTestJSON("github.com/fmind/cli/v9", []byte(failRaw), true, &out, &errBuf)
	if !strings.Contains(errBuf.String(), "FAIL\tinternal/api") || !strings.Contains(errBuf.String(), "FAIL\t.") || !strings.Contains(errBuf.String(), "boom") || !strings.Contains(errBuf.String(), "syntax error") {
		t.Fatalf("summarize fail got out=%q err=%q", out.String(), errBuf.String())
	}

	if err := run(t.Context(), []string{"unknown"}, &out, &errBuf); err == nil {
		t.Fatal("run(unknown) expected error")
	}
}

func TestCheckFloors(t *testing.T) {
	t.Parallel()

	const mod = "github.com/fmind/cli/v9"
	prod := []string{
		mod + "/cmd/fmind",
		mod + "/internal/api",
	}

	t.Run("passes when all floors met", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		pkgs := []packageCoverage{
			{pkg: prod[0], percent: 90.0},
			{pkg: prod[1], percent: 91.5},
		}
		if err := checkFloors(mod, prod, pkgs, 91.0, &out, &errBuf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out.String(), "Coverage: 91.0% total") || !strings.Contains(out.String(), "lowest: cmd/fmind 90.0%") || errBuf.Len() != 0 {
			t.Fatalf("out=%q err=%q", out.String(), errBuf.String())
		}
	})

	t.Run("fails on missing package", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		pkgs := []packageCoverage{{pkg: prod[0], percent: 90.0}}
		if err := checkFloors(mod, prod, pkgs, 90.0, &out, &errBuf); err == nil {
			t.Fatal("expected coverage gate failure")
		}
		if !strings.Contains(errBuf.String(), "missing for package: internal/api") {
			t.Fatalf("stderr = %q, want missing internal/api", errBuf.String())
		}
	})

	t.Run("fails below package and total floors", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		pkgs := []packageCoverage{
			{pkg: prod[0], percent: 65.0},
			{pkg: prod[1], percent: 75.0},
		}
		if err := checkFloors(mod, prod, pkgs, 70.0, &out, &errBuf); err == nil {
			t.Fatal("expected coverage gate failure")
		}
		for _, want := range []string{"below floor: cmd/fmind is 65.0%", "below floor: total is 70.0%"} {
			if !strings.Contains(errBuf.String(), want) {
				t.Errorf("stderr missing %q: %s", want, errBuf.String())
			}
		}
	})

	t.Run("fails on empty package list", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		if err := checkFloors(mod, prod, nil, 0, &out, &errBuf); err == nil {
			t.Fatal("expected error for empty package list")
		}
	})
}
