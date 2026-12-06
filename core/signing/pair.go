package signing

import (
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/sha3"
	"encoding/hex"
	"fmt"

	"github.com/orilloai/placket/core/internal/shape"
)

// MLDSAContext is placket's ML-DSA context string for this protocol version: every ML-DSA-87
// signature of the mediator's is made and verified under it, and under no other (signing-5, record
// 0017).
const MLDSAContext = "placket/0.2"

// The sizes of an ML-DSA-87 public key and signature, in bytes (FIPS 204, table 2).
const (
	MLDSAPublicKeySize = mldsa.MLDSA87PublicKeySize
	MLDSASignatureSize = mldsa.MLDSA87SignatureSize
)

// MLDSAKeyIDPrefix starts the key id of an ML-DSA-87 key, the lowercase hex SHA-256 of its public
// key's bytes after it (receipt-1, record 0017).
const MLDSAKeyIDPrefix = "ml-dsa-87:"

// muBytes is the length of ML-DSA's message representative, mu (FIPS 204, algorithm 7).
const muBytes = 64

// The names of the two schemes, as a key record's members and a receipt's algorithms name them
// (signing-5, receipt-1).
const (
	AlgorithmEd25519 = "ed25519"
	AlgorithmMLDSA87 = "ml-dsa-87"
)

// A MuSigner signs for the ML-DSA-87 half of the mediator's pair (signing-5, record 0017): the core
// computes ML-DSA's 64-byte message representative, mu, with placket's context string, and asks the
// signer to sign it, so the private key need never be in the core's memory. PublicKey returns the
// ML-DSA-87 public key, 2,592 bytes; SignMu returns the 4,627-byte signature of mu by that key, as
// FIPS 204's ML-DSA.Sign_internal makes it, or an error. MLDSAKey is the one this module holds; a
// key manager that signs an external mu is another.
type MuSigner interface {
	PublicKey() []byte
	SignMu(mu []byte) ([]byte, error)
}

// An MLDSAKey is an ML-DSA-87 private key held in memory: the signer of a self-hoster, the tests and
// the vectors. It signs deterministically, so the core reads no randomness (record 0017). It prints
// as a fixed text under every format verb, and holds the key behind a function, as Key does.
type MLDSAKey struct {
	private func() *mldsa.PrivateKey
}

// NewMLDSAKey makes the ML-DSA-87 key whose seed is seed, 32 bytes (FIPS 204's xi).
func NewMLDSAKey(seed []byte) (MLDSAKey, error) {
	if len(seed) != mldsa.PrivateKeySize {
		return MLDSAKey{}, &Error{Code: CodeSeed}
	}
	private, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), seed)
	if err != nil {
		return MLDSAKey{}, &Error{Code: CodeSeed}
	}
	return MLDSAKey{private: func() *mldsa.PrivateKey { return private }}, nil
}

// PublicKey returns the key's ML-DSA-87 public key, or nil for the zero MLDSAKey.
func (k MLDSAKey) PublicKey() []byte {
	if k.private == nil {
		return nil
	}
	return k.private().PublicKey().Bytes()
}

// SignMu signs mu, 64 bytes, deterministically. A mu of any other length, or the zero MLDSAKey,
// signs nothing.
func (k MLDSAKey) SignMu(mu []byte) ([]byte, error) {
	if k.private == nil || len(mu) != muBytes {
		return nil, &Error{Code: CodeSigner}
	}
	sig, err := k.private().SignDeterministic(mu, crypto.MLDSAMu)
	if err != nil {
		return nil, &Error{Code: CodeSigner}
	}
	return sig, nil
}

// Format prints the MLDSAKey as a fixed text, whatever the verb (secrets-never-print).
func (k MLDSAKey) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte("signing.MLDSAKey")) }

// GoString prints the MLDSAKey as a fixed text (secrets-never-print).
func (k MLDSAKey) GoString() string { return "signing.MLDSAKey" }

// String prints the MLDSAKey as a fixed text (secrets-never-print).
func (k MLDSAKey) String() string { return "signing.MLDSAKey" }

// A Pair is the mediator's key pair (signing-5, record 0017): an Ed25519 key, whose reference names
// the mediator, and an ML-DSA-87 signer. It signs every receipt with both, over the same bytes. It
// prints as a fixed text under every format verb.
type Pair struct {
	ed     Key
	ml     MuSigner
	public *mldsa.PublicKey
}

