package croc

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/croc/v11/src/tcp"
)

const (
	relayHappyEyeballsDelay = 50 * time.Millisecond
)

type rawRelayDialResult struct {
	connection *comm.Comm
	address    string
	err        error
}

type relayControlResult struct {
	connection         *comm.Comm
	address            string
	banner             string
	externalIP         string
	capability         string
	probeAuthenticated bool
	localIPs           []string
	// earlySent: the relay has taken the early frames given to the dial.
	earlySent bool
}

// earlyReceiverFrames returns the frames that the receiver sends right behind
// its relay admission: croc's header and the first PAKE message.
func (c *Client) earlyReceiverFrames() ([][]byte, error) {
	first, err := c.preparePeerPake()
	if err != nil {
		return nil, err
	}
	frame, err := message.Encode(nil, first)
	if err != nil {
		return nil, err
	}
	return [][]byte{handshakeRequest, frame}, nil
}

// Compatibility lookups are sequential: different public hostnames can point
// to the same relay, and simultaneous room joins could pair two receivers with
// one another. A QUIC/relay handshake alone never selects a candidate.
//
// early are frames for the sender. With a single relay they go out with the
// admission; a lookup over several relays must find the sender's first.
func (c *Client) connectReceiverPublicRelayControl(ctx context.Context, early [][]byte, addresses ...string) (relayControlResult, error) {
	if len(c.Options.RelayCandidates) == 0 || c.Options.IP != "" || c.Options.OnlyLocal {
		return c.connectRelayControlEarly(ctx, early, addresses...)
	}
	var failures []error
	for _, address := range c.Options.RelayCandidates {
		if err := ctx.Err(); err != nil {
			return relayControlResult{}, err
		}
		attemptCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		route, err := c.connectRelayControlContext(attemptCtx, address)
		if err == nil {
			stopClose := context.AfterFunc(attemptCtx, route.connection.Close)
			route.localIPs, err = c.requestLocalIPs(route.connection, func(conn *comm.Comm) ([]byte, error) {
				return receiveControlFrameWithBudget(conn, localProbeReadTimeout)
			})
			stopped := stopClose()
			if err == nil && stopped && attemptCtx.Err() == nil {
				cancel()
				route.probeAuthenticated = true
				return route, nil
			}
			if err == nil {
				err = attemptCtx.Err()
			}
			route.connection.Close()
		}
		cancel()
		failures = append(failures, fmt.Errorf("%s: %w", address, err))
	}
	return relayControlResult{}, fmt.Errorf("could not authenticate a sender on the known relays: %w", errors.Join(failures...))
}

// raceRelayTCP opens a control stream to the first relay address (IPv6 and
// IPv4 candidates, staggered) that answers over QUIC. The name is kept from
// croc v11; there is no TCP dial.
func raceRelayTCP(ctx context.Context, addresses []string, timeout, stagger time.Duration) (*comm.Comm, string, error) {
	return raceRelayTCPWithDialer(ctx, addresses, timeout, stagger, func(ctx context.Context, address string, timeout time.Duration) (*comm.Comm, error) {
		return comm.NewConnectionContext(ctx, address, timeout)
	})
}

func raceRelayTCPWithDialer(ctx context.Context, addresses []string, timeout, stagger time.Duration, dial func(context.Context, string, time.Duration) (*comm.Comm, error)) (*comm.Comm, string, error) {
	unique := make([]string, 0, len(addresses))
	for _, address := range addresses {
		address = normalizeRelayAddress(address)
		if address == "" {
			continue
		}
		seen := slices.Contains(unique, address)
		if !seen {
			unique = append(unique, address)
		}
	}
	if len(unique) == 0 {
		return nil, "", errors.New("found no addresses to connect")
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	results := make(chan rawRelayDialResult)
	for i, address := range unique {
		delay := time.Duration(i) * stagger
		go func(address string, delay time.Duration) {
			if delay > 0 {
				timer := time.NewTimer(delay)
				defer timer.Stop()
				select {
				case <-timer.C:
				case <-ctx.Done():
					return
				}
			}
			connection, err := dial(ctx, address, timeout)
			result := rawRelayDialResult{connection: connection, address: address, err: err}
			select {
			case results <- result:
			case <-ctx.Done():
				if connection != nil {
					connection.Close()
				}
			}
		}(address, delay)
	}

	var failures []error
	for range unique {
		select {
		case result := <-results:
			if result.err == nil && result.connection != nil {
				cancel()
				return result.connection, result.address, nil
			}
			failures = append(failures, fmt.Errorf("%s: %w", result.address, result.err))
		case <-ctx.Done():
			return nil, "", ctx.Err()
		}
	}
	return nil, "", errors.Join(failures...)
}

func (c *Client) connectRelayControl(addresses ...string) (relayControlResult, error) {
	ctx := context.Background()
	if c != nil && c.stop != nil && c.stop.ctx != nil {
		ctx = c.stop.ctx
	}
	return c.connectRelayControlContext(ctx, addresses...)
}

func (c *Client) connectRelayControlContext(ctx context.Context, addresses ...string) (relayControlResult, error) {
	return c.connectRelayControlEarly(ctx, nil, addresses...)
}

// connectRelayControlEarly joins the control room and, on a relay that admits
// clients directly, sends the early frames in the same flight. The relay reads
// them only once the room has both peers. earlySent tells whether it did.
func (c *Client) connectRelayControlEarly(ctx context.Context, early [][]byte, addresses ...string) (relayControlResult, error) {
	connection, address, err := raceRelayTCP(ctx, addresses, 5*time.Second, relayHappyEyeballsDelay)
	if err != nil {
		return relayControlResult{}, err
	}
	stopClose := context.AfterFunc(ctx, connection.Close)
	banner, externalIP, capability, earlySent, err := tcp.HandshakeTCPServerEarly(connection, c.Options.RelayPassword, c.Options.RoomName, early)
	if errors.Is(err, tcp.ErrDirectAdmissionUnsupported) && ctx.Err() == nil {
		// An older relay: once more with the PAKE handshake.
		stopClose()
		connection.Close()
		if connection, address, err = raceRelayTCP(ctx, []string{address}, 5*time.Second, relayHappyEyeballsDelay); err != nil {
			return relayControlResult{}, err
		}
		stopClose = context.AfterFunc(ctx, connection.Close)
		banner, externalIP, capability, err = tcp.HandshakeTCPServerLegacy(connection, c.Options.RelayPassword, c.Options.RoomName)
		// Whatever followed the refused request is lost with its stream.
		earlySent = false
	}
	closeStopped := stopClose()
	if ctxErr := ctx.Err(); ctxErr != nil {
		connection.Close()
		return relayControlResult{}, ctxErr
	}
	if err != nil {
		connection.Close()
		return relayControlResult{}, err
	}
	if !closeStopped {
		connection.Close()
		return relayControlResult{}, context.Canceled
	}
	return relayControlResult{
		connection: connection,
		address:    address,
		banner:     banner,
		externalIP: externalIP,
		capability: capability,
		earlySent:  earlySent,
	}, nil
}
