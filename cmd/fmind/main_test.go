package main_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func currentModulePath(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "list", "-m").Output()
	if err != nil {
		t.Fatalf("go list -m failed: %v", err)
	}
	mod := strings.TrimSpace(string(out))
	if mod == "" {
		t.Fatal("go list -m returned empty module path")
	}
	return mod
}

func buildTestBinary(t *testing.T, coverPkg string, extraArgs ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "fmind")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	withCover := strings.TrimSpace(os.Getenv("FMIND_TEST_GOCOVERDIR")) != ""
	args := []string{"build"}
	if withCover {
		args = append(args, "-cover", "-covermode=atomic", "-coverpkg="+coverPkg)
	}
	args = append(args, extraArgs...)
	args = append(args, "-o", bin, ".")
	build := exec.CommandContext(t.Context(), "go", args...)
	out, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("go build %v failed: %v\n%s", args, err, out)
	}
	if withCover && (bytes.Contains(out, []byte("no packages being built depend on matches")) || bytes.Contains(out, []byte("matched no packages"))) {
		t.Fatalf("go build %v dropped coverage instrumentation:\n%s", args, out)
	}
	return bin
}

func cleanBinEnv(t *testing.T, extra ...string) []string {
	t.Helper()
	skip := map[string]bool{
		"NO_COLOR":       true,
		"FORCE_COLOR":    true,
		"CLICOLOR_FORCE": true,
		"CLICOLOR":       true,
	}
	env := make([]string, 0, len(os.Environ())+len(extra)+1)
	for _, entry := range os.Environ() {
		k, _, _ := strings.Cut(entry, "=")
		if !skip[k] {
			env = append(env, entry)
		}
	}
	if covDir := strings.TrimSpace(os.Getenv("FMIND_TEST_GOCOVERDIR")); covDir != "" {
		runDir, err := os.MkdirTemp(covDir, "main-*") //nolint:usetesting // must persist inside FMIND_TEST_GOCOVERDIR until internal/covcheck merges it
		if err != nil {
			t.Fatalf("create GOCOVERDIR subdir: %v", err)
		}
		env = append(env, "GOCOVERDIR="+runDir)
	}
	return append(env, extra...)
}

