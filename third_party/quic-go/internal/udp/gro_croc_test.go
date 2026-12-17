//go:build linux

package udp

import (
	"bytes"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/quic-go/quic-go/internal/protocol"
)

// A GSO message that crosses the loopback interface reaches a socket with UDP_GRO as one
// message. ReadPacket has to return the original datagrams, each in a packet buffer of its own,
// with the source address, ECN bits and packet info of the message.
func TestGROSplitsCoalescedDatagrams(t *testing.T) {
	recvConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero})
	if err != nil {
		t.Fatal(err)
	}
	defer recvConn.Close()
	receiver, err := newConn(recvConn, true)
	if err != nil {
		t.Fatal(err)
	}
	if !receiver.gro {
		t.Skip("UDP_GRO is not available")
	}
	sendConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer sendConn.Close()
	sender, err := newConn(sendConn, true)
	if err != nil {
		t.Fatal(err)
	}
	if !sender.Capabilities().GSO {
		t.Skip("UDP_SEGMENT is not available")
	}
	addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: recvConn.LocalAddr().(*net.UDPAddr).Port}

	const segmentSize = 1200
	for _, tc := range []struct {
		name     string
		segments int
		last     int // size of the last segment
		gso      bool
	}{
		{"one datagram", 1, 700, false},
		{"full segments", 10, segmentSize, true},
		{"short last segment", 14, 17, true},
		{"one segment in a GSO message", 1, 500, true},
		{"largest batch", 54, segmentSize, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var msg []byte
			var want [][]byte
			for i := range tc.segments {
				size := segmentSize
				if i == tc.segments-1 {
					size = tc.last
				}
				p := bytes.Repeat([]byte{byte(i + 1)}, size)
				want = append(want, p)
				msg = append(msg, p...)
			}
			var gsoSize uint16
			if tc.gso {
				gsoSize = segmentSize
			}
			if _, err := sender.WritePacket(msg, addr, nil, gsoSize, protocol.ECT1); err != nil {
				t.Fatal(err)
			}
			recvConn.SetReadDeadline(time.Now().Add(5 * time.Second))
			seen := make(map[*PacketBuffer]bool)
			var packets []Packet
			for i := range want {
				p, err := receiver.ReadPacket()
				if err != nil {
					t.Fatalf("packet %d: %v", i, err)
				}
				if p.RemoteAddr.String() != sendConn.LocalAddr().String() {
					t.Fatalf("packet %d from %s", i, p.RemoteAddr)
				}
				if p.ECN != protocol.ECT1 {
					t.Fatalf("packet %d has ECN %s", i, p.ECN)
				}
				if p.Info.Addr != netip.AddrFrom4([4]byte{127, 0, 0, 1}) || p.Info.IfIndex == 0 {
					t.Fatalf("packet %d has packet info %+v", i, p.Info)
				}
				if seen[p.Buffer] {
					t.Fatalf("packet %d shares its buffer with another packet", i)
				}
				seen[p.Buffer] = true
				packets = append(packets, p)
			}
			// compare at the end, so that a reused buffer would be noticed
			for i, p := range packets {
				if !bytes.Equal(p.Data, want[i]) {
					t.Fatalf("packet %d: got %d bytes, want %d", i, len(p.Data), len(want[i]))
				}
				p.Buffer.Release()
			}
		})
	}
	// the socket has nothing left
	recvConn.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
	if p, err := receiver.ReadPacket(); err == nil {
		t.Fatalf("unexpected packet of %d bytes", len(p.Data))
	}
}
