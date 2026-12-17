package tcp

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/pake/v3"

	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/crypt"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/redact"
)

type server struct {
	// noDirectAdmission makes the relay behave like one older than direct
	// admission (tests of the client's fallback).
	noDirectAdmission bool
	host              string
	port              string
	debugLevel        string
	banner            string
	password          string
	roomPaired        func()
	roomProtocol      func(RoomProtocol)
	relayEvent        func(string)
	rooms             roomMap
	started           chan struct{}

	maxPendingHandshakes          int
	maxPendingHandshakesPerSource int
	firstMessageTimeout           time.Duration
	handshakeTimeout              time.Duration
	pendingHandshakes             *pendingHandshakeLimiter
	maxRoomsOpen                  int
	roomCleanupInterval           time.Duration
	roomTTL                       time.Duration
	sourceJoinLimit               int
	roomJoinLimit                 int
	joinLimitWindow               time.Duration
	admissionLimits               *admissionLimiter
	fastAdmission                 *RelayCapabilitySet
	controlRooms                  controlRooms

	// QUIC: the relay's TLS certificate (nil: DefaultServerCertificate),
	// whether every client must complete a Retry round trip first, the
	// number of handshakes in progress above which they must, the cap on
	// connections per source address, and the qlog directory (debugging
	// only).
	tlsCert           *tls.Certificate
	requireRetry      bool
	retryAbove        int
	maxConnsPerSource int
	qlogDir           string

	// live serves live rooms; nil on a relay for file transfers only.
	live LiveServer

	// stopRoomCleanup chan struct{}
	// replaced by stop ctx.go
	*stop
}

type roomInfo struct {
	first             *comm.Comm
	second            *comm.Comm
	opened            time.Time
	full              bool
	firstConfirmation chan error
}

type roomMap struct {
	rooms map[string]roomInfo
	sync.Mutex
}

type roomAdmission struct {
	created           bool
	full              bool
	otherConnection   *comm.Comm
	firstConfirmation chan error
	evicted           bool
	evictedRoom       string
	evictedConnection *comm.Comm
}

type handshakeResult struct {
	room                   string
	strongKeyForEncryption []byte
	fast                   bool
	plain                  bool // direct admission: answers go in clear text inside TLS
}

const pingRoom = "pinglkasjdlfjsaldjf"

// Handshake frames are small control messages. Bound each read before its
// advertised body is allocated, independently of the larger transfer limit.
const (
	maxHandshakeFirstMessageSize  = 64 * 1024
	maxHandshakeSaltSize          = 64
	defaultHandshakePasswordLimit = 4 * 1024
	maxHandshakeRoomSize          = 1024
)

// newDefaultServer initializes a new server, with some default configuration options
func newDefaultServer() *server {
	s := new(server)
	s.maxPendingHandshakes = DEFAULT_MAX_PENDING_HANDSHAKES
	s.maxPendingHandshakesPerSource = DEFAULT_MAX_PENDING_HANDSHAKES_PER_SOURCE
	s.maxConnsPerSource = DEFAULT_MAX_CONNECTIONS_PER_SOURCE
	s.retryAbove = DEFAULT_RETRY_ABOVE_HANDSHAKES
	s.firstMessageTimeout = DEFAULT_FIRST_MESSAGE_TIMEOUT
	s.handshakeTimeout = DEFAULT_HANDSHAKE_TIMEOUT
	s.maxRoomsOpen = DEFAULT_MAX_ROOMS_OPEN
	s.roomCleanupInterval = DEFAULT_ROOM_CLEANUP_INTERVAL
	s.roomTTL = DEFAULT_ROOM_TTL
	s.sourceJoinLimit = DEFAULT_SOURCE_JOIN_LIMIT
	s.roomJoinLimit = DEFAULT_ROOM_JOIN_LIMIT
	s.joinLimitWindow = DEFAULT_JOIN_LIMIT_WINDOW
	s.debugLevel = DEFAULT_LOG_LEVEL
	s.started = make(chan struct{})
	// s.stopRoomCleanup = make(chan struct{}) replaced by stop
	s.stop = newStop(context.Background())
	return s
}

// admitToRoom atomically creates a waiting room, joins an existing waiting
// room, or reports that an existing room is already full. When creating a room
// at capacity, it removes the oldest waiting room before inserting the new one.
func (s *server) admitToRoom(room string, c *comm.Comm) roomAdmission {
	s.rooms.Lock()
	defer s.rooms.Unlock()

	roomData, ok := s.rooms.rooms[room]
	if ok {
		if roomData.full {
			return roomAdmission{full: true}
		}
		roomData.second = c
		roomData.full = true
		s.rooms.rooms[room] = roomData
		return roomAdmission{otherConnection: roomData.first, firstConfirmation: roomData.firstConfirmation}
	}

	waitingRooms := 0
	oldestRoomFound := false
	oldestRoom := ""
	var oldestRoomData roomInfo
	for candidate, candidateData := range s.rooms.rooms {
		if candidateData.full {
			continue
		}
		waitingRooms++
		if !oldestRoomFound || candidateData.opened.Before(oldestRoomData.opened) {
			oldestRoomFound = true
			oldestRoom = candidate
			oldestRoomData = candidateData
		}
	}

	result := roomAdmission{created: true}
	if waitingRooms >= s.maxRoomsOpen && oldestRoomFound {
		delete(s.rooms.rooms, oldestRoom)
		result.evicted = true
		result.evictedRoom = oldestRoom
		result.evictedConnection = oldestRoomData.first
	}
	result.firstConfirmation = make(chan error, 1)
	s.rooms.rooms[room] = roomInfo{
		first:             c,
		opened:            time.Now(),
		firstConfirmation: result.firstConfirmation,
	}
	return result
}

