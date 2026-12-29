# HA Samba Monitor

A read-only Linux agent for inspecting Samba activity before manual maintenance.
Idle connections and quiet backups can look alike. This tool cannot establish
that a reboot is safe.

## Development

Use Go 1.24 or newer. Build with `go build ./cmd/samba-monitor` and run
`./samba-monitor --version`. Set a build version with `-ldflags="-X main.version=1.0.0"`.

Format with `gofmt -w .`. Before pushing, check that `gofmt -l .` prints nothing and run

```sh
go vet ./...
go test ./...
go test -race ./...
go build ./...
GOOS=linux GOARCH=arm64 go build ./...
```

See [architecture](docs/architecture.md) and the [development plan](plan.md).
