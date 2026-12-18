package cli

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/orilloai/placket/adapters/internal/strict"
	"github.com/orilloai/placket/adapters/journal"
	"github.com/orilloai/placket/core/answer"
	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/composition"
	"github.com/orilloai/placket/core/conform"
	"github.com/orilloai/placket/core/founding"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/setup"
)

func init() {
	commands["verify"] = verifyCommand
}

// predicateOf is the predicate member of a receipt's statement, as the receipt holds it.
func predicateOf(receipt []byte) []byte {
	p, err := base64.StdEncoding.DecodeString(memberString(receipt, "payload"))
	if err != nil {
		return nil
	}
	pr, ok := member(p, "predicate")
	if !ok {
		return nil
	}
	return canonicalJSON(pr)
}

// notVerified prints the verifier's failure, its code and the line of receipts.jsonl it is at, as
// the tool error verify: show and reconcile cannot read a list that fails.
func (r *run) notVerified(err error) int {
	return r.tool(codeVerify, verifyDetail(err)...)
}

// verifyDetail is what the error line of the verifier's failure carries after verify: its code and
// the line of receipts.jsonl it is at, when it has them.
func verifyDetail(err error) []string {
	var re *receipts.Error
	if !errors.As(err, &re) {
		return nil
	}
	if re.Index >= 0 {
		return []string{string(re.Code), journal.FileReceipts, fmt.Sprintf("line %d", re.Index+1)}
	}
	return []string{string(re.Code)}
}

// fails prints a log that fails verify, as the tool error verify prints, with its detail, and
// returns ExitBlock: a log that fails validity, holds more than one Accord, or is not the one a
// successor supersedes is verify's answer about the evidence, as a log that does not conform is,
// and exit 3 is left for a tool or usage error (commands-8).
func (r *run) fails(detail ...string) int {
	if r.helped {
		return ExitOK
	}
	r.tool(codeVerify, detail...)
	return ExitBlock
}

// accordOf is the Accord id and the card hash a verified receipt names, a close's included.
func accordOf(v receipts.Verified) (string, string) {
	if c, ok := v.Close(); ok {
		return c.Accord, c.Card
	}
	p := v.Statement().Predicate
	return p.Accord, p.Card
}

// oneAccord reports the first receipt whose Accord or card is not the first receipt's: accord or
// card, and its index. One journal is one Accord's, so a list of two is refused whole.
func oneAccord(list []receipts.Verified) (string, int) {
	if len(list) == 0 {
		return "", -1
	}
	a0, c0 := accordOf(list[0])
	for i, v := range list {
		a, c := accordOf(v)
		switch {
		case a != a0:
			return detailAccord, i
		case c != c0:
			return detailCard, i
		}
	}
	return "", -1
}

