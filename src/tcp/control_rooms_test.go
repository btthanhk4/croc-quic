package tcp

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/quictransport"
)

// TestDataStreamsJoinWithTheirControlStream: 32 data streams that come without
// a capability, because it has expired, do not exceed the limit on joins of
// one source address, as long as they use the connection of their control
// stream.
func TestDataStreamsJoinWithTheirControlStream(t *testing.T) {
	s, address, stopServer := startConfiguredTestServer(t, WithAdmissionLimits(2, 30, time.Minute))
	defer stopServer()
	session := func() (*quictransport.Dialer, func(room string) (*comm.Comm, error)) {
		dialer, err := quictransport.NewDialer(quictransport.Trust{}, quictransport.DialerOptions{})
		if err != nil {
			t.Fatal(err)
		}
		ctx := quictransport.WithDialer(t.Context(), dialer)
		return dialer, func(room string) (*comm.Comm, error) {
			c, _, _, _, err := ConnectToTCPServerControlContext(ctx, address, "pass123", room)
			return c, err
		}
	}
	first, join := session()
	defer first.Close(quictransport.CodeUserCancel, "")
	if _, err := join("parent"); err != nil {
		t.Fatal(err)
	}
	for stream := range MaxCapabilityStreams {
		if _, err := join(fmt.Sprintf("parent-%d", stream)); err != nil {
			t.Fatalf("data stream %d: %v", stream, err)
		}
	}

	// The control stream covers each data stream once. The next join counts,
	// which leaves nothing of the limit of two.
	if _, err := join("parent-0"); err != nil {
		t.Fatal(err)
	}
	for _, room := range []string{"parent-1", "parent-32", "parent-x", "other"} {
		if _, err := join(room); !errors.Is(err, ErrAdmissionLimited) {
			t.Fatalf("join of %s gave %v", room, err)
		}
	}

	// Another connection has no part in it.
	second, join := session()
	defer second.Close(quictransport.CodeUserCancel, "")
	if _, err := join("parent-2"); !errors.Is(err, ErrAdmissionLimited) {
		t.Fatalf("join from another connection gave %v", err)
	}

	first.Close(quictransport.CodeUserCancel, "")
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.controlRooms.mu.Lock()
		left := len(s.controlRooms.rooms)
		s.controlRooms.mu.Unlock()
		if left == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d connections are still remembered after they closed", left)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