// RunWithOptionsAsync asynchronously starts a TCP listener.
func RunWithOptionsAsync(host, port, password string, opts ...serverOptsFunc) error {
	s := newDefaultServer()
	s.host = host
	s.port = port
	s.password = password
	for _, opt := range opts {
		err := opt(s)
		if err != nil {
			return fmt.Errorf("could not apply optional configurations: %w", err)
		}
	}
	return s.start()
}

// RunWithListener serves an already-bound TCP listener until it stops or its
// configured context is cancelled. It takes ownership of listener, including
// closing it if configuration fails.
func RunWithListener(listener net.Listener, password string, opts ...serverOptsFunc) error {
	if listener == nil {
		return errors.New("relay listener must not be nil")
	}
	defer listener.Close()
	s := newDefaultServer()
	defer func() { s.stop.Cancel() }()
	s.password = password
	for _, opt := range opts {
		if err := opt(s); err != nil {
			return fmt.Errorf("could not apply optional configurations: %w", err)
		}
	}
	return s.startWithListener(listener)
}

// Run starts a tcp listener, run async
func Run(debugLevel, host, port, password string, banner ...string) (err error) {
	return RunWithOptionsAsync(host, port, password, WithBanner(banner...), WithLogLevel(debugLevel))
}

func (s *server) start() (err error) {
	return s.startWithListener(nil)
}

func (s *server) startWithListener(listener net.Listener) (err error) {
	log.SetLevel(s.debugLevel)
	log.Debug("starting relay with configured authentication")

	s.rooms.Lock()
	s.rooms.rooms = make(map[string]roomInfo)
	s.rooms.Unlock()
	s.pendingHandshakes = newPendingHandshakeLimiter(s.maxPendingHandshakes, s.maxPendingHandshakesPerSource)
	s.admissionLimits = newAdmissionLimiter(s.sourceJoinLimit, s.roomJoinLimit, s.joinLimitWindow)

	s.stop.wg.Go(func() {
		s.deleteOldRooms()
	})
	// defer s.stopRoomDeletion()
	defer func() {
		s.stop.Cancel()
		if s.stop.gui {
			s.stop.wg.Wait()
		}
	}()

	if listener == nil {
		err = s.run()
	} else {
		err = s.serve(listener)
	}
	err = Ignore(err)
	if err != nil {
		log.Error(err)
	}
	return
}

func (s *server) run() (err error) {
	network := "udp"
	addr := net.JoinHostPort(s.host, s.port)
	if s.host != "" {
		ip := net.ParseIP(s.host)
		if ip == nil {
			var resolved *net.IPAddr
			resolved, err = net.ResolveIPAddr("ip", s.host)
			if err != nil {
				return err
			}
			ip = resolved.IP
		}
		addr = net.JoinHostPort(ip.String(), s.port)
		if ip.To4() != nil {
			network = "udp4"
		} else {
			network = "udp6"
		}

	}
	cert, err := s.certificate()
	if err != nil {
		return err
	}
	listener, err := quictransport.Listen(network, addr, cert,
		quictransport.ListenOptions{RequireRetry: s.requireRetry, RetryAbove: s.retryAbove,
			MaxConnsPerSource: s.maxConnsPerSource, QlogDir: s.qlogDir, EnableLive: s.live != nil})
	if err != nil {
		return fmt.Errorf("error listening on %s: %w", addr, err)
	}
	log.Infof("starting QUIC relay on udp %s (ALPN %s, certificate SHA-256 %s)", addr, quictransport.ALPN,
		quictransport.FormatFingerprint(quictransport.Fingerprint(cert.Certificate[0])))
	return s.serve(listener)
}

// certificate returns the relay's TLS certificate: the configured one, or the
// process default (a self-signed certificate generated on first use).
func (s *server) certificate() (tls.Certificate, error) {
	if s.tlsCert != nil {
		return *s.tlsCert, nil
	}
	cert, generated, err := quictransport.DefaultServerCertificate(s.host)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("generate relay certificate: %w", err)
	}
	if generated {
		log.Infof("generated a self-signed relay certificate; clients must pass --relay-cert-sha256 %s",
			quictransport.Fingerprint(cert.Certificate[0]))
	}
	return cert, nil
}

