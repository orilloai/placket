package signing

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/orilloai/placket/core/internal/testing/seeds"
)

// The seeds the fuzz targets below share: references and objects of each form section 2 names, and
// bytes of no form at all.
var (
	fuzzRefs = []string{
		"", "ed25519:", "ed25519:" + strings.Repeat("0", 64), "ed25519:" + strings.Repeat("A", 64),
		"ed25519:" + strings.Repeat("f", 63), "ecdsa:" + strings.Repeat("1", 64),
		"ed25519:" + hex.EncodeToString(smallOrder[4]), "ed25519:" + strings.Repeat("ab", 32) + "\x00",
	}
	fuzzObjects = []string{
		`{"actor":"x","terms":[]}`, `{"sig":"00","seq":1}`, ` { "b" : 1 , "a" : [ ] } `, `[]`, `"x"`,
		`{"a":1,"a":2}`, `{"a":1.5}`, "\xff", ``, `{"\ud800":1}`,
	}
	fuzzTypes = []string{TypeDeclaration, TypeBinding, TypeEnvelope, TypeAnswer, TypeAcceptance, TypeKeys, "application/vnd.in-toto+json", "", "\x00"}
)

// FuzzNewKey makes a key of any seed. It never panics; a seed of 32 bytes makes the key RFC 8032
// gives it, and any other length is refused with the code seed.
func FuzzNewKey(f *testing.F) {
	for _, n := range []int{0, 1, 31, 32, 33, 64} {
		f.Add(bytes.Repeat([]byte{0x5a}, n))
	}
	for _, s := range seeds.Strings(f, "signatures") {
		if b, err := hex.DecodeString(s); err == nil {
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, seed []byte) {
		k, err := NewKey(seed)
		if len(seed) != ed25519.SeedSize {
			if e, ok := err.(*Error); !ok || e.Code != CodeSeed || k.Reference() != "" {
				t.Fatalf("a seed of %d bytes: %v", len(seed), err)
			}
			return
		}
		want := "ed25519:" + hex.EncodeToString(ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey))
		if err != nil || k.Reference() != want {
			t.Fatalf("got %q, %v, want %q", k.Reference(), err, want)
		}
		if _, ok := ParseReference(k.Reference()); !ok {
			t.Fatalf("a key's reference does not parse: %q", k.Reference())
		}
	})
}

// FuzzParseReference reads any string as a reference. It never panics, and what it accepts is
// ed25519: and the lowercase hex of the 32 bytes it returns.
func FuzzParseReference(f *testing.F) {
	for _, r := range fuzzRefs {
		f.Add(r)
	}
	for _, r := range seeds.Values(f, "signatures", "reference", "signer", "actor", "principal", "mediator") {
		f.Add(r)
	}
	f.Fuzz(func(t *testing.T, ref string) {
		public, ok := ParseReference(ref)
		if !ok {
			if public != nil {
				t.Fatalf("a refused reference returned %x", public)
			}
			return
		}
		if len(public) != ed25519.PublicKeySize || ref != "ed25519:"+hex.EncodeToString(public) {
			t.Fatalf("%q read as %x", ref, public)
		}
	})
}

