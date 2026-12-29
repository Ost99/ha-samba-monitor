# HA Samba Monitor

A read-only Linux agent for inspecting Samba activity before manual maintenance.
Idle connections and quiet backups can look alike. This tool cannot establish
that a reboot is safe.

## Installation

- On the Samba server, follow the [Debian service guide](docs/installation.md)
  for amd64 or arm64. The package includes `man samba-monitor`.
- In Home Assistant, configure [MQTT discovery](docs/mqtt.md) and optionally
  install the [dashboard card via HACS](docs/card.md).

## Development

Use Go 1.24 or newer. By default Go downloads the patched toolchain pinned in
`go.mod` when needed. Build with `go build ./cmd/samba-monitor` and run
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

## Watch activity

Run `./samba-monitor --watch` to emit one JSON object per line until Ctrl+C.
The server ID defaults to the hostname. Use a distinct ID on each server.
This example shows the default timing and threshold settings.

```sh
./samba-monitor --watch --server-id example --interval 5s --recent-window 5m --threshold 4096
```

Both modes add a `monitor` object. Check `monitor.health` before interpreting
counts. `monitor.server` and `monitor.sessions` show activity, open handles
and write-capable handles. The threshold is the combined incoming and
acknowledged outgoing rate in bytes per second. Raw rates remain in `traffic`.

Watch mode establishes a baseline on its first poll. Open files are visible
immediately. History lives in memory and starts fresh on each invocation.
Watch mode reports collector failures on stderr and retries on the next poll.
A failed Samba collection omits the raw Samba fields and sets
`monitor.sessions` to null. A failed TCP collection sets `traffic` to null.

The collector targets Samba 4.22.11. In watch and MQTT modes the agent
continues checking TCP every five seconds. When both collectors confirm an
empty server, it runs Samba once per minute (`--idle-samba-interval`).
A socket appearing or disappearing, or failed TCP sampling, triggers Samba
collection on that poll. Short connections between polls can be missed.

## Publish to Home Assistant

Use `--mqtt-broker` as a separate continuous mode. See the
[Mosquitto setup and entity reference](docs/mqtt.md) for TLS, credentials,
discovery, backup indicators and privacy settings. Local JSON modes work
without a broker.

## Mark backup activity

Set `--backup-share` to the SMB share name, without a server or path.
Repeat it for additional dedicated shares. Matching ignores case.

```sh
./samba-monitor --watch --backup-share veeam-backup --backup-recent-window 30m |
  jq --unbuffered '.monitor.server | {state, backup}'
```

Ordinary handles and significant TCP traffic use `--recent-window` (default
5 minutes). Only handles matched to configured backup shares refresh
`--backup-recent-window` (default 30 minutes). Both durations must be positive.
A connected session stays recently active while either of its windows is open,
provided its measurements are complete and there is no current activity.

The optional `backup` object appears in server and session status in both
modes. Its state is independent of bandwidth.

| State | Observation |
|---|---|
| active | At least one handle matches the backup share, including read-only handles. |
| possible | The available share or session matches are ambiguous. |
| recent | Matching handles disappeared within the backup window (default 30 minutes). |
| none | No current or recent match was observed. |
| unknown | Samba collection failed during watch mode. |

In watch mode, `first_seen` and `last_seen` bound the observed activity.
Short gaps within the window can group separate jobs. A directory handle
can keep the marker active. Samba alone cannot confirm Veeam start times,
completion or success. A share connection alone does not trigger the marker.

### Previous backup activity

After the backup window expires, watch mode keeps the last observed period
in `.monitor.server.backup.previous`. The same field appears per session.
It is null until the first period expires. View it alongside current status
with the existing watch command and this filter.

```sh
jq --unbuffered '.monitor.server.backup | {state, first_seen, last_seen, previous}'
```

Within `previous`, `first_seen` and `last_seen` are the first and last matching
polls. `duration_seconds` excludes the trailing recent window and is zero for
a single matching poll. `age_seconds` measures time since the last match
and updates each poll. The previous period remains visible during a new one
until that period expires. Server history survives client disconnects.
Session history ends on disconnect. Restarting the agent clears both.

## Optional dashboard card

The [dashboard card guide](docs/card.md) covers building and installing the
single JavaScript module, mapping MQTT entities and enabling optional
mini-graph-card bandwidth history.

## Release builds

After `npm --prefix card ci`, run `scripts/build-card.sh` and then
`scripts/build-release.sh v0.0.0-test` on Linux with Go, Node.js 24 and dpkg.
The scripts build and check the card, Linux archives, Debian packages and
SHA-256 checksums under `release/v0.0.0-test/`. Pull requests build test
assets without publishing.

Pushing a tag like `v1.2.3` creates a GitHub release. A tag like
`v1.2.3-rc.1` creates a prerelease with Debian version `1.2.3~rc.1`.
Publishing a release manually with the same tag format also triggers packaging.
The workflow refuses to overwrite a partial set of existing assets.
