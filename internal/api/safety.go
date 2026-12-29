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

	"github.com/fmind/cli/v9/internal/errs"
	"github.com/fmind/cli/v9/internal/textguard"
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

// ValidateHTTPURL validates that raw is an http(s) URL without credentials, whitespace, or controls.
// Syntactically invalid URLs fail with errs.CodeUsage (exit code 2); non-public IP literals fail with errs.CodeRuntime (exit code 1).
func ValidateHTTPURL(raw string) (*url.URL, error) {
	invalid := errs.Usage("--profile-url / FMIND_PROFILE_URL must be a valid http(s) URL without credentials")
	if raw == "" || !utf8.ValidString(raw) || textguard.HasControlChars(raw) {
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
	if strings.Contains(u.Host, "%") {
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
			return nil, errs.Runtime("refusing connection to a non-public IP address")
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
		return "", errs.Runtime(fmt.Sprintf("not an article slug: %q", slug))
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
			return "", errs.Runtime("the news edition markdown_url points to an unsafe origin")
		}
		return target.String(), nil
	}
	if !SlugPattern.MatchString(edition.Slug) {
		return "", errs.Runtime(fmt.Sprintf("not a news edition slug: %q", edition.Slug))
	}
	return OriginURL(profileURL, "/news/"+edition.Slug+".md")
}
