package mqtt

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/monitor"
	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

func config() Config {
	return Config{Server: "test", Broker: "tcp://localhost:1883", Prefix: "test/smb", Discovery: "ha", Interval: 5 * time.Second, Heartbeat: time.Minute, MaxDetails: 65536}
}

func TestDiscovery(t *testing.T) {
	c := config()
	ids := map[string]bool{}
	for _, m := range c.discovery() {
		var d map[string]any
		if err := json.Unmarshal(m.data, &d); err != nil {
			t.Fatal(err)
		}
		id := d["unique_id"].(string)
		if ids[id] || !m.retain || !strings.HasPrefix(m.topic, "ha/") || d["expire_after"].(float64) <= 60 || d["command_topic"] != nil || d["device"] == nil {
			t.Fatal(m.topic)
		}
		ids[id] = true
	}
	if !ids["samba_monitor_test_connected_sessions"] || !ids["samba_monitor_test_backup_status"] {
		t.Fatal(ids)
	}
}

func TestChanges(t *testing.T) {
	c := config()
	now := time.Now()
	e := monitor.New("test", "dev", time.Minute, time.Minute, 1)
	s := &samba.Snapshot{Sessions: map[string]samba.Session{"1": {Username: "private-user", Created: samba.Timestamp{Time: now}}}, Files: map[string]samba.File{"/private/file": {Name: "private-file", Opens: map[string]samba.Handle{"h": {Mode: "read_only", Sessions: []string{"1"}}}}}}
	r := &traffic.Report{}
	var last published
	check := func(sec int, want string) {
		t.Helper()
		at := now.Add(time.Duration(sec) * time.Second)
		x := e.Observe(at, s, r)
		msgs := last.changes(c, Frame{s, r, x})
		var topics []string
		for _, m := range msgs {
			if m.retain || strings.Contains(string(m.data), "private") || !json.Valid(m.data) {
				t.Fatalf("unsafe payload on %s", m.topic)
			}
			topics = append(topics, strings.TrimPrefix(m.topic, "test/smb/test/"))
		}
		if strings.Join(topics, ",") != want {
			t.Fatalf("at %d got %v want %s", sec, topics, want)
		}
	}
	check(0, "state,health,sessions")
	check(5, "")
	check(60, "state,health")
	r.Total.Incoming = 5000
	check(65, "state")
	check(70, "state")
	r.Total.Incoming = 0
	check(75, "state")
	s = nil
	check(80, "state,health,sessions")
}

func TestOptions(t *testing.T) {
	c := config()
	for _, url := range []string{"tcp://user:secret@localhost:1883", "http://localhost:1883", "ssl://localhost", "tcp://localhost:0", "tcp://localhost:1883/path"} {
		c.Broker = url
		if _, err := New(c); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid broker accepted or exposed")
		}
	}
	c.Broker = "ssl://localhost:8883"
	o, err := c.options()
	if err != nil || o.TLSConfig == nil || o.TLSConfig.InsecureSkipVerify || o.TLSConfig.ServerName != "localhost" || !o.WillRetained || string(o.WillPayload) != "offline" {
		t.Fatal("TLS or last will configuration", err)
	}
	c.Username = "agent"
	if _, err := New(c); err == nil {
		t.Fatal("missing password accepted")
	}
	c.PasswordFile = t.TempDir() + "/password"
	if err := os.WriteFile(c.PasswordFile, []byte("synthetic\n"), 0600); err != nil {
		t.Fatal(err)
	}
	o, err = c.options()
	if err != nil || o.Password != "synthetic" {
		t.Fatal("password file not applied")
	}
	c.Server = "a/+"
	if _, err := New(c); err == nil {
		t.Fatal("wildcard accepted")
	}
}

func TestBackupAndPrivacy(t *testing.T) {
	c := config()
	at := time.Now()
	f := Frame{Samba: &samba.Snapshot{Files: map[string]samba.File{"/private/path": {Name: "example.tmp", Opens: map[string]samba.Handle{"1": {}}}}}, Monitor: monitor.Snapshot{At: at, Server: monitor.Activity{Backup: &monitor.Backup{State: "recent", Previous: &monitor.BackupHistory{DurationSeconds: 125}}}}}
	s := f.summary()
	if s["backup_active"] != "OFF" || s["previous_backup_duration"] != float64(125) {
		t.Fatal(s)
	}
	c.Filenames = true
	data, err := json.Marshal(f.details(c))
	if err != nil || !strings.Contains(string(data), "example.tmp") || strings.Contains(string(data), "private") {
		t.Fatal("wrong filename visibility")
	}
	c.MaxDetails = 128
	var last published
	messages := last.changes(c, f)
	if !strings.Contains(string(messages[len(messages)-1].data), `"truncated":true`) {
		t.Fatal("details limit ignored")
	}
}

