package render

import (
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/fmind/cli/v5/internal/api"
)

const (
	ansiReset     = "\x1b[0m"
	ansiBold      = "\x1b[1m"
	ansiDim       = "\x1b[2m"
	ansiUnderline = "\x1b[4m"
	ansiBlue      = "\x1b[34m"
	ansiAccent    = "\x1b[1;34m"
)

var (
	shellSafeRe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+\z`)
	safeANSIRe  = regexp.MustCompile(`\x1b\[[0-9;]*m|\x1b\]8;;(?:https://|http://|mailto:)[\x21-\x7e]*\x1b\\|\x1b\]8;;\x1b\\`)
	sgrSeqRe    = regexp.MustCompile(`\x1b\[[0-9;]*m`)
)

// Options controls terminal rendering behavior.
type Options struct {
	Color bool
	Width int
}

// IsTTY reports whether w is backed by a character device terminal.
func IsTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// ResolveColor applies explicit --color/--no-color override, NO_COLOR, FORCE_COLOR, TERM=dumb, and TTY detection.
func ResolveColor(w io.Writer, override *bool) bool {
	if override != nil {
		return *override
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if fc := os.Getenv("FORCE_COLOR"); fc != "" && fc != "0" {
		return true
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	return IsTTY(w)
}

// TerminalWidth returns COLUMNS when valid, else the terminal width, else 80.
func TerminalWidth(w io.Writer) int {
	if cols := os.Getenv("COLUMNS"); cols != "" {
		if n, err := strconv.Atoi(cols); err == nil && n > 0 {
			return n
		}
	}
	if f, ok := w.(*os.File); ok && IsTTY(w) {
		if width, _, err := term.GetSize(int(f.Fd())); err == nil && width > 0 {
			return width
		}
	}
	return 80
}

func styled(text, code string, colored bool) string {
	if !colored || text == "" {
		return text
	}
	return code + text + ansiReset
}

func bold(text string, colored bool) string   { return styled(text, ansiBold, colored) }
func accent(text string, colored bool) string { return styled(text, ansiAccent, colored) }

// Dim wraps text in dim SGR when colored is true.
func Dim(text string, colored bool) string { return styled(text, ansiDim, colored) }

// Link renders a published URL on one logical line with OSC 8 only for safe printable ASCII URLs.
func Link(rawURL string, colored bool) string {
	if !colored {
		return rawURL
	}
	if isSafeLinkURL(rawURL) {
		return "\x1b]8;;" + rawURL + "\x1b\\" + ansiUnderline + rawURL + ansiReset + "\x1b]8;;\x1b\\"
	}
	return ansiUnderline + rawURL + ansiReset
}

func isSafeLinkURL(rawURL string) bool {
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") && !strings.HasPrefix(rawURL, "mailto:") {
		return false
	}
	for i := range len(rawURL) {
		b := rawURL[i]
		if b < 0x21 || b > 0x7e {
			return false
		}
	}
	return true
}

// ShellArg quotes an untrusted value for copy-pasteable POSIX shell hints.
func ShellArg(value string, positional bool) string {
	quoted := shellQuote(value)
	if positional && strings.HasPrefix(value, "-") {
		return "-- " + quoted
	}
	return quoted
}

func shellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if shellSafeRe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// Finalize trims trailing line whitespace and fails closed if non-ANSI output holds terminal controls.
func Finalize(rendered string) (string, error) {
	stripped := safeANSIRe.ReplaceAllString(rendered, "")
	if api.HasControlChars(stripped) {
		return "", &api.Error{Msg: "the website returned terminal control characters"}
	}
	lines := strings.Split(rendered, "\n")
	for i, line := range lines {
		lines[i] = rstripSpaces(line)
	}
	return strings.Join(lines, "\n"), nil
}

func rstripSpaces(line string) string {
	return strings.TrimRight(line, " \t")
}

func visibleWidth(s string) int {
	return utf8.RuneCountInString(safeANSIRe.ReplaceAllString(s, ""))
}

func updateSGR(active []string, word string) []string {
	for _, seq := range sgrSeqRe.FindAllString(word, -1) {
		if seq == ansiReset {
			active = nil
		} else {
			active = append(active, seq)
		}
	}
	return active
}

func wrapText(text string, width int) []string {
	if width <= 0 {
		width = 80
	}
	var lines []string
	for para := range strings.SplitSeq(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		cur := words[0]
		curW := visibleWidth(cur)
		active := updateSGR(nil, cur)
		for _, w := range words[1:] {
			ww := visibleWidth(w)
			if curW+1+ww > width {
				if len(active) > 0 {
					cur += ansiReset
				}
				lines = append(lines, cur)
				prefix := strings.Join(active, "")
				cur = prefix + w
				curW = ww
			} else {
				cur += " " + w
				curW += 1 + ww
			}
			active = updateSGR(active, w)
		}
		lines = append(lines, cur)
	}
	return lines
}
