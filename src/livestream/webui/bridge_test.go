package webui

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"

	"github.com/schollz/croc/v11/src/livestream"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
)

// TestViewerHoldsMediaUntilPlayerReady plays a Player page whose decoder is
// slow to start: croc joins and receives the media meanwhile, the page gets
// nothing before player_ready, and a keyframe right after it.
func TestViewerHoldsMediaUntilPlayerReady(t *testing.T) {
	cert, err := quictransport.GenerateSelfSigned("127.0.0.1", "localhost")
	if err != nil {
		t.Fatal(err)
	}
	listener, err := quictransport.Listen("udp", "127.0.0.1:0", cert, quictransport.ListenOptions{EnableLive: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	relayDone := make(chan struct{})
	go func() {
		defer close(relayDone)
		_ = tcp.RunWithListener(listener, "pass", tcp.WithLive(livestream.NewHub(livestream.HubOptions{})), tcp.WithCtx(ctx), tcp.WithLogLevel("error"))
	}()
	relay := livestream.RelayConfig{
		Address: listener.Addr().String(), Password: "pass",
		Trust: quictransport.Trust{Pins: []string{quictransport.Fingerprint(cert.Certificate[0])}},
	}
	host, err := livestream.NewHost(livestream.HostConfig{Relay: relay})
	if err != nil {
		t.Fatal(err)
	}
	if err := host.Start(ctx); err != nil {
		t.Fatal(err)
	}
	go func() {
		ticker := time.NewTicker(time.Second / 30)
		defer ticker.Stop()
		for i := uint32(0); ctx.Err() == nil; i++ {
			<-ticker.C
			_ = host.PublishVideo(livestream.TrackHigh, i%30 == 0, i*33, []byte{byte(i % 30)})
		}
	}()

	pageURL := make(chan string, 1)
	viewerDone := make(chan error, 1)
	go func() {
		viewerDone <- RunViewer(ctx, ViewerOptions{Code: host.Code(), SessionOptions: SessionOptions{
			Relay: relay, Out: io.Discard, OpenBrowser: func(url string) error { pageURL <- url; return nil },
		}})
	}()
	t.Cleanup(func() {
		cancel()
		<-viewerDone
		<-relayDone
	})
	page, token, _ := strings.Cut(<-pageURL, "/?token=")
	config, err := websocket.NewConfig(fmt.Sprintf("ws%s/ws?token=%s", strings.TrimPrefix(page, "http"), token), page)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := websocket.DialConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	var ready time.Time
	var got []byte // index in its GOP of every frame the page received
	for len(got) < 40 {
		_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
		var raw []byte
		if err := websocket.Message.Receive(ws, &raw); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(string(raw), "{") {
			if strings.Contains(string(raw), `"joined":true`) {
				time.Sleep(700 * time.Millisecond) // the decoder is still starting
				if err := websocket.Message.Send(ws, `{"type":"player_ready"}`); err != nil {
					t.Fatal(err)
				}
				ready = time.Now()
			}
			continue
		}
		f, err := DecodeFrame(raw)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case ready.IsZero():
			t.Fatal("the page received a frame before player_ready")
		case len(got) == 0 && !f.Key:
			t.Fatal("the first frame is not a keyframe")
		case len(got) == 0:
			t.Logf("first frame %s after player_ready", time.Since(ready).Round(time.Millisecond))
		case f.Payload[0] != (got[len(got)-1]+1)%30:
			t.Fatalf("frame %d follows frame %d", f.Payload[0], got[len(got)-1])
		}
		got = append(got, f.Payload[0])
	}
}
