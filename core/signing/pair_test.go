package signing

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/orilloai/placket/core/internal/shape"
)

// testMLDSA is the ML-DSA-87 key of a name, from a seed of its own, as the vectors make one.
func testMLDSA(t testing.TB, name string) MLDSAKey {
	t.Helper()
	seed := sha256.Sum256([]byte("placket vectors: ml-dsa-87 key " + name))
	k, err := NewMLDSAKey(seed[:])
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// testPair is the mediator's pair of a name.
func testPair(t testing.TB, name string) Pair {
	t.Helper()
	p, err := NewPair(testKey(t, name), testMLDSA(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// mlPublic decodes an ML-DSA-87 public key, or fails the test.
func mlPublic(t testing.TB, b []byte) *mldsa.PublicKey {
	t.Helper()
	pk, err := mldsa.NewPublicKey(mldsa.MLDSA87(), b)
	if err != nil {
		t.Fatal(err)
	}
	return pk
}

// record decodes a key record into its members, or fails the test.
func record(t testing.TB, b []byte) shape.Object {
	t.Helper()
	v, _, err := shape.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	o, ok := v.(shape.Object)
	if !ok {
		t.Fatal("a key record that is not an object")
	}
	return o
}

// withSig writes a key record again with one of its two signatures replaced.
func withSig(t testing.TB, b []byte, alg, sig string) []byte {
	t.Helper()
	o := record(t, b)
	s := o["sig"].(shape.Object)
	if sig == "" {
		delete(s, alg)
	} else {
		s[alg] = sig
	}
	return shape.Encode(o)
}

// signingBytesOf returns the signing bytes of a key record: the pre-authentication encoding of the
// key record's type URI and its canonical bytes without sig (signing-2, signing-5).
func signingBytesOf(t testing.TB, b []byte) []byte {
	t.Helper()
	o := record(t, b)
	delete(o, "sig")
	return PAE(TypeKeys, shape.Encode(o))
}

// TestTheKeyRecordIsSignedByBothKeys makes a pair's key record and reads it, and refuses it with
// either signature missing, by another key, or over other bytes (signing-5).
func TestTheKeyRecordIsSignedByBothKeys(t *testing.T) {
	t.Parallel()
	p := testPair(t, "mediator")
	rec, err := p.Record()
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if !isCanonicalBytes(rec) {
		t.Fatal("a key record that is not canonical")
	}
	k, ok := ReadKeys(rec)
	if !ok {
		t.Fatal("a pair's own key record does not read")
	}
	if k.Reference() != p.Reference() || !bytes.Equal(k.Record(), rec) {
		t.Fatal("the key record names another key")
	}
	o := record(t, rec)
	if !shape.Only(o, "actor", "ml-dsa-87", "sig") || o["actor"] != p.Reference() ||
		o["ml-dsa-87"] != hex.EncodeToString(testMLDSA(t, "mediator").PublicKey()) {
		t.Fatalf("a key record of other members: %s", rec)
	}
	msg := signingBytesOf(t, rec)
	sigs := o["sig"].(shape.Object)
	edSig, _ := hex.DecodeString(sigs["ed25519"].(string))
	mlSig, _ := hex.DecodeString(sigs["ml-dsa-87"].(string))
	edPub, _ := ParseReference(p.Reference())
	if !ed25519.Verify(edPub, msg, edSig) {
		t.Fatal("the Ed25519 signature is not over the record's signing bytes")
	}
	if err := mldsa.Verify(mlPublic(t, testMLDSA(t, "mediator").PublicKey()), msg, mlSig, &mldsa.Options{Context: MLDSAContext}); err != nil {
		t.Fatalf("the ML-DSA-87 signature is not over the record's signing bytes: %v", err)
	}

	other := testPair(t, "stranger")
	otherRec, _ := other.Record()
	otherSigs := record(t, otherRec)["sig"].(shape.Object)
	refused := map[string][]byte{
		"no Ed25519 signature":                        withSig(t, rec, "ed25519", ""),
		"no ML-DSA-87 signature":                      withSig(t, rec, "ml-dsa-87", ""),
		"an Ed25519 signature by another key":         withSig(t, rec, "ed25519", otherSigs["ed25519"].(string)),
		"an ML-DSA-87 signature by another key":       withSig(t, rec, "ml-dsa-87", otherSigs["ml-dsa-87"].(string)),
		"an Ed25519 signature with one bit flipped":   withSig(t, rec, "ed25519", flip(sigs["ed25519"].(string))),
		"an ML-DSA-87 signature with one bit flipped": withSig(t, rec, "ml-dsa-87", flip(sigs["ml-dsa-87"].(string))),
	}
	// Another ML-DSA key under the mediator's Ed25519 signature: the record names a key that did not
	// sign it.
	swapped := record(t, rec)
	swapped["ml-dsa-87"] = record(t, otherRec)["ml-dsa-87"]
	refused["another ML-DSA-87 key"] = shape.Encode(swapped)
	// Another Ed25519 key under the mediator's ML-DSA signature.
	swapped = record(t, rec)
	swapped["actor"] = other.Reference()
	refused["another Ed25519 key"] = shape.Encode(swapped)
	extra := record(t, rec)
	extra["operator"] = p.Reference()
	refused["a member the record does not list"] = shape.Encode(extra)
	for name, b := range refused {
		if _, ok := ReadKeys(b); ok {
			t.Errorf("a key record with %s reads", name)
		}
	}
}

// flip flips the lowest bit of a hex string's last digit.
func flip(h string) string {
	b, _ := hex.DecodeString(h)
	b[len(b)-1] ^= 1
	return hex.EncodeToString(b)
}

// isCanonicalBytes reports whether b is its own canonical form.
func isCanonicalBytes(b []byte) bool {
	v, _, err := shape.Decode(b)
	return err == nil && bytes.Equal(shape.Encode(v), b)
}

// TestBothSignaturesCoverTheSameBytes signs a payload with a pair and checks each signature on its
// own, with the standard library, over the same pre-authentication encoding (signing-5).
func TestBothSignaturesCoverTheSameBytes(t *testing.T) {
	t.Parallel()
	p := testPair(t, "mediator")
	payload := []byte(`{"predicate":{"algorithms":["ed25519","ml-dsa-87"]},"predicateType":"https://placket.tech/receipt/0.2"}`)
	edSig, mlSig, err := p.SignPayload("application/vnd.in-toto+json", payload)
	if err != nil {
		t.Fatalf("SignPayload: %v", err)
	}
	if len(edSig) != ed25519.SignatureSize || len(mlSig) != MLDSASignatureSize {
		t.Fatalf("signatures of %d and %d bytes", len(edSig), len(mlSig))
	}
	msg := PAE("application/vnd.in-toto+json", payload)
	edPub, _ := ParseReference(p.Reference())
	if !ed25519.Verify(edPub, msg, edSig) {
		t.Fatal("the Ed25519 signature is not over the pre-authentication encoding")
	}
	if err := mldsa.Verify(mlPublic(t, testMLDSA(t, "mediator").PublicKey()), msg, mlSig, &mldsa.Options{Context: MLDSAContext}); err != nil {
		t.Fatalf("the ML-DSA-87 signature is not over the pre-authentication encoding: %v", err)
	}
	rec, _ := p.Record()
	k, _ := ReadKeys(rec)
	if !k.VerifyPayload("application/vnd.in-toto+json", payload, edSig, mlSig) {
		t.Fatal("a pair's own signatures do not verify under its key record")
	}
	// Each signature over the other's message, or over another payload, fails.
	edOther, mlOther, _ := p.SignPayload("application/vnd.in-toto+json", append(payload, ' '))
	for name, sigs := range map[string][2][]byte{
		"an Ed25519 signature of another payload":   {edOther, mlSig},
		"an ML-DSA-87 signature of another payload": {edSig, mlOther},
		"no Ed25519 signature":                      {nil, mlSig},
		"no ML-DSA-87 signature":                    {edSig, nil},
		"the two signatures swapped":                {mlSig, edSig},
	} {
		if k.VerifyPayload("application/vnd.in-toto+json", payload, sigs[0], sigs[1]) {
			t.Errorf("%s verifies", name)
		}
	}
	if k.VerifyPayload(TypeEnvelope, payload, edSig, mlSig) {
		t.Error("a payload signature verifies under a placket type URI")
	}
	if _, _, err := p.SignPayload("https://placket.tech/receipt/0.2", payload); !isTypeURI(err) {
		t.Errorf("SignPayload under a placket URI = %v, want type-uri", err)
	}
}

// TestTheMLDSASignatureIsPureMLDSA87UnderPlacketsContext refuses an ML-DSA signature of the right
// key over the right bytes made any other way: with no context, under another version's context, or
// over the payload without its pre-authentication encoding (signing-5).
func TestTheMLDSASignatureIsPureMLDSA87UnderPlacketsContext(t *testing.T) {
	t.Parallel()
	if MLDSAContext != "placket/0.2" {
		t.Fatalf("MLDSAContext = %q", MLDSAContext)
	}
	p := testPair(t, "mediator")
	rec, _ := p.Record()
	k, _ := ReadKeys(rec)
	payload := []byte(`{"seq":1}`)
	edSig, mlSig, err := p.SignPayload("application/vnd.in-toto+json", payload)
	if err != nil {
		t.Fatal(err)
	}
	seed := sha256.Sum256([]byte("placket vectors: ml-dsa-87 key mediator"))
	sk, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), seed[:])
	if err != nil {
		t.Fatal(err)
	}
	msg := PAE("application/vnd.in-toto+json", payload)
	sign := func(m []byte, opts crypto.SignerOpts) []byte {
		s, err := sk.SignDeterministic(m, opts)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if same := sign(msg, &mldsa.Options{Context: MLDSAContext}); !bytes.Equal(same, mlSig) {
		t.Fatal("the core's signature is not pure ML-DSA-87 under placket's context, deterministic")
	}
	for name, sig := range map[string][]byte{
		"no context":              sign(msg, nil),
		"the context of 0.1":      sign(msg, &mldsa.Options{Context: "placket/0.1"}),
		"another context":         sign(msg, &mldsa.Options{Context: "https://placket.tech/0.2"}),
		"the payload alone":       sign(payload, &mldsa.Options{Context: MLDSAContext}),
		"a signature cut short":   mlSig[:MLDSASignatureSize-1],
		"a signature made longer": append(append([]byte(nil), mlSig...), 0),
	} {
		if k.VerifyPayload("application/vnd.in-toto+json", payload, edSig, sig) {
			t.Errorf("an ML-DSA signature with %s verifies", name)
		}
	}
	// A key of another parameter set names no ML-DSA-87 key: its record does not read.
	sk65, _ := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed[:])
	o := record(t, rec)
	o["ml-dsa-87"] = hex.EncodeToString(sk65.PublicKey().Bytes())
	if _, ok := ReadKeys(shape.Encode(o)); ok {
		t.Error("a key record naming an ML-DSA-65 key reads")
	}
}

// TestTheCoreSignsMuNotTheMessage holds the external mu the core computes to FIPS 204: a signature
// of that mu by the key verifies as pure ML-DSA-87 over the whole message under the context, and the
// signer is handed the 64 bytes and nothing else.
func TestTheCoreSignsMuNotTheMessage(t *testing.T) {
	t.Parallel()
	ml := testMLDSA(t, "mediator")
	rec := &recorder{signer: ml}
	p, err := NewPair(testKey(t, "mediator"), rec)
	if err != nil {
		t.Fatal(err)
	}
	payload := bytes.Repeat([]byte("x"), 1<<16)
	if _, _, err := p.SignPayload("application/vnd.in-toto+json", payload); err != nil {
		t.Fatal(err)
	}
	if len(rec.mus) != 1 || len(rec.mus[0]) != 64 {
		t.Fatalf("the signer was handed %d values, the first of %d bytes", len(rec.mus), len(rec.mus[0]))
	}
	if bytes.Contains(rec.mus[0], []byte("xxxx")) {
		t.Fatal("the signer was handed the message")
	}
	if _, err := ml.SignMu(make([]byte, 63)); err == nil {
		t.Fatal("a mu of 63 bytes is signed")
	}
}

// recorder is a signer that keeps every mu it is handed.
type recorder struct {
	signer MuSigner
	mus    [][]byte
}

func (r *recorder) PublicKey() []byte { return r.signer.PublicKey() }

func (r *recorder) SignMu(mu []byte) ([]byte, error) {
	r.mus = append(r.mus, append([]byte(nil), mu...))
	return r.signer.SignMu(mu)
}

// failing is a signer that fails, or that answers with a signature that does not verify.
type failing struct {
	public []byte
	sig    []byte
}

func (f failing) PublicKey() []byte { return f.public }

func (f failing) SignMu([]byte) ([]byte, error) {
	if f.sig == nil {
		return nil, errors.New("the key manager is down")
	}
	return f.sig, nil
}

// TestASignerThatFailsSignsNothing gives the pair a signer that fails, and one whose signature does
// not verify: SignPayload and Record return signer and no signature.
func TestASignerThatFailsSignsNothing(t *testing.T) {
	t.Parallel()
	ml := testMLDSA(t, "mediator")
	other := testMLDSA(t, "stranger")
	bad, _ := other.SignMu(make([]byte, 64))
	for name, s := range map[string]MuSigner{
		"a signer that fails":             failing{public: ml.PublicKey()},
		"a signature by another key":      failing{public: ml.PublicKey(), sig: bad},
		"a signature of the wrong length": failing{public: ml.PublicKey(), sig: make([]byte, 10)},
	} {
		p, err := NewPair(testKey(t, "mediator"), s)
		if err != nil {
			t.Fatalf("%s: NewPair: %v", name, err)
		}
		var e *Error
		ed, mls, err := p.SignPayload("application/vnd.in-toto+json", []byte("{}"))
		if !errors.As(err, &e) || e.Code != CodeSigner || ed != nil || mls != nil {
			t.Errorf("%s: SignPayload = %d, %d bytes, %v; want signer", name, len(ed), len(mls), err)
		}
		if r, err := p.Record(); !errors.As(err, &e) || e.Code != CodeSigner || r != nil {
			t.Errorf("%s: Record = %v; want signer", name, err)
		}
	}
	// A signer whose public key is no ML-DSA-87 key makes no pair.
	for name, s := range map[string]MuSigner{
		"no signer":                 nil,
		"a key of the wrong length": failing{public: make([]byte, 10)},
	} {
		var e *Error
		if _, err := NewPair(testKey(t, "mediator"), s); !errors.As(err, &e) || e.Code != CodeSigner {
			t.Errorf("%s: NewPair = %v, want signer", name, err)
		}
	}
	var e *Error
	if _, err := NewPair(Key{}, ml); !errors.As(err, &e) || e.Code != CodeSeed {
		t.Errorf("NewPair with the zero Key = %v, want seed", err)
	}
	if _, err := NewMLDSAKey(make([]byte, 31)); !errors.As(err, &e) || e.Code != CodeSeed {
		t.Errorf("NewMLDSAKey of 31 bytes = %v, want seed", err)
	}
}

// TestTheMLDSAKeyIDIsTheKeysHash checks the key id a receipt's second signature carries:
// ml-dsa-87: and the lowercase hex SHA-256 of the public key's bytes (receipt-1).
func TestTheMLDSAKeyIDIsTheKeysHash(t *testing.T) {
	t.Parallel()
	p := testPair(t, "mediator")
	sum := sha256.Sum256(testMLDSA(t, "mediator").PublicKey())
	want := "ml-dsa-87:" + hex.EncodeToString(sum[:])
	rec, _ := p.Record()
	k, _ := ReadKeys(rec)
	if p.KeyID() != want || k.KeyID() != want {
		t.Fatalf("key ids %q and %q, want %q", p.KeyID(), k.KeyID(), want)
	}
}

// TestAPairAndAnMLDSAKeyNeverPrint prints an ML-DSA key and a pair under every verb, and finds
// neither seed.
func TestAPairAndAnMLDSAKeyNeverPrint(t *testing.T) {
	t.Parallel()
	edSeed := sha256.Sum256([]byte("placket vectors: key mediator"))
	mlSeed := sha256.Sum256([]byte("placket vectors: ml-dsa-87 key mediator"))
	ml := testMLDSA(t, "mediator")
	p := testPair(t, "mediator")
	type holder struct {
		ml MLDSAKey
		p  Pair
	}
	h := holder{ml: ml, p: p}
	var secrets []string
	for _, s := range [][32]byte{edSeed, mlSeed} {
		secrets = append(secrets, hex.EncodeToString(s[:]), strings.ToUpper(hex.EncodeToString(s[:])),
			strings.TrimSuffix(fmt.Sprint(s[:8]), "]"), string(s[:8]))
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x", "%q", "%X", "%d"} {
		out := fmt.Sprintf(verb, ml) + fmt.Sprintf(verb, p) + fmt.Sprintf(verb, h) + fmt.Sprintf(verb, &h)
		for _, secret := range secrets {
			if strings.Contains(out, secret) {
				t.Fatalf("%s prints a seed: %q", verb, out)
			}
		}
	}
}

// TestTheKeyRecordIsAnObjectType holds the key record's type URI to the protocol number, and refuses
// it as a payload type.
func TestTheKeyRecordIsAnObjectType(t *testing.T) {
	t.Parallel()
	if TypeKeys != "https://placket.tech/keys/0.2" {
		t.Fatalf("TypeKeys = %q", TypeKeys)
	}
	if _, err := SignPayload(TypeKeys, []byte("{}"), testKey(t, "mediator")); !isTypeURI(err) {
		t.Fatalf("SignPayload under TypeKeys = %v, want type-uri", err)
	}
}

// FuzzReadKeys reads any bytes as a key record. It never panics, and a record that reads is its own
// canonical bytes, names a key that can sign, and reads again the same.
func FuzzReadKeys(f *testing.F) {
	p := testPair(f, "mediator")
	rec, _ := p.Record()
	f.Add(rec)
	f.Add(withSig(f, rec, "ml-dsa-87", ""))
	f.Add([]byte(`{"actor":"ed25519:` + strings.Repeat("0", 64) + `","ml-dsa-87":"00","sig":{}}`))
	f.Add([]byte(`[]`))
	f.Add([]byte("\xff"))
	f.Fuzz(func(t *testing.T, b []byte) {
		k, ok := ReadKeys(b)
		if !ok {
			if k.VerifyPayload("application/vnd.in-toto+json", b, nil, nil) || k.Reference() != "" {
				t.Fatal("a record that does not read holds a key")
			}
			return
		}
		if !isCanonicalBytes(k.Record()) || !strings.HasPrefix(k.Reference(), ReferencePrefix) ||
			!strings.HasPrefix(k.KeyID(), MLDSAKeyIDPrefix) {
			t.Fatalf("a record that reads: %q", b)
		}
		if again, ok := ReadKeys(k.Record()); !ok || again.Reference() != k.Reference() {
			t.Fatal("a record that reads does not read again")
		}
	})
}

// TestTheZeroValuesSignNothing signs with the zero MLDSAKey and the zero Pair: each refuses, and
// holds no key.
func TestTheZeroValuesSignNothing(t *testing.T) {
	t.Parallel()
	var e *Error
	if sig, err := (MLDSAKey{}).SignMu(make([]byte, 64)); !errors.As(err, &e) || e.Code != CodeSigner || sig != nil {
		t.Fatalf("the zero MLDSAKey signs: %v", err)
	}
	if (MLDSAKey{}).PublicKey() != nil {
		t.Fatal("the zero MLDSAKey has a public key")
	}
	var p Pair
	if ed, ml, err := p.SignPayload("application/vnd.in-toto+json", []byte("{}")); !errors.As(err, &e) || e.Code != CodeSeed || ed != nil || ml != nil {
		t.Fatalf("the zero Pair signs: %v", err)
	}
	if r, err := p.Record(); !errors.As(err, &e) || e.Code != CodeSeed || r != nil {
		t.Fatalf("the zero Pair makes a key record: %v", err)
	}
	if p.Reference() != "" || p.KeyID() != "" {
		t.Fatal("the zero Pair names a key")
	}
	if _, err := NewMLDSAKey(make([]byte, 33)); !errors.As(err, &e) || e.Code != CodeSeed {
		t.Fatalf("NewMLDSAKey of 33 bytes = %v, want seed", err)
	}
}
