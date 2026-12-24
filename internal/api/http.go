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

var sensitiveRedirectHeaders = []string{"Authorization", "Proxy-Authorization", "Cookie"}

// Client fetches bounded, validated documents from the live origin using a per-run timeout.
type Client struct {
	timeout time.Duration
	version string
}

// NewClient returns a stateless HTTP API client bound to timeout and CLI version.
func NewClient(timeout time.Duration, version string) *Client {
	if timeout <= 0 {
		timeout = Timeout
	}
	return &Client{timeout: timeout, version: version}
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

func activeProxyEnvValues() []string {
	var vals []string
	if os.Getenv("REQUEST_METHOD") == "" {
		if v := firstEnv("HTTP_PROXY", "http_proxy"); v != "" {
			vals = append(vals, v)
		}
	}
	if v := firstEnv("HTTPS_PROXY", "https_proxy"); v != "" {
		vals = append(vals, v)
	}
	if v := firstEnv("ALL_PROXY", "all_proxy"); v != "" {
		vals = append(vals, v)
	}
	return vals
}

func isConfiguredProxyAddr(addr string) bool {
	dialHost, dialPort, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	dialHost = strings.ToLower(dialHost)
	for _, raw := range activeProxyEnvValues() {
		u, err := url.Parse(raw)
		if err != nil || !isValidProxyScheme(u.Scheme) || u.Host == "" {
			if strings.Contains(raw, "://") {
				continue
			}
			u, err = url.Parse("http://" + raw)
			if err != nil || u.Host == "" {
				continue
			}
		}
		pPort := u.Port()
		if pPort == "" {
			pPort = proxyDefaultPort(u.Scheme)
		}
		if strings.EqualFold(u.Hostname(), dialHost) && pPort == dialPort {
			return true
		}
	}
	return false
}

func lookupHostIPs(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip}, nil
	}
	resolved, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err == nil && len(resolved) > 0 {
		return resolved, nil
	}
	if errors.Is(ctx.Err(), context.Canceled) {
		return nil, ctx.Err()
	}
	if IsTimeout(ctx, err) {
		return nil, &Error{Code: "timeout", Msg: "the website request timed out; check your connection and FMIND_PROFILE_URL", Err: context.DeadlineExceeded}
	}
	return nil, &Error{Code: "runtime_error", Msg: "could not resolve the website host"}
}

func resolvePinnedAddrs(ctx context.Context, host string, allowLoopback bool) ([]netip.Addr, error) {
	addrs, err := lookupHostIPs(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]netip.Addr, 0, len(addrs))
	for _, ip := range addrs {
		u := ip.Unmap()
		if allowLoopback && IsLoopbackHost(host) {
			if !u.IsLoopback() {
				return nil, &Error{Code: "runtime_error", Msg: "refusing non-loopback address for loopback origin"}
			}
		} else if IsBlockedIP(u) {
			return nil, &Error{Code: "runtime_error", Msg: "refusing connection to a non-public IP address"}
		}
		out = append(out, u)
	}
	return out, nil
}

const happyEyeballsDelay = 300 * time.Millisecond

func splitByFamily(ips []netip.Addr) (primary, fallback []netip.Addr) {
	firstIs4 := ips[0].Is4()
	for _, ip := range ips {
		if ip.Is4() == firstIs4 {
			primary = append(primary, ip)
		} else {
			fallback = append(fallback, ip)
		}
	}
	return primary, fallback
}

