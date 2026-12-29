package traffic

import (
	"io"
	"net"
	"os"
	"testing"
	"time"
)

func TestDecodeSocket(t *testing.T) {
	data := make([]byte, diagHeader+4+136)
	data[0] = 2
	native.PutUint16(data[diagHeader:], 140)
	native.PutUint16(data[diagHeader+2:], diagInfo)
	native.PutUint64(data[diagHeader+4+128:], 123)
	s, err := decodeSocket(data)
	if err != nil || s.Acked == nil || *s.Acked != 0 || s.Received == nil || *s.Received != 123 || s.Sent != nil || s.Retransmitted != nil {
		t.Fatal(s, err)
	}
	for _, n := range []int{0, 71, 73, len(data) - 1} {
		if _, err := decodeSocket(data[:n]); err == nil {
			t.Errorf("accepted length %d", n)
		}
	}
}

func TestLoopback(t *testing.T) {
	if os.Getenv("TEST_SOCK_DIAG") != "1" {
		t.Skip("set TEST_SOCK_DIAG=1 for live kernel checks")
	}
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		t.Run(addr, func(t *testing.T) {
			ln, err := net.ListenTCP("tcp", mustAddr(t, addr))
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			client, err := net.DialTimeout("tcp", ln.Addr().String(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			deadline := time.Now().Add(5 * time.Second)
			ln.SetDeadline(deadline)
			server, err := ln.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			server.SetDeadline(deadline)
			client.SetDeadline(deadline)
			port := ln.Addr().(*net.TCPAddr).AddrPort().Port()
			sample := func() Sample {
				s, err := Collect(port)
				if err != nil || len(s.Sockets) != 1 {
					t.Fatalf("got %d sockets: %v", len(s.Sockets), err)
				}
				if s.Sockets[0].Remote.String() != client.LocalAddr().String() {
					t.Fatal("wrong remote")
				}
				return s
			}
			a := sample()
			transfer := func(src, dst net.Conn, n int) {
				if _, err := src.Write(make([]byte, n)); err != nil {
					t.Fatal(err)
				}
				if _, err := io.ReadFull(dst, make([]byte, n)); err != nil {
					t.Fatal(err)
				}
			}
			transfer(client, server, 1234)
			transfer(server, client, 567)
			for {
				b := sample()
				x, y := a.Sockets[0], b.Sockets[0]
				if y.Sent == nil || y.Acked == nil || y.Received == nil || y.Retransmitted == nil || y.Unacked == nil {
					t.Fatal("missing counters")
				}
				if *y.Acked-*x.Acked == 567 && *y.Sent-*x.Sent == 567 && *y.Received-*x.Received == 1234 && Compare(a, b, nil).Total.Unknown == 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("unexpected TCP counter changes")
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
	}
}

func mustAddr(t *testing.T, addr string) *net.TCPAddr {
	a, err := net.ResolveTCPAddr("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	return a
}
