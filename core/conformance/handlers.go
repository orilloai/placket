package conformance

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"strconv"

	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/founding"
	"github.com/orilloai/placket/core/setup"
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

// compare is one part: matched when got and want are the same JSON value, each receipt in them
// compared by its payload type and payload, its signatures left out: they are verified, not compared,
// since ML-DSA-87 signing may differ each time it runs (conformance-vectors-5). The scenario verifies
// every receipt the mediator wrote under its key record.
func compare(name string, got, want []byte) Part {
	if same(unsigned(got), unsigned(want)) {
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

// unsigned returns b with the signatures of every receipt in it left out: a receipt is an object of
// exactly payloadType, payload and signatures (receipt-1). Bytes that are not JSON are returned as
// they are.
func unsigned(b []byte) []byte {
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return b
	}
	return jsonOf(dropSignatures(v))
}

// dropSignatures removes the signatures of every receipt in v.
func dropSignatures(v any) any {
	switch x := v.(type) {
	case map[string]any:
		_, p := x["payload"]
		_, t := x["payloadType"]
		_, s := x["signatures"]
		if p && t && s && len(x) == 3 {
			delete(x, "signatures")
		}
		for k, c := range x {
			x[k] = dropSignatures(c)
		}
	case []any:
		for i, c := range x {
			x[i] = dropSignatures(c)
		}
	}
	return v
}
