package croc

import (
	"bytes"
	"cmp"
	"context"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/denisbrodbeck/machineid"
	ignore "github.com/sabhiram/go-gitignore"
	log "github.com/schollz/croc/v11/src/logger"
	"github.com/schollz/pake/v3"
	"github.com/schollz/progressbar/v3"
	"github.com/skip2/go-qrcode"
	"golang.org/x/time/rate"

	"github.com/schollz/croc/v11/src/benchtiming"
	"github.com/schollz/croc/v11/src/bundle"
	"github.com/schollz/croc/v11/src/codephrase"
	"github.com/schollz/croc/v11/src/comm"
	"github.com/schollz/croc/v11/src/compress"
	"github.com/schollz/croc/v11/src/crypt"
	"github.com/schollz/croc/v11/src/message"
	"github.com/schollz/croc/v11/src/models"
	"github.com/schollz/croc/v11/src/pakekey"
	"github.com/schollz/croc/v11/src/quictransport"
	"github.com/schollz/croc/v11/src/receivefs"
	"github.com/schollz/croc/v11/src/redact"
	"github.com/schollz/croc/v11/src/tailcattransport"
	"github.com/schollz/croc/v11/src/tcp"
	"github.com/schollz/croc/v11/src/termui"
	"github.com/schollz/croc/v11/src/utils"
)

var (
	ipRequest            = []byte("ips?")
	handshakeRequest     = []byte("handshake")
	errLocalProbeExpired = errors.New("local probe exceeded discovery budget")
)

func encryptLocalProbePayload(key, plaintext []byte) ([]byte, error) {
	if len(key) == 0 {
		return nil, errors.New("local probe channel is not authenticated")
	}
	return crypt.Encrypt(plaintext, key)
}

func decryptLocalProbePayload(key, ciphertext []byte) ([]byte, error) {
	if len(key) == 0 {
		return nil, errors.New("local probe channel is not authenticated")
	}
	return crypt.Decrypt(ciphertext, key)
}

const (
	ReconnectVersion                   = 1
	maxReconnectAttempts               = 10
	reconnectCandidateHandshakeTimeout = 2 * time.Second
	maxDecompressedChunkSize           = models.TCP_BUFFER_SIZE/2 + 8
	// relayCapabilityLifetime is a little less than the relay's own limit
	// (30 s). Offering an expired capability costs a round trip.
	relayCapabilityLifetime = 25 * time.Second
)

func init() {
	log.SetLevel("debug")
	log.SetOutput(termui.LoggerOutput(os.Stdout))
}

// Debug toggles debug mode
func Debug(debug bool) {
	if debug {
		log.SetLevel("debug")
	} else {
		log.SetLevel("warn")
	}
}

// Options specifies user specific options
type Options struct {
	IsSender      bool
	SharedSecret  string
	RoomName      string
	Debug         bool
	RelayAddress  string
	RelayAddress6 string
	PublicRelay   bool
	// RelayCandidates is receiver-only compatibility lookup for unhinted codes.
	RelayCandidates   []string `json:"-"`
	RelayPorts        []string
	RelayPassword     string
	WebOrigin         string `json:"-"`
	Stdout            bool
	NoPrompt          bool
	NoMultiplexing    bool
	DisableLocal      bool
	OnlyLocal         bool
	IgnoreStdin       bool
	Ask               bool
	Confirm           bool
	SendingText       bool
	NoCompress        bool
	IP                string
	Overwrite         bool
	Rename            bool
	Curve             string
	PAKE              pakekey.Mode `json:",omitempty"`
	HashAlgorithm     string
	ThrottleUpload    string
	ZipFolder         bool
	TestFlag          bool
	GitIgnore         bool
	MulticastAddress  string
	ShowQrCode        bool
	Exclude           []string
	ExcludeFile       []string
	Quiet             bool
	DisableClipboard  bool
	ExtendedClipboard bool
	NoUpdateCheck     bool
	Transport         TransportMode `json:",omitempty"`

	// Streams is the number of QUIC data streams a sender opens through the
	// relay (1..quictransport.MaxStreams; 0 selects the default of 4). The
	// receiver follows the sender's value, which the sender announces in its
	// PAKE features.
	Streams int `json:",omitempty"`
	// ChunkSize is the size in bytes of the file chunks a sender reads,
	// encrypts and frames (MinChunkSize..MaxChunkSize; 0 selects croc v11's
	// 32 KiB). The receiver follows the sender's announced value. Experiment
	// E6 varies it.
	ChunkSize int `json:",omitempty"`
	// ConnPerStream opens every stream on its own QUIC connection instead
	// of sharing one connection per relay. It exists only for experiment E5
	// (N connections x 1 stream) and is not a normal operating mode.
	ConnPerStream bool `json:"-"`
	// RelayCACert is a PEM CA bundle that replaces the system roots when the
	// relay's TLS certificate is verified.
	RelayCACert string `json:",omitempty"`
	// RelayCertSHA256 pins the relay certificate: a comma-separated list of
	// SHA-256 fingerprints, as printed by `croc relay`.
	RelayCertSHA256 string `json:",omitempty"`
	// QlogDir writes a qlog trace of each QUIC connection (debugging only).
	QlogDir string `json:"-"`
	// TLSKeyLogFile writes TLS secrets for Wireshark (debugging only).
	TLSKeyLogFile string `json:"-"`

	// ahead is the connection that ConnectAhead has started.
	ahead *relayAhead

	// OutDir is the folder a receive writes into; empty means the working
	// directory. Receive opens it once and resolves every receive read and
	// write against that handle, so it never changes the process working
	// directory and a folder later moved into its place is not used.
	OutDir string `json:"-"`

	// VerifySAS asks a human to compare this session's two words. Required
	// whenever either peer enables Confirm. Missing callbacks and errors refuse;
	// callbacks must return when ctx ends. File consent cannot approve SAS.
	VerifySAS func(ctx context.Context, challenge SASChallenge) (bool, error) `json:"-"`

	// Prompt, when set, answers croc's yes/no questions instead of reading
	// stdin. It runs on a croc goroutine and must return when ctx ends. An
	// error other than ctx's counts as no.
	Prompt func(ctx context.Context, q Question) (bool, error) `json:"-"`
}

// TransportMode controls how a sender selects the file-data connection after
// the PAKE-authenticated control channel is established. Receivers must use
// TransportAuto and follow the sender's negotiated selection.
type TransportMode string

const (
	TransportAuto  TransportMode = "auto"
	TransportDERP  TransportMode = "derp"
	TransportRelay TransportMode = "relay"
)

// ParseTransportMode validates and normalizes a transport name. An empty value
// is the API-compatible spelling of the default auto mode.
func ParseTransportMode(value string) (TransportMode, error) {
	mode := TransportMode(strings.ToLower(strings.TrimSpace(value)))
	if mode == "" {
		mode = TransportAuto
	}
	switch mode {
	case TransportAuto, TransportDERP, TransportRelay:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid transport %q (choose auto, derp, or relay)", value)
	}
}

func resolveTransportMode(mode TransportMode, tailcatAvailable bool) (effective TransportMode, downgraded bool) {
	if mode == TransportDERP && !tailcatAvailable {
		return TransportRelay, true
	}
	return mode, false
}

// ResolveTransportMode validates a transport name and resolves it against the
// capabilities compiled into this binary. Relay-only builds downgrade strict
// Tailcat requests to the croc relay and report that choice to the caller.
func ResolveTransportMode(value string) (effective TransportMode, downgraded bool, err error) {
	mode, err := ParseTransportMode(value)
	if err != nil {
		return "", false, err
	}
	effective, downgraded = resolveTransportMode(mode, tailcattransport.Available())
	return effective, downgraded, nil
}

type SimpleMessage struct {
	Bytes   []byte
	Bytes2  []byte
	Kind    string
	Version int
	Curve   string
}

// Client holds the state of the croc transfer
type Client struct {
	receiveChoices                  map[int]bool
	warnedSymlinks                  map[symlinkIdentity]struct{}
	warningOutput                   io.Writer
	bundleCommitted                 map[string]FileInfo
	bundles                         bundleClientState
	Options                         Options
	Pake                            *pake.Pake
	Key                             []byte
	ExternalIP, ExternalIPConnected string
	startup                         startupTiming

	// steps involved in forming relationship
	lifecycleMu               sync.RWMutex
	Step1ChannelSecured       bool
	Step2FileInfoTransferred  bool
	Step3RecipientRequestFile bool
	Step4FileTransferred      bool
	Step5CloseChannels        bool
	SuccessfulTransfer        bool

	// send / receive information of all files
	FilesToTransfer           []FileInfo
	EmptyFoldersToTransfer    []FileInfo
	TotalNumberOfContents     int
	TotalNumberFolders        int
	FilesToTransferCurrentNum int
	FilesHasFinished          map[int]struct{}
	TotalFilesIgnored         int

	// send / receive information of current file
	CurrentFile            *os.File
	CurrentFileChunkRanges []int64
	CurrentFileChunkCount  int
	CurrentFileIsClosed    bool
	LastFolder             string

	TotalSent              int64
	TotalChunksTransferred int
	limiter                *rate.Limiter
	dataAEAD               cipher.AEAD

	// tcp connections
	connectionsMu           sync.RWMutex
	conn                    []*comm.Comm
	baseRoomName            string
	pakePassphrase          string
	pakeInitiator           []byte
	pakeResponder           []byte
	pakeCurve               string
	pakeKeys                pakekey.Keys
	pakeConfirmationPending bool
	activePAKE              pakekey.Mode
	pakeUpgradeBinding      string
	pakeUpgradeRequested    bool
	pqInitiator             *pakekey.PQInitiator
	pqResponder             *pakekey.PQResponder
	pqEarly                 *earlyPQ
	// peerPakeStarted: Receive already sent the first PAKE message, with the
	// relay admission (startPeerPake).
	peerPakeStarted          bool
	peerSAS                  bool
	sasVerified              bool
	sasPending               bool
	nextReconnectRoom        string
	relayControlAddress      string
	relayCapability          string
	localIPsOnce             sync.Once
	localIPs                 []string
	relayCapabilityExpires   time.Time
	relayControlPeerToPeer   bool
	reconnectRelayAddresses  []string
	reconnectRelayMu         sync.Mutex
	reconnectVersion         int
	peerReconnectVersion     int
	peerPerFileCompression   bool
	peerInlineMetadata       bool
	peerProgressiveHash      bool
	peerChunkedFileInfo      bool
	peerStagedTransport      bool
	peerImplicitTailcatReady bool
	// pipelineAllowed: this client offers the transfer pipeline (pipeline.go);
	// peerPipeline: so does the peer.
	pipelineAllowed            bool
	peerPipeline               bool
	incomingFileManifest       *incomingFileManifest
	tailcat                    tailcatClientState
	transportSelectionReceived bool
	selectedDataTransport      atomic.Int32
	senderRouteReady           chan struct{}
	// filesListed is closed once the file list lacks nothing but hashes, and
	// filesReady once these are there too, or could not be had.
	filesListed          chan struct{}
	filesListedOnce      sync.Once
	filesReady           chan struct{}
	filesReadyErr        error
	filesReadyOnce       sync.Once
	preparation          filePreparation
	listLacksHashes      atomic.Bool
	senderRouteReadyOnce sync.Once
	externalIPReady      chan struct{}
	externalIPReadyOnce  sync.Once
	transferStarted      atomic.Bool
	// quic owns this client's QUIC connection to the relay: every control and
	// data stream of the transfer is opened on it.
	quic *quictransport.Dialer
	// peerDataStreams is the data stream count announced by the sender.
	peerDataStreams int
	// peerChunkSize is the chunk size announced by the sender.
	peerChunkSize int

	barMu              sync.RWMutex
	bar                *progressbar.ProgressBar
	progressDisplay    *transferProgressDisplay
	longestFilename    int
	firstSend          bool
	receiveStatusWidth int

	mutex                    *sync.Mutex
	receiveMutex             *sync.Mutex
	receiveRootMu            sync.Mutex
	receiveRoot              *receivefs.Root
	fread                    *os.File
	numfinished              int
	quit                     chan bool
	finishedNum              int
	numberOfTransferredFiles int
	numberOfUnchangedFiles   int
	// filesWrittenByReceiver tracks destination indexes this session opened
	// or created. --stdout cleanup must not remove a skipped or unchanged file:
	// FilesToTransferCurrentNum stays at zero when nothing was written.
	filesWrittenByReceiver map[int]struct{}
	// partialFiles are the files that an interrupted attempt left incomplete.
	partialFiles map[string]*partialFile
	// overwriteAccepted are the files that the user has agreed to overwrite, and
	// printed those that have gone to the standard output, by partialKey.
	overwriteAccepted        map[string]bool
	printed                  map[string]bool
	preparedHashAlgorithm    string
	sourceSnapshots          []os.FileInfo
	remainingPreparationOnce sync.Once
	preparationErr           atomic.Value
	exactHashMu              sync.Mutex
	exactHashPending         int
	exactHashLocal           []byte
	exactHashResults         map[int]bool
	senderDataMu             sync.Mutex
	senderChunkQueue         *requestedChunkQueue
	senderDataAttempt        *transferAttemptState
	senderDataFile           *os.File
	senderDataWorkers        map[*comm.Comm]struct{}
	senderWorkerSequence     int
	relayStandbyMu           sync.Mutex
	relayStandbyReady        bool
	stagedRelayDelayOverride time.Duration
	stagedSelectionOverride  time.Duration
	relayDataOpen            func(*transferAttemptState, []int, bool) error

	// ctx.go for graceful shutdown
	*stop
}

// Chunk contains information about the
// needed bytes
type Chunk struct {
	Bytes    []byte `json:"b,omitempty"`
	Location int64  `json:"l,omitempty"`
}

// FileInfo registers the information about the file
type FileInfo struct {
	Name         string      `json:"n,omitempty"`
	FolderRemote string      `json:"fr,omitempty"`
	FolderSource string      `json:"fs,omitempty"`
	Hash         []byte      `json:"h,omitempty"`
	Size         int64       `json:"s,omitempty"`
	ModTime      time.Time   `json:"m,omitzero"`
	IsCompressed bool        `json:"c"`
	IsEncrypted  bool        `json:"e,omitempty"`
	Symlink      string      `json:"sy,omitempty"`
	Mode         os.FileMode `json:"md,omitempty"`
	TempFile     bool        `json:"tf,omitempty"`
	IsIgnored    bool        `json:"ig,omitempty"`
	Prepared     bool        `json:"p,omitempty"`

	// declined is set on the receiver when the user refuses to overwrite
	// or resume the file, so nothing was written for it.
	declined bool
	// skipReason is receiver-local; manifest indexes remain unchanged.
	skipReason error
}

// RemoteFileRequest requests specific bytes
type RemoteFileRequest struct {
	CurrentFileChunkRanges    []int64
	FilesToTransferCurrentNum int
	MachineID                 string
	ExternalIP                string `json:",omitempty"`
	ReconnectVersion          int
	Features                  []string `json:",omitempty"`
}

// SenderInfo lists the files to be transferred
type SenderInfo struct {
	BundleLimits           *bundle.Limits `json:",omitempty"`
	FilesToTransfer        []FileInfo
	EmptyFoldersToTransfer []FileInfo
	TotalNumberFolders     int
	MachineID              string
	ExternalIP             string `json:",omitempty"`
	Ask                    bool
	SendingText            bool
	NoCompress             bool
	HashAlgorithm          string
	ReconnectVersion       int
	NextReconnectRoom      string
	Features               []string `json:",omitempty"`
	// Early is the unit that the sender starts right behind this list.
	Early *dataUnit `json:",omitempty"`
}

const (
	perFileCompressionFeature   = "per-file-compression-v1"
	inlinePeerMetadataFeature   = "inline-peer-metadata-v1"
	progressiveFileHashFeature  = "progressive-file-hash-v1"
	stagedTransportFeature      = "staged-transport-v1"
	implicitTailcatReadyFeature = "implicit-tailcat-ready-v1"
	selectedTransportUnset      = 0
	selectedTransportRelay      = 2
	localProbeResponseTimeout   = 500 * time.Millisecond
	localProbeReadTimeout       = 5 * time.Second
	// Keep in sync with web/src/protocol/types.ts maxTextTransferBytes.
	maxTextTransferBytes = 1 << 20
)

// ErrRelayConnection marks a failure to establish a relay control or data
// connection. Callers may use it to invalidate cached relay selections without
// treating peer or transfer failures as relay availability failures.
var (
	ErrRelayConnection = errors.New("relay connection failed")
	// ErrDERPConnection is the compatibility sentinel for failures in the
	// Tailcat-backed data path selected by --transport derp.
	ErrDERPConnection = errors.New("DERP connection failed")
)

func supportsFeature(features []string, wanted string) bool {
	return slices.Contains(features, wanted)
}

// New establishes a new connection for transferring files between two instances.
func New(ops Options) (*Client, error) {
	return newClient(ops, defaultTailcatDataTransport())
}

