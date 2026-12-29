# Samba Monitor dashboard card

The optional card reads existing Home Assistant MQTT entities. Use one card
per Samba server. It adds no controls, subscriptions or backend components.

## HACS installation

After the first stable [release](https://github.com/Ost99/ha-samba-monitor/releases)
with `samba-monitor-card.js`, use [Add to HACS](https://my.home-assistant.io/redirect/hacs_repository/?owner=Ost99&repository=ha-samba-monitor&category=plugin)
or open **HACS → ⋮ → Custom repositories**. Add
`https://github.com/Ost99/ha-samba-monitor` as **Dashboard**.
Download **Samba Monitor Card** and refresh the browser. Remove any old
manual resource before loading the HACS copy. If managing resources in YAML,
register `/hacsfiles/ha-samba-monitor/samba-monitor-card.js` as a module.

Confirm [MQTT discovery](mqtt.md), then skip to [Add the card](#add-the-card).
HACS manages the dashboard card only. Update the Linux agent separately.

## Manual installation

1. Confirm that [MQTT discovery](mqtt.md) has created the server device.
2. On a development machine with Node.js 20.19 or newer, build from the
   repository root.

   ```sh
   cd card
   npm ci
   npm run build
   ```

3. Copy just `dist/samba-monitor-card.js` into the Home Assistant configuration
   directory as `www/samba-monitor-card.js`. If you created the `www` directory
   for the first time, restart Home Assistant.
4. In **Settings → Dashboards → Resources**, register
   `/local/samba-monitor-card.js?v=1` as a JavaScript module. Resources may
   appear in the overflow menu with advanced mode enabled. On updates replace
   the file and increment the URL version to refresh browser caches.

## Add the card

Add a **Manual** dashboard card. Replace `example` with the agent's server ID.

```yaml
type: custom:samba-monitor-card
server: example
name: Storage
graph: true
```

Only `type` and `server` are required. The optional `graph` setting embeds
[mini-graph-card](https://github.com/kalkih/mini-graph-card) if registered.
It displays six hours of incoming (teal) and outgoing (blue) rates using
Home Assistant history. Keep both sensors in Recorder with matching units.
The graph is off by default. Live readings work without history.

## Map entity IDs

The default naming assumes a device called Samba example and standard English
entity IDs such as `sensor.samba_example_monitor_health`. Check the device's
actual IDs in Home Assistant. For renamed entities, supply the shared prefix
without `sensor.` or override individual keys with full entity IDs.

```yaml
type: custom:samba-monitor-card
server: example
entity_prefix: samba_example
entities:
  status: sensor.samba_example_smb_status
  monitor_health: sensor.samba_example_monitor_health
  sessions: sensor.samba_example_session_details
  open_files: sensor.samba_example_open_paths
  backup_started: sensor.samba_example_backup_first_seen
  previous_backup_started: sensor.samba_example_previous_backup_first_seen
```

Other keys use their matching sensor suffix. These include `connected_users`,
`connected_sessions`, `active_sessions`, `open_handles`, `open_write_handles`,
`incoming_rate`, `outgoing_rate`, `last_activity`, `backup_status`,
`backup_last_seen`, `previous_backup_last_seen` and `previous_backup_duration`.

The card hides stale readings after 140 seconds by default. Set `stale_after`
in seconds if you changed the heartbeat. Allow at least two heartbeat periods
plus two polls and ten seconds. Check the server and browser clocks if the
card shows stale data while heartbeats are arriving.

## Read the card

- Expand a session for its rates, activity and individual handles. A missing
  rate means the agent cannot attribute it reliably. Shared and unmatched
  handles appear once in their own section.
- Amber marks write access. Purple marks backup observations. Open paths can
  include directories. A quiet backup may still have handles open. Expand
  previous activity for first and last observations in local time.
- By default sessions and handles use anonymous labels. The agent flags
  `--mqtt-identities` and `--mqtt-filenames` expose names, addresses and
  relative filenames to MQTT and potentially Recorder. Enable them only if
  this disclosure is appropriate.
- The Phase 4 agent supports the overview. Update the agent for per-session
  path counts, last activity after handles close, and per-handle backup labels.
  The 24 discovered entities are unchanged. Session attributes refresh on
  change or agent reconnect. After a Home Assistant restart, the card may
  wait for these attributes even while summaries are available.
- An idle display cannot establish that a backup completed or a reboot is safe.

## Development checks

Inside `card`, run `npx playwright install chromium` and `npm test`. Browser
tests use synthetic Home Assistant states. Optionally set `MINI_GRAPH_BUNDLE`
to an absolute path to the installed mini-graph-card bundle to exercise
the graph against simulated history. Generated bundles stay out of Git.
