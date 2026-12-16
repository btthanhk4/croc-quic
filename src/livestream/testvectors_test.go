package livestream

// trackKeyVector and pinVector were computed with Go and checked against an
// independent HKDF-SHA256 and Ed25519 implementation (Python hmac/hashlib and
// the cryptography package): media key 32×0x01, session 16×0xab, epoch 1,
// streamer seed 32×0x07.
var trackKeyVector = [3]string{
	"87bff2aa4b7651c97cf02f0681ac517d63094a2742a96edf82ce2fcf12dbf30f",
	"f5884c7229fd6d757c76185230f47e5820236fe6aafe10b6edfb40848e2cecf1",
	"06c2ee9da1db18b26902d8cbbb11251df377279dd02ed47afd536edb906a7fa5",
}

const pinVector = "fe812c12f3ab4ce6"
