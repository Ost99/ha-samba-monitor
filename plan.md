# HA Samba Monitor — Development Plan

## 1. Project objective

Develop a lightweight, read-only Samba monitoring solution for Home Assistant.

The primary use case is to allow a server administrator to determine whether SMB clients are performing file transfers or backup operations before manually shutting down or rebooting a server.

A particularly important use case is monitoring long-running Veeam backup operations over SMB, including operations that temporarily generate little or no network traffic.

The application must provide sufficient information for the administrator to make an informed maintenance decision. It must not perform maintenance actions itself or guarantee that a reboot is safe.

## 2. Scope

### In scope

- Connected SMB users.
- Connected SMB sessions and clients.
- Connected shares per session.
- Open files and file handles.
- File access modes.
- Session and file handle duration.
- Incoming and outgoing SMB traffic.
- Traffic attribution to sessions and users where technically possible.
- Time since last observed activity.
- Identification of idle connections.
- MQTT publishing.
- Home Assistant MQTT Discovery.
- Custom Home Assistant dashboard card.
- Monitoring of multiple Samba servers.
- Linux systemd deployment.
- Automated builds and releases.

### Out of scope

- Rebooting or shutting down servers.
- Disconnecting SMB clients.
- Closing file handles.
- Managing Samba users or permissions.
- Modifying Samba configuration.
- Modifying firewall configuration.
- Proxmox integration.
- Veeam API integration.
- Packet capture or SMB protocol inspection.
- Custom Samba VFS modules.
- Automated maintenance decisions.
- Native Python-based Home Assistant integration.

## 3. Technology stack

| Component | Technology |
|---|---|
| Agent | Go |
| Operating system | Linux |
| Initial target | Debian 13 |
| Initial Samba version | 4.22.11 |
| Samba collector | smbstatus JSON |
| Network collector | NETLINK_SOCK_DIAG |
| MQTT client | Eclipse Paho or equivalent |
| Configuration | TOML |
| Logging | Go log/slog |
| Service management | systemd |
| Home Assistant integration | MQTT Discovery |
| Dashboard card | TypeScript and Lit |
| CI/CD | GitHub Actions |
| Target architectures | amd64, arm64 |
| Distribution | Binary archives and Debian packages |
| Proposed license | MIT |

Prefer Go standard library functionality where practical. Minimize third-party dependencies.

The agent must not require Python, Node.js, Docker or a Go runtime on the monitored server.

## 4. Architecture

The project consists of two independently deployable components:

1. A Go monitoring agent running on the Samba server.
2. An optional custom Home Assistant dashboard card.

The agent collects information locally and publishes normalized monitoring data through MQTT.

Home Assistant consumes standard MQTT entities through MQTT Discovery. The custom dashboard card presents detailed session and file information.

The agent must remain independent of Home Assistant-specific presentation logic.

### Data flow

```text
smbstatus --json ──┐
                   ├── Monitoring engine
TCP socket stats ──┘          │
                              │
                         MQTT broker
                              │
                       Home Assistant
                         │         │
                      Sensors   Dashboard
```

## 5. Repository structure

```text
ha-samba-monitor/
├── cmd/
│   └── samba-monitor/
│       └── main.go
├── internal/
│   ├── samba/
│   ├── traffic/
│   ├── monitor/
│   ├── model/
│   ├── mqtt/
│   ├── discovery/
│   └── config/
├── card/
├── deploy/
│   ├── samba-monitor.service
│   └── config.example.toml
├── testdata/
│   └── samba/
├── docs/
│   ├── architecture.md
│   ├── installation.md
│   ├── configuration.md
│   ├── mqtt.md
│   └── troubleshooting.md
├── .github/
│   └── workflows/
├── AGENTS.md
├── CLAUDE.md
├── PLAN.md
├── README.md
├── LICENSE
├── go.mod
└── .gitignore
```

Adjust the structure when justified, but avoid unnecessary abstraction and premature package proliferation.

