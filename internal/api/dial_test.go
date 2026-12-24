package api

import (
	"net"
	"net/netip"
	"strconv"
	"testing"
	"time"
)

func TestDialPinnedIPsFallback(t *testing.T) {
	t.Parallel()

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			_ = conn.Close()
		}
	}()

	_, portStr, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strconv.Atoi(portStr); err != nil {
		t.Fatal(err)
	}
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	ips := []netip.Addr{
		netip.MustParseAddr("::1"),
		netip.MustParseAddr("127.0.0.1"),
	}
	conn, err := dialPinnedIPs(t.Context(), dialer, "tcp", ips, portStr)
	if err != nil {
		t.Fatalf("dialPinnedIPs fallback failed: %v", err)
	}
	_ = conn.Close()
}