func dialSequential(ctx context.Context, dialer *net.Dialer, network string, ips []netip.Addr, port string) (net.Conn, error) {
	var lastErr error
	for i, ip := range ips {
		attemptCtx := ctx
		var cancel context.CancelFunc
		if remaining := len(ips) - i; remaining > 1 {
			perAttempt := time.Second
			if dl, ok := ctx.Deadline(); ok {
				if budget := time.Until(dl) / time.Duration(remaining); budget > 0 {
					perAttempt = budget
				}
			}
			attemptCtx, cancel = context.WithTimeout(ctx, perAttempt)
		}
		conn, err := dialer.DialContext(attemptCtx, network, net.JoinHostPort(ip.String(), port))
		if cancel != nil {
			cancel()
		}
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

type dialResult struct {
	conn net.Conn
	err  error
}

func dialPinnedIPs(ctx context.Context, dialer *net.Dialer, network string, ips []netip.Addr, port string) (net.Conn, error) {
	if len(ips) == 1 {
		return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
	}
	primary, fallback := splitByFamily(ips)
	if len(fallback) == 0 {
		return dialSequential(ctx, dialer, network, primary, port)
	}
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	resCh := make(chan dialResult, 2)
	go func() {
		conn, err := dialSequential(raceCtx, dialer, network, primary, port)
		resCh <- dialResult{conn: conn, err: err}
	}()

	timer := time.NewTimer(happyEyeballsDelay)
	defer timer.Stop()

	startedFallback := false
	var firstErr error
	startFallback := func() {
		if startedFallback {
			return
		}
		startedFallback = true
		go func() {
			conn, err := dialSequential(raceCtx, dialer, network, fallback, port)
			resCh <- dialResult{conn: conn, err: err}
		}()
	}

	select {
	case res := <-resCh:
		if res.err == nil {
			cancel()
			return res.conn, nil
		}
		firstErr = res.err
		startFallback()
	case <-timer.C:
		startFallback()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	// Wait for started goroutines so any late losing connection is closed cleanly.
	var secondRes dialResult
	pending := 1
	if startedFallback {
		pending = 2
	}
	if firstErr != nil {
		pending = 1
	}
	for range pending {
		res := <-resCh
		if res.err == nil {
			if secondRes.conn == nil {
				secondRes = res
				cancel()
			} else {
				_ = res.conn.Close()
			}
		} else if firstErr == nil {
			firstErr = res.err
		}
	}
	if secondRes.conn != nil {
		return secondRes.conn, nil
	}
	return nil, firstErr
}

func pinnedDialContext(dialer *net.Dialer, allowLoopback bool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if isConfiguredProxyAddr(addr) {
			return dialer.DialContext(ctx, network, addr)
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := resolvePinnedAddrs(ctx, host, allowLoopback)
		if err != nil {
			return nil, err
		}
		return dialPinnedIPs(ctx, dialer, network, ips, port)
	}
}

// NewTransport returns a hardened HTTP transport with explicit timeouts, call-time proxy resolution,
// and connect-time IP pinning.
func NewTransport(timeout time.Duration, allowLoopback bool) *http.Transport {
	dialer := &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
	}
	return &http.Transport{
		Proxy:                 ProxyFromEnv,
		DialContext:           pinnedDialContext(dialer, allowLoopback),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		ExpectContinueTimeout: time.Second,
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

// NewHTTPClient returns a cookie-free HTTP client enforcing bounds, timeouts, IP pinning, and safe redirects.
func NewHTTPClient(timeout time.Duration, allowLoopback bool) *http.Client {
	return &http.Client{
		Transport:     NewTransport(timeout, allowLoopback),
		Timeout:       timeout,
		CheckRedirect: CheckRedirect,
	}
}

// Download fetches targetURL within the client's timeout and MaxBytes, never exposing raw URLs or credentials in errors.
func (c *Client) Download(ctx context.Context, targetURL, accept string) ([]byte, error) {
	u, err := ValidateHTTPURL(targetURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, &Error{Code: "runtime_error", Msg: "FMIND_PROFILE_URL must be a valid http(s) URL without credentials"}
	}
	req.Header.Set("User-Agent", UserAgent(c.version))
	req.Header.Set("Accept", accept)
	req.Header.Set("Cache-Control", "no-cache")

	tr := NewTransport(c.timeout, IsLoopbackHost(u.Hostname()))
	defer tr.CloseIdleConnections()
	httpClient := &http.Client{
		Transport:     tr,
		Timeout:       c.timeout,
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