func newClient(ops Options, transport tailcatDataTransport) (c *Client, err error) {
	defer func() { err = redact.Error(err, ops.SharedSecret) }()
	c = new(Client)
	c.warningOutput = os.Stderr
	c.startup.start()
	c.exactHashPending = -1
	c.exactHashResults = make(map[int]bool)
	if transport == nil {
		transport = defaultTailcatDataTransport()
	}
	c.tailcat.transport = transport
	c.FilesHasFinished = make(map[int]struct{})

	// setup basic info
	c.Options = ops
	c.Options.PAKE, err = pakekey.ParseMode(string(ops.PAKE))
	if err != nil {
		return nil, err
	}
	c.Options.Transport, err = ParseTransportMode(string(c.Options.Transport))
	if err != nil {
		return nil, err
	}
	if err = c.configureQUIC(); err != nil {
		return nil, err
	}
	c.Options.Transport, _ = resolveTransportMode(c.Options.Transport, c.dataTransport().Available())
	if !c.Options.IsSender && c.Options.Transport != TransportAuto {
		return nil, errors.New("transport selection is sender-only")
	}
	Debug(c.Options.Debug)
	if c.Options.Transport != TransportAuto && c.Options.OnlyLocal {
		return nil, errors.New("--transport cannot be combined with --local unless it is auto")
	}

	// redirect stderr to null if quiet mode is enabled
	if c.Options.Quiet {
		devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
		if err == nil {
			os.Stderr = devNull
		}
	}

	codeComponents, err := codephrase.Parse(c.Options.SharedSecret)
	if err != nil {
		return
	}
	c.Options.RoomName = codeComponents.RoomName
	c.pakePassphrase = codeComponents.PAKEPassphrase
	c.baseRoomName = c.Options.RoomName
	c.reconnectVersion = ReconnectVersion

	c.conn = make([]*comm.Comm, 16)
	c.filesReady = make(chan struct{})
	c.filesListed = make(chan struct{})
	c.pipelineAllowed = pipelineAllowed(c.Options)

	// initialize throttler
	if c.Options.ThrottleUpload != "" && c.Options.IsSender {
		var uploadLimit int64
		uploadLimit, err = parseUploadLimit(c.Options.ThrottleUpload)
		if err != nil {
			return nil, err
		}
		minBurstSize := max(int(uploadLimit), models.TCP_BUFFER_SIZE)
		c.limiter = rate.NewLimiter(rate.Limit(uploadLimit), minBurstSize)
		log.Debugf("Throttling Upload to %#v", c.limiter.Limit())
	}

	// initialize SPAKE2 for the recipient; PQ gets a fresh nonce per attempt.
	if !c.Options.IsSender && c.Options.PAKE != pakekey.ModePQ {
		c.Pake, err = pakekey.Init(
			[]byte(c.pakePassphrase),
			0,
			c.Options.Curve,
			pakekey.PurposeTransfer,
			c.Options.RoomName,
		)
	}
	if err != nil {
		return
	}

	c.mutex = &sync.Mutex{}
	c.receiveMutex = &sync.Mutex{}
	c.senderRouteReady = make(chan struct{})
	c.externalIPReady = make(chan struct{})
	c.stop = newStop(quictransport.WithDialer(context.Background(), c.quic))
	c.stop.hash = c.hashSourceFile
	return
}

func (c *Client) redactError(err error) error {
	return redact.Error(
		err,
		c.Options.SharedSecret,
		c.pakePassphrase,
		c.baseRoomName,
		c.Options.RoomName,
		c.nextReconnectRoom,
	)
}

type transferDisconnectError struct {
	err error
}

func (e transferDisconnectError) Error() string {
	return fmt.Sprintf("transfer disconnected: %v", e.err)
}

func (e transferDisconnectError) Unwrap() error {
	return e.err
}

type pakeHandshakeError struct {
	err error
}

// errPasswordMismatch is what the user sees when the PAKE fails, usually
// because the two sides typed different codes. croc-quic closes the QUIC
// connection with code 2 (authentication failed) for it (quicCodeForError).
var errPasswordMismatch = errors.New("password mismatch")

type incompatiblePakeVersionError struct {
	got int
}

type tailcatProtocolError struct {
	err error
}

func (e tailcatProtocolError) Error() string { return e.err.Error() }
func (e tailcatProtocolError) Unwrap() error { return e.err }

func (e incompatiblePakeVersionError) Error() string {
	return fmt.Sprintf(
		"peer uses unsupported PAKE protocol version %d; upgrade both croc clients",
		e.got,
	)
}

func (e pakeHandshakeError) Error() string {
	return fmt.Sprintf("pake not successful: %v", e.err)
}

func (e pakeHandshakeError) Unwrap() error {
	return e.err
}

type transferAttemptState struct {
	sas            sasAttemptState
	sasDecisions   chan sasDecision
	bundles        bundleAttemptState
	ctx            context.Context
	cancel         context.CancelCauseFunc
	bundleReceived chan *bundleReceiveUnit
	dataMu         sync.Mutex
	dataClosed     bool
	dataWorkers    sync.WaitGroup
	errc           chan error
	control        *comm.Comm
	// reader, if set, is the only reader of the control stream.
	reader  *controlReader
	once    sync.Once
	tailcat tailcatAttemptState
	// failStreams, if set, runs before report closes the control stream, so
	// that in croc-quic the close carries the error's code (D7), not a FIN.
	failStreams func(error)

	// Transfer pipeline (pipeline.go). sending or receiving is set when both
	// peers use it. secured is closed once the peer has proved that it knows
	// the code and dataAEAD is set; failures carries errors of this side to the
	// control loop (fail).
	sending   *sendPipeline
	receiving *receivePipeline
	secured   chan struct{}
	failures  chan error
}

func (a *transferAttemptState) report(err error) {
	if err == nil {
		return
	}
	a.once.Do(func() {
		if a.cancel != nil {
			a.cancel(err)
		}
		select {
		case a.errc <- err:
		default:
		}
		if a.control != nil {
			if a.failStreams != nil {
				a.failStreams(err)
			}
			a.control.Close()
		}
	})
}

func generateReconnectRoom() (string, error) {
	room := make([]byte, 32)
	if _, err := rand.Read(room); err != nil {
		return "", err
	}
	return hex.EncodeToString(room), nil
}

func reconnectBackoff(attempt int) time.Duration {
	if attempt <= 0 {
		return 0
	}
	delay := 100 * time.Millisecond
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= 5*time.Second {
			return 5 * time.Second
		}
	}
	return delay
}

func isTransferDisconnectError(err error) bool {
	if _, ok := errors.AsType[bundleCleanupError](err); ok {
		return false
	}
	var disconnect transferDisconnectError
	return err != nil && errors.As(err, &disconnect)
}

func normalizeRelayAddress(address string) string {
	if address == "" {
		return ""
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		// No port, e.g. "relay.example", "2001:db8::1" or "[2001:db8::1]".
		// Drop the brackets of a bare IPv6 literal so JoinHostPort does not
		// wrap it in a second pair.
		host = address
		if len(host) > 2 && host[0] == '[' && host[len(host)-1] == ']' {
			host = host[1 : len(host)-1]
		}
	}
	if port == "" {
		port = models.DEFAULT_PORT
	}
	return net.JoinHostPort(host, port)
}

func (c *Client) rememberReconnectRelayAddress(address string) {
	address = normalizeRelayAddress(address)
	if address == "" {
		return
	}
	c.reconnectRelayMu.Lock()
	defer c.reconnectRelayMu.Unlock()
	if slices.Contains(c.reconnectRelayAddresses, address) {
		return
	}
	c.reconnectRelayAddresses = append(c.reconnectRelayAddresses, address)
}

func (c *Client) setRelayControlRoute(address, capability string, peerToPeer bool) {
	address = normalizeRelayAddress(address)
	if address == "" {
		return
	}
	c.reconnectRelayMu.Lock()
	defer c.reconnectRelayMu.Unlock()
	c.relayControlAddress = address
	c.relayCapability = capability
	c.relayCapabilityExpires = time.Now().Add(relayCapabilityLifetime)
	c.relayControlPeerToPeer = peerToPeer
	c.Options.RelayAddress = address
	reconnectRelayAddresses := []string{address}
	for _, existing := range c.reconnectRelayAddresses {
		if existing != address {
			reconnectRelayAddresses = append(reconnectRelayAddresses, existing)
		}
	}
	c.reconnectRelayAddresses = reconnectRelayAddresses
}

func (c *Client) reconnectRelayCandidates() []string {
	c.reconnectRelayMu.Lock()
	defer c.reconnectRelayMu.Unlock()
	var candidates []string
	if c.relayControlAddress != "" {
		candidates = append(candidates, c.relayControlAddress)
	}
	for _, address := range c.reconnectRelayAddresses {
		seen := slices.Contains(candidates, address)
		if !seen {
			candidates = append(candidates, address)
		}
	}
	return candidates
}

func (c *Client) currentRelayControlRoute() (address, capability string) {
	c.reconnectRelayMu.Lock()
	defer c.reconnectRelayMu.Unlock()
	if time.Now().After(c.relayCapabilityExpires) {
		return c.relayControlAddress, ""
	}
	return c.relayControlAddress, c.relayCapability
}

func (c *Client) relayControlRouteIsPeerToPeer(address string) bool {
	address = normalizeRelayAddress(address)
	c.reconnectRelayMu.Lock()
	defer c.reconnectRelayMu.Unlock()
	return address != "" && address == c.relayControlAddress && c.relayControlPeerToPeer
}

func (c *Client) activeTransferStarted() bool {
	return c.transferStarted.Load()
}

func (c *Client) markTransferStarted() {
	c.transferStarted.Store(true)
}

func (c *Client) markSenderRouteReady() {
	c.senderRouteReadyOnce.Do(func() {
		close(c.senderRouteReady)
	})
}

func (c *Client) markExternalIPReady() {
	if c.externalIPReady == nil {
		return
	}
	c.externalIPReadyOnce.Do(func() {
		close(c.externalIPReady)
	})
}

func (c *Client) waitForExternalIP() {
	if c.externalIPReady != nil {
		<-c.externalIPReady
	}
}

func (c *Client) canRetryTransfer(err error, attempt int) bool {
	if err == nil || c.lifecycleSnapshot().Successful || c.sasPending {
		return false
	}
	if attempt >= maxReconnectAttempts {
		return false
	}
	if c.peerReconnectVersion < ReconnectVersion || c.reconnectVersion < ReconnectVersion {
		return false
	}
	if c.nextReconnectRoom == "" {
		return false
	}
	if ctxErr := c.ctxErr(); ctxErr != nil {
		return false
	}
	if _, ended := peerEndedTransfer(err); ended {
		return false
	}
	return isTransferDisconnectError(err)
}

func (c *Client) closeAttempt() {
	for _, conn := range c.connectionsSnapshot() {
		if conn != nil {
			conn.Close()
		}
	}
	c.closeTailcatBundle()
	c.receiveMutex.Lock()
	if c.CurrentFile != nil && !c.CurrentFileIsClosed {
		if err := c.CurrentFile.Close(); err != nil {
			log.Tracef("closing current receive file: %v", err)
		}
		c.CurrentFileIsClosed = true
	}
	c.receiveMutex.Unlock()
	c.senderDataMu.Lock()
	sendFile := c.senderDataFile
	c.senderDataMu.Unlock()
	if sendFile != nil {
		if err := sendFile.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			log.Tracef("closing current send file: %v", err)
		}
	}
}

func (c *Client) resetForReconnectAttempt(attempt int) error {
	log.Debugf("resetting transfer state for reconnect attempt %d", attempt)
	if c.nextReconnectRoom == "" {
		return transferDisconnectError{err: fmt.Errorf("missing reconnect room")}
	}
	c.Options.RoomName = c.nextReconnectRoom
	c.resetLifecycle()
	c.Key = nil
	c.dataAEAD = nil
	c.clearPQHandshake()
	c.activePAKE = ""
	c.pakeUpgradeBinding = ""
	c.pakeUpgradeRequested = false
	c.peerPakeStarted = false
	c.dropDataConnections()
	c.pakeInitiator = nil
	c.pakeResponder = nil
	c.pakeCurve = ""
	c.pakeKeys = pakekey.Keys{}
	c.pakeConfirmationPending = false
	c.peerSAS = false
	c.sasVerified = false
	c.sasPending = false
	c.peerPerFileCompression = false
	c.peerInlineMetadata = false
	c.peerProgressiveHash = false
	c.peerChunkedFileInfo = false
	c.peerStagedTransport = false
	c.peerImplicitTailcatReady = false
	c.peerPipeline = false
	c.retainCompletedReceiveIdentities()
	c.bundles = bundleClientState{}
	c.receiveChoices = nil
	c.clearIncomingFileManifest()
	c.tailcat.peerCapable = false
	c.tailcat.peerRequired = false
	c.tailcat.offerReceived = false
	c.transportSelectionReceived = false
	c.selectedDataTransport.Store(selectedTransportUnset)
	c.relayStandbyMu.Lock()
	c.relayStandbyReady = false
	c.relayStandbyMu.Unlock()
	c.tailcat.terminal.Store(false)
	c.CurrentFileChunkRanges = nil
	c.CurrentFileChunkCount = 0
	c.TotalSent = 0
	c.TotalChunksTransferred = 0
	c.numfinished = 0
	if !c.Options.IsSender && c.Options.PAKE != pakekey.ModePQ {
		pakeInstance, err := pakekey.Init(
			[]byte(c.pakePassphrase),
			0,
			c.Options.Curve,
			pakekey.PurposeTransfer,
			c.Options.RoomName,
		)
		if err != nil {
			return err
		}
		c.Pake = pakeInstance
	}
	return nil
}

func (c *Client) transferWithReconnect(connectAttempt func(attempt int) error) error {
	defer c.clearIncomingFileManifest()
	var lastErr error
	var lastDisconnectErr error
	for attempt := 0; attempt <= maxReconnectAttempts; attempt++ {
		if attempt > 0 {
			delay := reconnectBackoff(attempt)
			log.Debugf("reconnect attempt %d after %s", attempt, delay)
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-c.stop.ctx.Done():
				timer.Stop()
				return c.stop.ctx.Err()
			}
			if err := c.resetForReconnectAttempt(attempt); err != nil {
				return err
			}
		}
		if err := connectAttempt(attempt); err != nil {
			if attempt > 0 && lastDisconnectErr != nil {
				return fmt.Errorf("%w (reconnect attempt %d failed: %v)", lastDisconnectErr, attempt, err)
			}
			lastErr = err
		} else {
			lastErr = c.transfer()
		}
		if lastErr == nil {
			return nil
		}
		log.Debugf("transfer attempt %d failed: %v", attempt, c.redactError(lastErr))
		if code, ended := peerEndedTransfer(lastErr); ended {
			return fmt.Errorf("the peer ended the transfer (%s): %w", code, lastErr)
		}
		if attempt >= maxReconnectAttempts && isTransferDisconnectError(lastErr) {
			return fmt.Errorf("transfer disconnected after %d reconnect attempts: %w", maxReconnectAttempts, lastErr)
		}
		if !c.canRetryTransfer(lastErr, attempt) {
			return lastErr
		}
		role := "Receiver"
		if c.Options.IsSender {
			role = "Sender"
		}
		output, colorEnabled := termui.Output(os.Stderr)
		fmt.Fprintf(output, "\n%s detected a transfer interruption. %s\n", role, termui.Warning("Retrying securely...", colorEnabled))
		lastDisconnectErr = lastErr
		c.closeAttempt()
	}
	return fmt.Errorf("transfer disconnected after %d reconnect attempts: %w", maxReconnectAttempts, lastErr)
}

// TransferOptions for sending
type TransferOptions struct {
	PathToFiles      []string
	KeepPathInRemote bool
}

// helper function checking for an empty folder
func isEmptyFolder(folderPath string) (bool, error) {
	f, err := os.Open(folderPath)
	if err != nil {
		return false, err
	}
	return isEmptyDir(f), nil
}

// isEmptyDir reports whether the open directory f has no entries, and closes it.
func isEmptyDir(f *os.File) bool {
	defer f.Close()
	_, err := f.Readdirnames(1)
	return err == io.EOF
}

func normalizeReceiveFolder(folder string) (string, error) {
	// receivefs.Normalize centrally rejects sensitive path components.
	cleanFolder, err := receivefs.Normalize(folder, true)
	if err != nil {
		return "", fmt.Errorf("filename must be a local path: %w", err)
	}
	return cleanFolder, nil
}

func normalizeReceiveFilePath(folder, name string) (string, string, error) {
	cleanFolder, err := normalizeReceiveFolder(folder)
	if err != nil {
		return "", "", err
	}
	cleanName, err := receivefs.Normalize(name, false)
	if err != nil || cleanName != path.Base(cleanName) {
		if err == nil {
			err = receivefs.ErrUnsafePath
		}
		return "", "", fmt.Errorf("filename must be a local path: %w", err)
	}
	destination := path.Clean(path.Join(cleanFolder, cleanName))
	if _, err = receivefs.Normalize(destination, false); err != nil {
		return "", "", fmt.Errorf("filename must be a local path: %w", err)
	}
	return cleanFolder, destination, nil
}

func validateReceiveSymlinkTarget(folder, target string) error {
	if _, err := receivefs.NormalizeSymlinkTarget(folder, target); err != nil {
		return fmt.Errorf("symlink target must stay inside the receive directory: %w", err)
	}
	return nil
}

func validateReceiveMetadata(files []FileInfo, emptyFolders []FileInfo) ([]FileInfo, []FileInfo, error) {
	normalizedFiles := make([]FileInfo, len(files))
	normalizedEmptyFolders := make([]FileInfo, len(emptyFolders))
	entries := make([]receivefs.Entry, 0, len(files)+len(emptyFolders))

	for i, fi := range files {
		fi.skipReason = nil
		cleanFolder, destination, err := normalizeReceiveFilePath(fi.FolderRemote, fi.Name)
		if err != nil {
			return nil, nil, err
		}
		kind := receivefs.KindFile
		if fi.Symlink != "" || fi.Mode&os.ModeSymlink != 0 {
			if err := validateReceiveSymlinkTarget(cleanFolder, fi.Symlink); err != nil {
				if !errors.Is(err, receivefs.ErrAbsoluteSymlinkTarget) {
					return nil, nil, fmt.Errorf("symlink %q: %w", destination, err)
				}
				fi.skipReason = receivefs.ErrAbsoluteSymlinkTarget
			}
			kind = receivefs.KindSymlink
		}
		entries = append(entries, receivefs.Entry{Path: destination, Kind: kind})
		normalizedFiles[i] = fi
		normalizedFiles[i].FolderRemote = cleanFolder
		normalizedFiles[i].Name = path.Base(strings.ReplaceAll(fi.Name, "\\", "/"))
	}

	for i, fi := range emptyFolders {
		cleanFolder, err := normalizeReceiveFolder(fi.FolderRemote)
		if err != nil {
			return nil, nil, err
		}
		entries = append(entries, receivefs.Entry{Path: cleanFolder, Kind: receivefs.KindDirectory})
		normalizedEmptyFolders[i] = fi
		normalizedEmptyFolders[i].FolderRemote = cleanFolder
	}
	if _, err := receivefs.ValidateEntries(entries); err != nil {
		return nil, nil, fmt.Errorf("duplicate destination path: %w", err)
	}

	return normalizedFiles, normalizedEmptyFolders, nil
}

