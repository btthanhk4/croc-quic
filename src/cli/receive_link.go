package cli

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/schollz/croc/v11/internal/cli"
	"github.com/schollz/croc/v11/src/codephrase"
	"github.com/schollz/croc/v11/src/croc"
	"github.com/schollz/croc/v11/src/pakekey"
)

// parseReceiveLink leaves bare codes alone and extracts the exact decoded code
// from a browser link. Never include the URL or code in parsing errors.
func parseReceiveLink(value string) (*url.URL, string, error) {
	value = strings.TrimSpace(value)
	if !strings.Contains(value, "://") && !strings.HasPrefix(strings.ToLower(value), "http:") && !strings.HasPrefix(strings.ToLower(value), "https:") {
		return nil, "", nil
	}
	link, err := url.Parse(value)
	if err != nil || (link.Scheme != "http" && link.Scheme != "https") || link.Hostname() == "" || link.User != nil || link.Opaque != "" {
		return nil, "", errors.New("receive link must be an HTTP or HTTPS URL without user information")
	}
	query, err := url.ParseQuery(link.RawQuery)
	if err != nil || len(query["code"]) != 1 || strings.TrimSpace(query.Get("code")) == "" {
		return nil, "", errors.New("receive link must contain exactly one non-empty code query parameter")
	}
	code := query.Get("code")
	if _, err := codephrase.Parse(code); err != nil {
		return nil, "", fmt.Errorf("invalid receive link code: %w", err)
	}
	if hints, exists := query["relay"]; exists {
		if len(hints) != 1 || !validReceiveRelay(hints[0]) {
			return nil, "", errors.New("receive link must contain one relay host:port address")
		}
	}
	return link, code, nil
}

// validReceiveRelay accepts a host:port relay address with a numeric port.
func validReceiveRelay(address string) bool {
	host, port, err := net.SplitHostPort(strings.TrimSpace(address))
	if err != nil || host == "" || strings.ContainsAny(host, "/?#@ ") {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n > 0 && n <= 65535
}

// applyReceiveLink takes the code, the key-exchange hint and the relay hint
// from a receive link. croc-quic never fetches anything from the link's web
// site (that would be HTTP over TCP): without a relay hint, --relay is used.
func applyReceiveLink(c *cli.Context, options *croc.Options) error {
	link, code, err := parseReceiveLink(options.SharedSecret)
	if err != nil || link == nil {
		return err
	}
	options.SharedSecret = code
	if hint := link.Query().Get("pake"); hint != "" {
		mode, err := pakekey.ParseMode(hint)
		if err != nil {
			return errors.New("invalid key exchange mode in receive link")
		}
		if mode != pakekey.ModeAuto {
			if options.PAKE != "" && options.PAKE != pakekey.ModeAuto && options.PAKE != mode {
				return errors.New("receive link key exchange mode conflicts with configured mode")
			}
			options.PAKE = mode
		}
	}
	// Explicit connection settings take precedence over the link.
	if c.IsSet("relay") || c.IsSet("relay6") {
		return nil
	}
	if hint := link.Query().Get("relay"); hint != "" {
		options.RelayAddress, options.RelayAddress6 = hint, ""
		options.RelayCandidates = nil
	}
	return nil
}