## 6. Phase 0 — Repository initialization

Status — Implemented. See README.md for local checks.

### Tasks

- Initialize the Go module.
- Create the initial repository structure.
- Establish formatting, linting and testing conventions.
- Create README.md.
- Create AGENTS.md and CLAUDE.md.
- Document architectural decisions.
- Add GitHub Actions for basic Go validation.
- Establish version information for the executable.
- Add sanitized Samba JSON fixtures.

### Acceptance criteria

- Repository builds successfully.
- All tests pass.
- CI validates formatting, compilation and tests.
- No credentials or identifiable production backup filenames are committed.
- No unnecessary dependencies are introduced.

## 7. Phase 1 — Samba collector

Status — Implemented against synthetic fixtures. Live Samba validation remains pending.

Outstanding Phase 1 checks on the target server with Samba 4.22.11
- Run `samba-monitor --once` with no clients, an idle client and an active backup.
- Compare sessions, channel endpoints, shares, individual handles, access modes
  and timestamps locally against `smbstatus --json`. Check that a quiet backup
  still shows open handles and ambiguous matches remain explicit.
- Record pass/fail observations only. Keep real command output private.

### Objective

Collect and normalize Samba sessions, shares and open file handles.

### Data source

```bash
smbstatus --json
```

Execute the command directly using Go's os/exec package. Do not invoke a shell.

Implement command timeouts, output validation and error handling.

### Samba JSON structure

The initial supported schema is based on Samba 4.22.11 on Debian 13.

Top-level fields:

```text
timestamp
version
smb_conf
sessions
tcons
open_files
```

These collections are JSON objects keyed by identifiers or paths, rather than arrays.

### Session fields

Collect:

- Session ID.
- Complete server ID.
- PID.
- UID and GID.
- Authenticated username.
- Group name.
- Session creation time.
- Authentication time, if useful.
- Remote machine.
- Client GUID.
- SMB dialect.
- Encryption and signing status.
- TCP channels.
- Local and remote TCP endpoints.

Do not assume that remote_machine contains the original client IP. Clients behind a NAT or Tailscale subnet router may share the same visible address.

### Share connection fields

Collect:

- Tree connection ID.
- Session ID.
- Complete server ID.
- Share name.
- Client machine.
- Connection timestamp.
- Encryption and signing status.

Associate tree connections with sessions using session_id.

### Open file fields

Collect:

- Service path.
- Relative filename.
- File identifier.
- Number of pending deletes.
- Individual open handles.
- UID.
- Complete server ID.
- Share file ID.
- Opening timestamp.
- Access mask.
- Share mode.
- Caching and oplock information where useful.

A single file may have multiple open handles. Preserve individual handles.

### Access mode classification

Determine file access using access_mask:

- READ_DATA.
- WRITE_DATA.
- APPEND_DATA.

Do not use sharemode to determine whether a file is open for reading or writing.

Classify handles as:

- Read only.
- Write only.
- Read/write.
- Metadata or other access.
- Unknown.

### Correlation rules

Use the complete server_id and UID when associating file handles with sessions.

Associate files with shares using available service path and connection information.

Do not assume that a PID uniquely identifies a session or that a service path uniquely identifies a share.

If multiple possible associations exist, preserve the ambiguity rather than assigning an arbitrary user, session or share.

### Timestamp handling

Samba may return timestamps in different formats, including:

```text
2026-12-29T13:08:55.370350+0100
2026-12-29T02:06:20.179529+01:00
```

Some unused expiration timestamps may contain years beyond Go's supported standard JSON time format.

Parse only required timestamps. Unknown or irrelevant fields must not cause collection failure.

### Acceptance criteria

- Successfully parse the supplied Samba 4.22 JSON schema.
- Correctly associate users, sessions, shares and file handles.
- Handle empty collections.
- Handle multiple users and shares.
- Handle multiple opens of the same file.
- Handle SMB multichannel.
- Handle missing optional fields.
- Ignore unknown fields.
- Report malformed JSON and command failures.
- Never represent collection failure as zero connected users.