func validateSendingTextOffer(sendingText bool, files, emptyFolders []FileInfo, totalNumberFolders int) error {
	if !sendingText {
		return nil
	}
	if len(files) != 1 || len(emptyFolders) != 0 || totalNumberFolders != 0 {
		return errors.New("a text transfer must contain exactly one text payload")
	}
	file := files[0]
	if file.Size <= 0 || file.Size > maxTextTransferBytes {
		return fmt.Errorf("text transfer size must be between 1 byte and 1 MiB: %d", file.Size)
	}
	if file.TempFile {
		return errors.New("a text transfer cannot be an extractable archive")
	}
	if file.Symlink != "" {
		return errors.New("a text transfer cannot be a symlink")
	}
	if file.FolderRemote != "." || !strings.HasPrefix(file.Name, "croc-stdin-") {
		return errors.New("a text transfer must use a croc-stdin- filename in the receive root")
	}
	return nil
}

func (c *Client) receiveFilesystem() (*receivefs.Root, error) {
	c.receiveRootMu.Lock()
	defer c.receiveRootMu.Unlock()
	if c.receiveRoot != nil {
		return c.receiveRoot, nil
	}
	root, err := receivefs.OpenRoot(cmp.Or(c.Options.OutDir, "."))
	if err != nil {
		return nil, err
	}
	c.receiveRoot = root
	return root, nil
}

func (c *Client) closeReceiveFilesystem() {
	c.receiveRootMu.Lock()
	defer c.receiveRootMu.Unlock()
	if c.receiveRoot != nil {
		_ = c.receiveRoot.Close()
		c.receiveRoot = nil
	}
}

// helper function to walk each subfolder and parses against an ignore file.
// returns a hashmap Key: Absolute filepath, Value: boolean (true=ignore)
func gitWalk(ctx context.Context, dir string, gitObj *ignore.GitIgnore, files map[string]bool) error {
	var ignoredDir bool
	var current string
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			return err
		}
		if isChild(current, path) && ignoredDir {
			files[path] = true
			return nil
		}
		if info.IsDir() && filepath.Base(path) == filepath.Base(dir) {
			ignoredDir = false // Skip applying ignore rules for root directory
			return nil
		}
		// Match the path relative to the .gitignore rather than the base name,
		// so patterns such as "/dist" and "docs/generated/" behave as in git.
		relPath, relErr := filepath.Rel(dir, path)
		if relErr != nil {
			relPath = info.Name()
		}
		if gitObj.MatchesPath(gitIgnorePath(relPath, info.IsDir())) {
			files[path] = true
			ignoredDir = true
			current = path
			return nil
		} else {
			files[path] = false
			ignoredDir = false
			return nil
		}
	})
	if err != nil && !errors.Is(err, context.Canceled) {
		log.Errorf("filepath error")
	}
	return err
}

// gitIgnorePath returns path in the form .gitignore patterns match against:
// forward slashes, plus a trailing slash for a directory so that directory
// patterns such as "node_modules/" match it.
func gitIgnorePath(path string, isDir bool) string {
	path = filepath.ToSlash(path)
	if isDir && !strings.HasSuffix(path, "/") {
		path += "/"
	}
	return path
}

func isChild(parentPath, childPath string) bool {
	relPath, err := filepath.Rel(parentPath, childPath)
	if err != nil {
		return false
	}
	// Only "." or a component that is exactly ".." (optionally followed by more
	// path segments) means childPath is not under parentPath. A bare HasPrefix
	// on ".." wrongly rejects legitimate children whose name merely starts with
	// ".." (e.g. "..cache"), matching the pathWithin helper in utils.
	return relPath != ".." && !strings.HasPrefix(relPath, ".."+string(os.PathSeparator))
}

// This function retrieves the important file information
// for every file that will be transferred
func GetFilesInfo(fnames []string, zipfolder bool, ignoreGit bool, exclusions []string) (filesInfo []FileInfo, emptyFolders []FileInfo, totalNumberFolders int, err error) {
	return GetFilesInfoContext(context.Background(), fnames, zipfolder, ignoreGit, exclusions)
}

// GetFilesInfoContext is GetFilesInfo with cancellation support.
func GetFilesInfoContext(ctx context.Context, fnames []string, zipfolder bool, ignoreGit bool, exclusions []string) (filesInfo []FileInfo, emptyFolders []FileInfo, totalNumberFolders int, err error) {
	return GetFilesInfoWithExactExclusionsContext(ctx, fnames, zipfolder, ignoreGit, exclusions, nil)
}

// GetFilesInfoWithExactExclusions retrieves file information while applying
// both the legacy substring exclusions and exact relative-path exclusions.
func GetFilesInfoWithExactExclusions(fnames []string, zipfolder bool, ignoreGit bool, exclusions, exactExclusions []string) (filesInfo []FileInfo, emptyFolders []FileInfo, totalNumberFolders int, err error) {
	return GetFilesInfoWithExactExclusionsContext(context.Background(), fnames, zipfolder, ignoreGit, exclusions, exactExclusions)
}

// GetFilesInfoWithExactExclusionsContext retrieves file information while
// allowing a large directory walk or zip operation to be canceled.
func GetFilesInfoWithExactExclusionsContext(ctx context.Context, fnames []string, zipfolder bool, ignoreGit bool, exclusions, exactExclusions []string) (filesInfo []FileInfo, emptyFolders []FileInfo, totalNumberFolders int, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err = ctx.Err(); err != nil {
		return
	}
	// fnames: the relative/absolute paths of files/folders that will be transferred
	totalNumberFolders = 0
	var paths []string
	for _, fname := range fnames {
		if err = ctx.Err(); err != nil {
			return
		}
		// Support wildcard
		if strings.Contains(fname, "*") {
			matches, errGlob := filepath.Glob(fname)
			if errGlob != nil {
				err = errGlob
				return
			}
			paths = append(paths, matches...)
			continue
		} else {
			paths = append(paths, fname)
		}
	}
	ignoredPaths := make(map[string]bool)
	if ignoreGit {
		if err = ctx.Err(); err != nil {
			return
		}
		wd, wdErr := os.Stat(".gitignore")
		if wdErr == nil {
			gitIgnore, gitErr := ignore.CompileIgnoreFile(wd.Name())
			if gitErr == nil {
				for _, path := range paths {
					abs, absErr := filepath.Abs(path)
					if absErr != nil {
						err = absErr
						return
					}
					info, statErr := os.Stat(path)
					if gitIgnore.MatchesPath(gitIgnorePath(filepath.Clean(path), statErr == nil && info.IsDir())) {
						ignoredPaths[abs] = true
					}
				}
			}
		}
		for _, path := range paths {
			if err = ctx.Err(); err != nil {
				return
			}
			abs, absErr := filepath.Abs(path)
			if absErr != nil {
				err = absErr
				return
			}
			file, fileErr := os.Stat(path)
			if fileErr == nil && file.IsDir() {
				_, subErr := os.Stat(filepath.Join(path, ".gitignore"))
				if subErr == nil {
					gitObj, gitObjErr := ignore.CompileIgnoreFile(filepath.Join(path, ".gitignore"))
					if gitObjErr != nil {
						err = gitObjErr
						return
					}
					if err = gitWalk(ctx, abs, gitObj, ignoredPaths); err != nil {
						return
					}
				}
			}
		}
	}
	for _, fpath := range paths {
		if err = ctx.Err(); err != nil {
			return
		}
		stat, errStat := os.Lstat(fpath)

		if errStat != nil {
			err = errStat
			return
		}

		absPath, errAbs := filepath.Abs(fpath)

		if errAbs != nil {
			err = errAbs
			return
		}
		if stat.IsDir() && zipfolder {
			if fpath[len(fpath)-1:] != "/" {
				fpath += "/"
			}
			fpath = filepath.Dir(fpath)
			dest := zipArchiveName(absPath)
			err = utils.ZipDirectoryWithExactExclusionsContext(ctx, dest, fpath, ignoredPaths, exclusions, exactExclusions)
			if err != nil {
				return
			}
			utils.MarkFileForRemoval(dest)
			stat, errStat = os.Lstat(dest)
			if errStat != nil {
				err = errStat
				return
			}
			absPath, errAbs = filepath.Abs(dest)
			if errAbs != nil {
				err = errAbs
				return
			}

			fInfo := FileInfo{
				Name:         stat.Name(),
				FolderRemote: "./",
				FolderSource: filepath.Dir(absPath),
				Size:         stat.Size(),
				ModTime:      stat.ModTime(),
				Mode:         stat.Mode(),
				TempFile:     true,
				IsIgnored:    ignoredPaths[absPath],
			}
			if fInfo.IsIgnored {
				continue
			}
			filesInfo = append(filesInfo, fInfo)
			continue
		}

		if stat.IsDir() {
			err = filepath.Walk(absPath,
				func(pathName string, info os.FileInfo, err error) error {
					if ctxErr := ctx.Err(); ctxErr != nil {
						return ctxErr
					}
					if err != nil {
						return err
					}
					relPath, relErr := filepath.Rel(absPath, pathName)
					if relErr == nil && exactPathExcluded(exactExclusions, relPath) {
						if info.IsDir() {
							return filepath.SkipDir
						}
						return nil
					}
					if !info.IsDir() {
						if isDirectoryLink(pathName, info) {
							log.Debugf("skipping directory link %s", pathName)
							return nil
						}
						fInfo := FileInfo{
							Name:         info.Name(),
							FolderRemote: remoteFolderPath(filepath.Dir(absPath), filepath.Dir(pathName), string(os.PathSeparator)),
							FolderSource: filepath.Dir(pathName),
							Size:         info.Size(),
							ModTime:      info.ModTime(),
							Mode:         info.Mode(),
							TempFile:     false,
							IsIgnored:    ignoredPaths[pathName],
						}
						if fInfo.IsIgnored && ignoreGit {
							return nil
						} else {
							filesInfo = append(filesInfo, fInfo)
						}
					} else {
						if ignoredPaths[pathName] {
							return filepath.SkipDir
						}
						isEmptyFolder, _ := isEmptyFolder(pathName)
						totalNumberFolders++
						if isEmptyFolder {
							emptyFolders = append(emptyFolders, FileInfo{
								// Name: info.Name(),
								FolderRemote: remoteFolderPath(filepath.Dir(absPath), pathName, string(os.PathSeparator)),
							})
						}
					}
					return nil
				})
			if err != nil {
				return
			}

		} else {
			if exactPathExcluded(exactExclusions, stat.Name()) {
				continue
			}
			fInfo := FileInfo{
				Name:         stat.Name(),
				FolderRemote: "./",
				FolderSource: filepath.Dir(absPath),
				Size:         stat.Size(),
				ModTime:      stat.ModTime(),
				Mode:         stat.Mode(),
				TempFile:     false,
				IsIgnored:    ignoredPaths[absPath],
			}
			if fInfo.IsIgnored && ignoreGit {
				continue
			} else {
				filesInfo = append(filesInfo, fInfo)
			}
		}
	}
	return
}

// zipArchiveName names the archive of a folder after its absolute path. The
// archive name is also the root folder of its entries, which cannot be "." or
// ".." as in "croc send --zip .".
func zipArchiveName(absPath string) string {
	name := filepath.Base(absPath)
	if name == string(os.PathSeparator) {
		// a filesystem root such as "/" or `C:\` has no name of its own
		name = "root"
	}
	return name + ".zip"
}

// isDirectoryLink reports whether info, from Lstat, is a link to a directory
// that is not a symlink, such as an NTFS junction. Go reports these as
// irregular files and filepath.Walk does not enter them; sent as files they
// arrive empty, or fail to open (Documents\My Music denies reads).
func isDirectoryLink(path string, info os.FileInfo) bool {
	if info.Mode()&os.ModeIrregular == 0 {
		return false
	}
	target, err := os.Stat(path)
	return err == nil && target.IsDir()
}

// remoteFolderPath returns folderPath relative to parentDir, using forward
// slashes and a trailing slash, as sent to the receiver. parentDir may be a
// filesystem root such as "/" or `D:\` that already ends in a separator.
func remoteFolderPath(parentDir, folderPath, separator string) string {
	prefix := parentDir
	if !strings.HasSuffix(prefix, separator) {
		prefix += separator
	}
	return strings.ReplaceAll(strings.TrimPrefix(folderPath, prefix), separator, "/") + "/"
}

func exactPathExcluded(exclusions []string, candidate string) bool {
	candidate = utils.NormalizeRelativePath(candidate)
	for _, exclusion := range exclusions {
		if candidate == utils.NormalizeRelativePath(exclusion) {
			return true
		}
	}
	return false
}

func (c *Client) sendCollectFiles(filesInfo []FileInfo) (err error) {
	c.FilesToTransfer = filesInfo
	c.sourceSnapshots = make([]os.FileInfo, len(filesInfo))
	totalFilesSize := int64(0)
	requestedAlgorithm := c.Options.HashAlgorithm
	if requestedAlgorithm == "" {
		requestedAlgorithm = defaultHashAlgorithm
		c.Options.HashAlgorithm = requestedAlgorithm
	}
	c.preparedHashAlgorithm = requestedAlgorithm
	progressiveCandidate := requestedAlgorithm == progressiveHashOption
	if progressiveCandidate {
		c.preparedHashAlgorithm = progressiveHashAlgorithm
	}
	preparedFirstRegular := false
	var toPrepare []int
	for i, fileInfo := range c.FilesToTransfer {
		fullPath := sourceFilePath(fileInfo)

		if len(fileInfo.Name) > c.longestFilename {
			c.longestFilename = len(fileInfo.Name)
		}

		if fileInfo.Mode&os.ModeSymlink != 0 {
			log.Debugf("%s is symlink", fileInfo.Name)
			target, readErr := os.Readlink(fullPath)
			if readErr != nil {
				return fmt.Errorf("read symlink %q: %w", fullPath, readErr)
			}
			if fileInfo.Symlink != "" && fileInfo.Symlink != target {
				return fmt.Errorf("symlink target changed while preparing %q", fullPath)
			}
			c.FilesToTransfer[i].Symlink = target
			log.Debugf("%+v", c.FilesToTransfer[i])
		}

		prepareNow := !progressiveCandidate || !fileInfo.Mode.IsRegular() || fileInfo.Size == 0 || !preparedFirstRegular
		if fileInfo.Mode.IsRegular() && fileInfo.Size > 0 && prepareNow {
			preparedFirstRegular = true
		}
		if prepareNow {
			toPrepare = append(toPrepare, i)
		}
		totalFilesSize += fileInfo.Size
	}
	log.Debugf("longestFilename: %+v", c.longestFilename)
	c.printSendSummary(totalFilesSize)
	// What the list lacks from here on are hashes. A pipelined transfer can
	// start without them, and then the output belongs to it.
	c.filesListedOnce.Do(func() {
		if c.filesListed != nil {
			close(c.filesListed)
		}
	})
	const clearStatus = "\r                                 \r"
	lastStatus, reading, shown := time.Now(), 0, false
	err = c.prepareFiles(toPrepare, c.preparedHashAlgorithm, func(int) {
		reading++
		if now := time.Now(); now.Sub(lastStatus) > 100*time.Millisecond && !c.activeTransferStarted() {
			lastStatus, shown = now, true
			fmt.Fprintf(os.Stderr, "%sReading file %d of %d", clearStatus, reading, len(toPrepare))
		}
	})
	if shown && !c.activeTransferStarted() {
		fmt.Fprint(os.Stderr, clearStatus)
	}
	return err
}

// printSendSummary tells what is going to be sent.
func (c *Client) printSendSummary(totalFilesSize int64) {
	fname := fmt.Sprintf("%d files", len(c.FilesToTransfer))
	folderName := fmt.Sprintf("%d folders", c.TotalNumberFolders)
	displayName := ""
	if len(c.FilesToTransfer) == 1 {
		displayName = c.FilesToTransfer[0].Name
		fname = quotedFilename(displayName, false)
	}
	if strings.HasPrefix(displayName, "croc-stdin-") {
		displayName = "stdin"
		fname = quotedFilename(displayName, false)
		if c.Options.SendingText {
			displayName = "text"
			fname = quotedFilename(displayName, false)
		}
	}

	fmt.Fprintf(os.Stderr, "\r                                 ")
	output, colorEnabled := termui.Output(os.Stderr)
	if displayName != "" {
		fname = quotedFilename(displayName, colorEnabled)
	}
	if c.TotalNumberFolders > 0 {
		fmt.Fprintf(output, "\rSending %s and %s (%s)\n", fname, folderName, utils.ByteCountDecimal(totalFilesSize))
	} else {
		fmt.Fprintf(output, "\rSending %s (%s)\n", fname, utils.ByteCountDecimal(totalFilesSize))
	}
}

const compressionSampleSize = 256 << 10

