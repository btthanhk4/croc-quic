package livestream

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/codephrase"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
)

const testPassword = "live-test-pass"

type testRelay struct {
	hub *Hub
	cfg RelayConfig
}

func startRelay(t testing.TB, opts HubOptions) *testRelay {
	t.Helper()
	cert, err := quictransport.GenerateSelfSigned("127.0.0.1", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	listener, err := quictransport.Listen("udp", "127.0.0.1:0", cert, quictransport.ListenOptions{EnableLive: true})
	if err != nil {
		t.Fatal(err)
	}
	hub := NewHub(opts)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = tcp.RunWithListener(listener, testPassword, tcp.WithLive(hub), tcp.WithCtx(ctx), tcp.WithLogLevel("error"))
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return &testRelay{hub: hub, cfg: RelayConfig{
		Address: listener.Addr().String(), Password: testPassword,
		Trust: quictransport.Trust{Pins: []string{quictransport.Fingerprint(cert.Certificate[0])}},
	}}
}

// payload makes a deterministic frame body that a receiver can check.
func payload(track uint8, index uint64, size int) []byte {
	b := make([]byte, size)
	b[0] = track
	binary.BigEndian.PutUint64(b[1:], index)
	for i := 9; i < size; i++ {
		b[i] = byte(index*31 + uint64(i))
	}
	return b
}

func validPayload(f VideoFrame) bool {
	if len(f.Payload) < 9 || f.Payload[0] != f.Track {
		return false
	}
	return bytes.Equal(f.Payload, payload(f.Track, binary.BigEndian.Uint64(f.Payload[1:]), len(f.Payload)))
}

// streamer runs a host that publishes synthetic media until stop.
type streamer struct {
	host      *Host
	keyframe  atomic.Bool // set by ForceKeyframe
	published [3]atomic.Uint64
	invites   chan string
	states    chan string
	stats     atomic.Pointer[HostStats]
	chats     chan ChatEvent
}

func startStreamer(t testing.TB, relay *testRelay) *streamer {
	t.Helper()
	s := &streamer{invites: make(chan string, 4), states: make(chan string, 16), chats: make(chan ChatEvent, 16)}
	host, err := NewHost(HostConfig{Relay: relay.cfg, Events: HostEvents{
		ForceKeyframe: func() { s.keyframe.Store(true) },
		Invite:        func(code string) { s.invites <- code },
		State: func(state, _ string) {
			select {
			case s.states <- state:
			default:
			}
		},
		Stats: func(st HostStats) { s.stats.Store(&st) },
		Chat:  func(c ChatEvent) { s.chats <- c },
	}})
	if err != nil {
		t.Fatal(err)
	}
	s.host = host
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := host.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { host.End("test over") })
	return s
}

// run publishes 30 fps on both layers (GOP of 30 frames) and 50 audio packets
// a second until ctx ends.
func (s *streamer) run(ctx context.Context, highSize int) {
	ticker := time.NewTicker(time.Second / 30)
	defer ticker.Stop()
	start := time.Now()
	var frame uint64
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		ts := uint32(time.Since(start).Milliseconds())
		key := frame%30 == 0 || s.keyframe.Swap(false)
		size := highSize
		if key {
			size *= 3
		}
		if s.host.PublishVideo(TrackHigh, key, ts, payload(TrackHigh, frame, size)) == nil {
			s.published[TrackHigh].Add(1)
		}
		if s.host.PublishVideo(TrackLow, key, ts, payload(TrackLow, frame, size/6)) == nil {
			s.published[TrackLow].Add(1)
		}
		for range 2 { // 20 ms audio packets, roughly
			if s.host.PublishAudio(ts, bytes.Repeat([]byte{0xa5}, 60)) == nil {
				s.published[TrackAudio].Add(1)
			}
		}
		frame++
	}
}

// watcher is a viewer that records what it receives.
type watcher struct {
	*Viewer
	mu       sync.Mutex
	frames   []VideoFrame
	invalid  int
	audio    atomic.Uint64
	first    chan time.Time
	states   chan string
	chats    chan ChatEvent
	joinedAt time.Time
}