## 8. Phase 2 — TCP traffic collector

Status — Implemented for established connections on local TCP port 445.
IPv4 and IPv6 loopback tests verified byte deltas. Target-host verification
during a sustained SMB transfer and live session attribution remain pending.

### Objective

Collect SMB traffic statistics without modifying Samba, firewall rules or network configuration.

### Preliminary verification

Before implementing the production collector, verify available kernel counters using:

```bash
sudo ss -tinp '( sport = :445 )'
```

Expected counters include:

```text
bytes_sent
bytes_acked
bytes_received
```

Target verification with Linux 6.19.6+deb13-amd64 and iproute2 6.15.0
confirmed all three counters plus bytes_retrans and unacked segments.
One ten-second observation showed no byte progression despite outstanding
data. Zero throughput alone cannot establish inactivity.

### Production implementation

Prefer Linux NETLINK_SOCK_DIAG with TCP_INFO.

Evaluate suitable existing Go libraries before implementing low-level netlink handling.

Avoid parsing ss text output in the production implementation unless direct socket diagnostics prove impractical.

Collect:

- Local IP address.
- Local TCP port.
- Remote IP address.
- Remote TCP port.
- Socket identity or cookie where available.
- TCP connection state.
- Cumulative received bytes.
- Cumulative transmitted bytes.
- Sampling timestamp.

Initially monitor TCP port 445. Support additional configured SMB ports if needed.

### Traffic calculation

Calculate transfer rates using differences between successive cumulative counters divided by actual elapsed sampling time.

Use monotonic elapsed time for rate calculations.

Handle:

- New sockets.
- Closed sockets.
- Reused endpoints.
- Counter resets.
- Missing TCP_INFO fields.
- IPv4 and IPv6.
- SMB multichannel.
- Delayed polling.

The first sample establishes a baseline. Do not report existing cumulative traffic as new traffic.

### Session correlation

Match socket endpoints against Samba session channels using:

```text
local IP
local port
remote IP
remote port
```

Do not correlate exclusively by client IP.

Example:

```text
Local:  10.10.0.20:445
Remote: 10.10.0.10:64574
```

This allows sessions behind the same Tailscale subnet router or NAT gateway to be distinguished.

### Attribution limitations

A TCP connection may carry multiple SMB sessions.

A session may contain multiple share connections.

Consequently:

- Aggregate server traffic using unique sockets.
- Aggregate session traffic only where attribution is unambiguous.
- Aggregate user traffic only where attribution is unambiguous.
- Do not duplicate shared socket traffic across users.
- Do not claim exact per-share bandwidth when multiple shares use the same connection.
- Expose unattributed or shared traffic separately.

TCP counters represent transport-level traffic, not exact file payload sizes.

### Acceptance criteria

- Calculate incoming and outgoing SMB traffic.
- Distinguish clients sharing the same IP address.
- Aggregate multichannel traffic correctly.
- Avoid double-counting.
- Handle unavailable counters gracefully.
- Require no firewall changes.
- Require no packet capture.

## 9. Phase 3 — Monitoring engine

Status — Implemented in `--once` and `--watch`. The interval, recent windows,
threshold and server ID are configurable via CLI flags. Live validation of
watch mode during backup pauses remains pending alongside the Phase 1 and 2
target-host checks.

### Objective

Combine Samba and TCP observations into a consistent monitoring snapshot.

### Monitoring interval

Default: 5 seconds.

The interval must be configurable.

Do not allow overlapping collection cycles to accumulate.

### Session activity indicators

Maintain independent indicators for:

- Connected session.
- Open file handles.
- Open write-capable handles.
- Current network activity.
- Recent network activity.
- Last observed traffic.
- Last observed open-file activity.
- Session duration.
- File handle duration.

### Activity classification

Suggested states:

