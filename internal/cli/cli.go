// Package cli implements the urfave/cli/v3 command surface for fmind.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	stdout         io.Writer
	stderr         io.Writer
	version        string
	asJSON         bool
	profileFromEnv map[*cli.Command]bool
}

func (e *runEnv) trackJSON(c *cli.Command) {
	if c == nil || c.Name == "mcp" || c.Name == "completion" || c.Root().Bool("version") {
		e.asJSON = false
		return
	}
	if c == c.Root() {
		first := c.Args().First()
		if first == "mcp" || first == "completion" {
			e.asJSON = false
			return
		}
	}
	e.asJSON = effectiveBool(c, "json")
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

func effectiveFlag[T any](c *cli.Command, name string, get func(*cli.Command, string) T) T {
	for _, cmd := range c.Lineage() {
		if cmd.IsSet(name) {
			return get(cmd, name)
		}
	}
	return get(c.Root(), name)
}

func effectiveString(c *cli.Command, name string) string {
	return effectiveFlag(c, name, (*cli.Command).String)
}

func effectiveColor(c *cli.Command) string {
	return effectiveString(c, "color")
}

func effectiveBool(c *cli.Command, name string) bool {
	return effectiveFlag(c, name, (*cli.Command).Bool)
}

func effectiveDuration(c *cli.Command, name string) time.Duration {
	return effectiveFlag(c, name, (*cli.Command).Duration)
}

func validateColorMode(v string) error {
	switch v {
	case "", "auto", "always", "never":
		return nil
	default:
		return errs.Usage(fmt.Sprintf("invalid --color value %q (expected auto, always, or never)", v))
	}
}

func validateTimeout(d time.Duration) error {
	if d <= 0 {
		return errs.Usage("--timeout must be greater than 0")
	}
	return nil
}

func validateLimit(limit int) error {
	if limit < limitMin || limit > limitMax {
		return errs.Usage(fmt.Sprintf("--limit must be between %d and %d", limitMin, limitMax))
	}
	return nil
}

func rejectExtraArgs(c *cli.Command) error {
	if c.Args().Len() > 0 {
		return errs.Usage("unexpected argument: " + c.Args().First())
	}
	return nil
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
	env := &runEnv{
		stdout:         stdout,
		stderr:         stderr,
		version:        version,
		profileFromEnv: make(map[*cli.Command]bool),
	}

	root := newRootCommand(env)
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
		if env.asJSON {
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
