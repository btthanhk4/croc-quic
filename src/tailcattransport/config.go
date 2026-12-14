// Package tailcattransport is the disabled stub of croc v11's Tailcat (DERP)
// data plane. croc-quic carries file data only over QUIC streams through the
// relay, so Available always reports false and no Tailscale code is linked.
package tailcattransport

import (
	"errors"
	"fmt"
	"time"
)

const (
	MinStreamCount = 1
	MaxStreamCount = 16
	MaxOfferSize   = 4 * 1024
	FirstTCPPort   = 40000
)

var (
	//lint:ignore ST1005 the message begins with a proper noun
	ErrUnsupported  = errors.New("Tailcat transport is unavailable on this platform")
	ErrInvalidOffer = errors.New("invalid Tailcat offer")
)

// Config controls the number of parallel TCP streams in a transfer.
type Config struct {
	StreamCount int
}

// Prepared is an opaque, session-independent Tailcat bootstrap selection.
// The croc-quic stub never creates one.
type Prepared struct{}

// Validate checks that the configured stream count is supported.
func (c Config) Validate() error {
	if c.StreamCount < MinStreamCount || c.StreamCount > MaxStreamCount {
		//lint:ignore ST1005 the message begins with a proper noun
		return fmt.Errorf("Tailcat stream count must be between %d and %d", MinStreamCount, MaxStreamCount)
	}
	return nil
}

// PathEvent receives sanitized transport lifecycle and path changes.
type PathEvent func(string)

// BundleStats is a final or point-in-time Tailcat connection summary.
type BundleStats struct {
	Path          string
	StreamCount   int
	SetupDuration time.Duration
	BytesSent     int64
	BytesReceived int64
}