// shouldCompressFile keeps the small-file probe cheap. Large files use the
// same sample budget spread across five windows, so a quiet intro or a header
// does not select compression for an otherwise incompressible media file.
func shouldCompressFile(path string, sample, compressedOutput []byte) (bool, []byte) {
	file, err := os.Open(path)
	if err != nil {
		return true, compressedOutput
	}
	defer file.Close()
	if info, statErr := file.Stat(); statErr == nil && info.Size() > bundle.NativeMaxBytes && len(sample) >= 5 {
		const windows = 5
		windowSize := len(sample) / windows
		compressible := 0
		for i := range windows {
			offset := (info.Size() - int64(windowSize)) / (windows - 1) * int64(i)
			n, readErr := file.ReadAt(sample[:windowSize], offset)
			if readErr != nil && readErr != io.EOF {
				return true, compressedOutput
			}
			if n == 0 {
				return true, compressedOutput
			}
			compressedOutput = compress.CompressTo(compressedOutput, sample[:n])
			// Marginal byte savings do not justify decoding a large file on
			// the receiver. Require five percent in most sampled windows.
			if len(compressedOutput)*100 < n*95 {
				compressible++
			}
		}
		return compressible > windows/2, compressedOutput
	}
	n, err := file.Read(sample)
	if err != nil && err != io.EOF {
		return true, compressedOutput
	}
	if n == 0 {
		return false, compressedOutput
	}
	compressedOutput = compress.CompressTo(compressedOutput, sample[:n])
	return len(compressedOutput)*100 < n*98, compressedOutput
}

func (c *Client) currentFileUsesCompression() bool {
	if c.Options.NoCompress {
		return false
	}
	// Older peers only understand the global switch and expect all chunks to
	// be compressed whenever NoCompress is false.
	if !c.peerPerFileCompression {
		return true
	}
	return c.FilesToTransferCurrentNum >= 0 &&
		c.FilesToTransferCurrentNum < len(c.FilesToTransfer) &&
		c.FilesToTransfer[c.FilesToTransferCurrentNum].IsCompressed
}

func (c *Client) senderWaitForHandshake(conn *comm.Comm) error {
	var kB []byte
	for {
		if err := c.ctxErr(); err != nil {
			return err
		}
		var dataMessage SimpleMessage
		log.Trace("waiting for bytes")
		data, errConn := conn.Receive()
		if errConn != nil {
			log.Tracef("[%+v] had error: %s", conn, errConn.Error())
			return errConn
		}
		json.Unmarshal(data, &dataMessage)
		log.Tracef("received local-probe frame (%d bytes)", len(data))
		if kB != nil {
			var decryptErr error
			var dataDecrypt []byte
			dataDecrypt, decryptErr = decryptLocalProbePayload(kB, data)
			if decryptErr != nil {
				log.Tracef("error decrypting local-probe frame: %v", decryptErr)
				if strings.Contains(decryptErr.Error(), "message authentication failed") {
					return decryptErr
				}
			} else {
				data = dataDecrypt
				log.Tracef("decrypted local-probe frame (%d bytes)", len(data))
			}
		}
		if bytes.Equal(data, ipRequest) {
			if len(kB) == 0 {
				return errors.New("local IP request arrived before PAKE authentication")
			}
			log.Tracef("got ipRequest")
			// croc-quic runs no local relay, so it offers no local endpoint.
			var ips []string
			log.Tracef("sending %d encrypted local endpoint candidates", len(ips))
			bips, err := json.Marshal(ips)
			if err != nil {
				log.Tracef("error marshalling ips: %v", err)
			}
			bips, err = encryptLocalProbePayload(kB, bips)
			if err != nil {
				log.Tracef("error encrypting ips: %v", err)
			}
			if err = conn.Send(bips); err != nil {
				return err
			}
		} else if dataMessage.Kind == "pake1" {
			log.Trace("got pake1")
			if dataMessage.Version != pakekey.ProtocolVersion {
				return incompatiblePakeVersionError{got: dataMessage.Version}
			}
			if dataMessage.Curve == "" {
				return pakeHandshakeError{err: fmt.Errorf("local probe did not specify a curve")}
			}
			B, pakeError := pakekey.Init(
				[]byte(c.pakePassphrase),
				1,
				dataMessage.Curve,
				pakekey.PurposeLocalProbe,
				c.Options.RoomName,
			)
			initiator := append([]byte(nil), dataMessage.Bytes...)
			if pakeError == nil {
				pakeError = B.Update(initiator)
			}
			if pakeError == nil {
				var sharedKey []byte
				sharedKey, pakeError = B.SessionKey()
				if pakeError == nil {
					responder := B.Bytes()
					salt := make([]byte, pakekey.SaltSize)
					if _, pakeError = rand.Read(salt); pakeError != nil {
						return pakeError
					}
					var keys pakekey.Keys
					keys, pakeError = pakekey.Derive(sharedKey, pakekey.Context{
						Purpose:   pakekey.PurposeLocalProbe,
						Room:      c.Options.RoomName,
						Curve:     dataMessage.Curve,
						Initiator: initiator,
						Responder: responder,
						Salt:      salt,
					})
					if pakeError != nil {
						return pakeError
					}
					kB = keys.EncryptionKey
					dataMessage.Bytes = responder
					dataMessage.Bytes2 = salt
					dataMessage.Kind = "pake2"
					dataMessage.Version = pakekey.ProtocolVersion
					data, _ = json.Marshal(dataMessage)
					if pakeError = conn.Send(data); pakeError != nil {
						return pakeError
					}
				}
			}
			if pakeError != nil {
				return pakeError
			}
		} else if bytes.Equal(data, handshakeRequest) {
			log.Trace("got handshake")
			return nil
		} else if bytes.Equal(data, []byte{1}) {
			log.Trace("got ping")
			continue
		} else {
			log.Tracef("[%+v] got unexpected local-probe frame (%d bytes)", conn, len(data))
			return fmt.Errorf("gracefully refusing using the public relay")
		}
	}
}

// receiveControlFrame ignores relay keepalives while a pre-transfer control
// exchange is waiting for its next application frame. A keepalive may be
// queued immediately after room admission, before the peer's PAKE response.
// Always consume the whole reply before reporting an expired discovery budget:
// abandoning a read can leave a late reply or partial frame in the connection
// that will next be used for compressed transfer messages. An actual read error
// makes the connection unusable and must abort the transfer.
func receiveControlFrame(conn *comm.Comm) ([]byte, error) {
	return receiveControlFrameWithBudget(conn, localProbeResponseTimeout)
}

func receiveControlFrameWithBudget(conn *comm.Comm, responseBudget time.Duration) ([]byte, error) {
	started := time.Now()
	budget := started.Add(responseBudget)
	deadline := started.Add(localProbeReadTimeout)
	for {
		data, err := conn.ReceiveWithDeadline(deadline)
		if err != nil {
			return nil, err
		}
		if bytes.Equal(data, []byte{1}) {
			log.Trace("got ping")
			continue
		}
		if time.Now().After(budget) {
			return nil, errLocalProbeExpired
		}
		return data, nil
	}
}

func (c *Client) reconnectRelayAttempt(handshake func(*comm.Comm) error) error {
	room := c.nextReconnectRoom
	if room == "" {
		return transferDisconnectError{err: fmt.Errorf("missing reconnect room")}
	}
	candidates := c.reconnectRelayCandidates()
	if len(candidates) == 0 {
		return fmt.Errorf("missing relay control address")
	}
	var reconnectErrors []string
	for _, address := range candidates {
		conn, banner, ipaddr, capability, err := tcp.ConnectToTCPServerControlContext(c.stop.ctx, address, c.Options.RelayPassword, room)
		if err != nil {
			reconnectErrors = append(reconnectErrors, fmt.Sprintf("%s: %v", address, err))
			continue
		}
		errc := make(chan error, 1)
		go func() {
			errc <- handshake(conn)
		}()
		select {
		case err = <-errc:
		case <-time.After(reconnectCandidateHandshakeTimeout):
			err = fmt.Errorf("timed out waiting for reconnect handshake")
		case <-c.stop.ctx.Done():
			err = c.stop.ctx.Err()
		}
		if err != nil {
			conn.Close()
			reconnectErrors = append(reconnectErrors, fmt.Sprintf("%s: %v", address, err))
			continue
		}
		c.setRelayControlRoute(address, capability, c.relayControlRouteIsPeerToPeer(address))
		c.setConnection(0, conn)
		c.Options.RoomName = room
		log.Debugf("reconnected through relay %s (banner %q)", address, banner)
		c.ExternalIP = ipaddr
		return nil
	}
	return fmt.Errorf("could not reconnect to any relay: %s", strings.Join(reconnectErrors, "; "))
}

func (c *Client) senderReconnectRelayAttempt(attempt int) error {
	return c.reconnectRelayAttempt(c.senderWaitForHandshake)
}

func (c *Client) receiverReconnectRelayAttempt(attempt int) error {
	c.setReceiveStatus(receiveStatusConnecting)
	if err := c.reconnectRelayAttempt(func(conn *comm.Comm) error {
		return conn.Send(handshakeRequest)
	}); err != nil {
		return err
	}
	log.Debug("exchanged reconnect header message")
	c.setReceiveStatus(receiveStatusWaitingForSender)
	return nil
}

// Send will send the specified file
func (c *Client) Send(filesInfo []FileInfo, emptyFoldersToTransfer []FileInfo, totalNumberFolders int) (err error) {
	defer func() { err = c.redactError(err) }()
	go c.stop.done()
	defer c.stop.Cancel()
	defer func() { c.closeQUIC(err) }()
	defer c.closeTailcatBundle()
	go c.localAddresses()
	var skipped int
	warningContext := c.symlinkWarningContext(c.clientContext())
	filesInfo, skipped, err = prepareSendSymlinks(warningContext, filesInfo)
	if err != nil {
		return err
	}
	utils.ReportSkippedSymlinks(warningContext, skipped)
	if skipped > 0 && len(filesInfo) == 0 && len(emptyFoldersToTransfer) == 0 {
		fmt.Fprintln(c.symlinkWarningOutput(), "No supported files to transfer.")
		c.updateLifecycle(func(state *transferLifecycle) { state.Successful = true })
		return nil
	}
	c.EmptyFoldersToTransfer = emptyFoldersToTransfer
	c.TotalNumberFolders = totalNumberFolders
	c.TotalNumberOfContents = len(filesInfo)
	c.FilesToTransfer = filesInfo
	c.tailcat.transferBytes.Store(totalLogicalTransferSize(filesInfo))
	c.startTailcatPreparation()
	hashResult := make(chan error, 1)
	go func() {
		prepareErr := c.sendCollectFiles(filesInfo)
		c.finishFilePreparation(prepareErr)
		hashResult <- prepareErr
	}()
	flags := &strings.Builder{}
	// Public relay codes already determine the rendezvous address on receivers.
	if !c.Options.PublicRelay && c.Options.RelayAddress != models.DEFAULT_RELAY && !c.Options.OnlyLocal {
		flags.WriteString("--relay " + shellQuote(c.Options.RelayAddress) + " ")
	}
	if c.Options.RelayPassword != models.DEFAULT_PASSPHRASE {
		flags.WriteString("--pass " + shellQuote(c.Options.RelayPassword) + " ")
	}
	if c.Options.RelayCertSHA256 != "" {
		flags.WriteString("--relay-cert-sha256 " + shellQuote(c.Options.RelayCertSHA256) + " ")
	}
	if c.Options.RelayCACert != "" {
		flags.WriteString("--ca-cert " + shellQuote(c.Options.RelayCACert) + " ")
	}
	if c.Options.PAKE == pakekey.ModePQ {
		flags.WriteString("--pake pq ")
	}
	// No browser link: the croc web client speaks WebSocket over TCP and
	// cannot join a croc-quic transfer.
	webURL := ""
	clipboardNotice := ""
	if !c.Options.DisableClipboard {
		clipboardText := formatClipboardText(c.Options.SharedSecret, flags.String(), c.Options.ExtendedClipboard)
		if copyToClipboard(clipboardText, true, c.Options.ExtendedClipboard) {
			clipboardNotice = "code copied to clipboard"
			if c.Options.ExtendedClipboard {
				clipboardNotice = "command copied to clipboard"
			}
		}
	}
	output, colorEnabled := termui.Output(os.Stderr)
	fmt.Fprint(output, formatSendInstructions(c.Options.SharedSecret, flags.String(), webURL, clipboardNotice, colorEnabled))
	if c.Options.ShowQrCode && webURL != "" {
		showReceiveCommandQrCode(webURL)
	}
	if c.Options.Ask {
		machid, _ := machineid.ID()
		fmt.Fprintf(os.Stderr, "\rYour machine ID is '%s'\n", machid)
	}
	// c.spinner.Suffix = " waiting for recipient..."
	// c.spinner.Start()
	// create channel for quitting
	// connect to the relay for messaging
	errchan := make(chan error, 1)

	{
		go func() {
			defer c.markExternalIPReady()
			route, routeErr := c.connectRelayControl(c.Options.RelayAddress6, c.Options.RelayAddress)
			if routeErr != nil {
				// Both are wrapped, so that callers and quicCodeForError can
				// still tell the cause (for example tcp.ErrAdmissionLimited).
				routeErr = fmt.Errorf("%w: could not connect to %s: %w", ErrRelayConnection, c.Options.RelayAddress, routeErr)
				log.Debug(routeErr)
				errchan <- routeErr
				return
			}
			log.Debugf("banner: %s", route.banner)
			log.Debugf("connection established: %+v", route.connection)
			stopClose := context.AfterFunc(c.stop.ctx, route.connection.Close)
			defer stopClose()
			defer route.connection.Close()
			// Preserve the public relay's observation before a direct route can
			// switch the sender to its own loopback relay.
			c.ExternalIP = route.externalIP
			c.markExternalIPReady()
			if routeErr = c.senderWaitForHandshake(route.connection); routeErr != nil {
				errchan <- routeErr
				return
			}

			c.setRelayControlRoute(route.address, route.capability, false)
			c.setConnection(0, route.connection)
			log.Debug("exchanged header message")
			c.markSenderRouteReady()
			errchan <- c.transferWithReconnect(func(attempt int) error {
				if attempt == 0 {
					return nil
				}
				return c.senderReconnectRelayAttempt(attempt)
			})
		}()
	}

	select {
	case err = <-hashResult:
		if err != nil {
			if c.listLacksHashes.Load() {
				// The transfer has started without the hash of this file. Let
				// it tell the receiver that it ends.
				select {
				case <-errchan:
				case <-time.After(time.Second):
				}
			}
			return err
		}
		err = <-errchan
	case err = <-errchan:
	}
	if err == nil {
		return // no error
	} else {
		log.Debugf("error from errchan: %v", c.redactError(err))
		if strings.Contains(err.Error(), "could not secure channel") {
			return err
		}
	}
	return err
}

func showReceiveCommandQrCode(command string) {
	qrCode, err := qrcode.New(command, qrcode.Medium)
	if err == nil {
		fmt.Println(qrCode.ToSmallString(false))
	}
}

// ShowReceiveCommandQrCode prints a QR code for a share URL.
func ShowReceiveCommandQrCode(command string) {
	showReceiveCommandQrCode(command)
}

func webReceiveURL(origin, code string, relay ...string) string {
	origin = strings.TrimSpace(origin)
	if origin == "" {
		origin = "https://getcroc.com"
	}
	origin = strings.TrimSuffix(origin, "/")
	link := origin + "/?code=" + url.QueryEscape(code)
	if len(relay) > 0 && relay[0] != "" {
		link += "&relay=" + url.QueryEscape(relay[0])
	}
	return link
}

// Receive will receive a file
func (c *Client) Receive() (err error) {
	defer func() { err = c.redactError(err) }()
	go c.stop.done()
	defer c.stop.Cancel()
	defer func() { c.closeQUIC(err) }()
	defer c.closeTailcatBundle()
	defer c.clearReceiveStatus()
	if _, err = c.receiveFilesystem(); err != nil {
		return err
	}
	defer c.closeReceiveFilesystem()
	go c.localAddresses()
	c.setReceiveStatus(receiveStatusConnecting)
	// The header and the first PAKE message follow the relay admission at
	// once: waiting for its answer would cost a round trip to the relay.
	early, err := c.earlyReceiverFrames()
	if err != nil {
		return err
	}
	route, err := c.connectReceiverPublicRelayControl(c.stop.ctx, early, c.Options.RelayAddress6, c.Options.RelayAddress)
	if err != nil {
		if code, ended := peerEndedTransfer(err); ended {
			// The sender refused the PAKE message that went out with the
			// relay admission.
			return fmt.Errorf("the peer ended the transfer (%s): %w", code, err)
		}
		err = fmt.Errorf("could not connect to %s: %w", c.Options.RelayAddress, err)
		log.Debug(err)
		return
	}
	c.ExternalIP = route.externalIP
	stopClose := context.AfterFunc(c.stop.ctx, route.connection.Close)
	defer stopClose()
	defer route.connection.Close()
	c.setConnection(0, route.connection)
	c.setRelayControlRoute(route.address, route.capability, false)
	log.Debugf("receiver connection established: %+v", c.connection(0))
	log.Debugf("banner: %s", route.banner)

	if !route.earlySent {
		for _, frame := range early {
			if err = c.connection(0).Send(frame); err != nil {
				log.Errorf("handshake send error: %v", err)
				break
			}
		}
	}
	c.peerPakeStarted = len(early) > 1
	// The sender alone decides how many data streams carry chunks (its
	// --streams value, announced in its PAKE features), and the receiver
	// opens the same number, see dataStreamCount.
	log.Debug("exchanged header message")
	c.setReceiveStatus(receiveStatusWaitingForSender)
	err = c.transferWithReconnect(func(attempt int) error {
		if attempt == 0 {
			return nil
		}
		return c.receiverReconnectRelayAttempt(attempt)
	})
	if c.Options.Stdout {
		c.dropPartialFiles()
	}
	if err == nil {
		if c.numberOfTransferredFiles+len(c.EmptyFoldersToTransfer) == 0 {
			output, colorEnabled := termui.Output(os.Stderr)
			var summaryOutput io.Writer = output
			if len(c.FilesToTransfer) > 0 && c.TotalNumberOfContents == 0 {
				summaryOutput = c.symlinkWarningOutput()
			}
			fmt.Fprint(summaryOutput, formatNoTransferSummary(c.FilesToTransfer, c.numberOfUnchangedFiles, colorEnabled))
		}
	} else if !isTransferDisconnectError(err) {
		c.SendError()
	}
	return
}