func TestCLIBinary(t *testing.T) {
	t.Parallel()

	mod := currentModulePath(t)
	bin := buildTestBinary(t, mod+"/cmd/fmind,"+mod+"/internal/...", "-buildvcs=false")

	for _, flag := range []string{"--version", "-V"} {
		verCmd := exec.CommandContext(t.Context(), bin, flag)
		verCmd.Env = cleanBinEnv(t)
		var verErr bytes.Buffer
		verCmd.Stderr = &verErr
		ver, err := verCmd.Output()
		if err != nil || verErr.Len() != 0 || strings.TrimSpace(string(ver)) != "fmind dev" {
			t.Fatalf("%s = (%q, %q, %v), want 'fmind dev'", flag, ver, verErr.String(), err)
		}
	}

	stampedBin := buildTestBinary(t, mod+"/cmd/fmind", "-ldflags", "-X main.version=v9.0.0")
	stampCmd := exec.CommandContext(t.Context(), stampedBin, "--version")
	stampCmd.Env = cleanBinEnv(t)
	stampOut, err := stampCmd.Output()
	if err != nil || strings.TrimSpace(string(stampOut)) != "fmind 9.0.0" {
		t.Fatalf("stamped --version = (%q, %v), want 'fmind 9.0.0'", stampOut, err)
	}

	helpCmd := exec.CommandContext(t.Context(), bin, "--help")
	helpCmd.Env = cleanBinEnv(t, "NO_COLOR=1", "COLUMNS=80")
	var helpErr bytes.Buffer
	helpCmd.Stderr = &helpErr
	helpOut, err := helpCmd.Output()
	if err != nil || helpErr.Len() != 0 || !strings.Contains(string(helpOut), "whoami") || !strings.Contains(string(helpOut), "mcp") {
		t.Fatalf("--help = (%q, %q, %v)", helpOut, helpErr.String(), err)
	}

	for _, shell := range []string{"bash", "zsh", "fish", "pwsh"} {
		compCmd := exec.CommandContext(t.Context(), bin, "completion", shell)
		compCmd.Env = cleanBinEnv(t)
		var compErr bytes.Buffer
		compCmd.Stderr = &compErr
		compOut, err := compCmd.Output()
		if err != nil || compErr.Len() != 0 || len(bytes.TrimSpace(compOut)) == 0 {
			t.Fatalf("completion %s = (%d bytes, stderr=%q, err=%v)", shell, len(compOut), compErr.String(), err)
		}
	}

	for _, tc := range [][]string{
		{"--unknown-flag"},
		{"unknown-subcommand"},
		{"articles", "--unknown-flag"},
		{"whoami", "unexpected-arg"},
		{"--version", "whoami"},
		{"--version", "--json"},
		{"-V", "--json"},
		{"--color=bogus", "whoami"},
		{"--timeout=0s", "whoami"},
		{"--json", "--json=false", "articles", "--limit", "0"},
		{"mcp", "--json"},
		{"--json", "mcp"},
		{"--json", "completion", "--unknown-flag"},
	} {
		bad := exec.CommandContext(t.Context(), bin, tc...)
		bad.Env = cleanBinEnv(t)
		var stdout, stderr bytes.Buffer
		bad.Stdout = &stdout
		bad.Stderr = &stderr
		err = bad.Run()
		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exitErr.ExitCode() != 2 || stdout.Len() != 0 || !strings.HasPrefix(stderr.String(), "fmind: ") {
			t.Fatalf("%v got (err=%v, stdout=%q, stderr=%q), want exit 2 with fmind: stderr", tc, err, stdout.String(), stderr.String())
		}
	}

	for _, tc := range [][]string{
		{"articles", "--json", "--limit", "0"},
		{"articles", "--limit", "201", "--json"},
		{"--json", "articles", "--unknown-flag"},
		{"articles", "--json", "--color=bogus"},
		{"articles", "--json", "--timeout=0s"},
	} {
		bad := exec.CommandContext(t.Context(), bin, tc...)
		bad.Env = cleanBinEnv(t)
		var stdout, stderr bytes.Buffer
		bad.Stdout = &stdout
		bad.Stderr = &stderr
		err = bad.Run()
		exitErr, ok := errors.AsType[*exec.ExitError](err)
		if !ok || exitErr.ExitCode() != 2 || stdout.Len() != 0 {
			t.Fatalf("%v got (err=%v, stdout=%q, stderr=%q), want exit 2", tc, err, stdout.String(), stderr.String())
		}
		var env struct {
			ErrorCode string `json:"error_code"`
			Message   string `json:"message"`
			Hint      string `json:"hint"`
		}
		if uerr := json.Unmarshal(stderr.Bytes(), &env); uerr != nil || env.ErrorCode != "usage_error" || env.Message == "" || env.Hint == "" {
			t.Fatalf("%v invalid JSON error envelope: %v %+v (%q)", tc, uerr, env, stderr.String())
		}
	}

	if runtime.GOOS != "windows" {
		// Broken stdout pipe (EPIPE) exits 0 without stderr noise.
		pipeCmd := exec.CommandContext(t.Context(), bin, "--help")
		pipeCmd.Env = cleanBinEnv(t)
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

		// SIGINT (130) and SIGTERM (143) terminate cleanly via signalContext().
		started := make(chan struct{}, 2)
		blockSrv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			started <- struct{}{}
			<-r.Context().Done()
		}))
		t.Cleanup(blockSrv.Close)

		for _, tc := range []struct {
			name string
			sig  syscall.Signal
			want int
		}{
			{"SIGINT", syscall.SIGINT, 130},
			{"SIGTERM", syscall.SIGTERM, 143},
		} {
			sigCmd := exec.CommandContext(t.Context(), bin, "whoami")
			sigCmd.Env = cleanBinEnv(t, "FMIND_PROFILE_URL="+blockSrv.URL+"/api/profile")
			if err := sigCmd.Start(); err != nil {
				t.Fatalf("%s start: %v", tc.name, err)
			}
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				_ = sigCmd.Process.Kill()
				t.Fatalf("%s server never received request", tc.name)
			}
			if err := sigCmd.Process.Signal(tc.sig); err != nil {
				_ = sigCmd.Process.Kill()
				t.Fatalf("%s signal: %v", tc.name, err)
			}
			waitErr := sigCmd.Wait()
			exitErr, ok := errors.AsType[*exec.ExitError](waitErr)
			if !ok || exitErr.ExitCode() != tc.want {
				t.Fatalf("%s exit = %v, want %d", tc.name, waitErr, tc.want)
			}
		}
	}
}
