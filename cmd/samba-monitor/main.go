package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/monitor"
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
	showVersion := flag.Bool("version", false, "print agent version")
	once := flag.Bool("once", false, "print one local Samba and TCP snapshot as JSON")
	watch := flag.Bool("watch", false, "print one JSON snapshot per polling cycle")
	server := flag.String("server-id", hostname, "server identifier")
	interval := flag.Duration("interval", 5*time.Second, "watch polling interval")
	window := flag.Duration("recent-window", 5*time.Minute, "recent activity window for ordinary handles and TCP traffic")
	backupWindow := flag.Duration("backup-recent-window", 30*time.Minute, "recent activity window for configured backup shares")
	threshold := flag.Uint64("threshold", 4096, "significant combined TCP bytes per second")
	var backupShares []string
	flag.Func("backup-share", "SMB share name to mark as backup activity (repeatable)", func(name string) error {
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, "/\\") {
			return errors.New("expected a share name without a path")
		}
		backupShares = append(backupShares, name)
		return nil
	})
	flag.Parse()
	if *showVersion && !*once && !*watch && flag.NArg() == 0 {
		fmt.Println("samba-monitor", version)
		return
	}
	if flag.NArg() != 0 || *showVersion || *once == *watch || *interval <= 0 || *window <= 0 || *backupWindow <= 0 || *threshold == 0 || strings.TrimSpace(*server) == "" {
		flag.Usage()
		os.Exit(2)
	}
	engine := monitor.New(*server, version, *window, *backupWindow, *threshold, backupShares...)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	if *once {
		err = runOnce(ctx, os.Stdout, command, traffic.Collect, engine)
	} else {
		err = runWatch(ctx, os.Stdout, command, traffic.Collect, engine, *interval)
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

func runWatch(ctx context.Context, out io.Writer, command string, collect func(uint16) (traffic.Sample, error), engine *monitor.Engine, interval time.Duration) error {
	var previous traffic.Sample
	enc := json.NewEncoder(out)
	return monitor.Poll(ctx, interval, func() error {
		snapshot, sambaErr := samba.Collect(ctx, command, 4*time.Second)
		if ctx.Err() != nil {
			return nil
		}
		current, trafficErr := collect(smbPort)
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
		result.Monitor = engine.Observe(time.Now(), snapshot, result.Traffic)
		return enc.Encode(result)
	})
}
