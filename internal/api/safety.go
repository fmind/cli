package api

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// DefaultProfileURL is the canonical live portfolio API endpoint.
	DefaultProfileURL = "https://www.fmind.dev/api/profile"
	// NewsPath is the live daily news endpoint path on the profile origin.
	NewsPath = "/api/news"
	// Timeout bounds every HTTP and MCP wall-clock exchange.
	Timeout = 15 * time.Second
	// MaxBytes caps response payload memory (8 MiB).
	MaxBytes = 8 * 1024 * 1024
	// MaxDepth bounds JSON nesting depth to prevent quadratic formatting blowups.
	MaxDepth = 32
	// MaxRedirects caps HTTP redirect hops.
	MaxRedirects = 3
)

// SlugPattern restricts article slugs to the URL-safe shape published by the site.
var SlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*\z`)

// Error reports a user-safe operational or validation error suitable for one-line stderr output.
type Error struct {
	Msg string
}

func (e *Error) Error() string {
	return e.Msg
}

// UserAgent returns the HTTP User-Agent header identifying this CLI version.
func UserAgent(version string) string {
	return fmt.Sprintf("fmind/%s (+https://github.com/fmind/cli)", version)
}

// IsControlRune reports whether r is a terminal control, C1, DEL, Unicode line/paragraph separator, or bidi spoof rune.
// Tabs and LF are allowed; bare CR is checked separately by HasControlChars.
func IsControlRune(r rune) bool {
	if r <= 0x08 || r == 0x0b || r == 0x0c || (r >= 0x0e && r <= 0x1f) {
		return true
	}
	if r >= 0x7f && r <= 0x9f {
		return true
	}
	return r == 0x061c || r == 0x200e || r == 0x200f || r == 0x2028 || r == 0x2029 || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069)
}

// HasControlChars reports whether s contains disallowed terminal control characters,
// bare carriage returns (CR not followed by LF), or Unicode bidirectional spoof characters.
func HasControlChars(s string) bool {
	for i := 0; i < len(s); {
		if s[i] == '\r' {
			if i+1 >= len(s) || s[i+1] != '\n' {
				return true
			}
			i += 2
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			i++
			continue
		}
		if IsControlRune(r) {
			return true
		}
		i += size
	}
	return false
}

// EscapeControlChars escapes control, C1, DEL, bidi, and bare CR characters for safe stderr display.
func EscapeControlChars(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		if s[i] == '\r' {
			if i+1 >= len(s) || s[i+1] != '\n' {
				b.WriteString(`\r`)
				i++
				continue
			}
			b.WriteString("\r\n")
			i += 2
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			fmt.Fprintf(&b, `\x%02x`, s[i])
			i++
			continue
		}
		if IsControlRune(r) {
			writeEscapedRune(&b, r)
			i += size
			continue
		}
		b.WriteString(s[i : i+size])
		i += size
	}
	return b.String()
}

// EscapeJSONControls escapes any literal C0, C1, DEL, or bidi control runes remaining in JSON text.
func EscapeJSONControls(raw []byte) []byte {
	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(raw); {
		if raw[i] == '\r' {
			if i+1 >= len(raw) || raw[i+1] != '\n' {
				b.WriteString(`\u000d`)
				i++
				continue
			}
			b.WriteString("\r\n")
			i += 2
			continue
		}
		r, size := utf8.DecodeRune(raw[i:])
		if IsControlRune(r) {
			fmt.Fprintf(&b, `\u%04x`, r)
			i += size
			continue
		}
		b.Write(raw[i : i+size])
		i += size
	}
	return []byte(b.String())
}

func writeEscapedRune(b *strings.Builder, r rune) {
	switch {
	case r <= 0xff:
		fmt.Fprintf(b, `\x%02x`, r)
	case r <= 0xffff:
		fmt.Fprintf(b, `\u%04x`, r)
	default:
		fmt.Fprintf(b, `\U%08x`, r)
	}
}

// ValidateHTTPURL validates that raw is an http(s) URL without credentials, whitespace, or controls.
func ValidateHTTPURL(raw string) (*url.URL, error) {
	invalid := &Error{Msg: "FMIND_PROFILE_URL must be a valid http(s) URL without credentials"}
	if raw == "" || HasControlChars(raw) {
		return nil, invalid
	}
	for _, r := range raw {
		if unicode.IsSpace(r) {
			return nil, invalid
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, invalid
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, invalid
	}
	if u.Hostname() == "" || u.User != nil {
		return nil, invalid
	}
	if port := u.Port(); port != "" {
		p, err := strconv.Atoi(port)
		if err != nil || p < 1 || p > 65535 {
			return nil, invalid
		}
	}
	return u, nil
}

// ProfileURL returns the configured profile endpoint read at call time.
func ProfileURL() string {
	if v, ok := os.LookupEnv("FMIND_PROFILE_URL"); ok {
		return v
	}
	return DefaultProfileURL
}

// OriginURL resolves path on the configured FMIND_PROFILE_URL origin.
func OriginURL(path string) (string, error) {
	u, err := ValidateHTTPURL(ProfileURL())
	if err != nil {
		return "", err
	}
	return (&url.URL{
		Scheme: u.Scheme,
		Host:   u.Host,
		Path:   path,
	}).String(), nil
}

// ArticleURL returns the Markdown source URL for a validated article slug.
func ArticleURL(slug string) (string, error) {
	if !SlugPattern.MatchString(slug) {
		return "", &Error{Msg: fmt.Sprintf("not an article slug: %q", slug)}
	}
	return OriginURL("/articles/" + slug + ".md")
}
