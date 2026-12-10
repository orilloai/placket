// Command signatures writes the vectors of the signatures group: section 2 of the protocol, actor
// references, signing bytes, Ed25519 signatures and type URIs, and the receipt's payload signature.
// Whether each signature is valid is written here by hand from the text; the generator computes the
// bytes and signatures with the Go standard library alone (vectors/README.md).
//
// It imports no package of the core.
package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"math/big"
	"strconv"
	"strings"

	"github.com/orilloai/placket/vectors/signatures/kit"
)

// orderEight is the canonical encoding of a point of order 8 (signing-1).
const orderEight = "26e8958fc2b227b045c3f489f2ef98f0d5dfac05d3c63339b13802886d53fc05"

// groupOrder is L, the order of the curve's prime subgroup (RFC 8032).
var groupOrder, _ = new(big.Int).SetString("7237005577332262213973186563042994240857116359379907606001950938285454250989", 10)

// plusL returns a signature whose S is replaced by S + L (signing-2).
func plusL(sig []byte) []byte {
	s := make([]byte, 32)
	for i := 0; i < 32; i++ {
		s[31-i] = sig[32+i] // little-endian to big-endian
	}
	n := new(big.Int).SetBytes(s)
	n.Add(n, groupOrder)
	b := n.FillBytes(make([]byte, 32))
	out := append([]byte(nil), sig[:32]...)
	for i := 0; i < 32; i++ {
		out = append(out, b[31-i])
	}
	return out
}

func declaration() kit.Obj {
	return kit.Declaration(kit.Proposer, kit.Term("want", "give", []string{"applier"}, []string{"note"}))
}

func binding(t string) kit.Obj {
	b := kit.Obj{
		"actor": kit.Proposer.Ref, "principal": kit.Principal.Ref, "roles": []any{"proposer"},
		"policy": kit.HashOf(kit.AskAndLog().Policy()), "mediator": kit.Mediator.Ref, "until": kit.Until,
	}
	return kit.Signed(b, t, kit.Principal)
}

func envelope(signer kit.Key) kit.Obj {
	m := kit.Canon(kit.Message("note-1", kit.HashOf(kit.AskAndLog().Build()), kit.Applier,
		kit.TextPart("note", kit.Salt("signatures note", 32), "A note.")))
	return kit.Envelope(1, m, signer)
}

// answerCall is the decider's answer call of the action on a question of the ask-and-log Accord
// (maybe-11), signed by signer.
func answerCall(action string, signer kit.Key) kit.Obj {
	digest := ""
	if action == "accepted" || action == "changed" {
		digest = kit.Sum(kit.FromHex(kit.Salt("signatures answer", 32)), []byte("accepted"))
	}
	return kit.AnswerCall(kit.HashOf(kit.AskAndLog().Build()), kit.HashOf("signatures: a question"), action, digest, true, signer)
}

// acceptance is a member's acceptance of its view of the ask-and-log Accord (setup-contract-15).
func acceptance(from kit.Key) kit.Obj {
	set := kit.AskAndLog().Build()
	return kit.Acceptance(kit.HashOf(set), kit.View(kit.Open(set), kit.HashOf(set), from.Ref), from)
}

func sign(name, tests string, input kit.Obj, t string, signer kit.Key) kit.Vector {
	return kit.Vector{Name: "signatures/" + name, Tests: tests, Operation: "sign", Members: kit.Obj{
		"keys": kit.Obj{signer.Name: signer.Seed}, "input": input, "typeUri": t, "signer": signer.Name,
		"expect": kit.Obj{
			"signingBytesHex": kit.HexOf(kit.SigningBytes(input, t)),
			"sig":             kit.HexOf(signer.Sign(kit.SigningBytes(input, t))),
		},
	}}
}

func verify(name, tests string, input any, t, reference string, valid bool) kit.Vector {
	m := kit.Obj{"typeUri": t, "reference": reference, "expect": kit.Obj{"valid": valid}}
	switch in := input.(type) {
	case string:
		m["inputText"] = in
	default:
		m["input"] = in
	}
	return kit.Vector{Name: "signatures/" + name, Tests: tests, Operation: "verify-signature", Members: m}
}

