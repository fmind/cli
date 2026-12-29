// Package errs defines typed user-safe CLI errors with stable snake_case codes, hints, and exit codes.
package errs

const (
	// CodeUsage identifies invalid CLI flags, arguments, or origin URL syntax (exit code 2).
	CodeUsage = "usage_error"
	// CodeNotFound identifies a missing tag, category, medium, or slug.
	CodeNotFound = "not_found"
	// CodeConflict identifies an ambiguous slug matching multiple entries.
	CodeConflict = "conflict"
	// CodeTimeout identifies an exceeded request or bridge deadline.
	CodeTimeout = "timeout"
	// CodeRuntime identifies an operational, network, or remote validation failure.
	CodeRuntime = "runtime_error"
)

// Error reports a user-safe operational, validation, or usage error for stderr or JSON envelopes.
type Error struct {
	Code string
	Msg  string
	Hint string
	Exit int
	Err  error
}

// Runtime constructs a runtime_error (exit code 1).
func Runtime(msg string) *Error {
	return &Error{Code: CodeRuntime, Msg: msg, Exit: 1}
}

// Usage constructs a usage_error (exit code 2).
func Usage(msg string) *Error {
	return &Error{Code: CodeUsage, Msg: msg, Hint: "Run with --help for usage.", Exit: 2}
}

// NotFound constructs a not_found error (exit code 1) with an optional recovery hint.
func NotFound(msg, hint string) *Error {
	return &Error{Code: CodeNotFound, Msg: msg, Hint: hint, Exit: 1}
}

// Conflict constructs a conflict error (exit code 1).
func Conflict(msg string) *Error {
	return &Error{Code: CodeConflict, Msg: msg, Exit: 1}
}

// Timeout constructs a timeout error (exit code 1) wrapping cause.
func Timeout(msg string, cause error) *Error {
	return &Error{Code: CodeTimeout, Msg: msg, Exit: 1, Err: cause}
}

// Error returns the user-safe error message.
func (e *Error) Error() string {
	return e.Msg
}

// Unwrap returns the underlying sentinel or wrapped error, if any.
func (e *Error) Unwrap() error {
	return e.Err
}

// ExitCode returns the POSIX exit code for this error (defaulting to 1).
func (e *Error) ExitCode() int {
	if e.Exit != 0 {
		return e.Exit
	}
	if e.Code == CodeUsage {
		return 2
	}
	return 1
}