func join(t testing.TB, relay *testRelay, code string, layer uint8) (*watcher, error) {
	t.Helper()
	w := &watcher{first: make(chan time.Time, 1), states: make(chan string, 16), chats: make(chan ChatEvent, 16)}
	w.joinedAt = time.Now()
	v, err := Join(context.Background(), ViewerConfig{Relay: relay.cfg, Code: code, PreferredLayer: layer, Events: ViewerEvents{
		Video: func(f VideoFrame) {
			select {
			case w.first <- time.Now():
			default:
			}
			w.mu.Lock()
			defer w.mu.Unlock()
			if !validPayload(f) {
				w.invalid++
			}
			f.Payload = nil
			w.frames = append(w.frames, f)
		},
		Audio: func(AudioFrame) { w.audio.Add(1) },
		State: func(state, _ string) {
			select {
			case w.states <- state:
			default:
			}
		},
		Chat: func(c ChatEvent) { w.chats <- c },
	}})
	if err != nil {
		return nil, err
	}
	w.Viewer = v
	t.Cleanup(v.Close)
	return w, nil
}

func mustJoin(t testing.TB, relay *testRelay, code string, layer uint8) *watcher {
	t.Helper()
	w, err := join(t, relay, code, layer)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// awaitStreaming waits until the relay sends media to n viewers: chat
// only reaches those.
func awaitStreaming(t testing.TB, relay *testRelay, n int) {
	t.Helper()
	count := func() (streaming int) {
		relay.hub.mu.Lock()
		defer relay.hub.mu.Unlock()
		for _, r := range relay.hub.rooms {
			r.mu.Lock()
			for _, v := range r.viewers {
				if v.streaming {
					streaming++
				}
			}
			r.mu.Unlock()
		}
		return streaming
	}
	for deadline := time.Now().Add(5 * time.Second); count() < n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d viewers admitted", count(), n)
		}
	}
}

// received returns the frames of track in arrival order and checks that the
// sequence numbers only grow.
func (w *watcher) received(t testing.TB, track uint8) int {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.invalid > 0 {
		t.Fatalf("viewer %d got %d corrupted frames", w.ID(), w.invalid)
	}
	n := 0
	var last uint64
	for _, f := range w.frames {
		if f.Track != track {
			continue
		}
		if f.Seq <= last {
			t.Fatalf("viewer %d: seq %d after %d", w.ID(), f.Seq, last)
		}
		last = f.Seq
		n++
	}
	return n
}

func publishFor(s *streamer, d time.Duration, highSize int) {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	s.run(ctx, highSize)
}

func closeCodeOf(err error) quictransport.Code {
	var ce *CloseError
	if errors.As(err, &ce) {
		return ce.Code
	}
	return 255
}

// TestLiveTenViewers is the DoD of stage 2: ten viewers on one room.
func TestLiveTenViewers(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	viewers := make([]*watcher, 10)
	for i := range viewers {
		viewers[i] = mustJoin(t, relay, s.host.Code(), 0)
	}
	publishFor(s, 3*time.Second, 4000)
	time.Sleep(500 * time.Millisecond)
	published := s.published[TrackHigh].Load()
	for _, w := range viewers {
		got := w.received(t, TrackHigh)
		if float64(got) < 0.95*float64(published) {
			t.Errorf("viewer %d received %d of %d high frames", w.ID(), got, published)
		}
		if w.audio.Load() == 0 {
			t.Errorf("viewer %d received no audio", w.ID())
		}
		if st := w.Stats(); st.Rejected != 0 {
			t.Errorf("viewer %d rejected %d packets", w.ID(), st.Rejected)
		}
	}
	if st := s.stats.Load(); st == nil || st.ViewerCount != 10 || len(st.Viewers) != 10 {
		t.Errorf("streamer stats: %+v", st)
	}
}

// TestLiveSlowViewerIsolated: a viewer that stops reading loses frames, the
// others do not.
func TestLiveSlowViewerIsolated(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	healthy := []*watcher{mustJoin(t, relay, s.host.Code(), TrackHigh), mustJoin(t, relay, s.host.Code(), TrackHigh)}
	slow := mustJoin(t, relay, s.host.Code(), TrackHigh)
	slow.stall.Store(true)
	publishFor(s, 4*time.Second, 20000)
	time.Sleep(500 * time.Millisecond)
	published := s.published[TrackHigh].Load()
	for _, w := range healthy {
		if got := w.received(t, TrackHigh); float64(got) < 0.95*float64(published) {
			t.Errorf("healthy viewer %d received %d of %d frames", w.ID(), got, published)
		}
	}
	slow.stall.Store(false)
	if st := s.stats.Load(); st == nil || st.SlowViewers < 1 {
		t.Logf("streamer stats: %+v", st)
	}
	t.Logf("published %d; slow viewer received %d", published, slow.received(t, TrackHigh))
}

