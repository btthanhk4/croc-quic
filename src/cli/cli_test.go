package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/schollz/croc/v11/internal/cli"
	"github.com/schollz/croc/v11/src/croc"
	"github.com/schollz/croc/v11/src/tcp"
	"github.com/stretchr/testify/require"
)

type blockingCLIReader struct {
	started chan struct{}
	release chan struct{}
}

func TestRunContextVersionHasNoBanner(t *testing.T) {
	for _, flag := range []string{"--version", "-v"} {
		t.Run(flag, func(t *testing.T) {
			output, err := os.CreateTemp(t.TempDir(), "version-output")
			require.NoError(t, err)
			t.Cleanup(func() { output.Close() })
			oldArgs, oldStdout, oldStderr := os.Args, os.Stdout, os.Stderr
			os.Args = []string{"croc", flag}
			os.Stdout, os.Stderr = output, output
			t.Cleanup(func() {
				os.Args, os.Stdout, os.Stderr = oldArgs, oldStdout, oldStderr
			})

			require.NoError(t, RunContext(t.Context()))
			_, err = output.Seek(0, io.SeekStart)
			require.NoError(t, err)
			data, err := io.ReadAll(output)
			require.NoError(t, err)
			require.Equal(t, "croc version "+Version+"\n", string(data))
		})
	}
}

func TestCurveDefaultAndOverrides(t *testing.T) {
	for _, test := range []struct {
		name, explicit, remembered, want string
	}{
		{name: "default", want: "p384"},
		{name: "explicit", explicit: "p521", want: "p521"},
		{name: "remembered", remembered: "p256", want: "p256"},
		{name: "explicit beats remembered", explicit: "p384", remembered: "p256", want: "p384"},
	} {
		for _, receive := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/receive=%v", test.name, receive), func(t *testing.T) {
				app := newApp()
				app.Action = func(ctx *cli.Context) error {
					options := croc.Options{Curve: ctx.String("curve")}
					remembered := croc.Options{Curve: test.remembered}
					if receive {
						applyRememberedReceiveOptions(ctx, &options, remembered)
					} else {
						applyRememberedSendOptions(ctx, &options, remembered)
					}
					require.Equal(t, test.want, options.Curve)
					return nil
				}
				args := []string{"croc"}
				if test.explicit != "" {
					args = append(args, "--curve", test.explicit)
				}
				require.NoError(t, app.Run(args))
			})
		}
	}
}

func (r *blockingCLIReader) Read([]byte) (int, error) {
	select {
	case <-r.started:
	default:
		close(r.started)
	}
	<-r.release
	return 0, io.EOF
}

func TestCopyStdinContextCancelsAndRemovesTemporaryFile(t *testing.T) {
	t.Chdir(t.TempDir())
	reader := &blockingCLIReader{started: make(chan struct{}), release: make(chan struct{})}
	defer close(reader.release)
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := copyStdinContext(ctx, reader)
		result <- err
	}()
	<-reader.started
	started := time.Now()
	cancel()
	select {
	case err := <-result:
		require.ErrorIs(t, err, context.Canceled)
		require.Less(t, time.Since(started), 500*time.Millisecond)
	case <-time.After(500 * time.Millisecond):
		t.Fatal("stdin copy did not stop after cancellation")
	}
	matches, err := filepath.Glob("croc-stdin-*")
	if err != nil {
		t.Fatal(err)
	}
	require.Empty(t, matches, "canceled stdin copy left a temporary file")
}

func TestSendHandlesUnavailableStdin(t *testing.T) {
	stdin, err := os.CreateTemp(t.TempDir(), "closed-stdin")
	if err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if stat, err := stdin.Stat(); err == nil || stat != nil {
		t.Fatalf("closed stdin Stat() = (%v, %v), want (nil, error)", stat, err)
	}

	oldStdin := os.Stdin
	os.Stdin = stdin
	t.Cleanup(func() { os.Stdin = oldStdin })
	t.Setenv("CROC_DO_CHECK", "0")
	// croc-quic needs a relay before it looks at the files.
	t.Setenv("CROC_RELAY", "127.0.0.1:9009")

	for _, args := range [][]string{
		{"croc", "send"},
		{"croc", "--ignore-stdin", "send"},
	} {
		err := newApp().Run(args)
		require.EqualError(t, err, "must specify file: croc send [filename(s) or folder]")
	}
}

