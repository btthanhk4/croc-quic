package quictransport

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

// Trust says how a client authenticates the relay's TLS certificate. With no
// field set the relay must present a certificate that chains to the system
// roots (trust mode 1). CAFile adds a private CA (mode 2 and the lab's dev CA,
// mode 3). Pins accepts only a leaf certificate whose SHA-256 digest matches
// one of the pins (mode 2, the fingerprint printed by `croc relay`). There is
// deliberately no option that skips verification.
type Trust struct {
	// CAFile is a PEM file with one or more CA certificates. When set, these
	// CAs replace the system roots.
	CAFile string
	// Pins are SHA-256 digests (hex, colons optional) of accepted relay leaf
	// certificates.
	Pins []string
	// KeyLogFile, if set, receives TLS secrets in NSS key log format so that
	// Wireshark can decrypt a capture. Only an explicit flag sets it.
	KeyLogFile string
}

// IsZero reports whether no trust option was configured.
func (t Trust) IsZero() bool {
	return t.CAFile == "" && len(t.Pins) == 0 && t.KeyLogFile == ""
}

var (
	defaultTrustMu sync.RWMutex
	defaultTrust   Trust
)

// SetDefaultTrust replaces the trust used by dialers created without explicit
// trust options. Production code never calls it; tests use it to trust their
// throw-away relay certificate.
func SetDefaultTrust(t Trust) {
	defaultTrustMu.Lock()
	defaultTrust = t
	defaultTrustMu.Unlock()
}

// DefaultTrust returns the trust used when no trust option was configured.
func DefaultTrust() Trust {
	defaultTrustMu.RLock()
	defer defaultTrustMu.RUnlock()
	return defaultTrust
}

// NormalizePin validates a SHA-256 certificate fingerprint and returns it as
// 64 lowercase hex characters. It accepts an optional "sha256:" prefix and
// colon-separated bytes, as printed by `croc relay` and by openssl.
func NormalizePin(pin string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(pin))
	p = strings.TrimPrefix(p, "sha256:")
	p = strings.TrimPrefix(p, "sha256 fingerprint=")
	p = strings.ReplaceAll(p, ":", "")
	if len(p) != 64 {
		return "", fmt.Errorf("relay certificate pin must be a SHA-256 digest (64 hex characters), got %d characters", len(p))
	}
	if _, err := hex.DecodeString(p); err != nil {
		return "", fmt.Errorf("relay certificate pin is not hex: %w", err)
	}
	return p, nil
}

// ParsePins splits a comma-separated list of pins and normalizes each one.
func ParsePins(list string) ([]string, error) {
	var pins []string
	for item := range strings.SplitSeq(list, ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}
		pin, err := NormalizePin(item)
		if err != nil {
			return nil, err
		}
		pins = append(pins, pin)
	}
	return pins, nil
}

// Fingerprint returns the SHA-256 digest of a DER certificate as lowercase hex.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// FormatFingerprint inserts colons between bytes for display.
func FormatFingerprint(hexDigest string) string {
	var b strings.Builder
	for i := 0; i+2 <= len(hexDigest); i += 2 {
		if i > 0 {
			b.WriteByte(':')
		}
		b.WriteString(strings.ToUpper(hexDigest[i : i+2]))
	}
	return b.String()
}

// clientTLSConfig builds the TLS 1.3 client configuration for one relay.
// serverName is the host name (or IP literal) the certificate must match.
func (t Trust) clientTLSConfig(serverName string) (*tls.Config, error) {
	conf := &tls.Config{
		MinVersion: tls.VersionTLS13,
		NextProtos: []string{ALPN},
		ServerName: serverName,
		// No ClientSessionCache: no session resumption, therefore no 0-RTT.
	}
	var roots *x509.CertPool
	if t.CAFile != "" {
		pemBytes, err := os.ReadFile(t.CAFile)
		if err != nil {
			return nil, fmt.Errorf("read relay CA file: %w", err)
		}
		roots = x509.NewCertPool()
		if !roots.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("relay CA file %s contains no PEM certificate", t.CAFile)
		}
		conf.RootCAs = roots
	}
	if t.KeyLogFile != "" {
		f, err := os.OpenFile(t.KeyLogFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			return nil, fmt.Errorf("open TLS key log file: %w", err)
		}
		conf.KeyLogWriter = f
	}
	if len(t.Pins) == 0 {
		return conf, nil
	}
	pins := make(map[string]struct{}, len(t.Pins))
	for _, pin := range t.Pins {
		normalized, err := NormalizePin(pin)
		if err != nil {
			return nil, err
		}
		pins[normalized] = struct{}{}
	}
	// Pin mode. The pinned certificate is usually self-signed, which the
	// standard chain verification rejects before any callback runs, so the
	// standard check is replaced by VerifyConnection below. Verification is
	// not skipped: the handshake fails unless the leaf certificate's SHA-256
	// digest equals a pin, the certificate is within its validity period, and
	// (when a CA file is also given) it chains to that CA and matches the name.
	conf.InsecureSkipVerify = true
	conf.VerifyConnection = func(cs tls.ConnectionState) error {
		return verifyPinned(cs, pins, roots, serverName, time.Now())
	}
	return conf, nil
}