| State | Meaning |
|---|---|
| Transferring | Significant traffic currently observed |
| Files open | One or more file handles remain open |
| Recently active | Activity observed within configured inactivity period |
| Idle | Connected without open files or recent significant traffic |
| Disconnected | No connected session |
| Unknown | Required monitoring information unavailable |

Keep underlying indicators available independently of the displayed state.

An open file does not prove that data is currently being transferred.

A lack of open files does not prove that a backup job has finished.

### Default activity settings

- Polling interval: 5 seconds.
- General activity window: 5 minutes.
- Configured backup share activity window: 30 minutes.
- Significant traffic threshold: 4 KiB/s, configurable.
- Open file handles: always visible regardless of traffic.
- Open write handles: prominently indicated.

The traffic threshold is a provisional display heuristic and must be configurable. It must not suppress raw traffic measurements or open-file information.

### Veeam support

Veeam must not require a dedicated integration.

The general monitoring functionality must detect open files regardless of filename or extension.

The Phase 3 agent accepts repeatable `--backup-share` flags and reports backup activity separately in server and session status. Highlight this marker in the Phase 5 dashboard. Live validation with Veeam is pending.

Veeam files may include:

```text
.vbk
.vib
.vrb
.vbm
.temp
```

Do not restrict backup activity detection to these extensions.

Read-only handles on backup files are relevant because Veeam may be performing verification, retention or backup chain processing.

### Monitoring health

Expose:

- Last successful Samba collection.
- Last successful traffic collection.
- Last successful complete snapshot.
- Collector error state.
- Data age.
- Agent version.
- Samba version.

If collection fails, mark affected information as stale or unavailable.

Never replace a failed collection with a successful-looking empty snapshot.

### Acceptance criteria

- Open files remain visible when bandwidth is zero.
- Temporary inactivity does not immediately classify a session as idle.
- Monitoring failures are clearly distinguishable from inactivity.
- Multiple servers and sessions remain independently identifiable.
- The monitoring engine exposes observations, not a safe-to-reboot guarantee.

## 10. Phase 4 — MQTT and Home Assistant

Status — Adaptive polling, MQTT publishing and discovery payloads implemented.
Local Mosquitto tests covered authentication, TLS trust, broker restart,
retained discovery and offline reporting.

Live Home Assistant validation

- [x] Discover all 24 entities.
- [x] Mark entities unavailable on agent shutdown and restore them on restart.
- [x] Update entities during an active file transfer.
- [x] Reconnect after a broker restart without restarting the agent.
- [ ] During a Veeam run, verify backup status transitions from active to
  recent to none and confirm that previous backup timestamps and duration
  appear after the backup window expires.

Target-server MQTT traffic measurements and recorder impact remain pending.
See [MQTT setup](docs/mqtt.md).

### Objective

Expose monitoring data through standard MQTT and Home Assistant MQTT Discovery.

### Adaptive polling and change-based publishing

Phase 4 will separate collection from publication. Keep cycles sequential and
use monotonic elapsed time for scheduling. Make these defaults configurable.

| Operation | Default timing |
|---|---|
| TCP socket collection | Every 5 seconds, including when idle |
| Samba collection with SMB connections | Every 5 seconds |
| Samba collection with no SMB connections | Every 60 seconds |
| Activity, backup, availability and health changes | Publish immediately upon detection |
| Bandwidth during transfers | Every 5 seconds, including a final update when traffic stops |
| Unchanged summary and health heartbeat | Every 60 seconds |
| Session and file details | On change and when restoring fresh state after reconnect |

Collect Samba at startup and in the same cycle as a connection appears or the
last socket disappears. Enter slow polling only when both collectors confirm
no connections and Samba reports no open handles. If TCP monitoring is
disabled, fails or returns an incomplete socket list, use normal Samba polling.
Retry failed Samba collections at the normal interval.

Keep evaluating activity windows every cycle. Preserve the actual time of the
last successful Samba collection when skipping a poll. A heartbeat must not
refresh stale observations. Publish timestamps so elapsed durations can be
calculated locally without rewriting detailed attributes every five seconds.
Allow for the heartbeat interval and scheduling delays in entity expiration.

