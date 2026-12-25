package api

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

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
