// Package webui serves the Studio and the Player of a live session: a page on
// 127.0.0.1 that captures, encodes, decodes and draws with WebCodecs, and a
// WebSocket that connects it to the croc process. Media crosses the socket as
// binary frames [1B track | 1B flags | 4B TsOffsetMs (big-endian) | bytes];
// everything else is JSON text with a "type" field.
package webui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/websocket"

	log "github.com/schollz/croc/v11/src/logger"
)

//go:embed assets
var assets embed.FS

// Roles of the page.
const (
	RoleHost   = "host"
	RoleViewer = "viewer"
)

const (
	// frameHeader is the size of the header of a binary frame.
	frameHeader = 6
	// maxMessage bounds one WebSocket message: a 720p keyframe is far below.
	maxMessage = 4 << 20
	// peerQueue bounds the messages waiting for one page.
	peerQueue = 1024
	// maxSnapshot bounds a JPEG snapshot sent by the page.
	maxSnapshot = maxMessage
)

// Frame is one media frame on the socket.
type Frame struct {
	Track   uint8
	Key     bool
	TsMs    uint32
	Payload []byte
}

// EncodeFrame builds a binary message.
func EncodeFrame(f Frame) []byte {
	b := make([]byte, frameHeader, frameHeader+len(f.Payload))
	b[0] = f.Track
	if f.Key {
		b[1] = 1
	}
	binary.BigEndian.PutUint32(b[2:], f.TsMs)
	return append(b, f.Payload...)
}

// DecodeFrame parses a binary message.
func DecodeFrame(b []byte) (Frame, error) {
	if len(b) <= frameHeader {
		return Frame{}, errors.New("media frame too short")
	}
	if b[1]&^1 != 0 {
		return Frame{}, fmt.Errorf("unknown media flags %#02x", b[1])
	}
	return Frame{Track: b[0], Key: b[1]&1 != 0, TsMs: binary.BigEndian.Uint32(b[2:]), Payload: b[frameHeader:]}, nil
}

// Options configure the page server.
type Options struct {
	// Port on 127.0.0.1; 0 picks a free one.
	Port int
	// MetricsFile, if set, receives one JSON line per player_metrics
	// message and per session event, for the LS-AC tests.
	MetricsFile string
}

// message is one WebSocket message of either kind.
type message struct {
	binary bool
	data   []byte
}

var codec = websocket.Codec{
	Marshal: func(v any) ([]byte, byte, error) {
		m := v.(message)
		if m.binary {
			return m.data, websocket.BinaryFrame, nil
		}
		return m.data, websocket.TextFrame, nil
	},
	Unmarshal: func(data []byte, payloadType byte, v any) error {
		m := v.(*message)
		m.binary, m.data = payloadType == websocket.BinaryFrame, data
		return nil
	},
}

// Peer is one connected page.
type Peer struct {
	out  chan message
	done chan struct{}

	mu      sync.Mutex
	needKey bool // a video frame was dropped: wait for a keyframe
}

func (p *Peer) enqueue(m message) bool {
	select {
	case p.out <- m:
		return true
	case <-p.done:
		return false
	default:
		return false
	}
}

// SendJSON queues a text message for this page.
func (p *Peer) SendJSON(v any) {
	data, err := json.Marshal(v)
	if err == nil {
		p.enqueue(message{data: data})
	}
}

// SendFrame queues a media frame. After a dropped video frame the page gets
// nothing of the video track until the next keyframe, which it can decode.
func (p *Peer) SendFrame(f Frame) {
	video := f.Track != 0
	p.mu.Lock()
	defer p.mu.Unlock()
	if video && p.needKey {
		if !f.Key {
			return
		}
		p.needKey = false
	}
	if !p.enqueue(message{binary: true, data: EncodeFrame(f)}) && video {
		p.needKey = true
	}
}