Connections that open and close between TCP samples can be missed, including
short scanner uploads. The longer idle interval targets about 92% fewer
Samba invocations during sustained inactivity. Measure total agent CPU and
MQTT traffic separately.

### MQTT requirements

- Configurable broker address.
- Authentication.
- TLS support with certificate verification.
- Automatic reconnection.
- Bounded retry and backoff.
- Last Will and Testament.
- Stable client ID.
- Configurable topic prefix.
- Graceful shutdown.
- No command or control subscriptions.

The application is a monitoring publisher, not a remote administration service.

### Topic structure

Proposed:

```text
samba-monitor/<server-id>/availability
samba-monitor/<server-id>/state
samba-monitor/<server-id>/sessions
samba-monitor/<server-id>/health
```

Home Assistant discovery:

```text
homeassistant/sensor/<server-id>/<entity>/config
homeassistant/binary_sensor/<server-id>/<entity>/config
```

Support a configurable Home Assistant discovery prefix.

### Home Assistant entities

Create a device representing each monitored Samba server.

Suggested entities:

```text
sensor.<server>_smb_connected_users
sensor.<server>_smb_connected_sessions
sensor.<server>_smb_connected_shares
sensor.<server>_smb_active_sessions
sensor.<server>_smb_open_files
sensor.<server>_smb_open_handles
sensor.<server>_smb_open_write_handles
sensor.<server>_smb_incoming_rate
sensor.<server>_smb_outgoing_rate
sensor.<server>_smb_last_activity
sensor.<server>_smb_idle_duration
sensor.<server>_smb_sessions
sensor.<server>_smb_monitor_health

binary_sensor.<server>_smb_activity
binary_sensor.<server>_smb_files_open
binary_sensor.<server>_smb_write_handles_open
```

Do not create a reboot button or a reboot-ready binary sensor.

### Entity design

- Use stable unique IDs.
- Use appropriate Home Assistant device classes.
- Use measurement state classes for instantaneous rates.
- Use timestamp device classes where applicable.
- Group entities under the same device.
- Publish discovery configurations as retained messages.
- Ensure stale telemetry cannot appear current after reconnection or restart.
- Use availability and expiration mechanisms appropriately.

### Dynamic session data

Do not create permanent entities for every user, file or session.

Publish detailed session information through a structured MQTT payload exposed to Home Assistant as entity attributes.

Keep entity state values within Home Assistant state length limits.

Avoid unnecessary repeated publication of unchanged attributes.

Document the impact of recording detailed file and session attributes in the Home Assistant database. Provide configuration options for excluding sensitive filenames or limiting detailed payloads.

### Acceptance criteria

- Home Assistant automatically discovers the monitored server.
- Core monitoring works without the custom dashboard card.
- Multiple agents do not overwrite each other's entities.
- Agent disconnection makes affected entities unavailable.
- MQTT reconnection restores publishing.
- Tests with a controlled clock verify idle polling, immediate collection on
  connection changes, collector failure fallback and independent window expiry.
- Verify that unchanged idle state produces only the periodic heartbeat and
  summary, while detected changes publish without waiting for the heartbeat.
- No MQTT message can trigger a server management action.

## 11. Phase 5 — Home Assistant dashboard card

Status — Implemented for manual installation. Chromium tests cover synthetic
Home Assistant states and optional mini-graph-card history. Live dashboard
validation and a later HACS distribution decision remain pending. See the
[card guide](docs/card.md).

### Objective

Provide a compact dashboard optimized for manual maintenance decisions.

### Server overview

Display:

- Server name.
- Monitoring availability.
- Last update.
- Connected users.
- Active sessions.
- Open files.
- Open write handles.
- Incoming and outgoing bandwidth.
- Time since last observed activity.

### Session details

Display a dynamic list of sessions with:

