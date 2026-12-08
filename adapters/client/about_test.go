package client

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/signing"
)

// TestADeliveryIsUnderACrossingOrResolution reads one delivery under a crossing receipt that passed
// to the client's key, and the same delivery under a judgment receipt of the same give, which says
// pass to that key too: the first is what its receipt says it is, the second is not, since a
// judgment receipt let nothing cross (receipt-13).
func TestADeliveryIsUnderACrossingOrResolution(t *testing.T) {
	t.Parallel()
	key := func(name string) signing.Key {
		seed := sha256.Sum256([]byte("placket vectors: key " + name))
		k, err := signing.NewKey(seed[:])
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	me, from := key("applier"), key("proposer")
	b, err := os.ReadFile("../../api/testdata/worked/keys.json")
	if err != nil {
		t.Fatal(err)
	}
	var ks struct {
		Keys map[string]struct{ Seed string }
	}
	if err := json.Unmarshal(b, &ks); err != nil {
		t.Fatal(err)
	}
	med, err := keyfile.ParsePair([]byte(ks.Keys["mediator"].Seed + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	accord := "sha256:" + strings.Repeat("0", 64)
	c := &Client{key: me, m: Mediator{Accord: accord}}
	salt := strings.Repeat("ab", 32)
	sb, _ := hex.DecodeString(salt)
	text := "A note."
	subject := receipts.Subject{Name: "note", Digest: receipts.Digest(sb, []byte(text))}
	under := func(kind, reason string, by receipts.By) Delivery {
		p := receipts.Predicate{
			Accord: accord, Card: "sha256:" + strings.Repeat("1", 64), Kind: kind, From: from.Reference(), To: me.Reference(),
			At: "2026-11-12T09:00:00Z", Seq: 1, Envelope: receipts.Envelope{Sender: from.Reference(), Seq: 1, Hash: "sha256:" + strings.Repeat("2", 64)},
			Verdict: "pass", Reason: reason, By: by,
		}
		rc, v, err := receipts.Build(subject, p, med)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		return Delivery{ReceiptID: v.Statement().ID, Receipt: rc, MessageID: "m", Kind: "note", Salt: salt, Text: &text}
	}
	if !c.about(under(receipts.KindCrossing, "ok", receipts.By{Decider: receipts.ByTerms})) {
		t.Fatal("a delivery under a crossing receipt that passed is refused")
	}
	if c.about(under(receipts.KindJudgment, "decide", receipts.By{Decider: receipts.ByJudge, Judge: "jev"})) {
		t.Fatal("a delivery under a judgment receipt is taken")
	}
}
