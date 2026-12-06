package conformance

import (
	"encoding/hex"
	"encoding/json"

	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/signing"
)

func init() {
	registered["sign"] = runSign
	registered["verify-signature"] = runVerifySignature
}

// runSign signs the input as the key named signer under typeUri and compares the signing bytes and
// the signature.
func runSign(v Vector) []Part {
	m, _ := membersOf(v.Bytes)
	keys, ok := keysOf(m)
	key, named := keys[m.str("signer")]
	if !ok || !named {
		return bad("signer", "the signer names no key")
	}
	in, ok := inputOf(m)
	if !ok {
		return bad("input", "the input does not decode")
	}
	sb, err := signing.SigningBytes(in, m.str("typeUri"))
	if err != nil {
		return bad("expect", "signing bytes: "+err.Error())
	}
	sig, err := signing.Sign(in, m.str("typeUri"), key)
	if err != nil {
		return bad("expect", "sign: "+err.Error())
	}
	return []Part{compare("expect", jsonOf(map[string]any{"signingBytesHex": hex.EncodeToString(sb), "sig": sig}), m["expect"])}
}

// runVerifySignature verifies the input under typeUri by reference and compares valid.
func runVerifySignature(v Vector) []Part {
	m, _ := membersOf(v.Bytes)
	in, ok := inputOf(m)
	if !ok {
		return bad("input", "the input does not decode")
	}
	valid := signing.Verify(in, m.str("typeUri"), m.str("reference"))
	return []Part{compare("expect", jsonOf(map[string]any{"valid": valid}), m["expect"])}
}

// keysOf reads a vector's keys: each name's Ed25519 seed, in hex (conformance-vectors-2).
// mediatorKeys is the vector's mediatorKeys, the mediator's key record, in its canonical bytes, or
// nil when the vector gives none (section 8's row 0 refuses nil); bytes the canonical form refuses
// are given as they are, for row 0 to refuse.
func mediatorKeys(m members) []byte {
	if !m.has("mediatorKeys") {
		return nil
	}
	if c, err := canonical.Form(m["mediatorKeys"]); err == nil {
		return c
	}
	return m["mediatorKeys"]
}

// pairOf is the mediator's pair of a scenario vector: the Ed25519 key named mediator in keys, and the
// ML-DSA-87 key of its seed in mlDsaKeys under the same name (conformance-vectors-2).
func pairOf(m members, keys map[string]signing.Key) (signing.Pair, bool) {
	name := m.str("mediator")
	key, ok := keys[name]
	if !ok {
		return signing.Pair{}, false
	}
	var seeds map[string]string
	if json.Unmarshal(m["mlDsaKeys"], &seeds) != nil {
		return signing.Pair{}, false
	}
	seed, err := hex.DecodeString(seeds[name])
	if err != nil {
		return signing.Pair{}, false
	}
	ml, err := signing.NewMLDSAKey(seed)
	if err != nil {
		return signing.Pair{}, false
	}
	p, err := signing.NewPair(key, ml)
	return p, err == nil
}

func keysOf(m members) (map[string]signing.Key, bool) {
	var seeds map[string]string
	if m.has("keys") && json.Unmarshal(m["keys"], &seeds) != nil {
		return nil, false
	}
	out := map[string]signing.Key{}
	for name, s := range seeds {
		seed, err := hex.DecodeString(s)
		if err != nil {
			return nil, false
		}
		k, err := signing.NewKey(seed)
		if err != nil {
			return nil, false
		}
		out[name] = k
	}
	return out, true
}