func TestIdleHeartbeat(t *testing.T) {
	c := config()
	now := time.Now()
	e := monitor.New(c.Server, "dev", time.Minute, time.Minute, 4096)
	s, r := &samba.Snapshot{}, &traffic.Report{}
	var last published
	last.changes(c, Frame{s, r, e.Observe(now, s, r)})
	for i := 1; i <= 12; i++ {
		at := now.Add(time.Duration(i) * c.Interval)
		msgs := last.changes(c, Frame{s, r, e.ObserveIdle(at, s, r)})
		if (i < 12 && len(msgs) != 0) || (i == 12 && len(msgs) != 2) {
			t.Fatalf("unexpected messages at tick %d", i)
		}
	}
}

func TestCardDetails(t *testing.T) {
	now := time.Now()
	engine := monitor.New("test", "dev", time.Minute, time.Minute, 4096, "backup")
	h := samba.Handle{Sessions: []string{"1"}, Shares: []string{"b"}, Mode: "read_only", Opened: samba.Timestamp{Time: now}}
	s := &samba.Snapshot{
		Sessions: map[string]samba.Session{"1": {Created: samba.Timestamp{Time: now}}},
		Shares:   map[string]samba.Share{"b": {Name: "backup", Session: "1"}},
		Files:    map[string]samba.File{"private": {Opens: map[string]samba.Handle{"1": h, "2": h}}},
	}
	frame := Frame{Samba: s, Monitor: engine.Observe(now, s, nil)}
	details := frame.details(config())
	item := details["sessions"].(map[string]any)["1"].(map[string]any)
	if item["open_files"] != 1 || item["open_handles"] != 2 {
		t.Fatal(item)
	}
	for _, handle := range details["handles"].([]map[string]any) {
		if handle["backup"] != "matched" || handle["filename"] != nil {
			t.Fatal(handle)
		}
	}
	s.Files = nil
	frame.Monitor = engine.Observe(now.Add(time.Minute), s, nil)
	item = frame.details(config())["sessions"].(map[string]any)["1"].(map[string]any)
	if last, ok := item["last_activity"].(*time.Time); !ok || !last.Equal(now) {
		t.Fatal(item)
	}
}

func TestWarnings(t *testing.T) {
	path := t.TempDir() + "/password"
	if err := os.WriteFile(path, []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		broker, user string
		mode         os.FileMode
		want         string
	}{
		{"ssl://broker.example:8883", "monitor", 0600, ""},
		{"ssl://broker.example:8883", "monitor", 0640, ""},
		{"ssl://broker.example:8883", "monitor", 0644, "file"},
		{"tcp://broker.example:1883", "monitor", 0600, "tcp"},
		{"TCP://broker.example:1883", "monitor", 0604, "tcp,file"},
		{"tcp://localhost:1883", "monitor", 0600, ""},
		{"tcp://127.0.0.1:1883", "monitor", 0600, ""},
		{"tcp://[::1]:1883", "monitor", 0600, ""},
		{"tcp://broker.example:1883", "", 0600, ""},
	} {
		if err := os.Chmod(path, test.mode); err != nil {
			t.Fatal(err)
		}
		c := config()
		c.Broker, c.Username = test.broker, test.user
		if test.user != "" {
			c.PasswordFile = path
		}
		if _, err := c.options(); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, warning := range c.Warnings() {
			kind := "file"
			if strings.Contains(warning, "tcp://") {
				kind = "tcp"
			}
			if strings.Contains(warning, "secret") {
				t.Fatal("password leaked")
			}
			got = append(got, kind)
		}
		if strings.Join(got, ",") != test.want {
			t.Errorf("%s %o: got %v want %q", test.broker, test.mode, got, test.want)
		}
	}
}
