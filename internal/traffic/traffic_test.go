package traffic

import (
	"net/netip"
	"testing"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/samba"
)

func socket(port uint16, cookie, n uint64) Socket {
	return Socket{Local: netip.MustParseAddrPort("192.0.2.1:445"), Remote: netip.AddrPortFrom(netip.MustParseAddr("192.0.2.2"), port), Cookie: cookie, Received: &n, Acked: &n}
}

func TestRates(t *testing.T) {
	now := time.Now()
	initial := Sample{now, []Socket{socket(1234, 1, 100)}}
	if r := Compare(Sample{}, initial, nil); r.Total.Unknown != 1 || r.Total.Incoming != 0 {
		t.Fatal(r)
	}
	missing := socket(1234, 1, 200)
	missing.Acked = nil
	for _, tc := range []struct {
		name    string
		s       Socket
		delay   time.Duration
		unknown int
		rate    float64
	}{
		{"delayed", socket(1234, 1, 150), 2500 * time.Millisecond, 0, 20},
		{"quiet", socket(1234, 1, 100), time.Second, 0, 0},
		{"reset", socket(1234, 1, 1), time.Second, 1, 0},
		{"reuse", socket(1234, 2, 200), time.Second, 1, 0},
		{"new endpoint", socket(1235, 1, 200), time.Second, 1, 0},
		{"missing", missing, time.Second, 1, 0},
		{"same time", socket(1234, 1, 200), 0, 1, 0},
	} {
		r := Compare(initial, Sample{now.Add(tc.delay), []Socket{tc.s, tc.s}}, nil)
		if r.Total.Unknown != tc.unknown || r.Total.Incoming != tc.rate || r.Total.Outgoing != tc.rate || r.Unmatched != r.Total || len(r.Sockets) != 1 {
			t.Errorf("%s: %+v", tc.name, r)
		}
	}
	if r := Compare(initial, Sample{now.Add(time.Second), nil}, nil); r.Total != (Rates{}) {
		t.Fatal(r)
	}
}

func TestAttribution(t *testing.T) {
	now := time.Now()
	a, b := Sample{At: now}, Sample{At: now.Add(time.Second)}
	for port := uint16(1); port <= 5; port++ {
		a.Sockets = append(a.Sockets, socket(port, uint64(port), 10))
		b.Sockets = append(b.Sockets, socket(port, uint64(port), 10+uint64(port)))
	}
	channel := func(port string) samba.Channel {
		return samba.Channel{Local: "ipv4:192.0.2.1:445", Remote: "ipv4:192.0.2.2:" + port}
	}
	sessions := map[string]samba.Session{
		"a": {Username: "one", Channels: map[string]samba.Channel{"0": channel("1"), "1": channel("2"), "2": channel("2"), "3": channel("3")}},
		"b": {Username: "two", Channels: map[string]samba.Channel{"0": channel("3"), "1": channel("4")}},
		"c": {Username: "three", Channels: map[string]samba.Channel{"0": {Local: "192.0.2.3:445", Remote: channel("5").Remote}}},
	}
	r := Compare(a, b, sessions)
	if r.Total.Incoming != 15 || r.Shared.Incoming != 3 || r.Unmatched.Incoming != 5 ||
		r.Sessions["a"].Incoming != 3 || r.Sessions["b"].Incoming != 4 ||
		r.Users["one"].Incoming != 3 || r.Users["two"].Incoming != 4 {
		t.Fatal(r)
	}
}

func TestEndpoint(t *testing.T) {
	for raw, want := range map[string]string{
		"ipv6:[2001:db8::1]:445": "[2001:db8::1]:445",
		"ipv6:2001:db8::1:445":   "[2001:db8::1]:445",
		"[::ffff:192.0.2.1]:445": "192.0.2.1:445",
		"invalid":                "invalid AddrPort",
	} {
		if got := endpoint(raw).String(); got != want {
			t.Errorf("%s gave %s", raw, got)
		}
	}
}

func TestAcknowledgedRate(t *testing.T) {
	now := time.Now()
	a, b := socket(1234, 1, 100), socket(1234, 1, 140)
	acked, sent, retrans := uint64(100), uint64(500), uint64(200)
	b.Acked, b.Sent, b.Retransmitted = &acked, &sent, &retrans
	r := Compare(Sample{now, []Socket{a}}, Sample{now.Add(time.Second), []Socket{b}}, nil)
	if r.Total != (Rates{Incoming: 40}) {
		t.Fatal(r)
	}
}

func TestPartialChannels(t *testing.T) {
	a := socket(1, 1, 100)
	b := socket(1, 1, 100)
	now := time.Now()
	channels := map[string]samba.Channel{
		"a": {Local: a.Local.String(), Remote: a.Remote.String()},
		"b": {Local: a.Local.String(), Remote: "192.0.2.2:2"},
	}
	sessions := map[string]samba.Session{"1": {Channels: channels}}
	report := Compare(Sample{now, []Socket{a}}, Sample{now.Add(time.Second), []Socket{b}}, sessions)
	if !report.Incomplete["1"] {
		t.Fatal("missing second channel treated as measured")
	}
}
