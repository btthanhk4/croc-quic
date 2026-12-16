package livestream

import (
	"bytes"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"testing"
)

func testKeys(t testing.TB) (SessionID, *epochKeys, ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	seed := bytes.Repeat([]byte{7}, ed25519.SeedSize)
	private := ed25519.NewKeyFromSeed(seed)
	var session SessionID
	copy(session[:], bytes.Repeat([]byte{0xab}, 16))
	keys, err := newEpochKeys(session, 1, bytes.Repeat([]byte{1}, KeySize), bytes.Repeat([]byte{2}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	return session, keys, private.Public().(ed25519.PublicKey), private
}

// TestTrackKeyVector pins the key schedule: HKDF-SHA256 with the session and
// epoch as salt and "croc-live-track:" plus the track byte as info.
func TestTrackKeyVector(t *testing.T) {
	var session SessionID
	copy(session[:], bytes.Repeat([]byte{0xab}, 16))
	media := bytes.Repeat([]byte{1}, KeySize)
	got := [3]string{}
	for track := range got {
		got[track] = hex.EncodeToString(TrackKey(media, session, 1, uint8(track)))
	}
	want := trackKeyVector
	if got != want {
		t.Fatalf("track keys changed:\n got %q\nwant %q", got, want)
	}
	if got[0] == got[1] || got[1] == got[2] {
		t.Fatal("tracks share a key")
	}
	if bytes.Equal(TrackKey(media, session, 1, 1), TrackKey(media, session, 2, 1)) {
		t.Fatal("epochs share a key")
	}
}

func TestPinVector(t *testing.T) {
	_, _, public, _ := testKeys(t)
	if got := Pin(public); len(got) != 16 || got != pinVector {
		t.Fatalf("pin = %q, want %q", got, pinVector)
	}
}

func TestVideoRoundTripAndTamper(t *testing.T) {
	_, keys, public, private := testKeys(t)
	frame := []byte("\x00\x00\x00\x01\x65 keyframe payload")
	h := Header{Track: TrackHigh, Flags: FlagKey, Epoch: 1, Group: 4, Seq: 9, TsMs: 1234}
	wire, err := SealVideo(h, keys.tracks[TrackHigh], private, frame)
	if err != nil {
		t.Fatal(err)
	}
	if len(wire) != len(frame)+VideoOverhead || VideoOverhead != 124 {
		t.Fatalf("packet is %d bytes for a %d-byte frame (overhead %d)", len(wire), len(frame), VideoOverhead)
	}
	got, plain, err := OpenVideo(wire, keys.tracks[TrackHigh], public)
	if err != nil || !bytes.Equal(plain, frame) || got.Group != 4 || got.Seq != 9 || got.TsMs != 1234 || !got.Key() {
		t.Fatalf("open: %+v %q %v", got, plain, err)
	}
	if bytes.Contains(wire, []byte("keyframe payload")) {
		t.Fatal("the frame is in clear on the wire")
	}
	// Changing any single byte must make the packet fail.
	for i := range wire {
		bad := bytes.Clone(wire)
		bad[i] ^= 0x01
		if _, _, err := OpenVideo(bad, keys.tracks[TrackHigh], public); err == nil {
			t.Fatalf("flipping byte %d was accepted", i)
		}
	}
	// The key of another track does not open it.
	if _, _, err := OpenVideo(wire, keys.tracks[TrackLow], public); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("other track key: %v", err)
	}
}

func TestVideoNonceMustMatchHeader(t *testing.T) {
	_, keys, public, private := testKeys(t)
	wire, _ := SealVideo(Header{Track: TrackLow, Epoch: 1, Group: 1, Seq: 5}, keys.tracks[TrackLow], private, []byte("p-frame"))
	// Re-sign a packet whose nonce differs from Epoch||Seq: the signature
	// is then valid, and only the nonce check stops it.
	bad := bytes.Clone(wire)
	bad[StreamHeaderSize+11] ^= 1
	signed := bad[:len(bad)-SignatureSize]
	copy(bad[len(signed):], ed25519.Sign(private, signed))
	if _, _, err := OpenVideo(bad, keys.tracks[TrackLow], public); !errors.Is(err, ErrNonce) {
		t.Fatalf("nonce check: %v", err)
	}
}

func TestVideoSignedByAnotherKey(t *testing.T) {
	_, keys, public, _ := testKeys(t)
	_, other, _ := ed25519.GenerateKey(nil)
	wire, _ := SealVideo(Header{Track: TrackHigh, Epoch: 1, Group: 1, Seq: 1, Flags: FlagKey}, keys.tracks[TrackHigh], other, []byte("forged"))
	if _, _, err := OpenVideo(wire, keys.tracks[TrackHigh], public); !errors.Is(err, ErrSignature) {
		t.Fatalf("forged streamer: %v", err)
	}
}

func TestAudioRoundTripAndLimits(t *testing.T) {
	_, keys, public, private := testKeys(t)
	opus := bytes.Repeat([]byte{0x55}, 60)
	wire, err := SealAudio(Header{Epoch: 1, Seq: 3, TsMs: 40}, keys.tracks[TrackAudio], private, opus)
	if err != nil {
		t.Fatal(err)
	}
	if AudioOverhead != 116 || len(wire) != 60+116 {
		t.Fatalf("audio datagram is %d bytes", len(wire))
	}
	h, plain, err := OpenAudio(wire, keys.tracks[TrackAudio], public)
	if err != nil || !bytes.Equal(plain, opus) || h.Seq != 3 || h.TsMs != 40 {
		t.Fatalf("open audio: %v", err)
	}
	for i := range wire {
		bad := bytes.Clone(wire)
		bad[i] ^= 0x80
		if _, _, err := OpenAudio(bad, keys.tracks[TrackAudio], public); err == nil {
			t.Fatalf("flipping audio byte %d was accepted", i)
		}
	}
	if _, err := SealAudio(Header{Epoch: 1, Seq: 4}, keys.tracks[TrackAudio], private, make([]byte, MaxAudioPayload+1)); err == nil {
		t.Fatal("an audio packet above the datagram limit was sealed")
	}
	if full, err := SealAudio(Header{Epoch: 1, Seq: 4}, keys.tracks[TrackAudio], private, make([]byte, MaxAudioPayload)); err != nil || len(full) != MaxDatagramSize {
		t.Fatalf("largest audio packet: %d bytes, %v", len(full), err)
	}
}

func TestNoncesNeverRepeatAcrossTracks(t *testing.T) {
	_, keys, _, private := testKeys(t)
	type pair struct{ key, nonce string }
	seen := make(map[pair]bool)
	for track := uint8(0); track <= TrackLow; track++ {
		for seq := uint64(1); seq <= 2000; seq++ {
			var wire []byte
			if track == TrackAudio {
				wire, _ = SealAudio(Header{Epoch: 1, Seq: seq}, keys.tracks[track], private, []byte{1})
			} else {
				wire, _ = SealVideo(Header{Track: track, Epoch: 1, Group: 1, Seq: seq}, keys.tracks[track], private, []byte{1})
			}
			clear := StreamHeaderSize
			if track == TrackAudio {
				clear = DatagramHeaderSize
			}
			p := pair{hex.EncodeToString(TrackKey(keys.media, SessionID{}, 1, track)), hex.EncodeToString(wire[clear : clear+NonceSize])}
			if seen[p] {
				t.Fatalf("(key, nonce) repeated on track %d seq %d", track, seq)
			}
			seen[p] = true
		}
	}
}

func TestChatRoundTripAndForgery(t *testing.T) {
	session, keys, streamer, streamerKey := testKeys(t)
	viewerPub, viewerKey, _ := ed25519.GenerateKey(nil)
	ticket := SignTicket(streamerKey, session, 1, 12, viewerPub)
	msg := ChatMessage{Kind: ChatText, Text: "xin chào", TsMs: 1}
	frame, err := sealChat(msg, session, keys, viewerKey, viewerPub, ticket, 12, 1)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[uint32]uint64{}
	event, err := openChat(frame, session, streamer, keys, seen)
	if err != nil || event.SenderID != 12 || event.Message.Text != "xin chào" {
		t.Fatalf("open chat: %+v %v", event, err)
	}
	if _, err := openChat(frame, session, streamer, keys, seen); !errors.Is(err, ErrReplay) {
		t.Fatalf("replayed chat: %v", err)
	}
	for i := range frame {
		bad := bytes.Clone(frame)
		bad[i] ^= 0x04
		if _, err := openChat(bad, session, streamer, keys, map[uint32]uint64{}); err == nil {
			t.Fatalf("flipping chat byte %d was accepted", i)
		}
	}
	// A viewer without a ticket from the streamer cannot chat.
	strangerPub, strangerKey, _ := ed25519.GenerateKey(nil)
	selfTicket := SignTicket(strangerKey, session, 1, 13, strangerPub)
	forged, _ := sealChat(msg, session, keys, strangerKey, strangerPub, selfTicket, 13, 1)
	if _, err := openChat(forged, session, streamer, keys, map[uint32]uint64{}); !errors.Is(err, ErrSignature) {
		t.Fatalf("chat without a valid ticket: %v", err)
	}
	// Nor can it borrow another viewer's ticket.
	borrowed, _ := sealChat(msg, session, keys, strangerKey, strangerPub, ticket, 12, 2)
	if _, err := openChat(borrowed, session, streamer, keys, map[uint32]uint64{}); err == nil {
		t.Fatal("a borrowed ticket was accepted")
	}
}

func TestChatValidation(t *testing.T) {
	for _, m := range []ChatMessage{
		{Kind: ChatText, Text: ""},
		{Kind: ChatText, Text: string(make([]byte, MaxChatText+1))},
		{Kind: ChatReaction, Emoji: "💩"},
		{Kind: "shout", Text: "x"},
		{Kind: ChatText, Text: "\xff\xfe"},
	} {
		if m.Validate() == nil {
			t.Errorf("accepted %+v", m)
		}
	}
	for _, emoji := range Reactions {
		if err := (ChatMessage{Kind: ChatReaction, Emoji: emoji}).Validate(); err != nil {
			t.Error(err)
		}
	}
}

func TestControlSignatureAndReplay(t *testing.T) {
	session, _, public, private := testKeys(t)
	body := &KickViewer{Base: Base{RoomID: session.String(), Epoch: 2, MsgSeq: 7}, Target: 12}
	frame, err := EncodeControl(OpKickViewer, body, private)
	if err != nil {
		t.Fatal(err)
	}
	m, err := DecodeControl(frame)
	if err != nil || m.Verify(public) != nil {
		t.Fatalf("decode/verify: %v", err)
	}
	var got KickViewer
	if err := m.Into(&got, session); err != nil || got.Target != 12 {
		t.Fatalf("into: %v", err)
	}
	// The signature covers the operation name.
	m.Op = OpRekey
	if m.Verify(public) == nil {
		t.Fatal("signature accepted for another op")
	}
	m.Op = OpKickViewer
	m.Body[len(m.Body)-2] ^= 1
	if m.Verify(public) == nil {
		t.Fatal("signature accepted for a changed body")
	}
	var other SessionID
	other[0] = 1
	m, _ = DecodeControl(frame)
	if err := m.Into(&got, other); err == nil {
		t.Fatal("message of another session accepted")
	}
	var g seqGuard
	for _, seq := range []uint64{1, 2, 5} {
		if err := g.accept(seq); err != nil {
			t.Fatal(err)
		}
	}
	for _, seq := range []uint64{5, 4, 1} {
		if err := g.accept(seq); !errors.Is(err, ErrReplay) {
			t.Fatalf("msg_seq %d accepted after 5", seq)
		}
	}
}

func TestWrapSecretsBinding(t *testing.T) {
	session, _, _, _ := testKeys(t)
	pub, _, _ := ed25519.GenerateKey(nil)
	wrap := WrapKey(bytes.Repeat([]byte{9}, 32))
	s := Secrets{MediaKey: make([]byte, 32), ChatRoomKey: make([]byte, 32), ChatTicket: make([]byte, 64), StreamOriginMs: 5}
	nonce, sealed, err := WrapSecrets(wrap, s, session, 12, 3, pub)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := UnwrapSecrets(wrap, nonce, sealed, session, 12, 3, pub); err != nil || got.StreamOriginMs != 5 {
		t.Fatalf("unwrap: %v", err)
	}
	other, _, _ := ed25519.GenerateKey(nil)
	for name, try := range map[string]func() error{
		"wrong PAKE key": func() error {
			_, err := UnwrapSecrets(WrapKey([]byte("other")), nonce, sealed, session, 12, 3, pub)
			return err
		},
		"other viewer": func() error { _, err := UnwrapSecrets(wrap, nonce, sealed, session, 13, 3, pub); return err },
		"other epoch":  func() error { _, err := UnwrapSecrets(wrap, nonce, sealed, session, 12, 4, pub); return err },
		"other key":    func() error { _, err := UnwrapSecrets(wrap, nonce, sealed, session, 12, 3, other); return err },
	} {
		if try() == nil {
			t.Errorf("%s: unwrapped", name)
		}
	}
}

func TestJitterWindow(t *testing.T) {
	for _, c := range []struct{ rtt, want int }{{0, 40}, {10, 40}, {60, 95}, {120, 170}, {220, 295}, {400, 300}} {
		if got := JitterWindow(ms(c.rtt)); got != ms(c.want) {
			t.Errorf("JitterWindow(%d ms) = %s, want %d ms", c.rtt, got, c.want)
		}
	}
}