- Authenticated username.
- Visible client IP address.
- Connected shares.
- Session duration.
- Incoming and outgoing bandwidth, if attributable.
- Current activity indicators.
- Last observed activity.
- Open file count.

### File details

Allow expansion of each session or share to show:

- Relative filename.
- Access mode.
- Opening time.
- Duration.
- Backup share designation, if configured.

### Presentation requirements

- Distinguish active transfers from open but inactive files.
- Highlight open write handles.
- Highlight open files on configured backup shares.
- Clearly indicate stale or unavailable data.
- Show unknown or ambiguous traffic attribution.
- Support Home Assistant light and dark themes.
- Support desktop and mobile layouts.
- Avoid presenting idle status as a guarantee that maintenance is safe.
- Provide no server control buttons.

### Installation

Initially support manual installation as a Home Assistant dashboard resource.

Evaluate HACS frontend distribution after the card is functional.

The card must be optional.

### Acceptance criteria

- Works with standard MQTT entities from the agent.
- Handles empty, active and unavailable states.
- Supports multiple monitored servers.
- Correctly renders dynamic sessions and files.
- Requires no additional Home Assistant backend integration.

## 12. Phase 6 — Configuration and deployment

### Example configuration

```toml
[server]
id = "edda"
name = "Edda"

[monitor]
interval = "5s"
idle_samba_interval = "60s"
command_timeout = "4s"
recent_activity_window = "5m"
backup_recent_activity_window = "30m"
traffic_threshold_bytes_per_second = 4096

[samba]
command = "/usr/bin/smbstatus"
backup_shares = ["veeam-backup"]

[traffic]
enabled = true
ports = [445]

[mqtt]
heartbeat_interval = "60s"
broker = "tcp://mqtt.example.net:1883"
username = "samba-monitor"
password_file = "/etc/samba-monitor/mqtt-password"
topic_prefix = "samba-monitor"
discovery_prefix = "homeassistant"

[logging]
level = "info"
format = "text"
```

This configuration is illustrative. Finalize names and defaults during implementation.

### Installation layout

```text
/usr/local/bin/samba-monitor
/etc/samba-monitor/config.toml
/etc/samba-monitor/mqtt-password
/etc/systemd/system/samba-monitor.service
```

Debian packages may use distribution-appropriate paths.

### Privileges

Determine the minimum permissions required to execute smbstatus and obtain TCP socket statistics.

Do not assume that an unprivileged account can access all required Samba information.

Evaluate a dedicated service account or narrowly scoped privileged execution.

If root execution is required for the initial release, document the reason and apply compatible systemd hardening.

Do not grant unnecessary Linux capabilities.

### Systemd requirements

- Automatic startup.
- Restart on unexpected failure.
- Graceful shutdown.
- Journald logging.
- Appropriate restart limits.
- Read-only filesystem restrictions where compatible.
- No unnecessary access to backup file contents.
- No unnecessary writable directories.
- No privilege escalation where compatible with the selected collection mechanism.

### Command-line interface

Provide:

```bash
samba-monitor --config /etc/samba-monitor/config.toml
samba-monitor --version
samba-monitor --check-config
samba-monitor --once
```

The once mode should collect and display a normalized snapshot without requiring an MQTT broker.

### Acceptance criteria

- Agent can be installed on Debian 13.
- Agent runs under systemd.
- Installation requires no Samba restart.
- Installation does not modify Samba configuration.
- Configuration errors are clearly reported.
- Service survives MQTT broker outages.
- Uninstallation does not affect Samba.

## 13. Phase 7 — Testing and release

### Unit tests

Cover:

- Samba JSON parsing.
- Timestamp parsing.
- Session correlation.
- Share correlation.
- File handle correlation.
- Access mode classification.
- TCP endpoint parsing.
- TCP counter deltas.
- Counter resets.
- Socket reuse.
- Multichannel aggregation.
- Ambiguous traffic attribution.
- Activity classification.
- MQTT topic generation.
- Discovery payload generation.
- Configuration validation.
- Stale data handling.