func (s *server) serve(listener net.Listener) error {
	addr := listener.Addr().String()
	s.stop.setServer(listener)
	defer listener.Close()
	stopClose := context.AfterFunc(s.stop.ctx, func() { listener.Close() })
	defer stopClose()
	close(s.started)
	log.Debugf("started relay on %s", addr)

	// spawn a new goroutine whenever a client connects
	for {
		connection, err := listener.Accept()
		if err != nil {
			return fmt.Errorf("problem accepting connection: %w", err)
		}
		acceptedAt := time.Now()
		log.Debugf("client %s connected", connection.RemoteAddr().String())
		if err := s.stop.ctx.Err(); err != nil {
			connection.Close()
			return err
		}
		releaseHandshake, rejection := s.pendingHandshakes.acquire(canonicalSource(connection.RemoteAddr()))
		if rejection != "" {
			s.reportRelayEvent("relay-handshake-rejected")
			log.Debugf("rejecting client %s: %s", connection.RemoteAddr().String(), rejection)
			connection.Close()
			continue
		}
		handshakeDeadline := acceptedAt.Add(s.handshakeTimeout)
		firstMessageDeadline := acceptedAt.Add(s.firstMessageTimeout)
		if handshakeDeadline.Before(firstMessageDeadline) {
			firstMessageDeadline = handshakeDeadline
		}
		s.stop.wg.Add(1)
		go func(connection net.Conn, handshakeDeadline, firstMessageDeadline time.Time, releaseHandshake func()) {
			defer s.stop.wg.Done()
			defer releaseHandshake()
			stopCloseOnCancel := context.AfterFunc(s.stop.ctx, func() {
				connection.Close()
			})
			defer stopCloseOnCancel()

			c := comm.New(connection)
			handshake, errCommunication := s.clientHandshake(c, handshakeDeadline, firstMessageDeadline)
			releaseHandshake()
			room := handshake.room
			if errCommunication != nil {
				var netErr net.Error
				code := quictransport.CodeProtocolError
				if errors.As(errCommunication, &netErr) && netErr.Timeout() {
					code = quictransport.CodeTimeout
					if s.stop.ctx.Err() == nil {
						s.reportRelayEvent("relay-handshake-timeout")
					}
					log.Debugf("relay-%s: handshake timed out: %v", connection.RemoteAddr().String(), errCommunication)
				} else {
					if errors.Is(errCommunication, ErrBadPassword) {
						code = quictransport.CodeAuthFailed
					}
					log.Debugf("relay-%s: %s", connection.RemoteAddr().String(), errCommunication.Error())
				}
				// Deliver any queued reply (for example "bad password"), then
				// refuse further data on this stream with the reason code.
				closeStreamWithCode(connection, code)
				return
			}
			if room == pingRoom {
				log.Debugf("got ping")
				connection.Close()
				return
			}
			if err := connection.SetDeadline(time.Time{}); err != nil {
				log.Debugf("relay-%s: failed to clear handshake deadline: %v", connection.RemoteAddr().String(), err)
				connection.Close()
				return
			}
			if stream, ok := connection.(*quictransport.StreamConn); ok && s.live != nil && s.live.ServesLive(room) {
				if err := handshake.sendAdmission(c, "ok"); err != nil {
					log.Debugf("relay-%s: %v", connection.RemoteAddr().String(), err)
					connection.Close()
					return
				}
				s.live.ServeLive(s.stop.ctx, room, stream)
				return
			}
			room, errCommunication = s.clientCommunication(c, handshake)
			if errCommunication != nil {
				log.Debugf("relay-%s: %s", connection.RemoteAddr().String(), errCommunication.Error())
				connection.Close()
				return
			}
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			for {
				// check connection
				log.Tracef("checking waiting relay connection for %+v", c)
				deleteIt := false
				s.rooms.Lock()
				roomData, ok := s.rooms.rooms[room]
				if !ok {
					log.Debug("room is gone")
					s.rooms.Unlock()
					return
				}
				if roomData.first != nil && roomData.second != nil {
					log.Debug("rooms ready")
					s.rooms.Unlock()
					break
				}
				if roomData.first != nil {
					errSend := roomData.first.Send([]byte{1})
					if errSend != nil {
						log.Debug(errSend)
						deleteIt = true
					}
				}
				s.rooms.Unlock()
				if deleteIt {
					s.deleteRoom(room)
					break
				}
				select {
				case <-s.stop.ctx.Done():
					log.Tracef("check: %v", s.stop.ctx.Err())
					s.deleteRoom(room)
					return
				case <-ticker.C:
					// time.Sleep(1 * time.Second)
				}
			}
		}(connection, handshakeDeadline, firstMessageDeadline, releaseHandshake)
	}
}

// deleteOldRooms checks for rooms at a regular interval and removes those that
// have exceeded their allocated TTL.
func (s *server) deleteOldRooms() {
	ticker := time.NewTicker(s.roomCleanupInterval)
	defer func() {
		ticker.Stop()
		log.Debug("room cleanup stopped")
	}()
	for next := true; next; {
		roomsToDelete := []string{}
		select {
		case <-ticker.C:
			s.rooms.Lock()
			for room, roomData := range s.rooms.rooms {
				if time.Since(roomData.opened) > s.roomTTL {
					roomsToDelete = append(roomsToDelete, room)
				}
			}
			s.rooms.Unlock()
		case <-s.stop.ctx.Done():
			if server := s.getServer(); server != nil {
				log.Debugf("stop TCP server on %s", server.Addr())
				server.Close()
				time.Sleep(time.Millisecond)
			}
			log.Debug("stop room cleanup fired")
			s.rooms.Lock()
			for room := range s.rooms.rooms {
				roomsToDelete = append(roomsToDelete, room)
			}
			s.rooms.Unlock()
			next = false
		}
		for _, room := range roomsToDelete {
			s.deleteRoom(room)
			log.Debug("waiting room cleaned up")
		}
	}
}

// replaced by stop
// func (s *server) stopRoomDeletion() {
// 	log.Debug("stop room cleanup fired")
// 	s.stopRoomCleanup <- struct{}{}
// }

