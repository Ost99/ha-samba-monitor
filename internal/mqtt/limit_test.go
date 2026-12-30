package mqtt

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/eclipse/paho.mqtt.golang/packets"
)

// A broker announces a large packet without sending its body. The client must
// disconnect from the header alone instead of allocating memory and waiting.
func TestOversizedPacket(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	result := make(chan error, 1)
	go func() {
		result <- func() error {
			conn, err := ln.Accept()
			if err != nil {
				return err
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(2 * time.Second))
			if _, err := packets.ReadPacket(conn); err != nil {
				return err
			}
			// CONNACK, then a PUBLISH header with the largest MQTT length.
			if _, err := conn.Write([]byte{0x20, 2, 0, 0, 0x30, 0xff, 0xff, 0xff, 0x7f}); err != nil {
				return err
			}
			_, err = io.Copy(io.Discard, conn)
			return err
		}()
	}()
	c := config()
	c.Broker = "tcp://" + ln.Addr().String()
	p, err := New(c)
	if err != nil {
		t.Fatal(err)
	}
	if p.serve(context.Background()) {
		t.Fatal("publisher went online")
	}
	if err := <-result; err != nil {
		t.Fatal("client kept the connection open:", err)
	}
}
