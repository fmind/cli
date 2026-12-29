package errs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/fmind/cli/v9/internal/errs"
)

func TestErrorConstructorsAndExitCodes(t *testing.T) {
	t.Parallel()

	rt := errs.Runtime("boom")
	if rt.Code != errs.CodeRuntime || rt.Error() != "boom" || rt.ExitCode() != 1 || rt.Unwrap() != nil {
		t.Fatalf("Runtime = %+v", rt)
	}

	usage := errs.Usage("bad flag")
	if usage.Code != errs.CodeUsage || usage.Error() != "bad flag" || usage.Hint == "" || usage.ExitCode() != 2 {
		t.Fatalf("Usage = %+v", usage)
	}

	nf := errs.NotFound("missing item", "try list")
	if nf.Code != errs.CodeNotFound || nf.Hint != "try list" || nf.ExitCode() != 1 {
		t.Fatalf("NotFound = %+v", nf)
	}

	cf := errs.Conflict("ambiguous")
	if cf.Code != errs.CodeConflict || cf.ExitCode() != 1 {
		t.Fatalf("Conflict = %+v", cf)
	}

	to := errs.Timeout("timed out", context.DeadlineExceeded)
	if to.Code != errs.CodeTimeout || to.ExitCode() != 1 || !errors.Is(to, context.DeadlineExceeded) {
		t.Fatalf("Timeout = %+v", to)
	}

	implicitUsage := &errs.Error{Code: errs.CodeUsage, Msg: "invalid"}
	if implicitUsage.ExitCode() != 2 {
		t.Fatalf("implicit usage exit = %d, want 2", implicitUsage.ExitCode())
	}
	implicitRuntime := &errs.Error{Msg: "plain"}
	if implicitRuntime.ExitCode() != 1 {
		t.Fatalf("implicit runtime exit = %d, want 1", implicitRuntime.ExitCode())
	}
}
