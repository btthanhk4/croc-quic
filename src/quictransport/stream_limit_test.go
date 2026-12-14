package quictransport

import (
	"errors"
	"testing"

	"github.com/quic-go/quic-go"
)

// TestStreamCreditFollowsTheConfiguration checks RFC 9000 §4.6 as croc-quic
// configures it (docs/rfc-compliance.md, row 6): the relay grants each
// client connection RelayMaxIncomingStreams (66) concurrent bidirectional
// streams and no unidirectional stream, so the 67th OpenStream and the first
// OpenUniStream fail at once without sending anything; and the client grants
// the relay no stream at all.
func TestStreamCreditFollowsTheConfiguration(t *testing.T) {
	cert := mustSelfSigned(t)
	l := startListener(t, cert)
	tlsConf, err := Trust{Pins: []string{pinOf(cert)}}.clientTLSConfig("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := quic.DialAddr(testContext(t), l.Addr().String(), tlsConf, ClientConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.CloseWithError(0, "") })

	var limit *quic.StreamLimitReachedError // quic-go returns a pointer (streams_map_outgoing.go)
	streams := make([]*quic.Stream, 0, RelayMaxIncomingStreams)
	for i := range RelayMaxIncomingStreams {
		s, err := conn.OpenStream()
		if err != nil {
			t.Fatalf("stream %d of %d: %v", i+1, RelayMaxIncomingStreams, err)
		}
		streams = append(streams, s)
	}
	if _, err := conn.OpenStream(); !errors.As(err, &limit) {
		t.Fatalf("stream %d: error %v, want %T", RelayMaxIncomingStreams+1, err, limit)
	}
	if _, err := conn.OpenUniStream(); !errors.As(err, &limit) {
		t.Fatalf("unidirectional stream: error %v, want %T", err, limit)
	}

	// The relay side: accept the client's first stream, then try to open one
	// towards the client on the same connection.
	if _, err := streams[0].Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	accepted, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	sc, ok := accepted.(*StreamConn)
	if !ok {
		t.Fatalf("Accept returned %T, want *StreamConn", accepted)
	}
	if _, err := sc.QUICConn().OpenStream(); !errors.As(err, &limit) {
		t.Fatalf("relay opening a stream to the client: error %v, want %T", err, limit)
	}
	if _, err := sc.QUICConn().OpenUniStream(); !errors.As(err, &limit) {
		t.Fatalf("relay opening a unidirectional stream to the client: error %v, want %T", err, limit)
	}
}
