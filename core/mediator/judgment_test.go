package mediator_test

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/orilloai/placket/core/composition"
	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/mediator"
	"github.com/orilloai/placket/core/receipts"
)

// stackedMediator founds the stacked judges' set of vectors/founding/: a report's rule lists jev and
// then kev to decide, and a memo's jev to decide and kev to advise.
func stackedMediator(t *testing.T) *mediator.Mediator {
	t.Helper()
	set, at := ptesting.Founding(t, "stacked")
	m, err := mediator.Found(set, ptesting.Pair(t, "mediator"), at)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// giveKind gives a part of kind from the proposer to the applier at seq, at 09:00:0seq, with the
// decide calls.
func giveKind(t *testing.T, m *mediator.Mediator, seq int64, kind string, calls []composition.Judgment) mediator.Outcome {
	t.Helper()
	p := ptesting.Key(t, "proposer")
	msg := message(t, m.Accord(), kind+"-"+string(rune('0'+seq)), ptesting.Key(t, "applier").Reference(), kind, "A "+kind+".", nil)
	out, err := m.Give(p.Reference(), msg, envelope(t, seq, msg, p), calls, "2026-11-12T09:00:0"+string(rune('0'+seq))+"Z")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func call(name string, v composition.Verdict) composition.Judgment {
	return composition.Judgment{Name: name, Verdict: v}
}

// none is a call that said neither pass nor block.
const none composition.Verdict = "none"

// judged is what a judgment outcome states: its verdict and reason, and its receipt's kind and judge.
type judged struct {
	verdict, reason, kind, judge string
}

// judgmentsOf reads what each outcome states, checking that its receipt states the same verdict and
// reason.
func judgmentsOf(t *testing.T, m *mediator.Mediator, outs []mediator.Outcome) []judged {
	t.Helper()
	var got []judged
	for _, o := range outs {
		st := statement(t, m, o.ReceiptID)
		if st.Predicate.Verdict != o.Verdict || st.Predicate.Reason != o.Reason {
			t.Fatalf("outcome %s %s, receipt %s %s", o.Verdict, o.Reason, st.Predicate.Verdict, st.Predicate.Reason)
		}
		got = append(got, judged{o.Verdict, o.Reason, st.Predicate.Kind, st.Predicate.By.Judge})
	}
	return got
}

// TestGiveWritesAReceiptPerDecideCall holds receipt-13's first scenario: jev says none and kev pass,
// so the mediator writes jev's judgment receipt, none, decide, kev's, pass, decide, and the give's
// pass by kev, in that order, each at the give's time, chained in the pair, with the give's subject
// and envelope; and kev's pass is the judgment composition is given.
func TestGiveWritesAReceiptPerDecideCall(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	out := giveKind(t, m, 1, "report", []composition.Judgment{call("jev", none), call("kev", composition.Pass)})
	if out.Verdict != "pass" || out.Reason != "ok" {
		t.Fatalf("the give is %s %s", out.Verdict, out.Reason)
	}
	want := []judged{{"none", "decide", receipts.KindJudgment, "jev"}, {"pass", "decide", receipts.KindJudgment, "kev"}}
	if got := judgmentsOf(t, m, out.Judgments); !reflect.DeepEqual(got, want) {
		t.Fatalf("judgments %+v, want %+v", got, want)
	}
	all := m.Receipts()
	if len(all) != 3 || !bytes.Equal(all[0], out.Judgments[0].Receipt) || !bytes.Equal(all[1], out.Judgments[1].Receipt) || !bytes.Equal(all[2], out.Receipt) {
		t.Fatalf("the mediator wrote %d receipts, not the two judgments and then the give's", len(all))
	}
	give := statement(t, m, out.ReceiptID)
	if give.Predicate.By != (receipts.By{Decider: receipts.ByJudge, Judge: "kev"}) || give.Predicate.Seq != 3 {
		t.Fatalf("the give's receipt is by %+v at seq %d", give.Predicate.By, give.Predicate.Seq)
	}
	for i, o := range out.Judgments {
		st := statement(t, m, o.ReceiptID)
		p := st.Predicate
		if p.From != give.Predicate.From || p.To != give.Predicate.To || p.At != give.Predicate.At ||
			p.Envelope != give.Predicate.Envelope || st.Subject != give.Subject || p.Seq != int64(i+1) {
			t.Fatalf("judgment %d states %+v of %+v", i, p, st.Subject)
		}
	}
	if q, ok := m.Queued(out.ReceiptID); !ok || q.To != ptesting.Key(t, "applier").Reference() {
		t.Fatal("the report is not queued")
	}
}

// TestGiveWritesNoReceiptForACallNotConsented holds receipt-13 and composition-7: a call after the
// one that decided, a call to a judge the rule lists only to advise, and one to a judge the rule does
// not list are none and in no receipt.
func TestGiveWritesNoReceiptForACallNotConsented(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name            string
		kind            string
		calls           []composition.Judgment
		verdict, reason string
		want            []judged
	}{
		{"a call after the block", "report", []composition.Judgment{call("jev", composition.Block), call("kev", composition.Pass)},
			"block", "judge:jev", []judged{{"block", "decide", receipts.KindJudgment, "jev"}}},
		{"an advise judge called to decide", "memo", []composition.Judgment{call("jev", none), call("kev", composition.Pass)},
			"escalate", "maybe", []judged{{"none", "decide", receipts.KindJudgment, "jev"}}},
		{"a judge the rule does not list", "report", []composition.Judgment{call("lev", composition.Pass)},
			"escalate", "maybe", nil},
		{"no call", "report", nil, "escalate", "maybe", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			m := stackedMediator(t)
			out := giveKind(t, m, 1, c.kind, c.calls)
			if out.Verdict != c.verdict || out.Reason != c.reason {
				t.Fatalf("the give is %s %s", out.Verdict, out.Reason)
			}
			if got := judgmentsOf(t, m, out.Judgments); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("judgments %+v, want %+v", got, c.want)
			}
			if len(m.Receipts()) != len(c.want)+1 {
				t.Fatalf("the mediator wrote %d receipts", len(m.Receipts()))
			}
		})
	}
}

