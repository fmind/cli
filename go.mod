module github.com/fmind/cli/v6

go 1.27

require (
	github.com/fmind/go-claims v0.2.4
	github.com/google/go-cmp v0.7.0
	github.com/modelcontextprotocol/go-sdk v1.9.1
	github.com/urfave/cli/v3 v3.16.2
	github.com/yuin/goldmark v1.8.8
	golang.org/x/term v0.49.0
)

require (
	github.com/google/jsonschema-go v0.4.4 // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/time v0.15.0 // indirect
)

tool github.com/fmind/go-claims/cmd/go-claims

ignore (
	claims
	dist
	docs
	tmp
)