// receipt signs a crossing receipt of the ask-and-log Accord under the given payload type.
func receipt(payloadType string, mutate func(sig []byte) []byte) kit.Obj {
	set := kit.AskAndLog().Build()
	st := kit.Canon(kit.Statement("note", kit.Sum([]byte("a note")), kit.Pred{
		Accord: kit.HashOf(set), Card: kit.HashOf(set["card"]), Kind: "crossing",
		From: kit.Proposer.Ref, To: kit.Applier.Ref, Seq: 1, At: "2026-11-12T09:00:00Z",
		Sender: kit.Proposer.Ref, ESeq: 1, EHash: kit.HashOf("a message"), Verdict: "pass", Reason: "ok", By: kit.ByTerms,
	}, kit.Mediator))
	sig := kit.Mediator.Sign(kit.PAE(payloadType, st))
	if mutate != nil {
		sig = mutate(sig)
	}
	return kit.Obj{
		"payloadType": payloadType, "payload": kit.B64(st),
		"signatures": []any{
			kit.Obj{"keyid": kit.Mediator.Ref, "sig": kit.B64(sig)},
			kit.Obj{"keyid": kit.Mediator.KeyID(), "sig": kit.B64(kit.Mediator.MLSign(kit.PAE(payloadType, st)))},
		},
	}
}

// withML returns the receipt with its ML-DSA-87 entry's sig replaced by sig.
func withML(r kit.Obj, sig []byte) kit.Obj {
	c := kit.Copy(r).(kit.Obj)
	c["signatures"].([]any)[1].(kit.Obj)["sig"] = kit.B64(sig)
	return c
}

// withSignatures returns the receipt with the signatures given, in order.
func withSignatures(r kit.Obj, sigs ...any) kit.Obj {
	c := kit.Copy(r).(kit.Obj)
	c["signatures"] = sigs
	return c
}

func verifyReceipt(name, tests string, r kit.Obj, expect kit.Obj) kit.Vector {
	return verifyUnder(name, tests, kit.Mediator.Record(), r, expect)
}

// verifyUnder verifies one receipt under the key record given (section 8).
func verifyUnder(name, tests string, record kit.Obj, r kit.Obj, expect kit.Obj) kit.Vector {
	return kit.Vector{Name: "signatures/" + name, Tests: tests, Operation: "verify", Members: kit.Obj{
		"mediatorKeys": record, "receipts": []any{kit.Obj{"receipt": r}}, "expect": expect,
	}}
}