### Integration tests

Use sanitized fixtures and controlled test environments.

Test scenarios:

1. No connected SMB clients.
2. Connected but idle client.
3. Active upload.
4. Active download.
5. Veeam backup with open read/write temporary file.
6. Veeam backup with open read-only backup file.
7. Backup with temporarily zero traffic.
8. Multiple users behind one NAT gateway.
9. Multiple shares on one session.
10. Multiple sessions sharing a socket.
11. SMB multichannel.
12. Samba collector failure.
13. Traffic collector failure.
14. MQTT broker outage.
15. Agent restart.
16. Multiple monitored servers.
17. IPv6 connections.

### CI/CD

Run:

```bash
gofmt
go vet ./...
go test ./...
go test -race ./...
go build ./...
```

Add appropriate linting and security scanning.

Build Linux amd64 and arm64 binaries.

Use versioned GitHub releases and publish checksums.

Add Debian packages after standalone binary deployment is verified.

### Performance testing

Measure:

- Agent memory consumption.
- Agent CPU consumption.
- Samba collection execution time.
- TCP collection execution time.
- MQTT payload size.
- Home Assistant recorder impact.
- Behaviour with large numbers of open files.

Avoid claiming performance characteristics before measurement.

## 14. Security and privacy requirements

- Never modify Samba state.
- Never read backup file contents.
- Never publish credentials.
- Never include credentials in logs.
- Never execute commands received over MQTT.
- Validate all configuration values.
- Use bounded command execution.
- Treat Samba JSON as untrusted input.
- Support MQTT TLS.
- Document broker ACL recommendations.
- Support restricting publication of filenames.
- Avoid committing real usernames, IP addresses and backup filenames to public test fixtures.
- Do not introduce remote administration endpoints.

## 15. Implementation rules for Codex

- Implement one phase at a time.
- Keep changes small and reviewable.
- Write tests alongside implementation.
- Do not implement speculative features.
- Prefer simple, maintainable solutions.
- Avoid unnecessary interfaces and abstractions.
- Document material architectural decisions.
- Update PLAN.md as phases are completed.
- Update documentation when behaviour changes.
- Do not silently ignore collector errors.
- Do not fabricate monitoring data.
- Do not claim exact per-share traffic attribution when unavailable.
- Do not add server management functionality.
- Ask before making material architectural changes.
- Do not introduce additional privileges without documenting why.
- Do not push changes or publish releases without appropriate authorization.

Use Conventional Commits.

Use short-lived feature branches for substantial changes.

## 16. Definition of MVP

The MVP is complete when:

- A Go binary runs on Debian 13.
- Samba sessions, users, shares and open files are collected correctly.
- Open file access modes and durations are displayed.
- SMB network traffic is measured and attributed where possible.
- Monitoring data is published through MQTT.
- Home Assistant automatically discovers the server.
- An administrator can distinguish idle sessions, open files and active transfers.
- Stale monitoring information is clearly identified.
- No changes to Samba configuration are required.
- No server management functionality exists.

The custom dashboard card, Debian packaging and HACS distribution are not prerequisites for the initial MVP.

## 17. Outstanding decisions

Resolve these during the relevant development phase:

- Netlink implementation resolved in Phase 2. See docs/architecture.md.
- Minimum required Linux privileges.
- MQTT client library selection.
- Configuration parser dependency.
- Detailed MQTT payload schema.
- Home Assistant recorder handling.
- Maximum detailed snapshot size.
- Minimum supported Samba version beyond 4.22.
- Debian packaging strategy.
- HACS distribution strategy.
- Final project license.

## 18. Initial execution order

Codex should begin with Phase 0 and Phase 1 only.

Use sanitized fixtures based on the observed Samba 4.22.11 JSON output.

Implement and test the Samba collector before introducing MQTT, network accounting or frontend code.

Once Phase 1 is complete, summarize the implementation, test results, limitations and any outstanding architectural decisions before proceeding to Phase 2.

