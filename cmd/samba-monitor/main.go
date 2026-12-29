package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/monitor"
	"github.com/Ost99/ha-samba-monitor/internal/mqtt"
	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

var version = "dev"

const (
	smbPort = 445
	command = "/usr/bin/smbstatus"
)

func main() {
	hostname, _ := os.Hostname()
	cfg := defaults(hostname)
	configPath := flag.String("config", "", "run the MQTT service using a TOML file")
	check := flag.Bool("check-config", false, "validate the service configuration offline")
	showVersion := flag.Bool("version", false, "print agent version")
	once := flag.Bool("once", false, "print one local Samba and TCP snapshot as JSON")
	watch := flag.Bool("watch", false, "print one JSON snapshot per polling cycle")
	flag.StringVar(&cfg.Server.ID, "server-id", cfg.Server.ID, "server identifier")
	flag.DurationVar(&cfg.Monitor.Interval, "interval", cfg.Monitor.Interval, "watch polling interval")
	flag.DurationVar(&cfg.Monitor.Window, "recent-window", cfg.Monitor.Window, "recent activity window for ordinary handles and TCP traffic")
	flag.DurationVar(&cfg.Monitor.BackupWindow, "backup-recent-window", cfg.Monitor.BackupWindow, "recent activity window for configured backup shares")
	flag.Uint64Var(&cfg.Monitor.Threshold, "threshold", cfg.Monitor.Threshold, "significant combined TCP bytes per second")
	flag.DurationVar(&cfg.Monitor.Idle, "idle-samba-interval", cfg.Monitor.Idle, "Samba polling interval with no connections")
	broker := &cfg.MQTT
	flag.StringVar(&broker.Broker, "mqtt-broker", "", "publish continuously to tcp://host:port or ssl://host:port")
	flag.StringVar(&broker.Username, "mqtt-username", "", "MQTT account")
	flag.StringVar(&broker.PasswordFile, "mqtt-password-file", "", "path to broker password")
	flag.StringVar(&broker.CAFile, "mqtt-ca-file", "", "PEM trust root for broker TLS")
	flag.StringVar(&broker.Prefix, "mqtt-prefix", broker.Prefix, "MQTT state topic prefix")
	flag.StringVar(&broker.Discovery, "discovery-prefix", broker.Discovery, "Home Assistant discovery prefix")
	flag.DurationVar(&broker.Heartbeat, "mqtt-heartbeat", broker.Heartbeat, "maximum time between summaries")
	flag.IntVar(&broker.MaxDetails, "mqtt-details-limit", broker.MaxDetails, "maximum session attributes in bytes")
	flag.BoolVar(&broker.Filenames, "mqtt-filenames", false, "publish relative filenames")
	flag.BoolVar(&broker.Identities, "mqtt-identities", false, "publish usernames, share names and visible client addresses")

	flag.Func("backup-share", "SMB share name to mark as backup activity (repeatable)", func(name string) error {
		name = strings.TrimSpace(name)
		if !validShare(name) {
			return errors.New("expected a share name without a path")
		}
		cfg.Samba.Shares = append(cfg.Samba.Shares, name)
		return nil
	})
	flag.Parse()
	if *check || *configPath != "" {
		flag.Visit(func(f *flag.Flag) {
			if f.Name != "config" && f.Name != "check-config" {
				fmt.Fprintln(os.Stderr, "service configuration cannot be combined with other flags")
				os.Exit(2)
			}
		})
		if *configPath == "" {
			*configPath = defaultConfig
		}
		if err := cfg.load(*configPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	}
	publishing := broker.Broker != ""
	modes := 0
	for _, enabled := range []bool{*showVersion, *once, *watch, publishing} {
		if enabled {
			modes++
		}
	}
	if modes != 1 || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if *showVersion {
		fmt.Println("samba-monitor", version)
		return
	}
	if cfg.Monitor.Idle <= 0 || cfg.Monitor.Interval <= 0 || cfg.Monitor.Window <= 0 || cfg.Monitor.BackupWindow <= 0 || cfg.Monitor.Threshold == 0 || strings.TrimSpace(cfg.Server.ID) == "" {
		fmt.Fprintln(os.Stderr, "provide a server ID and positive monitor durations and threshold")
		os.Exit(2)
	}
	engine := monitor.New(cfg.Server.ID, version, cfg.Monitor.Window, cfg.Monitor.BackupWindow, cfg.Monitor.Threshold, cfg.Samba.Shares...)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	if *once {
		err = runOnce(ctx, os.Stdout, command, traffic.Collect, engine)
	} else {
		var publisher *mqtt.Publisher
		if publishing {
			broker.Server = cfg.Server.ID
			broker.Interval = cfg.Monitor.Interval
			publisher, err = mqtt.New(*broker)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			for _, warning := range broker.Warnings() {
				slog.Warn(warning)
			}
			if *check {
				fmt.Println("Configuration valid")
				return
			}
		}
		err = runWatch(ctx, os.Stdout, command, traffic.Collect, engine, cfg.Monitor.Interval, cfg.Monitor.Idle, publisher)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type observation struct {
	*samba.Snapshot
	Traffic *traffic.Report  `json:"traffic"`
	Monitor monitor.Snapshot `json:"monitor"`
}

func runOnce(ctx context.Context, out io.Writer, command string, collect func(uint16) (traffic.Sample, error), engine *monitor.Engine) error {
	before, trafficErr := collect(smbPort)
	snapshot, err := samba.Collect(ctx, command, 4*time.Second)
	if err != nil {
		return err
	}
	result := observation{Snapshot: snapshot}
	if trafficErr == nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second - time.Since(before.At)):
		}
		after, err := collect(smbPort)
		trafficErr = err
		if err == nil {
			report := traffic.Compare(before, after, snapshot.Sessions)
			result.Traffic = &report
		}
	}
	result.Monitor = engine.Observe(time.Now(), snapshot, result.Traffic)
	if err := json.NewEncoder(out).Encode(result); err != nil {
		return err
	}
	return trafficErr
}

