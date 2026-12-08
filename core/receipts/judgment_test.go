package receipts_test

import (
	"errors"
	"reflect"
	"testing"

	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/receipts"
)

// judgmentOf is a judgment receipt's predicate from the asker to the receiver, of the give whose
// envelope is env: what the judge said, under the use its reason names, by the judge (receipt-13).
func judgmentOf(asker, receiver, verdict, reason, judge string, env receipts.Envelope) receipts.Predicate {
	p := predicateOf(receipts.KindJudgment, asker, receiver, verdict, reason, env)
	p.By = receipts.By{Decider: receipts.ByJudge, Judge: judge}
	return p
}

// TestAJudgmentReceiptsStatement holds receipt-4, receipt-11 and receipt-13 through section 8 row 4:
// a judgment receipt's verdict is pass, block or none and its reason decide or advise, by a judge,
// with its give's envelope; none, decide and advise are on no other receipt. Any other is
// statement-type at its index.
func TestAJudgmentReceiptsStatement(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	asker, receiver, answerer, _ := questionParties(t)
	env := receipts.Envelope{Sender: asker, Seq: 1, Hash: mhash}
	note := receipts.Subject{Name: "note", Digest: digestOf(1)}
	judge := receipts.By{Decider: receipts.ByJudge, Judge: "jev"}
	for _, c := range []struct {
		name, kind, verdict, reason string
		by                          receipts.By
		sender                      string
		ok                          bool
	}{
		{"a pass to decide", receipts.KindJudgment, "pass", "decide", judge, asker, true},
		{"a block to decide", receipts.KindJudgment, "block", "decide", judge, asker, true},
		{"none to decide", receipts.KindJudgment, "none", "decide", judge, asker, true},
		{"a pass to advise", receipts.KindJudgment, "pass", "advise", judge, asker, true},
		{"none to advise", receipts.KindJudgment, "none", "advise", judge, asker, true},
		{"an escalate", receipts.KindJudgment, "escalate", "decide", judge, asker, false},
		{"reason ok", receipts.KindJudgment, "pass", "ok", judge, asker, false},
		{"reason judge:jev", receipts.KindJudgment, "block", "judge:jev", judge, asker, false},
		{"reason maybe", receipts.KindJudgment, "none", "maybe", judge, asker, false},
		{"by the terms", receipts.KindJudgment, "pass", "decide", receipts.By{Decider: receipts.ByTerms}, asker, false},
		{"by an answer", receipts.KindJudgment, "pass", "advise", answerBy, asker, false},
		{"by the mediator", receipts.KindJudgment, "none", "advise", receipts.By{Decider: receipts.ByMediator, Event: receipts.EventDeadline}, asker, false},
		{"another member's envelope", receipts.KindJudgment, "none", "advise", judge, answerer, false},
		{"a crossing with verdict none", receipts.KindCrossing, "none", "ok", receipts.By{Decider: receipts.ByTerms}, asker, false},
		{"a crossing with reason decide", receipts.KindCrossing, "pass", "decide", judge, asker, false},
		{"a crossing block with reason advise", receipts.KindCrossing, "block", "advise", receipts.By{Decider: receipts.ByTerms}, asker, false},
		{"a resolution with reason advise", receipts.KindResolution, "block", "advise", answerBy, asker, false},
		{"a resolution with verdict none", receipts.KindResolution, "none", "declined", answerBy, asker, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := receipts.Envelope{Sender: c.sender, Seq: env.Seq, Hash: env.Hash}
			p := predicateOf(c.kind, asker, receiver, c.verdict, c.reason, e)
			p.By = c.by
			v, err := receipts.Verify(ptesting.RecordOf(t, med), journal(t, med, []entry{{note, p}}))
			if c.ok {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				got := v[0].Statement().Predicate
				if got.Kind != c.kind || got.Verdict != c.verdict || got.Reason != c.reason || got.By != c.by {
					t.Fatalf("read %q %q %q %+v", got.Kind, got.Verdict, got.Reason, got.By)
				}
				return
			}
			if !isCode(err, receipts.CodeStatementType, 0) {
				t.Fatalf("got %v, want statement-type at index 0", err)
			}
		})
	}
}

