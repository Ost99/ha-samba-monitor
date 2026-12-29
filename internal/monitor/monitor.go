// Package monitor tracks activity across consecutive observations of one server.
package monitor

import (
	"context"
	"strings"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
)

type Activity struct {
	lastOrdinaryOpen *time.Time

	Backup          *Backup    `json:"backup,omitempty"`
	State           string     `json:"state"`
	Connected       bool       `json:"connected"`
	Handles         int        `json:"open_handles"`
	WriteHandles    int        `json:"open_write_handles"`
	Ambiguous       int        `json:"possible_handles"`
	Duration        float64    `json:"session_seconds,omitempty"`
	Measured        bool       `json:"traffic_measured"`
	Transferring    bool       `json:"transferring"`
	RecentTraffic   bool       `json:"recent_traffic"`
	LastTraffic     *time.Time `json:"last_traffic"`
	LastSignificant *time.Time `json:"last_significant_traffic"`
	LastOpen        *time.Time `json:"last_open_handle"`
}

type Status struct {
	Failed bool       `json:"failed"`
	Last   *time.Time `json:"last_success"`
	Age    *float64   `json:"age_seconds"`
}

type Health struct {
	Samba        Status `json:"samba"`
	Traffic      Status `json:"traffic"`
	Complete     Status `json:"complete"`
	AgentVersion string `json:"agent_version"`
	SambaVersion string `json:"samba_version"`
}

type Snapshot struct {
	backupIDs     map[string]bool
	ServerID      string                        `json:"server_id"`
	At            time.Time                     `json:"observed_at"`
	Server        Activity                      `json:"server"`
	Sessions      map[string]Activity           `json:"sessions"`
	HandleSeconds map[string]map[string]float64 `json:"handle_seconds"`
	Health        Health                        `json:"health"`
}

type Engine struct {
	backupShares []string
	id           string
	window       time.Duration
	backupWindow time.Duration
	threshold    float64
	health       Health
	server       Activity
	sessions     map[string]Activity
	created      map[string]time.Time
}

func New(id, version string, window, backupWindow time.Duration, threshold uint64, backupShares ...string) *Engine {
	return &Engine{
		backupShares: backupShares, id: id, window: window, backupWindow: backupWindow,
		threshold: float64(threshold), health: Health{AgentVersion: version},
	}
}

func (s *Status) update(now time.Time, ok bool) {
	s.Failed = !ok
	if ok {
		s.Last = &now
	}
	s.refreshAge(now)
}

func (s *Status) refreshAge(now time.Time) {
	if s.Last != nil {
		age := now.Sub(*s.Last).Seconds()
		s.Age = &age
	}
}

func (e *Engine) classify(now time.Time, a, prev Activity, r *traffic.Rates, sambaOK, incomplete bool) Activity {
	a.Backup = e.backupStatus(now, a.Backup, prev.Backup, sambaOK)
	a.LastTraffic = prev.LastTraffic
	a.LastSignificant = prev.LastSignificant
	a.LastOpen = prev.LastOpen
	a.lastOrdinaryOpen = prev.lastOrdinaryOpen
	if r != nil {
		a.Measured = r.Unknown == 0 && !incomplete
		rate := r.Incoming + r.Outgoing
		if rate > 0 {
			a.LastTraffic = &now
		}
		if rate >= e.threshold && rate > 0 {
			a.Transferring = true
			a.LastSignificant = &now
		}
	}
	if a.Handles > 0 {
		a.LastOpen = &now
		// Mixed sessions can refresh both windows independently.
		if a.Backup == nil || a.Handles > a.Backup.Handles {
			a.lastOrdinaryOpen = &now
		}
	}
	recent := func(t *time.Time) bool { return t != nil && now.Sub(*t) < e.window }
	a.RecentTraffic = recent(a.LastSignificant)
	switch {
	case !sambaOK:
		a.State = "unknown"
	case a.Transferring:
		a.State = "transferring"
	case a.Handles > 0:
		a.State = "files_open"
	case !a.Measured || a.Ambiguous > 0:
		a.State = "unknown"
	case !a.Connected:
		a.State = "disconnected"
	case a.RecentTraffic || recent(a.lastOrdinaryOpen) || (a.Backup != nil && a.Backup.State == "recent"):
		a.State = "recently_active"
	default:
		a.State = "idle"
	}
	return a
}

