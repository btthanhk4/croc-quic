package cli

import (
	"errors"
	"strings"
	"testing"

	"github.com/schollz/croc/v11/internal/cli"
	"github.com/schollz/croc/v11/src/livestream"
)

type capturedLiveRelayFlags struct {
	maxViewers int
	joinRate   int
	noLive     bool
}

func runRelayWithCapturedLiveFlags(t *testing.T, args []string) capturedLiveRelayFlags {
	t.Helper()
	app := newApp()
	var got capturedLiveRelayFlags
	for _, command := range app.Commands {
		if command.Name != "relay" {
			continue
		}
		command.Action = func(ctx *cli.Context) error {
			got = capturedLiveRelayFlags{ctx.Int("max-viewers-per-room"), ctx.Int("live-max-join-rate"), ctx.Bool("no-live")}
			return nil
		}
		if err := app.Run(args); err != nil {
			t.Fatalf("parse relay configuration: %v", err)
		}
		return got
	}
	t.Fatal("relay command not found")
	return got
}

func TestRelayLiveFlags(t *testing.T) {
	for _, key := range []string{"CROC_MAX_VIEWERS_PER_ROOM", "CROC_LIVE_MAX_JOIN_RATE", "CROC_NO_LIVE"} {
		unsetEnv(t, key)
	}
	got := runRelayWithCapturedLiveFlags(t, []string{"croc", "relay"})
	if got.maxViewers != livestream.DefaultMaxViewersPerRoom || got.joinRate != livestream.DefaultMaxJoinRate || got.noLive {
		t.Fatalf("defaults = %+v", got)
	}
	got = runRelayWithCapturedLiveFlags(t, []string{"croc", "relay", "--max-viewers-per-room", "17", "--live-max-join-rate", "5", "--no-live"})
	if got != (capturedLiveRelayFlags{17, 5, true}) {
		t.Fatalf("flags = %+v", got)
	}
	t.Setenv("CROC_MAX_VIEWERS_PER_ROOM", "250")
	t.Setenv("CROC_LIVE_MAX_JOIN_RATE", "9")
	got = runRelayWithCapturedLiveFlags(t, []string{"croc", "relay"})
	if got.maxViewers != 250 || got.joinRate != 9 {
		t.Fatalf("environment = %+v", got)
	}
}

func TestRelayRejectsNonPositiveLiveLimits(t *testing.T) {
	for _, arg := range []string{"--max-viewers-per-room=0", "--live-max-join-rate=-1"} {
		err := newApp().Run([]string{"croc", "relay", arg})
		name := strings.SplitN(strings.TrimPrefix(arg, "--"), "=", 2)[0]
		if err == nil || err.Error() != "--"+name+" must be positive" {
			t.Fatalf("%s: err = %v", arg, err)
		}
	}
}

func TestLiveRejectsBadFlags(t *testing.T) {
	unsetEnv(t, "CROC_RELAY")
	unsetEnv(t, "CROC_RELAY6")
	unsetEnv(t, "CROC_LIVE_CODE")
	tests := []struct {
		args []string
		want string
	}{
		{[]string{"croc", "live", "--host", "--code", "a-b-c-d-e-f-0123456789abcdef"}, "give only one of them"},
		{[]string{"croc", "live", "--preferred-layer", "3"}, "--preferred-layer must be"},
		{[]string{"croc", "live", "--ui-port", "70000"}, "--ui-port must be"},
		{[]string{"croc", "--socks5", "127.0.0.1:1080", "live"}, "--socks5 is not supported"},
	}
	for _, tt := range tests {
		err := newApp().Run(tt.args)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Fatalf("%v: err = %v, want %q", tt.args, err, tt.want)
		}
	}
	if err := newApp().Run([]string{"croc", "live"}); !errors.Is(err, errNoRelay) {
		t.Fatalf("live without a relay: err = %v", err)
	}
}
