package monitor

import (
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
)

// Backup describes observed share activity, not a Veeam job result.
type Backup struct {
	State        string     `json:"state"`
	Handles      int        `json:"open_handles"`
	WriteHandles int        `json:"open_write_handles"`
	Possible     int        `json:"possible_handles"`
	FirstSeen    *time.Time `json:"first_seen"`
	LastSeen     *time.Time `json:"last_seen"`
}

// A session can have several tree connections. Only count a handle when
// every candidate share is configured and the session is unambiguous.
func backupMatch(h samba.Handle, backupIDs map[string]bool) (matched, possible bool) {
	hits := 0
	for _, id := range h.Shares {
		if backupIDs[id] {
			hits++
		}
	}
	if hits == 0 {
		return false, false
	}
	if hits != len(h.Shares) || len(h.Sessions) != 1 {
		return false, true
	}
	return true, false
}

func (a *Activity) addBackup(write, possible bool) {
	if a.Backup == nil {
		a.Backup = &Backup{}
	}
	if possible {
		a.Backup.Possible++
		return
	}
	a.Backup.Handles++
	if write {
		a.Backup.WriteHandles++
	}
}

func (e *Engine) backupStatus(now time.Time, b, prev *Backup, available bool) *Backup {
	if len(e.backupShares) == 0 {
		return nil
	}
	if b == nil {
		b = &Backup{}
	}
	if prev != nil && prev.LastSeen != nil {
		continuous := prev.State == "active" && b.Handles > 0
		if continuous || now.Sub(*prev.LastSeen) < e.backupWindow {
			b.FirstSeen, b.LastSeen = prev.FirstSeen, prev.LastSeen
		}
	}
	switch {
	case !available:
		b.State = "unknown"
	case b.Handles > 0:
		b.State = "active"
		if b.FirstSeen == nil {
			b.FirstSeen = &now
		}
		b.LastSeen = &now
	case b.Possible > 0:
		b.State = "possible"
	case b.LastSeen != nil:
		b.State = "recent"
	default:
		b.State = "none"
	}
	return b
}