func verifyPinned(cs tls.ConnectionState, pins map[string]struct{}, roots *x509.CertPool, serverName string, now time.Time) error {
	if len(cs.PeerCertificates) == 0 {
		return errors.New("relay presented no certificate")
	}
	leaf := cs.PeerCertificates[0]
	if now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) {
		return fmt.Errorf("relay certificate is outside its validity period (%s to %s)", leaf.NotBefore.Format(time.RFC3339), leaf.NotAfter.Format(time.RFC3339))
	}
	if roots != nil {
		intermediates := x509.NewCertPool()
		for _, cert := range cs.PeerCertificates[1:] {
			intermediates.AddCert(cert)
		}
		if _, err := leaf.Verify(x509.VerifyOptions{
			Roots:         roots,
			Intermediates: intermediates,
			DNSName:       serverName,
			CurrentTime:   now,
			KeyUsages:     []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		}); err != nil {
			return fmt.Errorf("relay certificate does not chain to the configured CA: %w", err)
		}
	}
	got := Fingerprint(leaf.Raw)
	if _, ok := pins[got]; !ok {
		return fmt.Errorf("relay certificate fingerprint %s does not match the configured --relay-cert-sha256", FormatFingerprint(got))
	}
	return nil
}

// ServerTLSConfig returns the relay's TLS 1.3 configuration.
func ServerTLSConfig(cert tls.Certificate) *tls.Config {
	return &tls.Config{
		MinVersion:   tls.VersionTLS13,
		NextProtos:   []string{ALPN},
		Certificates: []tls.Certificate{cert},
	}
}

// LoadServerCertificate loads a PEM certificate chain and its private key.
func LoadServerCertificate(certFile, keyFile string) (tls.Certificate, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("load relay TLS certificate: %w", err)
	}
	if cert.Leaf == nil && len(cert.Certificate) > 0 {
		cert.Leaf, err = x509.ParseCertificate(cert.Certificate[0])
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("parse relay TLS certificate: %w", err)
		}
	}
	return cert, nil
}

// GenerateSelfSigned creates a throw-away ECDSA P-256 certificate for the
// given host names and IP addresses (plus localhost and the loopback
// addresses). Clients can trust it only through its fingerprint (pin mode).
func GenerateSelfSigned(hosts ...string) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "croc-quic relay"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	for _, host := range hosts {
		if host == "" {
			continue
		}
		if ip := net.ParseIP(host); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, host)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: leaf}, nil
}

var (
	defaultServerCertMu sync.Mutex
	defaultServerCert   *tls.Certificate
)

// SetDefaultServerCertificate makes relays started without --tls-cert use
// cert instead of generating their own. Tests use it so that every relay in
// the test process presents one known certificate.
func SetDefaultServerCertificate(cert tls.Certificate) {
	defaultServerCertMu.Lock()
	defaultServerCert = &cert
	defaultServerCertMu.Unlock()
}

// DefaultServerCertificate returns the certificate set with
// SetDefaultServerCertificate, or generates a new self-signed one.
func DefaultServerCertificate(hosts ...string) (cert tls.Certificate, generated bool, err error) {
	defaultServerCertMu.Lock()
	defer defaultServerCertMu.Unlock()
	if defaultServerCert != nil {
		return *defaultServerCert, false, nil
	}
	cert, err = GenerateSelfSigned(hosts...)
	return cert, true, err
}

// closeKeyLog closes a key log writer opened by clientTLSConfig.
func closeKeyLog(conf *tls.Config) {
	if conf == nil || conf.KeyLogWriter == nil {
		return
	}
	if closer, ok := conf.KeyLogWriter.(io.Closer); ok {
		_ = closer.Close()
	}
}
