package local_test

import (
	"bytes"
	"encoding/base64"
	"reflect"
	"testing"
	"time"

	"github.com/orilloai/placket/core/receipts"
)

// journaled is each line of receipts.jsonl as what it states: its kind, verdict, reason and judge.
func (j *judged) journaled(t testing.TB) []string {
	t.Helper()
	var out []string
	for _, l := range bytes.Split(bytes.TrimSuffix(j.receipts(t), []byte("\n")), []byte("\n")) {
		st, err := receipts.Decode(l)
		if err != nil {
			t.Fatalf("a line of receipts.jsonl: %v", err)
		}
		p := st.Predicate
		out = append(out, p.Kind+" "+p.Verdict+" "+p.Reason+" "+p.By.Judge)
	}
	return out
}

// TestTheWindowJournalsEachJudgesCall stacks a, which says none, b, which blocks, and c: when the
// give replies, receipts.jsonl holds a's judgment receipt, none, decide, b's, block, decide, and the
// give's block by b, in that order, and none of c, never asked (receipt-13, journal-synced). A raw
// report is sent to no judge, so its give's receipt is journaled alone.
func TestTheWindowJournalsEachJudgesCall(t *testing.T) {
	t.Parallel()
	j := newJudged(t, []string{"a", "b", "c"}, uses("a", "decide", "b", "decide", "c", "decide"), false)
	j.fakes["b"].verdict = "block"
	start(t, j.window(t))
	rep := wait(t, j.giveAsync(t, "proposer", "applier", "r-1", "report", "text", "A report."))
	if rep.Outcome == nil || rep.Outcome.Verdict != "block" || rep.Outcome.Reason != "judge:b" {
		t.Fatalf("the report: %+v", rep.Outcome)
	}
	want := []string{"judgment none decide a", "judgment block decide b", "crossing block judge:b b"}
	if got := j.journaled(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("receipts.jsonl holds %q, want %q", got, want)
	}

	raw := newJudged(t, []string{"a"}, uses("a", "decide"), false)
	raw.fakes["a"].verdict = "pass"
	start(t, raw.window(t))
	rep = wait(t, raw.giveAsync(t, "proposer", "applier", "r-1", "report", "raw", base64.StdEncoding.EncodeToString([]byte{0xff})))
	if rep.Outcome == nil || rep.Outcome.Verdict != "escalate" {
		t.Fatalf("a raw report: %+v", rep.Outcome)
	}
	if got, want := raw.journaled(t), []string{"crossing escalate maybe "}; !reflect.DeepEqual(got, want) {
		t.Fatalf("a raw report's receipts.jsonl holds %q, want %q", got, want)
	}
}

// TestTheWindowJournalsEachAdvisersCall stacks decide a, which passes, and advise b, which blocks:
// the give's reply comes with a's judgment receipt and the give's pass journaled; once b's run comes
// back, its judgment receipt, block, advise, follows them, before the advised event (receipt-13).
func TestTheWindowJournalsEachAdvisersCall(t *testing.T) {
	t.Parallel()
	j := newJudged(t, []string{"a", "b"}, uses("a", "decide", "b", "advise"), false)
	j.fakes["a"].verdict = "pass"
	j.fakes["b"].verdict = "block"
	r := start(t, j.window(t))
	rep := wait(t, j.giveAsync(t, "proposer", "applier", "r-1", "report", "text", "A report."))
	if rep.Outcome == nil || rep.Outcome.Verdict != "pass" {
		t.Fatalf("the report: %+v", rep.Outcome)
	}
	advised(t, r)
	want := []string{"judgment pass decide a", "crossing pass ok a", "judgment block advise b"}
	if got := j.journaled(t); !reflect.DeepEqual(got, want) {
		t.Fatalf("receipts.jsonl holds %q, want %q", got, want)
	}
}

// TestAJudgeTheBudgetLeftHasNoReceipt stacks a, held past a budget of 500 ms, and b: a was asked and
// timed out, so its judgment receipt, none, decide, comes before the ask; b, never called, has a
// line in judged/, timeout, and no judgment receipt (receipt-13).
func TestAJudgeTheBudgetLeftHasNoReceipt(t *testing.T) {
	t.Parallel()
	j := newJudged(t, []string{"a", "b"}, uses("a", "decide", "b", "decide"), false)
	j.fakes["a"].hold = make(chan struct{})
	cfg := j.window(t)
	cfg.Budget = 500 * time.Millisecond
	start(t, cfg)
	rep := wait(t, j.giveAsync(t, "proposer", "applier", "r-1", "report", "text", "A report."))
	if rep.Outcome == nil || rep.Outcome.Verdict != "escalate" || j.fakes["b"].calls.Load() != 0 {
		t.Fatalf("the report: %+v, b asked %d times", rep.Outcome, j.fakes["b"].calls.Load())
	}
	if got, want := j.journaled(t), []string{"judgment none decide a", "crossing escalate maybe "}; !reflect.DeepEqual(got, want) {
		t.Fatalf("receipts.jsonl holds %q, want %q", got, want)
	}
	want := []string{`{"error":"timeout","judge":"a","outcome":"none","use":"decide"}`, `{"error":"timeout","judge":"b","outcome":"none","use":"decide"}`}
	if got := j.judgedLines(t, rep.Outcome.ReceiptID); !reflect.DeepEqual(got, want) {
		t.Fatalf("judged lines %v", got)
	}
}
