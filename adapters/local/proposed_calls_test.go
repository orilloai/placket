package local_test

import (
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/local"
	"github.com/orilloai/placket/core/answer"
)

// TestAProposedAccordRefusesEveryOtherCall calls a proposed Accord with every op but view and accept,
// each well formed: each is door not-founded, and nothing is written (setup-contract-15).
func TestAProposedAccordRefusesEveryOtherCall(t *testing.T) {
	t.Parallel()
	w, cfg, kept := proposed(t)
	start(t, cfg)
	question := "sha256:" + strings.Repeat("0", 64)
	for _, c := range []struct {
		who, op string
		args    map[string]any
	}{
		{"decider", local.OpResolve, w.answerArgs(t, "decider", question, answer.Accepted, "A report.")},
		{"decider", local.OpResolve, w.answerArgs(t, "decider", question, answer.Declined, "")},
		{"proposer", local.OpResult, map[string]any{"question": question}},
		{"applier", local.OpGet, map[string]any{}},
		{"decider", local.OpQuestions, map[string]any{}},
	} {
		if r := w.call(t, c.who, c.op, c.args); r.Door != local.NotFounded {
			t.Fatalf("a %s before every member accepted: %+v", c.op, r)
		}
	}
	if g := w.give(t, "proposer", "applier", "n-1", "note", "early"); g.Door != local.NotFounded {
		t.Fatalf("a give before every member accepted: %+v", g)
	}
	if len(w.receipts(t)) != 0 || *kept != nil {
		t.Fatal("a proposed Accord wrote something")
	}
}