// oneOrMany is the line one when n is 1, and the line many for any other count.
func oneOrMany(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// closeOf is the id and the time of the close a verified list holds, its last receipt, or two empty
// strings.
func closeOf(list []receipts.Verified) (string, string) {
	if len(list) == 0 {
		return "", ""
	}
	c, _ := list[len(list)-1].Close()
	return c.ID, c.At
}

// verifyCommand is `verify --receipts DIR (--mediator K | --accord A --founding F) [--founding F]
// [--answers FILE] [--subset] [--delivery FILE] [--superseded-by NEW --successor-accord ID
// --successor-acceptances FILE] [--view V] [--json]` (commands-4,
// commands-8, verify-1 to verify-4, close-4): the journal's receipts checked for validity, under the mediator's key record alone, and,
// with a founding set, for conformance to the Accord, without ever running a judge again. With
// --accord the key record comes from the founding set whose typed hash is A, the one value given out
// of band; with --mediator, the file of the mediator's key record (signing-5), a founding set given
// must hold that record and found the receipts' Accord. Either is tool error founding before any
// report line prints; an --accord without sha256: gets LineAccordForm first, before any refusal.
// The journal's answers.jsonl is read
// when present, with the calls of --answers, to witness answers; --subset checks a subset, whose
// chains may start late; --delivery checks one delivery's body and salt against its receipt, as get
// --json saved it, with or without a founding set.
//
// It prints each predicate on standard output, and on standard error, in order: the Accord's line;
// with a founding set the operator, the module and its judges, each member, custody and what the
// policy supersedes, and without one the line that says they are not shown; the counts of verdicts,
// questions and releases; each chain a subset starts late; one line per receipt the terms did not
// decide, with a founding set, and one per member that made a decision at or after its binding's
// until, a decision a subset leaves unchecked included, which changes neither the conforms line nor
// the exit code; the count of the others and of the calls matching no receipt; and the valid,
// conforms and complete lines, the body line, the claim and the scope line. The claim is
// ClaimVerified when the conforms line is LineConforms and the list holds no judgment receipt,
// ClaimVerifiedJudged when it is and the list holds one, and ClaimSigned otherwise. A validity
// failure prints its code and line and none of these, and so does a delivery that is not one by its
// format, read before its body, tool error delivery. A log that does not conform, and a body that is not the
// part its receipt names, exit 1 with every line, the body line printed whether the log conforms or
// not.
//
// The complete line claims completeness only for a whole list that ends in its close (close-4). With
// --superseded-by, the founding set of a successor Accord, --successor-accord, the successor's id
// from the reader's own record, and --successor-acceptances, its acceptances, it also checks that
// the successor pins this list's close, and names the successor on the complete line (successor).
// The three are given together, or it is a usage error, and they need --accord and --founding.
//
// With --view, one member's own view as it kept it, which needs --founding, it also checks that
// member's receipts against the view it signed (verify-1 rows 0a and 4a, verify-2): after the
// conforms line, one line per receipt of the viewer's and the view line. A view that is not the one
// its viewer accepted is tool error founding acceptance-view, read before validity; a receipt that
// does not match exits 1 with every line; --view beside the viewer's own --open is a usage error,
// since the opening checks the viewer's terms themselves; and so is --view with --subset, since a
// subset may leave out receipts of the viewer's that the view line would claim.
func verifyCommand(r *run, args []string) int {
	fs := newFlags("verify")
	med, dir, setPath := fs.text("mediator"), fs.text("receipts"), fs.text("founding")
	accordFlag, answersFile := fs.text("accord"), fs.text("answers")
	subset, deliveryFile := fs.switchFlag("subset"), fs.text("delivery")
	successor := fs.text("superseded-by")
	successorID, successorAcc := fs.text("successor-accord"), fs.text("successor-acceptances")
	accFile := fs.text("acceptances")
	var opens many
	fs.list(&opens, flagOpen)
	viewFile := fs.text(flagView)
	if !r.parseFlags(fs, args) {
		return r.tool(codeUsage)
	}
	// An id copied without its sha256: founds nothing: say what an Accord id is before whatever refusal
	// follows, a flag that is required and missing included.
	if *accordFlag != "" && !strings.HasPrefix(*accordFlag, canonical.HashPrefix) {
		fmt.Fprintln(r.stderr, LineAccordForm)
	}
	if !r.required(fs, fs.required()...) || (*med == "") == (*accordFlag == "") || (*accordFlag != "" && *setPath == "") ||
		(*successor != "" && *accordFlag == "") || ((*accFile != "" || len(opens) > 0 || *viewFile != "") && *setPath == "") ||
		(*viewFile != "" && *subset) {
		return r.tool(codeUsage)
	}
	// The successor is checked only with its id and its acceptances, and they mean nothing without it.
	if (*successor != "") != (*successorID != "") || (*successor != "") != (*successorAcc != "") {
		fmt.Fprintln(r.stderr, LineSuccessorFlags)
		return r.tool(codeUsage)
	}
	// The mediator's key record, given or taken from the set (signing-5, verify-1).
	var medKeys []byte
	medRef := ""
	if *med != "" {
		var ok bool
		if medKeys, medRef, ok = readKeyRecord(*med); !ok {
			return r.tool(codeFile, "mediator")
		}
	}
	var viewBytes []byte
	if *viewFile != "" {
		b, err := os.ReadFile(*viewFile)
		if err != nil {
			return r.tool(codeFile, flagView)
		}
		viewBytes = trimLF(b)
	}
	list, err := journal.ReadReceipts(*dir, r.stderr)
	if err != nil {
		return r.failed(err)
	}
	answers, err := journal.ReadAnswers(*dir, r.stderr)
	if err != nil {
		return r.failed(err)
	}
	if *answersFile != "" {
		b, err := os.ReadFile(*answersFile)
		if err != nil {
			return r.tool(codeFile, "answers")
		}
		for _, l := range bytes.Split(b, []byte{'\n'}) {
			if len(l) > 0 {
				answers = append(answers, l)
			}
		}
	}
	var deliveryBytes []byte
	if *deliveryFile != "" {
		b, err := os.ReadFile(*deliveryFile)
		if err != nil {
			return r.tool(codeFile, "delivery")
		}
		deliveryBytes = bytes.TrimSuffix(b, []byte{'\n'})
		if d, ok := member(deliveryBytes, "delivery"); ok {
			deliveryBytes = d
		}
	}
	var set, acceptances []byte
	var openings setup.Openings
	var a *setup.Accord
	if *setPath != "" {
		if set, err = os.ReadFile(*setPath); err != nil {
			return r.tool(codeFile, "founding")
		}
		set = bytes.TrimSuffix(set, []byte{'\n'})
		if *accFile == "" {
			*accFile = filepath.Join(filepath.Dir(*setPath), FileAcceptances)
		}
		if acceptances, err = os.ReadFile(*accFile); err != nil {
			return r.tool(codeFile, "acceptances")
		}
		acceptances = trimLF(acceptances)
		// A verifier holds the openings it is given, each under the actor its declaration names: some
		// members', as in a dispute, or every member's (setup-contract-16).
		if len(opens) > 0 {
			openings = setup.Openings{ByActor: map[string][]byte{}, Some: true}
			for _, p := range opens {
				b, err := os.ReadFile(p)
				if err != nil || openingActor(b) == "" {
					return r.tool(codeFile, flagOpen)
				}
				if _, twice := openings.ByActor[openingActor(b)]; twice {
					fmt.Fprintln(r.stderr, LineOpenTwice)
					return r.tool(codeUsage)
				}
				openings.ByActor[openingActor(b)] = trimLF(b)
			}
			// The viewer's own opening checks its terms themselves: a view beside it checks less.
			if _, own := openings.ByActor[memberString(viewBytes, "viewer")]; viewBytes != nil && own {
				fmt.Fprintln(r.stderr, LineViewOwnOpening)
				return r.tool(codeUsage)
			}
		}
		// The set founds at the first receipt's time, or with no receipt at none, so that no binding's
		// until is checked (verify-1 row 0): the core's rule, whatever the clock says.
		id, herr := canonical.TypedHash(set)
		a, err = founding.Found(founding.Inputs{Set: set, Openings: openings, Acceptances: acceptances}, conform.FoundedAt(list))
		var se *setup.Error
		if errors.As(err, &se) {
			return r.tool(codeFound, string(se.Code))
		}
		if err != nil || herr != nil || (*accordFlag != "" && id != *accordFlag) || (medKeys != nil && !bytes.Equal(medKeys, a.Keys())) {
			return r.tool(codeFound)
		}
		medKeys, medRef = a.Keys(), a.Mediator()
		// An opening whose actor is no member opens no seal of this set, so founding never read it.
		for actor := range openings.ByActor {
			if !a.Member(actor) {
				fmt.Fprintln(r.stderr, LineOpenNotMember)
				return r.tool(codeUsage)
			}
		}
	}

	// Conformance (verify-2) is checked by conform alone, which reads row 0a, the view, before
	// validity: a view that is not the one its viewer accepted is a founding fact, whatever the
	// receipts hold (verify-1). Its other results are printed after validity's own lines.
	checked := *accordFlag
	if a != nil {
		checked = a.ID()
	}
	e := conform.Evidence{Accord: checked, Mediator: medKeys, Founding: set, Acceptances: acceptances, Openings: openings,
		Receipts: list, Answers: answers, Subset: *subset, Kernel: composition.KernelHash(), View: viewBytes}
	report, cerr := conform.Check(e)
	var conformErr *conform.Error
	if errors.As(cerr, &conformErr) && conformErr.Code == conform.CodeAcceptanceView {
		return r.tool(codeFound, string(conformErr.Code))
	}

	// Validity (section 8): the verifier's rows, then one Accord and card.
	sub, err := validity(medKeys, list, *subset)
	if err != nil {
		return r.fails(verifyDetail(err)...)
	}
	// A close is in the list as a Verified whose statement is the zero one: it is no decision and no
	// verdict, and rows of its own read it (close-4).
	st := make([]receipts.Statement, len(sub.Verified))
	for i, v := range sub.Verified {
		st[i] = v.Statement()
	}
	if code, i := oneAccord(sub.Verified); code != "" {
		return r.fails(code, journal.FileReceipts, fmt.Sprintf("line %d", i+1))
	}
	accord, card := *accordFlag, ""
	if len(st) > 0 {
		accord, card = accordOf(sub.Verified[0])
	}
	if a != nil && len(st) > 0 && a.ID() != accord {
		return r.tool(codeFound)
	}
	if a != nil {
		accord = a.ID()
	}
	closeID, closeAt := closeOf(sub.Verified)
	pinned := ""
	if *successor != "" {
		if code, ok := r.successor(*successor, *successorID, *successorAcc, accord, closeID, closeAt); !ok {
			return code
		}
		pinned = *successorID
	}

	// Conformance (verify-2): rows 1 to 4, then the body, row 5, which reads only the delivery and
	// its receipt, and so runs whether the log conforms or not.
	if cerr != nil && conformErr == nil {
		return r.fails(verifyDetail(cerr)...)
	}
	bodyLine := ""
	failed := conformErr != nil
	if deliveryBytes != nil {
		if err := conform.Body(report, deliveryBytes); err != nil {
			var be *conform.Error
			errors.As(err, &be)
			if be.Index < 0 {
				// A delivery that is not one, or whose receipt is none of these, has no line to name.
				return r.tool(codeDelivery)
			}
			bodyLine = fmt.Sprintf(LineBodyNot, be.Index+1)
			// The conforms line keeps the first failure's code: a log's before the body's.
			if a != nil && conformErr == nil {
				conformErr = be
			}
			failed = true
		} else {
			bodyLine = fmt.Sprintf(LineBody, field(memberString(deliveryBytes, "receiptId")))
		}
	}

	var module []string
	var members []any
	if a != nil {
		module = moduleLines(set)
		for _, m := range a.Members() {
			module = append(module, "member "+m+" roles "+strings.Join(a.Roles(m), ",")+" principal "+a.Principal(m))
			members = append(members, map[string]any{"actor": m, "roles": a.Roles(m), "principal": a.Principal(m)})
		}
		of := 0
		for _, m := range a.Members() {
			if a.Principal(m) == a.Operator() {
				of++
			}
		}
		custody := fmt.Sprintf(oneOrMany(len(a.Members()), LineCustodyOne, LineCustody), a.Operator(), of, len(a.Members()))
		module = append(module, custody)
		r.put("custody", custody)
		if acc, cl, ok := a.Supersedes(); ok {
			module = append(module, fmt.Sprintf(LineSupersedes, acc, cl))
			r.put("supersedes", map[string]string{"accord": acc, "close": cl})
		}
		r.putModule(set)
		r.put("members", members)
		module = append(module, r.termsLines(a)...)
	}
	predicates := []any{}
	for _, rc := range list {
		p := predicateOf(rc)
		line(r.stdout, p)
		predicates = append(predicates, json.RawMessage(p))
	}
	n := map[string]int{}
	closed, released, blocked := 0, 0, 0
	for i, s := range st {
		// A close is no decision, and a judgment receipt states what a judge said, which its give's
		// receipt decided on (receipt-13): neither is counted.
		if s.ID == "" || s.Predicate.Kind == receipts.KindJudgment {
			continue
		}
		n[s.Predicate.Verdict]++
		switch sub.Places[i].Role {
		case receipts.RoleClosing:
			closed++
		case receipts.RoleRelease:
			if s.Predicate.Verdict == string(composition.Pass) {
				released++
			} else {
				blocked++
			}
		}
	}
	fmt.Fprintln(r.stderr, "mediator "+medRef+" accord "+accord+" card "+card)
	if module == nil {
		fmt.Fprintln(r.stderr, LineNoModule)
	}
	for _, l := range module {
		fmt.Fprintln(r.stderr, l)
	}
	fmt.Fprintf(r.stderr, "%s %d %s %d %s %d\n", WordPass, n[string(composition.Pass)], WordBlock, n[string(composition.Block)], WordAsk, n[string(composition.Escalate)])
	fmt.Fprintf(r.stderr, lineQuestions+"\n", closed, n[string(composition.Escalate)]-closed)
	fmt.Fprintf(r.stderr, lineReleases+"\n", released, blocked)
	starts := []any{}
	for _, s := range sub.Starts {
		fmt.Fprintf(r.stderr, LineChainStart+"\n", s.From, s.To, s.Seq)
		starts = append(starts, map[string]any{"from": s.From, "to": s.To, "seq": s.Seq})
	}
	decisions := []any{}
	terms, outside := 0, 0
	// The decisions each member made at or after its binding's until, by the member (commands-8).
	var untils map[string]string
	if a != nil {
		untils = untilOf(set)
	}
	late := map[string]int{}
	calls := callsByID(answers)
	// The closing of each question, by the question's index: an unwitnessed release names the roles
	// of its closing's from, the answerer, not of its own, the asker.
	closings := map[int]receipts.Statement{}
	// In a subset, the from of each closing by an answer whose question is not in it, by the answer:
	// an accept's or a change's release names the same answer, and is linked to it by nothing else.
	// madeBy reads a cancel's asker and a decline's no one from the receipt itself.
	outsideBy := map[string]string{}
	for i, pl := range sub.Places {
		switch p := st[i].Predicate; {
		case pl.Role == receipts.RoleClosing:
			closings[pl.Question] = st[i]
		case pl.Role == receipts.RoleOutside && p.Kind == receipts.KindResolution && p.By.Decider == receipts.ByAnswer:
			outsideBy[p.By.Answer] = p.From
		}
	}
	count := func(d conform.Decision, answerer string) {
		s := st[d.Index]
		if by := madeBy(s, d, calls, answerer); by != "" && ended(untils[by], s.Predicate.At) {
			late[by]++
		}
	}
	for _, d := range report.Decisions {
		switch {
		case d.By.Decider == receipts.ByTerms:
			terms++
		case !d.Checked && *subset:
			outside++
			// A decision whose question is not in the subset is not checked, but a call given that
			// its receipt names by typed hash, and its own receipt, still say who made it: the call's
			// signer; or a cancel's to, a change's release its own from, and for an accept or a
			// change, and an accept's release, the from of the accept or change in the subset that
			// names the same answer.
			if s := st[d.Index]; a != nil {
				if from, ok := pinnedCall(calls, s, a.Member); ok {
					if ended(untils[from], s.Predicate.At) {
						late[from]++
					}
				} else {
					count(d, outsideBy[d.By.Answer])
				}
			}
		case a != nil:
			answerer := st[d.Index].Predicate.From
			if pl := sub.Places[d.Index]; pl.Role == receipts.RoleRelease {
				answerer = closings[pl.Question].Predicate.From
			}
			l := decisionLine(a, st[d.Index], d, calls, answerer)
			fmt.Fprintln(r.stderr, l)
			decisions = append(decisions, map[string]any{memberReceiptID: st[d.Index].ID, "line": l})
			count(d, answerer)
		}
	}
	afterUntil := []any{}
	if a != nil {
		for _, m := range a.Members() {
			if late[m] > 0 {
				l := fmt.Sprintf(oneOrMany(late[m], LineAfterUntilOne, LineAfterUntil), late[m], m, untils[m])
				fmt.Fprintln(r.stderr, l)
				afterUntil = append(afterUntil, map[string]any{"actor": m, "until": untils[m], "decisions": late[m], "line": l})
			}
		}
	}
	if *subset {
		fmt.Fprintf(r.stderr, oneOrMany(outside, LineOutsideSubsetOne, LineOutsideSubset)+"\n", outside)
	}
	fmt.Fprintf(r.stderr, LineTermsDecided+"\n", terms)
	if report.Unmatched > 0 {
		fmt.Fprintf(r.stderr, LineUnmatched+"\n", report.Unmatched)
	}
	valid := fmt.Sprintf(oneOrMany(len(st), LineValidOne, LineValid), len(st), medRef)
	conforms := LineConforms
	switch {
	case conformErr != nil:
		conforms = fmt.Sprintf(LineNotConform, conformErr.Code, conformErr.Index+1)
	case a == nil:
		conforms = LineConformNoFounding
	case !report.Module:
		conforms = LineConformOtherModule
	case !report.Terms:
		conforms = LineConformSealed
	}
	complete := LineNotComplete
	switch {
	case *subset:
		complete = LineSubsetNotComplete
	case pinned != "":
		complete = fmt.Sprintf(LinePinnedComplete, closeID, pinned)
	case closeID != "":
		complete = fmt.Sprintf(LineComplete, closeID)
	}
	fmt.Fprintln(r.stderr, valid)
	fmt.Fprintln(r.stderr, conforms)
	if viewBytes != nil {
		r.viewLines(report, st)
	}
	fmt.Fprintln(r.stderr, complete)
	if bodyLine != "" {
		fmt.Fprintln(r.stderr, bodyLine)
		r.put("body", bodyLine)
	}
	// The claim says what this run checked: every decision against the terms, or the signatures alone;
	// a judgment receipt is a report of what a judge said, not a decision (commands-8, receipt-13).
	claim := ClaimSigned
	if conforms == LineConforms {
		claim = ClaimVerified
		if slices.ContainsFunc(st, func(s receipts.Statement) bool { return s.Predicate.Kind == receipts.KindJudgment }) {
			claim = ClaimVerifiedJudged
		}
	}
	fmt.Fprintln(r.stderr, claim)
	fmt.Fprintln(r.stderr, Scope)
	for name, v := range map[string]any{
		"receiptCount": len(st), "mediator": medRef, memberAccord: accord, memberCard: card,
		"counts":          map[string]int{WordPass: n[string(composition.Pass)], WordBlock: n[string(composition.Block)], WordAsk: n[string(composition.Escalate)]},
		"questionsClosed": closed, "questionsOpen": n[string(composition.Escalate)] - closed, "releases": released, "blockedReleases": blocked,
		"predicates": predicates, memberClaim: claim, memberNotClaimed: Scope,
		"valid": valid, "conforms": conforms, "complete": complete, "decisions": decisions, "afterUntil": afterUntil, "starts": starts, "unmatched": report.Unmatched,
	} {
		r.put(name, v)
	}
	if failed {
		return ExitBlock
	}
	return ExitOK
}

// successor checks that the successor Accord pins this list's close (close-4), in order: that the
// founding set at setPath is the one whose typed hash is id, the id the reader gives from its own
// record, else error verify superseded, exit 1; that the list ends in a close, else the same; that
// the set founds with the acceptances at accPath, with no openings, at the close's time at, so that
// the result does not hang on the clock, else tool error founding with its code; and that its
// policy's supersedes names this Accord and the close, else error verify superseded, exit 1. A file
// that cannot be read is tool error file, naming its flag. It reports whether the successor pins the
// close, and the exit code when it does not.
func (r *run) successor(setPath, id, accPath, accord, closeID, at string) (int, bool) {
	b, err := os.ReadFile(setPath)
	if err != nil {
		return r.tool(codeFile, "superseded-by"), false
	}
	b = bytes.TrimSuffix(b, []byte{'\n'})
	if h, err := canonical.TypedHash(b); err != nil || h != id || closeID == "" {
		return r.fails(detailSuperseded), false
	}
	acc, err := os.ReadFile(accPath)
	if err != nil {
		return r.tool(codeFile, "successor-acceptances"), false
	}
	next, err := founding.Found(founding.Inputs{Set: b, Acceptances: trimLF(acc)}, at)
	var se *setup.Error
	if errors.As(err, &se) {
		return r.tool(codeFound, string(se.Code)), false
	}
	if err != nil {
		return r.tool(codeFound), false
	}
	if a, c, ok := next.Supersedes(); !ok || a != accord || c != closeID {
		return r.fails(detailSuperseded), false
	}
	return ExitOK, true
}

// validity runs the verifier over the list, or over a subset, and returns what it verified.
func validity(mediatorKeys []byte, list [][]byte, subset bool) (receipts.Subset, error) {
	if subset {
		return receipts.VerifySubset(mediatorKeys, list)
	}
	v, err := receipts.Verify(mediatorKeys, list)
	if err != nil {
		return receipts.Subset{}, err
	}
	places, err := receipts.Releases(v)
	if err != nil {
		return receipts.Subset{}, err
	}
	return receipts.Subset{Verified: v, Places: places}, nil
}

// decisionLine is the line verify prints for a receipt the terms did not decide (commands-8): an
// answer witnessed, by the key that signed its call and who bound it to which roles, contradicted by
// the call given for it, or unwitnessed; a judge of the card; or the mediator, by its event. An
// unwitnessed answer names the roles the answerer's binding gives it, the answerer being the from
// of the question's closing, since the question's rule is not known when the terms are sealed. A
// call is read only in its canonical bytes, as conform matches it.
func decisionLine(a *setup.Accord, s receipts.Statement, d conform.Decision, calls map[string][]byte, answerer string) string {
	switch d.By.Decider {
	case receipts.ByJudge:
		return fmt.Sprintf(LineByJudge, s.ID, d.By.Judge)
	case receipts.ByMediator:
		switch d.By.Event {
		case receipts.EventDeadline:
			return fmt.Sprintf(LineByDeadline, s.ID)
		case receipts.EventClose:
			return fmt.Sprintf(LineByClose, s.ID)
		}
		return fmt.Sprintf(LineByUndeliverable, s.ID)
	}
	if d.Witness == conform.Contradicted {
		return fmt.Sprintf(LineContradicted, s.ID)
	}
	if c, ok := witnessedCall(calls, d); ok {
		return fmt.Sprintf(LineWitnessed, s.ID, c.From, a.Principal(c.From), strings.Join(a.Roles(c.From), ","))
	}
	if s.Predicate.Reason == receipts.ReasonCancelled {
		return fmt.Sprintf(LineUnwitnessedCancel, s.ID)
	}
	return fmt.Sprintf(LineUnwitnessed, s.ID, strings.Join(a.Roles(answerer), ","))
}

// callsByID is the calls given by typed hash, each the first given with it, read once as conform
// reads them: a call counts only in its canonical bytes (verify-3), since a copy re-encoded with
// other whitespace or member order would have the same hash.
func callsByID(answers [][]byte) map[string][]byte {
	out := map[string][]byte{}
	for _, b := range answers {
		if c, err := canonical.Form(b); err != nil || !bytes.Equal(c, b) {
			continue
		}
		if id := answer.ID(b); out[id] == nil {
			out[id] = b
		}
	}
	return out
}

// witnessedCall is the call given that witnesses the answer that made decision d, and whether there
// is one, from the calls given by typed hash.
func witnessedCall(calls map[string][]byte, d conform.Decision) (answer.Call, bool) {
	b, ok := calls[d.By.Answer]
	if d.Witness != conform.Witnessed || !ok {
		return answer.Call{}, false
	}
	c, err := answer.Read(b)
	return c, err == nil
}

// pinnedCall is the signer of the call given whose typed hash is the by.answer of s, a receipt an
// answer decided whose question a subset leaves out, so that no witness was read for it (commands-8):
// the receipt, which the mediator signed, names the call by its hash. The call counts only when it
// reads, names the receipt's Accord, is signed by a member, and fits what the receipt can say
// without its question: the action it records, an accept or a change from the receipt's from with
// its digest, an accept's release, a crossing, from an accept that asks for release, and a cancel
// from the asker, the receipt's to.
func pinnedCall(calls map[string][]byte, s receipts.Statement, member func(string) bool) (string, bool) {
	p := s.Predicate
	b, ok := calls[p.By.Answer]
	if p.By.Decider != receipts.ByAnswer || !ok {
		return "", false
	}
	call, err := answer.Read(b)
	if err != nil || call.Accord != p.Accord || !member(call.From) {
		return "", false
	}
	var fits bool
	switch {
	case p.Kind == receipts.KindCrossing:
		fits = call.Action == answer.Accepted && call.Release
	case p.Reason == receipts.ReasonDeclined:
		fits = call.Action == answer.Declined
	case p.Reason == receipts.ReasonCancelled:
		fits = call.Action == answer.Cancelled && call.From == p.To
	case s.Subject.Name == receipts.NameChanged:
		fits = call.Action == answer.Changed && call.From == p.From && call.Digest == s.Subject.Digest
	default:
		fits = call.Action == answer.Accepted && call.From == p.From && call.Digest == s.Subject.Digest
	}
	return call.From, fits
}

// madeBy is the member that made decision d, whose receipt is s (commands-8): the key that signed the
// call given that witnesses it; with none, for a cancel, the asker, to whom its receipt is addressed,
// since a cancel is the asker's alone (maybe-4); for a decline none, since its receipt is from the
// first answerer whichever answerer declined; and for an accept or a change, and its release, the
// answerer, the from of the question's closing. It is the empty string for a decision no key is
// shown to have made, and for one the terms, a judge or the mediator made, which has no member's
// binding behind it.
func madeBy(s receipts.Statement, d conform.Decision, calls map[string][]byte, answerer string) string {
	if d.By.Decider != receipts.ByAnswer {
		return ""
	}
	if c, ok := witnessedCall(calls, d); ok {
		return c.From
	}
	switch s.Predicate.Reason {
	case receipts.ReasonCancelled:
		return s.Predicate.To
	case receipts.ReasonDeclined:
		return ""
	}
	return answerer
}

// untilOf is the until of each binding of a founded set, by its actor (setup-contract-2). Founding
// has read the set strictly, so each binding has one actor and one until, a timestamp.
func untilOf(set []byte) map[string]string {
	var s struct {
		Bindings []struct {
			Actor string `json:"actor"`
			Until string `json:"until"`
		} `json:"bindings"`
	}
	out := map[string]string{}
	if json.Unmarshal(set, &s) != nil {
		return out
	}
	for _, b := range s.Bindings {
		out[b.Actor] = b.Until
	}
	return out
}

// ended reports whether a binding whose until is until had ended at the time at: at is not before
// until, the rule founding applies (setup-contract-2). Both keep the one timestamp rule, in whole
// seconds and UTC, so they compare as strings.
func ended(until, at string) bool { return until <= at }

// putModule puts the operator and the decision module of a founded set: operator, runs, module and
// judges, the card's judges as it lists them.
func (r *run) putModule(set []byte) {
	judges := []json.RawMessage{}
	if c, ok := member(set, "card", "judges"); ok {
		var list []json.RawMessage
		_ = json.Unmarshal(c, &list)
		judges = append(judges, list...)
	}
	k, _ := member(set, "card", "kernel")
	r.put(memberOperator, memberString(set, "mediator", "operator"))
	r.put("runs", memberString(set, "mediator", "runs"))
	r.put(LabelModule, k)
	r.put("judges", judges)
}

// moduleLines are the lines that name the operator and the decision module of a founded set, the
// line that names the module when it is not this build's (docs/adr/0007-the-card-and-the-kernel-hash.md), and one
// line per judge of the card, in card order.
func moduleLines(set []byte) []string {
	k, _ := kernelOf(cardOf(set))
	out := []string{"operator " + memberString(set, "mediator", "operator") + " runs " + memberString(set, "mediator", "runs"),
		LabelModule + " " + k.Version + " " + k.Hash}
	if l := otherModule(k); l != "" {
		out = append(out, l)
	}
	var judges []json.RawMessage
	if c, ok := member(set, "card", "judges"); ok {
		_ = json.Unmarshal(c, &judges)
	}
	for _, b := range judges {
		var c struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Hash    string `json:"hash"`
		}
		_ = strict.Decode(b, &c)
		out = append(out, "judge "+c.Name+" "+c.Version+" "+c.Hash)
	}
	return out
}

