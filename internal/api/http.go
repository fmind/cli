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
	"sync"
	"syscall"
	"time"
)

type (
	proxyAddrKey struct{}
	proxyURLKey  struct{}
)

var sensitiveRedirectHeaders = []string{"Authorization", "Proxy-Authorization", "Cookie"}

// Client fetches bounded, validated documents from the live origin using a per-run timeout.
type Client struct {
	profileURL string
	timeout    time.Duration
	version    string
	mu         sync.Mutex
	trPublic   *Transport
	trLoopback *Transport
}

// NewClient returns a stateless HTTP API client bound to profileURL, timeout, and CLI version.
func NewClient(profileURL string, timeout time.Duration, version string) *Client {
	if timeout <= 0 {
		timeout = Timeout
	}
	return &Client{profileURL: profileURL, timeout: timeout, version: version}
}

// Close releases idle connections held by the client's HTTP transports.
func (c *Client) Close() {
	c.mu.Lock()
	pub, loop := c.trPublic, c.trLoopback
	c.mu.Unlock()
	if pub != nil {
		pub.CloseIdleConnections()
	}
	if loop != nil {
		loop.CloseIdleConnections()
	}
}

// Transport wraps http.Transport with per-request proxy resolution and connect-time IP pinning.
type Transport struct {
	tr *http.Transport
}

// NewTransport returns a hardened HTTP transport with explicit timeouts, call-time proxy resolution,
// and connect-time IP pinning.
func NewTransport(timeout time.Duration, allowLoopback bool) *Transport {
	return &Transport{
		tr: &http.Transport{
			Proxy: func(req *http.Request) (*url.URL, error) {
				if u, ok := req.Context().Value(proxyURLKey{}).(*url.URL); ok {
					return u, nil
				}
				return nil, nil
			},
			DialContext:           pinnedDialContext(timeout, allowLoopback),
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          10,
			IdleConnTimeout:       30 * time.Second,
			TLSHandshakeTimeout:   timeout,
			ResponseHeaderTimeout: timeout,
			ExpectContinueTimeout: time.Second,
		},
	}
}

// RoundTrip resolves the request proxy once and binds it to the request context for IP pinning.
func (t *Transport) RoundTrip(req *http.Request) (*http.Response, error) {
	proxyURL, err := ProxyFromEnv(req)
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, err
	}
	ctx := context.WithValue(req.Context(), proxyURLKey{}, proxyURL)
	ctx = context.WithValue(ctx, proxyAddrKey{}, proxyHostPort(proxyURL))
	return t.tr.RoundTrip(req.Clone(ctx))
}

// CloseIdleConnections closes any idle connections held by the underlying transport.
func (t *Transport) CloseIdleConnections() {
	t.tr.CloseIdleConnections()
}

func isValidProxyScheme(s string) bool {
	return s == "http" || s == "https" || s == "socks5" || s == "socks5h"
}

// ProxyFromEnv resolves HTTP(S)_PROXY/ALL_PROXY/NO_PROXY on every call instead of
// caching via sync.Once like http.ProxyFromEnvironment.
func ProxyFromEnv(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil //nolint:nilnil // http.Transport.Proxy contract uses (nil, nil) for direct connections
	}
	if !useProxy(req.URL) {
		return nil, nil //nolint:nilnil // http.Transport.Proxy contract uses (nil, nil) for direct connections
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
		return nil, nil //nolint:nilnil // http.Transport.Proxy contract uses (nil, nil) for direct connections
	}
	proxyURL, err := url.Parse(proxy)
	if err != nil || !isValidProxyScheme(proxyURL.Scheme) || proxyURL.Host == "" {
		if !strings.Contains(proxy, "://") {
			if u2, err2 := url.Parse("http://" + proxy); err2 == nil && u2.Host != "" {
				return u2, nil
			}
		}
		return nil, errors.New("invalid proxy URL")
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
	if IsLoopbackHost(u.Hostname()) {
		return false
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

func proxyDefaultPort(scheme string) string {
	switch strings.ToLower(scheme) {
	case "https":
		return "443"
	case "socks5", "socks5h":
		return "1080"
	default:
		return "80"
	}
}

func proxyHostPort(u *url.URL) string {
	if u == nil {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = proxyDefaultPort(u.Scheme)
	}
	return net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

func ipPinControl(loopbackOnly bool) func(context.Context, string, string, syscall.RawConn) error {
	return func(_ context.Context, _, address string, _ syscall.RawConn) error {
		ipStr, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip, err := netip.ParseAddr(ipStr)
		if err != nil {
			return err
		}
		if loopbackOnly {
			if ip.Zone() != "" || !ip.Unmap().IsLoopback() {
				return &Error{Code: "runtime_error", Msg: "refusing non-loopback address for loopback origin"}
			}
			return nil
		}
		if IsBlockedIP(ip) {
			return &Error{Code: "runtime_error", Msg: "refusing connection to a non-public IP address"}
		}
		return nil
	}
}

func pinnedDialContext(timeout time.Duration, allowLoopback bool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		if proxyAddr, ok := ctx.Value(proxyAddrKey{}).(string); ok && proxyAddr != "" && net.JoinHostPort(strings.ToLower(host), port) == proxyAddr {
			return (&net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}).DialContext(ctx, network, addr)
		}
		dialer := &net.Dialer{
			Timeout:        timeout,
			KeepAlive:      30 * time.Second,
			ControlContext: ipPinControl(allowLoopback && IsLoopbackHost(host)),
		}
		conn, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			if apiErr, ok := errors.AsType[*Error](err); ok {
				return nil, apiErr
			}
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, ctx.Err()
			}
			if IsTimeout(ctx, err) {
				return nil, &Error{Code: "timeout", Msg: "the website request timed out; check your connection and FMIND_PROFILE_URL", Err: context.DeadlineExceeded}
			}
			return nil, err
		}
		return conn, nil
	}
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return "443"
	}
	return "80"
}

