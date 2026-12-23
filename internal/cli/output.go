package cli

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"
	"syscall"

	"github.com/fmind/cli/v5/internal/api"
	"github.com/fmind/cli/v5/internal/render"
)

func formatError(msg string) string {
	escaped := api.EscapeControlChars(msg)
	collapsed := strings.Join(strings.Fields(escaped), " ")
	return "fmind: " + collapsed
}

func writeErr(w io.Writer, msg string) {
	_, _ = io.WriteString(w, formatError(msg)+"\n")
}

func writeOut(w io.Writer, s string) error {
	_, err := io.WriteString(w, s)
	if errors.Is(err, syscall.EPIPE) {
		return nil
	}
	return err
}

func emitJSON(w io.Writer, payload any) error {
	var (
		raw []byte
		err error
	)
	if render.IsTTY(w) {
		raw, err = json.Marshal(payload, jsontext.WithIndent("  "), jsontext.EscapeForHTML(false))
	} else {
		raw, err = json.Marshal(payload, jsontext.EscapeForHTML(false))
	}
	if err != nil {
		return err
	}
	safe := api.EscapeJSONControls(raw)
	if _, err := w.Write(safe); err != nil {
		if errors.Is(err, syscall.EPIPE) {
			return nil
		}
		return err
	}
	return writeOut(w, "\n")
}

func emit(stdout io.Writer, asJSON bool, colorOverride *bool, bodyFn func(render.Options) (string, error), payload any) error {
	if asJSON {
		return emitJSON(stdout, payload)
	}
	opts := render.Options{
		Color: render.ResolveColor(stdout, colorOverride),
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
