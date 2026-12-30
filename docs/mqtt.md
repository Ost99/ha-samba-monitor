# MQTT and Home Assistant

Run one agent per Samba server. Use the address of the Mosquitto listener
reachable from that server. Home Assistant's [MQTT integration](https://www.home-assistant.io/integrations/mqtt/)
must use the same broker and discovery prefix.

## Start publishing

Create a password file outside the repository, readable only by the service
account (mode 0600). It contains the password alone. The agent strips trailing
line breaks. Substitute your broker, account and SMB share name in this example.

```sh
./samba-monitor --mqtt-broker ssl://broker.example.net:8883 \
  --mqtt-username samba-monitor \
  --mqtt-password-file /etc/samba-monitor/mqtt-password \
  --server-id example --backup-share veeam-backup
```

Use `--mqtt-ca-file /path/to/ca.pem` for a private certificate authority.
TLS verifies the broker name and certificate chain. The system trust store is
used by default. An explicit `tcp://broker.example.net:1883` selects plaintext
transport, exposing credentials and telemetry to network observers. Prefer TLS.
Never embed credentials in the broker URL. Omit both account flags for an
anonymous test listener.

The server ID defaults to the hostname. Choose a stable, unique ID using
letters, digits, underscores and hyphens. Duplicate IDs can disconnect one
another and overwrite device state. No broker connection is made in
`--watch` or `--once` mode. Use Ctrl+C or SIGTERM to stop publishing.

## Check discovery

Look for the **Samba example** device in the MQTT integration. With the
default prefixes, inspect `samba-monitor/example/#` in the MQTT listener.
Discovery configurations use
`homeassistant/<component>/example/<entity>/config`. Adjust prefixes with
`--mqtt-prefix` and `--discovery-prefix`. Grant the agent write access only to
its own telemetry topics and its sensor and binary_sensor discovery topics.
The agent has no subscriptions and disconnects if the broker sends a packet
larger than 1 KiB. Restrict read access to authorized consumers.

| Topic suffix | Contents | Retained |
|---|---|---|
| availability | online after fresh publication, offline on exit or lost connection | Yes |
| state | Server status, counts, rates, activity indicators and backup history | No |
| health | Collector status, versions, observation and last success times | No |
| sessions | Session and handle attributes for the session details sensor | No |

The publisher uses Eclipse Paho with QoS 1, a clean session and a retained
Last Will. It retries with exponential backoff from one to 60 seconds. A
single pending snapshot keeps the newest sample during slow publication.
Reconnects republish retained discovery and request fresh observations.
Home Assistant entities expire after twice the heartbeat plus twice the
poll interval and ten seconds. A Home Assistant restart alone may leave
session attributes empty until a detail changes or the agent reconnects.

State changes publish on detection. Significant transfers publish at every
sample. Unchanged summary and health data repeat on `--mqtt-heartbeat`
(default 1m, at least the polling interval). Health reports collector age
at observation time. An unavailable collector leaves affected values unknown.
Partial measurements include baseline sockets or incomplete session coverage.
The backup sensors use the [configured share and activity windows](../README.md#mark-backup-activity).
Use the previous backup last-seen timestamp to display elapsed time locally.

## Session privacy and recorder usage

The default details include session IDs, per-session open path counts,
activity and its last observed time when quiet, attributable rates, handle
access modes, backup designations and timestamps. `--mqtt-identities` adds usernames, client
addresses and share names. `--mqtt-filenames` adds relative filenames.
The agent omits service paths and credentials. The default details limit is
65536 bytes. Set `--mqtt-details-limit` between 128 and 1048576 bytes.
Oversized details produce a truncation indicator and clear the lists.

Home Assistant can record changed attributes even when a sensor's numeric
state stays the same. For busy servers consider excluding the session details
entity from Recorder and keeping sensitive fields disabled. Unchanged details
are suppressed between connections.

## Local broker test

With Mosquitto 2.x on PATH, run
`TEST_MOSQUITTO=1 go test -race -count=1 ./internal/mqtt`. The test starts
a local-only broker on an ephemeral port and restarts it. No deployed broker
or Home Assistant credentials are used.
