// Command covergate runs the offline Go test suite with merged unit and
// black-box GOCOVERDIR coverage, checks living specs drift, and enforces floors.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	minTotalCoverage   = 80.0
	minPackageCoverage = 70.0
	modulePrefix       = "github.com/fmind/cli/v6/"
)

var (
	covPctLineRe = regexp.MustCompile(`^(\S+)\s+coverage:\s+([0-9]+(?:\.[0-9]+)?)% of statements$`)
	covTotalRe   = regexp.MustCompile(`^total\s+\(statements\)\s+([0-9]+(?:\.[0-9]+)?)%$`)
)

type packageCoverage struct {
	pkg     string
	percent float64
}

func runCmdOutput(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // only invoked with fixed "go" subcommands and discovered package paths
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		if errBuf.Len() > 0 {
			return "", fmt.Errorf("%s %s: %w\n%s", name, strings.Join(args, " "), err, strings.TrimSpace(errBuf.String()))
		}
		return "", fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out.String(), nil
}

func listProductionPackages(ctx context.Context) ([]string, error) {
	raw, err := runCmdOutput(ctx, "go", "list", "./cmd/...", "./internal/...")
	if err != nil {
		return nil, err
	}
	var pkgs []string
	for line := range strings.SplitSeq(raw, "\n") {
		pkg := strings.TrimSpace(line)
		if pkg == "" || strings.HasSuffix(pkg, "/internal/covergate") || strings.HasSuffix(pkg, "/internal/smoke") {
			continue
		}
		pkgs = append(pkgs, pkg)
	}
	if len(pkgs) == 0 {
		return nil, errors.New("no production packages discovered under cmd and internal")
	}
	return pkgs, nil
}

func collectCovDirs(root string) ([]string, error) {
	seen := make(map[string]bool)
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		seen[filepath.Dir(p)] = true
		return nil
	})
	if err != nil {
		return nil, err
	}
	dirs := make([]string, 0, len(seen))
	for dir := range seen {
		dirs = append(dirs, dir)
	}
	slices.Sort(dirs)
	return dirs, nil
}

func parseCovdataPercent(raw string) ([]packageCoverage, error) {
	var out []packageCoverage
	for line := range strings.SplitSeq(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		m := covPctLineRe.FindStringSubmatch(trimmed)
		if m == nil {
			return nil, fmt.Errorf("unexpected covdata percent line: %q", trimmed)
		}
		pct, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid coverage percentage %q: %w", m[2], err)
		}
		out = append(out, packageCoverage{pkg: m[1], percent: pct})
	}
	if len(out) == 0 {
		return nil, errors.New("covdata percent returned no package coverage data")
	}
	return out, nil
}

func parseCovdataTotal(raw string) (float64, error) {
	lines := strings.Split(strings.TrimSpace(raw), "\n")
	for _, line := range slices.Backward(lines) {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		m := covTotalRe.FindStringSubmatch(trimmed)
		if m == nil {
			return 0, fmt.Errorf("unexpected covdata func total line: %q", trimmed)
		}
		return strconv.ParseFloat(m[1], 64)
	}
	return 0, errors.New("covdata func returned no total coverage line")
}

func shortPkg(pkg string) string {
	return strings.TrimPrefix(pkg, modulePrefix)
}

func checkFloors(prodPkgs []string, pkgs []packageCoverage, total, minTotal, minPkg float64, stdout, stderr io.Writer) error {
	seen := make(map[string]bool, len(pkgs))
	for _, pc := range pkgs {
		seen[pc.pkg] = true
	}
	var missing []string
	for _, pkg := range prodPkgs {
		if !seen[pkg] {
			missing = append(missing, shortPkg(pkg))
		}
	}
	slices.Sort(missing)
	for _, name := range missing {
		_, _ = fmt.Fprintf(stderr, "coverage missing for package: %s\n", name)
	}

	lowest := pkgs[0]
	var below []packageCoverage
	for _, pc := range pkgs {
		if pc.percent < lowest.percent {
			lowest = pc
		}
		if pc.percent < minPkg {
			below = append(below, pc)
		}
	}
	if _, err := fmt.Fprintf(stdout, "Coverage: %.1f%% total (floor: %.1f%%, min package: %.1f%%, lowest: %s %.1f%%)\n",
		total, minTotal, minPkg, shortPkg(lowest.pkg), lowest.percent); err != nil {
		return err
	}
	if len(missing) == 0 && total >= minTotal && len(below) == 0 {
		return nil
	}
	for _, pc := range below {
		_, _ = fmt.Fprintf(stderr, "coverage below floor: %s is %.1f%% (< %.1f%%)\n", shortPkg(pc.pkg), pc.percent, minPkg)
	}
	if total < minTotal {
		_, _ = fmt.Fprintf(stderr, "coverage below floor: total is %.1f%% (< %.1f%%)\n", total, minTotal)
	}
	return errors.New("coverage gate failed")
}

