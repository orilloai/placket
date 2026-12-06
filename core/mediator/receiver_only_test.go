package mediator_test

import (
	"encoding/json"
	"testing"

	ptesting "github.com/orilloai/placket/core/internal/testing"
)

// TestADeliveryGoesToItsReceiverOnly gives one note to the applier. The proposer, who gave it, and
// the decider, a member it is not for, each fetch nothing, though a delivery is queued; the applier
// then fetches it, and a second fetch of its returns nothing (crossing-3).
func TestADeliveryGoesToItsReceiverOnly(t *testing.T) {
	t.Parallel()
	m := found(t)
	p, ap, d := ptesting.Key(t, "proposer"), ptesting.Key(t, "applier"), ptesting.Key(t, "decider")
	msg := message(t, m.Accord(), "n-1", ap.Reference(), "note", "A note for the applier.", nil)
	out, err := m.Give(p.Reference(), msg, envelope(t, 1, msg, p), nil, "2026-11-12T09:00:00Z")
	if err != nil || out.Verdict != "pass" {
		t.Fatalf("the give: %+v, %v", out, err)
	}
	for _, other := range []string{p.Reference(), d.Reference()} {
		if got, err := m.Get(other); got != nil || err != nil {
			t.Fatalf("a member the note is not for fetched %d bytes, %v", len(got), err)
		}
	}
	got, err := m.Get(ap.Reference())
	if err != nil || got == nil {
		t.Fatalf("the applier fetched %d bytes, %v", len(got), err)
	}
	var o struct {
		ReceiptID string `json:"receiptId"`
		MessageID string `json:"messageId"`
	}
	if err := json.Unmarshal(got, &o); err != nil || o.ReceiptID != out.ReceiptID || o.MessageID != "n-1" {
		t.Fatalf("the applier fetched %+v, want receipt %s and message n-1 (%v)", o, out.ReceiptID, err)
	}
	if again, err := m.Get(ap.Reference()); again != nil || err != nil {
		t.Fatalf("a second fetch got %d bytes, %v", len(again), err)
	}
}
