package cli

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/schollz/croc/v11/internal/cli"
	"github.com/schollz/croc/v11/src/livestream"
	"github.com/schollz/croc/v11/src/livestream/webui"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/quictransport"
)

func liveCommand() *cli.Command {
	return &cli.Command{
		Name:  "live",
		Usage: "broadcast live video through the relay, or watch a broadcast (croc live -h)",
		Description: "Without --code, start a broadcast: a Studio page captures and encodes, and croc prints an invite code.\n" +
			"With --code, watch it in a Player page. Pages open on 127.0.0.1 in a Chromium-based browser.",
		HelpName: "croc live",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "code", Aliases: []string{"c"}, Usage: "invite code of a broadcast to watch", EnvVars: []string{"CROC_LIVE_CODE"}},
			&cli.BoolFlag{Name: "host", Usage: "start a broadcast (the default without --code)"},
			&cli.BoolFlag{Name: "simulcast", Usage: "streamer: also send a 360p layer for slow viewers"},
			&cli.IntFlag{Name: "ui-port", Value: 0, Usage: "TCP port of the page on 127.0.0.1 (0: any free port)"},
			&cli.BoolFlag{Name: "no-browser", Usage: "print the page address instead of opening a browser"},
			&cli.IntFlag{Name: "preferred-layer", Value: 0, Usage: "viewer: 0 lets the relay choose, 1 is 720p, 2 is 360p"},
			&cli.StringFlag{Name: "metrics-file", Usage: "append the page's playback metrics as JSON lines to this file (tests)"},
		},
		Action: live,
	}
}

func live(c *cli.Context) error {
	setDebugLevel(c)
	if err := rejectProxyFlags(c); err != nil {
		return err
	}
	code := strings.TrimSpace(c.String("code"))
	if c.Bool("host") && code != "" {
		return errors.New("--host starts a broadcast and --code joins one: give only one of them")
	}
	layer := c.Int("preferred-layer")
	if layer < 0 || layer > 2 {
		return errors.New("--preferred-layer must be 0 (automatic), 1 (720p) or 2 (360p)")
	}
	port := c.Int("ui-port")
	if port < 0 || port > 65535 {
		return errors.New("--ui-port must be a TCP port number or 0")
	}
	relay := strings.TrimSpace(c.String("relay"))
	if relay == "" {
		relay = strings.TrimSpace(c.String("relay6"))
	}
	if relay == "" {
		return errNoRelay
	}
	pins, err := quictransport.ParsePins(c.String("relay-cert-sha256"))
	if err != nil {
		return err
	}
	session := webui.SessionOptions{
		Options: webui.Options{Port: port, MetricsFile: c.String("metrics-file")},
		Relay: livestream.RelayConfig{
			Address: relay, Password: determinePass(c), QlogDir: c.String("qlog"),
			Trust: quictransport.Trust{CAFile: c.String("ca-cert"), Pins: pins, KeyLogFile: c.String("tls-keylog")},
		},
		Out: os.Stdout,
	}
	if !c.Bool("no-browser") {
		session.OpenBrowser = openBrowser
	}
	if code == "" {
		return webui.RunHost(c.Context, webui.HostOptions{SessionOptions: session, Simulcast: c.Bool("simulcast")})
	}
	return webui.RunViewer(c.Context, webui.ViewerOptions{SessionOptions: session, Code: code, PreferredLayer: uint8(layer)})
}

// openBrowser opens url in the default browser without a shell, so that the
// '&' of the query string is not interpreted.
func openBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start browser: %w", err)
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			log.Debugf("browser launcher: %v", err)
		}
	}()
	return nil
}
