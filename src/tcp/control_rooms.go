package tcp

import (
	"context"
	"strconv"
	"strings"
	"sync"

	"github.com/quic-go/quic-go"
	"github.com/schollz/croc/v11/src/quictransport"
)

// controlRooms remembers the control room that each QUIC connection joined
// last. The data streams of a transfer join "<room>-<j>" on the connection of
// their control stream, and count with it as one join of their source address.
//
// A relay capability arranges the same for the first 30 seconds after the
// control stream has joined. A sender usually waits longer for its receiver,
// and from then on up to 32 data streams would each count as a join of a new
// client, against a limit of 30 a minute.
type controlRooms struct {
	mu    sync.Mutex
	rooms map[*quic.Conn]controlRoom
}

type controlRoom struct {
	name string
	used uint32 // bit j: data stream j has joined since the control stream did
}

// isDataStream tells whether the room belongs to the control room of the same
// connection. Like a capability, a control room covers each data stream once.
func (r *controlRooms) isDataStream(conn *quic.Conn, room string) bool {
	if conn == nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	control, ok := r.rooms[conn]
	if !ok {
		return false
	}
	suffix, ok := strings.CutPrefix(room, control.name+"-")
	if !ok {
		return false
	}
	stream, err := strconv.ParseUint(suffix, 10, 8)
	if err != nil || stream >= MaxCapabilityStreams || control.used&(1<<stream) != 0 {
		return false
	}
	control.used |= 1 << stream
	r.rooms[conn] = control
	return true
}

// joined records the room as the control room of the connection, until the
// connection ends or joins another one.
func (r *controlRooms) joined(conn *quic.Conn, room string) {
	if conn == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	control, known := r.rooms[conn]
	if known && strings.HasPrefix(room, control.name+"-") {
		// A data stream that came again: the control room stays.
		return
	}
	if r.rooms == nil {
		r.rooms = make(map[*quic.Conn]controlRoom)
	}
	r.rooms[conn] = controlRoom{name: room}
	if !known {
		context.AfterFunc(conn.Context(), func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			delete(r.rooms, conn)
		})
	}
}

// quicConnection returns the QUIC connection that carries a relay stream.
func quicConnection(connection any) *quic.Conn {
	if stream, ok := connection.(*quictransport.StreamConn); ok {
		return stream.QUICConn()
	}
	return nil
}
