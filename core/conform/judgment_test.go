package conform

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/orilloai/placket/core/composition"
	"github.com/orilloai/placket/core/founding"
	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/mediator"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/setup"
)

// stacked is a journal of the stacked judges' set: a report jev calls none and kev passes, so it is
// kev's pass after jev's and kev's judgment receipts; a memo asked after jev's none; and kev's advice
// on the memo, pass (receipt-13). Its receipts are, in order: jev's on the report, kev's on the
// report, the report's pass, jev's on the memo, the memo's ask, and kev's advice. The mediator it
// returns still holds the report's delivery to the applier.
func stacked(t testing.TB) (founding.Inputs, Evidence, *mediator.Mediator) {
	t.Helper()
	set, at := ptesting.Founding(t, "stacked")
	m, err := mediator.Found(set, ptesting.Pair(t, "mediator"), at)
	if err != nil {
		t.Fatal(err)
	}
	p := ptesting.Key(t, "proposer")
	give := func(seq int64, kind string, calls ...composition.Judgment) mediator.Outcome {
		msg := message(t, m.Accord(), kind[:1]+"-1", kind, "A "+kind+".")
		out, err := m.Give(p.Reference(), msg, envelope(t, seq, msg, p), calls, "2026-11-12T09:00:0"+string(rune('0'+seq))+"Z")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	give(1, "report", composition.Judgment{Name: "jev", Verdict: "none"}, composition.Judgment{Name: "kev", Verdict: composition.Pass})
	memo := give(2, "memo", composition.Judgment{Name: "jev", Verdict: "none"})
	if _, err := m.Advised(memo.ReceiptID, []composition.Judgment{{Name: "kev", Verdict: composition.Pass}}); err != nil {
		t.Fatal(err)
	}
	return set, Evidence{Accord: m.Accord(), Founding: set.Set, Openings: set.Openings, Acceptances: set.Acceptances,
		Receipts: m.Receipts(), Kernel: kernelOf(set.Set)}, m
}

// TestJudgmentReceiptsConform holds verify-1 rows 3 and 4a and verify-2 for receipt-13: a journal
// whose judgment receipts each name a judge the give's rule lists with that use conforms; the report
// holds a decision for the two crossing receipts alone, at their indexes; and each member's view
// reads every receipt of its gives, the judgment receipts matching the asked rows that list their
// judges.
func TestJudgmentReceiptsConform(t *testing.T) {
	t.Parallel()
	set, e, _ := stacked(t)
	if len(e.Receipts) != 6 {
		t.Fatalf("the journal holds %d receipts, want 6", len(e.Receipts))
	}
	r, err := Check(e)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	var at []int
	for _, d := range r.Decisions {
		at = append(at, d.Index)
	}
	if !reflect.DeepEqual(at, []int{2, 4}) {
		t.Fatalf("decisions at %v, want [2 4]", at)
	}
	a, err := founding.Found(set, "2026-11-12T09:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range []string{"proposer", "applier"} {
		v, err := founding.View(a, ptesting.Key(t, member).Reference())
		if err != nil {
			t.Fatal(err)
		}
		e := e
		e.Openings, e.View = setup.Openings{}, v
		r, err := Check(e)
		if err != nil {
			t.Fatalf("%s's view: %v", member, err)
		}
		var read []string
		for _, x := range r.Viewed {
			m := "no"
			if x.Matches {
				m = "yes"
			}
			read = append(read, string(rune('0'+x.Index))+" "+x.Kind+" "+x.Outcome+" "+m)
		}
		want := "0 report asked yes; 1 report asked yes; 2 report asked yes; 3 memo asked yes; 4 memo asked yes; 5 memo asked yes"
		if got := strings.Join(read, "; "); got != want {
			t.Fatalf("%s's view read %q, want %q", member, got, want)
		}
	}
}

// TestAJudgmentReceiptTheRuleDoesNotGrant holds verify-1 rows 3 and 4a for receipt-13: a judgment
// receipt whose judge the give's rule lists with the other use, or does not list, or of a give no
// judge is asked about, fails decision at its index; read against a view with no opening, which row
// 3 cannot read, it fails view-conformance there.
func TestAJudgmentReceiptTheRuleDoesNotGrant(t *testing.T) {
	t.Parallel()
	set, e, _ := stacked(t)
	first, err := receipts.Decode(e.Receipts[0])
	if err != nil {
		t.Fatal(err)
	}
	a, err := founding.Found(set, "2026-11-12T09:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	v, err := founding.View(a, ptesting.Key(t, "applier").Reference())
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ kind, judge, use string }{
		"kev to advise on a report": {"report", "kev", "advise"},
		"jev to advise on a memo":   {"memo", "jev", "advise"},
		"kev to decide on a memo":   {"memo", "kev", "decide"},
		"a judge no card lists":     {"report", "lev", "decide"},
		"a kind no term asks about": {"note", "jev", "decide"},
	} {
		p := first.Predicate
		p.Reason, p.Verdict = c.use, "none"
		p.By = receipts.By{Decider: receipts.ByJudge, Judge: c.judge}
		s := newSigner(t)
		s.add(t, receipts.Subject{Name: c.kind, Digest: first.Subject.Digest}, p)
		bad := e
		bad.Receipts = s.list
		if _, err := Check(bad); !isCode(err, CodeDecision, 0) {
			t.Errorf("%s: got %v, want decision at 0", name, err)
		}
		bad.Openings, bad.View = setup.Openings{}, v
		if _, err := Check(bad); !isCode(err, CodeViewConformance, 0) {
			t.Errorf("%s with the applier's view: got %v, want view-conformance at 0", name, err)
		}
	}
}

// TestABodyUnderAJudgmentReceipt is verify-1 row 5 for receipt-13: the report's delivery to the
// applier is its pass's part, at index 2; the same delivery naming either judgment receipt of the
// report, whose subject is the same part, fails body at that receipt's index, since a judgment
// receipt is the receipt of no delivery.
func TestABodyUnderAJudgmentReceipt(t *testing.T) {
	t.Parallel()
	_, e, m := stacked(t)
	r, err := Check(e)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	d, _ := m.Get(ptesting.Key(t, "applier").Reference())
	if d == nil {
		t.Fatal("the applier has no delivery")
	}
	if err := Body(r, d); err != nil {
		t.Fatalf("the report's delivery: %v", err)
	}
	var o map[string]json.RawMessage
	if err := json.Unmarshal(d, &o); err != nil {
		t.Fatal(err)
	}
	pass, err := receipts.Decode(e.Receipts[2])
	if err != nil || string(o["receiptId"]) != `"`+pass.ID+`"` {
		t.Fatalf("the delivery's receipt is not the pass at 2: %s, %v", o["receiptId"], err)
	}
	for _, i := range []int{0, 1} {
		s, err := receipts.Decode(e.Receipts[i])
		if err != nil || s.Predicate.Kind != receipts.KindJudgment || s.Subject != pass.Subject {
			t.Fatalf("receipt %d: %+v of %+v, %v", i, s.Predicate, s.Subject, err)
		}
		c := map[string]json.RawMessage{}
		for k, v := range o {
			c[k] = v
		}
		c["receiptId"], c["receipt"] = json.RawMessage(`"`+s.ID+`"`), json.RawMessage(e.Receipts[i])
		b, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := Body(r, b); !isCode(err, CodeBody, i) {
			t.Errorf("under judgment receipt %d: got %v, want body at %d", i, err, i)
		}
	}
}