// Server serves the page and its WebSocket.
type Server struct {
	role     string
	token    string
	listener net.Listener
	http     *http.Server
	origins  map[string]bool
	hosts    map[string]bool

	// OnConnect runs for a new page before it receives broadcasts. It must
	// call register, after queueing what the page needs first.
	OnConnect func(p *Peer, register func())
	// OnJSON and OnFrame receive what the page sends.
	OnJSON  func(p *Peer, kind string, raw []byte)
	OnFrame func(Frame)

	mu        sync.Mutex
	peers     map[*Peer]struct{}
	sockets   map[*websocket.Conn]struct{}
	closed    bool
	connected chan struct{}
	once      sync.Once

	metricsMu sync.Mutex
	metrics   *os.File
	snapshots int
}

// New listens on 127.0.0.1 and prepares the page for role.
func New(role string, opts Options) (*Server, error) {
	if role != RoleHost && role != RoleViewer {
		return nil, fmt.Errorf("unknown page role %q", role)
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(opts.Port)))
	if err != nil {
		return nil, fmt.Errorf("listen for the live page: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	s := &Server{
		role: role, token: hex.EncodeToString(raw), listener: listener,
		peers: make(map[*Peer]struct{}), sockets: make(map[*websocket.Conn]struct{}), connected: make(chan struct{}),
		origins: map[string]bool{
			fmt.Sprintf("http://127.0.0.1:%d", port): true,
			fmt.Sprintf("http://localhost:%d", port): true,
		},
		hosts: map[string]bool{
			fmt.Sprintf("127.0.0.1:%d", port): true,
			fmt.Sprintf("localhost:%d", port): true,
		},
	}
	if opts.MetricsFile != "" {
		if s.metrics, err = os.OpenFile(opts.MetricsFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err != nil {
			_ = listener.Close()
			return nil, fmt.Errorf("open metrics file: %w", err)
		}
	}
	static, err := fs.Sub(assets, "assets")
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/ws", websocket.Server{Handshake: s.handshake, Handler: s.serveSocket})
	files := http.FileServerFS(static)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/live.js" && r.URL.Path != "/live.css" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; connect-src 'self'; img-src 'self' data: blob:; media-src 'self' blob: mediastream:; style-src 'self' 'unsafe-inline'; object-src 'none'; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if r.URL.Path == "/" {
			r = r.Clone(r.Context())
			r.URL.Path = "/live.html"
			data, _ := fs.ReadFile(static, "live.html")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(data)
			return
		}
		files.ServeHTTP(w, r)
	})
	s.http = &http.Server{
		Handler:           s.checkHost(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		if err := s.http.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Debugf("live page server: %v", err)
		}
	}()
	return s, nil
}

// checkHost refuses requests whose Host header is not the loopback address
// the page lives on, so that a DNS-rebinding site cannot reach the server.
func (s *Server) checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.hosts[r.Host] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// handshake admits only the page itself: its origin, and the token that only
// the printed URL carries.
func (s *Server) handshake(config *websocket.Config, r *http.Request) error {
	if !s.origins[r.Header.Get("Origin")] {
		return errors.New("forbidden origin")
	}
	token := r.URL.Query().Get("token")
	if subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) != 1 {
		return errors.New("bad token")
	}
	return nil
}

// URL is the address of the page, with its token.
func (s *Server) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/?token=%s", s.Port(), s.token)
}

// Port is the TCP port of the page.
func (s *Server) Port() int { return s.listener.Addr().(*net.TCPAddr).Port }

// Connected is closed when the first page has connected.
func (s *Server) Connected() <-chan struct{} { return s.connected }

