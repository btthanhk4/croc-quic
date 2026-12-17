package croc

import (
	"fmt"

	"github.com/schollz/croc/v11/src/bundle"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/croc/v11/src/pakekey"
	"github.com/schollz/croc/v11/src/sas"
)

func (c *Client) transferPakeMode() pakekey.Mode {
	if c.activePAKE != "" {
		return c.activePAKE
	}
	if c.Options.PAKE == pakekey.ModePQ {
		return pakekey.ModePQ
	}
	return pakekey.ModeSPAKE2
}
func (c *Client) transferPakeVersion() int {
	if c.transferPakeMode() == pakekey.ModePQ {
		return pakekey.PQProtocolVersion
	}
	return pakekey.ProtocolVersion
}
func (c *Client) requireTransferPakeVersion(version int) error {
	if version == c.transferPakeVersion() {
		return nil
	}
	if version == pakekey.ProtocolVersion || version == pakekey.PQProtocolVersion {
		return fmt.Errorf("PAKE mode mismatch: local policy %s does not accept peer protocol version %d (use --pake auto for compatibility)", c.Options.PAKE, version)
	}
	return incompatiblePakeVersionError{got: version}
}
func (c *Client) clearPQHandshake() {
	if c.transferPakeMode() == pakekey.ModePQ {
		clear(c.pakeKeys.EncryptionKey)
		clear(c.pakeKeys.ConfirmationA)
		clear(c.pakeKeys.ConfirmationB)
		clear(c.pakeKeys.SASRoot)
		clear(c.pakeKeys.SessionID)
		c.pakeKeys = pakekey.Keys{}
		c.pakeConfirmationPending = false
	}
	c.dropEarlyPQ()
	if c.pqInitiator != nil {
		c.pqInitiator.Destroy()
		c.pqInitiator = nil
	}
	if c.pqResponder != nil {
		c.pqResponder.Destroy()
		c.pqResponder = nil
	}
}
func pqWire(f pakekey.PQFrame) message.Message {
	return message.Message{Type: message.TypePAKE, Version: f.Version, Num: f.Step, Message: f.Suite, Bytes2: f.Nonce, Bytes: f.Payload, Features: f.Features}
}
func pqFrame(m message.Message) pakekey.PQFrame {
	return pakekey.PQFrame{Version: m.Version, Step: m.Num, Suite: m.Message, Nonce: m.Bytes2, Payload: m.Bytes, Features: m.Features}
}
func (c *Client) recordPeerFeatures(features []string) {
	c.peerSAS = supportsFeature(features, sas.Feature)
	c.tailcat.peerCapable = supportsFeature(features, tailcatFeature)
	c.tailcat.peerRequired = supportsFeature(features, tailcatRequiredFeature)
	c.peerInlineMetadata = supportsFeature(features, inlinePeerMetadataFeature)
	c.peerProgressiveHash = supportsFeature(features, progressiveFileHashFeature)
	c.peerChunkedFileInfo = supportsFeature(features, chunkedFileInfoFeature)
	c.peerStagedTransport = supportsFeature(features, stagedTransportFeature)
	c.peerImplicitTailcatReady = supportsFeature(features, implicitTailcatReadyFeature)
	// Bundle feature handling remains in the shared transfer implementation.
	c.bundles.peerHandshake = supportsFeature(features, bundle.Feature)
	c.bundles.peerNative = c.bundles.peerHandshake && supportsFeature(features, bundle.NativeFeature)
	c.peerPipeline = supportsFeature(features, pipelineFeature)
	if n := parseDataStreamsFeature(features); n > 0 {
		c.peerDataStreams = n
	}
	if n := parseChunkSizeFeature(features); n > 0 {
		c.peerChunkSize = n
	}
}

// earlyPQ is PQ setup frame 1 and its state, created together with the SPAKE2
// offer that carries the frame. At most one of the two exchanges goes on: the
// sender's answer selects it and the state of the other one is destroyed, so
// a wrong code phrase is still tested at most once per run.
type earlyPQ struct {
	initiator *pakekey.PQInitiator
	first     pakekey.PQFrame
}

func (c *Client) dropEarlyPQ() {
	if c.pqEarly != nil {
		c.pqEarly.initiator.Destroy()
		c.pqEarly = nil
	}
}

