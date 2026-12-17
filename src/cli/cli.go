package cli

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/schollz/croc/v11/internal/cli"
	"github.com/schollz/croc/v11/src/codephrase"
	"github.com/schollz/croc/v11/src/croc"
	"github.com/schollz/croc/v11/src/livestream"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/models"
	"github.com/schollz/croc/v11/src/pakekey"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/tcp"
	"github.com/schollz/croc/v11/src/termui"
	"github.com/schollz/croc/v11/src/utils"
	buildversion "github.com/schollz/croc/v11/src/version"
	"github.com/schollz/pake/v3"
)

// Version specifies the version
var Version = buildversion.Value

// Run will run the command line program
func Run() (err error) {
	return RunContext(context.Background())
}

// RunContext runs the command line program and propagates cancellation to
// context-aware commands such as croc ssh.
func RunContext(ctx context.Context) (err error) {
	// use all of the processors
	runtime.GOMAXPROCS(runtime.NumCPU())

	// Keep version queries machine-readable, including for older updaters that
	// combine stdout and stderr when inspecting this executable.
	versionOnly := len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-v")
	if !versionOnly {
		output, colorEnabled := termui.Output(os.Stderr)
		writeDonationMessage(output, colorEnabled)
	}
	err = newApp().RunContext(ctx, os.Args)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

func writeDonationMessage(output io.Writer, colorEnabled bool) {
	const headline = "help is needed"
	const donationPrompt = "Every $1 helps sustain croc:"
	lines := []string{
		termui.Color("I personally cover $320/month in server costs to keep croc free.", termui.Bold+termui.Magenta, colorEnabled),
		termui.Color("Your contribution is needed to sustain this service.", termui.Magenta, colorEnabled),
		termui.Color(donationPrompt, termui.Magenta, colorEnabled) + " " +
			termui.Color("https://github.com/sponsors/schollz", termui.BrightMagenta, colorEnabled),
		fmt.Sprintf("%*s %s", len(donationPrompt), "BTC:",
			termui.Color("3DkN7b4X2qBHA6je6UsnmkcLPJNsrKYN2Y", termui.BrightMagenta, colorEnabled)),
	}
	width := len(headline)
	for _, line := range lines {
		width = max(width, len(termui.Plain(line)))
	}
	heading := strings.Repeat(" ", (width-len(headline))/2) +
		termui.Color(headline, termui.Bold+termui.BrightMagenta, colorEnabled)
	lines = append([]string{heading}, lines...)
	border := termui.Color("+"+strings.Repeat("-", width+2)+"+", termui.Magenta, colorEnabled)
	side := termui.Color("|", termui.Magenta, colorEnabled)
	fmt.Fprintln(output, border)
	for _, line := range lines {
		fmt.Fprintf(output, "%s %s%s %s\n", side, line, strings.Repeat(" ", width-len(termui.Plain(line))), side)
	}
	fmt.Fprintln(output, border)
}

func newApp() *cli.App {
	app := cli.NewApp()
	app.Name = "croc"
	app.Version = Version
	app.Compiled = time.Now()
	app.Usage = "securely transfer files over QUIC (croc-quic, incompatible with TCP croc)"
	app.UsageText = `croc [GLOBAL OPTIONS] [COMMAND] [COMMAND OPTIONS] [filename(s) or folder]

   USAGE EXAMPLES:
   Send a file:
      croc send file.txt

      -git to respect your .gitignore
   Send multiple files:
      croc send file1.txt file2.txt file3.txt
    or
      croc send *.jpg

   Send everything in a folder:
      croc send example-folder-name

   Send a file with a custom code:
      croc send --code secret-code file.txt

   Send a file with a random letter code:
      croc send --letters file.txt

   Receive a file using code:
      croc secret-code

   Run a relay (one UDP port) and print its certificate fingerprint:
      croc relay --port 9009

   Send and receive through it (croc-quic has no public relay):
      croc --relay relay.example:9009 --relay-cert-sha256 <fingerprint> send file.txt
      croc --relay relay.example:9009 --relay-cert-sha256 <fingerprint> secret-code`
	app.Commands = []*cli.Command{
		{
			Name:        "send",
			Usage:       "send file(s), or folder (see options with croc send -h)",
			Description: "send file(s), or folder",
			ArgsUsage:   "[filename(s) or folder]",
			Flags: []cli.Flag{
				&cli.BoolFlag{Name: "zip", Usage: "zip folder before sending"},
				&cli.StringFlag{Name: "code", Aliases: []string{"c"}, Usage: "codephrase used to connect to relay (at least 6 characters)"},
				&cli.BoolFlag{Name: "letters", Usage: "generate three groups of eight random lowercase letters when no code is supplied"},
				&cli.StringFlag{Name: "transport", Value: string(croc.TransportAuto), Usage: "sender file data transport; croc-quic always uses QUIC streams through the relay (derp falls back to it)"},
				&cli.StringFlag{Name: "hash", Value: "xxhash", Usage: "hash algorithm (xxhash, imohash, md5, highway)"},
				&cli.StringFlag{Name: "text", Aliases: []string{"t"}, Usage: "send some text"},
				&cli.BoolFlag{Name: "no-local", Usage: "ignored: croc-quic never starts a local relay"},
				&cli.BoolFlag{Name: "no-multi", Usage: "use a single data stream (same as --streams 1)"},
				&cli.BoolFlag{Name: "git", Usage: "enable .gitignore respect / don't send ignored files"},
				&cli.BoolFlag{Name: "qrcode", Aliases: []string{"qr"}, Usage: "ignored: croc-quic has no web receive link to show"},
				&cli.StringFlag{Name: "exclude", Value: "", Usage: "exclude files if they contain any of the comma separated strings"},
				&cli.StringFlag{Name: "exclude-file", Value: "", Usage: "exclude files matching any of the comma separated relative paths exactly"},
				&cli.StringFlag{Name: "socks5", Value: "", Usage: "not supported: croc-quic sends only QUIC over UDP"},
				&cli.StringFlag{Name: "connect", Value: "", Usage: "not supported: croc-quic sends only QUIC over UDP"},
			},
			HelpName: "croc send",
			Action:   send,
		},
		{
			Name:        "relay",
			Usage:       "start a croc-quic relay (one UDP port)",
			Description: "start a QUIC relay; it prints the SHA-256 fingerprint of its certificate for --relay-cert-sha256",
			HelpName:    "croc relay",
			Action:      relay,
			Flags: []cli.Flag{
				&cli.StringFlag{Name: "host", Usage: "host of the relay"},
				&cli.IntFlag{Name: "port", Value: 9009, Usage: "UDP port of the relay (all QUIC connections and streams)", EnvVars: []string{"CROC_PORT"}},
				&cli.StringFlag{Name: "tls-cert", Usage: "PEM certificate chain of the relay (default: generate a self-signed certificate)", EnvVars: []string{"CROC_TLS_CERT"}},
				&cli.StringFlag{Name: "tls-key", Usage: "PEM private key for --tls-cert", EnvVars: []string{"CROC_TLS_KEY"}},
				&cli.BoolFlag{Name: "retry", Usage: "validate client addresses with a QUIC Retry before admitting them (costs one round trip)", EnvVars: []string{"CROC_RETRY"}},
				&cli.IntFlag{Name: "retry-above", Value: tcp.DEFAULT_RETRY_ABOVE_HANDSHAKES, Usage: "validate client addresses with a QUIC Retry while at least this many QUIC handshakes are in progress (0: only with --retry)", EnvVars: []string{"CROC_RETRY_ABOVE"}},
				&cli.IntFlag{Name: "max-conns-per-source", Value: tcp.DEFAULT_MAX_CONNECTIONS_PER_SOURCE, Usage: "maximum QUIC connections open at once from one source IP (0: no limit)", EnvVars: []string{"CROC_MAX_CONNS_PER_SOURCE"}},
				&cli.IntFlag{Name: "max-rooms-open", Value: tcp.DEFAULT_MAX_ROOMS_OPEN, Usage: "maximum waiting rooms", EnvVars: []string{"CROC_MAX_ROOMS_OPEN"}},
				&cli.IntFlag{Name: "max-pending-handshakes", Value: tcp.DEFAULT_MAX_PENDING_HANDSHAKES, Usage: "maximum incomplete stream handshakes", EnvVars: []string{"CROC_MAX_PENDING_HANDSHAKES"}},
				&cli.IntFlag{Name: "max-pending-handshakes-per-source", Value: tcp.DEFAULT_MAX_PENDING_HANDSHAKES_PER_SOURCE, Usage: "maximum incomplete stream handshakes per source IP", EnvVars: []string{"CROC_MAX_PENDING_HANDSHAKES_PER_SOURCE"}},
				&cli.DurationFlag{Name: "first-message-timeout", Value: tcp.DEFAULT_FIRST_MESSAGE_TIMEOUT, Usage: "maximum time from accepting a connection to its first complete protocol message", EnvVars: []string{"CROC_FIRST_MESSAGE_TIMEOUT"}},
				&cli.DurationFlag{Name: "handshake-timeout", Value: tcp.DEFAULT_HANDSHAKE_TIMEOUT, Usage: "maximum time for an initial relay handshake", EnvVars: []string{"CROC_HANDSHAKE_TIMEOUT"}},
				&cli.IntFlag{Name: "source-join-limit", Value: tcp.DEFAULT_SOURCE_JOIN_LIMIT, Usage: "maximum room joins per source IP in the admission window", EnvVars: []string{"CROC_SOURCE_JOIN_LIMIT"}},
				&cli.IntFlag{Name: "room-join-limit", Value: tcp.DEFAULT_ROOM_JOIN_LIMIT, Usage: "maximum joins per room in the admission window", EnvVars: []string{"CROC_ROOM_JOIN_LIMIT"}},
				&cli.DurationFlag{Name: "join-limit-window", Value: tcp.DEFAULT_JOIN_LIMIT_WINDOW, Usage: "sliding window for relay admission limits", EnvVars: []string{"CROC_JOIN_LIMIT_WINDOW"}},
				&cli.IntFlag{Name: "max-viewers-per-room", Value: livestream.DefaultMaxViewersPerRoom, Usage: "live: maximum viewers of one broadcast", EnvVars: []string{"CROC_MAX_VIEWERS_PER_ROOM"}},
				&cli.IntFlag{Name: "live-max-join-rate", Value: livestream.DefaultMaxJoinRate, Usage: "live: maximum viewers joining one broadcast per second", EnvVars: []string{"CROC_LIVE_MAX_JOIN_RATE"}},
				&cli.BoolFlag{Name: "no-live", Usage: "serve file transfers only, no live broadcasts", EnvVars: []string{"CROC_NO_LIVE"}},
			},
		},
		liveCommand(),
		{
			Name:   "generate-fish-completion",
			Usage:  "generate fish completion and output to stdout",
			Hidden: true,
			Action: func(ctx *cli.Context) error {
				completion, err := ctx.App.ToFishCompletion()
				if err != nil {
					return err
				}
				fmt.Print(completion)
				return nil
			},
		},
	}
	app.Flags = []cli.Flag{
		&cli.BoolFlag{Name: "internal-dns", Usage: "use a built-in DNS stub resolver rather than the host operating system"},
		&cli.BoolFlag{Name: "classic", Usage: "toggle between the classic mode (insecure due to local attack vector) and new mode (secure)"},
		&cli.BoolFlag{Name: "remember", Usage: "save these settings to reuse next time"},
		&cli.BoolFlag{Name: "debug", Usage: "toggle debug mode"},
		&cli.BoolFlag{Name: "yes", Usage: "automatically agree to file prompts; SAS comparison still requires approval"},
		&cli.BoolFlag{Name: "stdout", Usage: "redirect file to stdout"},
		&cli.BoolFlag{Name: "no-compress", Usage: "disable compression"},
		&cli.BoolFlag{Name: "ask", Usage: "make sure sender and recipient are prompted"},
		&cli.BoolFlag{Name: "confirm", Usage: "require both users to compare two verification words before transfer"},
		&cli.BoolFlag{Name: "local", Usage: "force to use only local connections"},
		&cli.BoolFlag{Name: "ignore-stdin", Usage: "ignore piped stdin"},
		&cli.BoolFlag{Name: "overwrite", Usage: "do not prompt to overwrite or resume"},
		&cli.BoolFlag{Name: "rename", Usage: "receive files that already exist under a new name instead of prompting"},
		&cli.BoolFlag{Name: "testing", Usage: "flag for testing purposes"},
		&cli.BoolFlag{Name: "quiet", Usage: "disable output except required SAS verification"},
		&cli.BoolFlag{Name: "disable-clipboard", Usage: "disable copy to clipboard"},
		&cli.BoolFlag{Name: "extended-clipboard", Usage: "copy full command with secret as env variable to clipboard"},
		&cli.BoolFlag{Name: "no-update-check", Hidden: true, Usage: "ignored: croc-quic has no update check"},
		&cli.StringFlag{Name: "multicast", Value: "239.255.255.250", Usage: "ignored: croc-quic has no local discovery"},
		&cli.StringFlag{Name: "pake", Value: string(pakekey.ModeAuto), Usage: "peer key exchange (auto prefers PQ with SPAKE2 compatibility; pq requires P-384/ML-KEM-1024; spake2 requires SPAKE2)"},
		&cli.StringFlag{Name: "curve", Value: pakekey.DefaultCurve, Usage: "choose a peer key-exchange curve and select SPAKE2 (" + strings.Join(pake.AvailableCurves(), ", ") + ")"},
		&cli.StringFlag{Name: "ip", Value: "", Usage: "not supported: croc-quic always goes through the relay"},
		&cli.StringFlag{Name: "relay", Value: models.DEFAULT_RELAY, Usage: "address (host:port) of the croc-quic relay; required", EnvVars: []string{"CROC_RELAY"}},
		&cli.StringFlag{Name: "relay6", Value: models.DEFAULT_RELAY6, Usage: "ipv6 address of the croc-quic relay", EnvVars: []string{"CROC_RELAY6"}},
		&cli.IntFlag{Name: "streams", Value: quictransport.DefaultStreams, Usage: fmt.Sprintf("number of QUIC data streams (1-%d); the receiver follows the sender", quictransport.MaxStreams), EnvVars: []string{"CROC_STREAMS"}},
		&cli.IntFlag{Name: "chunk-size", Value: 0, Usage: fmt.Sprintf("bytes of file data per encrypted chunk (%d-%d; default %d, as croc v11); the receiver follows the sender", croc.MinChunkSize, croc.MaxChunkSize, croc.DefaultChunkSize), EnvVars: []string{"CROC_CHUNK_SIZE"}},
		&cli.BoolFlag{Name: "experiment-conn-per-stream", Hidden: true, Usage: "experiment E5 only: open every stream on its own QUIC connection"},
		&cli.StringFlag{Name: "relay-cert-sha256", Usage: "trust the relay certificate with this SHA-256 fingerprint (printed by `croc relay`)", EnvVars: []string{"CROC_RELAY_CERT_SHA256"}},
		&cli.StringFlag{Name: "ca-cert", Usage: "PEM CA file used instead of the system roots to verify the relay", EnvVars: []string{"CROC_CA_CERT"}},
		&cli.StringFlag{Name: "qlog", Usage: "debug: write qlog traces of the QUIC connections into this directory (also for `croc --qlog DIR relay`)"},
		&cli.StringFlag{Name: "tls-keylog", Usage: "debug: append TLS secrets to this file so captures can be decrypted (exposes the QUIC layer, not the end-to-end encryption)"},
		&cli.StringFlag{Name: "out", Value: ".", Usage: "specify an output folder to receive the file"},
		&cli.StringFlag{Name: "pass", Value: models.DEFAULT_PASSPHRASE, Usage: "password for the relay", EnvVars: []string{"CROC_PASS"}},
		&cli.StringFlag{Name: "web-url", Value: "https://getcroc.com", Usage: "ignored: the croc web client cannot join a croc-quic transfer", EnvVars: []string{"CROC_WEB_URL"}},
		&cli.StringFlag{Name: "socks5", Value: "", Usage: "not supported: croc-quic sends only QUIC over UDP"},
		&cli.StringFlag{Name: "connect", Value: "", Usage: "not supported: croc-quic sends only QUIC over UDP"},
		&cli.StringFlag{Name: "throttleUpload", Value: "", Usage: "throttle the upload speed e.g. 500k"},
	}
	app.EnableBashCompletion = true
	app.HideHelp = false
	app.HideVersion = false
	app.Action = func(c *cli.Context) error {
		if c.Args().First() == "serve" {
			return errors.New("the web server has moved to the standalone croc-web binary")
		}

		allStringsAreFiles := func(strs []string) bool {
			for _, str := range strs {
				if !utils.Exists(str) {
					return false
				}
			}
			return true
		}

		// check if "classic" is set
		classicFile := getClassicConfigFile(true)
		classicInsecureMode := utils.Exists(classicFile)
		if c.Bool("classic") {
			if classicInsecureMode {
				// classic mode not enabled
				output, colorEnabled := termui.Output(os.Stdout)
				fmt.Fprint(output, termui.PromptChoices(`Classic mode is currently ENABLED.

Disabling this mode will prevent the shared secret from being visible
on the host's process list when passed via the command line. On a
multi-user system, this will help ensure that other local users cannot
access the shared secret and receive the files instead of the intended
recipient.

Do you wish to continue to DISABLE the classic mode? (y/N) `, colorEnabled))
				choice, inputErr := utils.GetInputContext(c.Context, "")
				if inputErr != nil {
					return inputErr
				}
				choice = strings.ToLower(choice)
				if choice == "y" || choice == "yes" {
					os.Remove(classicFile)
					fmt.Print("\nClassic mode DISABLED.\n\n")
					fmt.Print(`To send and receive, export the CROC_SECRET variable with the code phrase:

  Send:    CROC_SECRET=*** croc send file.txt

  Receive: CROC_SECRET=*** croc` + "\n\n")
				} else {
					fmt.Print("\nClassic mode ENABLED.\n")

				}
			} else {
				// enable classic mode
				// touch the file
				output, colorEnabled := termui.Output(os.Stdout)
				fmt.Fprint(output, termui.PromptChoices(`Classic mode is currently DISABLED.

Please note that enabling this mode will make the shared secret visible
on the host's process list when passed via the command line. On a
multi-user system, this could allow other local users to access the
shared secret and receive the files instead of the intended recipient.

Do you wish to continue to enable the classic mode? (y/N) `, colorEnabled))
				choice, inputErr := utils.GetInputContext(c.Context, "")
				if inputErr != nil {
					return inputErr
				}
				choice = strings.ToLower(choice)
				if choice == "y" || choice == "yes" {
					fmt.Print("\nClassic mode ENABLED.\n\n")
					os.WriteFile(classicFile, []byte("enabled"), 0o644)
					fmt.Print(`To send and receive, use the code phrase:

  Send:    croc send --code *** file.txt

  Receive: croc ***` + "\n\n")
				} else {
					fmt.Print("\nClassic mode DISABLED.\n")
				}
			}
			os.Exit(0)
		}

		// if trying to send but forgot send, let the user know
		if c.Args().Present() && allStringsAreFiles(c.Args().Slice()) {
			fnames := []string{}
			for _, fpath := range c.Args().Slice() {
				_, basename := filepath.Split(fpath)
				fnames = append(fnames, "'"+basename+"'")
			}
			promptMessage := fmt.Sprintf("Did you mean to send %s? (Y/n) ", strings.Join(fnames, ", "))
			choice, errInput := utils.GetInputContext(c.Context, promptMessage)
			if errInput != nil {
				return fmt.Errorf("could not read confirmation (use 'croc send' to send without one): %w", errInput)
			}
			choice = strings.ToLower(choice)
			if choice == "" || choice == "y" || choice == "yes" {
				return send(c)
			}
		}

		return receive(c)
	}

	return app
}

func setDebugLevel(c *cli.Context) {
	if c.Bool("quiet") {
		log.SetLevel("error")
	} else if c.Bool("debug") {
		log.SetLevel("debug")
		log.Debug("debug mode on")

	} else {
		log.SetLevel("info")
	}
}

func getSendConfigFile(requireValidPath bool) string {
	configFile, err := utils.GetConfigDir(requireValidPath)
	if err != nil {
		log.Error(err)
		return ""
	}
	return path.Join(configFile, "send.json")
}

func getClassicConfigFile(requireValidPath bool) string {
	configFile, err := utils.GetConfigDir(requireValidPath)
	if err != nil {
		log.Error(err)
		return ""
	}
	return path.Join(configFile, "classic_enabled")
}

func getReceiveConfigFile(requireValidPath bool) (string, error) {
	configFile, err := utils.GetConfigDir(requireValidPath)
	if err != nil {
		log.Error(err)
		return "", err
	}
	return path.Join(configFile, "receive.json"), nil
}

func determinePass(c *cli.Context) (pass string) {
	pass = c.String("pass")
	b, err := os.ReadFile(pass)
	if err == nil {
		pass = string(b)
	}
	pass = strings.TrimSpace(pass)
	return
}

func resolveSendSharedSecret(sharedSecret, envSecret string) string {
	if envSecret != "" {
		return envSecret
	}
	return sharedSecret
}

func generateSendCode(letters bool, relayIndex int, publicRelayMode bool, relays []string) (string, error) {
	if publicRelayMode {
		if letters {
			return codephrase.GenerateLettersForRelay(relayIndex, len(relays))
		}
		return codephrase.GenerateForRelay(relayIndex, len(relays))
	}
	if letters {
		return codephrase.GenerateLetters()
	}
	return codephrase.Generate()
}

func shouldExitForUnixSendCode(goos string, codeFlagSet, classicInsecureMode bool, envSecret string) bool {
	return goos != "windows" && codeFlagSet && !classicInsecureMode && envSecret == ""
}

func applyRememberedSendOptions(c *cli.Context, options *croc.Options, remembered croc.Options) {
	// Update anything that isn't explicitly set.
	if !c.IsSet("no-local") {
		options.DisableLocal = remembered.DisableLocal
	}
	if !c.IsSet("code") {
		options.SharedSecret = remembered.SharedSecret
	}
	if !c.IsSet("pass") && remembered.RelayPassword != "" {
		options.RelayPassword = remembered.RelayPassword
	}
	if !c.IsSet("overwrite") {
		options.Overwrite = remembered.Overwrite
	}
	if !c.IsSet("rename") {
		options.Rename = remembered.Rename
	}
	if !c.IsSet("pake") && remembered.PAKE != "" {
		options.PAKE = remembered.PAKE
	}
	if !c.IsSet("curve") && remembered.Curve != "" {
		options.Curve = remembered.Curve
	}
	if !c.IsSet("local") {
		options.OnlyLocal = remembered.OnlyLocal
	}
	if !c.IsSet("hash") {
		options.HashAlgorithm = remembered.HashAlgorithm
	}
	if !c.IsSet("no-compress") {
		options.NoCompress = remembered.NoCompress
	}
	if !c.IsSet("zip") {
		options.ZipFolder = remembered.ZipFolder
	}
	if !c.IsSet("git") {
		options.GitIgnore = remembered.GitIgnore
	}
	if !c.IsSet("disable-clipboard") {
		options.DisableClipboard = remembered.DisableClipboard
	}
	if !c.IsSet("throttleUpload") {
		options.ThrottleUpload = remembered.ThrottleUpload
	}
	if !c.IsSet("transport") && remembered.Transport != "" {
		options.Transport = remembered.Transport
	}
	if !c.IsSet("ask") {
		options.Ask = remembered.Ask
	}
	if !c.IsSet("confirm") {
		options.Confirm = remembered.Confirm
	}
	if !c.IsSet("quiet") {
		options.Quiet = remembered.Quiet
	}
	if !c.IsSet("relay") && strings.HasPrefix(remembered.RelayAddress, "non-default:") {
		rememberedAddr := strings.TrimPrefix(remembered.RelayAddress, "non-default:")
		options.RelayAddress = strings.TrimSpace(rememberedAddr)
	}
	if !c.IsSet("relay6") && strings.HasPrefix(remembered.RelayAddress6, "non-default:") {
		rememberedAddr := strings.TrimPrefix(remembered.RelayAddress6, "non-default:")
		options.RelayAddress6 = strings.TrimSpace(rememberedAddr)
	}
}

const tailcatRelayFallbackWarning = "Tailcat/DERP is not part of croc-quic; using the QUIC relay instead."

func resolveSendTransport(options *croc.Options) (downgraded bool, err error) {
	options.Transport, downgraded, err = croc.ResolveTransportMode(string(options.Transport))
	return downgraded, err
}

func writeTailcatRelayFallbackWarning(output io.Writer, quiet, downgraded bool) {
	if quiet || !downgraded {
		return
	}
	fmt.Fprintln(output, tailcatRelayFallbackWarning)
}

// rejectProxyFlags refuses the options of TCP croc that croc-quic cannot
// honour: a SOCKS5 or HTTP CONNECT proxy carries TCP, and --local / --ip
// select croc's local relay and LAN discovery, which croc-quic removed.
// croc-quic sends only QUIC over UDP to the configured relay.
func rejectProxyFlags(c *cli.Context) error {
	// send defines --socks5 and --connect too; the command's own (unset)
	// flag would hide the global one, so check every level.
	for _, ctx := range c.Lineage() {
		for _, name := range []string{"socks5", "connect"} {
			if ctx.String(name) != "" {
				return fmt.Errorf("--%s is not supported: croc-quic sends only QUIC over UDP to the relay and has no proxy or TCP fallback", name)
			}
		}
	}
	if c.Bool("local") || c.String("ip") != "" {
		return errors.New("--local and --ip are not available in croc-quic: every transfer goes through a QUIC relay")
	}
	return nil
}

// errNoRelay is returned when no relay address was configured: croc-quic has
// no public relay.
var errNoRelay = errors.New("croc-quic has no public relay: pass --relay host:port (or set CROC_RELAY) and the relay's --relay-cert-sha256")

func requireRelay(options croc.Options) error {
	if strings.TrimSpace(options.RelayAddress) == "" && strings.TrimSpace(options.RelayAddress6) == "" {
		return errNoRelay
	}
	return nil
}

// quicOptions copies the croc-quic transport flags into options.
func quicOptions(c *cli.Context, options *croc.Options) {
	options.Streams = c.Int("streams")
	options.ChunkSize = c.Int("chunk-size")
	options.ConnPerStream = c.Bool("experiment-conn-per-stream")
	options.RelayCertSHA256 = c.String("relay-cert-sha256")
	options.RelayCACert = c.String("ca-cert")
	options.QlogDir = c.String("qlog")
	options.TLSKeyLogFile = c.String("tls-keylog")
	if options.QlogDir != "" {
		fmt.Fprintf(os.Stderr, "warning: writing qlog traces to %s (debugging only)\n", options.QlogDir)
	}
	if options.TLSKeyLogFile != "" {
		fmt.Fprintf(os.Stderr, "warning: writing TLS secrets to %s; anyone with this file can decrypt the QUIC layer of a capture\n", options.TLSKeyLogFile)
	}
}

func validateTransferPakeOptions(c *cli.Context, options *croc.Options) error {
	mode, err := pakekey.ParseMode(string(options.PAKE))
	if err != nil {
		return err
	}
	if c.IsSet("curve") {
		if mode == pakekey.ModePQ && c.IsSet("pake") {
			return errors.New("--curve is only available with --pake spake2; pq uses the fixed P-384/ML-KEM-1024 suite")
		}
		// An explicit curve opts into SPAKE2, including over a remembered PQ
		// preference. The default or a remembered curve alone does not opt in.
		mode = pakekey.ModeSPAKE2
	}
	options.PAKE = mode
	return nil
}

func send(c *cli.Context) (err error) {
	mode, err := pakekey.ParseMode(c.String("pake"))
	if err != nil {
		return err
	}
	if mode == pakekey.ModePQ && c.IsSet("curve") {
		return errors.New("--curve is only available with --pake spake2; pq uses the fixed P-384/ML-KEM-1024 suite")
	}
	setDebugLevel(c)
	if err = rejectProxyFlags(c); err != nil {
		return err
	}
	transport, err := croc.ParseTransportMode(c.String("transport"))
	if err != nil {
		return err
	}
	excludeStrings := []string{}
	for v := range strings.SplitSeq(c.String("exclude"), ",") {
		v = strings.ToLower(strings.TrimSpace(v))
		if v != "" {
			excludeStrings = append(excludeStrings, v)
		}
	}
	excludeFiles := []string{}
	for v := range strings.SplitSeq(c.String("exclude-file"), ",") {
		v = utils.NormalizeRelativePath(strings.TrimSpace(v))
		if v != "" && v != "." {
			excludeFiles = append(excludeFiles, v)
		}
	}

	crocOptions := croc.Options{
		SharedSecret:      c.String("code"),
		IsSender:          true,
		Debug:             c.Bool("debug"),
		NoPrompt:          c.Bool("yes"),
		RelayAddress:      c.String("relay"),
		RelayAddress6:     c.String("relay6"),
		Stdout:            c.Bool("stdout"),
		DisableLocal:      c.Bool("no-local"),
		OnlyLocal:         c.Bool("local"),
		IgnoreStdin:       c.Bool("ignore-stdin"),
		Ask:               c.Bool("ask"),
		Confirm:           c.Bool("confirm"),
		VerifySAS:         newSASTerminalVerifier(os.Stderr),
		NoMultiplexing:    c.Bool("no-multi"),
		RelayPassword:     determinePass(c),
		WebOrigin:         c.String("web-url"),
		SendingText:       c.String("text") != "",
		NoCompress:        c.Bool("no-compress"),
		Overwrite:         c.Bool("overwrite"),
		Rename:            c.Bool("rename"),
		Curve:             c.String("curve"),
		PAKE:              pakekey.Mode(c.String("pake")),
		HashAlgorithm:     c.String("hash"),
		ThrottleUpload:    c.String("throttleUpload"),
		ZipFolder:         c.Bool("zip"),
		GitIgnore:         c.Bool("git"),
		ShowQrCode:        c.Bool("qrcode"),
		MulticastAddress:  c.String("multicast"),
		Exclude:           excludeStrings,
		ExcludeFile:       excludeFiles,
		Quiet:             c.Bool("quiet"),
		DisableClipboard:  c.Bool("disable-clipboard"),
		ExtendedClipboard: c.Bool("extended-clipboard"),
		NoUpdateCheck:     c.Bool("no-update-check"),
		Transport:         transport,
	}
	quicOptions(c, &crocOptions)
	if crocOptions.RelayAddress != models.DEFAULT_RELAY {
		crocOptions.RelayAddress6 = ""
	} else if crocOptions.RelayAddress6 != models.DEFAULT_RELAY6 {
		crocOptions.RelayAddress = ""
	}
	b, errOpen := os.ReadFile(getSendConfigFile(false))
	if errOpen == nil && !c.Bool("remember") {
		var rememberedOptions croc.Options
		err = json.Unmarshal(b, &rememberedOptions)
		if err != nil {
			log.Error(err)
			return
		}
		applyRememberedSendOptions(c, &crocOptions, rememberedOptions)
	}
	if err = validateTransferPakeOptions(c, &crocOptions); err != nil {
		return err
	}
	if err = requireRelay(crocOptions); err != nil {
		return err
	}
	downgradedTransport, err := resolveSendTransport(&crocOptions)
	if err != nil {
		return err
	}
	writeTailcatRelayFallbackWarning(os.Stderr, crocOptions.Quiet, downgradedTransport)

	var fnames []string
	stdinIsPipe := false
	if !c.Bool("ignore-stdin") && os.Stdin != nil {
		stat, statErr := os.Stdin.Stat()
		stdinIsPipe = statErr == nil && stat != nil && (stat.Mode()&os.ModeCharDevice) == 0
	}
	if stdinIsPipe {
		fnames, err = getStdinContext(c.Context)
		if err != nil {
			return
		}
		utils.MarkFileForRemoval(fnames[0])
		defer func() {
			e := os.Remove(fnames[0])
			if e != nil {
				log.Error(e)
			}
		}()
	} else if c.String("text") != "" {
		fnames, err = makeTempFileWithString(c.String("text"))
		if err != nil {
			return
		}
		utils.MarkFileForRemoval(fnames[0])
		defer func() {
			e := os.Remove(fnames[0])
			if e != nil {
				log.Error(e)
			}
		}()

	} else {
		fnames = c.Args().Slice()
	}
	if len(fnames) == 0 {
		return errors.New("must specify file: croc send [filename(s) or folder]")
	}
	// Listing the files can take longer than the handshake with the relay.
	defer croc.ConnectAhead(c.Context, &crocOptions)()

	classicInsecureMode := utils.Exists(getClassicConfigFile(true))
	envSecret := os.Getenv("CROC_SECRET")
	crocOptions.SharedSecret = resolveSendSharedSecret(crocOptions.SharedSecret, envSecret)
	if shouldExitForUnixSendCode(runtime.GOOS, c.IsSet("code"), classicInsecureMode, envSecret) {
		fmt.Printf(`On UNIX systems, to send with a custom code phrase,
you need to set the environmental variable CROC_SECRET:

  CROC_SECRET=**** croc send file.txt

Or you can have the code phrase automatically generated:

  croc send file.txt

Or you can go back to the classic croc behavior by enabling classic mode:

  croc --classic

`)
		os.Exit(0)
	}

	if len(crocOptions.SharedSecret) == 0 {
		// croc-quic has no public relay pool, so the code carries no relay index.
		crocOptions.SharedSecret, err = generateSendCode(c.Bool("letters"), 0, false, nil)
		if err != nil {
			return fmt.Errorf("could not generate code phrase: %w", err)
		}
	}
	minimalFileInfos, emptyFoldersToTransfer, totalNumberFolders, err := croc.GetFilesInfoWithExactExclusionsContext(c.Context, fnames, crocOptions.ZipFolder, crocOptions.GitIgnore, crocOptions.Exclude, crocOptions.ExcludeFile)
	if err != nil {
		return
	}
	if len(crocOptions.Exclude) > 0 {
		minimalFileInfosInclude := []croc.FileInfo{}
		emptyFoldersToTransferInclude := []croc.FileInfo{}
		for _, f := range minimalFileInfos {
			if err = c.Context.Err(); err != nil {
				return err
			}
			exclude := false
			for _, exclusion := range crocOptions.Exclude {
				if strings.Contains(path.Join(strings.ToLower(f.FolderRemote), strings.ToLower(f.Name)), exclusion) {
					exclude = true
					break
				}
			}
			if !exclude {
				minimalFileInfosInclude = append(minimalFileInfosInclude, f)
			}
		}
		for _, f := range emptyFoldersToTransfer {
			if err = c.Context.Err(); err != nil {
				return err
			}
			exclude := false
			for _, exclusion := range crocOptions.Exclude {
				if strings.Contains(path.Join(strings.ToLower(f.FolderRemote), strings.ToLower(f.Name)), exclusion) {
					exclude = true
					break
				}
			}
			if !exclude {
				emptyFoldersToTransferInclude = append(emptyFoldersToTransferInclude, f)
			}
		}
		totalNumberFolders = 0
		folderMap := make(map[string]bool)
		for _, f := range minimalFileInfosInclude {
			folderMap[f.FolderRemote] = true
		}
		for _, f := range emptyFoldersToTransferInclude {
			folderMap[f.FolderRemote] = true
		}
		totalNumberFolders = len(folderMap)
		minimalFileInfos = minimalFileInfosInclude
		emptyFoldersToTransfer = emptyFoldersToTransferInclude
	}

	cr, err := croc.NewCtx(c.Context, crocOptions)
	if err != nil {
		return
	}

	// save the config
	saveConfig(c, crocOptions)
	err = cr.Send(minimalFileInfos, emptyFoldersToTransfer, totalNumberFolders)
	return
}

func getStdinContext(ctx context.Context) (fnames []string, err error) {
	return copyStdinContext(ctx, os.Stdin)
}

func copyStdinContext(ctx context.Context, input io.Reader) (fnames []string, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	f, err := os.CreateTemp(".", "croc-stdin-")
	if err != nil {
		return
	}
	name := f.Name()
	copyDone := make(chan error, 1)
	go func() {
		_, copyErr := io.Copy(f, input)
		copyDone <- copyErr
	}()
	select {
	case <-ctx.Done():
		_ = f.Close()
		_ = os.Remove(name)
		return nil, ctx.Err()
	case err = <-copyDone:
		if err != nil {
			_ = f.Close()
			_ = os.Remove(name)
			return nil, err
		}
	}
	if err = f.Close(); err != nil {
		_ = os.Remove(name)
		return nil, err
	}
	fnames = []string{name}
	return
}

func makeTempFileWithString(s string) (fnames []string, err error) {
	f, err := os.CreateTemp(".", "croc-stdin-")
	if err != nil {
		return
	}

	_, err = f.WriteString(s)
	if err != nil {
		return
	}

	err = f.Close()
	if err != nil {
		return
	}
	fnames = []string{f.Name()}
	return
}

// writePrivateConfigFile writes configuration only after enforcing owner-only
// permissions. os.WriteFile's permission argument applies only to newly created
// files, so it does not harden configs created by older croc versions.
func writePrivateConfigFile(name string, data []byte) (err error) {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
	}()

	if err = f.Chmod(0o600); err != nil {
		return err
	}
	if err = f.Truncate(0); err != nil {
		return err
	}
	_, err = f.Write(data)
	return err
}

