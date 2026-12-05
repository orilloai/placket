package cli_test

import (
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/cli"
)

// verdictsAfterNotVerified checks that what a command printed on standard error starts with not
// verified, once, and that the lines after it start with the verdicts want, in order; and, for its
// --json run, that the object holds verified, false (receipt-8, commands-2).
func verdictsAfterNotVerified(t *testing.T, what string, r result, want ...string) {
	t.Helper()
	l := r.lines()
	if len(l) < len(want)+1 || l[0] != cli.LineNotVerified {
		t.Fatalf("%s: standard error does not start with %q: %v", what, cli.LineNotVerified, r)
	}
	for i, w := range want {
		if !strings.HasPrefix(l[i+1], w+" ") {
			t.Fatalf("%s: line %d is not %s: %v", what, i+2, w, r)
		}
	}
	if strings.Count(r.stderr, cli.LineNotVerified+"\n") != 1 {
		t.Fatalf("%s: %q more than once: %v", what, cli.LineNotVerified, r)
	}
}

// TestGiveSaysNotVerified gives a part that passes, one that blocks and one that is asked about: give
// prints the outcome's receipt as the window returned it, without verifying it, so standard error
// starts with not verified, then the outcome; with --json the object holds verified, false. A give
// the window refuses prints no verdict, and says nothing of verifying (commands-2).
func TestGiveSaysNotVerified(t *testing.T) {
	t.Parallel()
	peers := newAccord(t, "ann", "bob")
	peers.start(t)
	six := newAccord(t, "proposer", "applier", "decider")
	six.start(t)
	for _, c := range []struct {
		a              *accord
		from, to, kind string
		word           string
		code           int
	}{
		{peers, "ann", "bob", "note", "pass", 0},
		{peers, "ann", "bob", "memo", "block", 1},
		{six, "proposer", "applier", "proposal", "ask", 4},
	} {
		args := c.a.as(c.from, "give", "--to", c.a.refs[c.to], "--kind", c.kind, "--text", "A part.")
		r := run(t, env(), args...)
		if r.code != c.code {
			t.Fatalf("give %s: %v", c.kind, r)
		}
		verdictsAfterNotVerified(t, "give "+c.kind, r, c.word)
		if len(r.lines()) != 2 {
			t.Fatalf("give %s: %v", c.kind, r)
		}
		j := run(t, env(), append(args, "--json")...)
		verdictsAfterNotVerified(t, "give "+c.kind+" --json", j, c.word)
		is(t, object(t, j), "verified", "false")
	}
	r := run(t, env(), peers.as("stranger", "give", "--to", peers.refs["bob"], "--kind", "note", "--text", "A part.", "--json")...)
	if r.code != 2 || r.stderr != "rejected not-a-member\n" || r.stdout != `{"exit":2,"rejection":"not-a-member"}`+"\n" {
		t.Fatalf("a refused give: %v", r)
	}
}

// TestGiveWaitSaysNotVerifiedOnce gives a proposal with --wait and --json that the decider accepts:
// the wait prints not verified once, before the ask, and not again before the closing, and its object
// holds verified, false (commands-2).
func TestGiveWaitSaysNotVerifiedOnce(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "proposer", "applier", "decider")
	a.start(t)
	q, w := a.ask(t, "Rename the column total to amount.", "billing", "--json")
	must(t, a.as("decider", "answer", "--question", q)...)
	r := w.end(t)
	if r.code != 0 {
		t.Fatalf("the wait: %v", r)
	}
	verdictsAfterNotVerified(t, "give --wait", r, "ask", "accepted")
	is(t, object(t, r), "verified", "false")
}

// TestResultSaysNotVerified runs result on a question still open, which prints no verdict and says
// nothing of verifying, and then on the question once accepted: standard error starts with not
// verified, then the closing, and with --json the object holds verified, false (commands-2).
func TestResultSaysNotVerified(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "proposer", "applier", "decider")
	a.start(t)
	q := a.openOne(t, "Add an index.")
	open := run(t, env(), a.as("proposer", "result", "--question", q)...)
	if open.code != 4 || open.stderr != "open\n" {
		t.Fatalf("result on an open question: %v", open)
	}
	o := object(t, run(t, env(), a.as("proposer", "result", "--question", q, "--json")...))
	members(t, o, "exit", "question", "closing")
	must(t, a.as("decider", "answer", "--question", q)...)
	r := run(t, env(), a.as("proposer", "result", "--question", q)...)
	if r.code != 0 {
		t.Fatalf("result: %v", r)
	}
	verdictsAfterNotVerified(t, "result", r, "accepted")
	j := run(t, env(), a.as("proposer", "result", "--question", q, "--json")...)
	verdictsAfterNotVerified(t, "result --json", j, "accepted")
	is(t, object(t, j), "verified", "false")
}

// TestAnswerSaysNotVerified answers a question: standard error starts with not verified, once, then
// the answer's outcome and the release's, and with --json the object holds verified, false. Change,
// decline and cancel print as before (commands-2).
func TestAnswerSaysNotVerified(t *testing.T) {
	t.Parallel()
	a := newAccord(t, "proposer", "applier", "decider")
	a.start(t)
	r := must(t, a.as("decider", "answer", "--question", a.openOne(t, "Add an index."))...)
	verdictsAfterNotVerified(t, "answer", r, "pass", "released")
	if len(r.lines()) != 3 {
		t.Fatalf("answer: %v", r)
	}
	j := must(t, a.as("decider", "answer", "--question", a.openOne(t, "Add a view."), "--json")...)
	verdictsAfterNotVerified(t, "answer --json", j, "pass", "released")
	is(t, object(t, j), "verified", "false")
	for _, args := range [][]string{
		{"change", "--text", "Add a narrower view."},
		{"decline", "--comment", "Not now."},
	} {
		q := a.openOne(t, "Add a table.")
		c := must(t, a.as("decider", append([]string{args[0], "--question", q}, args[1:]...)...)...)
		if strings.Contains(c.stderr, cli.LineNotVerified) {
			t.Fatalf("%s: %v", args[0], c)
		}
	}
}
