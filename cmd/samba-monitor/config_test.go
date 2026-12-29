package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServiceSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`[server]
id="test"
[monitor]
interval="8s"
[samba]
backup_shares=["archive"]
[mqtt]
broker="ssl://broker.example:8883"
`)
	cfg := defaults("example")
	if err := cfg.load(path); err != nil {
		t.Fatal(err)
	}
	if cfg.Server.ID != "test" || cfg.Monitor.Interval != 8*time.Second || cfg.Monitor.BackupWindow != 30*time.Minute || cfg.MQTT.Broker != "ssl://broker.example:8883" || cfg.Samba.Shares[0] != "archive" {
		t.Fatal("incorrect settings")
	}
	for _, body := range []string{
		`[mqtt]
broker="tcp://broker.example:1883"
password="secret"`, `[monitor]
interval=1
[mqtt]
broker="tcp://broker.example:1883"`, `[samba]
backup_shares=["bad/path"]
[mqtt]
broker="tcp://broker.example:1883"`, `[mqtt]
broker="secret`, `[mqtt]
broker=""`} {
		write(body)
		cfg := defaults("test")
		if err := cfg.load(path); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatal("invalid config accepted or data leaked", err)
		}
	}
}
