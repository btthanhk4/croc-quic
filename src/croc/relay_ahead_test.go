package croc

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// countingPath forwards UDP between clients and a relay and counts the
// clients' sockets, hence their QUIC connections.
func countingPath(t *testing.T, relay string) (address string, clients func() int) {
	t.Helper()
	front, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	back := make(map[string]net.Conn)
	t.Cleanup(func() {
		front.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range back {
			conn.Close()
		}
	})
	go func() {
		packet := make([]byte, 65536)
		for {
			n, client, err := front.ReadFrom(packet)
			if err != nil {
				return
			}
			mu.Lock()
			conn := back[client.String()]
			if conn == nil {
				if conn, err = net.Dial("udp", relay); err != nil {
					mu.Unlock()
					return
				}
				back[client.String()] = conn
				go func() {
					answer := make([]byte, 65536)
					for {
						n, err := conn.Read(answer)
						if err != nil {
							return
						}
						_, _ = front.WriteTo(answer[:n], client)
					}
				}()
			}
			mu.Unlock()
			_, _ = conn.Write(packet[:n])
		}
	}()
	return front.LocalAddr().String(), func() int {
		mu.Lock()
		defer mu.Unlock()
		return len(back)
	}
}

func waitForConnectionAhead(t *testing.T, options *Options) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); len(options.ahead.dialer.Stats()) == 0; {
		if time.Now().After(deadline) {
			t.Fatal("no connection to the relay")
		}
		time.Sleep(time.Millisecond)
	}
}

// sendAhead transfers a file between clients made from the two options.
func sendAhead(t *testing.T, send, receive Options) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "ahead.bin")
	want := pipelineBytes(7, 100000)
	if err := os.WriteFile(source, want, 0o600); err != nil {
		t.Fatal(err)
	}
	files, folders, total, err := GetFilesInfo([]string{source}, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	receive.OutDir = t.TempDir()
	sender, err := newTestClient(send)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := newTestClient(receive)
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 2)
	go func() { ended <- sender.Send(files, folders, total) }()
	go func() { ended <- receiver.Receive() }()
	for range 2 {
		select {
		case err := <-ended:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(30 * time.Second):
			cancelClients(sender, receiver)
			t.Fatal("the transfer did not end")
		}
	}
	got, err := os.ReadFile(filepath.Join(receive.OutDir, "ahead.bin"))
	if err != nil || string(got) != string(want) {
		t.Fatalf("received %d bytes, %v", len(got), err)
	}
}

// TestConnectAheadIsTheOnlyConnection: a client uses the connection that was
// started for it, and opens no other (AC-3).
func TestConnectAheadIsTheOnlyConnection(t *testing.T) {
	relay := ac6StartRelay(t, "", 0, false)
	address, clients := countingPath(t, relay.address)
	send, receive := ac6Options(address, "ahead-only-connection", true), ac6Options(address, "ahead-only-connection", false)
	for _, options := range []*Options{&send, &receive} {
		defer ConnectAhead(t.Context(), options)()
		waitForConnectionAhead(t, options)
		// The command asks for it again once the relay is certain.
		ConnectAhead(t.Context(), options)()
		if len(options.ahead.dialer.Stats()) != 1 {
			t.Fatal("the second call changed the connection")
		}
	}
	sendAhead(t, send, receive)
	if n := clients(); n != 2 {
		t.Fatalf("%d connections for two clients", n)
	}
	for _, options := range []Options{send, receive} {
		if n := len(options.ahead.dialer.Stats()); n != 0 {
			t.Fatalf("%d connections are open after the transfer", n)
		}
	}
}

// TestConnectAheadToAnotherRelay: the code may be a link that names another
// relay than the one connected to.
func TestConnectAheadToAnotherRelay(t *testing.T) {
	first, second := ac6StartRelay(t, "", 0, false), ac6StartRelay(t, "", 0, false)
	receive := ac6Options(first.address, "ahead-another-relay", false)
	defer ConnectAhead(t.Context(), &receive)()
	waitForConnectionAhead(t, &receive)
	unused := receive.ahead.dialer
	receive.RelayAddress = second.address
	client, err := newTestClient(receive)
	if err != nil {
		t.Fatal(err)
	}
	if client.quic == unused {
		t.Fatal("the client uses the connection to the other relay")
	}
	defer ConnectAhead(t.Context(), &receive)()
	if receive.ahead.dialer == unused || len(unused.Stats()) != 0 {
		t.Fatal("the connection to the other relay stays open")
	}
	sendAhead(t, ac6Options(second.address, "ahead-another-relay", true), receive)
}

// TestConnectAheadWithoutARelay: the connection ahead of time may fail without
// harm, and one that nobody uses is closed.
func TestConnectAheadWithoutARelay(t *testing.T) {
	port := freeUDPTestPort(t)
	address := net.JoinHostPort("127.0.0.1", port)
	receive := ac6Options(address, "ahead-late-relay", false)
	ctx, cancel := context.WithCancel(t.Context())
	release := ConnectAhead(ctx, &receive)
	time.Sleep(50 * time.Millisecond)
	cancel()
	ac6StartRelay(t, port, 0, false)
	sendAhead(t, ac6Options(address, "ahead-late-relay", true), receive)
	release()

	unused := ac6Options(address, "ahead-unused", false)
	release = ConnectAhead(t.Context(), &unused)
	waitForConnectionAhead(t, &unused)
	release()
	if n := len(unused.ahead.dialer.Stats()); n != 0 {
		t.Fatalf("%d connections are open after the release", n)
	}

	for name, change := range map[string]func(*Options){
		"no relay":        func(o *Options) { o.RelayAddress = "" },
		"two addresses":   func(o *Options) { o.RelayAddress6 = "[::1]:9009" },
		"candidates":      func(o *Options) { o.RelayCandidates = []string{address} },
		"one per stream":  func(o *Options) { o.ConnPerStream = true },
		"a wrong pin":     func(o *Options) { o.RelayCertSHA256 = "zz" },
		"a bad address":   func(o *Options) { o.RelayAddress = "a:b:c" },
		"a missing CA":    func(o *Options) { o.RelayCACert = filepath.Join(t.TempDir(), "none.pem") },
		"nothing unusual": func(*Options) {},
	} {
		options := ac6Options(address, "ahead-options", false)
		change(&options)
		ConnectAhead(t.Context(), &options)()
		if got, want := options.ahead != nil, name == "nothing unusual" || name == "a missing CA" || name == "a bad address"; got != want {
			t.Errorf("%s: connects ahead %v, want %v", name, got, want)
		}
	}
}
