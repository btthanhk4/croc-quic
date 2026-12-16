// Command livebench loads a croc-quic relay with live viewers (LS-AC0) and
// runs the streamer and viewers of the network tests (LS-AC2, LS-AC5).
//
// It publishes synthetic H.264-sized frames: the relay cannot tell them from
// real video, because it only sees ciphertext and the clear header. Every
// frame carries its capture time, so a viewer on the same host measures the
// latency from publishing to the end of its jitter buffer.
//
//	livebench load -relay 127.0.0.1:19010 -pass FILE -pin SHA256 -viewers 50 -duration 60s -out r.json
//	livebench host -relay ... -code-file code.txt -duration 120s -simulcast -out host.jsonl
//	livebench view -relay ... -code-file code.txt -viewers 3 -duration 100s -out view.jsonl
//	livebench relay -listen 127.0.0.1:19010 -pass FILE -cert relay.pem -key relay.key
//
// The relay mode runs the relay code of `croc relay` (src/tcp with the live
// hub) with the limits of a load test: no cap on connections per source.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/schollz/croc/v11/src/livestream"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
)

func relay(ctx context.Context, cfg config) error {
	cert, err := quictransport.LoadServerCertificate(cfg.cert, cfg.key)
	if err != nil {
		return err
	}
	listener, err := quictransport.Listen("udp", cfg.listen, cert, quictransport.ListenOptions{EnableLive: true})
	if err != nil {
		return err
	}
	fmt.Printf("relay on %s, certificate SHA-256 %s\n", listener.Addr(), quictransport.Fingerprint(cert.Certificate[0]))
	hub := livestream.NewHub(livestream.HubOptions{MaxViewersPerRoom: 1000, MaxJoinRate: 100})
	return tcp.RunWithListener(listener, cfg.pass, tcp.WithLive(hub), tcp.WithCtx(ctx), tcp.WithLogLevel("error"),
		tcp.WithMaxPendingHandshakes(1024), tcp.WithMaxPendingHandshakesPerSource(1024))
}

type config struct {
	relay, pass, pin  string
	viewers           int
	duration, warmup  time.Duration
	highBps, lowBps   int
	fps, lowFPS       int
	simulcast         bool
	layer             int
	joinRate          int
	codeFile, outFile string
	label             string
	listen, cert, key string
	kickAfter         time.Duration
	full              int
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: livebench load|host|view [flags]")
		os.Exit(2)
	}
	mode := os.Args[1]
	var cfg config
	fs := flag.NewFlagSet(mode, flag.ExitOnError)
	fs.StringVar(&cfg.relay, "relay", "127.0.0.1:9009", "relay host:port")
	fs.StringVar(&cfg.pass, "pass", "", "relay password, or a file that holds it")
	fs.StringVar(&cfg.pin, "pin", "", "SHA-256 of the relay certificate")
	fs.IntVar(&cfg.viewers, "viewers", 1, "viewers")
	fs.DurationVar(&cfg.duration, "duration", time.Minute, "measured time")
	fs.DurationVar(&cfg.warmup, "warmup", 10*time.Second, "time before measuring")
	fs.IntVar(&cfg.highBps, "high-bps", 2_000_000, "720p layer bitrate")
	fs.IntVar(&cfg.lowBps, "low-bps", 300_000, "360p layer bitrate")
	fs.IntVar(&cfg.fps, "fps", 30, "720p frames per second; one keyframe per second")
	fs.IntVar(&cfg.lowFPS, "low-fps", 24, "360p frames per second")
	fs.BoolVar(&cfg.simulcast, "simulcast", false, "publish the 360p layer too")
	fs.IntVar(&cfg.layer, "layer", 1, "viewer preferred layer (0 auto, 1, 2)")
	fs.IntVar(&cfg.joinRate, "join-rate", 20, "viewer joins per second")
	fs.StringVar(&cfg.codeFile, "code-file", "", "host: write the invite code here; view: read it from here")
	fs.StringVar(&cfg.outFile, "out", "", "result file")
	fs.StringVar(&cfg.label, "label", "", "free text stored with the result")
	fs.StringVar(&cfg.listen, "listen", "127.0.0.1:19010", "relay: UDP address to listen on")
	fs.StringVar(&cfg.cert, "cert", "", "relay: PEM certificate")
	fs.StringVar(&cfg.key, "key", "", "relay: PEM key")
	fs.IntVar(&cfg.full, "full", -1, "load: viewers that authenticate and decrypt (-1: all); the others only count frames (needs -tags livebench)")
	fs.DurationVar(&cfg.kickAfter, "kick-after", 0, "host: kick the viewer with the lowest ID after this time")
	_ = fs.Parse(os.Args[2:])
	log.SetLevel("error")
	if p, err := os.ReadFile(cfg.pass); err == nil {
		cfg.pass = strings.TrimSpace(string(p))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var err error
	switch mode {
	case "load":
		if cfg.full >= 0 && cfg.full < cfg.viewers && !lightAvailable {
			err = errors.New("-full needs a build with -tags livebench")
			break
		}
		err = load(ctx, cfg)
	case "host":
		err = hostOnly(ctx, cfg)
	case "view":
		err = viewOnly(ctx, cfg)
	case "relay":
		err = relay(ctx, cfg)
	default:
		err = fmt.Errorf("unknown mode %q", mode)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "livebench:", err)
		os.Exit(1)
	}
}

