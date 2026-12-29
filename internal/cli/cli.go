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

	"github.com/fmind/cli/v9/internal/errs"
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
	stdout             io.Writer
	stderr             io.Writer
	version            string
	explicitProfURLCmd *cli.Command
}

type runFlags struct {
	asJSON             bool
	explicitProfURLCmd *cli.Command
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

func effectiveString(c *cli.Command, name string) string {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet(name) {
			return cmd.String(name)
		}
	}
	return c.Root().String(name)
}

func effectiveColor(c *cli.Command) string {
	return effectiveString(c, "color")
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

func commandFlagSpecs(cmd *cli.Command) (persistent, local map[string]bool, hasJSON bool) {
	persistent = make(map[string]bool)
	local = make(map[string]bool)
	for _, f := range cmd.Flags {
		takesVal := false
		if doc, ok := f.(cli.DocGenerationFlag); ok {
			takesVal = doc.TakesValue()
		}
		isLocal := false
		if lf, ok := f.(cli.LocalFlag); ok {
			isLocal = lf.IsLocal()
		}
		dst := persistent
		if isLocal {
			dst = local
		}
		for _, n := range f.Names() {
			if n == "json" {
				hasJSON = true
			}
			if !takesVal {
				continue
			}
			if len(n) == 1 {
				dst["-"+n] = true
			} else {
				dst["-"+n] = true
				dst["--"+n] = true
			}
		}
	}
	return persistent, local, hasJSON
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
	if body == "version" || body == "V" {
		return true, true
	}
	if raw, hasEq := strings.CutPrefix(body, "version="); hasEq {
		return parseBoolToken(raw)
	}
	if raw, hasEq := strings.CutPrefix(body, "V="); hasEq {
		return parseBoolToken(raw)
	}
	return false, false
}

func isProfileURLFlag(body string) bool {
	return body == "profile-url" || strings.HasPrefix(body, "profile-url=")
}

func applyPrescanRootOrJSON(cur, root *cli.Command, body string, seenVersion, seenJSON *bool, explicitProfURLCmd **cli.Command) {
	if isProfileURLFlag(body) {
		*explicitProfURLCmd = cur
		return
	}
	if cur == root {
		if v, ok := parseVersionFlag(body); ok {
			*seenVersion = v
			return
		}
	}
	applyPrescanFlag(body, seenJSON)
}

func prescanFlags(root *cli.Command, args []string) runFlags {
	cur := root
	persistentFlags, localFlags, hasJSON := commandFlagSpecs(cur)
	seenJSON := false
	seenVersion := false
	var explicitProfURLCmd *cli.Command
	sawUnknownPositional := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			break
		}
		if persistentFlags[a] || localFlags[a] {
			if body, ok := trimFlagPrefix(a); ok && isProfileURLFlag(body) {
				explicitProfURLCmd = cur
			}
			i++
			continue
		}
		if body, isFlag := trimFlagPrefix(a); isFlag {
			applyPrescanRootOrJSON(cur, root, body, &seenVersion, &seenJSON, &explicitProfURLCmd)
			continue
		}
		if sawUnknownPositional {
			continue
		}
		if cur == root && a == "completion" {
			return runFlags{asJSON: false, explicitProfURLCmd: explicitProfURLCmd}
		}
		if sub := findSubcommand(cur, a); sub != nil {
			cur = sub
			subPersistent, subLocal, subJSON := commandFlagSpecs(cur)
			maps.Copy(persistentFlags, subPersistent)
			localFlags = subLocal
			hasJSON = subJSON
			continue
		}
		sawUnknownPositional = true
	}
	return runFlags{
		asJSON:             !seenVersion && hasJSON && seenJSON,
		explicitProfURLCmd: explicitProfURLCmd,
	}
}

func errorCodeFor(err error, exitCode int) (code, hint string) {
	if exitCode == exitUsage {
		return errs.CodeUsage, "Run with --help for usage."
	}
	if appErr, ok := errors.AsType[*errs.Error](err); ok && appErr.Code != "" {
		return appErr.Code, appErr.Hint
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errs.CodeTimeout, ""
	}
	return errs.CodeRuntime, ""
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
	env.explicitProfURLCmd = flags.explicitProfURLCmd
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
			if appErr, ok := errors.AsType[*errs.Error](err); ok && appErr.Hint != "" && code != exitUsage {
				msg += ". " + appErr.Hint
			}
			writeErr(stderr, msg)
		}
	}
	return code
}
