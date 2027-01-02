package mcpbridge_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/errs"
	"github.com/fmind/cli/v9/internal/mcpbridge"
)

type echoArgs struct {
	Value string `json:"value" jsonschema:"Value to echo"`
}

type bigIntArgs struct {
	ID int64 `json:"id" jsonschema:"64-bit integer ID"`
}

func newSyntheticUpstream(listCount *atomic.Int32) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "Example", Version: "1.0.0"}, &mcp.ServerOptions{
		Instructions: "Use the published example data.",
		SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) {
			c.TTLMs = 60000
			c.CacheScope = "public"
		},
	})
	if listCount != nil {
		srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
			return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
				if method == "tools/list" {
					listCount.Add(1)
				}
				return next(ctx, method, req)
			}
		})
	}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "echo",
		Description: "Return the supplied example text.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, args echoArgs) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: args.Value}},
		}, nil, nil
	})
	srv.AddResource(&mcp.Resource{
		URI:      "example://profile",
		Name:     "profile",
		MIMEType: "text/plain",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: req.Params.URI, Text: "Synthetic profile"}},
		}, nil
	})
	srv.AddResourceTemplate(&mcp.ResourceTemplate{
		URITemplate: "example://articles/{slug}",
		Name:        "article",
	}, func(_ context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{
			Contents: []*mcp.ResourceContents{{URI: req.Params.URI, Text: "Article hello"}},
		}, nil
	})
	srv.AddPrompt(&mcp.Prompt{
		Name:        "brief",
		Description: "Briefing prompt",
		Arguments:   []*mcp.PromptArgument{{Name: "audience", Required: true}},
	}, func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Messages: []*mcp.PromptMessage{{
				Role:    "user",
				Content: &mcp.TextContent{Text: "Brief for " + req.Params.Arguments["audience"]},
			}},
		}, nil
	})
	return srv
}

func TestInMemoryForwardingAndNoCaching(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	var listCount atomic.Int32
	upstream := newSyntheticUpstream(&listCount)

	uCT, uST := mcp.NewInMemoryTransports()
	uSS, err := upstream.Connect(ctx, uST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = uSS.Close() })

	bridgeClient := mcpbridge.NewClient("5.0.0")
	remote, err := bridgeClient.Connect(ctx, uCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = remote.Close() })

	bCT, bST := mcp.NewInMemoryTransports()
	bridge := mcpbridge.NewBridgeServer(remote, "7.0.0", api.Timeout)
	bSS, err := bridge.Connect(ctx, bST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bSS.Close() })

	host := mcp.NewClient(&mcp.Implementation{Name: "host", Version: "1.0.0"}, nil)
	hs, err := host.Connect(ctx, bCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hs.Close() })

	if got := hs.InitializeResult().Instructions; got != "Use the published example data." {
		t.Fatalf("instructions = %q", got)
	}
	tools1, err := hs.ListTools(ctx, nil)
	if err != nil || len(tools1.Tools) != 1 || tools1.Tools[0].Name != "echo" {
		t.Fatalf("ListTools 1 = (%+v, %v)", tools1, err)
	}
	if tools1.TTLMs != 0 || tools1.CacheScope != "private" {
		t.Fatalf("cache hints leaked: ttl=%d scope=%q", tools1.TTLMs, tools1.CacheScope)
	}
	if _, err := hs.ListTools(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if listCount.Load() != 2 {
		t.Fatalf("expected 2 uncached upstream tools/list calls, got %d", listCount.Load())
	}

	callRes, err := hs.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"value": "ok"}})
	if err != nil || callRes.IsError {
		t.Fatalf("CallTool failed: (%+v, %v)", callRes, err)
	}
	txt, ok := callRes.Content[0].(*mcp.TextContent)
	if !ok || txt.Text != "ok" {
		t.Fatalf("unexpected tool content: %#v", callRes.Content[0])
	}
	resList, err := hs.ListResources(ctx, nil)
	if err != nil || len(resList.Resources) != 1 {
		t.Fatalf("ListResources = (%+v, %v)", resList, err)
	}
	resRead, err := hs.ReadResource(ctx, &mcp.ReadResourceParams{URI: "example://profile"})
	if err != nil || resRead.Contents[0].Text != "Synthetic profile" {
		t.Fatalf("ReadResource = (%+v, %v)", resRead, err)
	}
	tmpls, err := hs.ListResourceTemplates(ctx, nil)
	if err != nil || len(tmpls.ResourceTemplates) != 1 || tmpls.TTLMs != 0 || tmpls.CacheScope != "private" {
		t.Fatalf("ListResourceTemplates = (%+v, %v)", tmpls, err)
	}
	prompts, err := hs.ListPrompts(ctx, nil)
	if err != nil || len(prompts.Prompts) != 1 || prompts.TTLMs != 0 || prompts.CacheScope != "private" {
		t.Fatalf("ListPrompts = (%+v, %v)", prompts, err)
	}
	promptRes, err := hs.GetPrompt(ctx, &mcp.GetPromptParams{Name: "brief", Arguments: map[string]string{"audience": "engineers"}})
	if err != nil {
		t.Fatal(err)
	}
	ptxt, ok := promptRes.Messages[0].Content.(*mcp.TextContent)
	if !ok || ptxt.Text != "Brief for engineers" {
		t.Fatalf("unexpected prompt text: %#v", promptRes.Messages[0].Content)
	}
}

