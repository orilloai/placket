package receipts_test

import (
	"testing"

	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/receipts"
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
