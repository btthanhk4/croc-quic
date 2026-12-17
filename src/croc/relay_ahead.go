package croc

import (
	"context"
	"net"

	"github.com/schollz/croc/v11/src/benchtiming"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/croc/v11/src/models"
	"github.com/schollz/croc/v11/src/quictransport"
)

// relayAhead is a QUIC connection to the relay that ConnectAhead has started
// for the client that will be made from the same options.
type relayAhead struct {
	dialer *quictransport.Dialer
	needs  relayConnectionOptions
	cancel context.CancelFunc
}

// relayConnectionOptions are the options that a connection to the relay
// depends on.
type relayConnectionOptions struct {
	address, address6, certSHA256, caCert, keyLogFile, qlogDir string
	connPerStream                                              bool
}

func (o *Options) relayConnection() relayConnectionOptions {
	return relayConnectionOptions{
		address: normalizeRelayAddress(o.RelayAddress), address6: normalizeRelayAddress(o.RelayAddress6),
		certSHA256: o.RelayCertSHA256, caCert: o.RelayCACert,
		keyLogFile: o.TLSKeyLogFile, qlogDir: o.QlogDir, connPerStream: o.ConnPerStream,
	}
}

// newDialer makes the client's QUIC dialer.
func (o *Options) newDialer() (*quictransport.Dialer, error) {
	pins, err := quictransport.ParsePins(o.RelayCertSHA256)
	if err != nil {
		return nil, err
	}
	return quictransport.NewDialer(quictransport.Trust{
		CAFile:     o.RelayCACert,
		Pins:       pins,
		KeyLogFile: o.TLSKeyLogFile,
	}, quictransport.DialerOptions{QlogDir: o.QlogDir, ConnPerStream: o.ConnPerStream})
}

// ConnectAhead starts the QUIC handshake with the relay, which takes a round
// trip, while the caller still asks for the code or lists the files. The client
// made from these options uses the connection; there is no second one.
//
// The caller calls release when it needs the connection no longer: after Send
// or Receive, or when there will be none. An error is not reported here. The
// client dials again, and reports its own.
func ConnectAhead(ctx context.Context, options *Options) (release func()) {
	needs := options.relayConnection()
	if options.ahead != nil {
		if options.ahead.needs == needs {
			return func() {}
		}
		// A receive link named another relay.
		options.ahead.release()
		options.ahead = nil
	}
	// With more than one address to choose from, or a resolver that may answer
	// differently the next time, this might not be the connection that the
	// client ends up with.
	if needs.address == "" || needs.address6 != "" || len(options.RelayCandidates) > 0 || needs.connPerStream || models.INTERNAL_DNS {
		return func() {}
	}
	host, _, err := net.SplitHostPort(needs.address)
	if err != nil {
		return func() {}
	}
	dialer, err := options.newDialer()
	if err != nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(ctx)
	ahead := &relayAhead{dialer: dialer, needs: needs, cancel: cancel}
	options.ahead = ahead
	benchtiming.Mark("dial-start")
	go func() {
		if err := dialer.Connect(ctx, needs.address, host); err != nil {
			log.Debugf("connecting to the relay ahead of time: %v", err)
		}
	}()
	return ahead.release
}

// release closes the connection, unless the client has done so already.
func (a *relayAhead) release() {
	a.cancel()
	a.dialer.Close(quictransport.CodeCompleted, "transfer finished")
}
