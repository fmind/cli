package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseCovdataAndFloors(t *testing.T) {
	t.Parallel()

	pctRaw := strings.Join([]string{
		"github.com/fmind/cli/v6/cmd/fmind\tcoverage: 78.5% of statements",
		"github.com/fmind/cli/v6/internal/api\tcoverage: 86.2% of statements",
		"",
	}, "\n")
	pkgs, err := parseCovdataPercent(pctRaw)
	if err != nil || len(pkgs) != 2 || pkgs[0].percent != 78.5 || pkgs[1].percent != 86.2 {
		t.Fatalf("parseCovdataPercent = (%+v, %v)", pkgs, err)
	}
	if _, err := parseCovdataPercent("bad line"); err == nil {
		t.Fatal("expected parse error for malformed percent line")
	}

	total, err := parseCovdataTotal("fn line\ntotal\t(statements)\t83.4%\n")
	if err != nil || total != 83.4 {
		t.Fatalf("parseCovdataTotal = (%v, %v)", total, err)
	}
	if _, err := parseCovdataTotal("no total here"); err == nil {
		t.Fatal("expected parse error for missing total line")
	}

	prod := make([]string, 0, 3)
	prod = append(prod, "github.com/fmind/cli/v6/cmd/fmind", "github.com/fmind/cli/v6/internal/api")
	var stdout, stderr bytes.Buffer
	if err := checkFloors(prod, pkgs, 83.4, 80.0, 70.0, &stdout, &stderr); err != nil {
		t.Fatalf("passing floors failed: %v (stderr=%s)", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "83.4% total") || !strings.Contains(stdout.String(), "cmd/fmind 78.5%") {
		t.Fatalf("unexpected summary: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if err := checkFloors(append(prod, "github.com/fmind/cli/v6/internal/missing"), pkgs, 79.0, 80.0, 79.0, &stdout, &stderr); err == nil {
		t.Fatal("expected failing floor error")
	}
	for _, want := range []string{"internal/missing", "cmd/fmind is 78.5%", "total is 79.0%"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr missing %q: %q", want, stderr.String())
		}
	}
}