// pairVectors are the vectors of signing-5: a receipt verifies only with both of the mediator's
// signatures over the same bytes, the ML-DSA-87 one pure ML-DSA-87 under placket's context, and only
// under a key record both keys signed.
func pairVectors() []kit.Vector {
	good := receipt(kit.PayloadType, nil)
	st := kit.FromB64(good["payload"].(string))
	m := kit.PAE(kit.PayloadType, st)
	sigs := good["signatures"].([]any)
	none, old := (*string)(nil), "placket/0.1"
	stranger := kit.NewKey("stranger")
	short := kit.Copy(kit.Mediator.Record()).(kit.Obj)
	delete(short["sig"].(kit.Obj), "ml-dsa-87")
	swapped := kit.Copy(kit.Mediator.Record()).(kit.Obj)
	swapped["ml-dsa-87"] = kit.HexOf(stranger.MLPublic())
	swapped["sig"].(kit.Obj)["ed25519"] = kit.HexOf(kit.Mediator.Sign(kit.PAE(kit.TypeKeys, kit.Canon(kit.Obj{"actor": swapped["actor"], "ml-dsa-87": swapped["ml-dsa-87"]}))))
	return []kit.Vector{
		verifyReceipt("receipt-without-its-ml-dsa-signature", "signing-5, receipt-6: a receipt with its Ed25519 signature alone fails signature",
			withSignatures(good, sigs[0]), kit.Obj{"code": "signature", "index": 0}),
		verifyReceipt("receipt-without-its-ed25519-signature", "signing-5, receipt-6: a receipt with its ML-DSA-87 signature alone fails signature",
			withSignatures(good, sigs[1]), kit.Obj{"code": "signature", "index": 0}),
		verifyReceipt("receipt-signatures-in-the-other-order", "receipt-1, receipt-6: a receipt whose two signatures come in the other order fails signature",
			withSignatures(good, sigs[1], sigs[0]), kit.Obj{"code": "signature", "index": 0}),
		verifyReceipt("receipt-ml-dsa-signature-with-no-context", "signing-5: an ML-DSA-87 signature of the right bytes made with no context fails signature",
			withML(good, kit.Mediator.MLSignUnder(m, none)), kit.Obj{"code": "signature", "index": 0}),
		verifyReceipt("receipt-ml-dsa-signature-under-the-context-of-0-1", "signing-5: an ML-DSA-87 signature of the right bytes under the context placket/0.1 fails signature",
			withML(good, kit.Mediator.MLSignUnder(m, &old)), kit.Obj{"code": "signature", "index": 0}),
		verifyReceipt("receipt-ml-dsa-signature-of-the-payload-alone", "signing-5: an ML-DSA-87 signature of the payload, not its pre-authentication encoding, fails signature",
			withML(good, kit.Mediator.MLSign(st)), kit.Obj{"code": "signature", "index": 0}),
		verifyReceipt("receipt-ml-dsa-signature-by-another-key", "signing-5, receipt-6: an ML-DSA-87 signature by another key under the mediator's key id fails signature",
			withML(good, stranger.MLSign(m)), kit.Obj{"code": "signature", "index": 0}),
		verifyReceipt("receipt-with-the-reserved-slot", "receipt-1: a third entry with a keyid under slh-dsa- is read for shape only, and the receipt verifies",
			withSignatures(good, sigs[0], sigs[1], kit.Obj{"keyid": "slh-dsa-shake-256s:" + strings.Repeat("0", 64), "sig": kit.B64([]byte("a later signature"))}),
			kit.Obj{"verified": 1}),
		verifyReceipt("receipt-with-a-third-signature-not-reserved", "receipt-1: a third entry whose keyid is not under slh-dsa- fails signature",
			withSignatures(good, sigs[0], sigs[1], kit.Obj{"keyid": kit.Mediator.Ref, "sig": sigs[0].(kit.Obj)["sig"]}),
			kit.Obj{"code": "signature", "index": 0}),
		verifyUnder("receipt-under-a-key-record-short-of-a-signature", "signing-5, section 8 row 0: a key record without its ML-DSA-87 signature is refused with reference",
			short, good, kit.Obj{"code": "reference"}),
		verifyUnder("receipt-under-a-key-record-of-another-ml-dsa-key", "signing-5, section 8 row 0: a key record naming another ML-DSA-87 key under the mediator's Ed25519 signature is refused with reference",
			swapped, good, kit.Obj{"code": "reference"}),
	}
}

// identity is the canonical encoding of the curve's identity point, of order 1, and nonCanonical
// another encoding of it, y = p + 1, which no canonical reader writes (signing-1).
const (
	identity     = "0100000000000000000000000000000000000000000000000000000000000000"
	nonCanonical = "eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f"
)

// underIdentity returns an Ed25519 signature of any message that the bare equation accepts under a
// key that is the identity point in any encoding: R = [S]B, for S the scalar of a key of the
// generator's own, holds since [k]A is the identity whatever k is. signing-1 refuses the key, so no
// verifier of this version accepts it.
func underIdentity() []byte {
	seed := sha256.Sum256([]byte("placket vectors: a signature under the identity"))
	h := sha512.Sum512(seed[:])
	h[0] &= 248
	h[31] &= 127
	h[31] |= 64
	be := make([]byte, 32)
	for i := range be {
		be[i] = h[31-i]
	}
	s := new(big.Int).Mod(new(big.Int).SetBytes(be), groupOrder).FillBytes(make([]byte, 32))
	sig := append([]byte(nil), ed25519.NewKeyFromSeed(seed[:]).Public().(ed25519.PublicKey)...)
	for i := 0; i < 32; i++ {
		sig = append(sig, s[31-i])
	}
	return sig
}