func runWatch(ctx context.Context, out io.Writer, command string, collect func(uint16) (traffic.Sample, error), engine *monitor.Engine, interval, idleInterval time.Duration, publisher *mqtt.Publisher) error {
	if publisher != nil {
		worker, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() { defer close(done); publisher.Run(worker) }()
		defer func() { cancel(); <-done }()
	}
	var previous traffic.Sample
	var idle monitor.IdlePoll
	var snapshot *samba.Snapshot
	enc := json.NewEncoder(out)
	return monitor.Poll(ctx, interval, func() error {
		current, trafficErr := collect(smbPort)
		connected := len(current.Sockets) > 0
		now := time.Now()
		due := idle.Due(now, idleInterval, connected, trafficErr != nil)
		if publisher != nil && publisher.NeedsSnapshot() {
			due = true
		}
		var sambaErr error
		if due {
			snapshot, sambaErr = samba.Collect(ctx, command, 4*time.Second)
			idle.Record(now, snapshot, connected || trafficErr != nil)
		}
		if ctx.Err() != nil {
			return nil
		}
		result := observation{Snapshot: snapshot}
		if trafficErr == nil {
			var sessions map[string]samba.Session
			if snapshot != nil {
				sessions = snapshot.Sessions
			}
			report := traffic.Compare(previous, current, sessions)
			result.Traffic = &report
			previous = current
		} else {
			previous = traffic.Sample{}
		}
		if err := errors.Join(sambaErr, trafficErr); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if due {
			result.Monitor = engine.Observe(time.Now(), snapshot, result.Traffic)
		} else {
			result.Monitor = engine.ObserveIdle(time.Now(), snapshot, result.Traffic)
		}
		if publisher != nil {
			publisher.Submit(mqtt.Frame{Samba: snapshot, Traffic: result.Traffic, Monitor: result.Monitor})
			return nil
		}
		return enc.Encode(result)
	})
}
