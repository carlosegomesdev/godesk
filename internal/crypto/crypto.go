package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"sync"

	"godesk/internal/protocol"

	"golang.org/x/crypto/nacl/box"
	"golang.org/x/crypto/nacl/secretbox"
)

const (
	KeySize      = 32
	NonceSize    = 24
	SignatureLen = ed25519.SignatureSize
	KxVersion0   = uint32(0)
	KxVersion1   = uint32(1)
)

var (
	ErrInvalidSignature = errors.New("crypto: ed25519 signature verification failed")
	ErrInvalidKeyLength = errors.New("crypto: invalid key length")
	ErrDecryptFailed    = errors.New("crypto: nacl decryption failed")
)

// Identity holds a persistent Ed25519 keypair matching RustDesk's sodiumoxide::crypto::sign keypair.
type Identity struct {
	PublicKey  ed25519.PublicKey
	PrivateKey ed25519.PrivateKey
}

// GenerateIdentity creates a fresh Ed25519 identity keypair.
func GenerateIdentity() (*Identity, error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &Identity{PublicKey: pub, PrivateKey: priv}, nil
}

// IdentityFromBase64 loads an Ed25519 private key (64 bytes, libsodium/Go format) from base64.
func IdentityFromBase64(b64Priv string) (*Identity, error) {
	raw, err := base64.StdEncoding.DecodeString(b64Priv)
	if err != nil {
		return nil, err
	}
	if len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("%w: got %d bytes, want %d", ErrInvalidKeyLength, len(raw), ed25519.PrivateKeySize)
	}
	priv := ed25519.PrivateKey(raw)
	pub := priv.Public().(ed25519.PublicKey)
	return &Identity{PublicKey: pub, PrivateKey: priv}, nil
}

func (id *Identity) PublicKeyBase64() string {
	return base64.StdEncoding.EncodeToString(id.PublicKey)
}

func (id *Identity) PrivateKeyBase64() string {
	return base64.StdEncoding.EncodeToString(id.PrivateKey)
}

// SignAttached mimics sodiumoxide::crypto::sign::sign: [64-byte signature || payload].
func SignAttached(payload []byte, priv ed25519.PrivateKey) []byte {
	sig := ed25519.Sign(priv, payload)
	out := make([]byte, len(sig)+len(payload))
	copy(out, sig)
	copy(out[len(sig):], payload)
	return out
}

// VerifyAttached mimics sodiumoxide::crypto::sign::verify.
func VerifyAttached(signed []byte, pub ed25519.PublicKey) ([]byte, error) {
	if len(pub) != ed25519.PublicKeySize {
		return nil, ErrInvalidKeyLength
	}
	if len(signed) < SignatureLen {
		return nil, ErrInvalidSignature
	}
	sig := signed[:SignatureLen]
	payload := signed[SignatureLen:]
	if !ed25519.Verify(pub, payload, sig) {
		return nil, ErrInvalidSignature
	}
	return payload, nil
}

// SignIdPk serializes IdPk and signs it with the host's Ed25519 key (for Message.SignedId).
func SignIdPk(id string, boxPub [KeySize]byte, kxVersion uint32, priv ed25519.PrivateKey) []byte {
	idpk := &protocol.IdPk{
		ID:        id,
		PK:        boxPub[:],
		KxVersion: kxVersion,
	}
	return SignAttached(idpk.Marshal(), priv)
}

// VerifyIdPk verifies a signed IdPk blob using the signer's Ed25519 public key.
func VerifyIdPk(signed []byte, pub ed25519.PublicKey) (*protocol.IdPk, error) {
	payload, err := VerifyAttached(signed, pub)
	if err != nil {
		return nil, err
	}
	idpk, err := protocol.UnmarshalIdPk(payload)
	if err != nil {
		return nil, err
	}
	if len(idpk.PK) != KeySize {
		return nil, ErrInvalidKeyLength
	}
	return idpk, nil
}

// ParseUnsignedIdPk extracts the IdPk payload without verifying against a root key
// (useful for TOFU / self-hosted direct connections when no rendezvous PK is pinned).
func ParseUnsignedIdPk(signed []byte) (*protocol.IdPk, error) {
	if len(signed) < SignatureLen {
		return nil, ErrInvalidSignature
	}
	idpk, err := protocol.UnmarshalIdPk(signed[SignatureLen:])
	if err != nil {
		return nil, err
	}
	if len(idpk.PK) != KeySize {
		return nil, ErrInvalidKeyLength
	}
	return idpk, nil
}

// GenerateBoxKeypair creates an ephemeral Curve25519 keypair for NaCl Box handshake.
func GenerateBoxKeypair() (pub, priv [KeySize]byte, err error) {
	p, s, err := box.GenerateKey(rand.Reader)
	if err != nil {
		return pub, priv, err
	}
	return *p, *s, nil
}

// CreateSymmetricKeyMsg matches src/common.rs:create_symmetric_key_msg:
// generates ephemeral X25519 keypair + 32-byte symmetric key, seals key with zero 24-byte nonce.
func CreateSymmetricKeyMsg(theirPub [KeySize]byte) (asymmetricPub []byte, sealedKey []byte, symKey [KeySize]byte, err error) {
	ourPub, ourPriv, err := GenerateBoxKeypair()
	if err != nil {
		return nil, nil, symKey, err
	}
	if _, err = io.ReadFull(rand.Reader, symKey[:]); err != nil {
		return nil, nil, symKey, err
	}
	var zeroNonce [NonceSize]byte
	sealed := box.Seal(nil, symKey[:], &zeroNonce, &theirPub, &ourPriv)
	pubCopy := make([]byte, KeySize)
	copy(pubCopy, ourPub[:])
	return pubCopy, sealed, symKey, nil
}

