package signing

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/hex"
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