// TestARejectedGiveWritesNoJudgment holds receipt-13 and crossing-7: a give the door rejects writes
// no judgment receipt, whatever calls it carries.
func TestARejectedGiveWritesNoJudgment(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	giveKind(t, m, 1, "report", nil)
	p := ptesting.Key(t, "proposer")
	msg := message(t, m.Accord(), "report-again", ptesting.Key(t, "applier").Reference(), "report", "Again.", nil)
	before := m.Receipts()
	if _, err := m.Give(p.Reference(), msg, envelope(t, 1, msg, p), []composition.Judgment{call("jev", composition.Pass)}, "2026-11-12T09:01:00Z"); !rejected(err, mediator.EnvelopeSequence) {
		t.Fatalf("got %v, want envelope-sequence", err)
	}
	if !reflect.DeepEqual(m.Receipts(), before) {
		t.Fatal("a rejected give wrote a receipt")
	}
}

// TestAdvisedWritesAReceiptPerAdviseCall holds receipt-13's third scenario: the memo is asked after
// jev's none, a report is asked after it, and then kev's advice on the memo is a judgment receipt,
// pass, advise, at the memo's time, after the report's receipt, chained in the pair; jev's call as
// advice, which the rule grants jev only to decide, is in none. The question stays open and nothing
// is queued.
func TestAdvisedWritesAReceiptPerAdviseCall(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	memo := giveKind(t, m, 1, "memo", []composition.Judgment{call("jev", none)})
	report := giveKind(t, m, 2, "report", nil)
	outs, err := m.Advised(memo.ReceiptID, []composition.Judgment{call("jev", composition.Pass), call("kev", composition.Pass)})
	if err != nil {
		t.Fatalf("Advised: %v", err)
	}
	want := []judged{{"pass", "advise", receipts.KindJudgment, "kev"}}
	if got := judgmentsOf(t, m, outs); !reflect.DeepEqual(got, want) {
		t.Fatalf("judgments %+v, want %+v", got, want)
	}
	all := m.Receipts()
	if len(all) != 4 || !bytes.Equal(all[3], outs[0].Receipt) {
		t.Fatalf("the advice is not the fourth receipt of %d", len(all))
	}
	st, asked, after := statement(t, m, outs[0].ReceiptID), statement(t, m, memo.ReceiptID), statement(t, m, report.ReceiptID)
	if st.Predicate.At != asked.Predicate.At || st.Predicate.Envelope != asked.Predicate.Envelope || st.Subject != asked.Subject ||
		st.Predicate.Seq != 4 || st.Predicate.Prev != after.ID {
		t.Fatalf("the advice states %+v", st.Predicate)
	}
	if !reflect.DeepEqual(m.Pending(), []string{memo.ReceiptID, report.ReceiptID}) {
		t.Fatalf("pending %v", m.Pending())
	}
	if _, ok := m.Queued(outs[0].ReceiptID); ok {
		t.Fatal("the advice queued a delivery")
	}
}

