package croc

import (
	"os"
	"testing"

	"github.com/schollz/croc/v11/src/quictransport"
)

// TestMain gives every relay started by these tests one throw-away
// certificate and makes every client trust exactly that certificate by its
// SHA-256 pin, as a user would with --relay-cert-sha256.
func TestMain(m *testing.M) {
	cert, err := quictransport.GenerateSelfSigned("127.0.0.1", "localhost")
	if err != nil {
		panic(err)
	}
	quictransport.SetDefaultServerCertificate(cert)
	quictransport.SetDefaultTrust(quictransport.Trust{Pins: []string{quictransport.Fingerprint(cert.Certificate[0])}})
	os.Exit(m.Run())
}
