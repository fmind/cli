package cli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"strings"
	"syscall"

	"github.com/fmind/cli/v9/internal/render"
	"github.com/fmind/cli/v9/internal/textguard"
)

type errorEnvelope struct {
	ErrorCode string `json:"error_code"`
	Message   string `json:"message"`
	Hint      string `json:"hint,omitempty"`
}

func sanitizeOneLine(msg string) string {
	escaped := textguard.EscapeControlChars(msg)
	return strings.Join(strings.Fields(escaped), " ")
}

func formatError(msg string) string {
	return "fmind: " + sanitizeOneLine(msg)
}

func writeErr(w io.Writer, msg string) {
	_, _ = io.WriteString(w, formatError(msg)+"\n")
}

func writeJSONError(w io.Writer, code, message, hint string) error {
	env := errorEnvelope{
		ErrorCode: code,
		Message:   sanitizeOneLine(message),
		Hint:      sanitizeOneLine(hint),
	}
	return writeJSON(w, env, false)
}

func writeOut(w io.Writer, s string) error {
	_, err := io.WriteString(w, s)
	if errors.Is(err, syscall.EPIPE) {
		return nil
	}
	return err
}

func isInteractiveTTY(w io.Writer) bool {
	return render.IsTTY(w) && os.Getenv("TERM") != "dumb"
}

func emitJSON(w io.Writer, payload any) error {
	return writeJSON(w, payload, isInteractiveTTY(w))
}

func writeJSON(w io.Writer, payload any, pretty bool) error {
	var (
		raw []byte
		err error
	)
	if pretty {
		raw, err = json.Marshal(payload, json.Deterministic(true), jsontext.ReorderRawObjects(true), jsontext.WithIndent("  "))
	} else {
		raw, err = json.Marshal(payload, json.Deterministic(true), jsontext.ReorderRawObjects(true))
	}
	if err != nil {
		return err
	}
	safe := textguard.EscapeJSONControls(raw)
	if _, err := w.Write(safe); err != nil {
		if errors.Is(err, syscall.EPIPE) {
			return nil
		}
		return err
	}
	return writeOut(w, "\n")
}

func emit(stdout io.Writer, asJSON bool, colorMode string, noColor bool, bodyFn func(render.Options) (string, error), payload any) error {
	if asJSON {
		return emitJSON(stdout, payload)
	}
	opts := render.Options{
		Color: render.ResolveColor(stdout, colorMode, noColor),
		Width: render.TerminalWidth(stdout),
	}
	rendered, err := bodyFn(opts)
	if err != nil {
		return err
	}
	final, err := render.Finalize(rendered)
	if err != nil {
		return err
	}
	return writeOut(stdout, final+"\n")
}