func (c *Client) transfer() (err error) {
	defer c.clearPQHandshake()
	// connect to the server

	// quit with c.quit <- true
	c.quit = make(chan bool)
	attemptContext, cancelAttempt := context.WithCancelCause(c.clientContext())
	defer cancelAttempt(nil)
	attempt := &transferAttemptState{
		ctx: attemptContext, cancel: cancelAttempt,
		errc:           make(chan error, 1),
		control:        c.connection(0),
		tailcat:        tailcatAttemptState{setupDone: make(chan struct{})},
		bundleReceived: make(chan *bundleReceiveUnit, 1),
		sasDecisions:   make(chan sasDecision, 1),
		failStreams: func(err error) {
			// A lost data stream keeps the FIN: the peer may be gone, or
			// the transfer may have just finished. Any other worker error
			// (a chunk that fails its AEAD check, AC-7) ends the attempt.
			if c.quic != nil && !isTransferDisconnectError(err) {
				c.quic.FailWith(quicCodeForError(err))
			}
		},
	}
	defer attempt.sas.close()
	attempt.bundles.attempt = attempt
	c.bundles.active = &attempt.bundles
	defer func() {
		// finishTransferAttempt closes this attempt's streams: with err's
		// code after a failure (D7), with FIN after a success.
		c.setStreamCloseCode(err)
		if c.quic != nil {
			defer c.quic.ClearFailure()
		}
		cleanupErr := c.finishTransferAttempt(attempt)
		if cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
			c.updateLifecycle(func(state *transferLifecycle) { state.Successful = false })
		}
		if c.bundleState().lifecycle.LastID > 0 {
			select {
			case workerErr := <-attempt.errc:
				if !isTransferDisconnectError(workerErr) && c.ctxErr() == nil {
					c.updateLifecycle(func(state *transferLifecycle) { state.Successful = false })
					err = errors.Join(err, workerErr)
				}
			default:
			}
			err = bundleVisibleError(err)
		}
		if display := c.progressDisplaySnapshot(); display != nil {
			display.close(err == nil && c.lifecycleSnapshot().Successful)
			c.barMu.Lock()
			c.progressDisplay = nil
			c.barMu.Unlock()
		}
	}()

	// if recipient, initialize with sending pake information
	log.Debug("ready")
	if !c.Options.IsSender && !c.lifecycleSnapshot().ChannelSecured {
		err = c.startPeerPake()
		if err != nil {
			return
		}
	}

	attempt.reader = newControlReader(attempt.control, func(err error) {
		cancelAttempt(transferDisconnectError{err: err})
	})
	told := false // the peer has been sent a message that says why
	defer func() {
		close(attempt.reader.stop)
		// This runs before the cleanup registered above, and the control
		// stream must carry the reason too (D7). After a message it ends with
		// FIN: aborting it could destroy the message on its way.
		if !told {
			c.setStreamCloseCode(err)
		}
		attempt.control.Close()
		<-attempt.reader.done
	}()
	// The control owner serializes both peer messages and bundle worker results.
controlLoop:
	for {
		if e := c.ctxErr(); e != nil {
			log.Tracef("transfer: %v", e)
			err = e
			break
		}
		var data []byte
		var done bool
		attempt.reader.request()
		select {
		case frame := <-attempt.reader.frames:
			attempt.reader.pending = false
			data, err = frame.data, frame.err
		case decision := <-attempt.sasDecisions:
			if err = c.processSASDecision(decision, attempt); err != nil {
				break controlLoop
			}
			continue
		case <-attempt.ctx.Done():
			err = context.Cause(attempt.ctx)
			break controlLoop
		case <-attempt.pipelineWake():
			if done, err = attempt.receiving.step(); err != nil || done {
				break controlLoop
			}
			continue
		case err = <-attempt.failures:
			break controlLoop
		case unit := <-attempt.bundleReceived:
			if finishErr := c.finishReceivedBundle(unit); finishErr != nil {
				err = bundleVisibleError(finishErr)
				if isTransferDisconnectError(finishErr) {
					select {
					case err = <-attempt.errc:
					default:
					}
				}
				break controlLoop
			}
			continue
		case <-c.stop.ctx.Done():
			err = c.stop.ctx.Err()
		}
		if err != nil {
			log.Debugf("got error receiving: %v", c.redactError(err))
			if ctxErr := c.ctxErr(); ctxErr != nil {
				err = ctxErr
				break
			}
			select {
			case reportedErr := <-attempt.errc:
				err = reportedErr
			default:
				if !c.lifecycleSnapshot().ChannelSecured {
					err = fmt.Errorf("could not secure channel")
				} else if c.activeTransferStarted() {
					err = transferDisconnectError{err: err}
				}
			}
			break
		}
		if bytes.Equal(data, []byte{1}) {
			log.Trace("got ping")
			continue
		}
		done, err = c.processMessage(data, attempt)
		if err != nil {
			log.Debugf("failed to process transfer frame (%d bytes)", len(data))
			log.Debugf("got error processing: %v", c.redactError(err))
			break
		}
		if done {
			break
		}
	}
	if c.Key != nil && isTransferDisconnectError(err) && c.ctxErr() == nil {
		// Whatever failed, a write for example, may have failed because the peer
		// has given up, and then it has said why.
		if data := attempt.reader.lastWords(c.Key, reasonGrace); data != nil {
			_, err = c.processMessage(data, attempt)
		}
	}
	state := c.lifecycleSnapshot()
	if err := c.ctxErr(); err != nil && state.Successful {
		c.updateLifecycle(func(state *transferLifecycle) { state.Successful = false })
		state.Successful = false
		log.Tracef("SuccessfulTransfer: %v", c.redactError(err))
	}
	// purge errors that come from successful transfer
	if state.Successful {
		if err != nil {
			log.Debugf("purging error: %s", c.redactError(err))
		}
		err = nil
	}
	if c.Options.IsSender && state.Successful {
		for i := range c.FilesToTransfer {
			if c.FilesToTransfer[i].TempFile {
				fmt.Println("Removing " + c.FilesToTransfer[i].Name)
				os.Remove(c.FilesToTransfer[i].Name)
			}
		}
	}

	if state.Successful && !c.Options.IsSender {
		if extractErr := c.extractReceivedArchives(); extractErr != nil {
			c.updateLifecycle(func(state *transferLifecycle) { state.Successful = false })
			err = extractErr
			log.Error(err)
		}
	}

	if c.Options.Stdout && !c.Options.IsSender && c.receiverWroteFile(c.FilesToTransferCurrentNum) {
		pathToFile := path.Join(
			c.FilesToTransfer[c.FilesToTransferCurrentNum].FolderRemote,
			c.FilesToTransfer[c.FilesToTransferCurrentNum].Name,
		)
		log.Debugf("pathToFile: %s", pathToFile)
		// close if not closed already
		c.receiveMutex.Lock()
		if !c.CurrentFileIsClosed && c.CurrentFile != nil {
			c.CurrentFile.Close()
			c.CurrentFileIsClosed = true
		}
		c.receiveMutex.Unlock()
		root, rootErr := c.receiveFilesystem()
		if rootErr != nil {
			return rootErr
		}
		// The pipeline removes a file as soon as it has printed it.
		if removeErr := root.Remove(pathToFile); removeErr != nil && !(attempt.pipelined() && os.IsNotExist(removeErr)) {
			log.Warnf("error removing %s: %v", pathToFile, removeErr)
		}
		fmt.Fprint(os.Stderr, "\n")
	}
	if err != nil && strings.Contains(err.Error(), "pake not successful") {
		log.Debugf("pake error: %s", err.Error())
		err = errPasswordMismatch
	}
	if err != nil && strings.Contains(err.Error(), "unexpected end of JSON input") {
		log.Debugf("error: %s", err.Error())
		err = fmt.Errorf("room (secure channel) not ready, maybe peer disconnected")
	}
	if err != nil && !isTransferDisconnectError(err) {
		// Codes other than 6 say more than the message.
		told = c.SendError() && quicCodeForError(err) == quictransport.CodeInternal && (c.quic == nil || !c.quic.Cancelled())
	}
	return
}

// extractReceivedArchives treats TempFile only as an archive-candidate hint.
// The exact received file is opened through the receive root, and a complete
// ZIP manifest and size validation must succeed before any member is committed.
// The received archive remains recoverable if validation or extraction fails.
func (c *Client) extractReceivedArchives() error {
	ctx := context.Background()
	if c.stop != nil && c.stop.ctx != nil {
		ctx = c.stop.ctx
	}
	ctx = c.symlinkWarningContext(ctx)
	if c.Options.Prompt != nil {
		ctx = utils.WithOverwritePrompt(ctx, func(ctx context.Context, name string) (bool, error) {
			choice, err := c.answer(ctx, Question{Kind: QuestionOverwrite, Name: name, Required: true})
			return choice == "y", err
		})
	}
	root, err := c.receiveFilesystem()
	if err != nil {
		return err
	}
	for _, file := range c.FilesToTransfer {
		if !file.TempFile || file.declined {
			continue
		}
		_, archivePath, pathErr := normalizeReceiveFilePath(file.FolderRemote, file.Name)
		if pathErr != nil {
			return fmt.Errorf("received archive path failed validation: %w", pathErr)
		}
		archive, openErr := root.Open(archivePath)
		if openErr != nil {
			return fmt.Errorf("open received archive %q (archive retained): %w", archivePath, openErr)
		}
		archiveInfo, statErr := archive.Stat()
		if statErr == nil {
			statErr = utils.UnzipDirectoryFromFileAtRootWithLimitContext(ctx, root, archive, archiveInfo.Size())
		}
		closeErr := archive.Close()
		if errors.Is(statErr, context.Canceled) || errors.Is(statErr, context.DeadlineExceeded) {
			return statErr
		}
		if extractErr := errors.Join(statErr, closeErr); extractErr != nil {
			return fmt.Errorf("received archive %q failed validation or extraction (archive retained): %w", archivePath, extractErr)
		}
		if removeErr := root.Remove(archivePath); removeErr != nil {
			return fmt.Errorf("remove validated received archive: %w", removeErr)
		}
		log.Debug("removed validated received archive")
	}
	return nil
}

func (c *Client) createEmptyFolder(i int) (err error) {
	folderRemote, err := normalizeReceiveFolder(c.EmptyFoldersToTransfer[i].FolderRemote)
	if err != nil {
		return
	}
	c.EmptyFoldersToTransfer[i].FolderRemote = folderRemote
	root, err := c.receiveFilesystem()
	if err != nil {
		return err
	}
	err = root.MkdirAll(c.EmptyFoldersToTransfer[i].FolderRemote, os.ModePerm)
	if err != nil {
		return
	}
	output, colorEnabled := termui.Output(os.Stderr)
	if c.ensureProgressDisplay(false) == nil {
		fmt.Fprintln(output, termui.Filename(c.EmptyFoldersToTransfer[i].FolderRemote, colorEnabled))
	}
	c.setProgressBar(c.newProgressBar(1, " ", 0))
	c.finishProgress()
	return
}

func (c *Client) processMessageFileInfo(m message.Message) (done bool, err error) {
	if c.Options.IsSender {
		return true, errors.New("sender received file metadata")
	}
	if c.peerChunkedFileInfo {
		return true, c.rejectIncomingFileManifest(errors.New("peer sent legacy file metadata after negotiating chunked-fileinfo-v1"))
	}
	var senderInfo SenderInfo
	err = json.Unmarshal(m.Bytes, &senderInfo)
	if err != nil {
		log.Debug(err)
		return
	}
	return c.processSenderInfo(senderInfo)
}

func (c *Client) processSenderInfo(senderInfo SenderInfo) (done bool, err error) {
	if c.lifecycleSnapshot().FileInfoTransferred {
		return true, errors.New("file metadata was already finalized")
	}
	c.clearReceiveStatus()
	if err = c.acceptBundleManifest(senderInfo); err != nil {
		return true, err
	}
	c.Options.NoCompress = senderInfo.NoCompress
	c.peerPerFileCompression = supportsFeature(senderInfo.Features, perFileCompressionFeature)
	c.Options.HashAlgorithm, err = receiveHashAlgorithm(senderInfo.HashAlgorithm, c.peerProgressiveHash)
	if err != nil {
		return true, err
	}
	c.peerReconnectVersion = senderInfo.ReconnectVersion
	if c.peerInlineMetadata {
		c.ExternalIPConnected = preferredPeerIP(c.ExternalIPConnected, senderInfo.ExternalIP)
	}
	c.nextReconnectRoom = senderInfo.NextReconnectRoom
	c.TotalNumberFolders = senderInfo.TotalNumberFolders
	// a reconnect offers the file list again, keep what the user already declined
	declined := make(map[string]bool)
	c.retainCompletedReceiveIdentities()
	for _, fi := range c.FilesToTransfer {
		if fi.declined {
			declined[path.Join(fi.FolderRemote, fi.Name)] = true
		}
	}
	c.FilesToTransfer, c.EmptyFoldersToTransfer, err = validateReceiveMetadata(senderInfo.FilesToTransfer, senderInfo.EmptyFoldersToTransfer)
	if err != nil {
		return true, err
	}
	c.warnSkippedSymlinks()
	for i, fi := range c.FilesToTransfer {
		c.FilesToTransfer[i].declined = declined[path.Join(fi.FolderRemote, fi.Name)]
	}
	if err = c.restoreBundleDestinations(); err != nil {
		return true, err
	}
	if err = validateSendingTextOffer(senderInfo.SendingText, c.FilesToTransfer, c.EmptyFoldersToTransfer, c.TotalNumberFolders); err != nil {
		return true, err
	}
	c.Options.SendingText = senderInfo.SendingText
	c.TotalNumberOfContents = 0
	if c.FilesToTransfer != nil {
		for _, file := range c.FilesToTransfer {
			if file.skipReason == nil {
				c.TotalNumberOfContents++
			}
		}
	}
	if c.EmptyFoldersToTransfer != nil {
		c.TotalNumberOfContents += len(c.EmptyFoldersToTransfer)
	}

	log.Debugf("using hash algorithm: %s", c.Options.HashAlgorithm)
	if c.Options.NoCompress {
		log.Debug("disabling compression")
	}
	if c.Options.SendingText {
		c.Options.Stdout = true
	}

	fname := fmt.Sprintf("%d files", len(c.FilesToTransfer))
	folderName := fmt.Sprintf("%d folders", c.TotalNumberFolders)
	displayName := ""
	if len(c.FilesToTransfer) == 1 {
		displayName = c.FilesToTransfer[0].Name
		fname = quotedFilename(displayName, false)
	}
	totalSize := int64(0)
	for i, fi := range c.FilesToTransfer {
		if fi.skipReason == nil {
			totalSize += fi.Size
		}
		if len(fi.Name) > c.longestFilename {
			c.longestFilename = len(fi.Name)
		}
		// The pipeline shows a text from memory; croc writes it to a file.
		if strings.HasPrefix(fi.Name, "croc-stdin-") && c.Options.SendingText && !c.pipelined() {
			c.FilesToTransfer[i].Name, err = utils.RandomFileName()
			if err != nil {
				return
			}
		}
	}
	// check the totalSize does not exceed disk space
	// usage := diskusage.NewDiskUsage(".")
	// if usage.Available() < uint64(totalSize) {
	// 	return true, fmt.Errorf("not enough disk space")
	// }

	// c.spinner.Stop()
	action := "Accept"
	if c.Options.SendingText {
		action = "Display"
		fname = "text message"
		displayName = ""
	}
	required := !c.Options.NoPrompt || c.Options.Ask || senderInfo.Ask
	if required {
		output, colorEnabled := termui.Output(os.Stderr)
		if displayName != "" {
			fname = quotedFilename(displayName, colorEnabled)
		}
		choicePrompt := termui.PromptChoices("(Y/n)", colorEnabled)
		if c.Options.Ask || senderInfo.Ask {
			machID, _ := machineid.ID()
			fmt.Fprintf(output, "\rYour machine id is '%s'.\n%s %s (%s) from '%s'? %s ", machID, action, fname, utils.ByteCountDecimal(totalSize), senderInfo.MachineID, choicePrompt)
		} else {
			if c.TotalNumberFolders > 0 {
				fmt.Fprintf(output, "\r%s %s and %s (%s)? %s ", action, fname, folderName, utils.ByteCountDecimal(totalSize), choicePrompt)
			} else {
				fmt.Fprintf(output, "\r%s %s (%s)? %s ", action, fname, utils.ByteCountDecimal(totalSize), choicePrompt)
			}
		}
	} else {
		output, colorEnabled := termui.Output(os.Stderr)
		if displayName != "" {
			fname = quotedFilename(displayName, colorEnabled)
		}
		fmt.Fprintf(output, "\rReceiving %s (%s) \n", fname, utils.ByteCountDecimal(totalSize))
	}
	if required || c.Options.Prompt != nil {
		choice, errInput := c.answer(c.clientContext(), Question{
			Kind: QuestionAccept, Name: senderInfo.MachineID, Required: required,
			Files: slices.Clone(c.FilesToTransfer), EmptyFolders: len(c.EmptyFoldersToTransfer),
		})
		choice = strings.ToLower(choice)
		if errors.Is(errInput, context.Canceled) || errors.Is(errInput, context.DeadlineExceeded) {
			return true, errInput
		}
		if errInput != nil || (choice != "" && choice != "y" && choice != "yes") {
			err = message.Send(c.connection(0), c.Key, message.Message{
				Type:    message.TypeError,
				Message: "refusing files",
			})
			if err != nil {
				return false, err
			}
			return true, fmt.Errorf("refused files")
		}
	}
	output, _ := termui.Output(os.Stderr)
	fmt.Fprintf(output, "\nReceiving (%s)\n", c.transferDirection())

	if attempt := c.bundleState().attempt; attempt.pipelined() {
		if err = attempt.receiving.noteFolders(c.EmptyFoldersToTransfer); err != nil {
			return true, err
		}
	}
	for i := 0; i < len(c.EmptyFoldersToTransfer); i += 1 {
		root, rootErr := c.receiveFilesystem()
		if rootErr != nil {
			return false, rootErr
		}
		_, errExists := root.Stat(c.EmptyFoldersToTransfer[i].FolderRemote)
		if os.IsNotExist(errExists) {
			err = c.createEmptyFolder(i)
			if err != nil {
				return
			}
		} else {
			dir, openErr := root.Open(c.EmptyFoldersToTransfer[i].FolderRemote)
			isEmpty := openErr == nil && isEmptyDir(dir)
			if !isEmpty {
				log.Debug("asking to overwrite")
				output, colorEnabled := termui.Output(os.Stderr)
				fmt.Fprintf(output, "\n%s already has some content in it. \nDo you want to %s it with an empty folder? %s ",
					termui.Filename(c.EmptyFoldersToTransfer[i].FolderRemote, colorEnabled),
					termui.Warning("overwrite", colorEnabled),
					termui.PromptChoices("(y/N)", colorEnabled),
				)
				choice, inputErr := c.answer(c.clientContext(), Question{Kind: QuestionOverwrite, Name: c.EmptyFoldersToTransfer[i].FolderRemote, Required: true})
				if errors.Is(inputErr, context.Canceled) || errors.Is(inputErr, context.DeadlineExceeded) {
					return false, inputErr
				}
				choice = strings.ToLower(choice)
				if choice == "y" || choice == "yes" {
					err = c.createEmptyFolder(i)
					if err != nil {
						return
					}
				}
			}
		}
	}

	// if no files are to be transferred, then we can end the file transfer process
	if c.FilesToTransfer == nil {
		c.updateLifecycle(func(state *transferLifecycle) {
			state.Successful = true
			state.RecipientRequested = true
			state.FileTransferred = true
		})
		c.tailcat.terminal.Store(true)
		c.markTransferStarted()
		errStopTransfer := message.Send(c.connection(0), c.Key, message.Message{
			Type: message.TypeFinished,
		})
		if errStopTransfer != nil {
			err = errStopTransfer
		}
		// In the pipeline nobody answers the last message.
		done = c.pipelined()
	}
	if attempt := c.bundleState().attempt; attempt.pipelined() {
		if err = attempt.receiving.offer(senderInfo.Early); err != nil {
			return true, err
		}
	} else if senderInfo.Early != nil {
		return true, errors.New("the sender started the transfer without being asked")
	}
	log.Debug(c.FilesToTransfer)
	c.updateLifecycle(func(state *transferLifecycle) { state.FileInfoTransferred = true })
	c.markStartup("file-metadata-ready")
	return
}