// preparePeerPake creates the receiver's first PAKE message. In auto mode it
// is the SPAKE2 offer that every croc peer understands, carrying PQ setup
// frame 1 for a sender that prefers PQ: such a sender answers with frame 2 at
// once, where an older one first has to ask for frame 1 (pake-select), which
// costs a round trip.
func (c *Client) preparePeerPake() (message.Message, error) {
	c.activePAKE = c.transferPakeMode()
	if c.transferPakeMode() == pakekey.ModePQ {
		var first pakekey.PQFrame
		var err error
		c.pqInitiator, first, err = pakekey.StartPQ([]byte(c.pakePassphrase), pakekey.PurposeTransfer, c.Options.RoomName, c.pakeFeatures())
		if err != nil {
			return message.Message{}, pakeHandshakeError{err: err}
		}
		c.pakeInitiator = append([]byte(nil), first.Payload...)
		return pqWire(first), nil
	}
	c.pakeInitiator = append([]byte(nil), c.Pake.Bytes()...)
	c.pakeCurve = c.Options.Curve
	offer := message.Message{Type: message.TypePAKE, Version: pakekey.ProtocolVersion, Bytes: c.pakeInitiator, Bytes2: []byte(c.Options.Curve), Features: c.pakeFeatures()}
	if c.Options.PAKE != pakekey.ModeSPAKE2 {
		var err error
		c.pakeUpgradeBinding, err = pakekey.PQUpgradeFeature(pqFrame(offer))
		if err != nil {
			return message.Message{}, err
		}
		early := &earlyPQ{}
		early.initiator, early.first, err = pakekey.StartPQ([]byte(c.pakePassphrase), pakekey.PurposeTransfer, c.Options.RoomName, append(c.pakeFeatures(), c.pakeUpgradeBinding))
		if err != nil {
			return message.Message{}, pakeHandshakeError{err: err}
		}
		c.pqEarly = early
		next := pqWire(early.first)
		offer.Next = &next
	}
	return offer, nil
}

// startPeerPake sends the receiver's first PAKE message, unless Receive
// already sent it together with the relay admission.
func (c *Client) startPeerPake() error {
	if c.peerPakeStarted {
		c.peerPakeStarted = false
		return nil
	}
	first, err := c.preparePeerPake()
	if err != nil {
		return err
	}
	return message.Send(c.connection(0), nil, first)
}

// adoptEarlyPQ leaves the SPAKE2 offer for the PQ exchange that started with
// it, and returns setup frame 1.
func (c *Client) adoptEarlyPQ() pakekey.PQFrame {
	early := c.pqEarly
	c.pqEarly = nil
	c.pakeUpgradeRequested = true
	c.activePAKE = pakekey.ModePQ
	c.Pake = nil
	c.pakeResponder = nil
	c.pakeCurve = ""
	c.pqInitiator = early.initiator
	c.pakeInitiator = append([]byte(nil), early.first.Payload...)
	return early.first
}

// answersEarlyPQ reports whether m is PQ setup frame 2 answering the frame 1
// inside the SPAKE2 offer: the sender selected PQ.
func (c *Client) answersEarlyPQ(m message.Message) bool {
	return !c.Options.IsSender && c.pqEarly != nil && c.activePAKE == pakekey.ModeSPAKE2 &&
		m.Version == pakekey.PQProtocolVersion && m.Num == 2 &&
		!c.pakeUpgradeRequested && !c.pakeConfirmationPending && c.Key == nil
}

func (c *Client) processMessagePQ(m message.Message, attempt *transferAttemptState) error {
	if c.transferPakeMode() != pakekey.ModePQ {
		return pakeHandshakeError{err: fmt.Errorf("PAKE mode mismatch: peer requires PQ")}
	}
	if err := c.requireTransferPakeVersion(m.Version); err != nil {
		return err
	}
	if c.Key != nil || c.pakeConfirmationPending {
		return pakeHandshakeError{err: fmt.Errorf("unexpected duplicate PQ setup message")}
	}
	if c.Options.IsSender {
		switch m.Num {
		case 1:
			if c.pqResponder != nil {
				return pakeHandshakeError{err: fmt.Errorf("unexpected duplicate PQ initiator")}
			}
			if err := pakekey.ValidatePQUpgrade(m.Features, c.pakeUpgradeBinding); err != nil {
				return pakeHandshakeError{err: err}
			}
			state, second, err := pakekey.RespondPQ([]byte(c.pakePassphrase), pakekey.PurposeTransfer, c.Options.RoomName, pqFrame(m), c.pakeFeatures())
			if err != nil {
				return pakeHandshakeError{err: err}
			}
			c.pqResponder = state
			c.recordPeerFeatures(m.Features)
			c.openPipeline(attempt)
			c.pakeResponder = append([]byte(nil), second.Payload...)
			return message.Send(c.connection(0), nil, pqWire(second))
		case 3:
			if c.pqResponder == nil {
				return pakeHandshakeError{err: fmt.Errorf("PQ finish arrived before sender setup")}
			}
			keys, err := c.pqResponder.Finish(pqFrame(m))
			c.pqResponder.Destroy()
			c.pqResponder = nil
			if err != nil {
				return pakeHandshakeError{err: err}
			}
			c.pakeKeys = keys
			c.pakeConfirmationPending = true
			return nil
		default:
			return pakeHandshakeError{err: fmt.Errorf("unexpected PQ sender handshake step %d", m.Num)}
		}
	}
	if m.Num != 2 || c.pqInitiator == nil {
		return pakeHandshakeError{err: fmt.Errorf("unexpected PQ receiver handshake step %d", m.Num)}
	}
	third, keys, err := c.pqInitiator.Finish(pqFrame(m))
	c.pqInitiator.Destroy()
	c.pqInitiator = nil
	if err != nil {
		return pakeHandshakeError{err: err}
	}
	c.recordPeerFeatures(m.Features)
	c.openPipeline(attempt)
	c.pakeResponder = append([]byte(nil), m.Bytes...)
	c.pakeKeys = keys
	c.pakeConfirmationPending = true
	if err = message.Send(c.connection(0), nil, pqWire(third)); err != nil {
		return err
	}
	if err = message.Send(c.connection(0), nil, message.Message{Type: message.TypePAKEConfirm, Version: pakekey.PQProtocolVersion, Bytes: keys.ConfirmationA}); err != nil {
		return err
	}
	return c.sendEarlySASInit(attempt)
}

