package monitor

import (
	"context"
	"testing"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

func TestActivity(t *testing.T) {
	now := time.Now()
	e := New("test", "dev", time.Minute, time.Minute, 4096)
	s := &samba.Snapshot{Version: "test", Sessions: map[string]samba.Session{"1": {Created: samba.Timestamp{Time: now.Add(-time.Hour)}}}}
	rates := &traffic.Rates{Incoming: 4096}
	r := &traffic.Report{Sessions: map[string]*traffic.Rates{"1": rates}, Total: *rates}
	check := func(elapsed time.Duration, want string) Activity {
		t.Helper()
		r.Total = *rates
		result := e.Observe(now.Add(elapsed), s, r)
		a := result.Sessions["1"]
		if a.State != want || result.Server.State != want || !a.Connected {
			t.Fatalf("%s: %+v", want, a)
		}
		return a
	}
	if a := check(0, "transferring"); !a.Transferring || !a.RecentTraffic || a.Duration != 3600 {
		t.Fatal(a)
	}
	rates.Incoming = 1
	a := check(time.Second, "recently_active")
	if !a.LastTraffic.Equal(now.Add(time.Second)) || a.Transferring {
		t.Fatal(a)
	}
	rates.Incoming = 0
	check(time.Minute, "idle")
	s.Files = map[string]samba.File{"f": {Opens: map[string]samba.Handle{
		"a": {Sessions: []string{"1"}, Mode: "read_only", Opened: samba.Timestamp{Time: now}},
		"b": {Sessions: []string{"1"}, Mode: "read_write", Opened: samba.Timestamp{Time: now}},
	}}}
	a = check(2*time.Minute, "files_open")
	if a.Handles != 2 || a.WriteHandles != 1 || a.RecentTraffic || !a.LastOpen.Equal(now.Add(2*time.Minute)) {
		t.Fatal(a)
	}
	s.Files = nil
	check(150*time.Second, "recently_active")
	s.Sessions["1"] = samba.Session{Created: samba.Timestamp{Time: now.Add(151 * time.Second)}}
	reused := e.Observe(now.Add(152*time.Second), s, r)
	if reused.Sessions["1"].State != "idle" || reused.Server.State != "recently_active" {
		t.Fatal(reused)
	}
	s.Sessions = nil
	if got := e.Observe(now.Add(153*time.Second), s, r); got.Server.State != "disconnected" || len(got.Sessions) != 0 {
		t.Fatal(got)
	}
}

func TestFailures(t *testing.T) {
	now := time.Now()
	e := New("test", "dev", time.Minute, time.Minute, 4096)
	s := &samba.Snapshot{Version: "test", Sessions: map[string]samba.Session{"1": {}}}
	r := &traffic.Report{}
	first := e.Observe(now, s, r)
	if first.Sessions["1"].State != "unknown" {
		t.Fatal(first)
	}
	failed := e.Observe(now.Add(time.Second), nil, nil)
	if failed.Server.State != "unknown" || !failed.Health.Samba.Failed || !failed.Health.Traffic.Failed || *failed.Health.Complete.Age != 1 {
		t.Fatal(failed)
	}
	s.Files = map[string]samba.File{"f": {Opens: map[string]samba.Handle{"h": {Sessions: []string{"1"}, Mode: "write_only", Opened: samba.Timestamp{Time: now}}}}}
	partial := e.Observe(now.Add(2*time.Second), s, nil)
	if partial.Sessions["1"].State != "files_open" || partial.Server.WriteHandles != 1 || partial.HandleSeconds["f"]["h"] != 2 || !partial.Health.Traffic.Failed {
		t.Fatal(partial)
	}
	r.Total.Unknown = 1
	if x := e.Observe(now.Add(3*time.Second), s, r); *x.Health.Complete.Age != 3 {
		t.Fatal(x)
	}
	r.Total.Unknown = 0
	if x := e.Observe(now.Add(4*time.Second), s, r); *x.Health.Complete.Age != 0 || x.Health.Traffic.Failed {
		t.Fatal(x)
	}
}

func TestPoll(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	err := Poll(ctx, time.Millisecond, func() error {
		calls++
		if calls == 2 {
			cancel()
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
}

func TestIncompleteAndAmbiguous(t *testing.T) {
	now := time.Now()
	e := New("one", "dev", time.Minute, time.Minute, 10)
	s := &samba.Snapshot{Sessions: map[string]samba.Session{"a": {}, "b": {}}}
	r := &traffic.Report{Sessions: map[string]*traffic.Rates{"a": {}, "b": {}}, Incomplete: map[string]bool{"a": true}}
	x := e.Observe(now, s, r)
	if x.Sessions["a"].State != "unknown" || x.Sessions["b"].State != "idle" || x.Server.State != "unknown" {
		t.Fatal(x)
	}
	s.Files = map[string]samba.File{"f": {Opens: map[string]samba.Handle{"h": {Sessions: []string{"a", "b"}, Mode: "write_only"}}}}
	x = e.Observe(now, s, r)
	if x.Server.WriteHandles != 1 || x.Sessions["a"].WriteHandles != 0 || x.Sessions["b"].Ambiguous != 1 || x.Sessions["b"].State != "unknown" {
		t.Fatal(x)
	}
}

func TestAdaptivePolling(t *testing.T) {
	now := time.Now()
	e := New("test", "dev", time.Minute, time.Minute, 1)
	var idle IdlePoll
	due := func(seconds int, connected, failed, want bool) {
		t.Helper()
		if got := idle.Due(now.Add(time.Duration(seconds)*time.Second), time.Minute, connected, failed); got != want {
			t.Fatalf("at %d due=%t", seconds, got)
		}
	}
	due(0, false, false, true)
	empty := &samba.Snapshot{}
	r := &traffic.Report{}
	e.Observe(now, empty, r)
	idle.Record(now, empty, false)
	due(5, false, false, false)
	x := e.ObserveIdle(now.Add(5*time.Second), empty, r)
	if *x.Health.Samba.Age != 5 || *x.Health.Complete.Age != 5 || *x.Health.Traffic.Age != 0 || x.Server.State != "disconnected" {
		t.Fatal(x)
	}
	due(60, false, false, true)
	due(10, true, false, true)
	idle.Record(now, empty, true)
	due(15, false, false, true)
	idle.Record(now, empty, false)
	due(20, false, true, true)
	idle.Record(now, nil, false)
	due(25, false, false, true)
	idle.Record(now, &samba.Snapshot{Sessions: map[string]samba.Session{"a": {}}}, false)
	due(30, false, false, true)
	idle.Record(now, &samba.Snapshot{Files: map[string]samba.File{"file": {}}}, false)
	due(35, false, false, true)
}
