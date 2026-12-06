package conform

import (
	"strings"
	"testing"

	"github.com/orilloai/placket/core/answer"
	ptesting "github.com/orilloai/placket/core/internal/testing"
	"github.com/orilloai/placket/core/receipts"
)

// TestAWitnessRechecksTheQuestionTheDigestAndTheAction gives the worked journal's accept and its
// release, each naming a call the decider signed by its typed hash, where the call names another
// question, another digest, or a change and not an accept. The receipt says an answer the call does
// not say, so the accept fails witness at its index and is contradicted (verify-3, row 4).
func TestAWitnessRechecksTheQuestionTheDigestAndTheAction(t *testing.T) {
	t.Parallel()
	w := journal(t)
	call, err := answer.Read(w.call)
	if err != nil {
		t.Fatal(err)
	}
	stAsk, _ := receipts.Decode(w.list[1])
	stAccept, _ := receipts.Decode(w.list[2])
	stRelease, _ := receipts.Decode(w.list[3])
	pair := [2]string{stAsk.Predicate.From, stAsk.Predicate.To}
	other := "sha256:" + strings.Repeat("ab", 32)
	for name, c := range map[string]answer.Call{
		"another question": {Accord: call.Accord, Question: other, Action: call.Action, Digest: call.Digest, Release: true},
		"another digest":   {Accord: call.Accord, Question: call.Question, Action: call.Action, Digest: strings.Repeat("ef", 32), Release: true},
		"a change":         {Accord: call.Accord, Question: call.Question, Action: answer.Changed, Digest: call.Digest, Release: true},
	} {
		b, err := answer.Sign(c, ptesting.Key(t, "decider"))
		if err != nil {
			t.Fatal(err)
		}
		by := receipts.By{Decider: receipts.ByAnswer, Answer: answer.ID(b)}
		s := newSigner(t)
		s.list = append(s.list, w.list[0], w.list[1])
		s.chains[pair], s.ids[pair] = 2, stAsk.ID
		a := stAccept.Predicate
		a.By = by
		s.add(t, stAccept.Subject, a)
		rl := stRelease.Predicate
		rl.By = by
		s.add(t, stRelease.Subject, rl)
		e := w.evidence()
		e.Receipts, e.Answers = s.list, [][]byte{b}
		r, err := Check(e)
		if !isCode(err, CodeWitness, 2) {
			t.Fatalf("%s: got %v, want witness at 2", name, err)
		}
		if r.Decisions[2].Witness != Contradicted {
			t.Fatalf("%s: the accept is %q, want %q", name, r.Decisions[2].Witness, Contradicted)
		}
	}
}