func (c config) relayConfig() livestream.RelayConfig {
	return livestream.RelayConfig{Address: c.relay, Password: c.pass, Trust: quictransport.Trust{Pins: []string{c.pin}}}
}

// publisher sends synthetic media at the configured rates.
type publisher struct {
	host      *livestream.Host
	cfg       config
	force     atomic.Bool
	published [3]atomic.Uint64
	bitrates  chan int
}

func (p *publisher) run(ctx context.Context, start time.Time) {
	tick := time.NewTicker(time.Second / time.Duration(p.cfg.fps))
	defer tick.Stop()
	audio := time.NewTicker(20 * time.Millisecond)
	defer audio.Stop()
	high := p.cfg.highBps
	opus := make([]byte, 60) // 24 kbit/s
	for frame := 0; ; {
		select {
		case <-ctx.Done():
			return
		case high = <-p.bitrates:
		case <-audio.C:
			if p.host.PublishAudio(uint32(time.Since(start).Milliseconds()), opus) == nil {
				p.published[0].Add(1)
			}
		case <-tick.C:
			ts := uint32(time.Since(start).Milliseconds())
			key := frame%p.cfg.fps == 0 || p.force.Swap(false)
			// A GOP of fps frames whose keyframe is 3 P-frames.
			size := func(bps, fps int) int {
				n := bps / 8 / (fps + 2)
				if key {
					n *= 3
				}
				return max(n, 64)
			}
			if p.host.PublishVideo(livestream.TrackHigh, key, ts, filler(size(high, p.cfg.fps), frame)) == nil {
				p.published[1].Add(1)
			}
			// The low layer drops frames to its own rate, but keeps the
			// keyframes, so that both layers share their groups.
			if p.cfg.simulcast && (key || frame*p.cfg.lowFPS/p.cfg.fps != (frame-1)*p.cfg.lowFPS/p.cfg.fps) {
				if p.host.PublishVideo(livestream.TrackLow, key, ts, filler(size(p.cfg.lowBps, p.cfg.lowFPS), frame)) == nil {
					p.published[2].Add(1)
				}
			}
			frame++
		}
	}
}

func filler(n, seed int) []byte {
	b := make([]byte, n)
	x := uint32(seed*2654435761 + 1)
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = byte(x)
	}
	return b
}

func startHost(ctx context.Context, cfg config, events livestream.HostEvents) (*livestream.Host, *publisher, error) {
	p := &publisher{cfg: cfg, bitrates: make(chan int, 4)}
	events.ForceKeyframe = func() { p.force.Store(true) }
	events.Bitrate = func(bps int) {
		select {
		case p.bitrates <- bps:
		default:
		}
	}
	host, err := livestream.NewHost(livestream.HostConfig{Relay: cfg.relayConfig(), Events: events})
	if err != nil {
		return nil, nil, err
	}
	p.host = host
	start := time.Now()
	host.SetOrigin(start)
	if err := host.Start(ctx); err != nil {
		return nil, nil, err
	}
	go p.run(ctx, start)
	return host, p, nil
}