func (c *Client) pakeCapabilityFeatures(features []string) []string {
	if c.Options.PAKE != pakekey.ModeSPAKE2 {
		features = append(features, pakekey.PQSupportFeature)
	}
	if c.transferPakeMode() == pakekey.ModePQ && c.pakeUpgradeBinding != "" {
		features = append(features, c.pakeUpgradeBinding)
	}
	return features
}

// Only the sender selects an offered mode. Auto prefers PQ when advertised;
// explicit PQ never runs a legacy exchange, even if capabilities are stripped.
func (c *Client) selectPeerPake(m message.Message, attempt *transferAttemptState) (bool, error) {
	if !c.Options.IsSender || c.activePAKE != "" {
		return false, nil
	}
	if m.Version == pakekey.PQProtocolVersion {
		if c.Options.PAKE == pakekey.ModeSPAKE2 {
			return false, c.requireTransferPakeVersion(m.Version)
		}
		c.activePAKE = pakekey.ModePQ
		return false, nil
	}
	if m.Version != pakekey.ProtocolVersion {
		return false, incompatiblePakeVersionError{got: m.Version}
	}
	if c.Options.PAKE != pakekey.ModeSPAKE2 && supportsFeature(m.Features, pakekey.PQSupportFeature) {
		binding, err := pakekey.PQUpgradeFeature(pqFrame(m))
		if err != nil {
			return false, err
		}
		c.activePAKE = pakekey.ModePQ
		c.pakeUpgradeBinding = binding
		c.pakeUpgradeRequested = true
		if first := m.Next; first != nil {
			// The offer already carries PQ setup frame 1: answer it.
			if first.Type != message.TypePAKE || first.Num != 1 || first.Next != nil {
				return true, pakeHandshakeError{err: fmt.Errorf("invalid PQ setup frame in the PAKE offer")}
			}
			return true, c.processMessagePQ(*first, attempt)
		}
		return true, message.Send(c.connection(0), nil, message.Message{Type: message.TypePAKESelect, Version: pakekey.PQProtocolVersion, Message: pakekey.PQSuite})
	}
	if c.Options.PAKE == pakekey.ModePQ {
		return false, fmt.Errorf("PAKE mode mismatch: peer does not advertise PQ support; require a PQ-capable peer or use --pake auto")
	}
	c.activePAKE = pakekey.ModeSPAKE2
	return false, nil
}

func (c *Client) processMessagePakeSelect(m message.Message) error {
	if c.Options.IsSender || c.Options.PAKE == pakekey.ModeSPAKE2 || c.Options.PAKE == pakekey.ModePQ || c.activePAKE != pakekey.ModeSPAKE2 || c.pakeUpgradeBinding == "" || c.pqEarly == nil || c.pakeUpgradeRequested || c.Key != nil || c.pakeConfirmationPending || len(c.pakeKeys.EncryptionKey) != 0 {
		return fmt.Errorf("unexpected PAKE selection")
	}
	if m.Version != pakekey.PQProtocolVersion || m.Message != pakekey.PQSuite || m.Num != 0 || len(m.Bytes) != 0 || len(m.Bytes2) != 0 || len(m.Features) != 0 {
		return fmt.Errorf("invalid PQ selection")
	}
	// The sender did not read the frame inside the offer (an older
	// croc-quic): send the same one by itself.
	return message.Send(c.connection(0), nil, pqWire(c.adoptEarlyPQ()))
}
