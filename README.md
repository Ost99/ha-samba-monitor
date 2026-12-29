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

## Inspect Samba locally

Run `./samba-monitor --once` on a Linux host where your account can run
`/usr/bin/smbstatus --json`. This prints one JSON observation containing
usernames, client addresses, share names and file paths. Keep the output private.
An smbstatus failure, timeout or invalid response exits nonzero without a snapshot.

The agent samples established TCP connections on local port 445 twice, at least
one second apart. `traffic.total` reports received and acknowledged bytes per
second. Check `unmeasured_sockets` before interpreting zero rates. If socket
diagnostics fail, the Samba snapshot has `"traffic": null` and the command
reports the error on stderr and exits nonzero.

To verify kernel counters on Linux, run
`TEST_SOCK_DIAG=1 go test -count=1 ./internal/traffic` with IPv4 and IPv6
loopback available. This test creates temporary local TCP connections.

The collector targets Samba 4.22.11. Continuous monitoring, MQTT and Home
Assistant support are still planned.
