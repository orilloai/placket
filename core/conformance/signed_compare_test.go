package conformance

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/signing"
)

// writtenReceipt returns the receipt the mediator wrote at step 0 of a give vector, as JSON, and
// the mediator's key record, read.
func writtenReceipt(t *testing.T) (map[string]any, signing.Keys) {
	t.Helper()
	v := vectorFile(t, "crossing/a-give-then-the-end-state")
	r := v["steps"].([]any)[0].(map[string]any)["expect"].(map[string]any)["receipt"].(map[string]any)
	keys, ok := signing.ReadKeys(ptesting.Record(t, "mediator"))
	if !ok {
		t.Fatal("the mediator's key record does not read")
	}
	return r, keys
}

// copyOf returns a deep copy of a JSON value.
func copyOf(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// flipSig changes one byte of the signature of a receipt's entry i.
func flipSig(t *testing.T, r map[string]any, i int) {
	t.Helper()
	e := r["signatures"].([]any)[i].(map[string]any)
	sig, err := base64.StdEncoding.DecodeString(e["sig"].(string))
	if err != nil {
		t.Fatal(err)
	}
	sig[9] ^= 0x01
	e["sig"] = base64.StdEncoding.EncodeToString(sig)
}

func bytesOfJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestAWrittenReceiptThatDoesNotVerifyFailsItsPart compares a step's outcome, a delivery and a
// fetch's queue whose receipt, as written, has one byte of either signature changed, against the
// receipt as the vector holds it: each part fails, naming the receipt that does not verify, though
// signatures are never compared; and the receipt as written matches (conformance-vectors-5).
func TestAWrittenReceiptThatDoesNotVerifyFailsItsPart(t *testing.T) {
	t.Parallel()
	r, keys := writtenReceipt(t)
	shapes := map[string]func(receipt any) any{
		"an outcome": func(receipt any) any {
			return map[string]any{"verdict": "pass", "reason": "ok", "receiptId": "sha256:00", "receipt": receipt}
		},
		"a delivery": func(receipt any) any {
			return map[string]any{"delivery": map[string]any{"kind": "note", "text": "x", "receiptId": "sha256:00", "receipt": receipt}}
		},
		"a queue": func(receipt any) any {
			return map[string]any{"applier": []any{map[string]any{"text": "x", "receiptId": "sha256:00", "receipt": receipt}}}
		},
	}
	for name, shape := range shapes {
		want := bytesOfJSON(t, shape(r))
		if p := compareSigned(name, bytesOfJSON(t, shape(copyOf(t, r))), want, keys); p.Failure != "" {
			t.Fatalf("%s as written: %s", name, p.Failure)
		}
		for i := range 2 {
			bad := copyOf(t, r).(map[string]any)
			flipSig(t, bad, i)
			p := compareSigned(name, bytesOfJSON(t, shape(bad)), want, keys)
			if !strings.Contains(p.Failure, "does not verify under the mediator's key record") {
				t.Errorf("%s with signature %d changed: %+v", name, i, p)
			}
		}
	}
}

// TestADeliveredBodyIsComparedWhole compares a delivery whose data, the part's body, holds objects
// of a receipt's three members, one beside a receiptId and one not, against the same delivery with
// one of their signatures changed: each fails, since a body is compared whole, and the same
// delivery matches.
func TestADeliveredBodyIsComparedWhole(t *testing.T) {
	t.Parallel()
	r, keys := writtenReceipt(t)
	delivery := func(body any) any {
		return map[string]any{"delivery": map[string]any{"kind": "note", "data": body, "receiptId": "sha256:00", "receipt": copyOf(t, r)}}
	}
	looks := func() map[string]any { return copyOf(t, r).(map[string]any) }
	for name, body := range map[string]func(map[string]any) any{
		"beside a receiptId": func(o map[string]any) any { return map[string]any{"receiptId": "sha256:01", "receipt": o} },
		"on its own":         func(o map[string]any) any { return map[string]any{"copy": o} },
		"as the body":        func(o map[string]any) any { return o },
	} {
		want := bytesOfJSON(t, delivery(body(looks())))
		if p := compareSigned(name, bytesOfJSON(t, delivery(body(looks()))), want, keys); p.Failure != "" {
			t.Fatalf("%s, the same: %s", name, p.Failure)
		}
		changed := looks()
		changed["signatures"].([]any)[1].(map[string]any)["sig"] = "AAAA"
		if p := compareSigned(name, bytesOfJSON(t, delivery(body(changed))), want, keys); !strings.HasPrefix(p.Failure, "got ") {
			t.Errorf("%s, its signatures changed: %+v", name, p)
		}
	}
}

// TestASignatureTheVerifierWouldNotReadFailsItsPart compares an outcome and a delivery whose
// receipt, as written, holds either signature or its payload in a base64 text that decodes to the
// same bytes but is not their one encoding, with a line feed, a carriage return or both inside or at
// its end, against the receipt as the vector holds it: each part fails, as the receipt verifier
// refuses such a receipt, though the signatures' text is never compared.
func TestASignatureTheVerifierWouldNotReadFailsItsPart(t *testing.T) {
	t.Parallel()
	r, keys := writtenReceipt(t)
	shapes := map[string]func(receipt any) any{
		"an outcome": func(receipt any) any {
			return map[string]any{"verdict": "pass", "reason": "ok", "receiptId": "sha256:00", "receipt": receipt}
		},
		"a delivery": func(receipt any) any {
			return map[string]any{"delivery": map[string]any{"kind": "note", "text": "x", "receiptId": "sha256:00", "receipt": receipt}}
		},
	}
	texts := map[string]func(string) string{
		"a line feed at its end":            func(s string) string { return s + "\n" },
		"a carriage return at its end":      func(s string) string { return s + "\r" },
		"both at its end":                   func(s string) string { return s + "\r\n" },
		"a line feed after 64 characters":   func(s string) string { return s[:64] + "\n" + s[64:] },
		"a carriage return after 4 of them": func(s string) string { return s[:4] + "\r" + s[4:] },
	}
	for name, shape := range shapes {
		want := bytesOfJSON(t, shape(r))
		for how, text := range texts {
			for i := range 2 {
				bad := copyOf(t, r).(map[string]any)
				e := bad["signatures"].([]any)[i].(map[string]any)
				e["sig"] = text(e["sig"].(string))
				p := compareSigned(name, bytesOfJSON(t, shape(bad)), want, keys)
				if !strings.Contains(p.Failure, "does not verify under the mediator's key record") {
					t.Errorf("%s with signature %d holding %s: %+v", name, i, how, p)
				}
			}
			bad := copyOf(t, r).(map[string]any)
			bad["payload"] = text(bad["payload"].(string))
			if p := compareSigned(name, bytesOfJSON(t, shape(bad)), want, keys); p.Failure == "" {
				t.Errorf("%s with its payload holding %s passes", name, how)
			}
		}
	}
}