func run(ctx context.Context, stdout, stderr io.Writer) error {
	prodPkgs, err := listProductionPackages(ctx)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "fmind-cover-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	unitDir := filepath.Join(tmp, "unit")
	blackboxDir := filepath.Join(tmp, "blackbox")
	eventsPath := filepath.Join(tmp, "events.jsonl")
	if err := os.MkdirAll(unitDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(blackboxDir, 0o700); err != nil {
		return err
	}
	pkgCSV := strings.Join(prodPkgs, ",")

	testCmd := exec.CommandContext(ctx, "gotestsum", //nolint:gosec // invokes the repository's locked gotestsum with fixed arguments
		"--format", "pkgname", "--format-hide-empty-pkg",
		"--jsonfile", eventsPath, "--",
		"-race", "-count=1", "-shuffle=on",
		"-cover", "-covermode=atomic", "-coverpkg="+pkgCSV,
		"./...", "-args", "-test.gocoverdir="+unitDir,
	)
	testCmd.Stdout = stdout
	testCmd.Stderr = stderr
	testCmd.Env = append(os.Environ(), "TZ=UTC", "FMIND_TEST_GOCOVERDIR="+blackboxDir)
	if err := testCmd.Run(); err != nil {
		return err
	}

	evFile, err := os.Open(eventsPath) //nolint:gosec // reads the temp event stream written by gotestsum above
	if err != nil {
		return err
	}
	defer func() { _ = evFile.Close() }()
	claimsCmd := exec.CommandContext(ctx, "go", "tool", "go-claims", "check", "-stdin")
	claimsCmd.Stdin = evFile
	claimsCmd.Stdout = stdout
	claimsCmd.Stderr = stderr
	if err := claimsCmd.Run(); err != nil {
		return err
	}

	unitDirs, err := collectCovDirs(unitDir)
	if err != nil {
		return err
	}
	if len(unitDirs) == 0 {
		return errors.New("unit coverage directory is empty; expected covdata files")
	}
	blackboxDirs, err := collectCovDirs(blackboxDir)
	if err != nil {
		return err
	}
	if len(blackboxDirs) == 0 {
		return errors.New("black-box coverage directory is empty; expected covdata files")
	}
	allDirs := make([]string, 0, len(unitDirs)+len(blackboxDirs))
	allDirs = append(allDirs, unitDirs...)
	allDirs = append(allDirs, blackboxDirs...)

	pkgArg := "-pkg=" + pkgCSV
	inArg := "-i=" + strings.Join(allDirs, ",")
	pctRaw, err := runCmdOutput(ctx, "go", "tool", "covdata", "percent", pkgArg, inArg)
	if err != nil {
		return err
	}
	funcRaw, err := runCmdOutput(ctx, "go", "tool", "covdata", "func", pkgArg, inArg)
	if err != nil {
		return err
	}
	pkgs, err := parseCovdataPercent(pctRaw)
	if err != nil {
		return err
	}
	total, err := parseCovdataTotal(funcRaw)
	if err != nil {
		return err
	}
	return checkFloors(prodPkgs, pkgs, total, minTotalCoverage, minPackageCoverage, stdout, stderr)
}

func main() {
	if err := run(context.Background(), os.Stdout, os.Stderr); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "covergate: %v\n", err)
		os.Exit(1)
	}
}