func saveConfig(c *cli.Context, crocOptions croc.Options) {
	if c.Bool("remember") {
		configFile := getSendConfigFile(true)
		log.Debug("saving config file")
		var bConfig []byte
		// if the code wasn't set, don't save it
		if c.String("code") == "" {
			crocOptions.SharedSecret = ""
		}
		if c.String("relay") != models.DEFAULT_RELAY {
			crocOptions.RelayAddress = "non-default: " + c.String("relay")
		} else {
			crocOptions.RelayAddress = "default"
		}
		if c.String("relay6") != models.DEFAULT_RELAY6 {
			crocOptions.RelayAddress6 = "non-default: " + c.String("relay6")
		} else {
			crocOptions.RelayAddress6 = "default"
		}
		bConfig, err := json.MarshalIndent(crocOptions, "", "    ")
		if err != nil {
			log.Error(err)
			return
		}
		err = writePrivateConfigFile(configFile, bConfig)
		if err != nil {
			log.Error(err)
			return
		}
		log.Debugf("wrote %s", configFile)
	}
}

func applyRememberedReceiveOptions(c *cli.Context, options *croc.Options, remembered croc.Options) {
	// update anything that isn't explicitly Globally set
	if !c.IsSet("yes") {
		options.NoPrompt = remembered.NoPrompt
	}
	if options.SharedSecret == "" {
		options.SharedSecret = remembered.SharedSecret
	}
	if !c.IsSet("pass") && remembered.RelayPassword != "" {
		options.RelayPassword = remembered.RelayPassword
	}
	if !c.IsSet("overwrite") {
		options.Overwrite = remembered.Overwrite
	}
	if !c.IsSet("rename") {
		options.Rename = remembered.Rename
	}
	if !c.IsSet("pake") && remembered.PAKE != "" {
		options.PAKE = remembered.PAKE
	}
	if !c.IsSet("curve") && remembered.Curve != "" {
		options.Curve = remembered.Curve
	}
	if !c.IsSet("local") {
		options.OnlyLocal = remembered.OnlyLocal
	}
	if !c.IsSet("relay") && strings.HasPrefix(remembered.RelayAddress, "non-default:") {
		rememberedAddr := strings.TrimPrefix(remembered.RelayAddress, "non-default:")
		options.RelayAddress = strings.TrimSpace(rememberedAddr)
	}
	if !c.IsSet("relay6") && strings.HasPrefix(remembered.RelayAddress6, "non-default:") {
		rememberedAddr := strings.TrimPrefix(remembered.RelayAddress6, "non-default:")
		options.RelayAddress6 = strings.TrimSpace(rememberedAddr)
	}
	if !c.IsSet("stdout") {
		options.Stdout = remembered.Stdout
	}
	if !c.IsSet("ask") {
		options.Ask = remembered.Ask
	}
	if !c.IsSet("confirm") {
		options.Confirm = remembered.Confirm
	}
	if !c.IsSet("quiet") {
		options.Quiet = remembered.Quiet
	}
}

