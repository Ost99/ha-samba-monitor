package monitor

import (
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

// IdlePoll permits reuse only after both collectors observed an empty server.
type IdlePoll struct{ since time.Time }

func (p IdlePoll) Due(now time.Time, interval time.Duration, connected, failed bool) bool {
	return p.since.IsZero() || connected || failed || now.Sub(p.since) >= interval
}

func (p *IdlePoll) Record(now time.Time, s *samba.Snapshot, busyOrFailed bool) {
	p.since = time.Time{}
	if !busyOrFailed && s != nil && len(s.Sessions) == 0 && len(s.Files) == 0 && len(s.Shares) == 0 {
		p.since = now
	}
}

// ObserveIdle advances the timers without marking cached data as newly collected.
func (e *Engine) ObserveIdle(now time.Time, s *samba.Snapshot, r *traffic.Report) Snapshot {
	return e.observe(now, s, r, true)
}
