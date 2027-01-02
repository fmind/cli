// Package mcpbridge forwards stdio MCP sessions to bounded Streamable HTTP upstreams.
package mcpbridge

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/fmind/cli/v9/internal/api"
	"github.com/fmind/cli/v9/internal/errs"
)

const errRemoteRead = "could not read the remote MCP server; check your connection and --profile-url / FMIND_PROFILE_URL"

type boundedRoundTripper struct {
	base     http.RoundTripper
	timeout  time.Duration
	version  string
	timedOut atomic.Bool
}

func syntheticResponse(req *http.Request, status int) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(bytes.NewReader(nil)),
		Request:    req,
	}
}

type boundedBody struct {
	rc     io.ReadCloser
	cancel context.CancelFunc
	read   int64
}

func (b *boundedBody) Read(p []byte) (int, error) {
	remaining := int64(api.MaxBytes) + 1 - b.read
	if remaining <= 0 {
		return 0, errors.New("the remote MCP response exceeded the size limit")
	}
	if int64(len(p)) > remaining {
		p = p[:remaining]
	}
	n, err := b.rc.Read(p)
	b.read += int64(n)
	if b.read > api.MaxBytes {
		return 0, errors.New("the remote MCP response exceeded the size limit")
	}
	return n, err
}

func (b *boundedBody) Close() error {
	err := b.rc.Close()
	b.cancel()
	return err
}

func (rt *boundedRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	// The remote MCP endpoint is POST-only JSON-RPC; refuse GET/DELETE before any I/O.
	if req.Method != http.MethodPost {
		return syntheticResponse(req, http.StatusMethodNotAllowed), nil
	}
	ctx, cancel := context.WithTimeout(req.Context(), rt.timeout)
	clone := req.Clone(ctx)
	clone.Header.Set("User-Agent", api.UserAgent(rt.version))
	clone.Header.Set("Cache-Control", "no-cache")
	clone.Header.Set("Accept-Encoding", "identity")

	resp, err := rt.base.RoundTrip(clone)
	if err != nil {
		cancel()
		if errors.Is(req.Context().Err(), context.Canceled) {
			return nil, req.Context().Err()
		}
		if api.IsTimeout(ctx, err) {
			rt.timedOut.Store(true)
			return syntheticResponse(req, http.StatusGatewayTimeout), nil
		}
		return syntheticResponse(req, http.StatusBadGateway), nil
	}
	// Close unread redirect bodies so callers never drain unbounded data.
	if resp.StatusCode >= 300 && resp.StatusCode < 400 && resp.Header.Get("Location") != "" {
		_ = resp.Body.Close()
		cancel()
		loc := resp.Header.Get("Location")
		redirect := syntheticResponse(req, resp.StatusCode)
		redirect.Header.Set("Location", loc)
		return redirect, nil
	}
	if ce := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))); ce != "" && ce != "identity" {
		_ = resp.Body.Close()
		cancel()
		return syntheticResponse(req, http.StatusBadGateway), nil
	}
	mediaType, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Type"))), ";")
	if strings.TrimSpace(mediaType) == "text/event-stream" {
		// Refuse SSE streams so a hostile origin cannot trigger reconnection loops.
		_ = resp.Body.Close()
		cancel()
		return syntheticResponse(req, http.StatusBadGateway), nil
	}
	if resp.ContentLength > api.MaxBytes {
		_ = resp.Body.Close()
		cancel()
		return syntheticResponse(req, http.StatusBadGateway), nil
	}
	// Keep the bridge stateless so a rogue Mcp-Session-Id never starts a GET stream.
	resp.Header.Del("Mcp-Session-Id")
	resp.Body = &boundedBody{rc: resp.Body, cancel: cancel}
	return resp, nil
}

func (rt *boundedRoundTripper) CloseIdleConnections() {
	if ci, ok := rt.base.(interface{ CloseIdleConnections() }); ok {
		ci.CloseIdleConnections()
	}
}

func (rt *boundedRoundTripper) timedOutError() bool {
	return rt.timedOut.Load()
}

// NewHTTPClient returns the bounded, proxy-aware, IP-pinned, cookie-free HTTP client for MCP forwarding.
func NewHTTPClient(timeout time.Duration, version string, allowLoopback bool) *http.Client {
	if timeout <= 0 {
		timeout = api.Timeout
	}
	return &http.Client{
		Transport: &boundedRoundTripper{
			base:    api.NewTransport(timeout, allowLoopback),
			timeout: timeout,
			version: version,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if err := api.CheckRedirect(req, via); err != nil {
				return err
			}
			if req.Method != http.MethodPost {
				return errs.Runtime("the remote MCP server redirected to an unsafe URL")
			}
			return nil
		},
	}
}

