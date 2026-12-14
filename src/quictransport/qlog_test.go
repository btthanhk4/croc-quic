package quictransport

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestRelayQlogOnlyWhenAsked checks the relay side of --qlog (requirement
// S-7): a listener with QlogDir writes a server qlog trace per connection,
// and nothing else asks for one: the client below has no QlogDir and writes
// no trace, even though QLOGDIR is set in the process.
func TestRelayQlogOnlyWhenAsked(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("QLOGDIR", "") // restored after the test; Listen sets it
	cert := mustSelfSigned(t)
	l, err := Listen("udp", "127.0.0.1:0", cert, ListenOptions{QlogDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = l.Close()
		l.Wait()
	})
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		_, _ = io.Copy(c, c)
		_ = c.Close()
	}()

	d := newTestDialer(t, Trust{Pins: []string{pinOf(cert)}})
	c, err := d.DialStream(testContext(t), l.Addr().String(), "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	echo(t, c, "qlog")
	d.Close(CodeCompleted, "done")

	// quic-go closes a trace when its connection ends.
	var server, client []string
	deadline := time.Now().Add(3 * time.Second)
	for {
		server, client = nil, nil
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			info, err := e.Info()
			if err != nil || info.Size() == 0 {
				continue
			}
			switch {
			case strings.Contains(e.Name(), "server"):
				server = append(server, e.Name())
			case strings.Contains(e.Name(), "client"):
				client = append(client, e.Name())
			}
		}
		if len(server) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(server) != 1 {
		t.Fatalf("server qlog files = %v, want one", server)
	}
	if len(client) != 0 {
		t.Fatalf("client qlog files = %v, want none (the dialer has no QlogDir)", client)
	}
	data, err := os.ReadFile(filepath.Join(dir, server[0]))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"server"`) {
		t.Fatalf("%s does not name the server vantage point", server[0])
	}
}