func TestHTTPClientHardening(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/gzip":
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write([]byte("compressed"))
		case "/sse":
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			_, _ = w.Write([]byte("data: hi\n\n"))
		case "/session":
			w.Header().Set("Mcp-Session-Id", "rogue-session")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	t.Cleanup(srv.Close)

	client := mcpbridge.NewHTTPClient(api.Timeout, "7.0.0", true)

	getReq, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/session", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	getResp, err := client.Do(getReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = getResp.Body.Close()
	if getResp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET status = %d, want 405", getResp.StatusCode)
	}

	for _, path := range []string{"/gzip", "/sse"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+path, http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadGateway {
			t.Fatalf("%s status = %d, want 502", path, resp.StatusCode)
		}
	}

	sessReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/session", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	sessResp, err := client.Do(sessReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = sessResp.Body.Close()
	if got := sessResp.Header.Get("Mcp-Session-Id"); got != "" {
		t.Fatalf("Mcp-Session-Id leaked: %q", got)
	}
}

func TestHTTPClientPreservesCallerCancellation(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/mcp", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := mcpbridge.NewHTTPClient(api.Timeout, "7.0.0", true).Do(req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, context.Canceled) {
		status := 0
		if resp != nil {
			status = resp.StatusCode
		}
		t.Fatalf("canceled request got (status=%d, err=%v), want context.Canceled", status, err)
	}
}

func TestCallToolPreservesInt64Precision(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	upstream := mcp.NewServer(&mcp.Implementation{Name: "Example", Version: "1.0.0"}, nil)
	mcp.AddTool(upstream, &mcp.Tool{
		Name:        "big_int",
		Description: "Echo a 64-bit integer ID verbatim.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, args bigIntArgs) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{
			Content: []mcp.Content{&mcp.TextContent{Text: strconv.FormatInt(args.ID, 10)}},
		}, nil, nil
	})

	uCT, uST := mcp.NewInMemoryTransports()
	uSS, err := upstream.Connect(ctx, uST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = uSS.Close() })

	remote, err := mcpbridge.NewClient("5.0.0").Connect(ctx, uCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = remote.Close() })

	bCT, bST := mcp.NewInMemoryTransports()
	bSS, err := mcpbridge.NewBridgeServer(remote, "7.0.0", api.Timeout).Connect(ctx, bST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bSS.Close() })

	hs, err := mcp.NewClient(&mcp.Implementation{Name: "host", Version: "1.0.0"}, nil).Connect(ctx, bCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hs.Close() })

	const wantID int64 = 9007199254740993 // 2^53 + 1; loses precision if coerced through float64
	res, err := hs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "big_int",
		Arguments: map[string]any{"id": wantID},
	})
	if err != nil || res.IsError {
		t.Fatalf("CallTool failed: (%+v, %v)", res, err)
	}
	txt, ok := res.Content[0].(*mcp.TextContent)
	if !ok || txt.Text != strconv.FormatInt(wantID, 10) {
		t.Fatalf("forwarded int64 = %#v, want %d", res.Content[0], wantID)
	}
}