// Observe accepts nil for an unavailable collector. Only history survives a
// failure. Old counts and rates are never presented as current measurements.
func (e *Engine) Observe(now time.Time, s *samba.Snapshot, r *traffic.Report) Snapshot {
	return e.observe(now, s, r, false)
}

func (e *Engine) observe(now time.Time, s *samba.Snapshot, r *traffic.Report, cached bool) Snapshot {
	e.health.Traffic.update(now, r != nil)
	if cached {
		e.health.Samba.refreshAge(now)
		e.health.Complete.refreshAge(now)
	} else {
		e.health.Samba.update(now, s != nil)
		e.health.Complete.update(now, s != nil && r != nil && r.Total.Unknown == 0 && len(r.Incomplete) == 0)
	}
	out := Snapshot{ServerID: e.id, At: now}
	var total *traffic.Rates
	if r != nil {
		total = &r.Total
	}
	if s != nil {
		e.health.SambaVersion = s.Version
		out.Sessions = make(map[string]Activity, len(s.Sessions))
		e.countHandles(&out, now, s)
		created := make(map[string]time.Time, len(s.Sessions))
		for id, session := range s.Sessions {
			created[id] = session.Created.Time
			prev := e.sessions[id]
			if !created[id].Equal(e.created[id]) {
				prev = Activity{}
			}
			a := out.Sessions[id]
			a.Connected = true
			a.Duration = max(0, now.Sub(created[id]).Seconds())
			var rates *traffic.Rates
			if r != nil {
				rates = r.Sessions[id]
			}
			out.Sessions[id] = e.classify(now, a, prev, rates, true, r != nil && r.Incomplete[id])
		}
		e.sessions = out.Sessions
		e.created = created
	}
	e.server = e.classify(now, out.Server, e.server, total, s != nil, r != nil && len(r.Incomplete) > 0)
	out.Server = e.server
	out.Health = e.health
	return out
}

func (e *Engine) countHandles(out *Snapshot, now time.Time, s *samba.Snapshot) {
	out.HandleSeconds = make(map[string]map[string]float64, len(s.Files))
	out.Server.Connected = len(s.Sessions) > 0
	backupSessions := make(map[string]bool)
	out.backupIDs = make(map[string]bool)
	for id, share := range s.Shares {
		for _, name := range e.backupShares {
			if strings.EqualFold(share.Name, name) {
				backupSessions[share.Session] = true
				out.backupIDs[id] = true
				break
			}
		}
	}
	for path, f := range s.Files {
		durations := make(map[string]float64, len(f.Opens))
		out.HandleSeconds[path] = durations
		for id, h := range f.Opens {
			durations[id] = max(0, now.Sub(h.Opened.Time).Seconds())
			write := h.Mode == "write_only" || h.Mode == "read_write"
			matched, possible := out.BackupMatch(h)
			if matched || possible {
				out.Server.addBackup(write, possible)
			}
			out.Server.Handles++
			if write {
				out.Server.WriteHandles++
			}
			for _, sid := range h.Sessions {
				a := out.Sessions[sid]
				if matched || (possible && backupSessions[sid]) {
					a.addBackup(write, possible)
				}
				if len(h.Sessions) == 1 {
					a.Handles++
					if write {
						a.WriteHandles++
					}
				} else {
					a.Ambiguous++
				}
				out.Sessions[sid] = a
			}
		}
	}
}

// Poll runs immediately and waits for each cycle to finish. Skip missed
// intervals instead of queuing work while a slow collector is running.
func Poll(ctx context.Context, interval time.Duration, cycle func() error) error {
	for ctx.Err() == nil {
		start := time.Now()
		if err := cycle(); err != nil {
			return err
		}
		delay := interval - time.Since(start)
		if delay <= 0 {
			delay = interval
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
	}
	return nil
}
