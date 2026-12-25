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

	"github.com/fmind/cli/v8/internal/api"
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
	ErrSIGTERM = errors.New("terminated by SIGTERM")
)

type runEnv struct {
	stdout  io.Writer
	stderr  io.Writer
	version string
}

type runFlags struct {
	asJSON       bool
	newsDashDash bool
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

func parseVersionFlag(body string) (val, ok bool) {
	if body == "version" {
		return true, true
	}
	if raw, hasEq := strings.CutPrefix(body, "version="); hasEq {
		return parseBoolToken(raw)
	}
	return false, false
}

func isRootNonJSONArg(cur, root *cli.Command, arg string) bool {
	return cur == root && (arg == "completion" || arg == "help" || arg == "h")
}

func applyPrescanRootOrJSON(atRoot bool, body string, seenVersion, seenJSON *bool) {
	if atRoot {
		if v, ok := parseVersionFlag(body); ok {
			*seenVersion = v
			return
		}
	}
	applyPrescanFlag(body, seenJSON)
}

func prescanFlags(root *cli.Command, args []string) runFlags {
	cur := root
	valueFlags, hasJSON := commandFlagSpecs(cur)
	seenJSON := false
	seenVersion := false
	sawUnknownPositional := false
	newsDashDash := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			newsDashDash = cur.Name == "news" && !sawUnknownPositional
			break
		}
		if valueFlags[a] {
			i++
			continue
		}
		if body, isFlag := trimFlagPrefix(a); isFlag {
			applyPrescanRootOrJSON(cur == root, body, &seenVersion, &seenJSON)
			continue
		}
		if sawUnknownPositional {
			continue
		}
		if isRootNonJSONArg(cur, root, a) {
			return runFlags{asJSON: false}
		}
		if sub := findSubcommand(cur, a); sub != nil {
			cur = sub
			subVal, subJSON := commandFlagSpecs(cur)
			maps.Copy(valueFlags, subVal)
			hasJSON = subJSON
			continue
		}
		sawUnknownPositional = true
	}
	return runFlags{
		asJSON:       !seenVersion && hasJSON && seenJSON,
		newsDashDash: newsDashDash,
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

	root := newRootCommand(env)
	if len(args) > 1 {
		flags = prescanFlags(root, args[1:])
	}
	if flags.newsDashDash {
		if newsCmd := findSubcommand(root, "news"); newsCmd != nil {
			newsCmd.Commands = nil
		}
	}
	err := root.Run(ctx, args)
	if code, ok := signalExitCode(ctx); ok {
		return code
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