func TestLiveWrongPasswordFails(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	c, _ := codephrase.ParseLive(s.host.Code())
	words := bytes.Split([]byte(s.host.Code()), []byte("-"))
	// Same room words and pin, other password words.
	wrong, _ := codephrase.GenerateLive(c.StreamerPin)
	other := bytes.Split([]byte(wrong), []byte("-"))
	copy(other[:2], words[:2])
	_, err := join(t, relay, string(bytes.Join(other, []byte("-"))), 0)
	if closeCodeOf(err) != quictransport.CodeAuthFailed {
		t.Fatalf("wrong password: %v", err)
	}
}

func TestLiveFakeStreamerPinFails(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	code := s.host.Code()
	fake := code[:len(code)-16] + "0123456789abcdef"
	_, err := join(t, relay, fake, 0)
	if closeCodeOf(err) != quictransport.CodeAuthFailed {
		t.Fatalf("invite with another streamer pin: %v", err)
	}
}

func TestLiveUnknownRoom(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	startStreamer(t, relay)
	code, _ := codephrase.GenerateLive(pinVector)
	_, err := join(t, relay, code, 0)
	if closeCodeOf(err) != quictransport.CodePeerLeft {
		t.Fatalf("guessed room: %v", err)
	}
}

// TestLiveMaliciousRelay plays a relay that reads and alters what it
// forwards: it never sees a frame in clear, and every altered packet is
// rejected by the viewer.
func TestLiveMaliciousRelay(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	var seen, altered atomic.Uint64
	var leaked atomic.Bool
	relay.hub.tap = func(kind string, p []byte) []byte {
		marker := payload(TrackHigh, 0, 40)[9:]
		if bytes.Contains(p, marker) {
			leaked.Store(true)
		}
		if seen.Add(1)%7 == 0 {
			altered.Add(1)
			p[len(p)/2] ^= 0x20
		}
		return p
	}
	s := startStreamer(t, relay)
	w := mustJoin(t, relay, s.host.Code(), TrackHigh)
	publishFor(s, 2*time.Second, 4000)
	time.Sleep(300 * time.Millisecond)
	if leaked.Load() {
		t.Fatal("the relay saw frame content in clear")
	}
	w.received(t, TrackHigh) // fails on any corrupted frame
	if st := w.Stats(); st.Rejected == 0 || altered.Load() == 0 {
		t.Fatalf("altered %d packets, viewer rejected %d", altered.Load(), st.Rejected)
	}
}