// The curve's constants, for forging a signature under a small-order key (RFC 8032).
var (
	fieldP, _ = new(big.Int).SetString("57896044618658097711785492504343953926634992332820282019728792003956564819949", 10)
	curveD    = func() *big.Int {
		n := new(big.Int).Mul(big.NewInt(-121665), new(big.Int).ModInverse(big.NewInt(121666), fieldP))
		return n.Mod(n, fieldP)
	}()
	sqrtM1 = new(big.Int).Exp(big.NewInt(2), new(big.Int).Div(new(big.Int).Sub(fieldP, big.NewInt(1)), big.NewInt(4)), fieldP)
)

// decode decodes a point by RFC 8032, section 5.1.3.
func decode(b []byte) [2]*big.Int {
	le := make([]byte, 32)
	for i := range le {
		le[i] = b[31-i]
	}
	sign := le[0] >> 7
	le[0] &= 0x7f
	y := new(big.Int).SetBytes(le)
	y2 := new(big.Int).Mul(y, y)
	u := new(big.Int).Sub(y2, big.NewInt(1))
	v := new(big.Int).Add(new(big.Int).Mul(curveD, y2), big.NewInt(1))
	x2 := new(big.Int).Mul(u, new(big.Int).ModInverse(v, fieldP))
	x2.Mod(x2, fieldP)
	x := new(big.Int).Exp(x2, new(big.Int).Div(new(big.Int).Add(fieldP, big.NewInt(3)), big.NewInt(8)), fieldP)
	if new(big.Int).Mod(new(big.Int).Sub(new(big.Int).Mul(x, x), x2), fieldP).Sign() != 0 {
		x.Mul(x, sqrtM1).Mod(x, fieldP)
	}
	if uint(x.Bit(0)) != uint(sign) {
		x.Sub(fieldP, x).Mod(x, fieldP)
	}
	return [2]*big.Int{x, y}
}

// encode encodes a point by RFC 8032, section 5.1.2.
func encode(p [2]*big.Int) []byte {
	be := p[1].FillBytes(make([]byte, 32))
	out := make([]byte, 32)
	for i := range out {
		out[i] = be[31-i]
	}
	out[31] |= byte(p[0].Bit(0)) << 7
	return out
}

// add adds two points of the curve.
func add(p, q [2]*big.Int) [2]*big.Int {
	x1y2 := new(big.Int).Mul(p[0], q[1])
	y1x2 := new(big.Int).Mul(p[1], q[0])
	x1x2 := new(big.Int).Mul(p[0], q[0])
	y1y2 := new(big.Int).Mul(p[1], q[1])
	dxy := new(big.Int).Mul(curveD, new(big.Int).Mul(x1x2, y1y2))
	dxy.Mod(dxy, fieldP)
	x := new(big.Int).Mul(new(big.Int).Add(x1y2, y1x2), new(big.Int).ModInverse(new(big.Int).Add(big.NewInt(1), dxy), fieldP))
	y := new(big.Int).Mul(new(big.Int).Add(y1y2, x1x2), new(big.Int).ModInverse(new(big.Int).Mod(new(big.Int).Sub(big.NewInt(1), dxy), fieldP), fieldP))
	return [2]*big.Int{x.Mod(x, fieldP), y.Mod(y, fieldP)}
}

// forged returns an Ed25519 signature of message that the bare equation of signing-2 accepts under the
// small-order key a, as the standard library's verifier, which has no check of the key, confirms: R =
// [S]B - [j]A for the j with [k]A = [j]A, k the challenge the equation computes from R, found by
// trying the eight multiples of A for S the scalar of each of a few keys of the generator's own.
// signing-1 refuses the key, so no verifier of this version accepts it.
func forged(a, message []byte) []byte {
	ap := decode(a)
	multiples := [][2]*big.Int{{big.NewInt(0), big.NewInt(1)}}
	for j := 1; j < 8; j++ {
		multiples = append(multiples, add(multiples[j-1], ap))
	}
	for i := 0; i < 256; i++ {
		seed := sha256.Sum256([]byte("placket vectors: a forgery under a small-order key " + strconv.Itoa(i)))
		h := sha512.Sum512(seed[:])
		h[0] &= 248
		h[31] &= 127
		h[31] |= 64
		be := make([]byte, 32)
		for k := range be {
			be[k] = h[31-k]
		}
		s := new(big.Int).Mod(new(big.Int).SetBytes(be), groupOrder).FillBytes(make([]byte, 32))
		sLE := make([]byte, 32)
		for k := range sLE {
			sLE[k] = s[31-k]
		}
		sb := decode(ed25519.NewKeyFromSeed(seed[:]).Public().(ed25519.PublicKey))
		for _, m := range multiples {
			neg := [2]*big.Int{new(big.Int).Mod(new(big.Int).Neg(m[0]), fieldP), m[1]}
			sig := append(encode(add(sb, neg)), sLE...)
			if ed25519.Verify(a, message, sig) {
				return sig
			}
		}
	}
	panic("no forgery under the small-order key")
}

