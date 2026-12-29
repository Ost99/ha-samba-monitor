package traffic

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"syscall"
	"time"
)

// Linux UAPI: linux/sock_diag.h, linux/inet_diag.h and linux/netlink.h.
const (
	diagByFamily    = 20
	diagInfo        = 2
	dumpInterrupted = 0x10
	diagHeader      = 72
)

var native = binary.NativeEndian

// Collect returns established TCP sockets with the requested local port.
// Discard partial dumps so a kernel error cannot look like missing clients.
func Collect(port uint16) (Sample, error) {
	var sample Sample
	deadline := time.Now().Add(3 * time.Second)
	for _, family := range []byte{syscall.AF_INET, syscall.AF_INET6} {
		sockets, err := dump(family, port, deadline)
		if err != nil {
			return Sample{}, fmt.Errorf("TCP socket diagnostics (family %d): %w", family, err)
		}
		sample.Sockets = append(sample.Sockets, sockets...)
	}
	sample.At = time.Now()
	return sample, nil
}

func dump(family byte, port uint16, deadline time.Time) ([]Socket, error) {
	fd, err := syscall.Socket(syscall.AF_NETLINK, syscall.SOCK_RAW|syscall.SOCK_CLOEXEC, syscall.NETLINK_INET_DIAG)
	if err != nil {
		return nil, err
	}
	defer syscall.Close(fd)
	// nlmsghdr followed by inet_diag_req_v2. Source port is in network order.
	var req [syscall.NLMSG_HDRLEN + 56]byte
	native.PutUint32(req[:], uint32(len(req)))
	native.PutUint16(req[4:], diagByFamily)
	native.PutUint16(req[6:], syscall.NLM_F_REQUEST|syscall.NLM_F_DUMP)
	native.PutUint32(req[8:], 1)
	body := req[syscall.NLMSG_HDRLEN:]
	body[0], body[1], body[2] = family, syscall.IPPROTO_TCP, 1<<(diagInfo-1)
	native.PutUint32(body[4:], 1<<1) // TCP_ESTABLISHED
	binary.BigEndian.PutUint16(body[8:], port)
	if err := syscall.Sendto(fd, req[:], syscall.MSG_DONTWAIT, &syscall.SockaddrNetlink{Family: syscall.AF_NETLINK}); err != nil {
		return nil, err
	}

	var sockets []Socket
	buf := make([]byte, 65536)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return nil, syscall.ETIMEDOUT
		}
		timeout := syscall.NsecToTimeval(left.Nanoseconds())
		if err := syscall.SetsockoptTimeval(fd, syscall.SOL_SOCKET, syscall.SO_RCVTIMEO, &timeout); err != nil {
			return nil, err
		}
		n, _, flags, from, err := syscall.Recvmsg(fd, buf, nil, 0)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			return nil, err
		}
		sender, ok := from.(*syscall.SockaddrNetlink)
		if !ok || sender.Pid != 0 || flags&syscall.MSG_TRUNC != 0 || n < syscall.NLMSG_HDRLEN {
			return nil, errors.New("invalid netlink datagram")
		}
		msgs, err := syscall.ParseNetlinkMessage(buf[:n])
		if err != nil {
			return nil, err
		}
		for _, m := range msgs {
			if m.Header.Seq != 1 || m.Header.Flags&dumpInterrupted != 0 {
				return nil, errors.New("inconsistent socket dump")
			}
			switch m.Header.Type {
			case syscall.NLMSG_DONE, syscall.NLMSG_ERROR:
				if len(m.Data) >= 4 && native.Uint32(m.Data) != 0 {
					return nil, syscall.Errno(-int32(native.Uint32(m.Data)))
				}
				if m.Header.Type != syscall.NLMSG_DONE || (len(m.Data) > 0 && len(m.Data) < 4) {
					return nil, errors.New("invalid socket dump status")
				}
				return sockets, nil
			case diagByFamily:
				s, err := decodeSocket(m.Data)
				if err != nil {
					return nil, err
				}
				if s.Local.Port() == port && s.State == 1 {
					sockets = append(sockets, s)
				}
			default:
				return nil, errors.New("unexpected socket dump message")
			}
		}
	}
}

func decodeSocket(data []byte) (Socket, error) {
	if len(data) < diagHeader {
		return Socket{}, errors.New("short inet_diag_msg")
	}
	size := 4
	switch data[0] {
	case syscall.AF_INET:
	case syscall.AF_INET6:
		size = 16
	default:
		return Socket{}, errors.New("unexpected address family")
	}
	local, _ := netip.AddrFromSlice(data[8 : 8+size])
	remote, _ := netip.AddrFromSlice(data[24 : 24+size])
	s := Socket{
		Local:  netip.AddrPortFrom(local.Unmap(), binary.BigEndian.Uint16(data[4:])),
		Remote: netip.AddrPortFrom(remote.Unmap(), binary.BigEndian.Uint16(data[6:])),
		Cookie: uint64(native.Uint32(data[44:])) | uint64(native.Uint32(data[48:]))<<32,
		State:  data[1],
	}
	for attrs := data[diagHeader:]; len(attrs) > 0; {
		if len(attrs) < 4 {
			return Socket{}, errors.New("short diagnostic attribute")
		}
		n := int(native.Uint16(attrs))
		aligned := (n + 3) &^ 3
		if n < 4 || aligned > len(attrs) {
			return Socket{}, errors.New("invalid diagnostic attribute length")
		}
		if native.Uint16(attrs[2:]) == diagInfo {
			info := attrs[4:n]
			// linux/tcp.h appends fields to struct tcp_info. Older kernels
			// can omit trailing counters, which must remain distinct from zero.
			if len(info) >= 28 {
				v := native.Uint32(info[24:])
				s.Unacked = &v
			}
			s.Acked = counter(info, 120)
			s.Received = counter(info, 128)
			s.Sent = counter(info, 200)
			s.Retransmitted = counter(info, 208)
		}
		attrs = attrs[aligned:]
	}
	return s, nil
}

func counter(info []byte, offset int) *uint64 {
	if len(info) < offset+8 {
		return nil
	}
	v := native.Uint64(info[offset:])
	return &v
}
