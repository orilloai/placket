package conform

import (
	"errors"
	"strings"
	"testing"

	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/receipts"
)

// TestReceiptsAreVerifiedUnderTheSetsMediatorNeverTheirOwn gives the verifier the Accord id and its
// founding set, and a list of one receipt of this Accord and card that a stranger's pair signed,
// naming itself as the mediator. The receipt is read under the set's key record, never the keys the
// receipt names, so it fails validity: signature, at index 0 (verify-1, P17). The same receipt
// signed by the set's mediator conforms. Given the stranger's key record beside the set, the
// evidence fails founding: the set's key record is the one the receipts are read under.
func TestReceiptsAreVerifiedUnderTheSetsMediatorNeverTheirOwn(t *testing.T) {
	t.Parallel()
	w := journal(t)
	st, err := receipts.Decode(w.list[0])
	if err != nil {
		t.Fatal(err)
	}
	p, ap := ptesting.Key(t, "proposer").Reference(), ptesting.Key(t, "applier").Reference()
	pred := receipts.Predicate{Accord: w.accord, Card: st.Predicate.Card, Kind: receipts.KindCrossing, From: p, To: ap,
		At: "2026-11-12T09:00:00Z", Envelope: receipts.Envelope{Sender: p, Seq: 1, Hash: st.Predicate.Envelope.Hash},
		Verdict: "pass", Reason: "ok", By: receipts.By{Decider: receipts.ByTerms}}
	sub := receipts.Subject{Name: "note", Digest: strings.Repeat("cd", 32)}

	real := newSigner(t)
	real.add(t, sub, pred)
	e := w.evidence()
	e.Receipts = real.list
	if r, err := Check(e); err != nil || r.Mediator != ptesting.Pair(t, "mediator").Reference() {
		t.Fatalf("signed by the set's mediator: %+v, %v", r, err)
	}

	forged := newSigner(t)
	forged.key = ptesting.Pair(t, "stranger")
	forged.add(t, sub, pred)
	fs, err := receipts.Decode(forged.list[0])
	if err != nil || fs.Predicate.Mediator != ptesting.Key(t, "stranger").Reference() {
		t.Fatalf("the forged receipt names %q, %v", fs.Predicate.Mediator, err)
	}
	e.Receipts = forged.list
	var re *receipts.Error
	if r, err := Check(e); !errors.As(err, &re) || re.Code != receipts.CodeSignature || re.Index != 0 || r.Mediator != "" {
		t.Fatalf("signed by a mediator the receipt names: %+v, %v", r, err)
	}

	// The forger's own key record given beside the set: the set's key record is the one, so the
	// evidence fails founding before a receipt is read.
	e.Mediator = ptesting.RecordOf(t, forged.key)
	if r, err := Check(e); !isCode(err, CodeFounding, -1) || r.Mediator != "" {
		t.Fatalf("the forger's key record beside the set: %+v, %v", r, err)
	}
}