func TestRelayMaxRoomsOpenConfiguration(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		unsetEnv(t, "CROC_MAX_ROOMS_OPEN")
		got := runRelayWithCapturedMaxRooms(t, []string{"croc", "relay"})
		if got != tcp.DEFAULT_MAX_ROOMS_OPEN {
			t.Fatalf("default max rooms open = %d, want %d", got, tcp.DEFAULT_MAX_ROOMS_OPEN)
		}
	})

	t.Run("flag", func(t *testing.T) {
		unsetEnv(t, "CROC_MAX_ROOMS_OPEN")
		got := runRelayWithCapturedMaxRooms(t, []string{"croc", "relay", "--max-rooms-open", "17"})
		if got != 17 {
			t.Fatalf("flag max rooms open = %d, want 17", got)
		}
	})

	t.Run("environment", func(t *testing.T) {
		t.Setenv("CROC_MAX_ROOMS_OPEN", "23")
		got := runRelayWithCapturedMaxRooms(t, []string{"croc", "relay"})
		if got != 23 {
			t.Fatalf("environment max rooms open = %d, want 23", got)
		}
	})
}

func TestRelayRejectsNonPositiveMaxRoomsOpen(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		t.Run(value, func(t *testing.T) {
			unsetEnv(t, "CROC_MAX_ROOMS_OPEN")
			app := newApp()
			err := app.Run([]string{"croc", "relay", "--max-rooms-open=" + value})
			if err == nil {
				t.Fatalf("--max-rooms-open=%s unexpectedly succeeded", value)
			}
			if got := err.Error(); got != "--max-rooms-open must be positive" {
				t.Fatalf("unexpected error: %q", got)
			}
		})
	}
}

func TestRelayStopsPromptlyWhenCommandContextIsCanceled(t *testing.T) {
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(udp.LocalAddr().(*net.UDPAddr).Port)
	_ = udp.Close()

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- newApp().RunContext(ctx, []string{
			"croc", "relay", "--host", "127.0.0.1", "--port", port,
		})
	}()
	address := net.JoinHostPort("127.0.0.1", port)
	require.Eventually(t, func() bool { return tcp.PingServer(address) == nil }, 2*time.Second, 10*time.Millisecond)
	started := time.Now()
	cancel()
	select {
	case err := <-result:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatalf("relay cancellation returned %v", err)
		}
		if elapsed := time.Since(started); elapsed >= 500*time.Millisecond {
			t.Fatalf("relay cancellation took %s", elapsed)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("relay did not stop after command context cancellation")
	}
}