// TestAJudgmentReceiptIsInNoQuestion holds receipt-6 for receipt-13: a judgment receipt that carries
// a question's envelope, before or after the ask, belongs to no question, so the decline after it is
// the question's closing and the list verifies.
func TestAJudgmentReceiptIsInNoQuestion(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	asker, receiver, answerer, _ := questionParties(t)
	env := receipts.Envelope{Sender: asker, Seq: 1, Hash: mhash}
	asked := receipts.Subject{Name: "proposal", Digest: digestOf(1)}
	list := journal(t, med, []entry{
		{asked, judgmentOf(asker, receiver, "none", "decide", "jev", env)},
		{asked, predicateOf(receipts.KindCrossing, asker, receiver, "escalate", "maybe", env)},
		{asked, judgmentOf(asker, receiver, "block", "advise", "kev", env)},
		{asked, predicateOf(receipts.KindResolution, answerer, asker, "block", receipts.ReasonDeclined, env)},
	})
	v, err := receipts.Verify(ptesting.RecordOf(t, med), list)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	places, err := receipts.Releases(v)
	if err != nil {
		t.Fatalf("Releases: %v", err)
	}
	want := []receipts.Place{
		{Role: receipts.RoleJudgment, Question: -1},
		{Role: receipts.RoleQuestion, Question: 1},
		{Role: receipts.RoleJudgment, Question: -1},
		{Role: receipts.RoleClosing, Question: 1},
	}
	if !reflect.DeepEqual(places, want) {
		t.Fatalf("places %+v, want %+v", places, want)
	}
	sub, err := receipts.VerifySubset(ptesting.RecordOf(t, med), list[2:])
	if err != nil {
		t.Fatalf("VerifySubset: %v", err)
	}
	if sub.Places[0] != (receipts.Place{Role: receipts.RoleJudgment, Question: -1}) {
		t.Fatalf("subset place %+v", sub.Places[0])
	}
}

// TestACloseNeverNamesAJudgmentReceipt holds close-4 for receipt-13: a judgment receipt that passed
// queued nothing, so a close whose unfetched names it fails close, and one that names only the give's
// pass verifies.
func TestACloseNeverNamesAJudgmentReceipt(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	asker, receiver, _, _ := questionParties(t)
	env := receipts.Envelope{Sender: asker, Seq: 1, Hash: mhash}
	note := receipts.Subject{Name: "note", Digest: digestOf(1)}
	passed := predicateOf(receipts.KindCrossing, asker, receiver, "pass", "ok", env)
	passed.By = receipts.By{Decider: receipts.ByJudge, Judge: "jev"}
	list := journal(t, med, []entry{{note, judgmentOf(asker, receiver, "pass", "decide", "jev", env)}, {note, passed}})
	ids := make([]string, len(list))
	for i, r := range list {
		s, err := receipts.Decode(r)
		if err != nil {
			t.Fatal(err)
		}
		ids[i] = s.ID
	}
	closeWith := func(unfetched ...receipts.Unfetched) []byte {
		return buildClose(t, receipts.Close{Accord: accord, Card: card, At: closeAt,
			Chains: []receipts.Final{{From: asker, To: receiver, Seq: 2, Receipt: ids[1]}}, Unfetched: unfetched}, med)
	}
	key := ptesting.RecordOf(t, med)
	if _, err := receipts.Verify(key, append(append([][]byte{}, list...), closeWith(receipts.Unfetched{To: receiver, Receipt: ids[1]}))); err != nil {
		t.Fatalf("the give's pass alone: %v", err)
	}
	_, err := receipts.Verify(key, append(append([][]byte{}, list...), closeWith(receipts.Unfetched{To: receiver, Receipt: ids[0]}, receipts.Unfetched{To: receiver, Receipt: ids[1]})))
	if !isCode(err, receipts.CodeClose, 2) {
		t.Fatalf("got %v, want close at index 2", err)
	}
}