func TestHTTPClientBoundsRedirectsAndErrors(t *testing.T) {
	t.Parallel()
	testDone := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			w.Header().Set("Location", "/target")
			w.WriteHeader(http.StatusTemporaryRedirect)
			_, _ = w.Write([]byte("redirect body"))
		case "/target":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/cross-redirect":
			w.Header().Set("Location", "https://other.example/mcp")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case "/method-redirect":
			w.Header().Set("Location", "/target")
			w.WriteHeader(http.StatusFound)
		case "/slow":
			select {
			case <-r.Context().Done():
			case <-testDone:
			}
		case "/slow-redirect":
			w.Header().Set("Location", "/slow")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case "/big-header":
			w.Header().Set("Content-Length", strconv.Itoa(api.MaxBytes+1))
			w.WriteHeader(http.StatusOK)
		case "/big-stream":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte("x"), api.MaxBytes+16))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(testDone) })

	client := mcpbridge.NewHTTPClient(api.Timeout, "7.0.0", true)

	// 307 redirect follows safely while draining/closing redirect response.
	reqRedir, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/redirect", bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	respRedir, err := client.Do(reqRedir)
	if err != nil {
		t.Fatalf("307 redirect failed: %v", err)
	}
	bodyRedir, err := io.ReadAll(respRedir.Body)
	_ = respRedir.Body.Close()
	if err != nil || respRedir.StatusCode != http.StatusOK || string(bodyRedir) != `{"ok":true}` {
		t.Fatalf("redirect target got (%d, %q, %v)", respRedir.StatusCode, bodyRedir, err)
	}

	// Cross-origin 307 redirect and method-changing 302 redirect are refused.
	for _, path := range []string{"/cross-redirect", "/method-redirect"} {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+path, bytes.NewReader([]byte("{}")))
		if err != nil {
			t.Fatal(err)
		}
		if resp, err := client.Do(req); err == nil {
			_ = resp.Body.Close()
			t.Fatalf("%s unexpectedly followed redirect", path)
		}
	}

	// Slow upstream triggers synthetic 504 on short timeout.
	fastClient := mcpbridge.NewHTTPClient(40*time.Millisecond, "7.0.0", true)
	slowReq, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/slow", bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	slowResp, err := fastClient.Do(slowReq)
	if err != nil {
		t.Fatalf("slow request error = %v, want synthetic 504", err)
	}
	_ = slowResp.Body.Close()
	if slowResp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("slow request status = %d, want 504", slowResp.StatusCode)
	}

	// Redirect-spanning outer deadline returns synthetic 504 instead of 502.
	outerCtx, outerCancel := context.WithTimeout(t.Context(), 40*time.Millisecond)
	defer outerCancel()
	redirSlowReq, err := http.NewRequestWithContext(outerCtx, http.MethodPost, srv.URL+"/slow-redirect", bytes.NewReader([]byte("{}")))
	if err != nil {
		t.Fatal(err)
	}
	redirSlowResp, err := client.Do(redirSlowReq)
	if err != nil {
		t.Fatalf("slow redirect request error = %v, want synthetic 504", err)
	}
	_ = redirSlowResp.Body.Close()
	if redirSlowResp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("slow redirect status = %d, want 504", redirSlowResp.StatusCode)
	}

	// Declared Content-Length > MaxBytes returns synthetic 502.
	reqBigHdr, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/big-header", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	respBigHdr, err := client.Do(reqBigHdr)
	if err != nil {
		t.Fatal(err)
	}
	_ = respBigHdr.Body.Close()
	if respBigHdr.StatusCode != http.StatusBadGateway {
		t.Fatalf("big Content-Length status = %d, want 502", respBigHdr.StatusCode)
	}

	// Streamed body exceeding MaxBytes aborts inside boundedBody.Read.
	reqStream, err := http.NewRequestWithContext(t.Context(), http.MethodPost, srv.URL+"/big-stream", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	respStream, err := client.Do(reqStream)
	if err != nil {
		t.Fatal(err)
	}
	_, readErr := io.ReadAll(respStream.Body)
	_ = respStream.Body.Close()
	if readErr == nil || !strings.Contains(readErr.Error(), "size limit") {
		t.Fatalf("boundedBody read err = %v, want size limit error", readErr)
	}

	// Unreachable origin maps to synthetic 502 without leaking dial details.
	deadSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	deadURL := deadSrv.URL
	deadSrv.Close()
	reqDead, err := http.NewRequestWithContext(t.Context(), http.MethodPost, deadURL+"/mcp", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	respDead, err := client.Do(reqDead)
	if err != nil {
		t.Fatalf("dead origin err = %v, want synthetic 502", err)
	}
	_ = respDead.Body.Close()
	if respDead.StatusCode != http.StatusBadGateway {
		t.Fatalf("dead origin status = %d, want 502", respDead.StatusCode)
	}
}

func TestServeEndToEndAndErrors(t *testing.T) {
	t.Parallel()
	if err := mcpbridge.Serve(t.Context(), "not-a-url", "7.0.0", api.Timeout, nil); err == nil {
		t.Fatal("Serve accepted invalid FMIND_PROFILE_URL")
	}

	// Slow upstream triggers typed timeout error during Connect.
	slowDone := make(chan struct{})
	slowSrv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-slowDone:
		}
	}))
	t.Cleanup(slowSrv.Close)
	t.Cleanup(func() { close(slowDone) })
	err := mcpbridge.Serve(t.Context(), slowSrv.URL+"/api/profile", "7.0.0", 40*time.Millisecond, nil)
	if apiErr, ok := errors.AsType[*errs.Error](err); !ok || apiErr.Code != errs.CodeTimeout {
		t.Fatalf("Serve timeout got %v, want typed timeout error", err)
	}

	// Mid-session HTTP 500 redacts upstream error while keeping the bridge alive.
	var failNext atomic.Bool
	upstream := newSyntheticUpstream(nil)
	handler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return upstream
	}, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		if failNext.Swap(false) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("internal secret detail"))
			return
		}
		handler.ServeHTTP(w, r)
	})
	httpSrv := httptest.NewServer(mux)
	t.Cleanup(httpSrv.Close)

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	clientT, serverT := mcp.NewInMemoryTransports()

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- mcpbridge.Serve(ctx, httpSrv.URL+"/api/profile", "7.0.0", api.Timeout, serverT)
	}()

	host := mcp.NewClient(&mcp.Implementation{Name: "test-host", Version: "1.0.0"}, nil)
	sess, err := host.Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("connect to Serve: %v", err)
	}
	failNext.Store(true)
	if _, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"value": "boom"}}); err == nil || strings.Contains(err.Error(), "secret detail") {
		t.Fatalf("mid-session 500 got %v, want redacted error", err)
	}
	callRes, err := sess.CallTool(ctx, &mcp.CallToolParams{Name: "echo", Arguments: map[string]any{"value": "served"}})
	if err != nil || callRes.IsError {
		t.Fatalf("CallTool after 500 via Serve got (%+v, %v)", callRes, err)
	}
	_ = sess.Close()
	cancel()
	if err := <-serveErr; err != nil && !errors.Is(err, context.Canceled) {
		t.Fatalf("Serve returned unexpected error: %v", err)
	}
}

