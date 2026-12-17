package tcp

import (
	"io"
	"testing"
)

// SetRelayTap makes every relay in this test binary pass the bytes it
// forwards through tap until the test ends: tap receives the destination of
// one copy direction and returns the writer the relay writes to instead.
// It is the relay hook of the AC-7 security tests (ac7_security_test.go).
func SetRelayTap(t testing.TB, tap func(io.Writer) io.Writer) {
	t.Helper()
	relayTap.Store(&tap)
	t.Cleanup(func() { relayTap.Store(nil) })
}

// WithoutDirectAdmission adds to an option what makes a relay behave like one
// older than direct admission, which knows only the PAKE handshake.
func WithoutDirectAdmission(option serverOptsFunc) serverOptsFunc {
	return func(s *server) error {
		s.noDirectAdmission = true
		return option(s)
	}
}