// TestAdvisedOnWhatNoJudgeAdvises holds receipt-13: advice on a give whose rule lists no advise
// judge writes nothing, and advice for a receipt that is no give's crossing receipt, a judgment
// receipt, an accept's closing, its release or no receipt at all, or to an unfounded mediator, is an
// error that writes nothing.
func TestAdvisedOnWhatNoJudgeAdvises(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	report := giveKind(t, m, 1, "report", []composition.Judgment{call("jev", composition.Pass)})
	before := m.Receipts()
	outs, err := m.Advised(report.ReceiptID, []composition.Judgment{call("jev", composition.Block), call("kev", composition.Block)})
	if err != nil || len(outs) != 0 {
		t.Fatalf("Advised on a report no judge advises: %d, %v", len(outs), err)
	}
	for name, id := range map[string]string{
		"a judgment receipt": report.Judgments[0].ReceiptID,
		"no receipt":         "sha256:" + string(bytes.Repeat([]byte("ab"), 32)),
	} {
		if _, err := m.Advised(id, []composition.Judgment{call("kev", composition.Pass)}); !errorCode(err, mediator.CodeJudged) {
			t.Fatalf("%s: got %v, want judged", name, err)
		}
	}
	if !reflect.DeepEqual(m.Receipts(), before) {
		t.Fatal("Advised wrote a receipt")
	}
	if _, err := (&mediator.Mediator{}).Advised(report.ReceiptID, nil); !errorCode(err, mediator.CodeUnfounded) {
		t.Fatalf("unfounded: %v", err)
	}

	// A report asked and accepted with release: its closing and its release, each by the answer.
	j := judgedMediator(t)
	asked := giveReport(t, j, 1, nil)
	d := ptesting.Key(t, "decider").Reference()
	resolved, err := j.Resolve(d, accept(t, j, d, asked.ReceiptID, true), "2026-11-12T09:01:00Z")
	if err != nil || len(resolved) != 2 {
		t.Fatalf("the accept with release: %d, %v", len(resolved), err)
	}
	before = j.Receipts()
	for name, id := range map[string]string{"a closing": resolved[0].ReceiptID, "a release": resolved[1].ReceiptID} {
		if _, err := j.Advised(id, []composition.Judgment{call("jev", composition.Pass)}); !errorCode(err, mediator.CodeJudged) {
			t.Fatalf("%s: got %v, want judged", name, err)
		}
	}
	if !reflect.DeepEqual(j.Receipts(), before) {
		t.Fatal("Advised on an answer's receipt wrote a receipt")
	}
}