// TestAJudgmentReceiptIsNoEcho holds receipt-7 and crossing-5 for receipt-13: a judgment receipt
// that passed, its give's receipt cut, echoes no envelope, so the give is missing for its sender, and
// queued nothing, so it is not unrecorded for its receiver.
func TestAJudgmentReceiptIsNoEcho(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	asker, receiver, _, _ := questionParties(t)
	env := receipts.Envelope{Sender: asker, Seq: 1, Hash: mhash}
	note := receipts.Subject{Name: "note", Digest: digestOf(1)}
	list := journal(t, med, []entry{{note, judgmentOf(asker, receiver, "pass", "decide", "jev", env)}})
	rep, err := receipts.Reconcile(ptesting.RecordOf(t, med), accord, card, list, []receipts.Kept{
		{Actor: asker, Envelopes: []receipts.Envelope{{Seq: 1, Hash: mhash}}},
		{Actor: receiver},
	})
	if err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	want := receipts.Report{Missing: []receipts.Missed{{Actor: asker, Seq: 1}}}
	if !reflect.DeepEqual(rep, want) {
		t.Fatalf("report %+v, want %+v", rep, want)
	}
}

// TestShowAJudgmentReceipt holds receipt-8 for receipt-13: a judgment receipt shows its kind, what
// its judge said, the use and the judge.
func TestShowAJudgmentReceipt(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	asker, receiver, _, _ := questionParties(t)
	env := receipts.Envelope{Sender: asker, Seq: 1, Hash: mhash}
	list := journal(t, med, []entry{{receipts.Subject{Name: "note", Digest: digestOf(1)}, judgmentOf(asker, receiver, "none", "advise", "jev", env)}})
	lines, err := receipts.Show(list[0])
	if err != nil {
		t.Fatalf("Show: %v", err)
	}
	want := []string{"judgment from " + asker + " to " + receiver, "verdict none, reason advise", "by judge jev"}
	if !reflect.DeepEqual(lines[2:5], want) {
		t.Fatalf("lines %q, want %q", lines[2:5], want)
	}
}

// TestAKeptDeliveryIsACrossingOrResolution holds section 9 row 3 and receipt-13: a kept delivered
// receipt is a crossing or resolution receipt that passed to its party. A judgment receipt that says
// pass, to that party, queued nothing, so kept as a delivery it fails kept, while the give's own
// receipt beside it is a delivery.
func TestAKeptDeliveryIsACrossingOrResolution(t *testing.T) {
	t.Parallel()
	med := ptesting.Pair(t, "mediator")
	asker, receiver, _, _ := questionParties(t)
	env := receipts.Envelope{Sender: asker, Seq: 1, Hash: mhash}
	note := receipts.Subject{Name: "note", Digest: digestOf(1)}
	list := journal(t, med, []entry{
		{note, judgmentOf(asker, receiver, "pass", "decide", "jev", env)},
		{note, predicateOf(receipts.KindCrossing, asker, receiver, "pass", "ok", env)},
	})
	parties := func(delivered ...[]byte) []receipts.Kept {
		return []receipts.Kept{{Actor: asker, Envelopes: []receipts.Envelope{{Seq: 1, Hash: mhash}}}, {Actor: receiver, Delivered: delivered}}
	}
	if _, err := receipts.Reconcile(ptesting.RecordOf(t, med), accord, card, list, parties(list[1])); err != nil {
		t.Fatalf("the give's receipt kept as a delivery: %v", err)
	}
	_, err := receipts.Reconcile(ptesting.RecordOf(t, med), accord, card, list, parties(list[1], list[0]))
	var re *receipts.Error
	if !errors.As(err, &re) || *re != (receipts.Error{Code: receipts.CodeKept, Index: 1, Actor: receiver}) {
		t.Fatalf("a judgment receipt kept as a delivery: %v", err)
	}
}
