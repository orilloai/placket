package local_test

import (
	"bytes"
	"context"
	"sync"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/judge"
	"github.com/orilloai/placket/adapters/local"
)

// A leftJudge is a judge that notes how long its context had left when it was asked, and says none.
type leftJudge struct {
	mu   sync.Mutex
	left []time.Duration
}

func (l *leftJudge) Judge(ctx context.Context, _ judge.Request) (judge.Answer, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if dl, ok := ctx.Deadline(); ok {
		l.left = append(l.left, time.Until(dl))
	} else {
		l.left = append(l.left, -1)
	}
	return judge.Answer{Verdict: "abstain"}, nil
}

// TestTheWindowsBudgetIsTwentySeconds starts a window that sets no budget and gives a judged report:
// its judge is asked with no more than 20 seconds left, and more than 19 (docs/adr/0009-who-decided.md).
func TestTheWindowsBudgetIsTwentySeconds(t *testing.T) {
	t.Parallel()
	j := newJudged(t, []string{"a"}, uses("a", "decide"), false)
	l := &leftJudge{}
	cfg := j.window(t)
	cfg.NewJudge = func(judge.Config) judge.Judge { return l }
	start(t, cfg)
	if rep := wait(t, j.giveAsync(t, "proposer", "applier", "r-1", "report", "text", "A report.")); rep.Outcome == nil || rep.Outcome.Verdict != "escalate" {
		t.Fatalf("the report: %+v", rep.Outcome)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.left) != 1 || l.left[0] > 20*time.Second || l.left[0] < 19*time.Second {
		t.Fatalf("the judge was asked with %v left", l.left)
	}
}

// TestNoJudgeWhenAQuestionTimesOut asks a judged report's question, and lets its timeout pass: the
// tick closes the question, and no judge is asked again (maybe-1).
func TestNoJudgeWhenAQuestionTimesOut(t *testing.T) {
	t.Parallel()
	j := newJudged(t, []string{"a"}, uses("a", "decide"), false)
	start(t, j.window(t))
	rep := wait(t, j.giveAsync(t, "proposer", "applier", "r-1", "report", "text", "A report."))
	if rep.Outcome == nil || rep.Outcome.Verdict != "escalate" {
		t.Fatalf("the report: %+v", rep.Outcome)
	}
	asked := j.fakes["a"].calls.Load()
	before := bytes.Count(j.receipts(t), []byte("\n"))
	j.clock.Set(j.clock.Now().Add(2 * time.Hour))
	if qs := j.call(t, "decider", local.OpQuestions, map[string]any{}); len(qs.Questions) != 0 {
		t.Fatalf("the question is open after its timeout: %+v", qs.Questions)
	}
	if after := bytes.Count(j.receipts(t), []byte("\n")); after != before+1 {
		t.Fatalf("the timeout wrote %d receipts", after-before)
	}
	if n := j.fakes["a"].calls.Load(); n != asked {
		t.Fatalf("a judge was asked when the question timed out: %d, then %d", asked, n)
	}
}
