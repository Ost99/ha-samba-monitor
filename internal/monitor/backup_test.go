package monitor

import (
	"testing"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

func TestBackupActivity(t *testing.T) {
	now := time.Now()
	e := New("test", "dev", time.Minute, 4096, "Backup")
	s := &samba.Snapshot{Sessions: map[string]samba.Session{"1": {}, "2": {}},
		Shares: map[string]samba.Share{"b": {Name: "backup", Session: "1"}, "s": {Name: "scanner"}},
		Files: map[string]samba.File{
			"unknown-extension": {Opens: map[string]samba.Handle{"h": {Sessions: []string{"1"}, Shares: []string{"b"}, Mode: "read_write"}}},
			"scan.vbk":          {Opens: map[string]samba.Handle{"s": {Sessions: []string{"2"}, Shares: []string{"s"}, Mode: "write_only"}}},
		}}
	r := &traffic.Report{Total: traffic.Rates{Incoming: 9000}}
	x := e.Observe(now, s, r)
	if x.Server.State != "transferring" || x.Server.Backup.State != "active" || x.Server.Backup.Handles != 1 || x.Sessions["1"].Backup.WriteHandles != 1 || x.Sessions["2"].Backup.State != "none" {
		t.Fatal(x)
	}
	s.Files["unknown-extension"].Opens["h"] = samba.Handle{Sessions: []string{"1"}, Shares: []string{"b"}, Mode: "read_only"}
	x = e.Observe(now.Add(time.Minute), s, &traffic.Report{})
	if x.Server.State != "files_open" || x.Server.Backup.State != "active" || !x.Server.Backup.FirstSeen.Equal(now) || x.Server.Backup.WriteHandles != 0 {
		t.Fatal(x)
	}
	if e.Observe(now.Add(65*time.Second), nil, nil).Server.Backup.State != "unknown" {
		t.Fatal("collector failure")
	}
	delete(s.Files, "unknown-extension")
	x = e.Observe(now.Add(70*time.Second), s, r)
	if x.Server.Backup.State != "recent" || x.Server.Backup.Handles != 0 || !x.Server.Backup.LastSeen.Equal(now.Add(time.Minute)) {
		t.Fatal(x)
	}
	if e.Observe(now.Add(2*time.Minute), s, r).Server.Backup.State != "none" {
		t.Fatal("scanner prolonged backup")
	}
	if New("test", "dev", time.Minute, 4096).Observe(now, s, r).Server.Backup != nil {
		t.Fatal("unconfigured backup")
	}
}

func TestBackupAmbiguity(t *testing.T) {
	e := New("test", "dev", time.Minute, 4096, "backup")
	s := &samba.Snapshot{Sessions: map[string]samba.Session{"1": {}, "2": {}},
		Shares: map[string]samba.Share{"b": {Name: "backup", Session: "1"}, "s": {Name: "scanner"}},
		Files:  map[string]samba.File{"f": {Opens: map[string]samba.Handle{"h": {Sessions: []string{"1"}, Shares: []string{"b", "s"}}}}}}
	x := e.Observe(time.Now(), s, nil)
	if x.Server.Backup.State != "possible" || x.Sessions["1"].Backup.State != "possible" {
		t.Fatal(x)
	}
	s.Files["f"].Opens["h"] = samba.Handle{Sessions: []string{"1", "2"}, Shares: []string{"b"}}
	x = e.Observe(time.Now(), s, nil)
	if x.Server.Backup.State != "possible" || x.Sessions["1"].Backup.Handles != 0 || x.Sessions["2"].Backup.State != "none" {
		t.Fatal(x)
	}
}
