package webui

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func newTestServer(t *testing.T, opts Options) *Server {
	t.Helper()
	s, err := New(RoleViewer, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func dialPage(s *Server, origin, token string) (*websocket.Conn, error) {
	url := fmt.Sprintf("ws://127.0.0.1:%d/ws?token=%s", s.Port(), token)
	config, err := websocket.NewConfig(url, origin)
	if err != nil {
		return nil, err
	}
	return websocket.DialConfig(config)
}

func pageOrigin(s *Server) string { return fmt.Sprintf("http://127.0.0.1:%d", s.Port()) }

func TestFrameRoundTrip(t *testing.T) {
	f := Frame{Track: 2, Key: true, TsMs: 0x01020304, Payload: []byte{0, 0, 0, 1, 0x67}}
	wire := EncodeFrame(f)
	if !bytes.Equal(wire[:6], []byte{2, 1, 1, 2, 3, 4}) {
		t.Fatalf("header = % x", wire[:6])
	}
	got, err := DecodeFrame(wire)
	if err != nil || got.Track != f.Track || !got.Key || got.TsMs != f.TsMs || !bytes.Equal(got.Payload, f.Payload) {
		t.Fatalf("DecodeFrame = %+v, %v", got, err)
	}
	for _, bad := range [][]byte{nil, {1, 0, 0, 0, 0, 0}, {1, 2, 0, 0, 0, 0, 9}} {
		if _, err := DecodeFrame(bad); err == nil {
			t.Fatalf("DecodeFrame(% x) accepted", bad)
		}
	}
}

func TestSocketRefusesForeignOrigin(t *testing.T) {
	s := newTestServer(t, Options{})
	for _, origin := range []string{"http://evil.example", "http://127.0.0.1:1", "null"} {
		if ws, err := dialPage(s, origin, s.token); err == nil {
			ws.Close()
			t.Fatalf("origin %q was accepted", origin)
		}
	}
}

func TestSocketRefusesWrongToken(t *testing.T) {
	s := newTestServer(t, Options{})
	for _, token := range []string{"", "00", strings.Repeat("0", 32), s.token[:31] + "x"} {
		if ws, err := dialPage(s, pageOrigin(s), token); err == nil {
			ws.Close()
			t.Fatalf("token %q was accepted", token)
		}
	}
}

func TestPageRefusesForeignHost(t *testing.T) {
	s := newTestServer(t, Options{})
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/", s.Port()), nil)
	req.Host = "attacker.example"
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("foreign Host header: status %d", resp.StatusCode)
	}
	resp, err = http.Get(fmt.Sprintf("http://localhost:%d/", s.Port()))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("page: status %d, CSP %q", resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
	}
}

func TestSocketCarriesFramesAndJSON(t *testing.T) {
	dir := t.TempDir()
	s := newTestServer(t, Options{MetricsFile: filepath.Join(dir, "m.jsonl")})
	frames := make(chan Frame, 1)
	texts := make(chan string, 1)
	s.OnFrame = func(f Frame) { frames <- f }
	s.OnJSON = func(p *Peer, kind string, raw []byte) { texts <- kind }
	s.OnConnect = func(p *Peer, register func()) {
		p.SendJSON(map[string]any{"type": "init", "role": RoleViewer})
		register()
	}
	ws, err := dialPage(s, pageOrigin(s), s.token)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	var init string
	if err := websocket.Message.Receive(ws, &init); err != nil || !strings.Contains(init, `"init"`) {
		t.Fatalf("init = %q, %v", init, err)
	}

	sent := Frame{Track: 1, Key: true, TsMs: 1234, Payload: []byte("annex-b")}
	if err := websocket.Message.Send(ws, EncodeFrame(sent)); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-frames:
		if got.Track != 1 || !got.Key || got.TsMs != 1234 || string(got.Payload) != "annex-b" {
			t.Fatalf("frame = %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no frame")
	}
	if err := websocket.Message.Send(ws, `{"type":"send_chat","text":"hi"}`); err != nil {
		t.Fatal(err)
	}
	if err := websocket.Message.Send(ws, `{"type":"player_metrics","frames_drawn":30}`); err != nil {
		t.Fatal(err)
	}
	select {
	case kind := <-texts:
		if kind != "send_chat" {
			t.Fatalf("kind = %q", kind)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no text message")
	}

	// A broadcast reaches the page; a delta frame after a dropped one does not.
	s.BroadcastFrame(Frame{Track: 2, Key: true, TsMs: 7, Payload: []byte{1}})
	var raw []byte
	if err := websocket.Message.Receive(ws, &raw); err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeFrame(raw); err != nil || got.Track != 2 || got.TsMs != 7 {
		t.Fatalf("broadcast frame = %+v, %v", got, err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, _ := os.ReadFile(filepath.Join(dir, "m.jsonl"))
		if strings.Contains(string(data), `"frames_drawn":30`) && strings.Contains(string(data), `"recv_wall_ms"`) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("player_metrics was not recorded")
}

func TestPeerWaitsForKeyframeAfterDrop(t *testing.T) {
	p := &Peer{out: make(chan message, 1), done: make(chan struct{})}
	p.SendFrame(Frame{Track: 1, Key: true, Payload: []byte{1}})
	p.SendFrame(Frame{Track: 1, Payload: []byte{2}}) // queue full: dropped
	<-p.out
	p.SendFrame(Frame{Track: 1, Payload: []byte{3}}) // undecodable now
	select {
	case m := <-p.out:
		t.Fatalf("delta frame after a drop was sent: % x", m.data)
	default:
	}
	p.SendFrame(Frame{Track: 1, Key: true, Payload: []byte{4}})
	if m := <-p.out; m.data[len(m.data)-1] != 4 {
		t.Fatalf("keyframe not sent: % x", m.data)
	}
}
