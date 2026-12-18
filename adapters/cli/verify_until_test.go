package cli_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/orilloai/placket/adapters/cli"
	"github.com/orilloai/placket/core/canonical"
)

// TestVerifyCountsDecisionsAfterABindingEnded verifies the journal of an Accord whose decider's and
// proposer's bindings end at T, on the window's clock: a question asked and accepted a second before
// T, a question asked a second before T and accepted at T, and a question asked a second before T
// and cancelled by its asker at T, and, the window stopped and started again a minute after T, a
// question asked and accepted then. It exits 0 with the full conforms and claim lines, and after the
// decision lines one line per member in actor-reference order: four decisions by the decider, the
// accept at T, the accept a minute after T and their releases, and one by the proposer, its cancel,
// each at or after its binding's until T; the decisions a second before T, and the gives the terms
// decided, are not counted. With
// the answer calls removed, so every decision is unwitnessed, the lines are the same, the cancel
// still the asker's though its receipt is from the first answerer. The --json object holds them
// under afterUntil. The journal as it stood before T prints no such line and its afterUntil is
// empty; and a subset whose first receipt is at T does not found, tool error founding
// binding-expired, as a verifier founds at the first receipt's at (commands-8, setup-contract-2,
// verify-1).
func TestVerifyCountsDecisionsAfterABindingEnded(t *testing.T) {
	t.Parallel()
	const until = "2098-01-01T00:00:00Z"
	end, err := time.Parse(time.RFC3339, until)
	if err != nil {
		t.Fatal(err)
	}
	a := newAccordUntil(t, nil, nil, map[string]string{"decider": until, "proposer": until}, "proposer", "applier", "decider")
	var now atomic.Int64
	now.Store(end.Unix() - 1)
	e := env()
	e.Now = func() time.Time { return time.Unix(now.Load(), 0).UTC() }
	w := a.startIn(t, e)
	give := func(text string) string {
		t.Helper()
		r := run(t, e, a.as("proposer", "give", "--to", a.refs["applier"], "--kind", "proposal", "--text", text, "--keep")...)
		if r.code != 4 {
			t.Fatalf("give: %v", r)
		}
		return last(r.stdout)
	}
	closeAs := func(who, how, q string) {
		t.Helper()
		if r := run(t, e, a.as(who, how, "--question", q)...); r.code != 0 {
			t.Fatalf("%s %s: %v", who, how, r)
		}
	}
	closeAs("decider", "answer", give("Before."))
	across, withdrawn := give("Across."), give("Withdrawn.")
	before := copyDir(t, a.journal())
	now.Store(end.Unix())
	closeAs("decider", "answer", across)
	closeAs("proposer", "cancel", withdrawn)
	// The window is stopped, and started again a minute after T, and founds at the recorded founding
	// time: a question asked then is accepted too, strictly after T.
	w.stop(t)
	now.Store(end.Unix() + 60)
	a.startIn(t, e)
	closeAs("decider", "answer", give("After a restart."))

	ids := journalIDs(t, a, a.journal())
	if len(ids) != 11 {
		t.Fatalf("the journal holds %d receipts, want 11", len(ids))
	}
	decider, proposer := a.refs["decider"], a.refs["proposer"]
	witnessed := func(id, by, role string) string {
		return fmt.Sprintf(cli.LineWitnessed, id, by, a.refs["principal"], role)
	}
	late := []string{fmt.Sprintf(cli.LineAfterUntil, 4, decider, until), fmt.Sprintf(cli.LineAfterUntilOne, 1, proposer, until)}
	lateJSON := []map[string]any{{"actor": decider, "until": until, "decisions": 4, "line": late[0]}, {"actor": proposer, "until": until, "decisions": 1, "line": late[1]}}
	if canonical.Less(proposer, decider) {
		late[0], late[1] = late[1], late[0]
		lateJSON[0], lateJSON[1] = lateJSON[1], lateJSON[0]
	}
	tail := func(decisions ...string) []string {
		return append(append(decisions, late...), fmt.Sprintf(cli.LineTermsDecided, 4), fmt.Sprintf(cli.LineValid, 11, a.refs["mediator"]), cli.LineConforms, cli.LineNotComplete)
	}
	counts := []string{"pass 6 block 1 ask 4", "questions closed 4 open 0", "releases 3 blocked releases 0"}

	r := verifyAccord(t, a, a.journal())
	want := verifyOutput(founded(t, r), cli.ClaimVerified, append(counts, tail(witnessed(ids[1], decider, "decider"), witnessed(ids[2], decider, "decider"),
		witnessed(ids[5], decider, "decider"), witnessed(ids[6], decider, "decider"), witnessed(ids[7], proposer, "proposer"),
		witnessed(ids[9], decider, "decider"), witnessed(ids[10], decider, "decider"))...)...)
	if r.code != 0 || !slices.Equal(r.lines(), want) {
		t.Fatalf("decisions after their bindings ended: %v\nwant:\n%s", r, strings.Join(want, "\n"))
	}

	bare := copyDir(t, a.journal())
	if err := os.Remove(filepath.Join(bare, "answers.jsonl")); err != nil {
		t.Fatal(err)
	}
	r = verifyAccord(t, a, bare)
	unwitnessed := func(id string) string { return fmt.Sprintf(cli.LineUnwitnessed, id, "decider") }
	want = verifyOutput(founded(t, r), cli.ClaimVerified, append(counts, tail(unwitnessed(ids[1]), unwitnessed(ids[2]), unwitnessed(ids[5]),
		unwitnessed(ids[6]), fmt.Sprintf(cli.LineUnwitnessedCancel, ids[7]), unwitnessed(ids[9]), unwitnessed(ids[10]))...)...)
	if r.code != 0 || !slices.Equal(r.lines(), want) {
		t.Fatalf("unwitnessed: %v\nwant:\n%s", r, strings.Join(want, "\n"))
	}

	o := object(t, verifyAccord(t, a, a.journal(), "--json"))
	b, err := json.Marshal(lateJSON)
	if err != nil {
		t.Fatal(err)
	}
	is(t, o, "afterUntil", string(b))

	r = verifyAccord(t, a, before)
	want = verifyOutput(founded(t, r), cli.ClaimVerified, "pass 2 block 0 ask 3", "questions closed 1 open 2", "releases 1 blocked releases 0",
		witnessed(ids[1], decider, "decider"), witnessed(ids[2], decider, "decider"),
		fmt.Sprintf(cli.LineTermsDecided, 3), fmt.Sprintf(cli.LineValid, 5, a.refs["mediator"]), cli.LineConforms, cli.LineNotComplete)
	if r.code != 0 || !slices.Equal(r.lines(), want) {
		t.Fatalf("every decision before its binding ended: %v\nwant:\n%s", r, strings.Join(want, "\n"))
	}
	is(t, object(t, verifyAccord(t, a, before, "--json")), "afterUntil", "[]")

	list, err := os.ReadFile(filepath.Join(a.journal(), "receipts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	subset := t.TempDir()
	if err := os.WriteFile(filepath.Join(subset, "receipts.jsonl"), []byte(strings.Join(strings.SplitAfter(string(list), "\n")[5:], "")), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := verifyAccord(t, a, subset, "--subset"); r.code != cli.ExitTool || r.stdout != "" || r.stderr != "error founding binding-expired\n" {
		t.Fatalf("a subset that starts at T: %v", r)
	}
}

// TestVerifyCountsADecisionUnderWhoMadeIt verifies the journal of an Accord whose applier is a
// decider too, both their bindings ending at T: a question declined at T by the answerer that is not
// the first, whose receipt is from the first answerer, and a question whose deadline passes after T.
// The after-until line names the decliner, the key that signed the call given, with one decision;
// the deadline's closing, which the mediator made, is no member's and is not counted. With the answer
// calls removed, the decline counts under no member, since its receipt names the first answerer
// whichever answerer declined (commands-8, maybe-4).
func TestVerifyCountsADecisionUnderWhoMadeIt(t *testing.T) {
	t.Parallel()
	const until = "2098-01-01T00:00:00Z"
	end, err := time.Parse(time.RFC3339, until)
	if err != nil {
		t.Fatal(err)
	}
	a := newAccordUntil(t, nil, map[string][]string{"applier": {"decider"}}, map[string]string{"decider": until, "applier": until},
		"proposer", "applier", "decider")
	var now atomic.Int64
	now.Store(end.Unix() - 1)
	e := env()
	e.Now = func() time.Time { return time.Unix(now.Load(), 0).UTC() }
	a.startIn(t, e)
	give := func(text string) string {
		t.Helper()
		r := run(t, e, a.as("proposer", "give", "--to", a.refs["applier"], "--kind", "proposal", "--text", text, "--keep")...)
		if r.code != 4 {
			t.Fatalf("give: %v", r)
		}
		return last(r.stdout)
	}
	declined := give("Declined.")
	give("Left to its deadline.")
	first, second := "applier", "decider"
	if canonical.Less(a.refs["decider"], a.refs["applier"]) {
		first, second = second, first
	}
	now.Store(end.Unix())
	// The comment crosses to the asker when the decliner's terms let it give one, and is blocked
	// otherwise; either way the question closes declined, and the comment has its receipt.
	if r := run(t, e, a.as(second, "decline", "--question", declined, "--comment", "No.")...); (r.code != 0 && r.code != 1) ||
		!strings.HasPrefix(r.stderr, "block declined ") {
		t.Fatalf("decline: %v", r)
	}
	now.Store(end.Unix() - 1 + 3600)
	if r := run(t, e, a.as(first, "questions")...); r.code != 0 || r.stdout != "" {
		t.Fatalf("questions after the deadline: %v", r)
	}
	if ids := journalIDs(t, a, a.journal()); len(ids) != 5 {
		t.Fatalf("the journal holds %d receipts, want 5", len(ids))
	}
	afterUntil := func(r result) []string {
		var out []string
		for _, l := range r.lines() {
			if strings.HasPrefix(l, "after until: ") {
				out = append(out, l)
			}
		}
		return out
	}

	r := verifyAccord(t, a, a.journal())
	want := []string{fmt.Sprintf(cli.LineAfterUntilOne, 1, a.refs[second], until)}
	if r.code != 0 || !slices.Contains(r.lines(), cli.LineConforms) || !slices.Equal(afterUntil(r), want) {
		t.Fatalf("a decline by the second answerer: %v\nwant %q", r, want)
	}
	b, err := json.Marshal([]map[string]any{{"actor": a.refs[second], "until": until, "decisions": 1, "line": want[0]}})
	if err != nil {
		t.Fatal(err)
	}
	is(t, object(t, verifyAccord(t, a, a.journal(), "--json")), "afterUntil", string(b))

	bare := copyDir(t, a.journal())
	if err := os.Remove(filepath.Join(bare, "answers.jsonl")); err != nil {
		t.Fatal(err)
	}
	r = verifyAccord(t, a, bare)
	if r.code != 0 || !slices.Contains(r.lines(), cli.LineConforms) || len(afterUntil(r)) != 0 {
		t.Fatalf("an unwitnessed decline, want no after until line: %v", r)
	}
	is(t, object(t, verifyAccord(t, a, bare, "--json")), "afterUntil", "[]")
}

// TestVerifyCountsDecisionsOutsideASubset verifies, with --subset and the founding set, part of the
// journal of an Accord whose decider's and proposer's bindings end at T: five questions asked a
// second before T and, a minute after T, the first changed, the second accepted, the third cancelled
// by its asker, the fourth declined with a comment and the fifth accepted, each asking for release where it can. The
// subset starts at the fifth question and leaves out the change's closing, so the first four
// questions and the change's closing are outside it. Each decision of theirs in the subset is still
// counted under who made it: the change's release, a resolution from the answerer, under its own
// from; the accept under its from, and its release under the from of the accept that names the same
// answer; the cancel under its to, the asker; and the decline under the key that signed the call
// given, whose typed hash its receipt names. The after-until lines say six decisions by the decider
// and one by the proposer, the whole journal's seven and one but the change's closing, and the
// subset's line says five decisions were not checked; the --json object holds the same lines under
// afterUntil. With the answer calls removed, the decline counts under no member (commands-8,
// verify-1, maybe-4).
func TestVerifyCountsDecisionsOutsideASubset(t *testing.T) {
	t.Parallel()
	const until = "2098-01-01T00:00:00Z"
	end, err := time.Parse(time.RFC3339, until)
	if err != nil {
		t.Fatal(err)
	}
	a := newAccordUntil(t, nil, nil, map[string]string{"decider": until, "proposer": until}, "proposer", "applier", "decider")
	var now atomic.Int64
	now.Store(end.Unix() - 1)
	e := env()
	e.Now = func() time.Time { return time.Unix(now.Load(), 0).UTC() }
	a.startIn(t, e)
	give := func(text string) string {
		t.Helper()
		r := run(t, e, a.as("proposer", "give", "--to", a.refs["applier"], "--kind", "proposal", "--text", text, "--keep")...)
		if r.code != 4 {
			t.Fatalf("give: %v", r)
		}
		return last(r.stdout)
	}
	closeAs := func(who string, args ...string) {
		t.Helper()
		if r := run(t, e, a.as(who, args...)...); r.code != 0 {
			t.Fatalf("%s %v: %v", who, args, r)
		}
	}
	changed, accepted, withdrawn, declined, kept := give("Changed outside."), give("Accepted outside."), give("Withdrawn outside."),
		give("Declined outside."), give("Accepted inside.")
	now.Store(end.Unix() + 60)
	closeAs("decider", "change", "--question", changed, "--text", "Changed after until.")
	closeAs("decider", "answer", "--question", accepted)
	closeAs("proposer", "cancel", "--question", withdrawn)
	// The comment crosses to the asker when the decider's terms let it give one, and is blocked
	// otherwise; either way the question closes declined, and the comment has its receipt.
	if r := run(t, e, a.as("decider", "decline", "--question", declined, "--comment", "No.")...); (r.code != 0 && r.code != 1) ||
		!strings.HasPrefix(r.stderr, "block declined ") {
		t.Fatalf("decline: %v", r)
	}
	closeAs("decider", "answer", "--question", kept)
	ids := journalIDs(t, a, a.journal())
	if len(ids) != 14 {
		t.Fatalf("the journal holds %d receipts, want 14", len(ids))
	}
	decider, proposer := a.refs["decider"], a.refs["proposer"]
	lines := func(n int) []string {
		out := []string{fmt.Sprintf(cli.LineAfterUntil, n, decider, until), fmt.Sprintf(cli.LineAfterUntilOne, 1, proposer, until)}
		if canonical.Less(proposer, decider) {
			out[0], out[1] = out[1], out[0]
		}
		return out
	}
	afterUntil := func(r result) []string {
		var out []string
		for _, l := range r.lines() {
			if strings.HasPrefix(l, "after until: ") {
				out = append(out, l)
			}
		}
		return out
	}
	if r, want := verifyAccord(t, a, a.journal()), lines(7); r.code != 0 || !slices.Equal(afterUntil(r), want) {
		t.Fatalf("the whole journal: %v\nwant %q", r, want)
	}

	// The subset: the fifth question's ask and every receipt after T but the change's closing, the
	// first receipt after the asks.
	list, err := os.ReadFile(filepath.Join(a.journal(), "receipts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	all := strings.SplitAfter(string(list), "\n")
	subset := t.TempDir()
	if err := os.WriteFile(filepath.Join(subset, "receipts.jsonl"), []byte(all[4]+strings.Join(all[6:], "")), 0o600); err != nil {
		t.Fatal(err)
	}
	answers, err := os.ReadFile(filepath.Join(a.journal(), "answers.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subset, "answers.jsonl"), answers, 0o600); err != nil {
		t.Fatal(err)
	}
	want := lines(6)
	r := verifyAccord(t, a, subset, "--subset")
	if r.code != 0 || !slices.Contains(r.lines(), fmt.Sprintf(cli.LineOutsideSubset, 5)) || !slices.Equal(afterUntil(r), want) {
		t.Fatalf("decisions outside the subset: %v\nwant %q", r, want)
	}
	o := object(t, verifyAccord(t, a, subset, "--subset", "--json"))
	lateJSON := []map[string]any{}
	for _, l := range want {
		who, n := decider, 6
		if strings.Contains(l, " by "+proposer+" ") {
			who, n = proposer, 1
		}
		lateJSON = append(lateJSON, map[string]any{"actor": who, "until": until, "decisions": n, "line": l})
	}
	b, err := json.Marshal(lateJSON)
	if err != nil {
		t.Fatal(err)
	}
	is(t, o, "afterUntil", string(b))

	if err := os.Remove(filepath.Join(subset, "answers.jsonl")); err != nil {
		t.Fatal(err)
	}
	if r, want := verifyAccord(t, a, subset, "--subset"), lines(5); r.code != 0 || !slices.Equal(afterUntil(r), want) {
		t.Fatalf("without the answer calls: %v\nwant %q", r, want)
	}
}

// TestVerifyCountsDecisionsOutsideASubsetUnderTheCallsSigner verifies, with --subset and the founding
// set, two subsets of the journal of an Accord whose applier is a decider too, both their bindings
// ending at T: three questions asked a second before T and, at T, the first declined by the answerer
// that is not the first, whose closing is from the first answerer, and the second accepted by the
// decider. One subset holds the third question's ask and the decline's closing, the other the third
// question's ask and the accept's release alone, its closing left out too. In each the decision
// outside it counts under the key that signed the call given, whose typed hash its receipt names:
// the decline under the second answerer, not the first, and the release under the decider. With the
// answer calls removed, neither is counted (commands-8, verify-1, maybe-4).
func TestVerifyCountsDecisionsOutsideASubsetUnderTheCallsSigner(t *testing.T) {
	t.Parallel()
	const until = "2098-01-01T00:00:00Z"
	end, err := time.Parse(time.RFC3339, until)
	if err != nil {
		t.Fatal(err)
	}
	a := newAccordUntil(t, nil, map[string][]string{"applier": {"decider"}}, map[string]string{"decider": until, "applier": until},
		"proposer", "applier", "decider")
	var now atomic.Int64
	now.Store(end.Unix() - 1)
	e := env()
	e.Now = func() time.Time { return time.Unix(now.Load(), 0).UTC() }
	a.startIn(t, e)
	give := func(text string) string {
		t.Helper()
		r := run(t, e, a.as("proposer", "give", "--to", a.refs["applier"], "--kind", "proposal", "--text", text, "--keep")...)
		if r.code != 4 {
			t.Fatalf("give: %v", r)
		}
		return last(r.stdout)
	}
	declined, accepted := give("Declined outside."), give("Accepted outside.")
	give("Left open inside.")
	first, second := "applier", "decider"
	if canonical.Less(a.refs["decider"], a.refs["applier"]) {
		first, second = second, first
	}
	now.Store(end.Unix())
	// The comment crosses to the asker when the decliner's terms let it give one, and is blocked
	// otherwise; either way the question closes declined, and the comment has its receipt.
	if r := run(t, e, a.as(second, "decline", "--question", declined, "--comment", "No.")...); (r.code != 0 && r.code != 1) ||
		!strings.HasPrefix(r.stderr, "block declined ") {
		t.Fatalf("decline: %v", r)
	}
	if r := run(t, e, a.as("decider", "answer", "--question", accepted)...); r.code != 0 {
		t.Fatalf("answer: %v", r)
	}
	if ids := journalIDs(t, a, a.journal()); len(ids) != 7 {
		t.Fatalf("the journal holds %d receipts, want 7", len(ids))
	}
	list, err := os.ReadFile(filepath.Join(a.journal(), "receipts.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	answers, err := os.ReadFile(filepath.Join(a.journal(), "answers.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	all := strings.SplitAfter(string(list), "\n")
	afterUntil := func(r result) []string {
		var out []string
		for _, l := range r.lines() {
			if strings.HasPrefix(l, "after until: ") {
				out = append(out, l)
			}
		}
		return out
	}
	for _, c := range []struct {
		name    string
		outside string
		by      string
	}{
		{"the decline's closing", all[3], a.refs[second]},
		{"the accept's release without its closing", all[6], a.refs["decider"]},
	} {
		want := []string{fmt.Sprintf(cli.LineAfterUntilOne, 1, c.by, until)}
		b, err := json.Marshal([]map[string]any{{"actor": c.by, "until": until, "decisions": 1, "line": want[0]}})
		if err != nil {
			t.Fatal(err)
		}
		subset := t.TempDir()
		if err := os.WriteFile(filepath.Join(subset, "receipts.jsonl"), []byte(all[2]+c.outside), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(subset, "answers.jsonl"), answers, 0o600); err != nil {
			t.Fatal(err)
		}
		r := verifyAccord(t, a, subset, "--subset")
		if r.code != 0 || !slices.Contains(r.lines(), fmt.Sprintf(cli.LineOutsideSubsetOne, 1)) || !slices.Equal(afterUntil(r), want) {
			t.Fatalf("%s outside the subset: %v\nwant %q", c.name, r, want)
		}
		is(t, object(t, verifyAccord(t, a, subset, "--subset", "--json")), "afterUntil", string(b))

		if err := os.Remove(filepath.Join(subset, "answers.jsonl")); err != nil {
			t.Fatal(err)
		}
		if r := verifyAccord(t, a, subset, "--subset"); r.code != 0 || len(afterUntil(r)) != 0 {
			t.Fatalf("%s outside the subset, without the answer calls: %v", c.name, r)
		}
	}
}
