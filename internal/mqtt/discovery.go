// Package mqtt publishes monitoring observations and Home Assistant discovery.
package mqtt

import (
	"encoding/json"
	"math"
	"strings"
	"time"
)

type message struct {
	topic  string
	data   []byte
	retain bool
}

func (c Config) root() string { return c.Prefix + "/" + c.Server }

type entity struct{ key, name, kind string }

var entities = []entity{
	{"status", "SMB status", ""},
	{"connected_users", "Connected users", "count"},
	{"connected_sessions", "Connected sessions", "count"},
	{"connected_shares", "Share connections", "count"},
	{"active_sessions", "Active sessions", "count"},
	{"open_files", "Open paths", "count"},
	{"open_handles", "Open handles", "count"},
	{"open_write_handles", "Open write handles", "count"},
	{"incoming_rate", "Incoming rate", "rate"},
	{"outgoing_rate", "Outgoing rate", "rate"},
	{"last_activity", "Last activity", "timestamp"},
	{"idle_duration", "Idle duration", "duration"},
	{"sessions", "Session details", ""},
	{"monitor_health", "Monitor health", ""},
	{"activity", "Transfer activity", "binary"},
	{"files_open", "Files open", "binary"},
	{"write_handles_open", "Write handles open", "binary"},
	{"backup_status", "Backup status", ""},
	{"backup_active", "Backup share activity", "binary"},
	{"backup_started", "Backup first seen", "timestamp"},
	{"backup_last_seen", "Backup last seen", "timestamp"},
	{"previous_backup_started", "Previous backup first seen", "timestamp"},
	{"previous_backup_last_seen", "Previous backup last seen", "timestamp"},
	{"previous_backup_duration", "Previous backup duration", "duration"},
}

func (c Config) discovery() []message {
	var messages []message
	root := c.root()
	deviceID := "samba_monitor_" + c.Server
	for _, e := range entities {
		component := "sensor"
		if e.kind == "binary" {
			component = "binary_sensor"
		}
		source := "state"
		if e.key == "monitor_health" {
			source = "health"
		}
		d := map[string]any{
			"name": e.name, "unique_id": deviceID + "_" + e.key,
			"device":             map[string]any{"identifiers": []string{deviceID}, "name": "Samba " + c.Server},
			"state_topic":        root + "/" + source,
			"value_template":     "{{ value_json.get('" + e.key + "') }}",
			"availability_topic": root + "/availability",
			"expire_after":       math.Ceil((2*c.Heartbeat + 2*c.Interval + 10*time.Second).Seconds()),
		}
		if e.key == "sessions" {
			d["json_attributes_topic"] = root + "/sessions"
		}
		if e.key == "monitor_health" {
			d["json_attributes_topic"] = root + "/health"
		}
		switch e.kind {
		case "count":
			d["state_class"] = "measurement"
		case "rate":
			d["device_class"] = "data_rate"
			d["unit_of_measurement"] = "B/s"
			d["state_class"] = "measurement"
		case "duration":
			d["device_class"] = "duration"
			d["unit_of_measurement"] = "s"
		case "timestamp":
			d["device_class"] = "timestamp"
		}
		data, _ := json.Marshal(d)
		messages = append(messages, message{strings.Join([]string{c.Discovery, component, c.Server, e.key, "config"}, "/"), data, true})
	}
	return messages
}