func TestRelayHandshakeGuardConfiguration(t *testing.T) {
	for _, key := range []string{"CROC_MAX_PENDING_HANDSHAKES_PER_SOURCE", "CROC_FIRST_MESSAGE_TIMEOUT"} {
		unsetEnv(t, key)
	}
	t.Run("defaults", func(t *testing.T) {
		unsetEnv(t, "CROC_MAX_PENDING_HANDSHAKES")
		unsetEnv(t, "CROC_HANDSHAKE_TIMEOUT")
		got := runRelayWithCapturedConfig(t, []string{"croc", "relay"})
		if got.maxPendingHandshakes != tcp.DEFAULT_MAX_PENDING_HANDSHAKES {
			t.Fatalf("default max pending handshakes = %d, want %d", got.maxPendingHandshakes, tcp.DEFAULT_MAX_PENDING_HANDSHAKES)
		}
		if got.handshakeTimeout != tcp.DEFAULT_HANDSHAKE_TIMEOUT {
			t.Fatalf("default handshake timeout = %s, want %s", got.handshakeTimeout, tcp.DEFAULT_HANDSHAKE_TIMEOUT)
		}
		if got.maxPendingHandshakesPerSource != tcp.DEFAULT_MAX_PENDING_HANDSHAKES_PER_SOURCE || got.firstMessageTimeout != tcp.DEFAULT_FIRST_MESSAGE_TIMEOUT {
			t.Fatalf("unexpected source/first-message defaults: %+v", got)
		}
	})

	t.Run("flags", func(t *testing.T) {
		unsetEnv(t, "CROC_MAX_PENDING_HANDSHAKES")
		unsetEnv(t, "CROC_HANDSHAKE_TIMEOUT")
		got := runRelayWithCapturedConfig(t, []string{
			"croc", "relay",
			"--max-pending-handshakes", "19",
			"--handshake-timeout", "7m",
			"--max-pending-handshakes-per-source", "83",
			"--first-message-timeout", "9m",
		})
		if got.maxPendingHandshakes != 19 {
			t.Fatalf("max pending handshakes = %d, want 19", got.maxPendingHandshakes)
		}
		if got.handshakeTimeout != 7*time.Minute {
			t.Fatalf("handshake timeout = %s, want 7m", got.handshakeTimeout)
		}
		if got.maxPendingHandshakesPerSource != 83 || got.firstMessageTimeout != 9*time.Minute {
			t.Fatalf("unexpected source/first-message flags: %+v", got)
		}
	})

	t.Run("environment", func(t *testing.T) {
		t.Setenv("CROC_MAX_PENDING_HANDSHAKES", "23")
		t.Setenv("CROC_HANDSHAKE_TIMEOUT", "8m")
		t.Setenv("CROC_MAX_PENDING_HANDSHAKES_PER_SOURCE", "31")
		t.Setenv("CROC_FIRST_MESSAGE_TIMEOUT", "10m")
		got := runRelayWithCapturedConfig(t, []string{"croc", "relay"})
		if got.maxPendingHandshakes != 23 {
			t.Fatalf("max pending handshakes = %d, want 23", got.maxPendingHandshakes)
		}
		if got.handshakeTimeout != 8*time.Minute {
			t.Fatalf("handshake timeout = %s, want 8m", got.handshakeTimeout)
		}
		if got.maxPendingHandshakesPerSource != 31 || got.firstMessageTimeout != 10*time.Minute {
			t.Fatalf("unexpected source/first-message environment: %+v", got)
		}
	})
	t.Run("flags override environment", func(t *testing.T) {
		t.Setenv("CROC_MAX_PENDING_HANDSHAKES_PER_SOURCE", "8")
		t.Setenv("CROC_FIRST_MESSAGE_TIMEOUT", "2m")
		got := runRelayWithCapturedConfig(t, []string{"croc", "relay", "--max-pending-handshakes-per-source=3", "--first-message-timeout=7s"})
		if got.maxPendingHandshakesPerSource != 3 || got.firstMessageTimeout != 7*time.Second {
			t.Fatalf("flags did not override environment: %+v", got)
		}
	})
}

func TestRelayRejectsNonPositiveHandshakeGuards(t *testing.T) {
	tests := []struct {
		name string
		arg  string
		want string
	}{
		{name: "zero pending", arg: "--max-pending-handshakes=0", want: "--max-pending-handshakes must be positive"},
		{name: "negative pending", arg: "--max-pending-handshakes=-1", want: "--max-pending-handshakes must be positive"},
		{name: "zero source pending", arg: "--max-pending-handshakes-per-source=0", want: "--max-pending-handshakes-per-source must be positive"},
		{name: "negative source pending", arg: "--max-pending-handshakes-per-source=-1", want: "--max-pending-handshakes-per-source must be positive"},
		{name: "zero first message timeout", arg: "--first-message-timeout=0s", want: "--first-message-timeout must be positive"},
		{name: "negative first message timeout", arg: "--first-message-timeout=-1s", want: "--first-message-timeout must be positive"},
		{name: "zero timeout", arg: "--handshake-timeout=0s", want: "--handshake-timeout must be positive"},
		{name: "negative timeout", arg: "--handshake-timeout=-1s", want: "--handshake-timeout must be positive"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			unsetEnv(t, "CROC_MAX_PENDING_HANDSHAKES")
			unsetEnv(t, "CROC_HANDSHAKE_TIMEOUT")
			unsetEnv(t, "CROC_MAX_PENDING_HANDSHAKES_PER_SOURCE")
			unsetEnv(t, "CROC_FIRST_MESSAGE_TIMEOUT")
			err := newApp().Run([]string{"croc", "relay", tt.arg})
			if err == nil {
				t.Fatalf("%s unexpectedly succeeded", tt.arg)
			}
			if err.Error() != tt.want {
				t.Fatalf("unexpected error: %q", err)
			}
		})
	}
}