// The layout of an ML-DSA-87 signature (FIPS 204, algorithm 26): c-tilde, 64 bytes; z, 4,480; and
// the hint, omega index bytes then one count byte for each of the k = 8 rows.
const (
	mlHint  = 64 + 4480
	mlOmega = 75
)

// hintTailSet returns the ML-DSA-87 signature with the last of the hint's unused index bytes set to 1:
// the same hint read by a decoder that ignores those bytes, and no signature to FIPS 204's, which
// requires them to be 0 (algorithm 21).
func hintTailSet(sig []byte) []byte {
	used := int(sig[len(sig)-1])
	if used >= mlOmega {
		panic("the signature's hint leaves no index byte unused")
	}
	out := append([]byte(nil), sig...)
	out[mlHint+mlOmega-1] = 1
	return out
}

// flipped returns sig with the lowest bit of its byte at i flipped.
func flipped(sig []byte, i int) []byte {
	out := append([]byte(nil), sig...)
	out[i] ^= 1
	return out
}

// otherSpelling returns the padded standard base64 of b, whose length is one more than a multiple
// of three, with the lowest of the four spare bits of its last character set: a string a lax decoder
// reads as b, and not b's one encoding.
func otherSpelling(b []byte) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	if len(b)%3 != 1 {
		panic("no spare bits to set")
	}
	s := []byte(kit.B64(b))
	at := len(s) - 3
	s[at] = alphabet[strings.IndexByte(alphabet, s[at])|1]
	return string(s)
}

// recordOf is a key record of the actor reference and the ML-DSA-87 public key given (signing-5),
// its Ed25519 signature ed over the record's signing bytes, or none when ed is nil, and its ML-DSA-87
// signature by the mediator's ML-DSA-87 key over them, valid when the public key is the mediator's.
func recordOf(actor string, mlPublic []byte, ed func(message []byte) []byte) kit.Obj {
	body := kit.Obj{"actor": actor, "ml-dsa-87": kit.HexOf(mlPublic)}
	m := kit.PAE(kit.TypeKeys, kit.Canon(body))
	sig := kit.Obj{"ml-dsa-87": kit.HexOf(kit.Mediator.MLSign(m))}
	if ed != nil {
		sig["ed25519"] = kit.HexOf(ed(m))
	}
	body["sig"] = sig
	return body
}

