package cli_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/cli"
	"github.com/orilloai/placket/adapters/keyfile"
	"github.com/orilloai/placket/adapters/state"
	"github.com/orilloai/placket/core/receipts"
)

// judgedClaim is the claim line commands-8 gives verify for a conforming list that holds a
// judgment receipt, written here from the text rather than read from the command's words.
const judgedClaim = "claim: each crossing and resolution receipt is this mediator's signed decision about one part under this Accord's terms, and each judgment receipt its signed report of what it took a judge to say."

// shownJudgmentClaim is show's claim for a judgment receipt, as decision record 0022 words it: the
// mediator asked the judge under the use shown and took it to say the verdict shown, the judge signed
// nothing, and the receipt decided and delivered nothing.
const shownJudgmentClaim = "claim: the mediator asked this judge about this part under the use shown, and took it to say the verdict shown. The judge signed nothing, and this receipt decided and delivered nothing."

// TestShowAndVerifyAJudgmentReceipt gives a patch review is asked about, with no key: the journal
// holds review's judgment receipt, none, decide, and then the ask. With the judgment's verdict
// signed again as block by the mediator's key, and the ask chained after it, show prints the
// judgment receipt's own claim, and verify --founding conforms, counts the ask alone, pass 0 block
// 0 ask 1, and prints no decision line for the judgment receipt, which decided nothing (receipt-13,
// commands-8).
func TestShowAndVerifyAJudgmentReceipt(t *testing.T) {
	t.Parallel()
	a := newJudgedAccord(t)
	w := a.startJudged(t, nil, "review", "spare")
	if r := run(t, env(), a.as("proposer", "give", "--to", a.refs["applier"], "--kind", "patch", "--text", "Drop the table.")...); r.code != cli.ExitOpen {
		t.Fatalf("the patch: %v", r)
	}
	w.stop(t)
	lines := bytes.Split(bytes.TrimSuffix(a.receipts(t), []byte("\n")), []byte("\n"))
	if len(lines) != 2 {
		t.Fatalf("the journal holds %d receipts, want 2", len(lines))
	}
	judged, err := receipts.Decode(lines[0])
	if err != nil {
		t.Fatal(err)
	}
	ask, err := receipts.Decode(lines[1])
	if err != nil {
		t.Fatal(err)
	}
	if p := judged.Predicate; p.Kind != receipts.KindJudgment || p.Verdict != "none" || p.Reason != "decide" || p.By.Judge != "review" {
		t.Fatalf("the first receipt is %s %s %s by %+v", p.Kind, p.Verdict, p.Reason, p.By)
	}
	mk, err := keyfile.ReadPair(a.key("mediator"))
	if err != nil {
		t.Fatal(err)
	}
	p := judged.Predicate
	p.Verdict = "block"
	blocked, v, err := receipts.Build(judged.Subject, p, mk)
	if err != nil {
		t.Fatal(err)
	}
	q := ask.Predicate
	q.Prev = v.Statement().ID
	asked, _, err := receipts.Build(ask.Subject, q, mk)
	if err != nil {
		t.Fatal(err)
	}
	dir := copyDir(t, a.journal())
	if err := os.WriteFile(filepath.Join(dir, "receipts.jsonl"), append(append(append(blocked, '\n'), asked...), '\n'), 0o600); err != nil {
		t.Fatal(err)
	}

	shown := must(t, "show", "--receipt", writeFile(t, a.dir, "judgment.receipt", append(blocked, '\n')))
	if l := shown.lines(); len(l) < 5 || l[1] != "block decide patch "+p.At || l[4] != shownJudgmentClaim {
		t.Fatalf("show: %v", shown)
	}
	r := verifyAccord(t, a.accord, dir)
	id := v.Statement().ID
	if r.code != 0 || !slices.Contains(r.lines(), fmt.Sprintf("%s 0 %s 0 %s 1", cli.WordPass, cli.WordBlock, cli.WordAsk)) ||
		!slices.Contains(r.lines(), cli.LineConforms) || strings.Contains(r.stderr, id) {
		t.Fatalf("verify: %v", r)
	}
	// The claim tells a judgment receipt from a decision, in both modes, as commands-8 words it.
	if l := r.lines(); l[len(l)-2] != judgedClaim || l[len(l)-1] != cli.Scope {
		t.Fatalf("verify's claim: %v", r)
	}
	var claim string
	if o := object(t, verifyAccord(t, a.accord, dir, "--json")); json.Unmarshal(o["claim"], &claim) != nil || claim != judgedClaim {
		t.Fatalf("verify --json's claim: %s", o["claim"])
	}
}

// TestReleasedNeverAJudgmentReceipt plants in the applier's state directory a judgment receipt that
// says pass, to the applier, of the patch's digest, with the salt the patch was given under: the
// patch's bytes match nothing, since a judgment receipt let nothing cross (commands-5, receipt-13).
func TestReleasedNeverAJudgmentReceipt(t *testing.T) {
	t.Parallel()
	a := newJudgedAccord(t)
	w := a.startJudged(t, nil, "review", "spare")
	if r := run(t, env(), a.as("proposer", "give", "--to", a.refs["applier"], "--kind", "patch", "--text", "Drop the table.", "--keep")...); r.code != cli.ExitOpen {
		t.Fatalf("the patch: %v", r)
	}
	must(t, a.as("applier", "get")...)
	w.stop(t)
	salt := saltOf(t, a.state("proposer"))
	judged, err := receipts.Decode(bytes.SplitN(a.receipts(t), []byte("\n"), 2)[0])
	if err != nil {
		t.Fatal(err)
	}
	mk, err := keyfile.ReadPair(a.key("mediator"))
	if err != nil {
		t.Fatal(err)
	}
	p := judged.Predicate
	p.Verdict = "pass"
	passed, v, err := receipts.Build(judged.Subject, p, mk)
	if err != nil || p.Kind != receipts.KindJudgment || p.To != a.refs["applier"] {
		t.Fatalf("the judgment receipt: %+v, %v", p, err)
	}
	appendTo(t, a.state("applier"), state.FileDelivered, string(passed))
	appendTo(t, a.state("applier"), state.FileSalts, `{"receiptId":"`+v.Statement().ID+`","salt":"`+salt+`"}`)
	unmatched(t, run(t, env(), "released", "--file", writeFile(t, a.dir, "patch", []byte("Drop the table.")), "--state", a.state("applier")))
}