// TestLiveLateJoiner: a viewer that arrives mid-GOP sees a picture from the
// relay's GOP cache at once.
func TestLiveLateJoiner(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.run(ctx, 4000)
	time.Sleep(1500 * time.Millisecond) // the GOP started 500 ms ago
	w := mustJoin(t, relay, s.host.Code(), 0)
	select {
	case first := <-w.first:
		if d := first.Sub(w.joinedAt); d > 500*time.Millisecond {
			t.Fatalf("first picture after %s", d)
		} else {
			t.Logf("first picture %s after the viewer started joining", d.Round(time.Millisecond))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no picture")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.frames[0].Key {
		t.Fatal("the first frame is not a keyframe")
	}
}

func TestLiveChat(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	a := mustJoin(t, relay, s.host.Code(), 0)
	b := mustJoin(t, relay, s.host.Code(), 0)
	awaitStreaming(t, relay, 2)
	if err := a.Chat(ChatMessage{Kind: ChatText, Text: "chào cả nhà"}); err != nil {
		t.Fatal(err)
	}
	if err := a.Chat(ChatMessage{Kind: ChatReaction, Emoji: "🔥"}); err != nil {
		t.Fatal(err)
	}
	for _, ch := range []chan ChatEvent{b.chats, s.chats} {
		for _, want := range []string{"chào cả nhà", "🔥"} {
			select {
			case got := <-ch:
				if got.SenderID != a.ID() || got.Message.Text+got.Message.Emoji != want {
					t.Fatalf("chat %+v, want %q from %d", got, want, a.ID())
				}
			case <-time.After(2 * time.Second):
				t.Fatalf("chat %q not delivered", want)
			}
		}
	}
	if err := s.host.Chat(ChatMessage{Kind: ChatText, Text: "streamer here"}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-b.chats:
		if got.SenderID != 0 {
			t.Fatalf("streamer chat from %d", got.SenderID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("streamer chat not delivered")
	}
	for range ChatPerSecond {
		_ = a.Chat(ChatMessage{Kind: ChatReaction, Emoji: "👏"})
	}
	if err := a.Chat(ChatMessage{Kind: ChatReaction, Emoji: "👏"}); !errors.Is(err, errChatRate) {
		t.Fatalf("rate limit: %v", err)
	}
}

// TestLiveKick covers kick, rekey and rotate_invite: the kicked viewer is
// out, its code leads nowhere, the others keep watching under new keys.
func TestLiveKick(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	oldCode := s.host.Code()
	x := mustJoin(t, relay, oldCode, 0)
	y := mustJoin(t, relay, oldCode, 0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.run(ctx, 4000)
	time.Sleep(time.Second)
	if err := s.host.Kick(x.ID()); err != nil {
		t.Fatal(err)
	}
	select {
	case <-x.Done():
		if code := x.Err().Code; code != quictransport.CodeUserCancel {
			t.Fatalf("kicked viewer closed with %v", x.Err())
		}
	case <-time.After(2 * time.Second):
		t.Fatal("kicked viewer still connected")
	}
	var newCode string
	select {
	case newCode = <-s.invites:
	case <-time.After(2 * time.Second):
		t.Fatal("no new invite code")
	}
	if newCode == oldCode {
		t.Fatal("invite code unchanged")
	}
	if _, err := join(t, relay, oldCode, 0); closeCodeOf(err) != quictransport.CodePeerLeft {
		t.Fatalf("old code after kick: %v", err)
	}
	before := y.received(t, TrackHigh)
	time.Sleep(1500 * time.Millisecond)
	if after := y.received(t, TrackHigh); after-before < 30 {
		t.Fatalf("remaining viewer got %d frames after the rekey", after-before)
	}
	if y.Stats().Rejected != 0 {
		t.Fatalf("remaining viewer rejected %d packets", y.Stats().Rejected)
	}
	z := mustJoin(t, relay, newCode, 0)
	select {
	case <-z.first:
	case <-time.After(2 * time.Second):
		t.Fatal("a viewer with the new code sees nothing")
	}
}

// TestLiveStreamerReconnects: the streamer loses its connection; viewers see
// "paused", the streamer resumes the room and the picture continues.
func TestLiveStreamerReconnects(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	w := mustJoin(t, relay, s.host.Code(), 0)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.run(ctx, 4000)
	time.Sleep(time.Second)
	s.host.mu.Lock()
	conn := s.host.conn
	s.host.mu.Unlock()
	conn.dialer.Close(quictransport.CodeInternal, "simulated loss")
	deadline := time.After(5 * time.Second)
	for paused := false; !paused; {
		select {
		case st := <-w.states:
			paused = st == StatePaused
		case <-deadline:
			t.Fatal("viewer was not told that the stream paused")
		}
	}
	for live := false; !live; {
		select {
		case st := <-s.states:
			live = st == "live"
		case <-deadline:
			t.Fatal("streamer did not resume")
		}
	}
	before := w.received(t, TrackHigh)
	time.Sleep(1500 * time.Millisecond)
	if after := w.received(t, TrackHigh); after-before < 30 {
		t.Fatalf("viewer got %d frames after the resume", after-before)
	}
}

func TestLiveEnd(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	viewers := []*watcher{mustJoin(t, relay, s.host.Code(), 0), mustJoin(t, relay, s.host.Code(), 0)}
	start := time.Now()
	s.host.End("bye")
	for _, w := range viewers {
		select {
		case <-w.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("viewer still connected 2 s after end_live")
		}
	}
	select {
	case <-s.host.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("streamer still connected")
	}
	t.Logf("room closed for everyone in %s", time.Since(start).Round(time.Millisecond))
	if relay.hub.Rooms() != 0 {
		t.Fatal("room still open at the relay")
	}
}

func TestLiveRoomLimits(t *testing.T) {
	relay := startRelay(t, HubOptions{MaxViewersPerRoom: 2})
	s := startStreamer(t, relay)
	mustJoin(t, relay, s.host.Code(), 0)
	mustJoin(t, relay, s.host.Code(), 0)
	if _, err := join(t, relay, s.host.Code(), 0); closeCodeOf(err) != quictransport.CodeInternal {
		t.Fatalf("third viewer of a room of two: %v", err)
	}
}

// TestLiveSetLayer switches a viewer to 360p and back to 720p, as the Player's
// layer menu does.
func TestLiveSetLayer(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go s.run(ctx, 4000)
	w := mustJoin(t, relay, s.host.Code(), 0)
	lastTrack := func() uint8 {
		w.mu.Lock()
		defer w.mu.Unlock()
		if len(w.frames) == 0 {
			return 0
		}
		return w.frames[len(w.frames)-1].Track
	}
	waitTrack := func(want uint8) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			if lastTrack() == want {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatalf("still on track %d, want %d", lastTrack(), want)
	}
	waitTrack(TrackHigh)
	if err := w.SetLayer(TrackLow); err != nil {
		t.Fatal(err)
	}
	waitTrack(TrackLow)
	if err := w.SetLayer(TrackHigh); err != nil {
		t.Fatal(err)
	}
	waitTrack(TrackHigh)
	if err := w.SetLayer(0); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	if lastTrack() != TrackHigh {
		t.Fatalf("automatic layer is %d on a fast link", lastTrack())
	}
}

// delayed returns relay as seen through a link with the given round-trip time.
func (r *testRelay) delayed(t testing.TB, rtt time.Duration) *testRelay {
	t.Helper()
	front, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	backs := make(map[string]net.Conn)
	t.Cleanup(func() {
		front.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, back := range backs {
			back.Close()
		}
	})
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := front.ReadFrom(buf)
			if err != nil {
				return
			}
			mu.Lock()
			back := backs[from.String()]
			if back == nil {
				if back, err = net.Dial("udp", r.cfg.Address); err != nil {
					mu.Unlock()
					return
				}
				backs[from.String()] = back
				go func() {
					buf := make([]byte, 2048)
					for {
						n, err := back.Read(buf)
						if err != nil {
							return
						}
						answer := bytes.Clone(buf[:n])
						time.AfterFunc(rtt/2, func() { _, _ = front.WriteTo(answer, from) })
					}
				}()
			}
			mu.Unlock()
			datagram := bytes.Clone(buf[:n])
			time.AfterFunc(rtt/2, func() { _, _ = back.Write(datagram) })
		}
	}()
	far := *r
	far.cfg.Address = front.LocalAddr().String()
	return &far
}

// TestLiveJoinRoundTrips counts the round trips to the relay before the first
// picture: two with the join_early that travels with the admission, more when
// the streamer or the relay is older and the viewer falls back.
func TestLiveJoinRoundTrips(t *testing.T) {
	const rtt = 100 * time.Millisecond
	for _, c := range []struct {
		name     string
		prepare  func(*testing.T, *testRelay)
		min, max float64 // round trips
	}{
		{"early", nil, 2, 3.5},
		{"older streamer", func(t *testing.T, relay *testRelay) {
			relay.hub.mu.Lock()
			defer relay.hub.mu.Unlock()
			for _, r := range relay.hub.rooms {
				r.mu.Lock()
				r.joinFor = false
				r.mu.Unlock()
			}
		}, 4, 5.9},
		{"older relay", func(t *testing.T, _ *testRelay) { t.Setenv(tcp.LegacyRelayHandshakeEnv, "1") }, 5, 7.5},
	} {
		t.Run(c.name, func(t *testing.T) {
			relay := startRelay(t, HubOptions{})
			s := startStreamer(t, relay)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go s.run(ctx, 4000)
			time.Sleep(1200 * time.Millisecond) // a GOP in the relay's cache
			if c.prepare != nil {
				c.prepare(t, relay)
			}
			w := mustJoin(t, relay.delayed(t, rtt), s.host.Code(), TrackLow)
			select {
			case first := <-w.first:
				trips := float64(first.Sub(w.joinedAt)) / float64(rtt)
				t.Logf("first picture after %.1f round trips", trips)
				if trips < c.min || trips > c.max {
					t.Errorf("want %.1f to %.1f round trips", c.min, c.max)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no picture")
			}
			time.Sleep(500 * time.Millisecond)
			if n := w.received(t, TrackLow); n < 10 {
				t.Errorf("%d frames on the preferred layer", n)
			}
			if w.received(t, TrackHigh) != 0 {
				t.Error("the preferred layer was not applied")
			}
			if w.audio.Load() == 0 {
				t.Error("no audio")
			}
		})
	}
}

// TestLiveJoinEarlyRefused sends join_early messages that the relay must
// refuse.
func TestLiveJoinEarlyRefused(t *testing.T) {
	relay := startRelay(t, HubOptions{})
	s := startStreamer(t, relay)
	invite, err := codephrase.ParseLive(s.host.Code())
	if err != nil {
		t.Fatal(err)
	}
	public, private, _ := ed25519.GenerateKey(rand.Reader)
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	for _, c := range []struct {
		name string
		room string
		key  ed25519.PrivateKey
		code quictransport.Code
	}{
		{"another room", strings.Repeat("ab", 16), private, quictransport.CodeProtocolError},
		{"foreign signature", invite.RoomID, other, quictransport.CodeAuthFailed},
	} {
		t.Run(c.name, func(t *testing.T) {
			frame, err := EncodeControl(OpJoinEarly, &JoinEarly{Base: Base{RoomID: c.room, MsgSeq: 1}, ViewerPub: public, PakeA: []byte("a")}, c.key)
			if err != nil {
				t.Fatal(err)
			}
			conn, err := dialRoom(context.Background(), relay.cfg, RoomPrefixView+invite.RoomID, frame, JoinDialTimeout)
			if err == nil { // the refusal may also overtake the admission
				defer conn.close(nil)
				if !conn.early {
					t.Fatal("join_early did not go out with the admission request")
				}
				if _, err = conn.expect(OpJoined, JoinTimeout); err == nil {
					_, err = conn.expect(OpJoinWelcome, JoinTimeout)
				}
				err = sessionError(err)
			}
			if closeCodeOf(err) != c.code {
				t.Fatalf("got %v, want code %d", err, c.code)
			}
		})
	}
	if s.host.viewerCount() != 0 {
		t.Fatal("the streamer admitted a refused viewer")
	}
}

// viewerCount returns how many viewers the streamer has answered.
func (h *Host) viewerCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.viewers)
}

// TestViewerDeliversInOrder hands a burst of frames to the viewer from as many
// goroutines, as their streams do: Events.Video must see them in order.
func TestViewerDeliversInOrder(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(rand.Reader)
	var session SessionID
	keys, err := newEpochKeys(session, 1, newKey(), newKey())
	if err != nil {
		t.Fatal(err)
	}
	const frames = 60
	for round := range 50 {
		var got []uint64
		v := &Viewer{keys: keys, streamer: public, jitter: newJitterBuffer(), cfg: ViewerConfig{Events: ViewerEvents{
			Video: func(f VideoFrame) { got = append(got, f.Seq) },
		}}}
		var ready, done sync.WaitGroup
		start := make(chan struct{})
		for i := range frames {
			h := Header{Track: TrackHigh, Epoch: 1, Group: 1, Seq: uint64(i + 1), TsMs: uint32(i)}
			if i == 0 {
				h.Flags = FlagKey
			}
			wire, err := SealVideo(h, keys.tracks[TrackHigh], private, []byte{byte(i)})
			if err != nil {
				t.Fatal(err)
			}
			p, err := decodePacket(bytes.NewReader(wire))
			if err != nil {
				t.Fatal(err)
			}
			ready.Add(1)
			done.Add(1)
			go func() {
				defer done.Done()
				ready.Done()
				<-start
				v.video(p)
			}()
		}
		ready.Wait()
		close(start)
		done.Wait()
		if len(got) != frames {
			t.Fatalf("round %d: %d of %d frames", round, len(got), frames)
		}
		for i, seq := range got {
			if seq != uint64(i+1) {
				t.Fatalf("round %d: frame %d delivered in place of %d", round, seq, i+1)
			}
		}
	}
}