func receive(c *cli.Context) (err error) {
	mode, err := pakekey.ParseMode(c.String("pake"))
	if err != nil {
		return err
	}
	if mode == pakekey.ModePQ && c.IsSet("curve") {
		return errors.New("--curve is only available with --pake spake2; pq uses the fixed P-384/ML-KEM-1024 suite")
	}
	if err = rejectProxyFlags(c); err != nil {
		return err
	}
	crocOptions := croc.Options{
		SharedSecret:      c.String("code"),
		IsSender:          false,
		Debug:             c.Bool("debug"),
		NoPrompt:          c.Bool("yes"),
		RelayAddress:      c.String("relay"),
		RelayAddress6:     c.String("relay6"),
		Stdout:            c.Bool("stdout"),
		Ask:               c.Bool("ask"),
		Confirm:           c.Bool("confirm"),
		VerifySAS:         newSASTerminalVerifier(os.Stderr),
		RelayPassword:     determinePass(c),
		OnlyLocal:         c.Bool("local"),
		IP:                c.String("ip"),
		Overwrite:         c.Bool("overwrite"),
		Rename:            c.Bool("rename"),
		Curve:             c.String("curve"),
		PAKE:              pakekey.Mode(c.String("pake")),
		TestFlag:          c.Bool("testing"),
		MulticastAddress:  c.String("multicast"),
		Quiet:             c.Bool("quiet"),
		DisableClipboard:  c.Bool("disable-clipboard"),
		ExtendedClipboard: c.Bool("extended-clipboard"),
		NoUpdateCheck:     c.Bool("no-update-check"),
		Transport:         croc.TransportAuto,
	}
	quicOptions(c, &crocOptions)
	if crocOptions.RelayAddress != models.DEFAULT_RELAY {
		crocOptions.RelayAddress6 = ""
	} else if crocOptions.RelayAddress6 != models.DEFAULT_RELAY6 {
		crocOptions.RelayAddress = ""
	}

	switch c.Args().Len() {
	case 1:
		crocOptions.SharedSecret = c.Args().First()
	case 3:
		fallthrough
	case 4:
		var phrase []string
		phrase = append(phrase, c.Args().First())
		phrase = append(phrase, c.Args().Tail()...)
		crocOptions.SharedSecret = strings.Join(phrase, "-")
	}
	// load options here
	setDebugLevel(c)

	doRemember := c.Bool("remember")
	configFile, err := getReceiveConfigFile(doRemember)
	if err != nil && doRemember {
		return
	}
	b, errOpen := os.ReadFile(configFile)
	if errOpen == nil && !doRemember {
		var rememberedOptions croc.Options
		err = json.Unmarshal(b, &rememberedOptions)
		if err != nil {
			log.Error(err)
			return
		}
		applyRememberedReceiveOptions(c, &crocOptions, rememberedOptions)
	}
	if err = validateTransferPakeOptions(c, &crocOptions); err != nil {
		return err
	}
	classicInsecureMode := utils.Exists(getClassicConfigFile(true))
	receiveLink, _, err := parseReceiveLink(crocOptions.SharedSecret)
	if err != nil {
		return err
	}
	if crocOptions.SharedSecret == "" && os.Getenv("CROC_SECRET") != "" {
		crocOptions.SharedSecret = os.Getenv("CROC_SECRET")
	} else if runtime.GOOS != "windows" && crocOptions.SharedSecret != "" && receiveLink == nil && !classicInsecureMode {
		commandLineSecret := crocOptions.SharedSecret
		crocOptions.SharedSecret = os.Getenv("CROC_SECRET")
		if crocOptions.SharedSecret == "" {
			output, colorEnabled := termui.Output(os.Stdout)
			fmt.Fprint(output, formatUnixReceiveCodeMessage(commandLineSecret, colorEnabled))
			return nil
		}
	}
	if receiveLink == nil && requireRelay(crocOptions) == nil {
		// Typing the code takes longer than the handshake with the relay.
		defer croc.ConnectAhead(c.Context, &crocOptions)()
	}
	if crocOptions.SharedSecret == "" {
		crocOptions.SharedSecret, err = utils.GetInputContext(c.Context, "Enter receive code: ")
		if err != nil {
			return fmt.Errorf("could not read receive code: %w", err)
		}
	}
	if err = applyReceiveLink(c, &crocOptions); err != nil {
		return err
	}
	if err = requireRelay(crocOptions); err != nil {
		return err
	}
	defer croc.ConnectAhead(c.Context, &crocOptions)() // to the relay of the link, if it is another
	if c.String("out") != "" {
		if err = os.Chdir(c.String("out")); err != nil {
			return err
		}
	}

	cr, err := croc.NewCtx(c.Context, crocOptions)
	if err != nil {
		return
	}

	// save the config
	if doRemember {
		log.Debug("saving config file")
		var bConfig []byte
		if c.String("relay") != models.DEFAULT_RELAY {
			crocOptions.RelayAddress = "non-default: " + c.String("relay")
		} else {
			crocOptions.RelayAddress = "default"
		}
		if c.String("relay6") != models.DEFAULT_RELAY6 {
			crocOptions.RelayAddress6 = "non-default: " + c.String("relay6")
		} else {
			crocOptions.RelayAddress6 = "default"
		}
		bConfig, err = json.MarshalIndent(crocOptions, "", "    ")
		if err != nil {
			log.Error(err)
			return
		}
		err = writePrivateConfigFile(configFile, bConfig)
		if err != nil {
			log.Error(err)
			return
		}
		log.Debugf("wrote %s", configFile)
	}

	err = cr.Receive()
	return
}