func TestPartialCapabilityBridge(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	upstream := mcp.NewServer(&mcp.Implementation{Name: "ToolsOnly", Version: "1.0.0"}, nil)
	mcp.AddTool(upstream, &mcp.Tool{Name: "ping", Description: "Ping"}, func(_ context.Context, _ *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "pong"}}}, nil, nil
	})
	uCT, uST := mcp.NewInMemoryTransports()
	uSS, err := upstream.Connect(ctx, uST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = uSS.Close() })

	remote, err := mcpbridge.NewClient("7.0.0").Connect(ctx, uCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = remote.Close() })

	bCT, bST := mcp.NewInMemoryTransports()
	bSS, err := mcpbridge.NewBridgeServer(remote, "7.0.0", api.Timeout).Connect(ctx, bST, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = bSS.Close() })

	hs, err := mcp.NewClient(&mcp.Implementation{Name: "host", Version: "1.0.0"}, nil).Connect(ctx, bCT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hs.Close() })

	caps := hs.InitializeResult().Capabilities
	if caps == nil || caps.Tools == nil || caps.Resources != nil || caps.Prompts != nil {
		t.Fatalf("unexpected mirrored capabilities: %+v", caps)
	}
	res, err := hs.CallTool(ctx, &mcp.CallToolParams{Name: "ping", Arguments: map[string]any{}})
	if err != nil || res.IsError {
		t.Fatalf("ping failed: (%+v, %v)", res, err)
	}
}

type epipeConn struct{}

func (epipeConn) Read(context.Context) (jsonrpc.Message, error) { return nil, syscall.EPIPE }
func (epipeConn) Write(context.Context, jsonrpc.Message) error  { return syscall.EPIPE }
func (epipeConn) Close() error                                  { return nil }
func (epipeConn) SessionID() string                             { return "" }

type epipeTransport struct{}

func (epipeTransport) Connect(context.Context) (mcp.Connection, error) {
	return epipeConn{}, nil
}

func TestServePropagatesEPIPE(t *testing.T) {
	t.Parallel()
	upstream := newSyntheticUpstream(nil)
	handler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return upstream
	}, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	err := mcpbridge.Serve(t.Context(), srv.URL+"/api/profile", "9.0.0", api.Timeout, epipeTransport{})
	if !errors.Is(err, syscall.EPIPE) {
		t.Fatalf("Serve EPIPE got %v, want syscall.EPIPE", err)
	}
}
