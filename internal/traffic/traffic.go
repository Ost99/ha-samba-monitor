// Package traffic measures TCP activity on local SMB ports.
package traffic

import (
	"net/netip"
	"strings"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
)

type Socket struct {
	Local         netip.AddrPort `json:"local"`
	Remote        netip.AddrPort `json:"remote"`
	Cookie        uint64         `json:"cookie,string"`
	State         uint8          `json:"state"`
	Received      *uint64        `json:"bytes_received"`
	Acked         *uint64        `json:"bytes_acked"`
	Sent          *uint64        `json:"bytes_sent"`
	Retransmitted *uint64        `json:"bytes_retrans"`
	Unacked       *uint32        `json:"unacked_segments"`
}

type Sample struct {
	At      time.Time
	Sockets []Socket
}

type Rates struct {
	Incoming float64 `json:"incoming_bytes_per_second"`
	Outgoing float64 `json:"outgoing_bytes_per_second"`
	Unknown  int     `json:"unmeasured_sockets"`
}

func (r *Rates) add(v Rates) {
	r.Incoming += v.Incoming
	r.Outgoing += v.Outgoing
	r.Unknown += v.Unknown
}

type Observation struct {
	Socket
	Rates
	Session string `json:"session_id,omitempty"`
	Shared  bool   `json:"shared"`
}

type Report struct {
	Incomplete map[string]bool   `json:"incomplete_sessions,omitempty"`
	At         time.Time         `json:"sampled_at"`
	Total      Rates             `json:"total"`
	Shared     Rates             `json:"shared"`
	Unmatched  Rates             `json:"unmatched"`
	Sessions   map[string]*Rates `json:"sessions"`
	Users      map[string]*Rates `json:"users"`
	Sockets    []Observation     `json:"sockets"`
}

type endpoints struct{ local, remote netip.AddrPort }
type identity struct {
	endpoints
	cookie uint64
}

func (s Socket) key() identity { return identity{endpoints{s.Local, s.Remote}, s.Cookie} }

func endpoint(raw string) netip.AddrPort {
	raw = strings.TrimPrefix(strings.TrimPrefix(raw, "ipv4:"), "ipv6:")
	// Samba may omit brackets on IPv6 addresses.
	if i := strings.LastIndexByte(raw, ':'); i > 0 && raw[0] != '[' && strings.Contains(raw[:i], ":") {
		raw = "[" + raw[:i] + "]" + raw[i:]
	}
	addr, err := netip.ParseAddrPort(raw)
	if err != nil {
		return netip.AddrPort{}
	}
	return netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())
}

func channels(sessions map[string]samba.Session) map[endpoints]string {
	owners := make(map[endpoints]string)
	for id, s := range sessions {
		for _, ch := range s.Channels {
			key := endpoints{endpoint(ch.Local), endpoint(ch.Remote)}
			if !key.local.IsValid() || !key.remote.IsValid() {
				continue
			}
			if old, ok := owners[key]; ok && old != id {
				owners[key] = "" // Multiple distinct sessions share this socket.
			} else {
				owners[key] = id
			}
		}
	}
	return owners
}

func delta(a, b Socket, seconds float64) Rates {
	if seconds <= 0 || b.Cookie == ^uint64(0) || a.Received == nil || a.Acked == nil || b.Received == nil || b.Acked == nil ||
		*b.Received < *a.Received || *b.Acked < *a.Acked {
		return Rates{Unknown: 1}
	}
	return Rates{Incoming: float64(*b.Received-*a.Received) / seconds, Outgoing: float64(*b.Acked-*a.Acked) / seconds}
}

func attribute(dest map[string]*Rates, key string, r Rates) {
	if dest[key] == nil {
		dest[key] = new(Rates)
	}
	dest[key].add(r)
}

// Compare uses only the preceding successful sample as a baseline.
// Rates with unmeasured sockets are partial, even if the measured sum is zero.
func Compare(before, after Sample, sessions map[string]samba.Session) Report {
	r := Report{At: after.At, Sessions: make(map[string]*Rates), Users: make(map[string]*Rates), Sockets: []Observation{}}
	previous := make(map[identity]Socket)
	for _, s := range before.Sockets {
		previous[s.key()] = s
	}
	seconds := after.At.Sub(before.At).Seconds()
	owners := channels(sessions)
	matched := make(map[endpoints]bool)
	seen := make(map[identity]bool)
	for _, s := range after.Sockets {
		key := s.key()
		if seen[key] {
			continue
		}
		seen[key] = true
		rates := delta(previous[key], s, seconds)
		r.Total.add(rates)
		id, found := owners[key.endpoints]
		obs := Observation{Socket: s, Rates: rates, Session: id, Shared: found && id == ""}
		r.Sockets = append(r.Sockets, obs)
		switch {
		case !found:
			r.Unmatched.add(rates)
		case obs.Shared:
			r.Shared.add(rates)
		default:
			matched[key.endpoints] = true
			attribute(r.Sessions, id, rates)
			if user := sessions[id].Username; user != "" {
				attribute(r.Users, user, rates)
			}
		}
	}
	r.Incomplete = make(map[string]bool)
	for id, session := range sessions {
		if len(session.Channels) == 0 {
			r.Incomplete[id] = true
		}
		for _, ch := range session.Channels {
			if !matched[endpoints{endpoint(ch.Local), endpoint(ch.Remote)}] {
				r.Incomplete[id] = true
				break
			}
		}
	}
	return r
}