var weakKey = []byte{1, 2, 3}

// ErrBadPassword is returned when a client presents the wrong relay password.
var ErrBadPassword = errors.New("bad password")

// ErrAdmissionLimited is returned when a relay refuses a room join under its
// configured per-source or per-room admission policy.
var ErrAdmissionLimited = errors.New("relay admission rate limited")

func (s *server) clientHandshake(c *comm.Comm, deadline, firstMessageDeadline time.Time) (result handshakeResult, err error) {
	send := func(message []byte) error {
		if err := c.Connection().SetWriteDeadline(deadline); err != nil {
			return fmt.Errorf("set handshake write deadline: %w", err)
		}
		return c.Send(message)
	}

	Abytes, err := c.ReceiveWithDeadlineLimit(firstMessageDeadline, maxHandshakeFirstMessageSize)
	if err != nil {
		return handshakeResult{}, fmt.Errorf("read first relay message: %w", err)
	}
	if bytes.Equal(Abytes, []byte("ping")) {
		result.room = pingRoom
		log.Debug("sending back pong")
		err = send([]byte("pong"))
		return
	}
	if request, ok := decodeFastAdmissionRequest(Abytes); ok {
		if s.fastAdmission == nil {
			return handshakeResult{}, errors.New("fast admission is unsupported")
		}
		if err := s.fastAdmission.verifyAndUse(canonicalSource(c.Connection().RemoteAddr()), request.Room, request.Token); err != nil {
			return handshakeResult{}, err
		}
		return handshakeResult{room: request.Room, fast: true}, nil
	}
	if request, ok := decodeDirectAdmissionRequest(Abytes); ok && !s.noDirectAdmission {
		return s.directHandshake(c, request, send)
	}
	// Initialize PAKE only after the peer has sent its first complete frame.
	log.Debug("received relay PAKE initiator payload")
	B, err := pake.InitCurve(weakKey, 1, "siec")
	if err != nil {
		return
	}
	err = B.Update(Abytes)
	if err != nil {
		return
	}
	err = send(B.Bytes())
	if err != nil {
		return
	}
	strongKey, err := B.SessionKey()
	if err != nil {
		return
	}
	// receive salt
	salt, err := c.ReceiveWithDeadlineLimit(deadline, maxHandshakeSaltSize)
	if err != nil {
		return
	}
	strongKeyForEncryption, _, err := crypt.New(strongKey, salt)
	if err != nil {
		return
	}

	log.Debugf("waiting for password")
	passwordCipher, err := crypt.NewAESGCM(strongKeyForEncryption)
	if err != nil {
		return
	}
	// Preserve long operator-configured passwords without letting the peer's
	// length header determine the allocation limit. Include nonce and tag bytes.
	passwordLimit := max(defaultHandshakePasswordLimit, len(s.password)+passwordCipher.NonceSize()+passwordCipher.Overhead())
	passwordBytesEnc, err := c.ReceiveWithDeadlineLimit(deadline, passwordLimit)
	if err != nil {
		return
	}
	passwordBytes, err := crypt.DecryptAEAD(passwordBytesEnc, passwordCipher)
	if err != nil {
		return
	}
	if strings.TrimSpace(string(passwordBytes)) != strings.TrimSpace(s.password) {
		passwordErr := ErrBadPassword
		enc, encryptErr := crypt.Encrypt([]byte(passwordErr.Error()), strongKeyForEncryption)
		if encryptErr != nil {
			return handshakeResult{}, encryptErr
		}
		if sendErr := send(enc); sendErr != nil {
			return handshakeResult{}, fmt.Errorf("send error: %w", sendErr)
		}
		return handshakeResult{}, passwordErr
	}

	// New clients pipeline their room frame. Give an upgraded control port a
	// very small window to consume it before the banner so the capability can
	// be bound to the parent room. Legacy clients still receive their banner
	// after this bounded wait and then send the room as before.
	var earlyRoom []byte
	if s.fastAdmission != nil && s.banner != "" {
		earlyDeadline := time.Now().Add(5 * time.Millisecond)
		if earlyDeadline.After(deadline) {
			earlyDeadline = deadline
		}
		earlyRoom, err = c.ReceiveWithDeadlineLimit(earlyDeadline, maxHandshakeRoomSize)
		if err != nil {
			if netErr, ok := err.(net.Error); !ok || !netErr.Timeout() {
				return handshakeResult{}, err
			}
			err = nil
		}
	}
	if len(earlyRoom) > 0 {
		roomBytes, decryptErr := crypt.Decrypt(earlyRoom, strongKeyForEncryption)
		if decryptErr != nil {
			return handshakeResult{}, decryptErr
		}
		result.room = string(roomBytes)
	}

	// send ok to tell client they are connected
	banner := s.banner
	if len(banner) == 0 {
		banner = "ok"
	}
	log.Debugf("sending '%s'", banner)
	response := banner + "|||" + c.Connection().RemoteAddr().String()
	if result.room != "" && s.fastAdmission != nil && s.banner != "" {
		if capability, issueErr := s.fastAdmission.issue(canonicalSource(c.Connection().RemoteAddr()), result.room); issueErr == nil {
			response += "|||" + capability
		}
	}
	bSend, err := crypt.Encrypt([]byte(response), strongKeyForEncryption)
	if err != nil {
		return
	}
	err = send(bSend)
	if err != nil {
		return
	}

	// wait for client to tell me which room they want
	log.Debug("waiting for answer")
	if result.room == "" {
		enc, receiveErr := c.ReceiveWithDeadlineLimit(deadline, maxHandshakeRoomSize)
		if receiveErr != nil {
			return handshakeResult{}, receiveErr
		}
		roomBytes, decryptErr := crypt.Decrypt(enc, strongKeyForEncryption)
		if decryptErr != nil {
			return handshakeResult{}, decryptErr
		}
		result.room = string(roomBytes)
	}
	result.strongKeyForEncryption = strongKeyForEncryption
	return
}

