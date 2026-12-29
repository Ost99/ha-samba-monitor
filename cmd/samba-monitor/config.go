package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/Ost99/ha-samba-monitor/internal/mqtt"
)

const defaultConfig = "/etc/samba-monitor/config.toml"

type settings struct {
	Server struct {
		ID string `toml:"id"`
	} `toml:"server"`
	Monitor struct {
		Interval     time.Duration `toml:"interval"`
		Idle         time.Duration `toml:"idle_samba_interval"`
		Window       time.Duration `toml:"recent_activity_window"`
		BackupWindow time.Duration `toml:"backup_recent_activity_window"`
		Threshold    uint64        `toml:"traffic_threshold_bytes_per_second"`
	} `toml:"monitor"`
	Samba struct {
		Shares []string `toml:"backup_shares"`
	} `toml:"samba"`
	MQTT mqtt.Config `toml:"mqtt"`
}

func defaults(host string) settings {
	var cfg settings
	cfg.Server.ID = host
	cfg.Monitor.Interval = 5 * time.Second
	cfg.Monitor.Idle = time.Minute
	cfg.Monitor.Window = 5 * time.Minute
	cfg.Monitor.BackupWindow = 30 * time.Minute
	cfg.Monitor.Threshold = 4096
	cfg.MQTT = mqtt.Config{Prefix: "samba-monitor", Discovery: "homeassistant", Heartbeat: time.Minute, MaxDetails: 65536}
	return cfg
}

func (c *settings) load(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	meta, err := toml.NewDecoder(file).Decode(c)
	if err != nil {
		// TOML diagnostics may include the raw input, including misplaced credentials.
		var syntax toml.ParseError
		if errors.As(err, &syntax) {
			return fmt.Errorf("invalid TOML near line %d", syntax.Position.Line)
		}
		return errors.New("invalid configuration value or type")
	}
	if keys := meta.Undecoded(); len(keys) > 0 {
		return fmt.Errorf("unsupported configuration key %q", keys[0].String())
	}
	for _, key := range meta.Keys() {
		if meta.Type(key...) == "Integer" && (strings.HasSuffix(key.String(), "_interval") || strings.HasSuffix(key.String(), "_window") || key.String() == "monitor.interval") {
			return fmt.Errorf("%s needs a quoted duration with units", key)
		}
	}
	if c.MQTT.Broker == "" {
		return errors.New("set mqtt.broker before starting the service")
	}
	for _, name := range c.Samba.Shares {
		if !validShare(name) {
			return errors.New("samba.backup_shares requires share names without paths")
		}
	}
	return nil
}

func validShare(name string) bool {
	return strings.TrimSpace(name) != "" && !strings.ContainsAny(name, "/\\")
}