// hostileVectors are the receipts and key records of the hostile set that this group holds
// (conformance-vectors-12): each stripped, altered, of a small-order key, not in its one encoding or
// malformed, and each refused.
func hostileVectors() []kit.Vector {
	good := receipt(kit.PayloadType, nil)
	sigs := good["signatures"].([]any)
	edSig := kit.FromB64(sigs[0].(kit.Obj)["sig"].(string))
	mlSig := kit.FromB64(sigs[1].(kit.Obj)["sig"].(string))
	withEd := func(sig any) kit.Obj {
		c := kit.Copy(good).(kit.Obj)
		c["signatures"].([]any)[0].(kit.Obj)["sig"] = sig
		return c
	}
	upperID := kit.Copy(good).(kit.Obj)
	upperID["signatures"].([]any)[1].(kit.Obj)["keyid"] = strings.ToUpper(kit.Mediator.KeyID())

	// Under a key record whose actor is the identity, in its canonical encoding or in another: the
	// record and the receipt each carry an Ed25519 signature the bare equation accepts under that key,
	// and the mediator's ML-DSA-87 signature, so only signing-1 refuses them.
	underKey := func(key string) (kit.Obj, kit.Obj) {
		ref := "ed25519:" + key
		r := kit.Copy(good).(kit.Obj)
		r["signatures"].([]any)[0] = kit.Obj{"keyid": ref, "sig": kit.B64(underIdentity())}
		return recordOf(ref, kit.Mediator.MLPublic(), func([]byte) []byte { return underIdentity() }), r
	}
	smallRecord, smallReceipt := underKey(identity)
	otherRecord, otherReceipt := underKey(nonCanonical)
	mediatorEd := func(m []byte) []byte { return kit.Mediator.Sign(m) }

	refused := kit.Obj{"code": "signature", "index": 0}
	return []kit.Vector{
		verifyReceipt("receipt-with-no-signature", "receipt-1, receipt-6, conformance-vectors-12: a receipt whose signatures is an empty list fails signature",
			withSignatures(good), refused),
		verifyUnder("receipt-under-a-key-record-without-its-ed25519-signature", "signing-5, section 8 row 0, conformance-vectors-12: a key record without its Ed25519 signature is refused with reference",
			recordOf(kit.Mediator.Ref, kit.Mediator.MLPublic(), nil), good, kit.Obj{"code": "reference"}),
		verifyReceipt("receipt-ed25519-signature-with-one-bit-flipped", "receipt-6, conformance-vectors-12: a receipt whose Ed25519 signature has one bit of R flipped fails signature",
			withEd(kit.B64(flipped(edSig, 0))), refused),
		verifyReceipt("receipt-ml-dsa-signature-with-one-bit-flipped", "receipt-6, signing-5, conformance-vectors-12: a receipt whose ML-DSA-87 signature has one bit of its c-tilde flipped fails signature",
			withML(good, flipped(mlSig, 0)), refused),
		verifyUnder("receipt-under-a-key-record-of-a-small-order-key", "signing-1, signing-5, section 8 row 0, conformance-vectors-12: a key record whose actor is the identity point, with signatures the bare equation accepts, is refused with reference",
			smallRecord, smallReceipt, kit.Obj{"code": "reference"}),
		verifyUnder("receipt-under-a-key-record-of-a-non-canonical-key", "signing-1, signing-5, section 8 row 0, conformance-vectors-12: a key record whose actor is the identity point written as y = p + 1, with signatures the bare equation accepts, is refused with reference",
			otherRecord, otherReceipt, kit.Obj{"code": "reference"}),
		verifyReceipt("receipt-ml-dsa-signature-with-a-hint-not-in-its-one-encoding", "signing-5, receipt-6, conformance-vectors-12: an ML-DSA-87 signature whose hint has an unused index byte set fails signature",
			withML(good, hintTailSet(mlSig)), refused),
		verifyReceipt("receipt-ed25519-signature-in-another-base64-spelling", "receipt-1, section 8 row 3, conformance-vectors-12: an Ed25519 signature in base64 with a spare bit of its last character set fails signature",
			withEd(otherSpelling(edSig)), refused),
		verifyReceipt("receipt-ml-dsa-signature-by-the-pre-hash-variant", "signing-5, conformance-vectors-12: an ML-DSA-87 signature of the right bytes by HashML-DSA with SHA-512 under placket's context fails signature",
			withML(good, kit.Mediator.MLSignHashed(kit.PAE(kit.PayloadType, kit.FromB64(good["payload"].(string))))), refused),
		verifyReceipt("receipt-ml-dsa-signature-of-4626-bytes", "receipt-1, section 8 row 3, conformance-vectors-12: an ML-DSA-87 signature one byte short fails signature",
			withML(good, mlSig[:len(mlSig)-1]), refused),
		verifyReceipt("receipt-ml-dsa-keyid-in-uppercase", "receipt-1, section 8 row 3, conformance-vectors-12: an ML-DSA-87 entry whose keyid is the mediator's in uppercase fails signature",
			upperID, refused),
		verifyUnder("receipt-under-a-key-record-of-a-short-ml-dsa-key", "signing-5, section 8 row 0, conformance-vectors-12: a key record whose ML-DSA-87 key is one byte short is refused with reference",
			recordOf(kit.Mediator.Ref, kit.Mediator.MLPublic()[:2591], mediatorEd), good, kit.Obj{"code": "reference"}),
	}
}