// sendAdmission answers the client's room request.
func (h handshakeResult) sendAdmission(c *comm.Comm, payload string) error {
	if h.fast || h.plain {
		return c.Send([]byte(payload))
	}
	encrypted, err := crypt.Encrypt([]byte(payload), h.strongKeyForEncryption)
	if err != nil {
		return err
	}
	return c.Send(encrypted)
}

func (s *server) clientCommunication(c *comm.Comm, handshake handshakeResult) (room string, err error) {
	room = handshake.room
	sendAdmission := func(payload string) error { return handshake.sendAdmission(c, payload) }
	if s.admissionLimits == nil {
		s.admissionLimits = newAdmissionLimiter(s.sourceJoinLimit, s.roomJoinLimit, s.joinLimitWindow)
	}
	var allowed bool
	var reason string
	connection := quicConnection(c.Connection())
	if handshake.fast || s.controlRooms.isDataStream(connection, room) {
		allowed, reason = s.admissionLimits.allowRoomWithReason(room)
	} else {
		allowed, reason = s.admissionLimits.allowWithReason(canonicalSource(c.Connection().RemoteAddr()), room)
		if allowed {
			s.controlRooms.joined(connection, room)
		}
	}
	if !allowed {
		s.reportRelayEvent(reason)
		err = sendAdmission("rate limited")
		if err != nil {
			return room, err
		}
		return room, ErrAdmissionLimited
	}

	admission := s.admitToRoom(room, c)
	if admission.evicted {
		s.reportRelayEvent("relay-room-evicted")
		log.Debug("evicting oldest waiting room at capacity")
		if admission.evictedConnection != nil {
			admission.evictedConnection.Close()
		}
	}

	// create the room if it is new
	if admission.created {
		// tell the client that they got the room

		err = sendAdmission("ok")
		// Publishing the room lets the second peer join before this write
		// completes. It must wait for this result before starting the pipe.
		admission.firstConfirmation <- err
		if err != nil {
			log.Error(err)
			s.deleteRoom(room)
			return
		}
		log.Debug("room has first peer")
		return
	}
	if admission.full {
		err = sendAdmission("room full")
		if err != nil {
			log.Error(err)
			return
		}
		return
	}
	log.Debug("room has second peer")
	otherConnection := admission.otherConnection

	// Confirm admission before exposing the second peer to frames that the
	// waiting peer may already have buffered. Starting the pipe first can race
	// an application frame ahead of this encrypted confirmation, causing the
	// second client to interpret that frame as a relay response.
	err = sendAdmission("ok")
	if err != nil {
		s.deleteRoom(room)
		return
	}
	select {
	case err = <-admission.firstConfirmation:
		if err != nil {
			return room, err
		}
	case <-s.stop.ctx.Done():
		s.deleteRoom(room)
		return room, s.stop.ctx.Err()
	}
	if s.roomPaired != nil {
		s.roomPaired()
	}

	// Both peers have completed relay admission; staple their connections.
	var wg sync.WaitGroup
	wg.Add(1)

	// start piping
	go func(com1, com2 *comm.Comm, wg *sync.WaitGroup) {
		log.Debug("starting pipes")
		pipeWithProtocol(com1.Connection(), com2.Connection(), s.roomProtocol)
		wg.Done()
		log.Debug("done piping")
	}(otherConnection, c, &wg)
	wg.Wait()

	// delete room
	s.deleteRoom(room)
	return
}

func (s *server) deleteRoom(room string) {
	s.rooms.Lock()
	defer s.rooms.Unlock()
	roomData, ok := s.rooms.rooms[room]
	if !ok {
		return
	}
	log.Debug("deleting room")
	if roomData.first != nil {
		roomData.first.Close()
	}
	if roomData.second != nil {
		roomData.second.Close()
	}
	delete(s.rooms.rooms, room)
}

const relayProtocolMessageLimit = 64 * 1024

type firstFrameObserver struct {
	buffer   []byte
	expected int
	done     bool
	onFrame  func([]byte)
}

func (o *firstFrameObserver) Write(p []byte) (int, error) {
	written := len(p)
	if o.done || len(p) == 0 {
		return written, nil
	}

	for len(p) > 0 && !o.done {
		if o.expected == 0 {
			needed := min(8-len(o.buffer), len(p))
			o.buffer = append(o.buffer, p[:needed]...)
			p = p[needed:]
			if len(o.buffer) < 8 {
				continue
			}
			if !bytes.Equal(o.buffer[:4], comm.MAGIC_BYTES) {
				o.done = true
				break
			}
			bodySize := binary.LittleEndian.Uint32(o.buffer[4:8])
			if bodySize > relayProtocolMessageLimit {
				o.done = true
				break
			}
			o.expected = 8 + int(bodySize)
		}

		needed := min(o.expected-len(o.buffer), len(p))
		o.buffer = append(o.buffer, p[:needed]...)
		p = p[needed:]
		if len(o.buffer) == o.expected {
			o.done = true
			if o.onFrame != nil {
				o.onFrame(o.buffer[8:])
			}
		}
	}
	return written, nil
}

