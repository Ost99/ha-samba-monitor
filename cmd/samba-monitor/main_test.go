package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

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
		err := runOnce(&buf, command, collect)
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
