package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
)

func isValidProxyScheme(s string) bool {
	return s == "http" || s == "https" || s == "socks5" || s == "socks5h"
}

func resolveProxy(fn func(*http.Request) (*url.URL, error), req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil || IsLoopbackHost(req.URL.Hostname()) {
		return nil, nil //nolint:nilnil // http.Transport.Proxy contract uses (nil, nil) for direct connections
	}
	u, err := fn(req)
	if err != nil || (u != nil && (!isValidProxyScheme(u.Scheme) || u.Host == "")) {
		return nil, errors.New("invalid proxy URL")
	}
	return u, nil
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