// TestAdvisedAfterTheClose holds receipt-13's fourth scenario: once the Accord is closed, advice on
// an asked memo writes no receipt.
func TestAdvisedAfterTheClose(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	memo := giveKind(t, m, 1, "memo", nil)
	q, ok, err := m.Question(ptesting.Pair(t, "mediator").Reference(), memo.ReceiptID)
	if err != nil || !ok {
		t.Fatalf("the memo's question: %v", err)
	}
	set, foundedAt := ptesting.Founding(t, "stacked")
	c, _, _, err := mediator.Close(set, m.Receipts(), []mediator.Open{{Question: q.ID, Deadline: q.Deadline, Roles: q.Roles}}, nil,
		foundedAt, ptesting.Pair(t, "mediator"), "2026-11-12T09:30:00Z")
	if err != nil {
		t.Fatalf("Close: %v", err)
	}
	before := c.Receipts()
	outs, err := c.Advised(memo.ReceiptID, []composition.Judgment{call("kev", composition.Block)})
	if err != nil || len(outs) != 0 || !reflect.DeepEqual(c.Receipts(), before) {
		t.Fatalf("advice after the close wrote %d receipts, %v", len(outs), err)
	}
}

// TestReloadCarriesJudgmentReceipts holds record 0008 for receipt-13: a journal that ends in an
// advise judge's receipt, after the memo's ask, reloads, closing the memo's question as every reload
// does, in another pair; the next judgment receipt of the proposer's pair chains after that advice.
func TestReloadCarriesJudgmentReceipts(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	memo := giveKind(t, m, 1, "memo", []composition.Judgment{call("jev", none)})
	advice, err := m.Advised(memo.ReceiptID, []composition.Judgment{call("kev", composition.Pass)})
	if err != nil || len(advice) != 1 {
		t.Fatalf("Advised: %d, %v", len(advice), err)
	}
	med := ptesting.Pair(t, "mediator")
	var open []mediator.Open
	for _, id := range m.Pending() {
		q, ok, err := m.Question(med.Reference(), id)
		if err != nil || !ok {
			t.Fatalf("the question %s: %v", id, err)
		}
		open = append(open, mediator.Open{Question: q.ID, Deadline: q.Deadline, Roles: q.Roles})
	}
	set, foundedAt := ptesting.Founding(t, "stacked")
	r, outs, err := mediator.Reload(set, m.Receipts(), open, queuedOf(m), foundedAt, med, "2026-11-12T09:10:00Z")
	if err != nil || len(outs) != 1 || outs[0].Reason != receipts.ReasonUndeliverable {
		t.Fatalf("Reload: %d, %v", len(outs), err)
	}
	next := giveKind(t, r, 2, "report", []composition.Judgment{call("jev", composition.Block)})
	st := statement(t, r, next.Judgments[0].ReceiptID)
	if st.Predicate.Seq != 4 || st.Predicate.Prev != advice[0].ReceiptID {
		t.Fatalf("the next judgment is at seq %d after %s, want 4 after %s", st.Predicate.Seq, st.Predicate.Prev, advice[0].ReceiptID)
	}
}

// TestAHeldDeliveryOfAJudgmentReceipt holds record 0008 for receipt-13: a delivery given back that
// names a judgment receipt, which queued nothing, is refused with held.
func TestAHeldDeliveryOfAJudgmentReceipt(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	report := giveKind(t, m, 1, "report", []composition.Judgment{call("jev", composition.Pass)})
	q, ok := m.Queued(report.ReceiptID)
	if !ok {
		t.Fatal("the report is not queued")
	}
	forged := bytes.Replace(q.Delivery, []byte(report.ReceiptID), []byte(report.Judgments[0].ReceiptID), 1)
	forged = bytes.Replace(forged, report.Receipt, report.Judgments[0].Receipt, 1)
	set, foundedAt := ptesting.Founding(t, "stacked")
	_, _, err := mediator.Reload(set, m.Receipts(), nil, []mediator.Queued{{To: q.To, Delivery: forged}}, foundedAt, ptesting.Pair(t, "mediator"), "2026-11-12T09:10:00Z")
	if !errorCode(err, mediator.CodeHeld) {
		t.Fatalf("got %v, want held", err)
	}
}