func observedRoomProtocol(payload []byte) (RoomProtocol, bool) {
	m, err := message.DecodeWithLimit(nil, payload, relayProtocolMessageLimit)
	if err != nil || m.Type != message.TypePAKE ||
		!slices.Contains(m.Features, message.FeatureSSHRendezvous) {
		return "", false
	}
	return RoomProtocolSSH, true
}

func copyWithProtocolObservation(dst io.Writer, src net.Conn, onFrame func([]byte)) error {
	observer := &firstFrameObserver{onFrame: onFrame}
	buffer := make([]byte, 32*1024)
	for !observer.done {
		n, readErr := src.Read(buffer)
		if n > 0 {
			_, _ = observer.Write(buffer[:n])
			remaining := buffer[:n]
			for len(remaining) > 0 {
				written, writeErr := dst.Write(remaining)
				if writeErr != nil {
					return writeErr
				}
				if written == 0 {
					return io.ErrShortWrite
				}
				remaining = remaining[written:]
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
	// Copy the rest of the stream with the relay's bounded buffer.
	return relayCopy(dst, src)
}

// relayTap, when set, wraps the writer of each direction of a relayed stream
// pair. Only the AC-7 security tests set it (export_test.go), to observe or
// alter the bytes the relay forwards; it is nil in production.
var relayTap atomic.Pointer[func(io.Writer) io.Writer]

func pipeWithProtocol(conn1 net.Conn, conn2 net.Conn, callback func(RoomProtocol)) {
	copyDone := make(chan error, 2)
	var reportOnce sync.Once
	copyDirection := func(dst, src net.Conn) {
		var w io.Writer = dst
		if tap := relayTap.Load(); tap != nil {
			w = (*tap)(dst)
		}
		var err error
		if callback == nil {
			err = relayCopy(w, src)
		} else {
			err = copyWithProtocolObservation(w, src, func(payload []byte) {
				protocol, ok := observedRoomProtocol(payload)
				if ok {
					reportOnce.Do(func() { callback(protocol) })
				}
			})
		}
		copyDone <- err
	}
	go copyDirection(conn2, conn1)
	go copyDirection(conn1, conn2)
	err := <-copyDone
	if err != nil && !errors.Is(err, net.ErrClosed) {
		log.Debugf("relay pipe closed: %v", err)
	}
	// A stream that ended with an error (reset by its peer, connection
	// closed, idle timeout) aborts the paired stream with the same
	// application error code, so the other peer learns why promptly.
	// A clean FIN is forwarded as FIN when the room is deleted.
	if code, abort := quictransport.CodeFromError(err); abort {
		abortStream(conn1, code)
		abortStream(conn2, code)
	}
}

// relayCopyBufferSize bounds the memory the relay uses per copy direction.
const relayCopyBufferSize = 64 * 1024

var relayCopyBuffers = sync.Pool{New: func() any {
	buffer := make([]byte, relayCopyBufferSize)
	return &buffer
}}

func relayCopy(dst io.Writer, src net.Conn) error {
	buffer := relayCopyBuffers.Get().(*[]byte)
	defer relayCopyBuffers.Put(buffer)
	_, err := io.CopyBuffer(dst, struct{ io.Reader }{src}, *buffer)
	return err
}

type codeCloser interface {
	CloseWithError(quictransport.Code)
}

type gracefulCodeCloser interface {
	CloseGracefully(quictransport.Code)
}

func abortStream(conn net.Conn, code quictransport.Code) {
	if closer, ok := conn.(codeCloser); ok {
		closer.CloseWithError(code)
		return
	}
	_ = conn.Close()
}

// closeStreamWithCode sends what is already queued, then FIN, and stops the
// peer from sending more with STOP_SENDING carrying code.
func closeStreamWithCode(conn net.Conn, code quictransport.Code) {
	if closer, ok := conn.(gracefulCodeCloser); ok {
		closer.CloseGracefully(code)
		return
	}
	_ = conn.Close()
}

func PingServer(address string) (err error) {
	_, err = MeasureServerLatency(address, 300*time.Millisecond)
	return err
}

// MeasureServerLatency performs a complete croc ping/pong exchange within one
// overall deadline and returns its elapsed duration.
func MeasureServerLatency(address string, timeout time.Duration) (duration time.Duration, err error) {
	return MeasureServerLatencyContext(context.Background(), address, timeout)
}

// MeasureServerLatencyContext performs one relay probe and closes its
// connection promptly when the caller cancels the probe race.
func MeasureServerLatencyContext(ctx context.Context, address string, timeout time.Duration) (duration time.Duration, err error) {
	log.Debugf("pinging %s", address)
	started := time.Now()
	c, err := comm.NewConnectionContext(ctx, address, timeout)
	if err != nil {
		log.Debug(err)
		return 0, err
	}
	defer c.Close()
	stopCancel := context.AfterFunc(ctx, func() { c.Close() })
	defer stopCancel()
	deadline := started.Add(timeout)
	if err = c.Connection().SetDeadline(deadline); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}
		return 0, err
	}
	err = c.Send([]byte("ping"))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}
		log.Debug(err)
		return
	}
	b, err := c.ReceiveWithDeadline(deadline)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return 0, ctxErr
		}
		log.Debug(err)
		return
	}
	if bytes.Equal(b, []byte("pong")) {
		return time.Since(started), nil
	}
	return 0, fmt.Errorf("no pong")
}