func TestRelayAdmissionLimitConfiguration(t *testing.T) {
	for _, key := range []string{"CROC_SOURCE_JOIN_LIMIT", "CROC_ROOM_JOIN_LIMIT", "CROC_JOIN_LIMIT_WINDOW"} {
		unsetEnv(t, key)
	}
	t.Run("defaults", func(t *testing.T) {
		got := runRelayWithCapturedConfig(t, []string{"croc", "relay"})
		if got.sourceJoinLimit != tcp.DEFAULT_SOURCE_JOIN_LIMIT ||
			got.roomJoinLimit != tcp.DEFAULT_ROOM_JOIN_LIMIT ||
			got.joinLimitWindow != tcp.DEFAULT_JOIN_LIMIT_WINDOW {
			t.Fatalf("unexpected default admission configuration: %+v", got)
		}
	})
	t.Run("flags", func(t *testing.T) {
		got := runRelayWithCapturedConfig(t, []string{
			"croc", "relay",
			"--source-join-limit", "12",
			"--room-join-limit", "5",
			"--join-limit-window", "45s",
		})
		if got.sourceJoinLimit != 12 || got.roomJoinLimit != 5 || got.joinLimitWindow != 45*time.Second {
			t.Fatalf("unexpected flag admission configuration: %+v", got)
		}
	})
	t.Run("environment", func(t *testing.T) {
		t.Setenv("CROC_SOURCE_JOIN_LIMIT", "13")
		t.Setenv("CROC_ROOM_JOIN_LIMIT", "4")
		t.Setenv("CROC_JOIN_LIMIT_WINDOW", "30s")
		got := runRelayWithCapturedConfig(t, []string{"croc", "relay"})
		if got.sourceJoinLimit != 13 || got.roomJoinLimit != 4 || got.joinLimitWindow != 30*time.Second {
			t.Fatalf("unexpected environment admission configuration: %+v", got)
		}
	})
}

func TestRelayRejectsNonPositiveAdmissionLimits(t *testing.T) {
	tests := []struct {
		arg  string
		want string
	}{
		{arg: "--source-join-limit=0", want: "--source-join-limit must be positive"},
		{arg: "--room-join-limit=-1", want: "--room-join-limit must be positive"},
		{arg: "--join-limit-window=0s", want: "--join-limit-window must be positive"},
	}
	for _, tt := range tests {
		t.Run(tt.arg, func(t *testing.T) {
			for _, key := range []string{"CROC_SOURCE_JOIN_LIMIT", "CROC_ROOM_JOIN_LIMIT", "CROC_JOIN_LIMIT_WINDOW"} {
				unsetEnv(t, key)
			}
			err := newApp().Run([]string{"croc", "relay", tt.arg})
			if err == nil || err.Error() != tt.want {
				t.Fatalf("error = %v, want %q", err, tt.want)
			}
		})
	}
}

func runRelayWithCapturedMaxRooms(t *testing.T, args []string) int {
	t.Helper()
	return runRelayWithCapturedConfig(t, args).maxRoomsOpen
}

type capturedRelayConfig struct {
	maxRoomsOpen                  int
	maxPendingHandshakes          int
	maxPendingHandshakesPerSource int
	firstMessageTimeout           time.Duration
	handshakeTimeout              time.Duration
	sourceJoinLimit               int
	roomJoinLimit                 int
	joinLimitWindow               time.Duration
}

func runRelayWithCapturedConfig(t *testing.T, args []string) capturedRelayConfig {
	t.Helper()
	app := newApp()
	var got capturedRelayConfig
	for _, command := range app.Commands {
		if command.Name != "relay" {
			continue
		}
		command.Action = func(ctx *cli.Context) error {
			got.maxRoomsOpen = ctx.Int("max-rooms-open")
			got.maxPendingHandshakes = ctx.Int("max-pending-handshakes")
			got.maxPendingHandshakesPerSource = ctx.Int("max-pending-handshakes-per-source")
			got.firstMessageTimeout = ctx.Duration("first-message-timeout")
			got.handshakeTimeout = ctx.Duration("handshake-timeout")
			got.sourceJoinLimit = ctx.Int("source-join-limit")
			got.roomJoinLimit = ctx.Int("room-join-limit")
			got.joinLimitWindow = ctx.Duration("join-limit-window")
			return nil
		}
		if err := app.Run(args); err != nil {
			t.Fatalf("parse relay configuration: %v", err)
		}
		return got
	}
	t.Fatal("relay command not found")
	return capturedRelayConfig{}
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	oldValue, wasSet := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}
	t.Cleanup(func() {
		if wasSet {
			if err := os.Setenv(key, oldValue); err != nil {
				t.Errorf("restore %s: %v", key, err)
			}
			return
		}
		if err := os.Unsetenv(key); err != nil {
			t.Errorf("clear %s: %v", key, err)
		}
	})
}

