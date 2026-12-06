package receipts_test

import (
	"encoding/json"
	"testing"

	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/signing"
)

// TestAListWhollyAnotherMediatorsFailsAtItsFirstReceipt verifies a list that another key signed
// throughout, and names in each keyid and each predicate's mediator. The verifier takes the
// mediator's reference from its caller, never from a receipt, so the list fails signature at its
// first receipt (receipt-6, signing-2).
func TestAListWhollyAnotherMediatorsFailsAtItsFirstReceipt(t *testing.T) {
	t.Parallel()
	med, other := ptesting.Pair(t, "mediator"), ptesting.Pair(t, "stranger")
	list, _ := chain(t, other, 3)
	if _, err := receipts.Verify(ptesting.RecordOf(t, other), list); err != nil {
		t.Fatalf("the list does not verify under its own signer: %v", err)
	}
	if _, err := receipts.Verify(ptesting.RecordOf(t, med), list); !isCode(err, receipts.CodeSignature, 0) {
		t.Fatalf("Verify = %v, want signature at 0", err)
	}
	if _, err := receipts.VerifySubset(ptesting.RecordOf(t, med), list); !isCode(err, receipts.CodeSignature, 0) {
		t.Fatalf("VerifySubset = %v, want signature at 0", err)
	}
}

// TestAReceiptNamingAnotherKeyFails verifies receipts the mediator's pair signed whose Ed25519
// entry, or ML-DSA-87 entry, names another key's id, and a receipt whose Ed25519 signature is
// another key's, named in its keyid and its predicate, beside the mediator's ML-DSA-87 signature.
// The verifier takes both keys and both ids from the key record its caller gives, never from a
// receipt, so each fails signature at its index (receipt-1, receipt-6, signing-5).
func TestAReceiptNamingAnotherKeyFails(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	record := ptesting.RecordOf(t, med)
	stranger := ptesting.Pair(t, "stranger")
	for i, id := range []string{stranger.Reference(), stranger.KeyID()} {
		list, _ := chain(t, med, 2)
		e := envelopeOf(t, list[1])
		e["signatures"].([]any)[i].(map[string]any)["keyid"] = id
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := receipts.Verify(record, [][]byte{list[0], b}); !isCode(err, receipts.CodeSignature, 1) {
			t.Errorf("entry %d naming another key: %v, want signature at 1", i, err)
		}
	}
	mixed, err := signing.NewPair(ptesting.Key(t, "stranger"), ptesting.MLDSAKey(t, "mediator"))
	if err != nil {
		t.Fatal(err)
	}
	list, _ := chain(t, mixed, 1)
	if _, err := receipts.Verify(record, list); !isCode(err, receipts.CodeSignature, 0) {
		t.Errorf("another key's Ed25519 signature: %v, want signature at 0", err)
	}
}