// ConnectToTCPServer will initiate a new connection
// to the specified address, room with optional time limit
func ConnectToTCPServer(address, password, room string, timelimit ...time.Duration) (c *comm.Comm, banner string, ipaddr string, err error) {
	c, banner, ipaddr, _, err = ConnectToTCPServerControl(address, password, room, timelimit...)
	return
}

// ConnectToTCPServerControl joins a control room and returns an optional fast
// data-admission capability advertised by an upgraded relay.
func ConnectToTCPServerControl(address, password, room string, timelimit ...time.Duration) (c *comm.Comm, banner string, ipaddr string, capability string, err error) {
	return ConnectToTCPServerControlContext(context.Background(), address, password, room, timelimit...)
}

// ConnectToTCPServerControlContext joins a control room and closes the
// connection if the caller cancels during dialing or relay authentication.
func ConnectToTCPServerControlContext(ctx context.Context, address, password, room string, timelimit ...time.Duration) (c *comm.Comm, banner string, ipaddr string, capability string, err error) {
	c, banner, ipaddr, capability, _, err = connectControl(ctx, address, password, room, nil, timelimit...)
	return
}

// ConnectToTCPServerEarlyData enters a room like
// ConnectToTCPServerControlContext and writes data, unframed, right behind a
// direct admission request, which saves waiting a round trip for the relay's
// answer. earlySent is false when the relay uses the PAKE handshake; the caller
// then writes data itself.
func ConnectToTCPServerEarlyData(ctx context.Context, address, password, room string, data []byte, timelimit ...time.Duration) (c *comm.Comm, earlySent bool, err error) {
	c, _, _, _, earlySent, err = connectControl(ctx, address, password, room, data, timelimit...)
	return
}

func connectControl(ctx context.Context, address, password, room string, data []byte, timelimit ...time.Duration) (c *comm.Comm, banner string, ipaddr string, capability string, earlySent bool, err error) {
	defer func() { err = redact.Error(err, password, room) }()
	c, err = comm.NewConnectionContext(ctx, address, timelimit...)
	if err != nil {
		log.Debug(err)
		return
	}
	stopClose := context.AfterFunc(ctx, c.Close)
	defer func() { stopClose() }()
	if useDirectAdmission(c) {
		var early func() error
		if len(data) > 0 {
			early = func() error {
				_, writeErr := c.Connection().Write(data)
				return writeErr
			}
		}
		banner, ipaddr, capability, earlySent, err = handshakeDirect(c, password, room, early)
	} else {
		banner, ipaddr, capability, err = HandshakeTCPServerLegacy(c, password, room)
	}
	if errors.Is(err, ErrDirectAdmissionUnsupported) && ctx.Err() == nil {
		// An older relay: once more with the PAKE handshake.
		earlySent = false
		stopClose()
		c.Close()
		if c, err = comm.NewConnectionContext(ctx, address, timelimit...); err != nil {
			log.Debug(err)
			return nil, "", "", "", false, err
		}
		stopClose = context.AfterFunc(ctx, c.Close)
		banner, ipaddr, capability, err = HandshakeTCPServerLegacy(c, password, room)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = ctxErr
	}
	if err != nil {
		c.Close()
		c = nil
		log.Debug(err)
	}
	return
}

// ConnectToTCPServerWithCapability uses the optional upgraded-relay fast path
// and transparently reconnects with the legacy PAKE handshake on rejection.
func ConnectToTCPServerWithCapability(address, password, room, capability string, timelimit ...time.Duration) (c *comm.Comm, banner string, ipaddr string, fast bool, err error) {
	return ConnectToTCPServerWithCapabilityContext(context.Background(), address, password, room, capability, timelimit...)
}

// ConnectToTCPServerWithCapabilityContext is
// ConnectToTCPServerWithCapability with cancellation support.
func ConnectToTCPServerWithCapabilityContext(ctx context.Context, address, password, room, capability string, timelimit ...time.Duration) (c *comm.Comm, banner string, ipaddr string, fast bool, err error) {
	defer func() { err = redact.Error(err, password, room, capability) }()
	if capability != "" {
		timeout := 30 * time.Second
		if len(timelimit) > 0 {
			timeout = timelimit[0]
		}
		c, err = comm.NewConnectionContext(ctx, address, timeout)
		if err == nil {
			stopClose := context.AfterFunc(ctx, c.Close)
			defer stopClose()
			var request []byte
			request, err = encodeFastAdmissionRequest(capability, room)
			if err == nil {
				err = c.Send(request)
			}
			if err == nil {
				var confirmation []byte
				confirmation, err = c.Receive()
				if err == nil && bytes.Equal(confirmation, []byte("ok")) {
					if !stopClose() || ctx.Err() != nil {
						c.Close()
						return nil, "", "", false, ctx.Err()
					}
					return c, "", "", true, nil
				}
				if err == nil && bytes.Equal(confirmation, []byte("rate limited")) {
					c.Close()
					return nil, "", "", false, ErrAdmissionLimited
				}
				if err == nil && bytes.Equal(confirmation, []byte("room full")) {
					c.Close()
					return nil, "", "", false, errors.New("relay room full")
				}
			}
			stopClose()
			c.Close()
		}
		log.Debug("fast relay admission unavailable; retrying legacy handshake")
	}
	c, banner, ipaddr, _, err = ConnectToTCPServerControlContext(ctx, address, password, room, timelimit...)
	return c, banner, ipaddr, false, err
}