func TestWritePrivateConfigFile(t *testing.T) {
	tests := []struct {
		name     string
		existing bool
	}{
		{name: "new config"},
		{name: "existing permissive config", existing: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "config.json")
			if tt.existing {
				if err := os.WriteFile(configPath, []byte("old secret"), 0o644); err != nil {
					t.Fatalf("create existing config: %v", err)
				}
				if err := os.Chmod(configPath, 0o644); err != nil {
					t.Fatalf("make existing config permissive: %v", err)
				}
			}

			want := []byte(`{"RelayPassword":"new secret"}`)
			if err := writePrivateConfigFile(configPath, want); err != nil {
				t.Fatalf("write private config: %v", err)
			}

			got, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatalf("read config: %v", err)
			}
			if string(got) != string(want) {
				t.Fatalf("config contents = %q, want %q", got, want)
			}

			if runtime.GOOS != "windows" {
				info, err := os.Stat(configPath)
				if err != nil {
					t.Fatalf("stat config: %v", err)
				}
				if gotMode := info.Mode().Perm(); gotMode != 0o600 {
					t.Fatalf("config permissions = %o, want 600", gotMode)
				}
			}
		})
	}
}

// determinePass should trim a pass from --pass/CROC_PASS, not just from a file.
func TestDeterminePassTrimsEnvValue(t *testing.T) {
	set := flag.NewFlagSet("test", flag.ContinueOnError)
	set.String("pass", "", "")
	if err := set.Set("pass", "pass123\n"); err != nil {
		t.Fatalf("failed to set flag: %v", err)
	}
	ctx := cli.NewContext(nil, set, nil)

	got := determinePass(ctx)
	want := "pass123"
	if got != want {
		t.Errorf("determinePass(%q) = %q, want %q", "pass123\\n", got, want)
	}
}

func TestTransportIsSendOnlyAndDefaultsToAuto(t *testing.T) {
	app := newApp()
	var got string
	var sendHasTransport bool
	for _, command := range app.Commands {
		if command.Name == "send" {
			for _, sendFlag := range command.Flags {
				if sendFlag.Names()[0] == "transport" {
					sendHasTransport = true
					break
				}
			}
			command.Action = func(ctx *cli.Context) error {
				got = ctx.String("transport")
				return nil
			}
		}
	}
	if err := app.Run([]string{"croc", "send"}); err != nil {
		t.Fatalf("parse default transport: %v", err)
	}
	if got != "auto" {
		t.Fatalf("default transport = %q, want auto", got)
	}
	if err := app.Run([]string{"croc", "send", "--transport", "derp"}); err != nil {
		t.Fatalf("parse --transport derp: %v", err)
	}
	if got != "derp" {
		t.Fatalf("transport = %q, want derp", got)
	}
	if !sendHasTransport {
		t.Fatal("--transport is not registered on the send command")
	}
	for _, rootFlag := range app.Flags {
		if rootFlag.Names()[0] == "transport" {
			t.Fatal("--transport must not be registered as a root flag")
		}
	}
	if err := newApp().Run([]string{"croc", "--transport", "derp", "code"}); err == nil || !strings.Contains(err.Error(), "flag provided but not defined") {
		t.Fatalf("receiver-side --transport error = %v", err)
	}
}

