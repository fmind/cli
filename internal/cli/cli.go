// Package cli implements the urfave/cli/v3 command surface for fmind.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"syscall"

	"github.com/urfave/cli/v3"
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

func colorOverrideFrom(c *cli.Command) *bool {
	root := c.Root()
	if !root.IsSet("color") {
		return nil
	}
	v := root.Bool("color")
	return &v
}

func jsonEnabled(c *cli.Command) bool {
	return c.Bool("json")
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

// Run executes fmind with the supplied argv, streams, and version string,
// returning a POSIX exit code (0 ok, 1 error, 2 usage, 130 SIGINT, 143 SIGTERM).
func Run(ctx context.Context, args []string, stdout, stderr io.Writer, version string) int {
	var unknownCmd string
	env := &runEnv{stdout: stdout, stderr: stderr, version: version}

	root := newRootCommand(env, &unknownCmd)
	err := root.Run(ctx, args)
	if code, ok := signalExitCode(ctx); ok {
		return code
	}
	if errors.Is(err, errVersionPrinted) {
		return exitOK
	}
	if err == nil && unknownCmd != "" {
		err = cli.Exit(fmt.Errorf("unknown command: %s", unknownCmd), exitUsage)
	}
	if err == nil || errors.Is(err, syscall.EPIPE) {
		return exitOK
	}
	if exitErr, ok := errors.AsType[cli.ExitCoder](err); ok {
		code := exitErr.ExitCode()
		if err.Error() != "" {
			writeErr(stderr, err.Error())
		}
		return code
	}
	writeErr(stderr, err.Error())
	return exitFail
}