func main() {
	d := declaration()
	withSig := kit.Unsigned(d)
	withSig["sig"] = strings.Repeat("0", 128)
	ref := kit.Proposer.Ref
	hexPart := strings.TrimPrefix(ref, "ed25519:")

	smallOrder := kit.Unsigned(d)
	smallOrder["actor"] = "ed25519:" + orderEight
	smallOrder["sig"] = kit.HexOf(forged(kit.FromHex(orderEight), kit.SigningBytes(smallOrder, kit.TypeDeclaration)))

	edited := kit.Copy(d).(kit.Obj)
	edited["terms"].([]any)[0].(kit.Obj)["stance"] = "need"

	upperSig := kit.Copy(d).(kit.Obj)
	upperSig["sig"] = strings.ToUpper(d["sig"].(string))

	malleated := kit.Copy(d).(kit.Obj)
	malleated["sig"] = kit.HexOf(plusL(kit.FromHex(d["sig"].(string))))

	spaced := strings.Replace(string(kit.Canon(d)), ",", " ,\n ", -1)

	vs := []kit.Vector{
		sign("sign-declaration", "signing-2: a declaration's signing bytes and its actor's signature under the declaration type URI",
			kit.Unsigned(d), kit.TypeDeclaration, kit.Proposer),
		sign("sign-binding", "signing-2: a binding's signing bytes and its principal's signature under the binding type URI",
			kit.Unsigned(binding(kit.TypeBinding)), kit.TypeBinding, kit.Principal),
		sign("sign-envelope", "signing-2: an envelope's signing bytes and its sender's signature under the envelope type URI",
			kit.Unsigned(envelope(kit.Proposer)), kit.TypeEnvelope, kit.Proposer),
		sign("sign-ignores-sig", "signing-2: a sig member present when an object is signed is ignored",
			withSig, kit.TypeDeclaration, kit.Proposer),

		verify("reference-forms", "signing-1: ed25519: and 64 lowercase hex names an actor, and its signature verifies",
			d, kit.TypeDeclaration, ref, true),
		verify("reference-uppercase", "signing-1: a reference in uppercase hex names no actor, so nothing verifies under it",
			d, kit.TypeDeclaration, "ed25519:"+strings.ToUpper(hexPart), false),
		verify("reference-short", "signing-1: a reference of 62 hex digits names no actor",
			d, kit.TypeDeclaration, "ed25519:"+hexPart[:62], false),
		verify("reference-other-prefix", "signing-1: a reference with the prefix ecdsa: names no actor",
			d, kit.TypeDeclaration, "ecdsa:"+hexPart, false),
		verify("small-order-key", "signing-1, conformance-vectors-12: a key that is a point of order 8 signs nothing, not even a signature the bare equation accepts under it",
			smallOrder, kit.TypeDeclaration, "ed25519:"+orderEight, false),
		verify("binding-verifies", "signing-2: a binding verifies under the binding type URI by its principal",
			binding(kit.TypeBinding), kit.TypeBinding, kit.Principal.Ref, true),
		verify("binding-under-declaration-uri", "signing-2: a binding signed under the declaration type URI fails under the binding's",
			binding(kit.TypeDeclaration), kit.TypeBinding, kit.Principal.Ref, false),
		verify("a-binding-under-the-old-domain", "signing-2, signing-4: a binding signed under the binding type URI on another host fails under the binding's",
			binding("https://placket.dev/binding/0.1"), kit.TypeBinding, kit.Principal.Ref, false),
		verify("envelope-verifies", "signing-2: an envelope verifies under the envelope type URI by its sender",
			envelope(kit.Proposer), kit.TypeEnvelope, kit.Proposer.Ref, true),
		verify("envelope-by-another-key", "signing-2: an envelope signed by another key fails under the caller's",
			envelope(kit.Applier), kit.TypeEnvelope, kit.Proposer.Ref, false),
		verify("malleated-signature", "signing-2: a valid signature whose S is replaced by S + L fails",
			malleated, kit.TypeDeclaration, ref, false),
		verify("edited-after-signing", "signing-2: a declaration edited after it was signed fails",
			edited, kit.TypeDeclaration, ref, false),
		verify("sig-uppercase", "signing-2: a sig in uppercase hex is not of the signature's form and fails",
			upperSig, kit.TypeDeclaration, ref, false),
		verify("sig-missing", "signing-2: an object with no sig fails",
			kit.Unsigned(d), kit.TypeDeclaration, ref, false),
		verify("canonical-form-is-signed", "signing-2: the signing bytes are over the canonical form, so whitespace in the input changes nothing",
			spaced, kit.TypeDeclaration, ref, true),
		verify("type-uri-of-the-operation", "signing-2: a declaration's signature fails under the envelope type URI",
			d, kit.TypeEnvelope, ref, false),

		sign("answer-sign-accepted", "maybe-11, signing-4: an accept's call, its digest and release, signed by its answerer under the answer type URI",
			kit.Unsigned(answerCall("accepted", kit.Decider)), kit.TypeAnswer, kit.Decider),
		sign("answer-sign-cancelled", "maybe-11, signing-4: a cancel's call, with no digest and no release, signed by its asker under the answer type URI",
			kit.Unsigned(answerCall("cancelled", kit.Proposer)), kit.TypeAnswer, kit.Proposer),
		verify("answer-verifies", "maybe-11, signing-2: an answer call verifies under the answer type URI by its from",
			answerCall("changed", kit.Decider), kit.TypeAnswer, kit.Decider.Ref, true),
		verify("answer-by-another-key", "maybe-11, signing-2: an answer call fails under a key other than the one that signed it",
			answerCall("declined", kit.Decider), kit.TypeAnswer, kit.Proposer.Ref, false),
		verify("answer-under-the-envelope-uri", "signing-2, signing-4: an answer call's signature fails under the envelope type URI",
			answerCall("accepted", kit.Decider), kit.TypeEnvelope, kit.Decider.Ref, false),
		verifyReceipt("receipt-answer-payload-type", "signing-4: a receipt under the answer type URI as its payload type is refused",
			receipt(kit.TypeAnswer, nil), kit.Obj{"code": "payload-type", "index": 0}),
		sign("acceptance-sign", "setup-contract-15, signing-4: a member's acceptance of its view, signed by the member under the acceptance type URI",
			kit.Unsigned(acceptance(kit.Applier)), kit.TypeAcceptance, kit.Applier),
		verify("acceptance-verifies", "setup-contract-15, signing-2: an acceptance verifies under the acceptance type URI by its from",
			acceptance(kit.Applier), kit.TypeAcceptance, kit.Applier.Ref, true),
		verify("acceptance-by-another-key", "setup-contract-15, signing-2: an acceptance fails under a key other than the one that signed it",
			acceptance(kit.Applier), kit.TypeAcceptance, kit.Proposer.Ref, false),
		verify("acceptance-under-the-declaration-uri", "signing-2, signing-4: an acceptance's signature fails under the declaration type URI",
			acceptance(kit.Applier), kit.TypeDeclaration, kit.Applier.Ref, false),
		verifyReceipt("receipt-acceptance-payload-type", "signing-4: a receipt under the acceptance type URI as its payload type is refused",
			receipt(kit.TypeAcceptance, nil), kit.Obj{"code": "payload-type", "index": 0}),

		verifyReceipt("receipt-verifies", "signing-4: a receipt's signature is a payload signature under application/vnd.in-toto+json",
			receipt(kit.PayloadType, nil), kit.Obj{"verified": 1}),
		verifyReceipt("receipt-malleated-signature", "signing-2: a receipt signature whose S is replaced by S + L fails signature",
			receipt(kit.PayloadType, plusL), kit.Obj{"code": "signature", "index": 0}),
		verifyReceipt("receipt-placket-payload-type", "signing-4: a receipt under a placket type URI as its payload type is refused",
			receipt(kit.TypeEnvelope, nil), kit.Obj{"code": "payload-type", "index": 0}),
	}
	kit.Main("signatures", append(append(vs, pairVectors()...), hostileVectors()...))
}
