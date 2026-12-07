package conformance

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strconv"

	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/founding"
	"github.com/orilloai/placket/core/internal/shape"
	"github.com/orilloai/placket/core/setup"
	"github.com/orilloai/placket/core/signing"
)

// registered holds the handler of each operation the core can run. Each handler's file adds its own
// as the package starts, so a handler lands with the code it calls.
var registered = Handlers{}

// Default returns the handlers of the operations the core can run: every operation of
// conformance-vectors-4, and every step of a scenario, give, get, resolve and tick
// (conformance-vectors-3). A step whose op the vector format does not have is reported pending,
// which fails its vector.
func Default() Handlers {
	out := Handlers{}
	for op, h := range registered {
		out[op] = h
	}
	return out
}

// members reads a JSON object's members as raw bytes, as written.
type members map[string]json.RawMessage

func membersOf(b []byte) (members, bool) {
	var m members
	if err := json.Unmarshal(b, &m); err != nil || m == nil {
		return nil, false
	}
	return m, true
}

func (m members) str(name string) string {
	var s string
	_ = json.Unmarshal(m[name], &s)
	return s
}

func (m members) has(name string) bool {
	_, ok := m[name]
	return ok
}

// bytesOf reads a byte input given in one of its forms (conformance-vectors-8): a JSON value, whose
// bytes are its canonical form; text, whose bytes are its UTF-8; or hex.
func bytesOf(m members, value, text, hexName string) ([]byte, bool) {
	switch {
	case m.has(value):
		b, err := canonical.Form(m[value])
		return b, err == nil
	case m.has(text):
		var s string
		if json.Unmarshal(m[text], &s) != nil {
			return nil, false
		}
		return []byte(s), true
	case m.has(hexName):
		b, err := hex.DecodeString(m.str(hexName))
		return b, err == nil
	}
	return nil, false
}

func inputOf(m members) ([]byte, bool) { return bytesOf(m, "input", "inputText", "inputHex") }

// same compares two JSON values exactly, by their canonical bytes.
func same(a, b []byte) bool {
	ca, errA := canonical.Form(a)
	cb, errB := canonical.Form(b)
	return errA == nil && errB == nil && bytes.Equal(ca, cb)
}

func showBytes(b []byte) string {
	c, err := canonical.Form(b)
	if err != nil {
		return strconv.Quote(string(b))
	}
	return string(c)
}

// compare is one part: matched when got and want are the same JSON value.
func compare(name string, got, want []byte) Part {
	if same(got, want) {
		return Part{Name: name}
	}
	return Part{Name: name, Failure: "got " + showBytes(got) + ", want " + showBytes(want)}
}

func jsonOf(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func bad(name, why string) []Part { return []Part{{Name: name, Failure: why}} }

// inputsOf reads the founding inputs beside a vector's set (setup-contract-15, setup-contract-16):
// openings, a list of each opening under its actor's reference, given in one of the opening's forms,
// every member's when the vector has the member and none when it does not; and acceptances, the
// acceptance list in one of its forms, or none.
func inputsOf(m members, set []byte) (founding.Inputs, bool) {
	in := founding.Inputs{Set: set}
	if m.has("openings") {
		var items []members
		if json.Unmarshal(m["openings"], &items) != nil {
			return in, false
		}
		in.Openings = setup.Openings{ByActor: map[string][]byte{}}
		for _, it := range items {
			b, ok := bytesOf(it, "opening", "openingText", "openingHex")
			if !ok {
				return in, false
			}
			in.Openings.ByActor[it.str("actor")] = b
		}
	}
	if m.has("acceptances") || m.has("acceptancesText") || m.has("acceptancesHex") {
		b, ok := bytesOf(m, "acceptances", "acceptancesText", "acceptancesHex")
		if !ok {
			return in, false
		}
		in.Acceptances = b
	}
	return in, true
}

// compareSigned is one part of a scenario: matched when got and want are the same JSON value but
// for the signatures of the receipts in them, and every receipt in got verifies under keys, the
// mediator's key record. A receipt is compared by its payload type and payload, and its signatures
// are verified, never compared, since ML-DSA-87 signing may differ each time it runs
// (conformance-vectors-5). A receipt is the member receipt of an object beside its receiptId, as a
// step's outcome, a delivery, a release, a close and a final receipt hold it; anything inside a
// delivered part's data is a body, compared whole.
func compareSigned(name string, got, want []byte, keys signing.Keys) Part {
	g, gok := decodeNumbers(got)
	w, wok := decodeNumbers(want)
	if !gok || !wok {
		return compare(name, got, want)
	}
	if path, ok := receiptsVerify(g, "", &keys); !ok {
		return Part{Name: name, Failure: "the receipt at " + path + " does not verify under the mediator's key record: got " + showBytes(got)}
	}
	receiptsVerify(w, "", nil)
	if same(jsonOf(g), jsonOf(w)) {
		return Part{Name: name}
	}
	return Part{Name: name, Failure: "got " + showBytes(got) + ", want " + showBytes(want)}
}

// decodeNumbers decodes b as one JSON value, its numbers as written.
func decodeNumbers(b []byte) (any, bool) {
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return nil, false
	}
	return v, true
}

