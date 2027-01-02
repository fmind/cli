// Package api fetches bounded, validated live documents from the configured origin over IP-pinned HTTPS.
package api

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/fmind/cli/v9/internal/errs"
	"github.com/fmind/cli/v9/internal/textguard"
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
	tr         *Transport
}

// NewClient returns a stateless HTTP API client bound to profileURL, timeout, and CLI version.
func NewClient(profileURL string, timeout time.Duration, version string) *Client {
	if timeout <= 0 {
		timeout = Timeout
	}
	allowLoopback := false
	if u, err := url.Parse(profileURL); err == nil {
		allowLoopback = IsLoopbackHost(u.Hostname())
	}
	return &Client{
		profileURL: profileURL,
		timeout:    timeout,
		version:    version,
		tr:         NewTransport(timeout, allowLoopback),
	}
}

// Close releases idle connections held by the client's HTTP transport.
func (c *Client) Close() {
	if c.tr != nil {
		c.tr.CloseIdleConnections()
	}
}

// Transport wraps http.Transport with per-request proxy resolution and connect-time IP pinning.
type Transport struct {
	tr      *http.Transport
	proxyFn func(*http.Request) (*url.URL, error)
}

// NewTransport returns a hardened HTTP transport with explicit timeouts, proxy resolution,
// and connect-time IP pinning.
func NewTransport(timeout time.Duration, allowLoopback bool) *Transport {
	return NewTransportWithProxy(timeout, allowLoopback, http.ProxyFromEnvironment)
}

// NewTransportWithProxy returns a hardened HTTP transport using proxyFn for proxy selection.
func NewTransportWithProxy(timeout time.Duration, allowLoopback bool, proxyFn func(*http.Request) (*url.URL, error)) *Transport {
	if proxyFn == nil {
		proxyFn = http.ProxyFromEnvironment
	}
	return &Transport{
		proxyFn: proxyFn,
		tr: &http.Transport{
			Proxy: func(req *http.Request) (*url.URL, error) {
				if u, ok := req.Context().Value(proxyURLKey{}).(*url.URL); ok {
					return u, nil
				}
				return nil, nil
			},
			DialContext:           pinnedDialContext(timeout, allowLoopback),
			DisableCompression:    true,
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
	proxyURL, err := resolveProxy(t.proxyFn, req)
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
				return errs.Runtime("refusing non-loopback address for loopback origin")
			}
			return nil
		}
		if IsBlockedIP(ip) {
			return errs.Runtime("refusing connection to a non-public IP address")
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
			if apiErr, ok := errors.AsType[*errs.Error](err); ok {
				return nil, apiErr
			}
			if errors.Is(ctx.Err(), context.Canceled) {
				return nil, ctx.Err()
			}
			if IsTimeout(ctx, err) {
				return nil, errs.Timeout("the website request timed out; check your connection and --profile-url / FMIND_PROFILE_URL", context.DeadlineExceeded)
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
		if loc := req.Response.Header.Get("Location"); loc != "" && textguard.HasControlChars(loc) {
			return errs.Runtime("the website redirected to an unsafe URL")
		}
	}
	source := via[len(via)-1].URL
	target, err := ValidateHTTPURL(req.URL.String())
	if err != nil {
		return errs.Runtime("the website redirected to an unsafe URL")
	}
	if strings.EqualFold(source.Scheme, "https") && !strings.EqualFold(target.Scheme, "https") {
		return errs.Runtime("the website redirected from HTTPS to plain HTTP")
	}
	if !sameAllowedOrigin(via[0].URL, target) || !sameAllowedOrigin(source, target) {
		return errs.Runtime("the website redirected to an unsafe URL")
	}
	for _, h := range sensitiveRedirectHeaders {
		req.Header.Del(h)
	}
	return nil
}

// Download fetches targetURL within the client's timeout and MaxBytes, never exposing raw URLs or credentials in errors.
func (c *Client) Download(ctx context.Context, targetURL, accept string) ([]byte, error) {
	if _, err := ValidateHTTPURL(targetURL); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, http.NoBody)
	if err != nil {
		return nil, errs.Usage("--profile-url / FMIND_PROFILE_URL must be a valid http(s) URL without credentials")
	}
	req.Header.Set("User-Agent", UserAgent(c.version))
	req.Header.Set("Accept", accept)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Cache-Control", "no-cache")

	httpClient := &http.Client{
		Transport:     c.tr,
		CheckRedirect: CheckRedirect,
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if apiErr, ok := errors.AsType[*errs.Error](err); ok {
			return nil, apiErr
		}
		if IsTimeout(ctx, err) {
			return nil, errs.Timeout("the website request timed out; check your connection and --profile-url / FMIND_PROFILE_URL", context.DeadlineExceeded)
		}
		return nil, errs.Runtime("could not read the website; check your connection and --profile-url / FMIND_PROFILE_URL")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errs.Runtime(fmt.Sprintf("the website returned HTTP %d", resp.StatusCode))
	}
	return readResponseBody(ctx, resp)
}

