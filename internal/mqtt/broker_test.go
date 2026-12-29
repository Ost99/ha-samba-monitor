package mqtt

import (
	"context"
	"net"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/Ost99/ha-samba-monitor/internal/monitor"
	"github.com/Ost99/ha-samba-monitor/internal/samba"
	"github.com/Ost99/ha-samba-monitor/internal/traffic"
	paho "github.com/eclipse/paho.mqtt.golang"
)

// TestBroker starts an isolated local-only Mosquitto, never a configured broker.
func TestBroker(t *testing.T) {
	if os.Getenv("TEST_MOSQUITTO") != "1" {
		t.Skip("set TEST_MOSQUITTO=1 with mosquitto on PATH")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close()
	c := config()
	c.Broker = "tcp://127.0.0.1:" + port
	c.Interval = 50 * time.Millisecond
	c.MaxDetails = 4096
	start := func() *exec.Cmd {
		cmd := exec.Command("mosquitto", "-p", port)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
		for i := 0; i < 100; i++ {
			conn, err := net.DialTimeout("tcp", "127.0.0.1:"+port, 100*time.Millisecond)
			if err == nil {
				conn.Close()
				return cmd
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("broker failed to start")
		return nil
	}
	observe := func(id string) chan message {
		events := make(chan message, 256)
		watcher := paho.NewClient(paho.NewClientOptions().AddBroker(c.Broker).SetClientID(id).SetAutoReconnect(false))
		t.Cleanup(func() { watcher.Disconnect(100) })
		token := watcher.Connect()
		if !token.WaitTimeout(3*time.Second) || token.Error() != nil {
			t.Fatal("observer connection failed")
		}
		token = watcher.Subscribe("#", 1, func(_ paho.Client, m paho.Message) { events <- message{m.Topic(), m.Payload(), m.Retained()} })
		if !token.WaitTimeout(3*time.Second) || token.Error() != nil {
			t.Fatal("observer subscription failed")
		}
		return events
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	broker := start()
	events := observe("test-observer")
	done := make(chan struct{})
	go func() { defer close(done); p.Run(ctx) }()
	wait := func(want string) {
		t.Helper()
		seen := map[string]bool{}
		timeout := time.After(10 * time.Second)
		ticker := time.NewTicker(c.Interval)
		defer ticker.Stop()
		for {
			select {
			case <-timeout:
				t.Fatalf("waiting for %s", want)
			case <-ticker.C:
				p.Submit(Frame{&samba.Snapshot{}, &traffic.Report{}, monitor.Snapshot{At: time.Now(), Server: monitor.Activity{State: "disconnected"}}})
			case m := <-events:
				seen[m.topic] = true
				if m.topic == c.root()+"/availability" && string(m.data) == want {
					if want == "online" && (!seen[c.root()+"/state"] || !seen[c.root()+"/sessions"] || !seen[c.root()+"/health"]) {
						t.Fatal("online before fresh state")
					}
					return
				}
			}
		}
	}
	wait("online")
	late := observe("late-observer")
	retained := map[string]bool{}
	deadline := time.After(3 * time.Second)
	for len(retained) < len(entities)+1 {
		select {
		case m := <-late:
			retained[m.topic] = true
			if !m.retain {
				t.Fatal("expected retained discovery or availability")
			}
		case <-deadline:
			t.Fatal("no retained messages")
		}
	}
	if !retained[c.root()+"/availability"] || retained[c.root()+"/state"] || retained[c.root()+"/sessions"] {
		t.Fatal("wrong retain policy")
	}
	broker.Process.Kill()
	broker.Wait()
	time.Sleep(150 * time.Millisecond)
	start()
	events = observe("test-observer")
	wait("online")
	cancel()
	wait("offline")
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("publisher did not stop")
	}
}