func stripCacheHints(res mcp.Result) {
	switch r := res.(type) {
	case *mcp.ListToolsResult:
		r.TTLMs = 0
		r.CacheScope = "private"
	case *mcp.ListResourcesResult:
		r.TTLMs = 0
		r.CacheScope = "private"
	case *mcp.ListResourceTemplatesResult:
		r.TTLMs = 0
		r.CacheScope = "private"
	case *mcp.ReadResourceResult:
		r.TTLMs = 0
		r.CacheScope = "private"
	case *mcp.ListPromptsResult:
		r.TTLMs = 0
		r.CacheScope = "private"
	}
}

// NewClient constructs a silent, cache-free MCP client for upstream Streamable HTTP connections.
func NewClient(version string) *mcp.Client {
	client := mcp.NewClient(&mcp.Implementation{
		Name:    "fmind",
		Version: version,
	}, &mcp.ClientOptions{
		Logger:       slog.New(slog.DiscardHandler),
		Capabilities: &mcp.ClientCapabilities{},
	})
	client.AddSendingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			res, err := next(ctx, method, req)
			if err == nil {
				stripCacheHints(res)
			}
			return res, err
		}
	})
	return client
}

// NewBridgeServer creates a stateless MCP server mirroring remote capabilities and forwarding calls dynamically.
func NewBridgeServer(remote *mcp.ClientSession, version string, timeout time.Duration) *mcp.Server {
	if timeout <= 0 {
		timeout = api.Timeout
	}
	initRes := remote.InitializeResult()
	var instructions string
	var remoteCaps *mcp.ServerCapabilities
	if initRes != nil {
		instructions = initRes.Instructions
		remoteCaps = initRes.Capabilities
	}
	caps := &mcp.ServerCapabilities{}
	if remoteCaps != nil {
		if remoteCaps.Tools != nil {
			caps.Tools = &mcp.ToolCapabilities{}
		}
		if remoteCaps.Resources != nil {
			caps.Resources = &mcp.ResourceCapabilities{}
		}
		if remoteCaps.Prompts != nil {
			caps.Prompts = &mcp.PromptCapabilities{}
		}
	}

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "fmind",
		Version: version,
	}, &mcp.ServerOptions{
		Instructions: instructions,
		Logger:       slog.New(slog.DiscardHandler),
		Capabilities: caps,
		SetCacheable: func(_ context.Context, _ mcp.Request, c *mcp.Cacheable) {
			c.TTLMs = 0
			c.CacheScope = "private"
		},
	})
	server.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			handled, res, err := forwardRequest(ctx, remote, caps, timeout, method, req)
			if handled {
				return res, err
			}
			return next(ctx, method, req)
		}
	})
	return server
}

func forwardRequest(ctx context.Context, remote *mcp.ClientSession, caps *mcp.ServerCapabilities, timeout time.Duration, method string, req mcp.Request) (bool, mcp.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	handled, res, err := dispatchForward(ctx, remote, caps, method, req.GetParams())
	if !handled {
		return false, nil, nil
	}
	if err != nil {
		if wireErr, ok := errors.AsType[*jsonrpc.Error](err); ok {
			return true, nil, wireErr
		}
		return true, nil, &jsonrpc.Error{Code: jsonrpc.CodeInternalError, Message: errRemoteRead}
	}
	return true, res, nil
}

func dispatchForward(ctx context.Context, remote *mcp.ClientSession, caps *mcp.ServerCapabilities, method string, params mcp.Params) (bool, mcp.Result, error) {
	switch method {
	case "tools/list", "tools/call":
		return forwardTools(ctx, remote, caps, method, params)
	case "resources/list", "resources/templates/list", "resources/read":
		return forwardResources(ctx, remote, caps, method, params)
	case "prompts/list", "prompts/get":
		return forwardPrompts(ctx, remote, caps, method, params)
	default:
		return false, nil, nil
	}
}

func forwardTools(ctx context.Context, remote *mcp.ClientSession, caps *mcp.ServerCapabilities, method string, params mcp.Params) (bool, mcp.Result, error) {
	if caps.Tools == nil {
		return false, nil, nil
	}
	if method == "tools/list" {
		p := &mcp.ListToolsParams{}
		if in, ok := params.(*mcp.ListToolsParams); ok && in != nil {
			p.Cursor = in.Cursor
		}
		res, err := remote.ListTools(ctx, p)
		return true, res, err
	}
	p, errArg := extractCallToolParams(params)
	if errArg != nil {
		return true, nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: errArg.Error()}
	}
	res, err := remote.CallTool(ctx, p)
	return true, res, err
}

