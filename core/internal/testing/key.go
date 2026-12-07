// Package ptesting holds the helpers the core's tests share (test-helpers-placed): the vectors' keys
// and founding sets. Only tests import it.
package ptesting

import (
	"crypto"
	"crypto/hkdf"
	"crypto/mldsa"
	"crypto/sha256"
	"testing"

	"github.com/orilloai/placket/core/signing"
)

// Key is the vectors' key of name: its seed is the SHA-256 of "placket vectors: key " and the name
// (vectors/README.md).
func Key(t testing.TB, name string) signing.Key {
	t.Helper()
	seed := sha256.Sum256([]byte("placket vectors: key " + name))
	k, err := signing.NewKey(seed[:])
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// MLDSAKey is the vectors' ML-DSA-87 key of name: its seed is HKDF-SHA-256 of the name's Ed25519
// seed, with no salt and the info "placket ml-dsa-87 seed" (vectors/README.md).
func MLDSAKey(t testing.TB, name string) signing.MLDSAKey {
	t.Helper()
	k, err := signing.NewMLDSAKey(mlSeed(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// Pair is the vectors' pair of name: its Ed25519 key and its ML-DSA-87 key, which a mediator signs
// with (signing-5).
func Pair(t testing.TB, name string) signing.Pair {
	t.Helper()
	p, err := signing.NewPair(Key(t, name), MLDSAKey(t, name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Record is the key record of the vectors' pair of name (signing-5).
func Record(t testing.TB, name string) []byte {
	t.Helper()
	r, err := Pair(t, name).Record()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// RecordOf is the key record of a pair (signing-5).
func RecordOf(t testing.TB, p signing.Pair) []byte {
	t.Helper()
	r, err := p.Record()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// hedged is an ML-DSA-87 signer that signs each mu with fresh randomness, as FIPS 204's hedged
// variant does and a key manager may: two signatures of one message differ.
type hedged struct{ k *mldsa.PrivateKey }

func (h hedged) PublicKey() []byte { return h.k.PublicKey().Bytes() }

func (h hedged) SignMu(mu []byte) ([]byte, error) { return h.k.Sign(nil, mu, crypto.MLDSAMu) }

// mlSeed is the ML-DSA-87 seed of the vectors' name.
func mlSeed(t testing.TB, name string) []byte {
	t.Helper()
	seed := sha256.Sum256([]byte("placket vectors: key " + name))
	ml, err := hkdf.Key(sha256.New, seed[:], nil, "placket ml-dsa-87 seed", 32)
	if err != nil {
		t.Fatal(err)
	}
	return ml
}

// HedgedPair is the vectors' pair of name with a signer that randomizes each ML-DSA-87 signature.
func HedgedPair(t testing.TB, name string) signing.Pair {
	t.Helper()
	k, err := mldsa.NewPrivateKey(mldsa.MLDSA87(), mlSeed(t, name))
	if err != nil {
		t.Fatal(err)
	}
	p, err := signing.NewPair(Key(t, name), hedged{k: k})
	if err != nil {
		t.Fatal(err)
	}
	return p
}