func mapReadError(ctx context.Context, err error) error {
	if IsTimeout(ctx, err) {
		return errs.Timeout("the website request timed out; check your connection and --profile-url / FMIND_PROFILE_URL", context.DeadlineExceeded)
	}
	return errs.Runtime("could not read the website; check your connection and --profile-url / FMIND_PROFILE_URL")
}

func readResponseBody(ctx context.Context, resp *http.Response) ([]byte, error) {
	if resp.ContentLength > MaxBytes {
		return nil, errs.Runtime(fmt.Sprintf("the website returned more than %d bytes", MaxBytes))
	}
	wire := &io.LimitedReader{R: resp.Body, N: MaxBytes + 1}
	encVals := resp.Header.Values("Content-Encoding")
	if len(encVals) > 1 {
		return nil, errs.Runtime("could not read the website; check your connection and --profile-url / FMIND_PROFILE_URL")
	}
	enc := ""
	if len(encVals) == 1 {
		enc = strings.ToLower(strings.TrimSpace(encVals[0]))
	}
	switch enc {
	case "", "identity":
		data, err := io.ReadAll(wire)
		if err != nil {
			return nil, mapReadError(ctx, err)
		}
		if len(data) > MaxBytes {
			return nil, errs.Runtime(fmt.Sprintf("the website returned more than %d bytes", MaxBytes))
		}
		if resp.ContentLength >= 0 && int64(len(data)) != resp.ContentLength {
			return nil, errs.Runtime("could not read the website; check your connection and --profile-url / FMIND_PROFILE_URL")
		}
		return data, nil
	case "gzip":
		gz, err := gzip.NewReader(wire)
		if err != nil {
			if wire.N == 0 {
				return nil, errs.Runtime(fmt.Sprintf("the website returned more than %d bytes", MaxBytes))
			}
			return nil, mapReadError(ctx, err)
		}
		defer func() { _ = gz.Close() }()
		data, err := io.ReadAll(io.LimitReader(gz, MaxBytes+1))
		if err != nil {
			if wire.N == 0 {
				return nil, errs.Runtime(fmt.Sprintf("the website returned more than %d bytes", MaxBytes))
			}
			return nil, mapReadError(ctx, err)
		}
		if wire.N == 0 || len(data) > MaxBytes {
			return nil, errs.Runtime(fmt.Sprintf("the website returned more than %d bytes", MaxBytes))
		}
		if rawRead := int64(MaxBytes+1) - wire.N; resp.ContentLength >= 0 && rawRead != resp.ContentLength {
			return nil, errs.Runtime("could not read the website; check your connection and --profile-url / FMIND_PROFILE_URL")
		}
		return data, nil
	default:
		return nil, errs.Runtime("could not read the website; check your connection and --profile-url / FMIND_PROFILE_URL")
	}
}

// IsTimeout reports whether ctx expired or err represents a timeout error.
func IsTimeout(ctx context.Context, err error) bool {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	netErr, ok := errors.AsType[net.Error](err)
	return ok && netErr.Timeout()
}
