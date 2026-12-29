package mqtt

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/monitor"
	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

// Frame is immutable after submission to the MQTT worker.
type Frame struct {
	Samba   *samba.Snapshot
	Traffic *traffic.Report
	Monitor monitor.Snapshot
}

func binaryState(b bool) string {
	if b {
		return "ON"
	}
	return "OFF"
}

func lastActivity(a monitor.Activity) *time.Time {
	last := a.LastSignificant
	if a.LastOpen != nil && (last == nil || last.Before(*a.LastOpen)) {
		last = a.LastOpen
	}
	return last
}

func (f Frame) summary() map[string]any {
	a := f.Monitor.Server
	state := map[string]any{"status": a.State}
	if f.Traffic != nil && f.Traffic.Total.Unknown == 0 {
		state["incoming_rate"] = f.Traffic.Total.Incoming
		state["outgoing_rate"] = f.Traffic.Total.Outgoing
		state["activity"] = binaryState(a.Transferring)
	}
	if f.Samba == nil {
		return state
	}
	users := map[string]bool{}
	for _, s := range f.Samba.Sessions {
		if s.Username != "" {
			users[s.Username] = true
		}
	}
	active := 0
	for _, s := range f.Monitor.Sessions {
		if s.Transferring || s.Handles > 0 {
			active++
		}
	}
	state["connected_users"] = len(users)
	state["connected_sessions"] = len(f.Samba.Sessions)
	state["sessions"] = len(f.Samba.Sessions)
	state["connected_shares"] = len(f.Samba.Shares)
	state["active_sessions"] = active
	state["open_files"] = len(f.Samba.Files)
	state["open_handles"] = a.Handles
	state["open_write_handles"] = a.WriteHandles
	state["files_open"] = binaryState(a.Handles > 0)
	state["write_handles_open"] = binaryState(a.WriteHandles > 0)
	last := lastActivity(a)
	state["last_activity"] = last
	if last != nil && a.State == "idle" {
		state["idle_duration"] = int64(f.Monitor.At.Sub(*last).Seconds())
	}
	if b := a.Backup; b != nil {
		state["backup_status"] = b.State
		if b.State != "possible" && b.State != "unknown" {
			state["backup_active"] = binaryState(b.State == "active")
		}
		state["backup_started"] = b.FirstSeen
		state["backup_last_seen"] = b.LastSeen
		if p := b.Previous; p != nil {
			state["previous_backup_started"] = p.FirstSeen
			state["previous_backup_last_seen"] = p.LastSeen
			state["previous_backup_duration"] = p.DurationSeconds
		}
	}
	return state
}

func (f Frame) details(c Config) map[string]any {
	if f.Samba == nil {
		return map[string]any{"available": false, "sessions": nil, "handles": nil}
	}
	sessions := map[string]any{}
	paths := map[string]int{}
	for _, file := range f.Samba.Files {
		seen := map[string]bool{}
		for _, h := range file.Opens {
			if len(h.Sessions) == 1 && !seen[h.Sessions[0]] {
				paths[h.Sessions[0]]++
				seen[h.Sessions[0]] = true
			}
		}
	}
	shares := map[string][]string{}
	for _, share := range f.Samba.Shares {
		shares[share.Session] = append(shares[share.Session], share.Name)
	}
	for id, s := range f.Samba.Sessions {
		a := f.Monitor.Sessions[id]
		item := map[string]any{"started": s.Created, "state": a.State, "open_handles": a.Handles, "write_handles": a.WriteHandles}
		item["open_files"] = paths[id]
		// Live observations already indicate current activity. Publish the final
		// timestamp once it stops to avoid rewriting idle handle details each poll.
		if !a.Transferring && a.Handles == 0 {
			item["last_activity"] = lastActivity(a)
		}
		item["share_connections"] = len(shares[id])
		if f.Traffic != nil && !f.Traffic.Incomplete[id] {
			if rates := f.Traffic.Sessions[id]; rates != nil && rates.Unknown == 0 {
				item["incoming_rate"] = rates.Incoming
				item["outgoing_rate"] = rates.Outgoing
			}
		}
		if a.Backup != nil {
			item["backup"] = a.Backup.State
		}
		if c.Identities {
			slices.Sort(shares[id])
			item["shares"] = shares[id]
			item["user"] = s.Username
			item["client"] = s.Remote
		}
		sessions[id] = item
	}
	handles := []map[string]any{}
	for _, path := range slices.Sorted(maps.Keys(f.Samba.Files)) {
		file := f.Samba.Files[path]
		for _, id := range slices.Sorted(maps.Keys(file.Opens)) {
			h := file.Opens[id]
			item := map[string]any{"mode": h.Mode, "opened": h.Opened, "candidate_sessions": h.Sessions}
			if matched, possible := f.Monitor.BackupMatch(h); matched {
				item["backup"] = "matched"
			} else if possible {
				item["backup"] = "possible"
			}
			if c.Filenames {
				item["filename"] = file.Name
			}
			handles = append(handles, item)
		}
	}
	return map[string]any{"available": true, "sessions": sessions, "handles": handles}
}

type published struct {
	heartbeat      time.Time
	state, details []byte
	health         string
}

// Compare semantic changes before including timestamps and elapsed durations.
func (p *published) changes(c Config, f Frame) []message {
	now := f.Monitor.At
	due := p.heartbeat.IsZero() || now.Sub(p.heartbeat) >= c.Heartbeat
	if due {
		p.heartbeat = now
	}
	root := c.root()
	var msgs []message
	state := f.summary()
	idle := state["idle_duration"]
	lastActivity := state["last_activity"]
	backupLast := state["backup_last_seen"]
	delete(state, "last_activity")
	delete(state, "backup_last_seen")
	delete(state, "idle_duration")
	stable, _ := json.Marshal(state)
	if due || !bytes.Equal(p.state, stable) || f.Monitor.Server.Transferring {
		p.state = stable
		state["idle_duration"] = idle
		state["last_activity"] = lastActivity
		state["backup_last_seen"] = backupLast
		data, _ := json.Marshal(state)
		msgs = append(msgs, message{root + "/state", data, false})
	}
	h := f.Monitor.Health
	status := "healthy"
	switch {
	case h.Samba.Failed && h.Traffic.Failed:
		status = "unavailable"
	case h.Samba.Failed:
		status = "samba_error"
	case h.Traffic.Failed:
		status = "traffic_error"
	case h.Complete.Failed:
		status = "partial"
	}
	if due || p.health != status {
		p.health = status
		data, _ := json.Marshal(map[string]any{"monitor_health": status, "observed_at": now, "collectors": h})
		msgs = append(msgs, message{root + "/health", data, false})
	}
	details, err := json.Marshal(f.details(c))
	if err != nil {
		details = []byte(`{"available":false,"sessions":null,"handles":null}`)
	}
	if len(details) > c.MaxDetails && c.MaxDetails > 0 {
		details = []byte(`{"truncated":true,"sessions":null,"handles":null}`)
	}
	if !bytes.Equal(p.details, details) {
		p.details = details
		msgs = append(msgs, message{root + "/sessions", details, false})
	}
	return msgs
}