// NewPair makes the pair of ed and ml. The zero Key is seed; a signer that is nil, or whose public key
// is no ML-DSA-87 key, is signer.
func NewPair(ed Key, ml MuSigner) (Pair, error) {
	if len(ed.bytes()) != ed25519.PrivateKeySize {
		return Pair{}, &Error{Code: CodeSeed}
	}
	if ml == nil {
		return Pair{}, &Error{Code: CodeSigner}
	}
	public, err := mldsa.NewPublicKey(mldsa.MLDSA87(), ml.PublicKey())
	if err != nil {
		return Pair{}, &Error{Code: CodeSigner}
	}
	return Pair{ed: ed, ml: ml, public: public}, nil
}

// Reference returns the actor reference of the pair's Ed25519 key, which names the mediator
// (signing-1). The zero Pair has none.
func (p Pair) Reference() string { return p.ed.Reference() }

// KeyID returns the key id of the pair's ML-DSA-87 key (receipt-1). The zero Pair has none.
func (p Pair) KeyID() string {
	if p.public == nil {
		return ""
	}
	return keyID(p.public.Bytes())
}

// keyID is ml-dsa-87: and the lowercase hex SHA-256 of an ML-DSA-87 public key's bytes.
func keyID(public []byte) string {
	sum := sha256.Sum256(public)
	return MLDSAKeyIDPrefix + hex.EncodeToString(sum[:])
}

// SignPayload signs payload under its payload type with both keys and returns the two signatures,
// Ed25519's 64 bytes and ML-DSA-87's 4,627, each over the same pre-authentication encoding
// (signing-2, signing-5). A payload type under https://placket.tech/ is type-uri (record 0015); a
// signer that fails is signer, and no signature is returned.
func (p Pair) SignPayload(payloadType string, payload []byte) (ed, ml []byte, err error) {
	if placketPayloadType(payloadType) {
		return nil, nil, &Error{Code: CodeTypeURI}
	}
	return p.sign(PAE(payloadType, payload))
}

// sign signs message with both keys. The ML-DSA signature the signer returns is checked as pure
// ML-DSA-87 under placket's context over message before it is used.
func (p Pair) sign(message []byte) ([]byte, []byte, error) {
	if len(p.ed.bytes()) != ed25519.PrivateKeySize || p.public == nil {
		return nil, nil, &Error{Code: CodeSeed}
	}
	ml, err := p.ml.SignMu(mu(p.public.Bytes(), message))
	if err != nil || !verifyMLDSA(p.public, message, ml) {
		return nil, nil, &Error{Code: CodeSigner}
	}
	return ed25519.Sign(p.ed.bytes(), message), ml, nil
}

// Record returns the pair's key record, signed by both keys, in canonical form (signing-5): actor,
// the Ed25519 key's reference; ml-dsa-87, the ML-DSA-87 public key in lowercase hex; and sig, the two
// signatures in lowercase hex over the record's signing bytes under TypeKeys.
func (p Pair) Record() ([]byte, error) {
	if p.public == nil {
		return nil, &Error{Code: CodeSeed}
	}
	body := shape.Object{"actor": p.Reference(), AlgorithmMLDSA87: hex.EncodeToString(p.public.Bytes())}
	ed, ml, err := p.sign(PAE(TypeKeys, shape.Encode(body)))
	if err != nil {
		return nil, err
	}
	body["sig"] = shape.Object{AlgorithmEd25519: hex.EncodeToString(ed), AlgorithmMLDSA87: hex.EncodeToString(ml)}
	return shape.Encode(body), nil
}

// Format prints the Pair as a fixed text, whatever the verb (secrets-never-print).
func (p Pair) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte("signing.Pair")) }

// GoString prints the Pair as a fixed text (secrets-never-print).
func (p Pair) GoString() string { return "signing.Pair" }

// String prints the Pair as a fixed text (secrets-never-print).
func (p Pair) String() string { return "signing.Pair" }

// Keys is a key record that read (signing-5): its two public keys, each of which signed it. Only
// ReadKeys makes one that holds keys; the zero Keys verifies nothing.
type Keys struct {
	actor  string
	ed     ed25519.PublicKey
	ml     *mldsa.PublicKey
	record []byte
}

