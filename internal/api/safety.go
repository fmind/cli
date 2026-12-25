package api

import (
	"fmt"
	"net/netip"
	"net/url"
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

var nonGlobalPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("255.255.255.255/32"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("::ffff:0:0:0/96"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("5f00::/16"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("fd00:ec2::254/128"),
	netip.MustParsePrefix("fec0::/10"),
}

// Error reports a user-safe operational or validation error suitable for stderr or JSON error envelopes.
type Error struct {
	Code string
	Msg  string
	Hint string
	Err  error
}

func (e *Error) Error() string {
	return e.Msg
}

func (e *Error) Unwrap() error {
	return e.Err
}

// IsLoopbackHost reports whether host is localhost or a loopback IP literal.
func IsLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.Unmap().IsLoopback()
}

// IsBlockedIP reports whether addr falls in any non-global, private, loopback, link-local,
// metadata, NAT64, multicast, or unspecified IP range (RFC 6890).
func IsBlockedIP(addr netip.Addr) bool {
	if addr.Zone() != "" {
		return true
	}
	a := addr.Unmap()
	if !a.IsValid() || !a.IsGlobalUnicast() {
		return true
	}
	if a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() || a.IsMulticast() || a.IsUnspecified() || a.IsInterfaceLocalMulticast() {
		return true
	}
	for _, p := range nonGlobalPrefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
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
		b := s[i]
		if (b >= 0x20 && b <= 0x7e) || b == '\t' || b == '\n' {
			i++
			continue
		}
		if b == '\r' {
			if i+1 >= len(s) || s[i+1] != '\n' {
				return true
			}
			i += 2
			continue
		}
		if b < 0x80 {
			return true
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
	if strings.Contains(u.Host, "%") || strings.Contains(u.Hostname(), "%") {
		return nil, invalid
	}
	if port := u.Port(); port != "" {
		p, err := strconv.Atoi(port)
		if err != nil || p < 1 || p > 65535 {
			return nil, invalid
		}
	}
	if addr, err := netip.ParseAddr(u.Hostname()); err == nil {
		if !IsLoopbackHost(u.Hostname()) && IsBlockedIP(addr) {
			return nil, &Error{Code: "runtime_error", Msg: "refusing connection to a non-public IP address"}
		}
	}
	return u, nil
}

// OriginURL resolves path on the validated profileURL origin.
func OriginURL(profileURL, path string) (string, error) {
	u, err := ValidateHTTPURL(profileURL)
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
func ArticleURL(profileURL, slug string) (string, error) {
	if !SlugPattern.MatchString(slug) {
		return "", &Error{Msg: fmt.Sprintf("not an article slug: %q", slug)}
	}
	return OriginURL(profileURL, "/articles/"+slug+".md")
}

// NewsMarkdownURL returns a validated same-origin Markdown URL for a news edition.
func NewsMarkdownURL(profileURL string, edition NewsEdition) (string, error) {
	base, err := ValidateHTTPURL(profileURL)
	if err != nil {
		return "", err
	}
	if edition.MarkdownURL != "" {
		target, err := ValidateHTTPURL(edition.MarkdownURL)
		if err != nil || !sameAllowedOrigin(base, target) {
			return "", &Error{Code: "runtime_error", Msg: "the news edition markdown_url points to an unsafe origin"}
		}
		return target.String(), nil
	}
	if !SlugPattern.MatchString(edition.Slug) {
		return "", &Error{Msg: fmt.Sprintf("not a news edition slug: %q", edition.Slug)}
	}
	return OriginURL(profileURL, "/news/"+edition.Slug+".md")
}
