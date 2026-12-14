package croc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
)

// TestSenderCancelStopsReceiverPromptly checks requirement F-7: when the
// sender's user cancels in the middle of a transfer (Ctrl-C cancels the
// context given to NewCtx), the receiver stops within 5 s with an error that
// says the peer cancelled: croc's end-to-end error message or the QUIC
// application error code 1 that the relay forwards.
func TestSenderCancelStopsReceiverPromptly(t *testing.T) {
	relay := startTestRelay(t, 1)
	if os.Getenv("CROC_TEST_DEBUG") != "" {
		log.SetLevel("debug")
	}
	testDir := t.TempDir()
	sourcePath := filepath.Join(testDir, "large.bin")
	source, err := os.Create(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	// Large enough that the transfer is still running when we cancel.
	if err := source.Truncate(512 << 20); err != nil {
		t.Fatal(err)
	}
	if err := source.Close(); err != nil {
		t.Fatal(err)
	}
	receiveDir := filepath.Join(testDir, "receive")
	if err := os.MkdirAll(receiveDir, 0o755); err != nil {
		t.Fatal(err)
	}
	filesInfo, emptyFolders, totalNumberFolders, err := GetFilesInfo([]string{sourcePath}, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(receiveDir)

	secret := fmt.Sprintf("cancel-code-%d", time.Now().UnixNano())
	options := Options{
		SharedSecret:  secret,
		RelayAddress:  relay.address,
		RelayPassword: "pass123",
		NoPrompt:      true,
		DisableLocal:  true,
		NoCompress:    true,
		Curve:         "p256",
		Overwrite:     true,
	}
	senderOptions := options
	senderOptions.IsSender = true
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sender, err := NewCtx(ctx, senderOptions)
	if err != nil {
		t.Fatal(err)
	}
	receiver, err := newTestClient(options)
	if err != nil {
		t.Fatal(err)
	}
	senderDone := make(chan error, 1)
	receiverDone := make(chan error, 1)
	go func() { senderDone <- sender.Send(filesInfo, emptyFolders, totalNumberFolders) }()
	time.Sleep(100 * time.Millisecond)
	go func() { receiverDone <- receiver.Receive() }()

	// Cancel once file data is flowing.
	deadline := time.Now().Add(30 * time.Second)
	for {
		receiver.receiveMutex.Lock()
		received := receiver.TotalSent
		receiver.receiveMutex.Unlock()
		if received > 0 {
			break
		}
		select {
		case err := <-receiverDone:
			t.Fatalf("receiver finished before any data arrived: %v", err)
		default:
		}
		if time.Now().After(deadline) {
			cancelClients(sender, receiver)
			t.Fatal("no file data arrived")
		}
		time.Sleep(time.Millisecond)
	}
	cancelled := time.Now()
	cancel()

	select {
	case err := <-receiverDone:
		elapsed := time.Since(cancelled)
		if err == nil {
			t.Fatal("receiver reported success after the sender cancelled")
		}
		var closed *quictransport.ClosedError
		byCode := errors.As(err, &closed) && closed.Code == quictransport.CodeUserCancel
		byMessage := strings.Contains(err.Error(), "peer error")
		if !byCode && !byMessage {
			t.Fatalf("receiver error does not say the peer cancelled: %v", err)
		}
		if elapsed > 5*time.Second {
			t.Fatalf("receiver stopped %s after the cancel, want at most 5 s", elapsed)
		}
		t.Logf("receiver stopped %s after the cancel: %v", elapsed.Round(time.Millisecond), err)
	case <-time.After(10 * time.Second):
		cancelClients(receiver)
		t.Fatal("receiver did not stop within 10 s of the sender's cancel")
	}
	select {
	case <-senderDone:
	case <-time.After(5 * time.Second):
		t.Fatal("sender did not return after its cancel")
	}
}