func (c *Client) processMessagePake(m message.Message, attempt *transferAttemptState) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if c.stop.gui {
				log.Errorf("panic: %v", r)
				c.stop.Cancel()
			} else {
				panic(r)
			}
		}
	}()
	log.Debug("received pake payload")
	if !c.Options.IsSender {
		c.setReceiveStatus(receiveStatusAuthenticatingCode)
	}
	if handled, selectErr := c.selectPeerPake(m, attempt); handled || selectErr != nil {
		return selectErr
	}
	if c.answersEarlyPQ(m) {
		c.adoptEarlyPQ()
	}
	if err := c.requireTransferPakeVersion(m.Version); err != nil {
		return err
	}
	if c.transferPakeMode() == pakekey.ModePQ {
		return c.processMessagePQ(m, attempt)
	}
	// The sender chose SPAKE2: the PQ exchange in the offer ends here.
	c.dropEarlyPQ()
	c.recordPeerFeatures(m.Features)
	if c.pakeConfirmationPending || c.Key != nil {
		return pakeHandshakeError{err: fmt.Errorf("unexpected duplicate PAKE payload")}
	}

	var salt []byte
	if c.Options.IsSender {
		// initialize curve based on the recipient's choice
		c.pakeCurve = string(m.Bytes2)
		log.Debugf("using curve %s", c.pakeCurve)
		c.Pake, err = pakekey.Init(
			[]byte(c.pakePassphrase),
			1,
			c.pakeCurve,
			pakekey.PurposeTransfer,
			c.Options.RoomName,
		)
		if err != nil {
			log.Error(err)
			return pakeHandshakeError{err: err}
		}

		// update the pake
		c.pakeInitiator = append([]byte(nil), m.Bytes...)
		err = c.Pake.Update(m.Bytes)
		if err != nil {
			return pakeHandshakeError{err: err}
		}
		c.pakeResponder = append([]byte(nil), c.Pake.Bytes()...)

		// generate salt and send it back to recipient
		log.Debug("generating salt")
		salt = make([]byte, pakekey.SaltSize)
		if _, rerr := rand.Read(salt); rerr != nil {
			log.Errorf("can't generate random numbers: %v", rerr)
			return pakeHandshakeError{err: rerr}
		}
		if err = c.derivePakeKeys(salt); err != nil {
			return pakeHandshakeError{err: err}
		}
		c.pakeConfirmationPending = true
		c.openPipeline(attempt)
		log.Debug("sender sending pake+salt")
		err = message.Send(c.connection(0), nil, message.Message{
			Type:     message.TypePAKE,
			Version:  pakekey.ProtocolVersion,
			Bytes:    c.pakeResponder,
			Bytes2:   salt,
			Features: c.pakeFeatures(),
		})
		if err != nil {
			return pakeHandshakeError{err: err}
		}
	} else {
		if len(c.pakeInitiator) == 0 || c.pakeCurve == "" {
			return pakeHandshakeError{err: fmt.Errorf("PAKE response arrived before initialization")}
		}
		if len(m.Bytes2) != pakekey.SaltSize {
			return pakeHandshakeError{err: fmt.Errorf("invalid PAKE salt length %d", len(m.Bytes2))}
		}
		c.pakeResponder = append([]byte(nil), m.Bytes...)
		err = c.Pake.Update(m.Bytes)
		if err != nil {
			return pakeHandshakeError{err: err}
		}
		salt = append([]byte(nil), m.Bytes2...)
		if err = c.derivePakeKeys(salt); err != nil {
			return pakeHandshakeError{err: err}
		}
		c.pakeConfirmationPending = true
		c.openPipeline(attempt)
		err = message.Send(c.connection(0), nil, message.Message{
			Type:    message.TypePAKEConfirm,
			Version: pakekey.ProtocolVersion,
			Bytes:   c.pakeKeys.ConfirmationA,
		})
		if err != nil {
			return pakeHandshakeError{err: err}
		}
		return c.sendEarlySASInit(attempt)
	}
	return nil
}

func (c *Client) derivePakeKeys(salt []byte) error {
	sharedKey, err := c.Pake.SessionKey()
	if err != nil {
		return err
	}
	c.pakeKeys, err = pakekey.Derive(sharedKey, pakekey.Context{
		Purpose:   pakekey.PurposeTransfer,
		Room:      c.Options.RoomName,
		Curve:     c.pakeCurve,
		Initiator: c.pakeInitiator,
		Responder: c.pakeResponder,
		Salt:      salt,
	})
	if err != nil {
		return err
	}
	return nil
}

func (c *Client) processMessagePakeConfirm(m message.Message, attempt *transferAttemptState) error {
	if err := c.requireTransferPakeVersion(m.Version); err != nil {
		return err
	}
	if c.transferPakeMode() == pakekey.ModePQ && (len(m.Bytes2) != 0 || len(m.Features) != 0 || m.Num != 0 || m.Message != "") {
		return pakeHandshakeError{err: fmt.Errorf("invalid PQ key confirmation frame")}
	}
	if !c.pakeConfirmationPending || len(c.pakeKeys.EncryptionKey) == 0 || c.Key != nil {
		return pakeHandshakeError{err: fmt.Errorf("unexpected PAKE confirmation")}
	}

	if c.Options.IsSender {
		if !pakekey.Confirm(c.pakeKeys.ConfirmationA, m.Bytes) {
			return pakeHandshakeError{err: fmt.Errorf("recipient PAKE confirmation failed")}
		}
		if err := message.Send(c.connection(0), nil, message.Message{
			Type:    message.TypePAKEConfirm,
			Version: c.transferPakeVersion(),
			Bytes:   c.pakeKeys.ConfirmationB,
		}); err != nil {
			return pakeHandshakeError{err: err}
		}
	} else if !pakekey.Confirm(c.pakeKeys.ConfirmationB, m.Bytes) {
		return pakeHandshakeError{err: fmt.Errorf("sender PAKE confirmation failed")}
	}

	c.Key = append([]byte(nil), c.pakeKeys.EncryptionKey...)
	dataAEAD, err := crypt.NewAESGCM(c.Key)
	if err != nil {
		return pakeHandshakeError{err: err}
	}
	c.dataAEAD = dataAEAD
	if attempt.pipelined() {
		close(attempt.secured)
	}
	if attempt != nil {
		attempt.sas.root = c.pakeKeys.SASRoot
		attempt.sas.sessionID = c.pakeKeys.SessionID
	}
	c.pakeKeys = pakekey.Keys{}
	c.pakeConfirmationPending = false
	log.Debugf("peer PAKE confirmed using %s", c.transferPakeMode())
	c.markStartup("peer-pake-complete")
	return c.beginSAS(attempt)
}

// activateRelayDataChannels opens the data streams and lets the transfer go on
// meanwhile. Each stream takes a round trip to the relay, and the metadata
// and the first file request, which travel on the control stream, take longer
// than that: a stream that is still missing when the first chunk is due joins
// the transfer when it opens, as the streams of a relay ramp do. A stream that
// cannot be opened ends the attempt.
func (c *Client) activateRelayDataChannels(attempt *transferAttemptState) (err error) {
	c.selectedDataTransport.Store(selectedTransportRelay)
	attempt.finishTailcatSetup()
	if !attempt.pipelined() {
		// The pipeline has opened them during the key exchange.
		c.startRelayDataChannels(attempt)
	}
	return c.finishDataTransportActivation()
}

func (c *Client) startRelayDataChannels(attempt *transferAttemptState) {
	count := c.dataStreamCount()
	log.Debugf("opening %d QUIC data streams", count)
	indices := make([]int, count)
	for i := range indices {
		indices[i] = i
	}
	go func() {
		if err := c.openRelayChannels(attempt, indices, !c.Options.IsSender); err != nil {
			attempt.reportUnlessFinished(err)
		}
	}()
}

// reasonGrace is how long a stream that has ended waits for the control stream
// to say why.
const reasonGrace = time.Second

// reportUnlessFinished is report for work that may outlive the attempt: a
// failure that the end of the attempt causes is not an error of the transfer.
func (a *transferAttemptState) reportUnlessFinished(err error) {
	if isTransferDisconnectError(err) && a.ctx != nil {
		// A peer that gives up sends the reason and then closes its streams, and
		// the reason is on another stream than this one. A lost connection ends
		// the control stream, and with it the attempt, at the same moment.
		timer := time.NewTimer(reasonGrace)
		select {
		case <-a.ctx.Done():
		case <-timer.C:
		}
		timer.Stop()
	}
	a.dataMu.Lock()
	defer a.dataMu.Unlock()
	if !a.dataClosed {
		a.report(err)
	}
}

func (c *Client) openRelayDataChannels(attempt *transferAttemptState, indices []int, startReceive bool) (err error) {
	var wg sync.WaitGroup
	relayControlAddress, relayCapability := c.currentRelayControlRoute()
	if relayControlAddress == "" {
		relayControlAddress = c.Options.RelayAddress
	}
	relayControlAddress = normalizeRelayAddress(relayControlAddress)
	if _, _, err = net.SplitHostPort(relayControlAddress); err != nil {
		return fmt.Errorf("bad relay address %s: %w", relayControlAddress, err)
	}

	// The streams belong to this attempt: its end also ends the opening.
	dialContext := c.stop.ctx
	if attempt.ctx != nil {
		dialContext = attempt.ctx
	}
	errc := make(chan error, len(indices))
	wg.Add(len(indices))
	for _, index := range indices {
		if index < 0 || index >= quictransport.MaxStreams {
			wg.Done()
			errc <- fmt.Errorf("invalid relay data index %d", index)
			continue
		}
		go func(j int) {
			defer wg.Done()
			// Every data stream goes to the relay's single UDP port, on the
			// client's existing QUIC connection; room "<room>-<j>" pairs it
			// with the peer's stream j.
			server := relayControlAddress
			log.Debugf("opening data stream %d to %s", j, server)
			dataConn, _, _, fast, connErr := tcp.ConnectToTCPServerWithCapabilityContext(
				dialContext,
				server,
				c.Options.RelayPassword,
				fmt.Sprintf("%s-%d", c.Options.RoomName, j),
				relayCapability,
			)
			if connErr != nil {
				errc <- connErr
				return
			}
			attempt.dataMu.Lock()
			if attempt.dataClosed {
				attempt.dataMu.Unlock()
				dataConn.Close()
				return
			}
			installed := c.installRelayDataConnection(j+1, dataConn)
			attempt.dataMu.Unlock()
			if !installed {
				return
			}
			log.Debugf("data stream %d ready", j)
			if fast {
				log.Debugf("used fast relay admission on data stream %d", j)
			}
			if startReceive && !c.Options.IsSender {
				c.startReceiveData(j, dataConn, attempt)
			} else if attempt.sending != nil {
				c.startSendData(dataConn, attempt)
			} else if c.Options.IsSender {
				c.startLateSenderWorker(dataConn, attempt)
			}
		}(index)
	}
	wg.Wait()
	close(errc)
	for connectErr := range errc {
		if connectErr != nil {
			return fmt.Errorf("%w: could not open transfer streams: %v", ErrRelayConnection, connectErr)
		}
	}
	return nil
}

type tailcatListenResult struct {
	listener tailcatDataListener
	err      error
}

type tailcatDialResult struct {
	bundle *tailcatDataBundle
	err    error
}

// advertisedExternalIP is the address of this side that the peer displays.
func (c *Client) advertisedExternalIP() string {
	if observed := peerIP(c.ExternalIP); isPublicIP(observed) {
		return observed
	}
	return preferredPublicIP(c.ExternalIP, c.localAddresses())
}

// localAddresses lists the addresses of this machine. Windows needs tens of
// milliseconds for it, so the list is made once, and Send and Receive start
// on it while they connect.
func (c *Client) localAddresses() []string {
	c.localIPsOnce.Do(func() { c.localIPs, _ = utils.GetLocalIPs() })
	return c.localIPs
}

func (c *Client) sendExternalIP() error {
	log.Debug("sending external IP")
	return message.Send(c.connection(0), c.Key, message.Message{
		Type:    message.TypeExternalIP,
		Message: c.advertisedExternalIP(),
		Bytes:   c.pakeResponder,
	})
}

func (c *Client) finishDataTransportActivation() error {
	if !c.peerInlineMetadata {
		if !c.Options.IsSender {
			return c.sendExternalIP()
		}
		return nil
	}
	log.Debug("peer endpoint metadata will use existing transfer messages")
	c.updateLifecycle(func(state *transferLifecycle) { state.ChannelSecured = true })
	c.markStartup("transport-ready")
	if !c.Options.IsSender {
		c.setReceiveStatus(receiveStatusWaitingForFileList)
	}
	return nil
}

func (c *Client) processExternalIP(m message.Message) (done bool, err error) {
	log.Debug("received encrypted external endpoint metadata")
	if c.Options.IsSender {
		c.waitForExternalIP()
		advertisedIP := c.advertisedExternalIP()
		log.Debugf("advertising public IP: %s", advertisedIP)
		err = message.Send(c.connection(0), c.Key, message.Message{
			Type:    message.TypeExternalIP,
			Message: advertisedIP,
		})
		if err != nil {
			return true, err
		}
	}
	c.ExternalIPConnected = preferredPeerIP(c.ExternalIPConnected, m.Message)
	log.Debug("peer endpoint metadata exchange completed")
	c.updateLifecycle(func(state *transferLifecycle) { state.ChannelSecured = true })
	c.markStartup("transport-ready")
	if !c.Options.IsSender {
		c.setReceiveStatus(receiveStatusWaitingForFileList)
	}
	return
}