// DecodeSymmetricKeyMsg matches hbb_common::tcp::Encrypt::decode on the host side.
func DecodeSymmetricKeyMsg(sealedKey, theirPub []byte, ourPriv [KeySize]byte) ([KeySize]byte, error) {
	var symKey [KeySize]byte
	if len(theirPub) != KeySize {
		return symKey, ErrInvalidKeyLength
	}
	var peerPub [KeySize]byte
	copy(peerPub[:], theirPub)
	var zeroNonce [NonceSize]byte
	plain, ok := box.Open(nil, sealedKey, &zeroNonce, &peerPub, &ourPriv)
	if !ok || len(plain) != KeySize {
		return symKey, ErrDecryptFailed
	}
	copy(symKey[:], plain)
	return symKey, nil
}

// KxTranscript captures handshake inputs for directional key derivation in kx_version >= 1.
type KxTranscript struct {
	InitiatorPK []byte
	ResponderPK []byte
	Advertised  uint32
	Picked      uint32
}

// StreamCipher implements RustDesk's stateful NaCl SecretBox (XSalsa20-Poly1305) stream encryption.
type StreamCipher struct {
	sendMu  sync.Mutex
	recvMu  sync.Mutex
	sendKey [KeySize]byte
	recvKey [KeySize]byte
	sendSeq uint64
	recvSeq uint64
}

// NewStreamCipher creates a StreamCipher.
// For kx_version == 0, both directions share the raw symmetric key (classic RustDesk scheme).
// For kx_version >= 1, separate send/recv keys are derived from the handshake transcript.
func NewStreamCipher(key [KeySize]byte, isInitiator bool, transcript *KxTranscript) *StreamCipher {
	if transcript == nil || transcript.Picked == KxVersion0 {
		return &StreamCipher{
			sendKey: key,
			recvKey: key,
		}
	}
	c2s := deriveDirectionalKey(key, "c2s", transcript)
	s2c := deriveDirectionalKey(key, "s2c", transcript)
	if isInitiator {
		return &StreamCipher{sendKey: c2s, recvKey: s2c}
	}
	return &StreamCipher{sendKey: s2c, recvKey: c2s}
}

func deriveDirectionalKey(master [KeySize]byte, dir string, t *KxTranscript) [KeySize]byte {
	h := sha256.New()
	h.Write([]byte("rustdesk-kx-v1:"))
	h.Write([]byte(dir))
	h.Write(master[:])
	h.Write(t.InitiatorPK)
	h.Write(t.ResponderPK)
	var buf [8]byte
	binary.LittleEndian.PutUint32(buf[0:4], t.Advertised)
	binary.LittleEndian.PutUint32(buf[4:8], t.Picked)
	h.Write(buf[:])
	var out [KeySize]byte
	copy(out[:], h.Sum(nil))
	return out
}

func seqNonce(seq uint64) [NonceSize]byte {
	var nonce [NonceSize]byte
	binary.LittleEndian.PutUint64(nonce[:8], seq)
	return nonce
}

// Encrypt encrypts one frame and increments sendSeq monotonically.
func (c *StreamCipher) Encrypt(plain []byte) []byte {
	c.sendMu.Lock()
	c.sendSeq++
	nonce := seqNonce(c.sendSeq)
	c.sendMu.Unlock()
	return secretbox.Seal(nil, plain, &nonce, &c.sendKey)
}

// Decrypt decrypts one frame and increments recvSeq monotonically.
func (c *StreamCipher) Decrypt(ciphertext []byte) ([]byte, error) {
	c.recvMu.Lock()
	c.recvSeq++
	nonce := seqNonce(c.recvSeq)
	c.recvMu.Unlock()
	plain, ok := secretbox.Open(nil, ciphertext, &nonce, &c.recvKey)
	if !ok {
		return nil, ErrDecryptFailed
	}
	return plain, nil
}

// HashPassword implements RustDesk's two-stage salted SHA-256 password hash:
//   h1 = SHA256(password || salt)
//   h2 = SHA256(h1 || challenge)
func HashPassword(password, salt, challenge string) []byte {
	h1 := sha256.New()
	h1.Write([]byte(password))
	h1.Write([]byte(salt))
	stage1 := h1.Sum(nil)

	h2 := sha256.New()
	h2.Write(stage1)
	h2.Write([]byte(challenge))
	return h2.Sum(nil)
}

// VerifyPassword validates a client's LoginRequest.Password in constant time.
func VerifyPassword(expectedPassword, salt, challenge string, received []byte) bool {
	if expectedPassword == "" || len(received) != sha256.Size {
		return false
	}
	expected := HashPassword(expectedPassword, salt, challenge)
	return subtle.ConstantTimeCompare(expected, received) == 1
}

// RandomAlphaNum generates a cryptographically random alphanumeric string.
func RandomAlphaNum(length int) string {
	const charset = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	out := make([]byte, length)
	max := big.NewInt(int64(len(charset)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			out[i] = charset[i%len(charset)]
			continue
		}
		out[i] = charset[n.Int64()]
	}
	return string(out)
}

// GeneratePeerID generates a 9-digit RustDesk-style numeric peer ID.
func GeneratePeerID() string {
	const digits = "0123456789"
	out := make([]byte, 9)
	max := big.NewInt(10)
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			out[i] = '1'
			continue
		}
		d := n.Int64()
		if i == 0 && d == 0 {
			d = 1
		}
		out[i] = digits[d]
	}
	return string(out)
}

// GenerateUUIDv4 creates a standard RFC 4122 UUID v4 string (used for relay pairing).
func GenerateUUIDv4() string {
	var b [16]byte
	_, _ = io.ReadFull(rand.Reader, b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