// probe is one viewer with its measurements.
type probe struct {
	v       *livestream.Viewer
	joinDur time.Duration
	first   atomic.Int64 // ns from join start to the first frame
	start   time.Time

	mu      sync.Mutex
	latency []float64 // ms, measured frames only
	frames  [3]uint64 // measured frames per track
	measure bool
	light   bool // counts frames without crypto (see -full)
}

func (p *probe) video(f livestream.VideoFrame) {
	now := time.Now()
	p.first.CompareAndSwap(0, int64(now.Sub(p.start)))
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.measure {
		return
	}
	p.frames[f.Track]++
	if p.light {
		return
	}
	origin := p.v.StreamOrigin()
	p.latency = append(p.latency, float64(now.Sub(origin.Add(time.Duration(f.TsMs)*time.Millisecond)).Microseconds())/1000)
}

func joinViewers(ctx context.Context, cfg config, code string, n int) ([]*probe, error) {
	probes := make([]*probe, n)
	var wg sync.WaitGroup
	errs := make(chan error, n)
	pace := time.NewTicker(time.Second / time.Duration(max(cfg.joinRate, 1)))
	defer pace.Stop()
	for i := range probes {
		<-pace.C
		p := &probe{start: time.Now()}
		probes[i] = p
		wg.Go(func() {
			var err error
			for attempt := 0; attempt < 5; attempt++ {
				p.start = time.Now()
				p.v, err = livestream.Join(ctx, livestream.ViewerConfig{
					Relay: cfg.relayConfig(), Code: code, PreferredLayer: uint8(cfg.layer),
					Events: livestream.ViewerEvents{Video: p.video},
				})
				if err == nil {
					p.joinDur = time.Since(p.start)
					if cfg.full >= 0 && i >= cfg.full {
						makeLight(p.v)
						p.light = true
					}
					return
				}
				time.Sleep(time.Second)
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	if err := <-errs; err != nil {
		return probes, fmt.Errorf("a viewer could not join: %w", err)
	}
	return probes, nil
}

func percentile(sorted []float64, q float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[min(int(q*float64(len(sorted))), len(sorted)-1)]
}

type summary struct {
	Label           string         `json:"label"`
	FullViewers     int            `json:"full_viewers"`
	Started         string         `json:"started_utc"`
	Viewers         int            `json:"viewers"`
	DurationS       float64        `json:"measured_s"`
	HighBps         int            `json:"high_bps"`
	Published       [3]uint64      `json:"published_in_window"` // audio, high, low
	ReceivedRatio   map[string]any `json:"received_ratio"`      // per viewer: frames received / published
	LatencyMs       map[string]any `json:"latency_ms"`          // publish to jitter-buffer exit
	ViewerPktPerS   float64        `json:"viewer_rx_packets_per_s"`
	ViewerMbps      float64        `json:"viewer_rx_mbit_per_s"`
	JoinMs          map[string]any `json:"join_ms"`
	FirstFrameMs    map[string]any `json:"first_frame_ms"`
	ServerOutKbps   int            `json:"relay_reported_out_kbps"`
	ViewersRejected uint64         `json:"packets_rejected"`
	Skipped         uint64         `json:"frames_skipped"`
	GoMaxProcs      int            `json:"gomaxprocs"`
}

func stats(values []float64) map[string]any {
	slices.Sort(values)
	if len(values) == 0 {
		return map[string]any{"n": 0}
	}
	return map[string]any{"n": len(values), "min": values[0], "p50": percentile(values, 0.5),
		"p95": percentile(values, 0.95), "p99": percentile(values, 0.99), "max": values[len(values)-1]}
}

// load runs a streamer and n viewers and measures the relay's fan-out.
func load(ctx context.Context, cfg config) error {
	var relayOut atomic.Int64
	host, pub, err := startHost(ctx, cfg, livestream.HostEvents{
		Stats: func(s livestream.HostStats) { relayOut.Store(int64(s.ServerOutKbps)) },
	})
	if err != nil {
		return err
	}
	defer host.End("benchmark over")
	probes, err := joinViewers(ctx, cfg, host.Code(), cfg.viewers)
	if err != nil {
		return err
	}
	defer func() {
		for _, p := range probes {
			if p.v != nil {
				p.v.Close()
			}
		}
	}()
	fmt.Fprintf(os.Stderr, "%d viewers joined; warm-up %s\n", cfg.viewers, cfg.warmup)
	select {
	case <-time.After(cfg.warmup):
	case <-ctx.Done():
		return ctx.Err()
	}
	type mark struct {
		published [3]uint64
		packets   uint64
		bytes     uint64
		skipped   uint64
		rejected  uint64
	}
	snap := func() mark {
		var m mark
		for i := range m.published {
			m.published[i] = pub.published[i].Load()
		}
		for _, p := range probes {
			s := p.v.ConnectionStats()
			m.packets += s.PacketsReceived
			m.bytes += s.BytesReceived
			vs := p.v.Stats()
			m.skipped += vs.Skipped
			m.rejected += vs.Rejected
		}
		return m
	}
	for _, p := range probes {
		p.mu.Lock()
		p.measure = true
		p.mu.Unlock()
	}
	started := time.Now()
	before := snap()
	select {
	case <-time.After(cfg.duration):
	case <-ctx.Done():
		return ctx.Err()
	}
	for _, p := range probes {
		p.mu.Lock()
		p.measure = false
		p.mu.Unlock()
	}
	after := snap()
	elapsed := time.Since(started).Seconds()
	s := summary{
		Label: cfg.label, FullViewers: cfg.full, Started: started.UTC().Format(time.RFC3339), Viewers: cfg.viewers, DurationS: elapsed,
		HighBps: cfg.highBps, GoMaxProcs: runtime.GOMAXPROCS(0), ServerOutKbps: int(relayOut.Load()),
		ViewerPktPerS: float64(after.packets-before.packets) / elapsed,
		ViewerMbps:    float64(after.bytes-before.bytes) * 8 / 1e6 / elapsed,
		Skipped:       after.skipped - before.skipped, ViewersRejected: after.rejected - before.rejected,
	}
	for i := range s.Published {
		s.Published[i] = after.published[i] - before.published[i]
	}
	var ratios, latency, joins, firsts []float64
	track := uint8(cfg.layer)
	if track == 0 {
		track = livestream.TrackHigh
	}
	for _, p := range probes {
		p.mu.Lock()
		ratios = append(ratios, float64(p.frames[track])/float64(max(s.Published[track], 1)))
		latency = append(latency, p.latency...)
		p.mu.Unlock()
		joins = append(joins, float64(p.joinDur.Microseconds())/1000)
		firsts = append(firsts, float64(time.Duration(p.first.Load()).Microseconds())/1000)
	}
	s.ReceivedRatio, s.LatencyMs, s.JoinMs, s.FirstFrameMs = stats(ratios), stats(latency), stats(joins), stats(firsts)
	return writeJSON(cfg.outFile, s)
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	if path == "" {
		return nil
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

// jsonl appends one line per record.
type jsonl struct {
	mu sync.Mutex
	f  *os.File
}

func openJSONL(path string) (*jsonl, error) {
	if path == "" {
		return &jsonl{}, nil
	}
	f, err := os.Create(path)
	return &jsonl{f: f}, err
}

func (j *jsonl) write(v any) {
	data, _ := json.Marshal(v)
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.f != nil {
		_, _ = j.f.Write(append(data, '\n'))
	} else {
		fmt.Println(string(data))
	}
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

// hostOnly publishes until the duration is over and logs what the streamer
// sees every second.
func hostOnly(ctx context.Context, cfg config) error {
	out, err := openJSONL(cfg.outFile)
	if err != nil {
		return err
	}
	var latest atomic.Pointer[livestream.HostStats]
	host, pub, err := startHost(ctx, cfg, livestream.HostEvents{
		Invite: func(code string) {
			out.write(map[string]any{"t": now(), "event": "invite_rotated"})
			if cfg.codeFile != "" {
				_ = os.WriteFile(cfg.codeFile+".new", []byte(code+"\n"), 0o600)
			}
		},
		Stats: func(s livestream.HostStats) {
			latest.Store(&s)
			out.write(map[string]any{"t": now(), "event": "stats", "viewers": s.ViewerCount, "slow": s.SlowViewers,
				"relay_out_kbps": s.ServerOutKbps, "rtt_ms": s.RTT.Milliseconds(), "list": s.Viewers})
		},
		State: func(state, reason string) {
			out.write(map[string]any{"t": now(), "event": "state", "state": state, "reason": reason})
		},
		Bitrate: func(bps int) {
			out.write(map[string]any{"t": now(), "event": "bitrate", "high_bps": bps})
		},
	})
	if err != nil {
		return err
	}
	out.write(map[string]any{"t": now(), "event": "started", "session": host.Session()})
	if cfg.codeFile != "" {
		if err := os.WriteFile(cfg.codeFile, []byte(host.Code()+"\n"), 0o600); err != nil {
			return err
		}
	}
	var kick <-chan time.Time
	if cfg.kickAfter > 0 {
		kick = time.After(cfg.kickAfter)
	}
	end := time.After(cfg.duration)
wait:
	select {
	case <-kick:
		if s := latest.Load(); s != nil && len(s.Viewers) > 0 {
			id := s.Viewers[0].ID
			out.write(map[string]any{"t": now(), "event": "kick", "viewer": id, "err": fmt.Sprint(host.Kick(id))})
		}
		goto wait
	case <-end:
	case <-ctx.Done():
	case <-host.Done():
		out.write(map[string]any{"t": now(), "event": "ended", "err": fmt.Sprint(host.Err())})
		return nil
	}
	out.write(map[string]any{"t": now(), "event": "published", "audio": pub.published[0].Load(),
		"high": pub.published[1].Load(), "low": pub.published[2].Load()})
	out.write(map[string]any{"t": now(), "event": "end_live"})
	host.End("benchmark over")
	select {
	case <-host.Done():
		out.write(map[string]any{"t": now(), "event": "ended", "err": fmt.Sprint(host.Err())})
	case <-time.After(3 * time.Second):
	}
	return nil
}

// viewOnly joins n viewers with the code from code-file and logs, every
// second and per viewer, the frames released, the layer and the latency.
func viewOnly(ctx context.Context, cfg config) error {
	var code string
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(200 * time.Millisecond) {
		data, err := os.ReadFile(cfg.codeFile)
		if code = strings.TrimSpace(string(data)); err == nil && code != "" {
			break
		}
		if time.Now().After(deadline) {
			return errors.New("no invite code in -code-file")
		}
	}
	out, err := openJSONL(cfg.outFile)
	if err != nil {
		return err
	}
	probes, err := joinViewers(ctx, cfg, code, cfg.viewers)
	if err != nil {
		return err
	}
	for _, p := range probes {
		p.mu.Lock()
		p.measure = true
		p.mu.Unlock()
		out.write(map[string]any{"t": now(), "event": "joined", "viewer": p.v.ID(), "join_ms": p.joinDur.Milliseconds()})
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	end := time.After(cfg.duration)
	last := make([][3]uint64, len(probes))
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-end:
			for _, p := range probes {
				p.v.Close()
			}
			return nil
		case <-tick.C:
		}
		for i, p := range probes {
			select {
			case <-p.v.Done():
				out.write(map[string]any{"t": now(), "event": "ended", "viewer": p.v.ID(), "err": fmt.Sprint(p.v.Err())})
				continue
			default:
			}
			st := p.v.Stats()
			p.mu.Lock()
			lat := p.latency
			p.latency = nil
			frames := p.frames
			p.mu.Unlock()
			slices.Sort(lat)
			out.write(map[string]any{"t": now(), "event": "second", "viewer": p.v.ID(), "layer": st.ActiveLayer,
				"fps": st.FPS, "high": frames[1] - last[i][1], "low": frames[2] - last[i][2],
				"lat_p50_ms": percentile(lat, 0.5), "lat_p95_ms": percentile(lat, 0.95),
				"rtt_ms": st.RTT.Milliseconds(), "jitter_ms": st.JitterWindow.Milliseconds(),
				"skipped": st.Skipped, "rejected": st.Rejected})
			last[i] = frames
		}
	}
}