// TestReloadTakesNoSequenceFromAJudgmentReceipt holds receipt-13 and crossing-4 through a torn
// write: a journal that kept a give's judgment receipts but lost its crossing receipt reloads with
// the give undecided, so the sender's retry of the same envelope is decided, not refused as a seq
// already accepted.
func TestReloadTakesNoSequenceFromAJudgmentReceipt(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	calls := []composition.Judgment{call("jev", none), call("kev", composition.Pass)}
	out := giveKind(t, m, 1, "report", calls)
	kept := m.Receipts()[:len(out.Judgments)]
	set, foundedAt := ptesting.Founding(t, "stacked")
	r, _, err := mediator.Reload(set, kept, nil, nil, foundedAt, ptesting.Pair(t, "mediator"), "2026-11-12T09:10:00Z")
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	again := giveKind(t, r, 1, "report", calls)
	if again.Verdict != "pass" || again.Reason != "ok" || len(again.Judgments) != 2 {
		t.Fatalf("the retried give is %s %s with %d judgments", again.Verdict, again.Reason, len(again.Judgments))
	}
}

// TestASameSecondRetryLooksLikeTheCutAttempt holds receipt-13's scenario of a give given again in
// the same second: a journal that kept a give's judgment receipts but lost its crossing receipt
// reloads, and the same envelope is given again at the same time with the same calls. The pair's
// chain then goes on from the cut attempt's judgment receipts, through the retry's, to the retry's
// crossing receipt, every one at that time with that envelope, so neither the chain, the `at` nor
// the envelope tells the cut attempt's judgment receipts from the retry's.
func TestASameSecondRetryLooksLikeTheCutAttempt(t *testing.T) {
	t.Parallel()
	m := stackedMediator(t)
	calls := []composition.Judgment{call("jev", none), call("kev", composition.Pass)}
	out := giveKind(t, m, 1, "report", calls)
	kept := m.Receipts()[:len(out.Judgments)]
	set, foundedAt := ptesting.Founding(t, "stacked")
	r, _, err := mediator.Reload(set, kept, nil, nil, foundedAt, ptesting.Pair(t, "mediator"), "2026-11-12T09:10:00Z")
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	again := giveKind(t, r, 1, "report", calls)
	st, err := verifyAll(ptesting.Record(t, "mediator"), r.Receipts())
	if err != nil {
		t.Fatalf("the receipts do not verify: %v", err)
	}
	want := []judged{
		{"none", "decide", receipts.KindJudgment, "jev"}, {"pass", "decide", receipts.KindJudgment, "kev"},
		{"none", "decide", receipts.KindJudgment, "jev"}, {"pass", "decide", receipts.KindJudgment, "kev"},
		{"pass", "ok", receipts.KindCrossing, "kev"},
	}
	if len(st) != len(want) {
		t.Fatalf("%d receipts, want %d", len(st), len(want))
	}
	if st[len(st)-1].ID != again.ReceiptID {
		t.Fatal("the retry's crossing receipt is not the last")
	}
	first := st[0].Predicate
	for i, s := range st {
		p := s.Predicate
		if got := (judged{p.Verdict, p.Reason, p.Kind, p.By.Judge}); got != want[i] {
			t.Fatalf("receipt %d is %v, want %v", i, got, want[i])
		}
		if p.At != "2026-11-12T09:00:01Z" || p.Envelope != first.Envelope || p.From != first.From || p.To != first.To {
			t.Fatalf("receipt %d is at %s with envelope %v from %s to %s, unlike the first", i, p.At, p.Envelope, p.From, p.To)
		}
		if i > 0 && p.Prev != st[i-1].ID {
			t.Fatalf("receipt %d does not follow receipt %d in the pair's chain", i, i-1)
		}
	}
}
