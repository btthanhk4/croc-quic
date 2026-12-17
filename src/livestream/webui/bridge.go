package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/schollz/croc/v11/src/livestream"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
)

// SessionOptions are common to both roles.
type SessionOptions struct {
	Options
	Relay livestream.RelayConfig
	// Out receives the page URL and the invite code.
	Out io.Writer
	// OpenBrowser opens the page; nil leaves that to the user.
	OpenBrowser func(url string) error
}

func (o SessionOptions) start(s *Server) {
	fmt.Fprintf(o.Out, "Live page: %s\n", s.URL())
	if o.OpenBrowser != nil {
		if err := o.OpenBrowser(s.URL()); err != nil {
			fmt.Fprintf(o.Out, "Open the page above in a Chromium-based browser (could not start one: %v)\n", err)
		}
	}
}

// chatJSON is the page's form of a chat event.
func chatJSON(e livestream.ChatEvent) map[string]any {
	return map[string]any{
		"type": "chat", "sender_id": e.SenderID, "pub_short": e.PubShort,
		"kind": e.Message.Kind, "text": e.Message.Text, "emoji": e.Message.Emoji, "ts_ms": e.Message.TsMs,
	}
}

// chatRequest is send_chat or send_reaction from the page.
func chatRequest(kind string, raw []byte) (livestream.ChatMessage, error) {
	var m struct {
		Text  string `json:"text"`
		Emoji string `json:"emoji"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return livestream.ChatMessage{}, err
	}
	if kind == "send_reaction" {
		return livestream.ChatMessage{Kind: livestream.ChatReaction, Emoji: m.Emoji, TsMs: time.Now().UnixMilli()}, nil
	}
	return livestream.ChatMessage{Kind: livestream.ChatText, Text: m.Text, TsMs: time.Now().UnixMilli()}, nil
}

func stateJSON(state, reason string) map[string]any {
	return map[string]any{"type": "state", "state": state, "reason": reason}
}

// HostOptions configure the streamer.
type HostOptions struct {
	SessionOptions
	// Simulcast starts the Studio with both layers.
	Simulcast bool
}

// RunHost runs the Studio until the broadcast ends or ctx is cancelled. The
// room is created once the Studio has fixed the capture clock (its "origin"
// message), so that every viewer learns the right StreamOriginWallMs.
func RunHost(ctx context.Context, o HostOptions) error {
	s, err := New(RoleHost, o.Options)
	if err != nil {
		return err
	}
	defer s.Close()

	var mu sync.Mutex
	var started, live bool
	var originMs int64
	simulcast := o.Simulcast
	startErr := make(chan error, 1)

	host, err := livestream.NewHost(livestream.HostConfig{Relay: o.Relay, Events: livestream.HostEvents{
		ForceKeyframe: func() { s.BroadcastJSON(map[string]any{"type": "force_keyframe"}) },
		Bitrate: func(bps int) {
			s.BroadcastJSON(map[string]any{"type": "abr_bitrate", "high_bps": bps})
			s.Record(map[string]any{"type": "abr_bitrate", "high_bps": bps})
		},
		Chat: func(e livestream.ChatEvent) { s.BroadcastJSON(chatJSON(e)) },
		Stats: func(st livestream.HostStats) {
			s.BroadcastJSON(map[string]any{
				"type": "stats", "viewer_count": st.ViewerCount, "server_out_kbps": st.ServerOutKbps,
				"slow_viewers": st.SlowViewers, "rtt_ms": st.RTT.Milliseconds(), "viewers": st.Viewers,
			})
		},
		State: func(state, reason string) {
			mu.Lock()
			live = state == "live"
			mu.Unlock()
			s.BroadcastJSON(stateJSON(state, reason))
			s.Record(map[string]any{"type": "state", "state": state, "reason": reason})
		},
		Invite: func(code string) {
			fmt.Fprintf(o.Out, "New invite code (the old one no longer works): %s\n", code)
			s.BroadcastJSON(map[string]any{"type": "invite", "invite_code": code})
		},
	}})
	if err != nil {
		return err
	}
	initMessage := func() map[string]any {
		mu.Lock()
		defer mu.Unlock()
		m := map[string]any{
			"type": "init", "role": RoleHost, "session_id": host.Session(),
			"origin_wall_ms": originMs, "simulcast": simulcast, "live": live,
		}
		if started {
			m["invite_code"] = host.Code()
		}
		return m
	}
	s.OnConnect = func(p *Peer, register func()) {
		p.SendJSON(initMessage())
		register()
	}
	s.OnFrame = func(f Frame) {
		var err error
		switch f.Track {
		case livestream.TrackAudio:
			err = host.PublishAudio(f.TsMs, f.Payload)
		case livestream.TrackHigh, livestream.TrackLow:
			err = host.PublishVideo(f.Track, f.Key, f.TsMs, f.Payload)
		default:
			err = fmt.Errorf("unknown track %d", f.Track)
		}
		if err != nil {
			log.Debugf("live: publish: %v", err)
		}
	}
	s.OnJSON = func(p *Peer, kind string, raw []byte) {
		var req struct {
			WallMs   int64  `json:"wall_ms"`
			ViewerID uint32 `json:"viewer_id"`
			Enabled  bool   `json:"enabled"`
		}
		_ = json.Unmarshal(raw, &req)
		var err error
		switch kind {
		case "origin":
			mu.Lock()
			first := !started && req.WallMs > 0
			if first {
				started, originMs = true, req.WallMs
			}
			mu.Unlock()
			if first {
				host.SetOrigin(time.UnixMilli(req.WallMs))
				go func() {
					if err := host.Start(ctx); err != nil {
						startErr <- err
						return
					}
					fmt.Fprintf(o.Out, "Live. Invite code: %s\n", host.Code())
					s.BroadcastJSON(initMessage())
				}()
			}
		case "send_chat", "send_reaction":
			var m livestream.ChatMessage
			if m, err = chatRequest(kind, raw); err == nil {
				err = host.Chat(m)
			}
		case "kick_viewer":
			err = host.Kick(req.ViewerID)
		case "rotate_invite":
			err = host.RotateInvite()
		case "source_switched":
			host.SourceSwitched()
			s.Record(map[string]any{"type": "source_switched"})
		case "set_simulcast":
			mu.Lock()
			simulcast = req.Enabled
			mu.Unlock()
		case "end_live":
			host.End("the streamer ended the live")
		}
		if err != nil {
			p.SendJSON(map[string]any{"type": "error", "reason": err.Error()})
		}
	}
	o.start(s)
	fmt.Fprintln(o.Out, "Choose a source in the Studio to go live.")

	select {
	case err := <-startErr:
		s.BroadcastJSON(stateJSON("ended", err.Error()))
		return err
	case <-host.Done():
	case <-ctx.Done():
		host.End("the streamer stopped croc")
		select {
		case <-host.Done():
		case <-time.After(3 * time.Second):
		}
		return ctx.Err()
	}
	if err := host.Err(); err != nil {
		var done *livestream.CloseError
		if errors.As(err, &done) && done.Code == quictransport.CodeCompleted {
			fmt.Fprintln(o.Out, "The live stream has ended.")
			time.Sleep(500 * time.Millisecond) // let the page show it
			return nil
		}
		return err
	}
	return nil
}

// ViewerOptions configure a viewer.
type ViewerOptions struct {
	SessionOptions
	Code           string
	PreferredLayer uint8
}

// gopFrames and gopBytes bound the frames kept to restart a page that
// reconnects; playerWarmUp bounds the wait for the Player's decoder.
const (
	playerWarmUp = 5 * time.Second
	gopFrames    = 150
	gopBytes     = 8 << 20
)

// RunViewer joins a room once the Player page has connected, and runs until
// the broadcast ends or ctx is cancelled.
func RunViewer(ctx context.Context, o ViewerOptions) error {
	s, err := New(RoleViewer, o.Options)
	if err != nil {
		return err
	}
	defer s.Close()

	var mu sync.Mutex // guards gop, joined, viewer, warm and the order of video broadcasts
	var gop []Frame
	var gopSize int
	var joined map[string]any
	var viewer *livestream.Viewer // nil until it has joined
	firstVideo := true
	warm := false // the Player can decode

	s.OnConnect = func(p *Peer, register func()) {
		mu.Lock()
		defer mu.Unlock()
		if joined != nil {
			p.SendJSON(joined)
		} else {
			p.SendJSON(map[string]any{"type": "init", "role": RoleViewer, "joined": false})
		}
		if warm {
			for _, f := range gop {
				p.SendFrame(f)
			}
		}
		register()
	}
	// The Player warms its video decoder up (player_ready) while croc joins
	// the room and receives the first frames, so that neither waits for the
	// other: the frames since the last keyframe stay in gop until then.
	ready := make(chan struct{})
	var readyOnce sync.Once
	s.OnJSON = func(p *Peer, kind string, raw []byte) {
		if kind == "player_ready" {
			s.Record(json.RawMessage(raw))
			readyOnce.Do(func() { close(ready) })
			return
		}
		mu.Lock()
		v := viewer
		mu.Unlock()
		if v == nil {
			return
		}
		var err error
		switch kind {
		case "send_chat", "send_reaction":
			var m livestream.ChatMessage
			if m, err = chatRequest(kind, raw); err == nil {
				err = v.Chat(m)
			}
		case "set_layer":
			var req struct {
				Layer uint8 `json:"layer"`
			}
			if err = json.Unmarshal(raw, &req); err == nil {
				err = v.SetLayer(req.Layer)
			}
		case "leave":
			v.Close()
		}
		if err != nil {
			p.SendJSON(map[string]any{"type": "error", "reason": err.Error()})
		}
	}
	o.start(s)
	select {
	case <-s.Connected():
	case <-ctx.Done():
		return ctx.Err()
	}
	go func() {
		select {
		case <-ready:
		case <-time.After(playerWarmUp):
		case <-ctx.Done():
			return
		}
		mu.Lock()
		defer mu.Unlock()
		warm = true
		for _, f := range gop {
			s.BroadcastFrame(f)
		}
	}()
	startMs := time.Now().UnixMilli()
	s.Record(map[string]any{"type": "join_start", "wall_ms": startMs})
	v, err := livestream.Join(ctx, livestream.ViewerConfig{
		Relay: o.Relay, Code: o.Code, PreferredLayer: o.PreferredLayer,
		Events: livestream.ViewerEvents{
			Video: func(picture livestream.VideoFrame) {
				f := Frame{Track: picture.Track, Key: picture.Key, TsMs: picture.TsMs, Payload: picture.Payload}
				mu.Lock()
				if firstVideo {
					firstVideo = false
					s.Record(map[string]any{"type": "first_video_go", "wall_ms": time.Now().UnixMilli(), "key": f.Key, "track": f.Track})
				}
				if f.Key {
					gop, gopSize = gop[:0], 0
				}
				if len(gop) < gopFrames && gopSize+len(f.Payload) <= gopBytes {
					gop = append(gop, f)
					gopSize += len(f.Payload)
				}
				if warm {
					s.BroadcastFrame(f)
				}
				mu.Unlock()
			},
			Audio: func(a livestream.AudioFrame) {
				mu.Lock()
				defer mu.Unlock()
				if warm {
					s.BroadcastFrame(Frame{Track: livestream.TrackAudio, TsMs: a.TsMs, Payload: a.Payload})
				}
			},
			Chat: func(e livestream.ChatEvent) { s.BroadcastJSON(chatJSON(e)) },
			Stats: func(st livestream.ViewerStatsEvent) {
				m := map[string]any{
					"type": "stats", "fps": st.FPS, "rtt_ms": st.RTT.Milliseconds(),
					"jitter_ms": st.JitterWindow.Milliseconds(), "active_layer": st.ActiveLayer, "e2ee_ok": true,
					"received": st.Received, "skipped": st.Skipped, "rejected": st.Rejected,
				}
				s.BroadcastJSON(m)
				m["type"] = "go_stats"
				s.Record(m)
			},
			State: func(state, reason string) {
				s.BroadcastJSON(stateJSON(state, reason))
				s.Record(map[string]any{"type": "state", "state": state, "reason": reason})
			},
		},
	})
	if err != nil {
		s.BroadcastJSON(stateJSON("error", err.Error()))
		time.Sleep(500 * time.Millisecond)
		return err
	}
	mu.Lock()
	viewer = v
	joined = map[string]any{
		"type": "init", "role": RoleViewer, "joined": true, "viewer_id": v.ID(),
		"stream_origin_ms": v.StreamOrigin().UnixMilli(), "e2ee_ok": true,
	}
	s.BroadcastJSON(joined)
	mu.Unlock()
	s.Record(map[string]any{"type": "joined", "wall_ms": time.Now().UnixMilli(), "start_wall_ms": startMs, "viewer_id": v.ID()})
	fmt.Fprintf(o.Out, "Joined as viewer %d; the streamer's key matches the invite code.\n", v.ID())

	select {
	case <-v.Done():
	case <-ctx.Done():
		v.Close()
		<-v.Done()
		return ctx.Err()
	}
	result := v.Err()
	time.Sleep(500 * time.Millisecond) // let the page show why
	if result == nil || result.Code == quictransport.CodeCompleted {
		fmt.Fprintln(o.Out, "The live stream has ended.")
		return nil
	}
	return result
}
