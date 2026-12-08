package conform

import (
	"testing"

	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/internal/shape"
	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/mediator"
	"github.com/orilloai/placket/core/signing"
)

// TestAReceiptUnderAnotherPrincipalsAccord runs two Accords on one mediator, as an operator runs one
// per principal it serves: the ask-and-log Accord, and the same members, terms, custody and identity
// under another principal, who signs every binding of its own Accord. A receipt of the second, checked
// with the first Accord's id and founding set, is valid and fails accord at index 0; checked with its
// own, it conforms. No tenant or account field tells the two apart: the principal in each binding
// does, through the Accord id (verify-2, setup-contract-17, P40).
func TestAReceiptUnderAnotherPrincipalsAccord(t *testing.T) {
	t.Parallel()
	first := journal(t)
	set, at := ptesting.Founding(t, "ask-and-log")

	v, _, err := shape.Decode(ptesting.Clear(t, set))
	if err != nil {
		t.Fatal(err)
	}
	clear := v.(shape.Object)
	other := ptesting.Key(t, "other-principal")
	for _, x := range clear["policy"].(shape.Object)["principals"].([]any) {
		x.(shape.Object)["principal"] = other.Reference()
	}
	policy, err := canonical.TypedHash(shape.Encode(clear["policy"]))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range clear["bindings"].([]any) {
		b := x.(shape.Object)
		delete(b, "sig")
		b["principal"], b["policy"] = other.Reference(), policy
		sig, err := signing.Sign(shape.Encode(b), signing.TypeBinding, other)
		if err != nil {
			t.Fatal(err)
		}
		b["sig"] = sig
	}
	second := ptesting.SealedByAll(t, shape.Encode(clear), at)
	m, err := mediator.Found(second, ptesting.Pair(t, "mediator"), at)
	if err != nil {
		t.Fatal(err)
	}
	if m.Accord() == first.accord {
		t.Fatal("the two Accords have one id")
	}
	p := ptesting.Key(t, "proposer")
	note := message(t, m.Accord(), "n-1", "note", "A note.")
	if _, err := m.Give(p.Reference(), note, envelope(t, 1, note, p), nil, "2026-11-12T09:00:00Z"); err != nil {
		t.Fatal(err)
	}

	e := first.evidence()
	e.Receipts, e.Answers = m.Receipts(), nil
	if r, err := Check(e); !isCode(err, CodeAccord, 0) || r.Mediator != ptesting.Pair(t, "mediator").Reference() {
		t.Fatalf("under the first Accord: %+v, %v, want accord at 0 and valid", r, err)
	}
	own := Evidence{Accord: m.Accord(), Founding: second.Set, Openings: second.Openings, Acceptances: second.Acceptances,
		Receipts: m.Receipts(), Kernel: kernelOf(second.Set)}
	if r, err := Check(own); err != nil || r.Members != 3 {
		t.Fatalf("under its own Accord: %+v, %v", r, err)
	}
}