// ReadKeys reads a key record (signing-5): bytes the canonical form accepts, an object of exactly
// actor, ml-dsa-87 and sig; actor an actor reference whose key can sign; ml-dsa-87 the 5,184
// lowercase hex digits of an ML-DSA-87 public key; sig an object of exactly ed25519, 128 lowercase hex
// digits, and ml-dsa-87, 9,254; and both signatures verify over the record's signing bytes under
// TypeKeys, each by its own key. Anything else reads as no key record.
func ReadKeys(record []byte) (Keys, bool) {
	v, c, err := shape.Decode(record)
	if err != nil {
		return Keys{}, false
	}
	o, ok := v.(shape.Object)
	if !ok || !shape.Only(o, "actor", AlgorithmMLDSA87, "sig") {
		return Keys{}, false
	}
	actor, _ := o["actor"].(string)
	ed, ok := ParseReference(actor)
	if !ok || !keySigns(ed) {
		return Keys{}, false
	}
	mlHex, _ := o[AlgorithmMLDSA87].(string)
	if len(mlHex) != 2*MLDSAPublicKeySize || !shape.LowerHex(mlHex) {
		return Keys{}, false
	}
	mlBytes, _ := hex.DecodeString(mlHex)
	ml, err := mldsa.NewPublicKey(mldsa.MLDSA87(), mlBytes)
	if err != nil {
		return Keys{}, false
	}
	sigs, ok := o["sig"].(shape.Object)
	if !ok || !shape.Only(sigs, AlgorithmEd25519, AlgorithmMLDSA87) {
		return Keys{}, false
	}
	edSig, ok := hexOf(sigs[AlgorithmEd25519], ed25519.SignatureSize)
	if !ok {
		return Keys{}, false
	}
	mlSig, ok := hexOf(sigs[AlgorithmMLDSA87], MLDSASignatureSize)
	if !ok {
		return Keys{}, false
	}
	delete(o, "sig")
	message := PAE(TypeKeys, shape.Encode(o))
	if !equation(ed, message, edSig) || !verifyMLDSA(ml, message, mlSig) {
		return Keys{}, false
	}
	return Keys{actor: actor, ed: ed, ml: ml, record: c}, true
}

// hexOf reads v as exactly n bytes in lowercase hex.
func hexOf(v any, n int) ([]byte, bool) {
	s, ok := v.(string)
	if !ok || len(s) != 2*n || !shape.LowerHex(s) {
		return nil, false
	}
	b, _ := hex.DecodeString(s)
	return b, true
}

// Reference returns the actor reference of the record's Ed25519 key, the mediator's (signing-1).
func (k Keys) Reference() string { return k.actor }

// KeyID returns the key id of the record's ML-DSA-87 key (receipt-1).
func (k Keys) KeyID() string {
	if k.ml == nil {
		return ""
	}
	return keyID(k.ml.Bytes())
}

// Record returns the canonical bytes of the key record.
func (k Keys) Record() []byte { return append([]byte(nil), k.record...) }

// VerifyPayload reports whether ed and ml are the record's two signatures of payload under its payload
// type: ed by its Ed25519 key, as signing-2 verifies it, and ml by its ML-DSA-87 key, as pure
// ML-DSA-87 under placket's context, over the same pre-authentication encoding (signing-5). A payload
// type under https://placket.tech/ verifies nothing (record 0015), and nor does the zero Keys.
func (k Keys) VerifyPayload(payloadType string, payload, ed, ml []byte) bool {
	if k.ml == nil || placketPayloadType(payloadType) {
		return false
	}
	message := PAE(payloadType, payload)
	return equation(k.ed, message, ed) && verifyMLDSA(k.ml, message, ml)
}

// mu is ML-DSA's message representative of message under the public key and placket's context
// (FIPS 204, algorithm 2 line 10 and algorithm 7 line 6): SHAKE256 of tr, the 64-byte SHAKE256 of
// the public key, followed by the byte 0, the context's length as one byte, the context and the
// message, 64 bytes long.
func mu(public, message []byte) []byte {
	tr := sha3.SumSHAKE256(public, muBytes)
	h := sha3.NewSHAKE256()
	_, _ = h.Write(tr)
	_, _ = h.Write([]byte{0, byte(len(MLDSAContext))})
	_, _ = h.Write([]byte(MLDSAContext))
	_, _ = h.Write(message)
	out := make([]byte, muBytes)
	_, _ = h.Read(out)
	return out
}

// verifyMLDSA reports whether sig is a pure ML-DSA-87 signature of message by public under placket's
// context (FIPS 204, algorithm 3).
func verifyMLDSA(public *mldsa.PublicKey, message, sig []byte) bool {
	if len(sig) != MLDSASignatureSize {
		return false
	}
	return mldsa.Verify(public, message, sig, &mldsa.Options{Context: MLDSAContext}) == nil
}