// FuzzPAE encodes any payload type and payload. It never panics, and the encoding is DSSEv1, each
// length in decimal and each value, separated by spaces, as the test spells it.
func FuzzPAE(f *testing.F) {
	for _, ty := range fuzzTypes {
		f.Add(ty, []byte(`{}`))
	}
	f.Add("a b", []byte("1 2 "))
	f.Add("", []byte{})
	for _, in := range seeds.Inputs(f, "signatures") {
		f.Add("application/vnd.in-toto+json", in)
	}
	f.Fuzz(func(t *testing.T, payloadType string, payload []byte) {
		want := "DSSEv1 " + strconv.Itoa(len(payloadType)) + " " + payloadType + " " + strconv.Itoa(len(payload)) + " " + string(payload)
		if got := PAE(payloadType, payload); string(got) != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

// FuzzSigningBytes takes the signing bytes of any bytes under any type URI. It never panics; the
// bytes exist only for an object type URI, and are the encoding of that URI and of the object
// without its sig.
func FuzzSigningBytes(f *testing.F) {
	for i, o := range fuzzObjects {
		f.Add([]byte(o), fuzzTypes[i%len(fuzzTypes)])
	}
	for _, in := range seeds.Inputs(f, "signatures") {
		for _, ty := range seeds.Values(f, "signatures", "typeUri") {
			f.Add(in, ty)
		}
	}
	f.Fuzz(func(t *testing.T, object []byte, typeURI string) {
		b, err := SigningBytes(object, typeURI)
		if err != nil {
			e, ok := err.(*Error)
			if !ok || (e.Code != CodeTypeURI && e.Code != CodeObject) || b != nil {
				t.Fatalf("got %x, %v", b, err)
			}
			if objectType(typeURI) != (e.Code == CodeObject) {
				t.Fatalf("the code %s under %q", e.Code, typeURI)
			}
			return
		}
		if !objectType(typeURI) || !bytes.HasPrefix(b, []byte("DSSEv1 "+strconv.Itoa(len(typeURI))+" "+typeURI+" ")) {
			t.Fatalf("signing bytes %q under %q", b, typeURI)
		}
	})
}

// FuzzSign signs any bytes under any type URI with a key of any seed. It never panics; a signature
// is 128 lowercase hex digits, made over the signing bytes, and the object carrying it verifies.
func FuzzSign(f *testing.F) {
	seed := sha256.Sum256([]byte("placket vectors: key proposer"))
	for i, o := range fuzzObjects {
		f.Add([]byte(o), fuzzTypes[i%len(fuzzTypes)], seed[:])
	}
	f.Add([]byte(`{}`), TypeEnvelope, []byte{1, 2, 3})
	for _, in := range seeds.Inputs(f, "signatures") {
		f.Add(in, TypeDeclaration, seed[:])
	}
	f.Fuzz(func(t *testing.T, object []byte, typeURI string, seed []byte) {
		k, _ := NewKey(seed)
		sig, err := Sign(object, typeURI, k)
		if err != nil {
			if _, ok := err.(*Error); !ok || sig != "" {
				t.Fatalf("got %q, %v", sig, err)
			}
			return
		}
		raw, _ := hex.DecodeString(sig)
		sb, _ := SigningBytes(object, typeURI)
		if len(sig) != 128 || hex.EncodeToString(raw) != sig || !ed25519.Verify(k.bytes().Public().(ed25519.PublicKey), sb, raw) {
			t.Fatalf("a signature %q", sig)
		}
		u, _, _ := unsigned(object)
		signed := `{"sig":"` + sig + `"}`
		if string(u) != `{}` {
			signed = string(u[:len(u)-1]) + `,"sig":"` + sig + `"}`
		}
		if !Verify([]byte(signed), typeURI, k.Reference()) {
			t.Fatalf("%s does not verify", signed)
		}
	})
}

// FuzzSignPayload signs any payload under any payload type with a key of any seed. It never panics;
// a payload type that starts with https://placket.tech/, signing-4's six type URIs among them, is
// refused (record 0015), and every other signature is the key's over the pre-authentication encoding.
func FuzzSignPayload(f *testing.F) {
	seed := sha256.Sum256([]byte("placket vectors: key mediator"))
	for _, ty := range fuzzTypes {
		f.Add(ty, []byte(`{"seq":1}`), seed[:])
	}
	f.Add("application/vnd.in-toto+json", []byte{}, []byte{})
	f.Add("https://placket.tech/declaration/0.2", []byte(`{"seq":1}`), seed[:])
	f.Add("https://placket.tech/", []byte(`{"seq":1}`), seed[:])
	for _, in := range seeds.Inputs(f, "signatures") {
		f.Add("application/vnd.in-toto+json", in, seed[:])
	}
	f.Fuzz(func(t *testing.T, payloadType string, payload, seed []byte) {
		k, kerr := NewKey(seed)
		sig, err := SignPayload(payloadType, payload, k)
		switch {
		case strings.HasPrefix(payloadType, "https://placket.tech/"):
			if e, ok := err.(*Error); !ok || e.Code != CodeTypeURI || sig != nil {
				t.Fatalf("under %q: %x, %v", payloadType, sig, err)
			}
		case kerr != nil:
			if e, ok := err.(*Error); !ok || e.Code != CodeSeed || sig != nil {
				t.Fatalf("the zero key: %x, %v", sig, err)
			}
		default:
			if err != nil || !ed25519.Verify(k.bytes().Public().(ed25519.PublicKey), PAE(payloadType, payload), sig) {
				t.Fatalf("a payload signature %x, %v", sig, err)
			}
		}
	})
}

// FuzzNewMLDSAKey makes an ML-DSA-87 key of any seed. It never panics; a seed of 32 bytes makes the
// key FIPS 204 gives it, whose public key is 2,592 bytes, and any other length is refused with the
// code seed and a key with no public key.
func FuzzNewMLDSAKey(f *testing.F) {
	for _, n := range []int{0, 1, 31, 32, 33, 64} {
		f.Add(bytes.Repeat([]byte{0xa5}, n))
	}
	for _, s := range seeds.Strings(f, "signatures") {
		if b, err := hex.DecodeString(s); err == nil {
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, seed []byte) {
		k, err := NewMLDSAKey(seed)
		if len(seed) != mldsa.PrivateKeySize {
			if e, ok := err.(*Error); !ok || e.Code != CodeSeed || k.PublicKey() != nil {
				t.Fatalf("a seed of %d bytes: %v", len(seed), err)
			}
			return
		}
		want, werr := mldsa.NewPrivateKey(mldsa.MLDSA87(), seed)
		if err != nil || werr != nil || !bytes.Equal(k.PublicKey(), want.PublicKey().Bytes()) || len(k.PublicKey()) != MLDSAPublicKeySize {
			t.Fatalf("a seed of 32 bytes: %v, %v", err, werr)
		}
	})
}

// FuzzSignMu signs any bytes as a message representative, and the representative of any message.
// It never panics. A representative of 64 bytes signs, deterministically, 4,627 bytes; one of any
// other length signs nothing and is the code signer. The signature of the representative mu
// computes for a message verifies over that message as pure ML-DSA-87 under placket's context, and
// under no other context.
func FuzzSignMu(f *testing.F) {
	for _, n := range []int{0, 1, 63, 64, 65, 128} {
		f.Add(bytes.Repeat([]byte{0x3c}, n))
	}
	for _, s := range fuzzObjects {
		f.Add([]byte(s))
	}
	for _, s := range seeds.Strings(f, "signatures") {
		f.Add([]byte(s))
	}
	k := testMLDSA(f, "mediator")
	public, err := mldsa.NewPublicKey(mldsa.MLDSA87(), k.PublicKey())
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		sig, err := k.SignMu(b)
		if len(b) != muBytes {
			if e, ok := err.(*Error); !ok || e.Code != CodeSigner || sig != nil {
				t.Fatalf("a representative of %d bytes: %d bytes, %v", len(b), len(sig), err)
			}
		} else if again, aerr := k.SignMu(b); err != nil || aerr != nil || len(sig) != MLDSASignatureSize || !bytes.Equal(sig, again) {
			t.Fatalf("a representative of 64 bytes: %d bytes, %v, %v", len(sig), err, aerr)
		}
		sig, err = k.SignMu(mu(k.PublicKey(), b))
		if err != nil || !verifyMLDSA(public, b, sig) {
			t.Fatalf("the signature of a message's representative does not verify: %v", err)
		}
		if mldsa.Verify(public, b, sig, nil) == nil || mldsa.Verify(public, b, sig, &mldsa.Options{Context: "placket/0.1"}) == nil {
			t.Fatal("the signature verifies under another context")
		}
	})
}

// FuzzPairSignPayload signs any payload under any payload type with the mediator's pair. It never
// panics. A payload type that starts with https://placket.tech/ is refused with the code type-uri
// and no signature (record 0015); every other payload gets both signatures over the same
// pre-authentication encoding (signing-5): Ed25519's 64 bytes, and ML-DSA-87's 4,627 as pure ML-DSA-87
// under placket's context and no other. The pair's key record verifies them both, and neither over
// another payload.
func FuzzPairSignPayload(f *testing.F) {
	for _, ty := range fuzzTypes {
		f.Add(ty, []byte(`{"seq":1}`))
	}
	f.Add("application/vnd.in-toto+json", []byte{})
	f.Add("https://placket.tech/receipt/0.2", []byte(`{"seq":1}`))
	f.Add("https://placket.tech/", []byte{})
	f.Add("https://placket.tech", []byte{})
	for _, s := range fuzzObjects {
		f.Add("application/vnd.in-toto+json", []byte(s))
	}
	for _, in := range seeds.Inputs(f, "signatures") {
		f.Add("application/vnd.in-toto+json", in)
	}
	p := testPair(f, "mediator")
	rec, err := p.Record()
	if err != nil {
		f.Fatal(err)
	}
	keys, ok := ReadKeys(rec)
	if !ok {
		f.Fatal("the pair's key record does not read")
	}
	public := mlPublic(f, testMLDSA(f, "mediator").PublicKey())
	edPublic := testKey(f, "mediator").bytes().Public().(ed25519.PublicKey)
	f.Fuzz(func(t *testing.T, payloadType string, payload []byte) {
		ed, ml, err := p.SignPayload(payloadType, payload)
		if strings.HasPrefix(payloadType, "https://placket.tech/") {
			if e, ok := err.(*Error); !ok || e.Code != CodeTypeURI || ed != nil || ml != nil {
				t.Fatalf("under %q: %d and %d bytes, %v", payloadType, len(ed), len(ml), err)
			}
			return
		}
		message := PAE(payloadType, payload)
		if err != nil || len(ed) != ed25519.SignatureSize || len(ml) != MLDSASignatureSize {
			t.Fatalf("signatures of %d and %d bytes, %v", len(ed), len(ml), err)
		}
		if !ed25519.Verify(edPublic, message, ed) || mldsa.Verify(public, message, ml, &mldsa.Options{Context: MLDSAContext}) != nil {
			t.Fatal("a signature of the pair is not over the pre-authentication encoding")
		}
		if mldsa.Verify(public, message, ml, nil) == nil || mldsa.Verify(public, message, ml, &mldsa.Options{Context: "placket/0.1"}) == nil {
			t.Fatal("the ML-DSA-87 signature verifies under another context")
		}
		if !keys.VerifyPayload(payloadType, payload, ed, ml) {
			t.Fatal("the pair's key record does not verify the pair's signatures")
		}
		if keys.VerifyPayload(payloadType, append(append([]byte(nil), payload...), 0), ed, ml) {
			t.Fatal("the pair's signatures verify over another payload")
		}
	})
}

// FuzzKeysVerifyPayload verifies any payload and any two signatures under any payload type with a key
// record that read. It never panics, and verifies only what both keys signed: an Ed25519 signature
// over the pre-authentication encoding, and a pure ML-DSA-87 one over the same bytes under placket's
// context; never under a payload type that starts with https://placket.tech/ (record 0015).
func FuzzKeysVerifyPayload(f *testing.F) {
	p := testPair(f, "mediator")
	rec, err := p.Record()
	if err != nil {
		f.Fatal(err)
	}
	keys, ok := ReadKeys(rec)
	if !ok {
		f.Fatal("the pair's key record does not read")
	}
	const intoto = "application/vnd.in-toto+json"
	other := testMLDSA(f, "another")
	add := func(payloadType string, payload []byte) {
		ed := ed25519.Sign(testKey(f, "mediator").bytes(), PAE(payloadType, payload))
		ml, err := testMLDSA(f, "mediator").SignMu(mu(p.public.Bytes(), PAE(payloadType, payload)))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(payloadType, payload, ed, ml)
		f.Add(payloadType, payload, ed, ml[:len(ml)-1])
		f.Add(payloadType, payload, ed[:63], ml)
		f.Add(payloadType, payload, ml, ed)
		f.Add(payloadType, payload, ed, []byte{})
		f.Add(payloadType, append([]byte("x"), payload...), ed, ml)
		if o, err := other.SignMu(mu(p.public.Bytes(), PAE(payloadType, payload))); err == nil {
			f.Add(payloadType, payload, ed, o)
		}
	}
	add(intoto, []byte(`{"seq":1}`))
	add(intoto, []byte{})
	add(TypeKeys, []byte(`{"seq":1}`))
	for _, in := range seeds.Inputs(f, "signatures", "receipt") {
		var env struct {
			PayloadType string `json:"payloadType"`
			Payload     string `json:"payload"`
			Signatures  []struct {
				Sig string `json:"sig"`
			} `json:"signatures"`
		}
		if json.Unmarshal(in, &env) != nil {
			continue
		}
		payload, _ := base64.StdEncoding.DecodeString(env.Payload)
		sigs := make([][]byte, 2)
		for i := 0; i < len(env.Signatures) && i < 2; i++ {
			sigs[i], _ = base64.StdEncoding.DecodeString(env.Signatures[i].Sig)
		}
		f.Add(env.PayloadType, payload, sigs[0], sigs[1])
		add(intoto, payload)
	}
	edPublic := testKey(f, "mediator").bytes().Public().(ed25519.PublicKey)
	public := mlPublic(f, p.public.Bytes())
	f.Fuzz(func(t *testing.T, payloadType string, payload, ed, ml []byte) {
		if !keys.VerifyPayload(payloadType, payload, ed, ml) {
			return
		}
		message := PAE(payloadType, payload)
		switch {
		case strings.HasPrefix(payloadType, "https://placket.tech/"):
			t.Fatalf("verified under %q", payloadType)
		case len(ed) != ed25519.SignatureSize || !ed25519.Verify(edPublic, message, ed):
			t.Fatal("verified an Ed25519 signature the key did not make")
		case len(ml) != MLDSASignatureSize || mldsa.Verify(public, message, ml, &mldsa.Options{Context: MLDSAContext}) != nil:
			t.Fatal("verified an ML-DSA-87 signature the key did not make under placket's context")
		case mldsa.Verify(public, message, ml, nil) == nil:
			t.Fatal("verified an ML-DSA-87 signature made under no context")
		}
	})
}

// fuzzSigner is a signer of any public key that returns any bytes as its signature.
type fuzzSigner struct{ public, sig []byte }

func (s fuzzSigner) PublicKey() []byte             { return s.public }
func (s fuzzSigner) SignMu([]byte) ([]byte, error) { return s.sig, nil }

// FuzzNewPair makes a pair of the mediator's Ed25519 key and a signer whose public key and signature
// are any bytes, as a signer outside the core may return. It never panics. A public key that is no
// ML-DSA-87 key is refused with the code signer; a pair that is made signs only when the signer's
// signature verifies as pure ML-DSA-87 under placket's context, and otherwise is the code signer with
// no signature, and writes no key record.
func FuzzNewPair(f *testing.F) {
	k := testMLDSA(f, "mediator")
	p := testPair(f, "mediator")
	_, ml, err := p.SignPayload("application/vnd.in-toto+json", []byte(`{"seq":1}`))
	if err != nil {
		f.Fatal(err)
	}
	for _, public := range [][]byte{k.PublicKey(), k.PublicKey()[:MLDSAPublicKeySize-1], {}, bytes.Repeat([]byte{0xff}, MLDSAPublicKeySize)} {
		for _, sig := range [][]byte{ml, ml[:len(ml)-1], {}, make([]byte, MLDSASignatureSize)} {
			f.Add(public, sig)
		}
	}
	ed := testKey(f, "mediator")
	f.Fuzz(func(t *testing.T, public, sig []byte) {
		pair, err := NewPair(ed, fuzzSigner{public: public, sig: sig})
		if _, perr := mldsa.NewPublicKey(mldsa.MLDSA87(), public); perr != nil {
			if e, ok := err.(*Error); !ok || e.Code != CodeSigner || pair.KeyID() != "" {
				t.Fatalf("a public key of %d bytes that is no ML-DSA-87 key: %v", len(public), err)
			}
			return
		}
		if err != nil {
			t.Fatalf("an ML-DSA-87 public key: %v", err)
		}
		message := PAE("application/vnd.in-toto+json", []byte(`{"seq":1}`))
		valid := mldsa.Verify(mlPublic(t, public), message, sig, &mldsa.Options{Context: MLDSAContext}) == nil
		e, m, err := pair.SignPayload("application/vnd.in-toto+json", []byte(`{"seq":1}`))
		if valid != (err == nil) {
			t.Fatalf("a signature that verifies %v: %v", valid, err)
		}
		if err != nil {
			if code, ok := err.(*Error); !ok || code.Code != CodeSigner || e != nil || m != nil {
				t.Fatalf("a signer whose signature does not verify: %v", err)
			}
		}
		if rec, rerr := pair.Record(); rerr == nil {
			if _, ok := ReadKeys(rec); !ok {
				t.Fatal("a pair wrote a key record that does not read")
			}
		} else if rec != nil {
			t.Fatal("a pair that cannot sign wrote a key record")
		}
	})
}
