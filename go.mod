module github.com/fmind/cli/v8

go 1.27

require (
	github.com/fmind/go-claims v0.6.0
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/urfave/cli/v3 v3.16.3
	github.com/yuin/goldmark v1.8.8
	golang.org/x/term v0.49.0
)

require (
	github.com/google/jsonschema-go v0.4.4 // indirect
	github.com/segmentio/asm v1.2.1 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/oauth2 v0.38.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/telemetry v0.0.0-20261209163622-71384a4e5764 // indirect
	golang.org/x/time v0.16.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
	golang.org/x/vuln v1.11.0 // indirect
)

tool (
	github.com/fmind/go-claims/cmd/go-claims
	golang.org/x/vuln/cmd/govulncheck
)

ignore (
	claims
	dist
	docs
	tmp
)