func (s *Server) serveSocket(ws *websocket.Conn) {
	ws.MaxPayloadBytes = maxMessage
	ws.PayloadType = websocket.BinaryFrame
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		_ = ws.Close()
		return
	}
	s.sockets[ws] = struct{}{}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.sockets, ws)
		s.mu.Unlock()
		_ = ws.Close()
	}()
	p := &Peer{out: make(chan message, peerQueue), done: make(chan struct{})}
	defer close(p.done)
	register := func() {
		s.mu.Lock()
		s.peers[p] = struct{}{}
		s.mu.Unlock()
	}
	if s.OnConnect != nil {
		s.OnConnect(p, register)
	} else {
		register()
	}
	defer func() {
		s.mu.Lock()
		delete(s.peers, p)
		s.mu.Unlock()
	}()
	s.once.Do(func() { close(s.connected) })

	go func() {
		for {
			select {
			case m := <-p.out:
				_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := codec.Send(ws, m); err != nil {
					_ = ws.Close()
					return
				}
			case <-p.done:
				return
			}
		}
	}()
	for {
		var m message
		if err := codec.Receive(ws, &m); err != nil {
			return
		}
		if m.binary {
			f, err := DecodeFrame(m.data)
			if err != nil {
				log.Debugf("live page: %v", err)
				continue
			}
			if s.OnFrame != nil {
				s.OnFrame(f)
			}
			continue
		}
		var head struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(m.data, &head); err != nil || head.Type == "" {
			continue
		}
		switch head.Type {
		case "player_metrics", "page_event":
			s.Record(json.RawMessage(m.data))
		case "snapshot":
			s.saveSnapshot(m.data)
		default:
			if s.OnJSON != nil {
				s.OnJSON(p, head.Type, m.data)
			}
		}
	}
}

// BroadcastJSON sends a text message to every page.
func (s *Server) BroadcastJSON(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.peers {
		p.enqueue(message{data: data})
	}
}

// BroadcastFrame sends a media frame to every page.
func (s *Server) BroadcastFrame(f Frame) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for p := range s.peers {
		p.SendFrame(f)
	}
}

// Record appends one JSON line to the metrics file, with the time it was
// written. v is a JSON object.
func (s *Server) Record(v any) {
	if s.metrics == nil {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	var fields map[string]any
	if json.Unmarshal(data, &fields) != nil {
		return
	}
	fields["recv_wall_ms"] = time.Now().UnixMilli()
	fields["role"] = s.role
	line, err := json.Marshal(fields)
	if err != nil {
		return
	}
	s.metricsMu.Lock()
	defer s.metricsMu.Unlock()
	_, _ = s.metrics.Write(append(line, '\n'))
}

// saveSnapshot writes a JPEG the page captured next to the metrics file.
func (s *Server) saveSnapshot(raw []byte) {
	if s.metrics == nil || len(raw) > maxSnapshot {
		return
	}
	result := map[string]any{"type": "snapshot", "bytes": len(raw), "saved": false}
	defer s.Record(result)
	var m struct {
		Name    string `json:"name"`
		DataURL string `json:"data_url"`
	}
	if json.Unmarshal(raw, &m) != nil {
		return
	}
	result["name"] = m.Name
	data, ok := strings.CutPrefix(m.DataURL, "data:image/jpeg;base64,")
	if !ok {
		return
	}
	jpeg, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return
	}
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, strings.ToLower(m.Name))
	s.metricsMu.Lock()
	s.snapshots++
	n := s.snapshots
	s.metricsMu.Unlock()
	if n > 20 {
		return
	}
	base := strings.TrimSuffix(s.metrics.Name(), filepath.Ext(s.metrics.Name()))
	result["saved"] = os.WriteFile(fmt.Sprintf("%s-snapshot-%s.jpg", base, name), jpeg, 0o600) == nil
}

// Close stops the server.
func (s *Server) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = s.http.Shutdown(ctx)
	_ = s.http.Close()
	s.mu.Lock()
	s.closed = true
	for ws := range s.sockets {
		_ = ws.Close()
	}
	s.mu.Unlock()
	if s.metrics != nil {
		s.metricsMu.Lock()
		_ = s.metrics.Close()
		s.metricsMu.Unlock()
	}
}
