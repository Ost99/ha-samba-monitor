package mqtt

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
)

type Config struct {
	Server       string        `toml:"-"`
	Interval     time.Duration `toml:"-"`
	Broker       string        `toml:"broker"`
	Prefix       string        `toml:"topic_prefix"`
	Discovery    string        `toml:"discovery_prefix"`
	Username     string        `toml:"username"`
	PasswordFile string        `toml:"password_file"`
	CAFile       string        `toml:"ca_file"`
	Heartbeat    time.Duration `toml:"heartbeat_interval"`
	MaxDetails   int           `toml:"details_limit"`
	Filenames    bool          `toml:"filenames"`
	Identities   bool          `toml:"identities"`
}

// The agent never subscribes, so a broker only sends it short acknowledgements.
const maxIncomingPacket = 1024

var identifier = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)
var prefix = regexp.MustCompile(`^[a-zA-Z0-9_.-]+(/[a-zA-Z0-9_.-]+)*$`)

func (c Config) options() (*paho.ClientOptions, error) {
	u, err := url.Parse(c.Broker)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "ssl" && u.Scheme != "tcp") {
		return nil, errors.New("expected tcp://host:port or ssl://host:port without credentials")
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	if err != nil || port == 0 {
		return nil, errors.New("invalid MQTT port")
	}
	if !identifier.MatchString(c.Server) || !prefix.MatchString(c.Prefix) || !prefix.MatchString(c.Discovery) || len(c.Server) > 128 || len(c.Prefix) > 512 || len(c.Discovery) > 512 {
		return nil, errors.New("invalid MQTT server ID or topic prefix")
	}
	if c.Interval <= 0 || c.Interval > 24*time.Hour || c.Heartbeat < c.Interval || c.Heartbeat > 24*time.Hour || c.MaxDetails < 128 || c.MaxDetails > 1024*1024 {
		return nil, errors.New("invalid MQTT timing or session payload limit")
	}
	o := paho.NewClientOptions().AddBroker(c.Broker).SetClientID("samba-monitor-"+c.Server).
		SetAutoReconnect(false).SetCleanSession(true).SetConnectTimeout(5*time.Second).
		SetWriteTimeout(4*time.Second).SetKeepAlive(20*time.Second).
		SetMaxIncomingPacketSize(maxIncomingPacket).
		SetWill(c.root()+"/availability", "offline", 1, true)
	if u.Scheme == "ssl" {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12, ServerName: u.Hostname()}
		if c.CAFile != "" {
			pem, err := os.ReadFile(c.CAFile)
			if err != nil {
				return nil, errors.New("cannot read MQTT CA file")
			}
			cfg.RootCAs = x509.NewCertPool()
			if !cfg.RootCAs.AppendCertsFromPEM(pem) {
				return nil, errors.New("invalid MQTT CA certificate")
			}
		}
		o.SetTLSConfig(cfg)
	} else if c.CAFile != "" {
		return nil, errors.New("MQTT CA requires ssl://")
	}
	if (c.Username == "") != (c.PasswordFile == "") {
		return nil, errors.New("provide MQTT username and password file together")
	}
	if c.Username != "" {
		data, err := os.ReadFile(c.PasswordFile)
		if err != nil {
			return nil, errors.New("cannot read MQTT password file")
		}
		password := strings.TrimRight(string(data), "\r\n")
		if password == "" || len(password) > 65535 || len(c.Username) > 65535 {
			return nil, errors.New("invalid MQTT credentials")
		}
		o.SetUsername(c.Username).SetPassword(password)
	}
	return o, nil
}

// Warnings reports settings that work but can expose the broker password.
func (c Config) Warnings() []string {
	if c.Username == "" {
		return nil
	}
	var warnings []string
	if u, err := url.Parse(c.Broker); err == nil && u.Scheme == "tcp" && !loopback(u.Hostname()) {
		warnings = append(warnings, "MQTT password is sent unencrypted over tcp://, prefer ssl://")
	}
	if info, err := os.Stat(c.PasswordFile); err == nil && info.Mode().Perm()&0o007 != 0 {
		warnings = append(warnings, "MQTT password file is accessible to other users, run chmod 600 on it")
	}
	return warnings
}

func loopback(host string) bool {
	addr, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && addr.IsLoopback()
}

// Publisher holds only the newest frame. Collection never waits for a broker.
type Publisher struct {
	config  Config
	options *paho.ClientOptions
	frames  chan Frame
	refresh atomic.Bool
}

func New(c Config) (*Publisher, error) {
	o, err := c.options()
	if err != nil {
		return nil, err
	}
	return &Publisher{config: c, options: o, frames: make(chan Frame, 1)}, nil
}

// NeedsSnapshot requests a new Samba sample after discovery, even while idle.
func (p *Publisher) NeedsSnapshot() bool { return p.refresh.Swap(false) }

// Submit is called by the single polling loop.
func (p *Publisher) Submit(f Frame) {
	select {
	case <-p.frames:
	default:
	}
	p.frames <- f
}

func send(client paho.Client, m message) bool {
	token := client.Publish(m.topic, 1, m.retain, m.data)
	return token.WaitTimeout(5*time.Second) && token.Error() == nil
}

func (p *Publisher) serve(ctx context.Context) bool {
	client := paho.NewClient(p.options)
	token := client.Connect()
	if !token.WaitTimeout(7*time.Second) || token.Error() != nil {
		client.Disconnect(0)
		return false
	}
	topic := p.config.root() + "/availability"
	offline := message{topic, []byte("offline"), true}
	defer func() {
		if client.IsConnected() {
			send(client, offline)
		}
		client.Disconnect(250)
	}()
	if !send(client, offline) {
		return false
	}
	for _, m := range p.config.discovery() {
		if ctx.Err() != nil || !send(client, m) {
			return false
		}
	}
	// Never replay a sample queued before connection or during discovery.
	ready := time.Now()
	p.refresh.Store(true)
	var last published
	online := false
	for client.IsConnected() {
		select {
		case <-ctx.Done():
			return online
		case f := <-p.frames:
			if f.Monitor.At.Before(ready) || (!online && !f.Monitor.Health.Samba.Failed && f.Monitor.Health.Samba.Last != nil && f.Monitor.Health.Samba.Last.Before(ready)) {
				continue
			}
			for _, m := range last.changes(p.config, f) {
				if ctx.Err() != nil || !send(client, m) {
					return online
				}
			}
			if !online {
				if !send(client, message{topic, []byte("online"), true}) {
					return false
				}
				online = true
				slog.Info("MQTT publisher online")
			}
		}
	}
	return online
}

func (p *Publisher) Run(ctx context.Context) {
	delay := time.Second
	for ctx.Err() == nil {
		if p.serve(ctx) {
			delay = time.Second
		}
		if ctx.Err() != nil {
			return
		}
		slog.Warn("MQTT unavailable, retrying", "delay", delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(60*time.Second, delay*2)
	}
}