func TestTransportRejectsInvalidValuesAndIncompatibleCLIOptions(t *testing.T) {
	type transportErrorTest struct {
		name string
		args []string
		want string
	}
	tests := []transportErrorTest{
		{
			name: "invalid",
			args: []string{"croc", "--ignore-stdin", "send", "--transport", "magic", "--text", "hello"},
			want: `invalid transport "magic" (choose auto, derp, or relay)`,
		},
		// croc-quic has no local relay, LAN discovery or proxies.
		{
			name: "local",
			args: []string{"croc", "--local", "--ignore-stdin", "send", "--text", "hello"},
			want: "--local and --ip are not available in croc-quic: every transfer goes through a QUIC relay",
		},
		{
			name: "ip",
			args: []string{"croc", "--ip", "192.0.2.1:9009", "--ignore-stdin", "send", "--text", "hello"},
			want: "--local and --ip are not available in croc-quic: every transfer goes through a QUIC relay",
		},
		{
			name: "socks5",
			args: []string{"croc", "--socks5", "127.0.0.1:1080", "--ignore-stdin", "send", "--text", "hello"},
			want: "--socks5 is not supported: croc-quic sends only QUIC over UDP to the relay and has no proxy or TCP fallback",
		},
		{
			name: "no relay",
			args: []string{"croc", "--relay", "", "--ignore-stdin", "send", "--text", "hello"},
			want: "croc-quic has no public relay: pass --relay host:port (or set CROC_RELAY) and the relay's --relay-cert-sha256",
		},
	}
	if _, downgraded, err := croc.ResolveTransportMode(string(croc.TransportDERP)); err != nil {
		t.Fatal(err)
	} else if !downgraded {
		tests = append(tests, transportErrorTest{
			name: "qrcode",
			args: []string{"croc", "--ignore-stdin", "send", "--transport", "derp", "--qrcode", "unused"},
			want: "--transport derp cannot be combined with --qrcode",
		})
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := newApp().Run(test.args)
			if err == nil || err.Error() != test.want {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestSendHashDefaultsToXXHash(t *testing.T) {
	app := newApp()
	var algorithm string
	for _, command := range app.Commands {
		if command.Name == "send" {
			command.Action = func(ctx *cli.Context) error {
				algorithm = ctx.String("hash")
				return nil
			}
		}
	}
	if err := app.Run([]string{"croc", "send"}); err != nil {
		t.Fatal(err)
	}
	if algorithm != "xxhash" {
		t.Fatalf("default hash = %q", algorithm)
	}
}

func TestServeIsNotRegistered(t *testing.T) {
	for _, command := range newApp().Commands {
		if command.Name == "serve" {
			t.Fatal("serve belongs to the standalone croc-web binary")
		}
	}
	if err := newApp().Run([]string{"croc", "serve"}); err == nil || err.Error() != "the web server has moved to the standalone croc-web binary" {
		t.Fatalf("croc serve error = %v", err)
	}
}

func TestLettersFlagPreservesSuppliedCode(t *testing.T) {
	for _, test := range []struct {
		name, argument, env, remembered, want string
	}{
		{name: "environment", env: "env-secret", argument: "argument-secret", want: "env-secret"},
		{name: "explicit", argument: "argument-secret", remembered: "remembered-secret", want: "argument-secret"},
		{name: "remembered", remembered: "remembered-secret", want: "remembered-secret"},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := newApp()
			for _, command := range app.Commands {
				if command.Name != "send" {
					continue
				}
				command.Action = func(ctx *cli.Context) error {
					require.True(t, ctx.Bool("letters"))
					options := croc.Options{SharedSecret: ctx.String("code")}
					applyRememberedSendOptions(ctx, &options, croc.Options{SharedSecret: test.remembered})
					secret := resolveSendSharedSecret(options.SharedSecret, test.env)
					require.Equal(t, test.want, secret)
					return nil
				}
			}
			args := []string{"croc", "send", "--letters"}
			if test.argument != "" {
				args = append(args, "--code", test.argument)
			}
			require.NoError(t, app.Run(args))
		})
	}
}

func TestResolveSendSharedSecret(t *testing.T) {
	t.Run("uses env secret", func(t *testing.T) {
		got := resolveSendSharedSecret("generated-secret", "password-example")
		if got != "password-example" {
			t.Fatalf("expected env secret, got %q", got)
		}
	})

	t.Run("falls back to existing secret when env is empty", func(t *testing.T) {
		got := resolveSendSharedSecret("generated-secret", "")
		if got != "generated-secret" {
			t.Fatalf("expected existing secret, got %q", got)
		}
	})
}

func TestShouldExitForUnixSendCode(t *testing.T) {
	tests := []struct {
		name                string
		goos                string
		codeFlagSet         bool
		classicInsecureMode bool
		envSecret           string
		want                bool
	}{
		{
			name:                "unix with code flag and no env exits",
			goos:                "linux",
			codeFlagSet:         true,
			classicInsecureMode: false,
			envSecret:           "",
			want:                true,
		},
		{
			name:                "unix with env set does not exit",
			goos:                "linux",
			codeFlagSet:         true,
			classicInsecureMode: false,
			envSecret:           "password-example",
			want:                false,
		},
		{
			name:                "classic mode does not exit",
			goos:                "linux",
			codeFlagSet:         true,
			classicInsecureMode: true,
			envSecret:           "",
			want:                false,
		},
		{
			name:                "windows does not exit",
			goos:                "windows",
			codeFlagSet:         true,
			classicInsecureMode: false,
			envSecret:           "",
			want:                false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shouldExitForUnixSendCode(tt.goos, tt.codeFlagSet, tt.classicInsecureMode, tt.envSecret)
			if got != tt.want {
				t.Fatalf("expected %v, got %v", tt.want, got)
			}
		})
	}
}