// FileAcceptances is the name of the acceptances' file, kept beside the founding set
// (setup-contract-15).
const FileAcceptances = "acceptances.json"

// termsLines are verify's lines of what the terms behind the sealed set were checked against
// (setup-contract-16): one per seal an opening given opens; with every member opened, one per member
// whose view is the one it accepted, which founding has checked, and the line that the terms were
// checked; otherwise one per opened member whose view could not be built, and the line that the
// terms were not checked. It puts them under terms, seals and views.
func (r *run) termsLines(a *setup.Accord) []string {
	var out []string
	seals, views := []string{}, []string{}
	for _, m := range a.Members() {
		if a.Opened(m) {
			l := fmt.Sprintf(LineSealOpens, m)
			seals = append(seals, l)
			out = append(out, l)
		}
	}
	terms := LineTermsNotChecked
	for _, m := range a.Members() {
		switch {
		case a.TermsChecked():
			views = append(views, fmt.Sprintf(LineViewMatches, m))
		case a.Opened(m):
			views = append(views, fmt.Sprintf(LineViewNotChecked, m))
		}
	}
	if a.TermsChecked() {
		terms = LineTermsChecked
	}
	out = append(append(out, views...), terms)
	r.put("seals", seals)
	r.put("views", views)
	r.put("terms", terms)
	return out
}

