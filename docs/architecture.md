# Architecture

The Go agent runs locally on each Samba host. Collection stays independent of
MQTT and Home Assistant so a single observation can be inspected offline.
The optional dashboard will consume published data without access to Samba.
The agent has no command channel or maintenance actions.

## Samba observations

The agent invokes `/usr/bin/smbstatus --json` directly with a four-second
timeout and a provisional 16 MiB stdout limit. A failed command or incomplete
response yields an error. All three collection objects must be present, even
when empty. Required timestamps accept both compact and colon-separated UTC
offsets. Unused expiration dates are ignored.

Each open handle keeps its own access mask. Read, write and append flags
determine its mode. Missing flags yield unknown access. Share modes describe
sharing permissions and do not establish access.

A handle's `candidate_sessions` match its UID and all four server ID fields.
Its `candidate_tcons` come from those sessions via session ID. Null means no
match and multiple IDs preserve ambiguity. Samba 4.22.11 supplies no service
path on tree connections, so even a single candidate is an inference. Keep
the file's service path separately. Channel addresses remain as reported by
Samba until traffic correlation is implemented.

Synthetic fixtures follow the upstream [Samba JSON writer](https://github.com/samba-team/samba/blob/samba-4.22.11/source3/utils/status_json.c).