func (c *Client) processMessage(payload []byte, attempt *transferAttemptState) (done bool, err error) {
	// T2: the first message from the peer shows that the relay paired us.
	benchtiming.Mark("peer-first-message")
	m, err := message.Decode(c.Key, payload)
	if err != nil {
		err = fmt.Errorf("problem with decoding: %w", err)
		log.Debug(err)
		return
	}

	// Only PAKE setup and confirmation messages may be unencrypted.
	if m.Type != message.TypePAKE && m.Type != message.TypePAKEConfirm && m.Type != message.TypePAKESelect && c.Key == nil {
		err = fmt.Errorf("unencrypted communication rejected")
		done = true
		return
	}

	if attempt != nil && attempt.sas.started && !attempt.sas.complete {
		switch m.Type {
		case message.TypeSASInit, message.TypeSASReveal, message.TypeSASResult, message.TypeError:
		default:
			return true, errors.New("transfer message before SAS verification completed")
		}
	}

	if attempt.pipelined() {
		switch m.Type {
		case message.TypeRecipientReady, message.TypeCloseSender, message.TypeCloseRecipient, message.TypeFilePrepared,
			message.TypeBundleRequest, message.TypeBundleOffer, message.TypeBundleReady, message.TypeBundleDone, message.TypeBundleClosed:
			return false, fmt.Errorf("%s message in a pipelined transfer", m.Type)
		}
	}
	if c.bundleState().lifecycle.ActiveID != 0 {
		switch m.Type {
		case message.TypeFinished, message.TypeRecipientReady, message.TypeCloseSender, message.TypeCloseRecipient:
			return false, errors.New("legacy transfer message during active bundle")
		}
	}
	switch m.Type {
	case message.TypeSASInit, message.TypeSASReveal, message.TypeSASResult:
		err = c.processSASMessage(m, attempt)
	case message.TypeBundleRequest, message.TypeBundleOffer, message.TypeBundleReady, message.TypeBundleDone, message.TypeBundleClosed:
		err = bundleVisibleError(c.processBundleMessage(m, attempt))
	case message.TypePull:
		if attempt == nil || attempt.sending == nil || !c.lifecycleSnapshot().FileInfoTransferred {
			return true, errors.New("unexpected request for data")
		}
		return false, attempt.sending.pull(m)
	case message.TypeFileHashes:
		if attempt == nil || attempt.receiving == nil || !c.lifecycleSnapshot().FileInfoTransferred {
			return true, errors.New("unexpected file hashes")
		}
		return false, attempt.receiving.addHashes(m)
	case message.TypeFinished:
		if attempt.pipelined() && !c.Options.IsSender {
			return true, errors.New("the sender ended the transfer, which is up to the receiver")
		}
		if !attempt.pipelined() {
			err = message.Send(c.connection(0), c.Key, message.Message{
				Type: message.TypeFinished,
			})
		}
		done = true
		c.updateLifecycle(func(state *transferLifecycle) { state.Successful = true })
		c.tailcat.terminal.Store(true)
		return
	case message.TypePAKESelect:
		err = c.processMessagePakeSelect(m)
	case message.TypePAKE:
		err = c.processMessagePake(m, attempt)
		if err != nil {
			log.Debug(err)
		}
	case message.TypePAKEConfirm:
		err = c.processMessagePakeConfirm(m, attempt)
		if err != nil {
			log.Debug(err)
		}
	case message.TypeTailcatOffer:
		err = c.processTailcatOffer(m, attempt)
	case message.TypeTailcatStatus:
		err = c.processUnexpectedTailcatStatus(m)
	case message.TypeTransportSelect:
		err = c.processTransportSelect(m, attempt)
	case message.TypeExternalIP:
		done, err = c.processExternalIP(m)
	case message.TypeError:
		// c.spinner.Stop()
		log.Trace("Peer initiates interruption of my loops and goroutines")
		c.stop.Cancel()
		fmt.Print("\r")
		err = fmt.Errorf("peer error: %s", m.Message)
		return true, err
	case message.TypeFileInfo:
		done, err = c.processMessageFileInfo(m)
	case message.TypeFileInfoStart:
		err = c.processMessageFileInfoStart(m)
	case message.TypeFileInfoBatch:
		err = c.processMessageFileInfoBatch(m)
	case message.TypeFileInfoEnd:
		done, err = c.processMessageFileInfoEnd(m)
	case message.TypeFilePrepared:
		err = c.processMessageFilePrepared(m)
	case message.TypeExactHashRequest:
		err = c.processExactHashRequest(m)
	case message.TypeExactHashResult:
		err = c.processExactHashResult(m)
	case message.TypeRelayStandby:
		err = c.processRelayStandby(attempt)
	case message.TypeRelayRamp:
		err = c.processRelayRamp(attempt)
	case message.TypeRecipientReady:
		var remoteFile RemoteFileRequest
		err = json.Unmarshal(m.Bytes, &remoteFile)
		if err != nil {
			return
		}
		if remoteFile.FilesToTransferCurrentNum < 0 || remoteFile.FilesToTransferCurrentNum >= len(c.FilesToTransfer) {
			err = fmt.Errorf("invalid recipient file index %d", remoteFile.FilesToTransferCurrentNum)
			return
		}
		c.peerReconnectVersion = remoteFile.ReconnectVersion
		c.peerPerFileCompression = supportsFeature(remoteFile.Features, perFileCompressionFeature)
		if c.peerInlineMetadata {
			c.ExternalIPConnected = preferredPeerIP(c.ExternalIPConnected, remoteFile.ExternalIP)
		}
		c.FilesToTransferCurrentNum = remoteFile.FilesToTransferCurrentNum
		c.CurrentFileChunkRanges = remoteFile.CurrentFileChunkRanges
		c.CurrentFileChunkCount = utils.ChunkRangesCount(
			c.CurrentFileChunkRanges,
			c.FilesToTransfer[c.FilesToTransferCurrentNum].Size,
			int64(c.chunkSize()),
		)
		log.Debugf("current file has %d requested chunks", c.CurrentFileChunkCount)
		c.updateLifecycle(func(state *transferLifecycle) { state.RecipientRequested = true })
		c.markTransferStarted()

		if c.Options.Ask {
			output, colorEnabled := termui.Output(os.Stderr)
			fmt.Fprintf(output, "Send to machine '%s'? %s ",
				remoteFile.MachineID,
				termui.PromptChoices("(Y/n)", colorEnabled),
			)
			choice, errInput := c.answer(c.clientContext(), Question{Kind: QuestionSend, Name: remoteFile.MachineID, Required: true})
			choice = strings.ToLower(choice)
			if errors.Is(errInput, context.Canceled) || errors.Is(errInput, context.DeadlineExceeded) {
				done = true
				err = errInput
				return
			}
			if errInput != nil || (choice != "" && choice != "y" && choice != "yes") {
				err = message.Send(c.connection(0), c.Key, message.Message{
					Type:    message.TypeError,
					Message: "refusing files",
				})
				done = true
				return
			}
		}
	case message.TypeCloseSender:
		c.finishProgress()
		log.Debug("close-sender received...")
		c.updateLifecycle(func(state *transferLifecycle) {
			state.FileTransferred = false
			state.RecipientRequested = false
		})
		log.Debug("sending close-recipient")
		err = message.Send(c.connection(0), c.Key, message.Message{
			Type: message.TypeCloseRecipient,
		})
	case message.TypeCloseRecipient:
		c.updateLifecycle(func(state *transferLifecycle) {
			state.FileTransferred = false
			state.RecipientRequested = false
		})
	}
	if err != nil {
		log.Debugf("got error from processing message: %v", c.redactError(err))
		return
	}
	err = c.updateState(attempt)
	if err != nil {
		log.Debugf("got error from updating state: %v", c.redactError(err))
		return
	}
	return
}

func (c *Client) updateIfSenderChannelSecured() (err error) {
	state := c.lifecycleSnapshot()
	if c.Options.IsSender && state.ChannelSecured && !state.FileInfoTransferred {
		var files []FileInfo
		var missing []int
		var early *dataUnit
		pipelined := c.pipelined()
		if pipelined {
			if err := c.waitForFilesListed(c.stop.ctx); err != nil {
				return err
			}
			files, missing = c.preparation.list(c)
			c.listLacksHashes.Store(len(missing) > 0)
			if !c.activeTransferStarted() {
				// After a reconnect the receiver has the first files already.
				early = firstUnit(files)
			}
		} else {
			if err := c.waitForFilesReady(c.stop.ctx); err != nil {
				return err
			}
			if failure, ok := c.preparationErr.Load().(preparationFailure); ok {
				return failure.err
			}
			if err := c.finalizeHashNegotiation(); err != nil {
				return err
			}
			files = c.FilesToTransfer
		}
		machID, _ := machineid.ID()
		nextReconnectRoom := ""
		externalIP := ""
		if c.peerInlineMetadata {
			externalIP = c.advertisedExternalIP()
		}
		if c.reconnectVersion >= ReconnectVersion {
			nextReconnectRoom, err = generateReconnectRoom()
			if err != nil {
				return
			}
			c.nextReconnectRoom = nextReconnectRoom
		}
		err = c.sendSenderInfo(SenderInfo{
			FilesToTransfer:        files,
			EmptyFoldersToTransfer: c.EmptyFoldersToTransfer,
			MachineID:              machID,
			ExternalIP:             externalIP,
			Ask:                    c.Options.Ask,
			TotalNumberFolders:     c.TotalNumberFolders,
			SendingText:            c.Options.SendingText,
			NoCompress:             c.Options.NoCompress,
			HashAlgorithm:          c.Options.HashAlgorithm,
			ReconnectVersion:       c.reconnectVersion,
			NextReconnectRoom:      nextReconnectRoom,
			Features:               c.senderManifestFeatures(),
			BundleLimits:           c.senderBundleLimits(),
			Early:                  early,
		})
		if err != nil {
			log.Error(err)
			return
		}

		c.updateLifecycle(func(state *transferLifecycle) { state.FileInfoTransferred = true })
		if pipelined {
			c.bundleState().attempt.sending.start(early, missing)
		} else if c.progressiveHashActive() {
			c.startRemainingFilePreparation()
		}
	}
	return
}

// The control owner holds receiveMutex while installing the next file handle.
func (c *Client) recipientInitializeFile() (err error) {
	// start initiating the process to receive a new file
	log.Debugf("working on file %d", c.FilesToTransferCurrentNum)

	// recipient sets the file
	folderRemote, pathToFile, err := normalizeReceiveFilePath(
		c.FilesToTransfer[c.FilesToTransferCurrentNum].FolderRemote,
		c.FilesToTransfer[c.FilesToTransferCurrentNum].Name,
	)
	if err != nil {
		return
	}
	c.FilesToTransfer[c.FilesToTransferCurrentNum].FolderRemote = folderRemote
	c.FilesToTransfer[c.FilesToTransferCurrentNum].Name = path.Base(pathToFile)
	folderForFile, _ := filepath.Split(pathToFile)
	folderForFileBase := filepath.Base(folderForFile)
	root, err := c.receiveFilesystem()
	if err != nil {
		return err
	}
	if folderForFileBase != "." && folderForFileBase != "" {
		if err := root.MkdirAll(folderForFile, os.ModePerm); err != nil {
			log.Errorf("can't create %s: %v", folderForFile, err)
			return err
		}
	}
	var errOpen error
	c.CurrentFile, errOpen = root.OpenFile(
		pathToFile,
		os.O_RDWR, 0o666)
	var truncate bool // default false
	c.CurrentFileChunkRanges = []int64{}
	if errOpen == nil {
		stat, _ := c.CurrentFile.Stat()
		truncate = stat.Size() != c.FilesToTransfer[c.FilesToTransferCurrentNum].Size
		if !truncate {
			// recipient requests the file and chunks (if empty, then should receive all chunks)
			// TODO: determine the missing chunks
			c.CurrentFileChunkRanges = utils.MissingChunksFile(
				c.CurrentFile,
				c.FilesToTransfer[c.FilesToTransferCurrentNum].Size,
				c.chunkSize(),
			)
		}
	} else {
		c.CurrentFile, errOpen = root.OpenFile(pathToFile, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o666)
		if errOpen != nil {
			errOpen = fmt.Errorf("could not create %s: %w", pathToFile, errOpen)
			log.Error(errOpen)
			return errOpen
		}
		errChmod := c.CurrentFile.Chmod(c.FilesToTransfer[c.FilesToTransferCurrentNum].Mode.Perm())
		if errChmod != nil {
			log.Error(errChmod)
		}
		truncate = true
	}
	if truncate {
		err := c.CurrentFile.Truncate(c.FilesToTransfer[c.FilesToTransferCurrentNum].Size)
		if err != nil {
			err = fmt.Errorf("could not truncate %s: %w", pathToFile, err)
			log.Error(err)
			return err
		}
	}
	c.markFileWrittenByReceiver(c.FilesToTransferCurrentNum)
	return
}

func (c *Client) recipientGetFileReady(finished bool) (err error) {
	if finished {
		// Every requested file is complete and its hash checked.
		benchtiming.Mark("transfer-verified")
		benchtiming.Flush()
		// TODO: do the last finishing stuff
		log.Debug("finished")
		err = message.Send(c.connection(0), c.Key, message.Message{
			Type: message.TypeFinished,
		})
		if err != nil {
			return
		}
		c.updateLifecycle(func(state *transferLifecycle) { state.Successful = true })
		c.tailcat.terminal.Store(true)
		c.FilesHasFinished[c.FilesToTransferCurrentNum] = struct{}{}
		return
	}

	c.receiveMutex.Lock()
	err = c.recipientInitializeFile()
	if err == nil {
		c.TotalSent = 0
		c.TotalChunksTransferred = 0
		c.CurrentFileIsClosed = false
	}
	c.receiveMutex.Unlock()
	if err != nil {
		return err
	}
	machID, _ := machineid.ID()
	externalIP := ""
	if c.peerInlineMetadata {
		externalIP = c.advertisedExternalIP()
	}
	bRequest, _ := json.Marshal(RemoteFileRequest{
		CurrentFileChunkRanges:    c.CurrentFileChunkRanges,
		FilesToTransferCurrentNum: c.FilesToTransferCurrentNum,
		MachineID:                 machID,
		ExternalIP:                externalIP,
		ReconnectVersion:          c.reconnectVersion,
		Features:                  []string{perFileCompressionFeature},
	})
	c.CurrentFileChunkCount = utils.ChunkRangesCount(
		c.CurrentFileChunkRanges,
		c.FilesToTransfer[c.FilesToTransferCurrentNum].Size,
		int64(c.chunkSize()),
	)

	if !finished {
		// setup the progressbar
		c.setBar()
	}

	log.Debugf("sending recipient ready with %d chunks", c.CurrentFileChunkCount)
	c.markStartup("recipient-ready")
	err = message.Send(c.connection(0), c.Key, message.Message{
		Type:  message.TypeRecipientReady,
		Bytes: bRequest,
	})
	if err != nil {
		return
	}
	c.updateLifecycle(func(state *transferLifecycle) { state.RecipientRequested = true })
	c.markTransferStarted()
	return
}

func formatDescription(description string) string {
	return termui.FitProgressDescription(description)
}

func (c *Client) createEmptyFileAndFinish(fileInfo FileInfo, i int) (err error) {
	log.Debugf("touching file with folder / name")
	folderRemote, pathToFile, err := normalizeReceiveFilePath(fileInfo.FolderRemote, fileInfo.Name)
	if err != nil {
		return
	}
	fileInfo.FolderRemote = folderRemote
	fileInfo.Name = path.Base(pathToFile)
	root, err := c.receiveFilesystem()
	if err != nil {
		return err
	}
	if err = root.MkdirAll(fileInfo.FolderRemote, os.ModePerm); err != nil {
		log.Error(err)
		return err
	}
	if fileInfo.Symlink != "" {
		if err = validateReceiveSymlinkTarget(fileInfo.FolderRemote, fileInfo.Symlink); err != nil {
			return
		}
		log.Debug("creating symlink")
		// remove symlink if it exists
		if _, errExists := root.Lstat(pathToFile); errExists == nil {
			if err = root.Remove(pathToFile); err != nil {
				return err
			}
		}
		err = root.Symlink(fileInfo.Symlink, pathToFile)
		if err != nil {
			return
		}
	} else {
		emptyFile, errCreate := root.OpenFile(pathToFile, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o666)
		if errCreate != nil {
			log.Error(errCreate)
			err = errCreate
			return
		}
		if errChmod := emptyFile.Chmod(fileInfo.Mode.Perm()); errChmod != nil {
			log.Error(errChmod)
		}
		emptyFile.Close()
	}
	// setup the progressbar
	description := fmt.Sprintf("%-*s", c.longestFilename, c.FilesToTransfer[i].Name)
	if len(c.FilesToTransfer) == 1 {
		description = c.FilesToTransfer[i].Name
		// description = ""
	} else {
		description = " " + description
	}
	c.setProgressBar(c.newProgressBar(1, formatDescription(description), 0))
	c.finishProgress()
	c.markFileWrittenByReceiver(i)
	return
}

func (c *Client) markFileWrittenByReceiver(index int) {
	if c.filesWrittenByReceiver == nil {
		c.filesWrittenByReceiver = make(map[int]struct{})
	}
	c.filesWrittenByReceiver[index] = struct{}{}
}

func (c *Client) receiverWroteFile(index int) bool {
	if index < 0 || index >= len(c.FilesToTransfer) {
		return false
	}
	_, wrote := c.filesWrittenByReceiver[index]
	return wrote
}

var receiveFileHash = utils.HashOpenFileCtx
var receiveOverwriteInput = utils.GetInputContext

