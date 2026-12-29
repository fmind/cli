package render

import (
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/errs"
	"github.com/fmind/cli/v9/internal/textguard"
)

const (
	ansiReset     = "\x1b[0m"
	ansiBold      = "\x1b[1m"
	ansiDim       = "\x1b[2m"
	ansiItalic    = "\x1b[3m"
	ansiUnderline = "\x1b[4m"
	ansiStrike    = "\x1b[9m"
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
	// MaxBytes caps rendered output and AST scan bytes; <= 0 defaults to api.MaxBytes.
	MaxBytes int
}

func effectiveMaxBytes(limit int) int {
	if limit <= 0 {
		return api.MaxBytes
	}
	return limit
}

// IsTTY reports whether w is backed by an interactive terminal device.
func IsTTY(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}

// ResolveColor applies --color=auto|always|never, --no-color, NO_COLOR, FORCE_COLOR, CLICOLOR_FORCE,
// CLICOLOR=0, TERM=dumb, and TTY detection.
func ResolveColor(w io.Writer, colorMode string, noColor bool) bool {
	if noColor || colorMode == "never" {
		return false
	}
	if colorMode == "always" {
		return true
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if fc := os.Getenv("FORCE_COLOR"); fc != "" && fc != "0" {
		return true
	}
	if cf := os.Getenv("CLICOLOR_FORCE"); cf != "" && cf != "0" {
		return true
	}
	if os.Getenv("CLICOLOR") == "0" || os.Getenv("TERM") == "dumb" {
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
	underlined := ansiUnderline + rawURL + ansiReset
	if isSafeLinkURL(rawURL) {
		return "\x1b]8;;" + rawURL + "\x1b\\" + underlined + "\x1b]8;;\x1b\\"
	}
	return underlined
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
	stripped := rendered
	if strings.IndexByte(rendered, '\x1b') >= 0 {
		stripped = safeANSIRe.ReplaceAllString(rendered, "")
	}
	if textguard.HasControlChars(stripped) {
		return "", errs.Runtime("the website returned terminal control characters")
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
	if strings.IndexByte(s, '\x1b') < 0 {
		return utf8.RuneCountInString(s)
	}
	return utf8.RuneCountInString(safeANSIRe.ReplaceAllString(s, ""))
}

func updateSGR(active []string, word string) []string {
	if strings.IndexByte(word, '\x1b') < 0 {
		return active
	}
	for _, seq := range sgrSeqRe.FindAllString(word, -1) {
		if seq == ansiReset || seq == "\x1b[m" {
			active = nil
		} else if !slices.Contains(active, seq) {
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
	var active []string
	for para := range strings.SplitSeq(text, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		prefix := strings.Join(active, "")
		cur := prefix + words[0]
		curW := visibleWidth(words[0])
		active = updateSGR(active, words[0])
		for _, w := range words[1:] {
			ww := visibleWidth(w)
			if curW+1+ww > width {
				if len(active) > 0 {
					cur += ansiReset
				}
				lines = append(lines, cur)
				prefix = strings.Join(active, "")
				cur = prefix + w
				curW = ww
			} else {
				cur += " " + w
				curW += 1 + ww
			}
			active = updateSGR(active, w)
		}
		if len(active) > 0 {
			cur += ansiReset
		}
		lines = append(lines, cur)
	}
	return lines
}
