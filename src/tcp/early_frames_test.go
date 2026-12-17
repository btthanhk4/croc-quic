package tcp_test

// The receiver sends its first PAKE message together with the relay
// admission, and PQ setup frame 1 inside the SPAKE2 offer. These tests run the
// paths of peers and relays that know nothing of it, and a relay that alters
// the early frame. The cross-version runs with released binaries are in
// docs/speed-1712.md.

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/croc"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/croc/v11/src/pakekey"
	"github.com/schollz/croc/v11/src/tcp"
)

// handshakeTap passes every plaintext message that the relay forwards through
// edit and records the message types. Encrypted frames go on unchanged.
type handshakeTap struct {
	edit  func(*message.Message)
	mu    sync.Mutex
	types []message.Type
}

func (h *handshakeTap) wrap(dst io.Writer) io.Writer { return &handshakeTapWriter{dst: dst, h: h} }

func (h *handshakeTap) seen(kind message.Type) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Contains(h.types, kind)
}

type handshakeTapWriter struct {
	dst io.Writer
	h   *handshakeTap
	buf []byte
}

func (w *handshakeTapWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for len(w.buf) >= 8 && bytes.Equal(w.buf[:4], comm.MAGIC_BYTES) {
		size := 8 + int(binary.LittleEndian.Uint32(w.buf[4:8]))
		if len(w.buf) < size {
			break
		}
		frame := bytes.Clone(w.buf[:size])
		w.buf = w.buf[size:]
		if m, err := message.Decode(nil, frame[8:]); err == nil && m.Type != "" {
			w.h.mu.Lock()
			w.h.types = append(w.h.types, m.Type)
			w.h.mu.Unlock()
			if w.h.edit != nil {
				w.h.edit(&m)
				payload, err := message.Encode(nil, m)
				if err != nil {
					return 0, err
				}
				frame = append(append(bytes.Clone(comm.MAGIC_BYTES), make([]byte, 4)...), payload...)
				binary.LittleEndian.PutUint32(frame[4:8], uint32(len(payload)))
			}
		}
		if _, err := w.dst.Write(frame); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

func earlyTransfer(t *testing.T, relay string, tweak func(sender, receiver *croc.Options)) (ac7Result, []byte) {
	t.Helper()
	content := ac7RandomBytes(t, 300<<10)
	secret := fmt.Sprintf("e%03d-early-%d", time.Now().UnixNano()%1000, time.Now().UnixNano())
	return ac7Transfer(t, relay, map[string][]byte{"early.bin": content}, secret, secret, 30*time.Second, tweak), content
}

func requireEarlyTransfer(t *testing.T, res ac7Result, content []byte) {
	t.Helper()
	if res.sendErr != nil || res.recvErr != nil {
		t.Fatalf("transfer failed: send %v, receive %v", res.sendErr, res.recvErr)
	}
	if got, err := os.ReadFile(filepath.Join(res.recvDir, "early.bin")); err != nil || !bytes.Equal(got, content) {
		t.Fatalf("received file differs from the source (%v)", err)
	}
}

// TestEarlyPQFrame: the PQ exchange starts from the frame inside the offer, so
// the sender never asks for it. When the frame is missing, as with a receiver
// older than it, or not read, as with a sender older than it, both still meet
// on PQ with the message that asks for the frame.
func TestEarlyPQFrame(t *testing.T) {
	for _, strip := range []bool{false, true} {
		t.Run(fmt.Sprintf("stripped=%v", strip), func(t *testing.T) {
			tap := &handshakeTap{edit: func(m *message.Message) {
				if strip {
					m.Next = nil
				}
			}}
			tcp.SetRelayTap(t, tap.wrap)
			res, content := earlyTransfer(t, ac7Relay(t, "warn"), nil)
			requireEarlyTransfer(t, res, content)
			if !tap.seen(message.TypePAKE) {
				t.Fatal("the tap saw no PAKE message")
			}
			if asked := tap.seen(message.TypePAKESelect); asked != strip {
				t.Fatalf("sender asked for PQ setup frame 1: %v, want %v", asked, strip)
			}
		})
	}
}

// TestEarlyFramesOnOldRelay: a relay without direct admission drops the early
// frames together with the request it does not understand. The client joins
// again with the PAKE handshake and sends them once more.
func TestEarlyFramesOnOldRelay(t *testing.T) {
	for _, mode := range []pakekey.Mode{pakekey.ModeAuto, pakekey.ModeSPAKE2, pakekey.ModePQ} {
		t.Run(string(mode), func(t *testing.T) {
			res, content := earlyTransfer(t, ac7RelayLike(t, "warn", true), func(s, r *croc.Options) {
				s.PAKE, r.PAKE = mode, mode
			})
			requireEarlyTransfer(t, res, content)
		})
	}
}

// TestAlteredEarlyPQFrameFailsTheTransfer: a relay that changes a byte of the
// early frame, or replaces the frame with one made without the code phrase,
// only makes the handshake fail, as it does with the other PAKE messages.
func TestAlteredEarlyPQFrameFailsTheTransfer(t *testing.T) {
	flip := func(m *message.Message) {
		if m.Next != nil && len(m.Next.Bytes) > 0 {
			m.Next.Bytes[len(m.Next.Bytes)/2] ^= 1
		}
	}
	replace := func(m *message.Message) {
		if m.Next == nil {
			return
		}
		_, forged, err := pakekey.StartPQ([]byte("a guess"), pakekey.PurposeTransfer, "room", m.Next.Features)
		if err != nil {
			t.Error(err)
			return
		}
		m.Next.Bytes, m.Next.Bytes2 = forged.Payload, nil
	}
	for name, edit := range map[string]func(*message.Message){"flipped": flip, "replaced": replace} {
		t.Run(name, func(t *testing.T) {
			tap := &handshakeTap{edit: edit}
			tcp.SetRelayTap(t, tap.wrap)
			res, _ := earlyTransfer(t, ac7Relay(t, "warn"), nil)
			if res.sendErr == nil || res.recvErr == nil {
				t.Fatalf("transfer survived an altered PAKE frame: send %v, receive %v", res.sendErr, res.recvErr)
			}
			if written := ac7Files(t, res.recvDir); len(written) != 0 {
				t.Fatalf("wrote %v", written)
			}
			if res.elapsed > 10*time.Second {
				t.Fatalf("took %s to fail", res.elapsed)
			}
			if s := res.sendErr.Error() + res.recvErr.Error(); strings.Contains(s, "panic") {
				t.Fatal(s)
			}
		})
	}
}
