// Command serve serves the synthetic demo profile.json on 127.0.0.1 for offline VHS recording.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if err := run(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "serve: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	profilePath := filepath.Join("fixture", "profile.json")
	if len(os.Args) > 1 {
		profilePath = os.Args[1]
	}
	newsPath := filepath.Join(filepath.Dir(profilePath), "news.json")
	if len(os.Args) > 2 {
		newsPath = os.Args[2]
	}
	profilePayload, err := os.ReadFile(profilePath) //nolint:gosec // local synthetic fixture path passed by demo.tape
	if err != nil {
		return err
	}
	newsPayload, err := os.ReadFile(newsPath) //nolint:gosec // local synthetic fixture path passed by demo.tape
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return fmt.Errorf("unexpected listener address %T", ln.Addr())
	}
	if _, err := fmt.Fprintln(os.Stdout, addr.Port); err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/profile", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(profilePayload) //nolint:gosec // static local synthetic fixture JSON
	})
	mux.HandleFunc("/api/news", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(newsPayload) //nolint:gosec // static local synthetic fixture JSON
	})
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	return srv.Serve(ln)
}
