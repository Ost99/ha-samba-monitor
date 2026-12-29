# Architecture

The Go agent runs locally on each Samba host. Collection stays independent of
MQTT and Home Assistant so a single observation can be inspected offline.
The optional dashboard will consume published data without access to Samba.
The agent has no command channel or maintenance actions.