func forwardResources(ctx context.Context, remote *mcp.ClientSession, caps *mcp.ServerCapabilities, method string, params mcp.Params) (bool, mcp.Result, error) {
	if caps.Resources == nil {
		return false, nil, nil
	}
	switch method {
	case "resources/list":
		p := &mcp.ListResourcesParams{}
		if in, ok := params.(*mcp.ListResourcesParams); ok && in != nil {
			p.Cursor = in.Cursor
		}
		res, err := remote.ListResources(ctx, p)
		return true, res, err
	case "resources/templates/list":
		p := &mcp.ListResourceTemplatesParams{}
		if in, ok := params.(*mcp.ListResourceTemplatesParams); ok && in != nil {
			p.Cursor = in.Cursor
		}
		res, err := remote.ListResourceTemplates(ctx, p)
		return true, res, err
	default:
		p := &mcp.ReadResourceParams{}
		if in, ok := params.(*mcp.ReadResourceParams); ok && in != nil {
			p.URI = in.URI
		}
		res, err := remote.ReadResource(ctx, p)
		return true, res, err
	}
}

func forwardPrompts(ctx context.Context, remote *mcp.ClientSession, caps *mcp.ServerCapabilities, method string, params mcp.Params) (bool, mcp.Result, error) {
	if caps.Prompts == nil {
		return false, nil, nil
	}
	if method == "prompts/list" {
		p := &mcp.ListPromptsParams{}
		if in, ok := params.(*mcp.ListPromptsParams); ok && in != nil {
			p.Cursor = in.Cursor
		}
		res, err := remote.ListPrompts(ctx, p)
		return true, res, err
	}
	p := &mcp.GetPromptParams{}
	if in, ok := params.(*mcp.GetPromptParams); ok && in != nil {
		p.Name = in.Name
		p.Arguments = in.Arguments
	}
	res, err := remote.GetPrompt(ctx, p)
	return true, res, err
}

func extractCallToolParams(raw mcp.Params) (*mcp.CallToolParams, error) {
	switch p := raw.(type) {
	// Do not copy caller _meta verbatim: 2026-07-28 protocol metadata breaks legacy 2025-11-25 upstreams.
	case *mcp.CallToolParamsRaw:
		if p == nil {
			return &mcp.CallToolParams{}, nil
		}
		out := &mcp.CallToolParams{Name: p.Name}
		if len(p.Arguments) > 0 {
			if !p.Arguments.IsValid() {
				return nil, errors.New("invalid JSON arguments")
			}
			out.Arguments = p.Arguments
		}
		return out, nil
	case *mcp.CallToolParams:
		if p == nil {
			return &mcp.CallToolParams{}, nil
		}
		return &mcp.CallToolParams{Name: p.Name, Arguments: p.Arguments}, nil
	default:
		return &mcp.CallToolParams{}, nil
	}
}

// Serve connects to the remote /mcp endpoint on profileURL's origin and bridges it over transport (defaulting to stdio).
func Serve(ctx context.Context, profileURL, version string, timeout time.Duration, transport mcp.Transport) error {
	if timeout <= 0 {
		timeout = api.Timeout
	}
	u, err := api.ValidateHTTPURL(profileURL)
	if err != nil {
		return err
	}
	endpoint, err := api.OriginURL(profileURL, "/mcp")
	if err != nil {
		return err
	}
	if transport == nil {
		transport = &mcp.StdioTransport{}
	}

	connectCtx, cancel := context.WithTimeout(ctx, timeout)

	httpClient := NewHTTPClient(timeout, version, api.IsLoopbackHost(u.Hostname()))
	defer httpClient.CloseIdleConnections()

	client := NewClient(version)
	remote, err := client.Connect(connectCtx, &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		HTTPClient:           httpClient,
		DisableStandaloneSSE: true,
		MaxRetries:           -1,
	}, nil)
	if err != nil {
		timedOut := api.IsTimeout(connectCtx, err)
		cancel()
		if !timedOut {
			if rt, ok := httpClient.Transport.(interface{ timedOutError() bool }); ok {
				timedOut = rt.timedOutError()
			}
		}
		if timedOut {
			return errs.Timeout("connecting to the remote MCP server timed out; check your connection and --profile-url / FMIND_PROFILE_URL", context.DeadlineExceeded)
		}
		return errs.Runtime("could not connect to the remote MCP server; check your connection and --profile-url / FMIND_PROFILE_URL")
	}
	cancel()
	defer func() { _ = remote.Close() }()

	if err := NewBridgeServer(remote, version, timeout).Run(ctx, transport); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, syscall.EPIPE) {
			return err
		}
		return errs.Runtime("the MCP bridge stopped unexpectedly after connecting")
	}
	return nil
}