// flagOpen is verify's flag that gives a member's opening, for a dispute (setup-contract-16). It is
// spelled as the product word for a question still open, which it shares and is defined once as.
const flagOpen = WordOpen

// flagView is verify's flag that gives one member's own view, as it kept it (verify-1 rows 0a and
// 4a).
const flagView = "view"

// viewLines prints verify's view lines (commands-8, verify-2): one per receipt of the viewer's read
// against its view, in list order, with its line of receipts.jsonl, its id and its row in the
// product's words, or that the view has no row for it, and whether it matches; then the view line,
// that every one matches the view the viewer accepted, or the line of the first that does not. It
// puts them under viewer, viewReceipts and viewCheck.
func (r *run) viewLines(report conform.Report, st []receipts.Statement) {
	viewer := field(report.Viewer)
	lines := []any{}
	first := -1
	for _, v := range report.Viewed {
		what := LineViewNoRow
		if v.Outcome != "" {
			what = viewWord(v.Outcome)
		}
		row := fmt.Sprintf(LineViewRowGive, field(v.Kind), field(v.Counterpart), what)
		if v.Dir == "get" {
			row = fmt.Sprintf(LineViewRowGet, field(v.Kind), field(v.Counterpart), what)
		}
		f := LineViewOfMatches
		if !v.Matches {
			f = LineViewOfNotMatch
			if first < 0 {
				first = v.Index
			}
		}
		l := fmt.Sprintf(f, viewer, v.Index+1, st[v.Index].ID, row)
		fmt.Fprintln(r.stderr, l)
		lines = append(lines, map[string]any{memberReceiptID: st[v.Index].ID, "line": l})
	}
	check := fmt.Sprintf(LineViewAll, viewer, len(report.Viewed))
	switch {
	case len(report.Viewed) == 0:
		check = fmt.Sprintf(LineViewNone, viewer)
	case first >= 0:
		check = fmt.Sprintf(LineViewNotAll, viewer, first+1)
	}
	fmt.Fprintln(r.stderr, check)
	r.put("viewer", report.Viewer)
	r.put("viewReceipts", lines)
	r.put("viewCheck", check)
}

// viewWord is the product word of a view row's outcome, as view prints it: pass, block or ask.
func viewWord(outcome string) string {
	switch outcome {
	case founding.Crosses:
		return WordPass
	case founding.Asked:
		return WordAsk
	}
	return WordBlock
}