// HandshakeTCPServer authenticates and joins a room over an already-open TCP
// connection. Keeping raw dialing separate lets callers race address families
// without admitting the same client to a relay room more than once.
func HandshakeTCPServer(c *comm.Comm, password, room string) (banner string, ipaddr string, err error) {
	banner, ipaddr, _, err = HandshakeTCPServerCapability(c, password, room)
	return
}

// HandshakeTCPServerCapability is HandshakeTCPServer plus the optional opaque
// data-port capability advertised by an upgraded relay.
func HandshakeTCPServerCapability(c *comm.Comm, password, room string) (banner string, ipaddr string, capability string, err error) {
	banner, ipaddr, capability, _, err = HandshakeTCPServerEarly(c, password, room, nil)
	return
}

// HandshakeTCPServerEarly is HandshakeTCPServerCapability for a client that
// already has frames for the peer in the room: with direct admission they are
// sent in the same flight as the request, which saves a round trip to the
// relay. earlySent is false when the relay uses the PAKE handshake; the caller
// then sends them itself once it is admitted.
func HandshakeTCPServerEarly(c *comm.Comm, password, room string, early [][]byte) (banner string, ipaddr string, capability string, earlySent bool, err error) {
	if useDirectAdmission(c) {
		defer func() { err = redact.Error(err, password, room) }()
		return handshakeDirect(c, password, room, sendFrames(c, early))
	}
	banner, ipaddr, capability, err = HandshakeTCPServerLegacy(c, password, room)
	return banner, ipaddr, capability, false, err
}

// HandshakeTCPServerLegacy runs croc v11's handshake: a PAKE with the relay,
// then the password and the room encrypted with its key. Callers use it on a
// new connection when HandshakeTCPServerCapability reports
// ErrDirectAdmissionUnsupported, i.e. an older croc-quic relay.
func HandshakeTCPServerLegacy(c *comm.Comm, password, room string) (banner string, ipaddr string, capability string, err error) {
	defer func() { err = redact.Error(err, password, room) }()

	// get PAKE connection with server to establish strong key to transfer info
	A, err := pake.InitCurve(weakKey, 0, "siec")
	if err != nil {
		log.Debug(err)
		return
	}
	err = c.Send(A.Bytes())
	if err != nil {
		log.Debug(err)
		return
	}
	Bbytes, err := c.Receive()
	if err != nil {
		log.Debug(err)
		return
	}
	err = A.Update(Bbytes)
	if err != nil {
		log.Debug(err)
		return
	}
	strongKey, err := A.SessionKey()
	if err != nil {
		log.Debug(err)
		return
	}
	strongKeyForEncryption, salt, err := crypt.New(strongKey, nil)
	if err != nil {
		log.Debug(err)
		return
	}
	// send salt
	err = c.Send(salt)
	if err != nil {
		log.Debug(err)
		return
	}

	log.Debug("sending encrypted relay authentication")
	bSend, err := crypt.Encrypt([]byte(password), strongKeyForEncryption)
	if err != nil {
		log.Debug(err)
		return
	}
	err = c.Send(bSend)
	if err != nil {
		log.Debug(err)
		return
	}

	// The room identifier uses the same relay-session key as the password, so
	// there is no need to wait for the authentication banner before sending it.
	// Existing relays read the frames in their original order and simply find
	// this one already buffered after password verification. This pipelines the
	// last admission flight without changing the wire format.
	log.Debug("sending encrypted room identifier")
	bRoom, err := crypt.Encrypt([]byte(room), strongKeyForEncryption)
	if err != nil {
		log.Debug(err)
		return
	}
	err = c.Send(bRoom)
	if err != nil {
		log.Debug(err)
		return
	}

	log.Debug("waiting for first ok")
	enc, err := c.Receive()
	if err != nil {
		log.Debug(err)
		return
	}
	data, err := crypt.Decrypt(enc, strongKeyForEncryption)
	if err != nil {
		log.Debug(err)
		return
	}
	if !strings.Contains(string(data), "|||") {
		if bytes.Equal(data, []byte("bad password")) {
			err = fmt.Errorf("bad password")
		} else {
			err = fmt.Errorf("invalid relay response")
		}
		log.Debug(err)
		return
	}
	parts := strings.Split(string(data), "|||")
	banner = parts[0]
	ipaddr = parts[1]
	if len(parts) > 2 {
		capability = parts[2]
	}
	log.Debug("waiting for room confirmation")
	enc, err = c.Receive()
	if err != nil {
		log.Debug(err)
		return
	}
	data, err = crypt.Decrypt(enc, strongKeyForEncryption)
	if err != nil {
		log.Debug(err)
		return
	}
	if !bytes.Equal(data, []byte("ok")) {
		if bytes.Equal(data, []byte("rate limited")) {
			err = ErrAdmissionLimited
		} else {
			err = fmt.Errorf("relay admission rejected")
		}
		log.Debug(err)
		return
	}
	log.Debug("all set")
	return
}
