package conform

import (
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/orilloai/placket/core/receipts"
)

// TestASaltOfAnotherLengthOpensNoPart takes the released proposal's delivery and moves bytes
// between its salt and its body, so that the salt's bytes followed by the body's are the same bytes
// and make the receipt's digest: a salt of 33 bytes with the body's suffix, and a salt of 31 bytes
// with a longer text. Each fails body at the receipt's index, since a salt is exactly 32 bytes
// (crossing-3); the delivery as it was is the part.
func TestASaltOfAnotherLengthOpensNoPart(t *testing.T) {
	t.Parallel()
	w := journal(t)
	r, err := Check(w.evidence())
	if err != nil {
		t.Fatal(err)
	}
	d := w.deliveries[1]
	if err := Body(r, d); err != nil {
		t.Fatalf("the delivery: %v", err)
	}
	var o map[string]json.RawMessage
	if err := json.Unmarshal(d, &o); err != nil {
		t.Fatal(err)
	}
	var saltHex, text string
	if json.Unmarshal(o["salt"], &saltHex) != nil || json.Unmarshal(o["text"], &text) != nil || text != body {
		t.Fatal("the delivery holds no salt or not the planted body")
	}
	salt, err := hex.DecodeString(saltHex)
	if err != nil || len(salt) != 32 {
		t.Fatalf("the delivery's salt is %d bytes, %v", len(salt), err)
	}
	joined := append(append([]byte(nil), salt...), body...)
	for _, n := range []int{33, 31} {
		s, b := joined[:n], string(joined[n:])
		if receipts.Digest(s, []byte(b)) != receipts.Digest(salt, []byte(body)) {
			t.Fatalf("a salt of %d bytes does not make the same digest", n)
		}
		c := map[string]json.RawMessage{}
		for k, v := range o {
			c[k] = v
		}
		c["salt"], _ = json.Marshal(hex.EncodeToString(s))
		c["text"], _ = json.Marshal(b)
		moved, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := Body(r, moved); !isCode(err, CodeBody, 3) {
			t.Fatalf("a salt of %d bytes: got %v, want body at 3", n, err)
		}
	}
}