// hashReceiveFile hashes name, a path in the receive folder, through the
// receive root, so it reads the same file croc writes even if the folder is
// replaced on disk.
func (c *Client) hashReceiveFile(ctx context.Context, name string, algorithm string, hash func(context.Context, *os.File, string, ...bool) ([]byte, error)) ([]byte, error) {
	root, err := c.receiveFilesystem()
	if err != nil {
		return nil, err
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return hash(ctx, f, algorithm, !c.Options.SendingText)
}

func (c *Client) askReceiveOverwrite(ctx context.Context, root *receivefs.Root, fileInfo FileInfo, resumable bool) (bool, error) {
	action := "Overwrite"
	promptDetail := ""
	promptSpacing := " "
	if resumable {
		var missingRanges []int64 // nil counts every chunk as missing, as for a file that cannot be opened
		if existing, err := root.Open(path.Join(fileInfo.FolderRemote, fileInfo.Name)); err == nil {
			missingRanges = utils.MissingChunksFile(existing, fileInfo.Size, c.chunkSize())
			existing.Close()
		}
		missingBytes := utils.ChunkRangesBytes(
			missingRanges,
			fileInfo.Size,
			int64(c.chunkSize()),
		)
		percentDone := 100 - float64(missingBytes)/float64(fileInfo.Size)*100
		if percentDone < 99 {
			action = "Resume"
			promptDetail = fmt.Sprintf(" (%2.1f%%)", percentDone)
			promptSpacing = "   "
		}
	}

	log.Debug("asking to overwrite")
	output, colorEnabled := termui.Output(os.Stderr)
	styledAction := termui.Warning(action, colorEnabled)
	styledChoice := termui.PromptChoices("(y/N)", colorEnabled)
	if action == "Resume" {
		styledAction = action
	}
	destination := path.Join(fileInfo.FolderRemote, fileInfo.Name)
	fmt.Fprintf(output, "\n%s %s%s? %s%s(use --overwrite to omit) ",
		styledAction,
		quotedFilename(destination, colorEnabled),
		promptDetail,
		styledChoice,
		promptSpacing,
	)
	read := receiveOverwriteInput
	if c.Options.Prompt != nil {
		read = func(ctx context.Context, _ string) (string, error) {
			return c.answer(ctx, Question{Kind: QuestionOverwrite, Name: destination, Required: true})
		}
	}
	choice, inputErr := read(ctx, "")
	if errors.Is(inputErr, context.Canceled) || errors.Is(inputErr, context.DeadlineExceeded) {
		return false, inputErr
	}
	choice = strings.ToLower(choice)
	if choice != "y" && choice != "yes" {
		fmt.Fprintf(output, "Skipping %s\n", quotedFilename(destination, colorEnabled))
		return false, nil
	}
	return true, nil
}

func (c *Client) updateIfRecipientHasFileInfo() (err error) {
	state := c.lifecycleSnapshot()
	if c.bundleState().lifecycle.ActiveID != 0 {
		return nil
	}
	if c.Options.IsSender || !state.FileInfoTransferred || state.RecipientRequested {
		return
	}
	if c.bundleSessionEligible() {
		return c.requestNextBundleUnit()
	}
	for i, file := range c.FilesToTransfer {
		if i < c.FilesToTransferCurrentNum {
			continue
		}
		decision, err := c.preflightReceiveFile(i)
		if err != nil {
			return err
		}
		if decision.pending {
			return nil
		}
		if !decision.requested {
			continue
		}
		file = c.FilesToTransfer[i]
		if file.Size == 0 || file.Symlink != "" {
			if err := c.createEmptyFileAndFinish(file, i); err != nil {
				return err
			}
			c.FilesHasFinished[i] = struct{}{}
			c.numberOfTransferredFiles++
			continue
		}
		c.FilesToTransferCurrentNum = i
		c.numberOfTransferredFiles++
		folder, _ := filepath.Split(file.FolderRemote)
		if folder != c.LastFolder && !c.Options.SendingText && folder != "./" {
			output, color := termui.Output(os.Stderr)
			fmt.Fprintf(output, "\r%s\n", termui.Filename(folder, color))
		}
		c.LastFolder = folder
		return c.recipientGetFileReady(false)
	}
	return c.recipientGetFileReady(true)
}

func (c *Client) fmtPrintUpdate() {
	c.finishedNum++
	if display := c.progressDisplaySnapshot(); display != nil {
		display.completeFile(c.finishedNum)
		return
	}
	if c.TotalNumberOfContents > 1 {
		output, colorEnabled := termui.Output(os.Stderr)
		fmt.Fprintln(output, termui.Success(fmt.Sprintf(" %d/%d", c.finishedNum, c.TotalNumberOfContents), colorEnabled))
	} else {
		fmt.Fprintf(os.Stderr, "\n")
	}
}

func (c *Client) updateState(attempt *transferAttemptState) (err error) {
	err = c.updateIfSenderChannelSecured()
	if err != nil {
		return
	}

	if attempt != nil && attempt.receiving != nil {
		// The control loop goes on with the pipeline.
		attempt.receiving.signal()
		return nil
	}
	err = c.updateIfRecipientHasFileInfo()
	if err != nil {
		return
	}

	state := c.lifecycleSnapshot()
	if c.Options.IsSender && state.RecipientRequested && !state.FileTransferred {
		log.Debug("start sending data!")

		c.startSendProgress()

		c.updateLifecycle(func(state *transferLifecycle) { state.FileTransferred = true })
		c.markTransferStarted()
		// setup the progressbar
		c.setBar()
		c.mutex.Lock()
		c.TotalSent = 0
		c.mutex.Unlock()
		c.CurrentFileIsClosed = false
		log.Debug("beginning sending comms")
		pathToFile := path.Join(
			c.FilesToTransfer[c.FilesToTransferCurrentNum].FolderSource,
			c.FilesToTransfer[c.FilesToTransferCurrentNum].Name,
		)
		if err = c.validateSourceUnchanged(c.FilesToTransferCurrentNum); err != nil {
			return err
		}
		c.fread, err = os.Open(pathToFile)
		c.numfinished = 0
		if err != nil {
			return
		}
		c.startSenderChunkQueue(attempt, c.fread)
	}
	return
}

func (c *Client) setBar() {
	description := fmt.Sprintf("%-*s", c.longestFilename, c.FilesToTransfer[c.FilesToTransferCurrentNum].Name)
	folder, _ := filepath.Split(c.FilesToTransfer[c.FilesToTransferCurrentNum].FolderRemote)
	if folder == "./" {
		description = c.FilesToTransfer[c.FilesToTransferCurrentNum].Name
	} else if !c.Options.IsSender {
		description = " " + description
	}
	c.setProgressBar(c.newProgressBar(
		c.FilesToTransfer[c.FilesToTransferCurrentNum].Size,
		formatDescription(description),
		100*time.Millisecond,
	))
	byteToDo := utils.ChunkRangesBytes(
		c.CurrentFileChunkRanges,
		c.FilesToTransfer[c.FilesToTransferCurrentNum].Size,
		int64(c.chunkSize()),
	)
	if byteToDo > 0 {
		bytesDone := c.FilesToTransfer[c.FilesToTransferCurrentNum].Size - byteToDo
		log.Debug(byteToDo)
		log.Debug(c.FilesToTransfer[c.FilesToTransferCurrentNum].Size)
		log.Debug(bytesDone)
		if bytesDone > 0 {
			c.addProgress(bytesDone)
		}
	}
}

func (c *Client) receiveData(i int, dataConn *comm.Comm, attempt *transferAttemptState) {
	defer func() {
		if r := recover(); r != nil {
			attempt.report(fmt.Errorf("receive data panic: %v", r))
		}
	}()
	log.Tracef("%d receiving data", i)
	var receiveBuffer []byte
	var decompressedBuffer []byte
	for {
		data, err := dataConn.ReceiveInto(receiveBuffer)
		if err != nil {
			if c.selectedDataTransport.Load() == selectedTransportTailcat && c.tailcat.terminal.Load() && tailcattransport.IsExpectedClose(err) {
				return
			}
			if c.ctxErr() == nil {
				if c.activeTransferStarted() {
					attempt.reportUnlessFinished(transferDisconnectError{err: err})
				} else if c.selectedDataTransport.Load() == selectedTransportTailcat {
					attempt.report(c.tailcatError("data connection", err, ""))
				}
			}
			return
		}
		receiveBuffer = data
		if bytes.Equal(data, []byte{1}) {
			log.Trace("got ping")
			continue
		}

		if c.dataAEAD == nil {
			attempt.report(fmt.Errorf("data cipher is not initialized"))
			return
		}
		data, err = crypt.DecryptAEADInPlace(data, c.dataAEAD)
		if err != nil {
			attempt.report(err)
			return
		}
		c.markStartup("first-decrypted-data-byte")
		if unit := attempt.bundles.receive.Load(); unit != nil {
			if unit.compressed {
				data, err = compress.DecompressTo(decompressedBuffer, data, maxDecompressedChunkSize)
				if err != nil {
					attempt.report(err)
					return
				}
				decompressedBuffer = data
			}
			if err = unit.accept(data, attempt); err != nil {
				attempt.report(err)
				return
			}
			continue
		}
		maxChunkFrame := int64(c.chunkSize()) + 8
		if c.currentFileUsesCompression() {
			data, err = compress.DecompressTo(decompressedBuffer, data, maxChunkFrame)
			if err != nil {
				attempt.report(fmt.Errorf("decompress data chunk: %w", err))
				return
			}
			decompressedBuffer = data
		}
		if len(data) < 9 || int64(len(data)) > maxChunkFrame {
			attempt.report(fmt.Errorf("invalid data chunk size: %d", len(data)))
			return
		}

		// get position
		position := binary.LittleEndian.Uint64(data[:8])
		fileSize := c.FilesToTransfer[c.FilesToTransferCurrentNum].Size
		if err = chunkFits(fileSize, position, len(data)-8); err != nil {
			attempt.report(fmt.Errorf("invalid data chunk bounds: %w", err))
			return
		}
		positionInt64 := int64(position)

		c.receiveMutex.Lock()
		if c.CurrentFileIsClosed || c.CurrentFile == nil {
			c.receiveMutex.Unlock()
			log.Tracef("was closed %d", i)
			return
		}
		if err := c.ctxErr(); err != nil {
			c.CurrentFileIsClosed = true
			file := c.CurrentFile
			c.receiveMutex.Unlock()
			log.Tracef("stopping: %v", err)
			if err := file.Close(); err != nil {
				log.Tracef("closing %s: %v", file.Name(), err)
			} else {
				log.Tracef("Successful closing %s", file.Name())
			}
			log.Tracef("sending close-sender")
			if sendErr := message.Send(c.connection(0), c.Key, message.Message{
				Type: message.TypeCloseSender,
			}); sendErr != nil {
				log.Tracef("sending close-sender: %v", sendErr)
			}
			return
		}
		receiveFile := c.CurrentFile
		c.receiveMutex.Unlock()

		// os.File supports concurrent WriteAt calls. Keep disk I/O outside the
		// state lock so all relay connections can write in parallel.
		_, err = receiveFile.WriteAt(data[8:], positionInt64)
		if err != nil {
			attempt.report(err)
			return
		}

		c.receiveMutex.Lock()
		if c.CurrentFileIsClosed || c.CurrentFile != receiveFile {
			c.receiveMutex.Unlock()
			return
		}
		c.TotalSent += int64(len(data[8:]))
		c.TotalChunksTransferred++
		finished := c.TotalChunksTransferred == c.CurrentFileChunkCount ||
			c.TotalSent == c.FilesToTransfer[c.FilesToTransferCurrentNum].Size
		if finished {
			c.CurrentFileIsClosed = true
		}
		c.receiveMutex.Unlock()
		// H4 of the benchmark: the time between consecutive chunk completions.
		benchtiming.Record("chunk-done")

		c.addProgress(int64(len(data[8:])))
		if finished {
			benchtiming.MarkEach("last-byte-written")
			log.Debug("finished receiving!")
			if err = receiveFile.Close(); err != nil {
				log.Debugf("error closing %s: %v", receiveFile.Name(), err)
			} else {
				log.Debugf("Successful closing %s", receiveFile.Name())
			}
			if c.Options.Stdout || c.Options.SendingText {
				pathToFile := path.Join(
					c.FilesToTransfer[c.FilesToTransferCurrentNum].FolderRemote,
					c.FilesToTransfer[c.FilesToTransferCurrentNum].Name,
				)
				root, rootErr := c.receiveFilesystem()
				if rootErr != nil {
					attempt.report(rootErr)
					return
				}
				file, openErr := root.Open(pathToFile)
				if openErr != nil {
					attempt.report(openErr)
					return
				}
				b, readErr := io.ReadAll(file)
				closeErr := file.Close()
				if readErr != nil {
					attempt.report(readErr)
					return
				}
				if closeErr != nil {
					attempt.report(closeErr)
					return
				}
				fmt.Print(string(b))
			}
			log.Debug("sending close-sender")
			err = message.Send(c.connection(0), c.Key, message.Message{
				Type: message.TypeCloseSender,
			})
			if err != nil {
				if c.ctxErr() == nil {
					attempt.reportUnlessFinished(transferDisconnectError{err: err})
				}
				return
			}
		}
	}
}

func chunkFits(size int64, position uint64, payloadLength int) error {
	if size < 0 {
		return fmt.Errorf("negative declared file size: %d", size)
	}
	if position > math.MaxInt64 {
		return fmt.Errorf("chunk position overflows int64: %d", position)
	}
	positionInt64 := int64(position)
	if positionInt64 < 0 || positionInt64 > size {
		return fmt.Errorf("chunk position %d exceeds declared file size %d", position, size)
	}
	if payloadLength < 0 || int64(payloadLength) > size-positionInt64 {
		return fmt.Errorf("chunk ending at %d exceeds declared file size %d", position+uint64(max(payloadLength, 0)), size)
	}
	return nil
}

func (c *Client) sendData(i int, dataConn *comm.Comm, fread *os.File, queue *requestedChunkQueue, attempt *transferAttemptState) {
	defer func() {
		if r := recover(); r != nil {
			attempt.report(fmt.Errorf("send data panic: %v", r))
		}
		log.Debugf("finished with %d", i)
	}()

	payload := make([]byte, 8+queue.chunkSize())
	var encryptedBuffer []byte
	var compressedBuffer []byte
	for {
		if err := c.ctxErr(); err != nil {
			log.Tracef("stopping send %d: %v", i, err)
			return
		}
		if attempt.ctx != nil && attempt.ctx.Err() != nil {
			return
		}
		readingPos, ok := queue.claim()
		if !ok {
			return
		}

		n, errRead := fread.ReadAt(payload[8:], readingPos)
		if n == 0 {
			if attempt.ctx != nil && attempt.ctx.Err() != nil {
				return
			}
			if errRead == nil {
				errRead = io.ErrUnexpectedEOF
			}
			attempt.report(errRead)
			return
		}
		if c.limiter != nil {
			r := c.limiter.ReserveN(time.Now(), n)
			log.Debugf("Limiting Upload for %d", r.Delay())
			timer := time.NewTimer(r.Delay())
			select {
			case <-timer.C:
			case <-c.stop.ctx.Done():
				r.Cancel()
				timer.Stop()
				return
			case <-attempt.contextDone():
				r.Cancel()
				timer.Stop()
				return
			}
		}
		if n > 0 {
			binary.LittleEndian.PutUint64(payload[:8], uint64(readingPos))
			plain := payload[:8+n]
			var dataToSend []byte
			var err error
			if queue.compressed {
				compressedBuffer = compress.CompressTo(compressedBuffer, plain)
				dataToSend, err = crypt.EncryptAEADTo(encryptedBuffer, compressedBuffer, c.dataAEAD)
			} else {
				dataToSend, err = crypt.EncryptAEADTo(encryptedBuffer, plain, c.dataAEAD)
			}
			if err != nil {
				attempt.report(err)
				return
			}
			encryptedBuffer = dataToSend
			// T4 of the benchmark: the first data byte leaves the sender.
			benchtiming.Mark("first-data-send")
			if err = dataConn.Send(dataToSend); err != nil {
				if c.ctxErr() == nil {
					attempt.reportUnlessFinished(transferDisconnectError{err: err})
				}
				return
			}
			if queue.progress != nil {
				queue.progress(readingPos, n)
			} else {
				c.addProgress(int64(n))
			}
			c.mutex.Lock()
			c.TotalSent += int64(n)
			c.mutex.Unlock()
			queue.complete()
		}

		if errRead != nil {
			if attempt.ctx != nil && attempt.ctx.Err() != nil {
				return
			}
			if errRead == io.EOF {
				break
			}
			attempt.report(errRead)
			return
		}
	}
}

// isExecutableInPath checks for the availability of an executable
func isExecutableInPath(executableName string) bool {
	_, err := exec.LookPath(executableName)
	return err == nil
}

// copyToClipboard tries to send the code to the operating system clipboard
func copyToClipboard(str string, quiet bool, extendedClipboard bool) bool {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	// Windows should always have clip.exe in PATH by default
	case "windows":
		cmd = exec.Command("clip")
	// MacOS uses pbcopy
	case "darwin":
		cmd = exec.Command("pbcopy")
	// These Unix-like systems are likely using Xorg(with xclip or xsel) or Wayland(with wl-copy or waycopy)
	case "linux", "android", "hurd", "freebsd", "openbsd", "netbsd", "dragonfly", "solaris", "illumos", "plan9":
		if os.Getenv("XDG_SESSION_TYPE") == "wayland" { // Wayland running
			if isExecutableInPath("wl-copy") {
				cmd = exec.Command("wl-copy")
			} else if isExecutableInPath("waycopy") {
				cmd = exec.Command("waycopy")
			}
		} else if os.Getenv("XDG_SESSION_TYPE") == "x11" || os.Getenv("XDG_SESSION_TYPE") == "xorg" { // Xorg running
			if isExecutableInPath("xclip") {
				cmd = exec.Command("xclip", "-selection", "clipboard")
			} else if isExecutableInPath("xsel") {
				cmd = exec.Command("xsel", "-b")
			}
		} else if isExecutableInPath("termux-clipboard-set") {
			cmd = exec.Command("termux-clipboard-set")
		}
	default:
		return false
	}
	// Nothing has been found
	if cmd == nil {
		return false
	}
	// Sending stdin into the available clipboard program
	cmd.Stdin = bytes.NewReader([]byte(str))
	if err := cmd.Run(); err != nil {
		log.Debugf("error copying to clipboard: %v", err)
		return false
	}
	if !quiet {
		output, colorEnabled := termui.Output(os.Stderr)
		if extendedClipboard {
			fmt.Fprintln(output, termui.Success("Command copied to clipboard!", colorEnabled))
		} else {
			fmt.Fprintln(output, termui.Success("Code copied to clipboard!", colorEnabled))
		}
	}
	return true
}

// CopyToClipboard copies a croc share value using the platform clipboard helper.
func CopyToClipboard(value string, quiet bool, extended bool) {
	copyToClipboard(value, quiet, extended)
}

// parseUploadLimit parses a --throttleUpload value such as "500k" into bytes
// per second. The optional suffix k, m or g (any case) multiplies by 1024,
// 1024^2 or 1024^3.
func parseUploadLimit(value string) (int64, error) {
	number := value
	multiplier := int64(1)
	switch value[len(value)-1] {
	case 'k', 'K':
		multiplier = 1024
	case 'm', 'M':
		multiplier = 1024 * 1024
	case 'g', 'G':
		multiplier = 1024 * 1024 * 1024
	}
	if multiplier != 1 {
		number = value[:len(value)-1]
	}
	limit, err := strconv.ParseInt(number, 10, 64)
	if err != nil || limit <= 0 || limit > math.MaxInt64/multiplier {
		return 0, fmt.Errorf("invalid upload limit %q: use a positive whole number with an optional k, m or g suffix, e.g. 500k", value)
	}
	return limit * multiplier, nil
}