func TestApplyRememberedSendOptionsDisableClipboard(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		remembered bool
		want       bool
	}{
		{
			name:       "inherits remembered true",
			args:       []string{"croc", "send"},
			remembered: true,
			want:       true,
		},
		{
			name:       "inherits remembered false",
			args:       []string{"croc", "send"},
			remembered: false,
			want:       false,
		},
		{
			name:       "explicit false overrides remembered true",
			args:       []string{"croc", "--disable-clipboard=false", "send"},
			remembered: true,
			want:       false,
		},
		{
			name:       "explicit true overrides remembered false",
			args:       []string{"croc", "--disable-clipboard", "send"},
			remembered: false,
			want:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newApp()
			for _, command := range app.Commands {
				if command.Name != "send" {
					continue
				}
				var got croc.Options
				command.Action = func(ctx *cli.Context) error {
					got.DisableClipboard = ctx.Bool("disable-clipboard")
					applyRememberedSendOptions(ctx, &got, croc.Options{DisableClipboard: tt.remembered})
					return nil
				}
				if err := app.Run(tt.args); err != nil {
					t.Fatalf("apply remembered send options: %v", err)
				}
				if got.DisableClipboard != tt.want {
					t.Fatalf("DisableClipboard = %v, want %v", got.DisableClipboard, tt.want)
				}
				return
			}
			t.Fatal("send command not found")
		})
	}
}

func TestApplyRememberedSendOptionsNoCompressAndZip(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want bool
	}{
		{"inherits remembered no-compress and zip", []string{"croc", "send"}, true},
		{"explicit false overrides remembered no-compress and zip", []string{"croc", "--no-compress=false", "send", "--zip=false"}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := newApp()
			for _, command := range app.Commands {
				if command.Name != "send" {
					continue
				}
				command.Action = func(ctx *cli.Context) error {
					options := croc.Options{NoCompress: ctx.Bool("no-compress"), ZipFolder: ctx.Bool("zip")}
					applyRememberedSendOptions(ctx, &options, croc.Options{NoCompress: true, ZipFolder: true})
					if options.NoCompress != test.want {
						t.Errorf("NoCompress = %v, want %v", options.NoCompress, test.want)
					}
					if options.ZipFolder != test.want {
						t.Errorf("ZipFolder = %v, want %v", options.ZipFolder, test.want)
					}
					return nil
				}
				if err := app.Run(test.args); err != nil {
					t.Fatal(err)
				}
				return
			}
			t.Fatal("send command not found")
		})
	}
}

func TestApplyRememberedSendOptionsAskConfirmQuiet(t *testing.T) {
	for _, test := range []struct {
		name       string
		args       []string
		remembered croc.Options
		want       bool
	}{
		{"inherits remembered ask confirm quiet", []string{"croc", "send"}, croc.Options{Ask: true, Confirm: true, Quiet: true}, true},
		{"explicit false overrides remembered true", []string{"croc", "--ask=false", "--confirm=false", "--quiet=false", "send"}, croc.Options{Ask: true, Confirm: true, Quiet: true}, false},
		{"explicit true overrides remembered false", []string{"croc", "--ask", "--confirm", "--quiet", "send"}, croc.Options{}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := newApp()
			for _, command := range app.Commands {
				if command.Name != "send" {
					continue
				}
				command.Action = func(ctx *cli.Context) error {
					options := croc.Options{Ask: ctx.Bool("ask"), Confirm: ctx.Bool("confirm"), Quiet: ctx.Bool("quiet")}
					applyRememberedSendOptions(ctx, &options, test.remembered)
					if options.Ask != test.want || options.Confirm != test.want || options.Quiet != test.want {
						t.Errorf("ask=%v confirm=%v quiet=%v, want %v", options.Ask, options.Confirm, options.Quiet, test.want)
					}
					return nil
				}
				if err := app.Run(test.args); err != nil {
					t.Fatal(err)
				}
				return
			}
			t.Fatal("send command not found")
		})
	}
}

