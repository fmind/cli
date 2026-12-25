// Package cli implements the urfave/cli/v3 command surface for fmind.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/fmind/cli/v7/internal/api"
)

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2
	limitMin  = 1
	limitMax  = 200
)

var (
	// ErrSIGINT signals exit code 130 when interrupted by os.Interrupt.
	ErrSIGINT = errors.New("interrupted by SIGINT")
	// ErrSIGTERM signals exit code 143 when terminated by SIGTERM.
	ErrSIGTERM        = errors.New("terminated by SIGTERM")
	errVersionPrinted = errors.New("version printed")
)

type runEnv struct {
	stdout  io.Writer
	stderr  io.Writer
	version string
}

type runFlags struct {
	asJSON bool
}

func signalExitCode(ctx context.Context) (int, bool) {
	if ctx.Err() == nil {
		return 0, false
	}
	cause := context.Cause(ctx)
	if errors.Is(cause, ErrSIGTERM) {
		return 143, true
	}
	if errors.Is(cause, ErrSIGINT) {
		return 130, true
	}
	return 0, false
}

func effectiveColor(c *cli.Command) string {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet("color") {
			return cmd.String("color")
		}
	}
	return c.Root().String("color")
}

func effectiveBool(c *cli.Command, name string) bool {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet(name) {
			return cmd.Bool(name)
		}
	}
	return c.Root().Bool(name)
}

func effectiveDuration(c *cli.Command, name string) time.Duration {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet(name) {
			return cmd.Duration(name)
		}
	}
	return c.Root().Duration(name)
}

func validateColorMode(v string) error {
	switch v {
	case "", "auto", "always", "never":
		return nil
	default:
		return cli.Exit(fmt.Errorf("invalid --color value %q (expected auto, always, or never)", v), exitUsage)
	}
}

func validateTimeout(d time.Duration) error {
	if d <= 0 {
		return cli.Exit(errors.New("--timeout must be greater than 0"), exitUsage)
	}
	return nil
}

func validateLimit(limit int) error {
	if limit < limitMin || limit > limitMax {
		return cli.Exit(fmt.Errorf("--limit must be between %d and %d", limitMin, limitMax), exitUsage)
	}
	return nil
}

func rejectExtraArgs(c *cli.Command) error {
	if c.Args().Len() > 0 {
		return cli.Exit(fmt.Errorf("unexpected argument: %s", c.Args().First()), exitUsage)
	}
	return nil
}

func commandFlagSpecs(cmd *cli.Command) (valueFlags map[string]bool, hasJSON bool) {
	valueFlags = make(map[string]bool)
	for _, f := range cmd.Flags {
		takesVal := false
		if doc, ok := f.(cli.DocGenerationFlag); ok {
			takesVal = doc.TakesValue()
		}
		for _, n := range f.Names() {
			if n == "json" {
				hasJSON = true
			}
			if !takesVal {
				continue
			}
			if len(n) == 1 {
				valueFlags["-"+n] = true
			} else {
				valueFlags["-"+n] = true
				valueFlags["--"+n] = true
			}
		}
	}
	return valueFlags, hasJSON
}

func findSubcommand(cmd *cli.Command, name string) *cli.Command {
	for _, sub := range cmd.Commands {
		if sub.Name == name || slices.Contains(sub.Aliases, name) {
			return sub
		}
	}
	return nil
}

func parseBoolToken(v string) (val, ok bool) {
	switch strings.ToLower(v) {
	case "1", "true", "t":
		return true, true
	case "0", "false", "f":
		return false, true
	default:
		return false, false
	}
}

func trimFlagPrefix(a string) (string, bool) {
	if s, ok := strings.CutPrefix(a, "--"); ok && s != "" {
		return s, true
	}
	if s, ok := strings.CutPrefix(a, "-"); ok && s != "" {
		return s, true
	}
	return "", false
}

func applyPrescanFlag(body string, seenJSON *bool) {
	switch {
	case body == "json":
		*seenJSON = true
	case strings.HasPrefix(body, "json="):
		if b, ok := parseBoolToken(strings.TrimPrefix(body, "json=")); ok {
			*seenJSON = b
		}
	}
}

func isVersionEnabled(body string) bool {
	if body == "version" {
		return true
	}
	if val, ok := strings.CutPrefix(body, "version="); ok {
		b, valid := parseBoolToken(val)
		return valid && b
	}
	return false
}

func prescanFlags(root *cli.Command, args []string) runFlags {
	cur := root
	valueFlags, hasJSON := commandFlagSpecs(cur)
	seenJSON := false
	sawUnknownPositional := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if valueFlags[a] {
			i++
			continue
		}
		if body, isFlag := trimFlagPrefix(a); isFlag {
			if cur == root && isVersionEnabled(body) {
				return runFlags{asJSON: false}
			}
			applyPrescanFlag(body, &seenJSON)
			continue
		}
		if sawUnknownPositional {
			continue
		}
		if cur == root && (a == "completion" || a == "help") {
			return runFlags{asJSON: false}
		}
		if sub := findSubcommand(cur, a); sub != nil {
			cur = sub
			subVal, subJSON := commandFlagSpecs(cur)
			maps.Copy(valueFlags, subVal)
			hasJSON = hasJSON || subJSON
			continue
		}
		if cur == root {
			sawUnknownPositional = true
		}
	}
	return runFlags{
		asJSON: cur.Name != "mcp" && hasJSON && seenJSON,
	}
}

func attachFlagCapture(cmd *cli.Command, capture func(*cli.Command)) {
	prevBefore := cmd.Before
	cmd.Before = func(ctx context.Context, c *cli.Command) (context.Context, error) {
		capture(c)
		if prevBefore != nil {
			return prevBefore(ctx, c)
		}
		return ctx, nil
	}
	for _, sub := range cmd.Commands {
		attachFlagCapture(sub, capture)
	}
}

func errorCodeFor(err error, exitCode int) (code, hint string) {
	if exitCode == exitUsage {
		return "usage_error", "Run with --help for usage."
	}
	if apiErr, ok := errors.AsType[*api.Error](err); ok && apiErr.Code != "" {
		return apiErr.Code, apiErr.Hint
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timeout", ""
	}
	return "runtime_error", ""
}

// Run executes fmind with the supplied argv, streams, and version string,
// returning a POSIX exit code (0 ok, 1 error, 2 usage, 130 SIGINT, 143 SIGTERM).
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, version string) int {
	var flags runFlags
	env := &runEnv{stdout: stdout, stderr: stderr, version: version}

	root := newRootCommand(env, &flags)
	if len(args) > 1 {
		flags = prescanFlags(root, args[1:])
	}
	err := root.Run(ctx, args)
	if code, ok := signalExitCode(ctx); ok {
		return code
	}
	if errors.Is(err, errVersionPrinted) {
		return exitOK
	}
	if err == nil || errors.Is(err, syscall.EPIPE) {
		return exitOK
	}
	code := exitFail
	if exitErr, ok := errors.AsType[cli.ExitCoder](err); ok {
		code = exitErr.ExitCode()
	}
	if msg := err.Error(); msg != "" {
		if flags.asJSON {
			errCode, hint := errorCodeFor(err, code)
			_ = writeJSONError(stderr, errCode, msg, hint)
		} else {
			if apiErr, ok := errors.AsType[*api.Error](err); ok && apiErr.Hint != "" {
				msg += ". " + apiErr.Hint
			}
			writeErr(stderr, msg)
		}
	}
	return code
}
