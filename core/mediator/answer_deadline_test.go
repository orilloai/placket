package mediator_test

import (
	"testing"

	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/mediator"
)

// TestAnAnswerAtOrAfterTheDeadlineIsRefused asks at 09:00, so the question's deadline is 10:00, and
// passes no time with Tick. The decider's accept at the deadline, a second after it and an hour
// after it is no-open-question, writes nothing and leaves the question open; its decline a second
// before the deadline closes it (maybe-7).
func TestAnAnswerAtOrAfterTheDeadlineIsRefused(t *testing.T) {
	t.Parallel()
	m := found(t)
	q := ask(t, m, 1, "p-1", "2026-11-12T09:00:00Z")
	d := ptesting.Key(t, "decider").Reference()
	for _, at := range []string{"2026-11-12T10:00:00Z", "2026-11-12T10:00:01Z", "2026-11-12T11:00:00Z"} {
		before, pending := m.Receipts(), m.Pending()
		_, err := m.Resolve(d, accept(t, m, d, q, true), at)
		if !rejected(err, mediator.NoOpenQuestion) || err.Error() != "mediator: rejected: no-open-question" {
			t.Fatalf("an accept at %s: got %v", at, err)
		}
		unchanged(t, m, before, pending)
		if len(pending) != 1 || pending[0] != q {
			t.Fatalf("at %s: pending %v", at, pending)
		}
	}
	outs, err := m.Resolve(d, decline(t, m, d, q), "2026-11-12T09:59:59Z")
	if err != nil || len(outs) != 1 || outs[0].Verdict != "block" || outs[0].Reason != "declined" {
		t.Fatalf("a decline before the deadline: %+v, %v", outs, err)
	}
}