func TestApplyRememberedSendOptionsTransport(t *testing.T) {
	for _, test := range []struct {
		name       string
		args       []string
		remembered croc.TransportMode
		want       croc.TransportMode
	}{
		{
			name:       "inherits remembered DERP",
			args:       []string{"croc", "send"},
			remembered: croc.TransportDERP,
			want:       croc.TransportDERP,
		},
		{
			name:       "explicit relay overrides remembered DERP",
			args:       []string{"croc", "send", "--transport", "relay"},
			remembered: croc.TransportDERP,
			want:       croc.TransportRelay,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := newApp()
			for _, command := range app.Commands {
				if command.Name != "send" {
					continue
				}
				command.Action = func(ctx *cli.Context) error {
					got, err := croc.ParseTransportMode(ctx.String("transport"))
					if err != nil {
						return err
					}
					options := croc.Options{Transport: got}
					applyRememberedSendOptions(ctx, &options, croc.Options{Transport: test.remembered})
					if options.Transport != test.want {
						t.Fatalf("Transport = %q, want %q", options.Transport, test.want)
					}
					return nil
				}
				if err := app.Run(test.args); err != nil {
					t.Fatal(err)
				}
				return
			}
			t.Fatal("send command not found")
		})
	}
}

func TestApplyRememberedReceiveOptions(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		remembered croc.Options
		want       croc.Options
	}{
		{
			name:       "inherits remembered stdout ask confirm quiet",
			args:       []string{"croc"},
			remembered: croc.Options{Stdout: true, Ask: true, Confirm: true, Quiet: true},
			want:       croc.Options{Stdout: true, Ask: true, Confirm: true, Quiet: true},
		},
		{
			name:       "explicit false overrides remembered true",
			args:       []string{"croc", "--stdout=false", "--ask=false", "--confirm=false", "--quiet=false"},
			remembered: croc.Options{Stdout: true, Ask: true, Confirm: true, Quiet: true},
			want:       croc.Options{},
		},
		{
			name:       "explicit true overrides remembered false",
			args:       []string{"croc", "--stdout", "--ask", "--confirm", "--quiet"},
			remembered: croc.Options{},
			want:       croc.Options{Stdout: true, Ask: true, Confirm: true, Quiet: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			app := newApp()
			var got croc.Options
			app.Action = func(ctx *cli.Context) error {
				got = croc.Options{
					Stdout:  ctx.Bool("stdout"),
					Ask:     ctx.Bool("ask"),
					Confirm: ctx.Bool("confirm"),
					Quiet:   ctx.Bool("quiet"),
				}
				applyRememberedReceiveOptions(ctx, &got, tt.remembered)
				return nil
			}
			if err := app.Run(tt.args); err != nil {
				t.Fatalf("apply remembered receive options: %v", err)
			}
			if got.Stdout != tt.want.Stdout || got.Ask != tt.want.Ask || got.Confirm != tt.want.Confirm || got.Quiet != tt.want.Quiet {
				t.Fatalf("stdout=%v ask=%v confirm=%v quiet=%v, want stdout=%v ask=%v confirm=%v quiet=%v",
					got.Stdout, got.Ask, got.Confirm, got.Quiet,
					tt.want.Stdout, tt.want.Ask, tt.want.Confirm, tt.want.Quiet)
			}
		})
	}
}

func TestApplyRememberedSendOptionsThrottleUpload(t *testing.T) {
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{"inherits remembered upload limit", []string{"croc", "send"}, "500k"},
		{"explicit limit overrides remembered upload limit", []string{"croc", "--throttleUpload", "200k", "send"}, "200k"},
		{"explicit empty limit clears remembered upload limit", []string{"croc", "--throttleUpload=", "send"}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := newApp()
			for _, command := range app.Commands {
				if command.Name != "send" {
					continue
				}
				command.Action = func(ctx *cli.Context) error {
					options := croc.Options{ThrottleUpload: ctx.String("throttleUpload")}
					applyRememberedSendOptions(ctx, &options, croc.Options{ThrottleUpload: "500k"})
					if options.ThrottleUpload != test.want {
						t.Errorf("ThrottleUpload = %q, want %q", options.ThrottleUpload, test.want)
					}
					return nil
				}
				if err := app.Run(test.args); err != nil {
					t.Fatal(err)
				}
				return
			}
			t.Fatal("send command not found")
		})
	}
}
