# cmd/

## Responsibility

Executable entry points. Currently only `cmd/skinapi/`, the `skinapi` server binary.

## Design

Standard Go `cmd/<binary>/main.go` layout. See [cmd/skinapi/codemap.md](skinapi/codemap.md).

## Flow

No code lives directly in `cmd/`; `cmd/skinapi/main.go` wires config, service, disk cache and HTTP server.

## Integration

Built by `Dockerfile` (`go build ./cmd/skinapi`) and run directly with `go run ./cmd/skinapi`.