func relay(c *cli.Context) (err error) {
	log.Infof("starting croc relay version %v", Version)
	maxRoomsOpen := c.Int("max-rooms-open")
	if maxRoomsOpen <= 0 {
		return fmt.Errorf("--max-rooms-open must be positive")
	}
	maxPendingHandshakes := c.Int("max-pending-handshakes")
	if maxPendingHandshakes <= 0 {
		return fmt.Errorf("--max-pending-handshakes must be positive")
	}
	maxPendingHandshakesPerSource := c.Int("max-pending-handshakes-per-source")
	if maxPendingHandshakesPerSource <= 0 {
		return fmt.Errorf("--max-pending-handshakes-per-source must be positive")
	}
	retryAbove := c.Int("retry-above")
	if retryAbove < 0 {
		return fmt.Errorf("--retry-above must not be negative")
	}
	maxConnsPerSource := c.Int("max-conns-per-source")
	if maxConnsPerSource < 0 {
		return fmt.Errorf("--max-conns-per-source must not be negative")
	}
	firstMessageTimeout := c.Duration("first-message-timeout")
	if firstMessageTimeout <= 0 {
		return fmt.Errorf("--first-message-timeout must be positive")
	}
	handshakeTimeout := c.Duration("handshake-timeout")
	if handshakeTimeout <= 0 {
		return fmt.Errorf("--handshake-timeout must be positive")
	}
	sourceJoinLimit := c.Int("source-join-limit")
	if sourceJoinLimit <= 0 {
		return fmt.Errorf("--source-join-limit must be positive")
	}
	roomJoinLimit := c.Int("room-join-limit")
	if roomJoinLimit <= 0 {
		return fmt.Errorf("--room-join-limit must be positive")
	}
	joinLimitWindow := c.Duration("join-limit-window")
	if joinLimitWindow <= 0 {
		return fmt.Errorf("--join-limit-window must be positive")
	}
	maxViewers := c.Int("max-viewers-per-room")
	if maxViewers <= 0 {
		return fmt.Errorf("--max-viewers-per-room must be positive")
	}
	liveJoinRate := c.Int("live-max-join-rate")
	if liveJoinRate <= 0 {
		return fmt.Errorf("--live-max-join-rate must be positive")
	}
	debugString := "info"
	if c.Bool("debug") {
		debugString = "debug"
	}
	host := c.String("host")
	port := c.Int("port")
	if port <= 0 || port > 65535 {
		return fmt.Errorf("--port must be a UDP port number")
	}

	var cert tls.Certificate
	switch {
	case c.String("tls-cert") != "" || c.String("tls-key") != "":
		if c.String("tls-cert") == "" || c.String("tls-key") == "" {
			return errors.New("--tls-cert and --tls-key must be given together")
		}
		cert, err = quictransport.LoadServerCertificate(c.String("tls-cert"), c.String("tls-key"))
		if err != nil {
			return err
		}
	default:
		var generated bool
		cert, generated, err = quictransport.DefaultServerCertificate(host)
		if err != nil {
			return fmt.Errorf("generate relay certificate: %w", err)
		}
		if generated {
			fmt.Fprintln(os.Stderr, "No --tls-cert given: generated a self-signed certificate for this run; its fingerprint changes every time the relay starts.")
		}
	}
	fingerprint := quictransport.Fingerprint(cert.Certificate[0])
	// Printed on stdout so that scripts can read it; clients pass it with
	// --relay-cert-sha256 (trust mode 2).
	fmt.Printf("croc-quic relay listening on udp port %d\ncertificate SHA-256: %s\n", port, fingerprint)
	// The root flag (`croc --qlog DIR relay`), as for send and receive.
	qlogDir := c.String("qlog")
	if qlogDir != "" {
		fmt.Fprintf(os.Stderr, "warning: writing qlog traces to %s (debugging only)\n", qlogDir)
	}

	capabilitySet, capabilityErr := tcp.NewRelayCapabilitySet(quictransport.MaxStreams)
	if capabilityErr != nil {
		return capabilityErr
	}
	// A nil LiveServer leaves the relay to file transfers.
	var liveServer tcp.LiveServer
	if !c.Bool("no-live") {
		liveServer = livestream.NewHub(livestream.HubOptions{MaxViewersPerRoom: maxViewers, MaxJoinRate: liveJoinRate})
	}
	return tcp.RunWithOptionsAsync(
		host,
		strconv.Itoa(port),
		determinePass(c),
		tcp.WithBanner("quic"),
		tcp.WithLogLevel(debugString),
		tcp.WithTLSCertificate(cert),
		tcp.WithRequireRetry(c.Bool("retry")),
		tcp.WithRetryAbove(retryAbove),
		tcp.WithMaxConnectionsPerSource(maxConnsPerSource),
		tcp.WithQlogDir(qlogDir),
		tcp.WithMaxRoomsOpen(maxRoomsOpen),
		tcp.WithMaxPendingHandshakes(maxPendingHandshakes),
		tcp.WithMaxPendingHandshakesPerSource(maxPendingHandshakesPerSource),
		tcp.WithFirstMessageTimeout(firstMessageTimeout),
		tcp.WithHandshakeTimeout(handshakeTimeout),
		tcp.WithAdmissionLimits(sourceJoinLimit, roomJoinLimit, joinLimitWindow),
		tcp.WithFastAdmission(capabilitySet),
		tcp.WithCtx(c.Context),
		tcp.WithLive(liveServer),
	)
}
