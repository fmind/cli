package main_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCLIBinary(t *testing.T) {
	t.Parallel()

	bin := filepath.Join(t.TempDir(), "fmind")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}

	verCmd := exec.CommandContext(t.Context(), bin, "--version")
	var verErr bytes.Buffer
	verCmd.Stderr = &verErr
	ver, err := verCmd.Output()
	verOut := strings.TrimSpace(string(ver))
	verNum, hasPrefix := strings.CutPrefix(verOut, "fmind ")
	if err != nil || verErr.Len() != 0 || !hasPrefix || verNum == "" || strings.ContainsAny(verNum, " \t\r\n") {
		t.Fatalf("--version = (%q, %q, %v), want 'fmind <version>'", ver, verErr.String(), err)
	}

	helpCmd := exec.CommandContext(t.Context(), bin, "--help")
	var helpErr bytes.Buffer
	helpCmd.Stderr = &helpErr
	helpOut, err := helpCmd.Output()
	if err != nil || helpErr.Len() != 0 || !strings.Contains(string(helpOut), "whoami") || !strings.Contains(string(helpOut), "mcp") {
		t.Fatalf("--help = (%q, %q, %v)", helpOut, helpErr.String(), err)
	}

	for _, tc := range [][]string{
		{"--unknown-flag"},
		{"unknown-subcommand"},
		{"articles", "--unknown-flag"},
		{"whoami", "unexpected-arg"},
		{"--version", "whoami"},
	} {
		bad := exec.CommandContext(t.Context(), bin, tc...)
		var stdout, stderr bytes.Buffer
		bad.Stdout = &stdout
		bad.Stderr = &stderr
		err = bad.Run()
		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exitErr.ExitCode() != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "fmind: ") {
			t.Fatalf("%v got (err=%v, stdout=%q, stderr=%q), want exit 2 with fmind: stderr", tc, err, stdout.String(), stderr.String())
		}
	}

	if runtime.GOOS != "windows" {
		// Broken stdout pipe (EPIPE) exits 0 without stderr noise.
		pipeCmd := exec.CommandContext(t.Context(), bin, "--help")
		pr, pw, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		_ = pr.Close()
		pipeCmd.Stdout = pw
		var pipeErr bytes.Buffer
		pipeCmd.Stderr = &pipeErr
		runErr := pipeCmd.Run()
		_ = pw.Close()
		if runErr != nil || pipeErr.Len() != 0 {
			t.Fatalf("EPIPE exit = %v (stderr=%q), want nil/empty", runErr, pipeErr.String())
		}
	}
}
