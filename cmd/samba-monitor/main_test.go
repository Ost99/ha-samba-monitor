package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/monitor"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

func TestOnce(t *testing.T) {
	command := filepath.Join(t.TempDir(), "smbstatus")
	if err := os.WriteFile(command, []byte("#!/bin/sh\ncat ../../testdata/samba/active.json\n"), 0700); err != nil {
		t.Fatal(err)
	}
	denied := errors.New("socket diagnostics unavailable")
	for _, failAt := range []int{0, 1, 2} {
		calls := 0
		collect := func(port uint16) (traffic.Sample, error) {
			calls++
			if port != 445 {
				t.Fatal("unexpected port")
			}
			if calls == failAt {
				return traffic.Sample{}, denied
			}
			return traffic.Sample{At: time.Now().Add(time.Duration(calls-2) * time.Second)}, nil
		}
		var buf bytes.Buffer
		err := runOnce(context.Background(), &buf, command, collect, monitor.New("test", "dev", time.Minute, time.Minute, 4096))
		if failAt == 0 && err != nil || failAt != 0 && !errors.Is(err, denied) {
			t.Fatalf("failure at %d: %v", failAt, err)
		}
		var result observation
		if err := json.Unmarshal(buf.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Snapshot == nil || len(result.Sessions) != 2 || (result.Traffic == nil) != (failAt != 0) {
			t.Fatalf("unexpected snapshot for failure at %d", failAt)
		}
	}
}

func TestWatchRecovery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := filepath.Join(t.TempDir(), "smbstatus")
	script := []byte("#!/bin/sh\ncat ../../testdata/samba/active.json\n")
	if err := os.WriteFile(command, script, 0700); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	calls := 0
	collect := func(port uint16) (traffic.Sample, error) {
		calls++
		switch calls {
		case 2:
			if err := os.Remove(command); err != nil {
				t.Fatal(err)
			}
		case 3:
			if err := os.WriteFile(command, script, 0700); err != nil {
				t.Fatal(err)
			}
		case 4:
			return traffic.Sample{}, errors.New("test unavailable")
		case 6:
			cancel()
		}
		return traffic.Sample{At: time.Now()}, nil
	}
	if err := runWatch(ctx, &buf, command, collect, monitor.New("test", "dev", time.Minute, time.Minute, 4096), time.Millisecond, time.Minute, nil); err != nil {
		t.Fatal(err)
	}
	if calls != 6 {
		t.Fatal(calls)
	}
	dec := json.NewDecoder(&buf)
	for i := 1; i <= 5; i++ {
		var result observation
		if err := dec.Decode(&result); err != nil {
			t.Fatal(err)
		}
		h := result.Monitor.Health
		if h.Samba.Failed != (i == 2) || h.Traffic.Failed != (i == 4) || (result.Snapshot == nil) != (i == 2) || (result.Traffic == nil) != (i == 4) {
			t.Fatalf("cycle %d: %+v", i, h)
		}
		if i == 2 && result.Monitor.Server.State != "unknown" {
			t.Fatal("failed Samba collection presented as available")
		}
		if i != 2 && result.Monitor.Server.WriteHandles != 1 {
			t.Fatal("missing write handle")
		}
	}
}
