//go:build livebench

package livestream

// SkipMediaCrypto makes v count video from the clear packet headers without
// checking signatures or decrypting, and drop audio. It exists only in
// builds with the livebench tag: the load test uses it for most of its
// simulated viewers, so that the test host's CPU goes to the relay.
func SkipMediaCrypto(v *Viewer) { v.discard.Store(true) }