// receiptsVerify checks every receipt in v under keys, when keys is not nil, and leaves its
// signatures out of v, so that what remains is compared whole. It returns the path of the first
// receipt that does not verify. Nothing inside a member named data, a delivered part's body, is a
// receipt.
func receiptsVerify(v any, path string, keys *signing.Keys) (string, bool) {
	switch x := v.(type) {
	case map[string]any:
		_, id := x["receiptId"]
		for _, k := range sortedKeys(x) {
			if k == "data" {
				continue
			}
			if r, ok := x[k].(map[string]any); ok && k == "receipt" && id {
				if keys != nil && !envelopeVerifies(r, *keys) {
					return path + ".receipt", false
				}
				delete(r, "signatures")
				continue
			}
			if p, ok := receiptsVerify(x[k], path+"."+k, keys); !ok {
				return p, false
			}
		}
	case []any:
		for i, c := range x {
			if p, ok := receiptsVerify(c, path+"["+strconv.Itoa(i)+"]", keys); !ok {
				return p, false
			}
		}
	}
	return "", true
}

// sortedKeys returns an object's member names in order, so a failure names the same receipt each
// run.
func sortedKeys(o map[string]any) []string {
	out := make([]string, 0, len(o))
	for k := range o {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// envelopeVerifies reports whether r is a receipt the mediator of keys signed (receipt-1,
// signing-5): exactly payloadType, payload and signatures; the signatures exactly the Ed25519 entry
// and the ML-DSA-87 entry, in that order, each of exactly keyid, the key record's, and sig; the
// payload and both sigs in the one standard base64 encoding of their bytes, as the verifier reads
// them; and both signatures verify over the payload under its payload type. A mediator writes no
// third entry.
func envelopeVerifies(r map[string]any, keys signing.Keys) bool {
	if len(r) != 3 {
		return false
	}
	pt, _ := r["payloadType"].(string)
	ps, _ := r["payload"].(string)
	payload, ok := shape.Base64(ps)
	sigs, _ := r["signatures"].([]any)
	if !ok || len(sigs) != 2 {
		return false
	}
	ed, ok1 := entrySig(sigs[0], keys.Reference())
	ml, ok2 := entrySig(sigs[1], keys.KeyID())
	return ok1 && ok2 && keys.VerifyPayload(pt, payload, ed, ml)
}

// entrySig reads one signature entry: exactly keyid, which must be keyid, and sig, in the one
// standard base64 encoding of its bytes. A text the decoder would also read, with a line break in it
// for one, is refused, since the verifier refuses it and the comparison leaves the text out.
func entrySig(v any, keyid string) ([]byte, bool) {
	e, ok := v.(map[string]any)
	if !ok || len(e) != 2 || keyid == "" || e["keyid"] != keyid {
		return nil, false
	}
	s, ok := e["sig"].(string)
	if !ok {
		return nil, false
	}
	return shape.Base64(s)
}
