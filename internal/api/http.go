package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

var (
	sensitiveRedirectHeaders = []string{"Authorization", "Proxy-Authorization", "Cookie"}
	sharedClient             = NewHTTPClient(Timeout)
)

func isValidProxyScheme(s string) bool {
	return s == "http" || s == "https" || s == "socks5" || s == "socks5h"
}

// ProxyFromEnv resolves HTTP(S)_PROXY/ALL_PROXY/NO_PROXY on every call instead of
// caching via sync.Once like http.ProxyFromEnvironment.
func ProxyFromEnv(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	if !useProxy(req.URL) {
		return nil, nil
	}
	var proxy string
	switch strings.ToLower(req.URL.Scheme) {
	case "http":
		if os.Getenv("REQUEST_METHOD") == "" {
			proxy = firstEnv("HTTP_PROXY", "http_proxy")
		}
	case "https":
		proxy = firstEnv("HTTPS_PROXY", "https_proxy")
	}
	if proxy == "" {
		proxy = firstEnv("ALL_PROXY", "all_proxy")
	}
	if proxy == "" {
		return nil, nil
	}
	proxyURL, err := url.Parse(proxy)
	if err != nil || !isValidProxyScheme(proxyURL.Scheme) || proxyURL.Host == "" {
		if !strings.Contains(proxy, "://") {
			if u2, err2 := url.Parse("http://" + proxy); err2 == nil && u2.Host != "" {
				return u2, nil
			}
		}
		return nil, fmt.Errorf("invalid proxy URL %q", proxy)
	}
	return proxyURL, nil
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

func useProxy(u *url.URL) bool {
	if u.Host == "" {
		return true
	}
	noProxy := firstEnv("NO_PROXY", "no_proxy")
	if noProxy == "" {
		return true
	}
	if strings.TrimSpace(noProxy) == "*" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	hostAddr, addrErr := netip.ParseAddr(host)
	for entry := range strings.SplitSeq(noProxy, ",") {
		p := strings.ToLower(strings.TrimSpace(entry))
		if p == "" {
			continue
		}
		if p == "*" {
			return false
		}
		if prefix, err := netip.ParsePrefix(p); err == nil && addrErr == nil && prefix.Contains(hostAddr) {
			return false
		}
		pHost, pPort := splitHostPortOpt(p)
		if pPort != "" && pPort != port {
			continue
		}
		if pHost == host {
			return false
		}
		trimmed := strings.TrimPrefix(pHost, ".")
		if trimmed != "" && (host == trimmed || strings.HasSuffix(host, "."+trimmed)) {
			return false
		}
	}
	return true
}

func splitHostPortOpt(s string) (host, port string) {
	if h, p, err := net.SplitHostPort(s); err == nil {
		return h, p
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		return s[1 : len(s)-1], ""
	}
	return s, ""
}

// NewTransport returns a hardened HTTP transport with explicit timeouts and call-time proxy resolution.
func NewTransport(timeout time.Duration) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
	}
	return &http.Transport{
		Proxy:                 ProxyFromEnv,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
	}
}

// CheckRedirect enforces MaxRedirects, safe schemes, no credentials, no HTTPS downgrades, and header stripping.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > MaxRedirects {
		return http.ErrUseLastResponse
	}
	if req.Response != nil {
		if loc := req.Response.Header.Get("Location"); loc != "" && HasControlChars(loc) {
			return &Error{Msg: "the website redirected to an unsafe URL"}
		}
	}
	source := via[len(via)-1].URL
	target, err := ValidateHTTPURL(req.URL.String())
	if err != nil {
		return &Error{Msg: "the website redirected to an unsafe URL"}
	}
	if source.Scheme == "https" && target.Scheme != "https" {
		return &Error{Msg: "the website redirected from HTTPS to plain HTTP"}
	}
	for _, h := range sensitiveRedirectHeaders {
		req.Header.Del(h)
	}
	return nil
}

// NewHTTPClient returns a cookie-free HTTP client enforcing bounds, timeouts, and safe redirects.
func NewHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Transport:     NewTransport(timeout),
		Timeout:       timeout,
		CheckRedirect: CheckRedirect,
	}
}

// Download fetches targetURL within Timeout and MaxBytes, never exposing raw URLs or credentials in errors.
func Download(ctx context.Context, targetURL, accept, version string) ([]byte, error) {
	if _, err := ValidateHTTPURL(targetURL); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, &Error{Msg: "FMIND_PROFILE_URL must be a valid http(s) URL without credentials"}
	}
	req.Header.Set("User-Agent", UserAgent(version))
	req.Header.Set("Accept", accept)
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := sharedClient.Do(req)
	if err != nil {
		if apiErr, ok := errors.AsType[*Error](err); ok {
			return nil, apiErr
		}
		if IsTimeout(ctx, err) {
			return nil, &Error{Msg: "the website request timed out; check your connection and FMIND_PROFILE_URL"}
		}
		return nil, &Error{Msg: "could not read the website; check your connection and FMIND_PROFILE_URL"}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &Error{Msg: fmt.Sprintf("the website returned HTTP %d", resp.StatusCode)}
	}
	if resp.ContentLength > MaxBytes {
		return nil, &Error{Msg: fmt.Sprintf("the website returned more than %d bytes", MaxBytes)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		if IsTimeout(ctx, err) {
			return nil, &Error{Msg: "the website request timed out; check your connection and FMIND_PROFILE_URL"}
		}
		return nil, &Error{Msg: "could not read the website; check your connection and FMIND_PROFILE_URL"}
	}
	if len(data) > MaxBytes {
		return nil, &Error{Msg: fmt.Sprintf("the website returned more than %d bytes", MaxBytes)}
	}
	if resp.ContentLength >= 0 && int64(len(data)) != resp.ContentLength {
		return nil, &Error{Msg: "could not read the website; check your connection and FMIND_PROFILE_URL"}
	}
	return data, nil
}

// IsTimeout reports whether ctx expired or err represents a timeout error.
func IsTimeout(ctx context.Context, err error) bool {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	netErr, ok := errors.AsType[net.Error](err)
	return ok && netErr.Timeout()
}