func sameAllowedOrigin(base, target *url.URL) bool {
	if !strings.EqualFold(base.Hostname(), target.Hostname()) {
		return false
	}
	basePort := effectivePort(base)
	targetPort := effectivePort(target)
	if strings.EqualFold(base.Scheme, target.Scheme) {
		return basePort == targetPort
	}
	return strings.EqualFold(base.Scheme, "http") && strings.EqualFold(target.Scheme, "https") && basePort == "80" && targetPort == "443"
}

// CheckRedirect enforces MaxRedirects, safe schemes, no credentials, no HTTPS downgrades,
// same-origin targets, and sensitive header stripping.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > MaxRedirects {
		return http.ErrUseLastResponse
	}
	if req.Response != nil {
		if loc := req.Response.Header.Get("Location"); loc != "" && HasControlChars(loc) {
			return &Error{Code: "runtime_error", Msg: "the website redirected to an unsafe URL"}
		}
	}
	source := via[len(via)-1].URL
	target, err := ValidateHTTPURL(req.URL.String())
	if err != nil {
		return &Error{Code: "runtime_error", Msg: "the website redirected to an unsafe URL"}
	}
	if strings.EqualFold(source.Scheme, "https") && !strings.EqualFold(target.Scheme, "https") {
		return &Error{Code: "runtime_error", Msg: "the website redirected from HTTPS to plain HTTP"}
	}
	if !sameAllowedOrigin(via[0].URL, target) || !sameAllowedOrigin(source, target) {
		return &Error{Code: "runtime_error", Msg: "the website redirected to an unsafe URL"}
	}
	for _, h := range sensitiveRedirectHeaders {
		req.Header.Del(h)
	}
	return nil
}

// Download fetches targetURL within the client's timeout and MaxBytes, never exposing raw URLs or credentials in errors.
func (c *Client) Download(ctx context.Context, targetURL, accept string) ([]byte, error) {
	u, err := ValidateHTTPURL(targetURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, http.NoBody)
	if err != nil {
		return nil, &Error{Code: "runtime_error", Msg: "FMIND_PROFILE_URL must be a valid http(s) URL without credentials"}
	}
	req.Header.Set("User-Agent", UserAgent(c.version))
	req.Header.Set("Accept", accept)
	req.Header.Set("Cache-Control", "no-cache")

	httpClient := &http.Client{
		Transport:     c.transport(IsLoopbackHost(u.Hostname())),
		CheckRedirect: CheckRedirect,
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if apiErr, ok := errors.AsType[*Error](err); ok {
			return nil, apiErr
		}
		if IsTimeout(ctx, err) {
			return nil, &Error{Code: "timeout", Msg: "the website request timed out; check your connection and FMIND_PROFILE_URL", Err: context.DeadlineExceeded}
		}
		return nil, &Error{Code: "runtime_error", Msg: "could not read the website; check your connection and FMIND_PROFILE_URL"}
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &Error{Code: "runtime_error", Msg: fmt.Sprintf("the website returned HTTP %d", resp.StatusCode)}
	}
	if resp.ContentLength > MaxBytes {
		return nil, &Error{Code: "runtime_error", Msg: fmt.Sprintf("the website returned more than %d bytes", MaxBytes)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		if IsTimeout(ctx, err) {
			return nil, &Error{Code: "timeout", Msg: "the website request timed out; check your connection and FMIND_PROFILE_URL", Err: context.DeadlineExceeded}
		}
		return nil, &Error{Code: "runtime_error", Msg: "could not read the website; check your connection and FMIND_PROFILE_URL"}
	}
	if len(data) > MaxBytes {
		return nil, &Error{Code: "runtime_error", Msg: fmt.Sprintf("the website returned more than %d bytes", MaxBytes)}
	}
	if resp.ContentLength >= 0 && int64(len(data)) != resp.ContentLength {
		return nil, &Error{Code: "runtime_error", Msg: "could not read the website; check your connection and FMIND_PROFILE_URL"}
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

func (c *Client) transport(allowLoopback bool) *Transport {
	c.mu.Lock()
	defer c.mu.Unlock()
	if allowLoopback {
		if c.trLoopback == nil {
			c.trLoopback = NewTransport(c.timeout, true)
		}
		return c.trLoopback
	}
	if c.trPublic == nil {
		c.trPublic = NewTransport(c.timeout, false)
	}
	return c.trPublic
}
