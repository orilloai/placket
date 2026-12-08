package judge_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/judge"
	"github.com/orilloai/placket/core/setup"
)

// A deadlines is a judge that notes when its context's deadline falls and how long it had left when
// it was asked, and says none; with wait set, it first waits that long.
type deadlines struct {
	wait time.Duration
	mu   sync.Mutex
	at   []time.Time
	left []time.Duration
}

func (d *deadlines) Judge(ctx context.Context, _ judge.Request) (judge.Answer, error) {
	dl, ok := ctx.Deadline()
	d.mu.Lock()
	if ok {
		d.at, d.left = append(d.at, dl), append(d.left, time.Until(dl))
	}
	d.mu.Unlock()
	time.Sleep(d.wait)
	return judge.Answer{Verdict: "abstain"}, nil
}

// one is the deadline and the time left of the one call a deadlines judge had, or the test fails.
func (d *deadlines) one(t *testing.T, name string) (time.Time, time.Duration) {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.at) != 1 {
		t.Fatalf("%s was asked with %d deadlines", name, len(d.at))
	}
	return d.at[0], d.left[0]
}

// TestTheBudgetIsTwentySeconds is the budget docs/adr/0009-who-decided.md sets: 20 seconds.
func TestTheBudgetIsTwentySeconds(t *testing.T) {
	t.Parallel()
	if judge.Budget != 20*time.Second {
		t.Fatalf("Budget = %v, want 20s", judge.Budget)
	}
}

// TestRunsJudgesShareOneBudget runs two decide judges with a budget of 10 seconds: the first is
// asked with no more than the budget left, and the second with the same deadline, since a rule's
// decide judges have the budget together.
func TestRunsJudgesShareOneBudget(t *testing.T) {
	t.Parallel()
	a, b := &deadlines{wait: 20 * time.Millisecond}, &deadlines{}
	s := judge.Stack{configured("a", setup.Decide, 0, a), configured("b", setup.Decide, 0, b)}
	if j, recs := judge.Run(context.Background(), s, request, 10*time.Second); j != nil || len(recs) != 2 {
		t.Fatalf("Run = %+v, %d records", j, len(recs))
	}
	atA, leftA := a.one(t, "a")
	atB, _ := b.one(t, "b")
	if leftA > 10*time.Second || leftA < 9*time.Second {
		t.Fatalf("a had %v of a budget of 10s", leftA)
	}
	if !atB.Equal(atA) {
		t.Fatalf("b's deadline is %v after a's", atB.Sub(atA))
	}
}

// TestEachAdviseRunHasItsOwnBudget runs two advise judges with a budget of 10 seconds, the first
// taking 50 ms: each is asked with no more than the budget left, and the second's deadline falls at
// least 50 ms after the first's.
func TestEachAdviseRunHasItsOwnBudget(t *testing.T) {
	t.Parallel()
	a, b := &deadlines{wait: 50 * time.Millisecond}, &deadlines{}
	s := judge.Stack{configured("a", setup.Advise, 0, a), configured("b", setup.Advise, 0, b)}
	if recs := judge.Advise(context.Background(), s, request, 10*time.Second); len(recs) != 2 {
		t.Fatalf("Advise left %d records", len(recs))
	}
	atA, leftA := a.one(t, "a")
	atB, leftB := b.one(t, "b")
	for name, left := range map[string]time.Duration{"a": leftA, "b": leftB} {
		if left > 10*time.Second || left < 9*time.Second {
			t.Fatalf("%s had %v of a budget of 10s", name, left)
		}
	}
	if atB.Sub(atA) < 50*time.Millisecond {
		t.Fatalf("b's deadline is %v after a's, want at least 50ms", atB.Sub(atA))
	}
}

// TestAnAnswerBesideAnErrorIsNone runs a judge that returns a pass at a score of 100 together with
// an error: the error wins, and the run is none with the error's code, a *judge.Error's own or
// unreachable for any other (composition-7).
func TestAnAnswerBesideAnErrorIsNone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		err  error
		code judge.Code
	}{
		{"a status", &judge.Error{Code: judge.CodeStatus}, judge.CodeStatus},
		{"another error", errors.New("dial: refused"), judge.CodeUnreachable},
	} {
		f := &fake{answer: judge.Answer{Verdict: "pass", Score: score(100), Output: []byte("It passes.")}, err: c.err}
		j, recs := judge.Run(context.Background(), judge.Stack{configured("a", setup.Decide, 0, f)}, request, time.Second)
		want := []judge.Record{{Judge: "a", Use: "decide", Outcome: "none", Error: string(c.code)}}
		if j != nil || !reflect.DeepEqual(recs, want) {
			t.Fatalf("%s: %+v, %s", c.name, j, lines(recs))
		}
	}
}

// TestAJudgeTheBudgetLeftIsUnasked runs two decide judges with a budget of 500 ms, the first taking
// 1.5 s: the first was asked and timed out, and the second, never called, is timeout and unasked,
// so no judgment receipt names it (receipt-13).
func TestAJudgeTheBudgetLeftIsUnasked(t *testing.T) {
	t.Parallel()
	a, b := &deadlines{wait: 1500 * time.Millisecond}, &deadlines{}
	s := judge.Stack{configured("a", setup.Decide, 0, a), configured("b", setup.Decide, 0, b)}
	_, recs := judge.Run(context.Background(), s, request, 500*time.Millisecond)
	if len(recs) != 2 || recs[0].Unasked || recs[0].Error != string(judge.CodeTimeout) ||
		!recs[1].Unasked || recs[1].Error != string(judge.CodeTimeout) || len(b.at) != 0 {
		t.Fatalf("records: a unasked %v %q, b unasked %v %q, b asked %d times", recs[0].Unasked, recs[0].Error, recs[1].Unasked, recs[1].Error, len(b.at))
	}
}
