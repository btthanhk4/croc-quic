package tcp

import (
	"strings"
	"testing"
)

func TestDirectAdmission(t *testing.T) {
	_, _, address := startSourceHandshakeServer(t)
	for _, legacy := range []string{"", "1"} {
		t.Setenv(LegacyRelayHandshakeEnv, legacy)
		c, banner, _, _, err := ConnectToTCPServerControl(address, "pass123", "direct-room-"+legacy)
		if err != nil {
			t.Fatalf("legacy=%q: %v", legacy, err)
		}
		if banner != "ok" {
			t.Fatalf("legacy=%q: banner %q", legacy, banner)
		}
		c.Close()
		_, _, _, _, err = ConnectToTCPServerControl(address, "wrong", "direct-room-bad-"+legacy)
		if err == nil || !strings.Contains(err.Error(), "bad password") {
			t.Fatalf("legacy=%q: wrong password gave %v", legacy, err)
		}
	}
}

func TestDirectAdmissionRequestCodec(t *testing.T) {
	payload, err := encodeDirectAdmissionRequest("p", "room")
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := decodeDirectAdmissionRequest(payload); !ok || got.Password != "p" || got.Room != "room" {
		t.Fatalf("decode: %+v %v", got, ok)
	}
	for _, bad := range [][]byte{[]byte("ping"), []byte(directAdmissionPrefix + "{}"), []byte(`{"Role":0}`),
		[]byte(directAdmissionPrefix + `{"room":"` + strings.Repeat("x", maxHandshakeRoomSize+1) + `"}`)} {
		if _, ok := decodeDirectAdmissionRequest(bad); ok {
			t.Fatalf("accepted %.40q", bad)
		}
	}
}
