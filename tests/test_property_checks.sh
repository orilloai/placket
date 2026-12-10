#!/bin/sh
# The property checks: every property the threat model states, and every rule AGENTS.md says is
# always true, has a row in docs/security/property-checks.md that names the checks that would fail if
# it stopped holding, and each check it names exists, passes, and fails under a planted fault.
#
# The page's first table has one row for each property of docs/security/threat-model.md, P1 to the
# last, each once, and no other row; a row repeats its property's title, the bold words, exactly. Its
# second table has one row for each bullet of AGENTS.md's "Always true, on every change", A1 to the
# last, in order, and a row names every public name the bullet's last parentheses name. A row's checks
# are words in backticks, separated by commas: a Go test as the directory of its package from the
# repository root, a colon and its name, such as core/receipts:TestAForgedReceiptShowsAsARealOne; a
# shell test, tests/test_<name>.sh; a vector file or directory under vectors/; or a step of make, such
# as `make core-imports`. Each must exist. A row's verdict is "checked", or "partly checked: <why>",
# or "not checked: <why>"; a row that is not "not checked" names at least one check.
#
# A fault names one of its row's Go tests, its text must be found exactly once in its file, and every
# row that is not "not checked" has at least one fault. All of that is checked on every run.
#
# Then the faults to plant are chosen. All of them when PLACKET_PROPERTY_CHECKS=all is set, when the
# repository has no origin/main, or no merge base with it, and when HEAD is on origin/main, as on a
# push to main. Otherwise the change is what the working tree holds against the merge base of HEAD and
# origin/main: all of them when it touches this file, docs/security/property-checks.md or
# docs/security/threat-model.md, and else each fault whose file it touches or whose Go test is in a
# file it touches. A change that touches none plants none, and says so.
#
# Each Go test a chosen fault names, or every Go test a row names when all are planted, must pass when
# run alone, as the coverage tests run theirs. Then each chosen fault is planted in a copy of the
# repository without .git, a copy of its own, CI_JOBS of them side by side, and its Go test, run alone
# there, must fail by its own verdict, not by a build that fails.
# PLACKET_PROPERTY_CHECKS_LIST=1 prints the faults chosen, one a line, and runs no Go test.
set -u

root=$(cd "$(dirname "$0")/.." && pwd)
page=$root/docs/security/property-checks.md
model=$root/docs/security/threat-model.md
agents=$root/AGENTS.md
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' INT TERM
failed=0
say() { echo "property checks: $*"; }
bad() { say "FAIL: $*"; echo fail >>"$tmp/failed"; }
refuse() {
	say "refused: every stated property names checks that exist, pass and fail under a planted fault (docs/security/property-checks.md)"
	exit 1
}

command -v jq >/dev/null 2>&1 || { say "FAIL: jq: not found"; exit 1; }
for f in "$page" "$model" "$agents"; do
	[ -f "$f" ] || { say "FAIL: ${f#"$root"/}: missing"; exit 1; }
done

# The planted faults, one a line: the row, the file, the text and its replacement, and the Go test of
# the row that must fail with it, separated by tabs. Each is a change of logic that compiles and that
# breaks what its row states.
faults='P1	core/receipts/receipts.go	if !keys.VerifyPayload(PayloadType, payload, ed, ml) {	if len(ed)+len(ml) < 0 {	core/conformance:TestVectors
P1	core/signing/pair.go	return equation(k.ed, message, ed) && verifyMLDSA(k.ml, message, ml)	return equation(k.ed, message, ed)	core/receipts:TestAReceiptShortOfASignatureFails
P1	core/receipts/receipts.go	ed, ok := signature(sigs[0], keys.Reference(), 64)	ed, ok := signature(sigs[0], func() string { e, _ := sigs[0].(shape.Object); s, _ := e["keyid"].(string); return s }(), 64)	core/receipts:TestAReceiptNamingAnotherKeyFails
P1	core/receipts/receipts.go	ml, ok := signature(sigs[1], keys.KeyID(), signing.MLDSASignatureSize)	ml, ok := signature(sigs[1], func() string { e, _ := sigs[1].(shape.Object); s, _ := e["keyid"].(string); return s }(), signing.MLDSASignatureSize)	core/receipts:TestAReceiptNamingAnotherKeyFails
P2	core/receipts/verify.go	seq != prev.seq+1 || st.prev != any(prev.id)	seq != prev.seq+1	core/conformance:TestVectors
P2	core/receipts/verify.go	pair := [2]string{st.Predicate.From, st.Predicate.To}	pair := [2]string{st.Predicate.From, ""}	core/conformance:TestVectors
P3	core/receipts/verify.go	if !ids[id] {	if false {	core/conformance:TestVectors
P3	adapters/client/client.go	if err := c.dir.AddEnvelope(seq, hash); err != nil {	if err := error(nil); err != nil {	adapters/cli:TestReconcileVerifyAndCancel
P4	core/mediator/mediator.go	!shape.Only(eo, "seq", "hash", "sig") || !signing.Verify(envelope, signing.TypeEnvelope, caller)	!shape.Only(eo, "seq", "hash", "sig")	core/conformance:TestVectors
P4	core/mediator/mediator.go	!shape.Only(x, "", "accord", "to", "re", "topic", "gate")	!shape.Only(x, "", "accord", "to", "re", "topic", "gate", "from")	core/conformance:TestVectors
P5	core/mediator/mediator.go	if !ok || seq <= m.highest[caller] {	if !ok || seq < m.highest[caller] {	core/conformance:TestVectors
P5	core/mediator/mediator.go	if eo["hash"] != any(h) {	if false {	core/conformance:TestVectors
P6	core/mediator/mediator.go	return nil, &Rejection{Code: NotAMember}	return nil, nil	core/mediator:TestAStrangersBytesAreNotRead
P6	core/mediator/questions.go	if !m.accord.Member(caller) {	if false {	core/mediator:TestAStrangersAnswerIsNotAMember
P6	adapters/local/window.go	out, err := w.m.Give(c.Caller, c.Message, c.Envelope, judged, at)	out, err := w.m.Give(c.Caller, c.Message, c.Envelope, judged, at); if err != nil { _ = w.j.AddReceipts([][]byte{c.Envelope}) }	adapters/local:TestTheDoorPassesTheBytes
P7	core/setup/setup.go	if !signing.Verify(b.bytes, signing.TypeBinding, b.principal) {	if false {	core/conformance:TestVectors
P7	core/setup/setup.go	if b.mediator != mediator {	if false {	core/conformance:TestVectors
P7	core/setup/setup.go	sum := sha256.Sum256(canon)	_ = canon; sum := sha256.Sum256(shape.Encode(top["declarations"]))	core/conformance:TestVectors
P8	core/mediator/mediator.go	Accord: m.accord.ID(), Card: m.accord.Card(), Kind: receipts.KindCrossing,	Accord: m.accord.ID(), Card: m.accord.ID(), Kind: receipts.KindCrossing,	core/conformance:TestVectors
P8	core/composition/composition.go	if t.Stance == setup.StanceNo {	if t.Stance == setup.StanceNo && false {	core/conformance:TestVectors
P9	core/mediator/question.go	if !contains(m.answerers(q.roles), caller) {	if false && !contains(m.answerers(q.roles), caller) {	core/mediator:TestQuestionRowsInOrder
P9	adapters/local/window.go	q, ok, err := w.m.Question(c.Caller, id)	q, ok, err := w.m.Question(w.cfg.Key.Reference(), id)	adapters/local:TestTheQuestionsReplyShowsWhatIsAsked
P9	core/mediator/questions.go	if caller != q.asker || len(answerers) == 0 {	if len(answerers) == 0 {	core/mediator:TestResolveRows
P9	core/mediator/questions.go	if q.id == id && at < q.deadline {	if q.id == id && at != q.deadline {	core/mediator:TestAnAnswerAtOrAfterTheDeadlineIsRefused
P9	core/mediator/questions.go	if c.Release {	if true || c.Release {	core/mediator:TestAnAcceptWithoutReleaseQueuesOnlyTheAnswer
P9	core/mediator/questions.go	if d.Verdict == composition.Pass {	if true {	core/mediator:TestABlockedAcceptReleasesNothing
P9	core/receipts/verify.go	if q.answer == "" || q.released || i != q.closing+1 || p.By != q.decider {	if q.answer == "" || q.released || p.By != q.decider {	core/conformance:TestVectors
P10	core/mediator/mediator.go	subject := receipts.Subject{Name: g.kind, Digest: g.digest}	subject := receipts.Subject{Name: g.kind, Digest: g.delivery["salt"].(string)}	core/conformance:TestVectors
P10	core/receipts/receipts.go	h.Write(salt)	h.Write(nil)	core/conformance:TestVectors
P10	core/internal/crossing/crossing.go	len(s) != 2*SaltBytes	len(s)%2 != 0	core/conform:TestASaltOfAnotherLengthOpensNoPart
P10	adapters/export/export.go	if err != nil || len(salt) != mediator.SaltBytes {	if err != nil || len(salt) < mediator.SaltBytes {	adapters/export:TestAKeptPartNeedsA32ByteSalt
P10	core/mediator/mediator.go	q := m.queues[caller]	for k := range m.queues { caller = k }; q := m.queues[caller]	core/mediator:TestADeliveryGoesToItsReceiverOnly
P10	core/mediator/mediator.go	case composition.Pass:	case composition.Pass, composition.Block:	core/conformance:TestVectors
P10	core/mediator/mediator.go	q[0] = queued{}	_ = q[0]	core/mediator:TestAFetchedDeliveryIsNotKept
P10	adapters/local/window.go	switch out.Verdict {	if out.Verdict == string(composition.Block) { _ = w.j.AddAnswer(c.Message) }; switch out.Verdict {	adapters/local:TestTheJournalKeepsNoBodyOfABlockOrAFetch
P10	adapters/local/window.go	if err := w.j.TakeHeld(head.ReceiptID); err != nil {	if err := error(nil); err != nil {	adapters/local:TestTheJournalKeepsNoBodyOfABlockOrAFetch
P11	core/canonical/canonical.go	if sorted {	if sorted || true {	core/conformance:TestVectors
P11	core/canonical/canonical.go	if seen[name] {	if false && seen[name] {	core/conformance:TestVectors
P11	core/canonical/canonical.go	if r == utf8.RuneError && n == 1 {	if false && r == utf8.RuneError && n == 1 {	core/conformance:TestVectors
P11	core/canonical/canonical.go	if v > maxSafe {	if false && v > maxSafe {	core/conformance:TestVectors
P11	core/signing/key.go	if bytes.Equal(public, s) {	if false && bytes.Equal(public, s) {	core/signing:TestSmallOrderKeysVerifyNoForgery
P11	core/signing/key.go	if !belowP(y) {	if false && !belowP(y) {	core/signing:TestNonCanonicalKeysSignNothing
P11	core/signing/signing.go	return objectType(t) || strings.HasPrefix(t, URIRoot)	return false	core/signing:TestPayloadSignaturesRefuseEveryPlacketURI
P11	core/receipts/close.go	const ClosePredicateType = "https://placket.tech/close/0.2"	const ClosePredicateType = "https://placket.tech/close/0.1"	core/mediator:TestEveryURIUnderTheCardsSpec
P11	core/receipts/receipts.go	PredicateType = "https://placket.tech/receipt/0.2"	PredicateType = "https://placket.tech/receipt/0.1"	core/mediator:TestEveryURIUnderTheCardsSpec
P12	core/receipts/receipts.go	NotVerified,	"shown",	core/receipts:TestAForgedReceiptShowsAsARealOne
P12	adapters/cli/show.go	module := fmt.Sprintf(ModuleLine, p.Card)	module := fmt.Sprintf(ModuleLine, p.Card); LineNotVerified := "checked"	adapters/cli:TestEveryPrintedStringStopsAtTheCrossing
P12	adapters/cli/show.go	memberVerified: false, memberReceiptID: st.ID	memberVerified: true, memberReceiptID: st.ID	adapters/cli:TestJSONAShownReceiptAndAVerifiedJournal
P12	adapters/cli/released.go	fmt.Fprintln(r.stderr, LineNotVerified)	fmt.Fprintln(r.stderr, "checked")	adapters/cli:TestReleasedAFileAndOneByteChanged
P12	adapters/cli/give.go	r.unverified = true	r.unverified = false	adapters/cli:TestGiveSaysNotVerified
P12	adapters/cli/answer.go	r.unverified = true	r.unverified = false	adapters/cli:TestAnswerSaysNotVerified
P12	adapters/cli/result.go	r.unverified = true	r.unverified = false	adapters/cli:TestResultSaysNotVerified
P12	adapters/cli/result.go	s.r.notVerifiedOnce()	_ = s.r	adapters/cli:TestResultSaysNotVerified
P12	adapters/cli/cli.go	r.put(memberVerified, false)	r.put(memberVerified, true)	adapters/cli:TestGiveSaysNotVerified
P12	adapters/cli/cli.go	if !r.unverified || r.labelled {	if !r.unverified {	adapters/cli:TestGiveWaitSaysNotVerifiedOnce
P13	adapters/export/export.go	if h != s.Predicate.Envelope.Hash || p.kind != s.Subject.Name {	if _ = h; p.kind != s.Subject.Name {	adapters/export:TestAKeptPartIsJoinedByWhatItsReceiptSigned
P13	adapters/export/export.go	case k.receipt != s.ID:	case false:	adapters/cli:TestLogAllJoinsByDigestAndByEnvelope
P13	adapters/export/export.go	case accords[i] != accords[0]:	case false:	adapters/export:TestALogOfTwoAccordsOrTwoCardsHasNoRow
P13	adapters/cli/log.go	medKeys, _, ok := readKeyRecord(*med)	medKeys, _, ok := func() ([]byte, string, bool) { _ = *med; j, err := journal.Open(*dir, r.stderr); if err != nil { return nil, "", false }; defer func() { _ = j.Close() }(); rec, err := j.Read(); if err != nil { return nil, "", false }; return rec.Keys, "", true }()	adapters/cli:TestALogUnderAnotherKeyRecordPrintsNoRow
P13	adapters/export/export.go	if c, ok := calls[by.Answer]; ok && fits(c, *closing, q, lg.Accord) {	if _, ok := calls[by.Answer]; ok {	adapters/export:TestAnswerSignedFitsTheClosing
P14	adapters/local/call.go	StaleSeconds  = 60	StaleSeconds  = 59	adapters/local:TestTheDoorChecksInOrder
P14	adapters/local/call.go	ReplaySeconds = 120	ReplaySeconds = 60	adapters/local:TestANonceIsReplayedForTwoMinutes
P14	adapters/local/window.go	if now.Sub(seen) > ReplaySeconds*time.Second {	if now.Sub(seen) > StaleSeconds*time.Second {	adapters/local:TestANonceIsReplayedForTwoMinutes
P14	adapters/local/call.go	len(*m.Nonce) != 32	len(*m.Nonce) < 2	adapters/local:TestANonceIsExactlyThirtyTwoHexDigits
P14	adapters/local/window.go	if d := t.Sub(now); d > StaleSeconds*time.Second	if _, seen := w.nonces[c.Nonce]; seen { return refuse(Replayed) }; if d := t.Sub(now); d > StaleSeconds*time.Second	adapters/local:TestASeenNonceIsTheLastCheck
P14	adapters/local/window.go	if !c.Verified() {	if c.Accord != w.id { return refuse(WrongAccord) }; if !c.Verified() {	adapters/local:TestTheDoorChecksInOrder
P14	adapters/local/local.go	const PayloadType = "application/vnd.placket.call+json"	const PayloadType = "application/vnd.placket.answer+json"	api:TestTheWireSchemasDescribeTheDoor
P15	adapters/local/window.go	if err := w.j.AddReceipts(append(receiptsOf(out.Judgments), out.Receipt)); err != nil {	if err := w.j.AddReceipts(append(receiptsOf(out.Judgments), out.Receipt)); err != nil && len(out.Receipt) < 0 {	adapters/local:TestAJournalWriteThatFails
P15	adapters/local/window.go	reply, err := w.handle(r)	reply, err := w.handle(r); err = nil	adapters/local:TestAJournalWriteThatFails
P15	core/mediator/reload.go	verified, err := receipts.Verify(m.accord.Keys(), list)	verified, _ := receipts.Verify(m.accord.Keys(), list)	core/mediator:TestReloadRefusesEachFault
P15	core/mediator/reload.go	for _, qi := range r.order {	for _, qi := range r.order[:0] {	core/mediator:TestReloadCarriesOn
P15	adapters/journal/journal.go	if err := errors.Join(werr, serr, cerr); err != nil {	if err := errors.Join(werr, serr, cerr); err != nil || len(b) >= 0 {	adapters/journal:TestACreateAndARemoveSyncTheDirectory
P15	adapters/journal/journal.go	if err := os.Remove(path); err != nil {	if err := os.Remove(path); err != nil || len(path) >= 0 {	adapters/journal:TestACreateAndARemoveSyncTheDirectory
P15	adapters/journal/journal.go	if err := errors.Join(werr, serr, cerr); err != nil || !made {	_ = serr; if err := errors.Join(werr, cerr); err != nil || !made {	adapters/journal:TestAnAppendWhoseSyncFailsIsAnError
P15	adapters/state/state.go	os.Rename(tmp, d.file(FileClose)) != nil || d.sync() != nil	os.Rename(tmp, d.file(FileClose)) != nil	adapters/state:TestAKeptCloseSyncsTheDirectory
P15	adapters/local/window.go	if err := w.j.AddJudged(res.receipt, lines); err != nil {	if err := w.j.AddJudged(res.receipt, lines[:0]); err != nil {	adapters/local:TestAdviseNeverDecidesNorDelays
P15	adapters/local/window.go	if err := w.j.AddJudged(res.receipt, lines); err != nil {	if err := w.j.AddJudged(res.receipt, lines); err != nil && false {	adapters/local:TestAnAdviseAppendThatFails
P15	adapters/local/window.go	w.advise(out.ReceiptID, adv)	if err := w.advised(result{receipt: out.ReceiptID, records: judge.Advise(w.runs, adv.stack, adv.req, w.cfg.Budget)}); err != nil { return nil, err }	adapters/local:TestAdviseNeverDecidesNorDelays
P16	core/receipts/verify.go	if q.answer == "" || q.released || i != q.closing+1 || p.By != q.decider {	if q.answer == "" || q.released || i != q.closing+1 {	core/receipts:TestByOfAReleaseIsItsClosings
P16	core/receipts/receipts.go	return kind == KindCrossing && by.Decider == ByJudge && by.Judge == name	return kind == KindCrossing && by.Decider == ByJudge && (by.Judge == name || name != "")	core/receipts:TestByFitsTheReceipt
P16	core/answer/answer.go	if err != nil || !bytes.Equal(c, b) {	if err != nil || false && !bytes.Equal(c, b) {	core/answer:TestReadRefusals
P16	core/answer/answer.go	if _, ok := signing.ParseReference(call.From); !ok || !signing.Verify(b, TypeURI, call.From) {	if _, ok := signing.ParseReference(call.From); !ok {	core/mediator:TestResolveRows
P16	core/conform/conform.go	return Unwitnessed	return Witnessed	core/conform:TestAWorkedJournalConforms
P16	core/conform/conform.go	if err != nil || call.Accord != c.e.Accord || q == nil || call.Question != q.ask.ID {	if err != nil || call.Accord != c.e.Accord || q == nil {	core/conform:TestAWitnessRechecksTheQuestionTheDigestAndTheAction
P16	core/conform/conform.go	if call.Action != want || call.Digest != s.Subject.Digest || call.From != p.From {	if call.Action != want || call.From != p.From {	core/conform:TestAWitnessRechecksTheQuestionTheDigestAndTheAction
P16	core/conform/conform.go	if call.Action != want || call.Digest != s.Subject.Digest || call.From != p.From {	if call.Action != want || call.Digest != s.Subject.Digest {	core/conform:TestAContradictedCallIsNeverWitnessed
P17	core/conform/conform.go	herr != nil || id != e.Accord ||	herr != nil || id == "" ||	core/conform:TestEachCode
P17	core/conform/conform.go	sub, err := verify(a.Keys(), e.Receipts, e.Subset)	sub, err := verify(e.Mediator, e.Receipts, e.Subset)	core/conform:TestReceiptsAreVerifiedUnderTheSetsMediatorNeverTheirOwn
P17	core/conform/conform.go	(e.Mediator != nil && !sameRecord(e.Mediator, a.Keys())) {	false {	core/conform:TestReceiptsAreVerifiedUnderTheSetsMediatorNeverTheirOwn
P17	adapters/cli/verify.go	(*accordFlag != "" && id != *accordFlag)	(*accordFlag != "" && id == "")	adapters/cli:TestVerifyByTheAccordID
P17	core/conform/conform.go	return r, first	return r, &Error{Code: CodeBody, Index: -1}	core/conform:TestNeverNeedsABody
P18	core/composition/composition.go	if allMaybe && len(rules[0].Judges) > 0 {	if (allMaybe || len(rules) > 0) && len(rules[0].Judges) > 0 {	core/mediator:TestJudgesOnlyWhereBothSidesAgree
P18	core/composition/composition.go	if g.Name != j.Name || g.Use != setup.Decide {	if g.Name != j.Name {	core/composition:TestAdviseNeverDecides
P18	adapters/local/window.go	c := w.judges[j.Name]	c := w.judges[js[len(js)-1].Name]	adapters/local:TestJudgesRunOnlyWhereAsked
P18	adapters/judge/judge.go	if c.Use != setup.Decide {	if c.Use == "" {	adapters/judge:TestAdviseDecidesNothing
P19	adapters/judge/jev/jev.go	return judge.Answer{}, &judge.Error{Code: judge.CodeStatus}	return judge.Answer{Verdict: "pass"}, nil	adapters/judge/jev:TestEveryFailureIsNone
P19	adapters/judge/judge.go	case err != nil:	case err != nil && a.Verdict == "":	adapters/judge:TestAnAnswerBesideAnErrorIsNone
P19	adapters/judge/judge.go	const Budget = 20 * time.Second	const Budget = 21 * time.Second	adapters/judge:TestTheBudgetIsTwentySeconds
P19	adapters/judge/judge.go	const Budget = 20 * time.Second	const Budget = 19 * time.Second	adapters/local:TestTheWindowsBudgetIsTwentySeconds
P19	adapters/judge/judge.go	rec := ask(ctx, c, r)	rec := ask(context.WithoutCancel(ctx), c, r)	adapters/judge:TestRunsJudgesShareOneBudget
P19	adapters/judge/judge.go	actx, cancel := context.WithTimeout(ctx, budget)	actx, cancel := context.WithTimeout(ctx, 3*budget)	adapters/judge:TestEachAdviseRunHasItsOwnBudget
P19	adapters/judge/judge.go	if rec.Outcome == outcomePass || rec.Outcome == outcomeBlock {	if rec.Outcome == outcomePass {	adapters/local:TestAPassOrBlockIsFinal
P19	adapters/judge/judge.go	const MaxOutput = 64 << 10	const MaxOutput = 128 << 10	adapters/judge/jev:TestAReplyIsReadUpTo64KiB
P19	adapters/judge/jev/jev.go	b, err := io.ReadAll(io.LimitReader(resp.Body, judge.MaxOutput+1))	b, err := io.ReadAll(resp.Body)	adapters/judge/jev:TestAReplyIsNotReadPastTheCap
P19	adapters/judge/judge.go	if a.Score != nil && *a.Score < c.Config.Threshold {	if a.Score == nil || *a.Score < c.Config.Threshold {	adapters/judge:TestRunThreshold
P19	adapters/judge/judge.go	if a.Score != nil && *a.Score < c.Config.Threshold {	if a.Score != nil && *a.Score < c.Config.Threshold || a.Score == nil && a.Verdict == outcomeBlock && 0 < c.Config.Threshold {	adapters/judge:TestRunThreshold
P19	adapters/local/window.go	out = append(out, composition.Judgment{Name: r.Judge, Verdict: composition.Verdict(r.Outcome)})	out = append(out, composition.Judgment{Name: r.Judge, Verdict: composition.Pass})	adapters/local:TestAPassOrBlockIsFinal
P20	core/mediator/questions.go	d := composition.Decide(m.accord, composition.Crossing{From: q.asker, To: q.receiver, Kind: q.subject.Name})	d := composition.Decide(m.accord, composition.Crossing{From: q.asker, To: q.receiver, Kind: q.subject.Name, Judge: &composition.Judgment{Name: "jev", Verdict: composition.Block}})	core/mediator:TestReleaseNotJudged
P20	core/composition/composition.go	if c.Formed {	if c.Formed && c.Judge == nil {	core/composition:TestFormedPartNeverJudged
P20	adapters/local/window.go	ev.Outcomes = outs	for n := range w.judges { judge.Run(w.runs, w.stack([]setup.Judge{{Name: n, Use: setup.Decide}}), judge.Request{Kind: "report"}, w.cfg.Budget) }; ev.Outcomes = outs	adapters/local:TestNoJudgeAtRelease
P20	adapters/local/window.go	w.cfg.Event(Event{Kind: kind, Outcomes: outs, Release: -1})	for n := range w.judges { judge.Run(w.runs, w.stack([]setup.Judge{{Name: n, Use: setup.Decide}}), judge.Request{Kind: "report"}, w.cfg.Budget) }; w.cfg.Event(Event{Kind: kind, Outcomes: outs, Release: -1})	adapters/local:TestNoJudgeWhenAQuestionTimesOut
P21	adapters/judge/jev/jev.go	State: map[string]string{"kind": r.Kind, "body": string(r.Body)},	State: map[string]string{"kind": r.Kind, "body": string(r.Body), "judge": "review"},	adapters/judge/jev:TestTheRequestCarriesOnlyKindBodyInstruction
P21	adapters/judge/jev/jev.go	t.Proxy = nil	t.Proxy = http.ProxyFromEnvironment	adapters/judge/jev:TestNoRedirectNoProxy
P21	adapters/judge/jev/jev.go	error { return http.ErrUseLastResponse }}}	error { return nil }}}	adapters/judge/jev:TestNoRedirectNoProxy
P21	adapters/judge/jev/jev.go	t.Proxy = nil	t.Proxy = nil; _ = json.Unmarshal([]byte(`{"InsecureSkipVerify":true}`), &t.TLSClientConfig)	adapters/judge/jev:TestUntrustedTLSIsUnreachable
P21	adapters/local/window.go	req := judge.Request{Kind: jg.Kind, Body: jg.Body}	req := judge.Request{Kind: jg.Kind, Body: c.Message}	adapters/local:TestARequestHoldsOnlyKindBodyInstruction
P21	adapters/local/window.go	if jg.Form == formRaw {	if jg.Form == "" {	adapters/local:TestARawBodyIsNeverSent
P21	adapters/judge/judge.go	return strings.Trim(last, "0123456789") != ""	return strings.Trim(last, "0123456789") != "" || true	adapters/judge:TestAHostOfDigitsIsNoHost
P21	adapters/local/window.go	Reach{Judge: c.Name, Host: l.Config.Host, Model: l.Config.Model,	Reach{Judge: c.Name, Host: l.Config.Host, Model: l.Config.Host,	adapters/cli:TestTheWindowSaysWhereContentMayGo
P22	adapters/cli/window.go	NewJudge: func(c judge.Config) judge.Judge { return jev.New(c, key, nil) },	NewJudge: func(c judge.Config) judge.Judge { return jev.New(c, r.env.Getenv(jev.KeyEnv), nil) },	adapters/cli:TestTheKeyIsReadOnceAndWrittenNowhere
P22	adapters/judge/jev/jev.go	func (jev) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte("jev.judge")) }	func (j jev) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte(j.key)) }	adapters/judge/jev:TestTheJudgeNeverPrintsItsKey
P22	adapters/judge/jev/jev.go	return judge.Answer{}, &judge.Error{Code: judge.CodeStatus}	return judge.Answer{}, &judge.Error{Code: judge.Code(j.key)}	adapters/local:TestTheKeyIsWrittenNowhere
P23	adapters/judge/judge.go	func (Record) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte("judge.Record")) }	func (r Record) Format(f fmt.State, _ rune) { _, _ = f.Write(r.Output) }	adapters/judge:TestNothingPrintsContent
P23	adapters/local/window.go	ev.Outcomes = []mediator.Outcome{out}	ev.Outcomes = []mediator.Outcome{out}; for _, r := range recs { ev.Advice = append(ev.Advice, Advice{Judge: r.Judge, Outcome: string(r.Output)}) }	adapters/local:TestNothingPrintsTheOutput
P23	adapters/journal/journal.go	entries, err := os.ReadDir(j.path(DirHeld))	entries, err := os.ReadDir(j.path(DirJudged))	adapters/local:TestTheJudgedFileIsDroppable
P23	adapters/journal/journal.go	entries, err := os.ReadDir(j.path(DirHeld))	entries, err := os.ReadDir(j.path(DirJudged))	adapters/cli:TestJudgedIsDroppable
P24	core/setup/setup.go	if da != actor || sealOf(shape.Encode(d), salt) != seal {	if da != actor {	core/setup:TestTheOpeningOpensItsSeal
P24	core/setup/setup.go	sum := sha256.Sum256(canon)	sum := sha256.Sum256(append(canon[:0:0], shape.Encode(top["card"])...))	core/founding:TestASealedSetFounds
P24	adapters/cli/seal.go	if _, err := io.ReadFull(r.env.Rand, salt); err != nil {	if _, err := io.ReadFull(r.env.Rand, salt[:0]); err != nil {	adapters/cli:TestNoPartyButTheOperatorHoldsAnothersTerms
P24	core/founding/founding.go	row["outcome"] = Blocked	row["outcome"], row["reason"] = Blocked, s.Decision.Reason	core/founding:TestAViewIsBuiltFromTheViewersTermsOnly
P24	core/founding/founding.go	"salt": hex.EncodeToString(a.Salt(viewer)),	"salt": hex.EncodeToString(a.Salt(a.Members()[0])),	core/founding:TestAViewHoldsNothingOfAnotherParty
P24	adapters/local/window.go	v, err := founding.View(w.a, c.Caller)	v, err := founding.View(w.a, w.a.Members()[0])	adapters/local:TestAViewIsOnlyAMembersOwn
P25	adapters/local/window.go	if w.m == nil && c.Op != OpView && c.Op != OpAccept {	if w.m == nil && c.Op != OpView && c.Op != OpAccept && c.Op != OpGet {	adapters/local:TestAProposedAccordFoundsOnceEveryMemberAccepts
P25	adapters/local/window.go	if w.m == nil && c.Op != OpView && c.Op != OpAccept {	if w.m == nil && c.Op != OpView && c.Op != OpAccept && c.Op != OpResolve {	adapters/local:TestAProposedAccordRefusesEveryOtherCall
P25	adapters/local/window.go	if len(w.accepted) < len(w.a.Members()) {	if len(w.accepted) < len(w.a.Members())-1 {	adapters/local:TestAProposedAccordFoundsOnceEveryMemberAccepts
P25	core/founding/founding.go	if h, err := canonical.TypedHash(view); err != nil || e.o["view"] != any(h) {	if h, err := canonical.TypedHash(view); err != nil || h == "" {	core/founding:TestAcceptanceRefusals
P25	adapters/cli/verify.go	Openings: openings, Acceptances: acceptances}, conform.FoundedAt(list))	Openings: setup.Openings{}, Acceptances: acceptances}, conform.FoundedAt(list))	adapters/cli:TestVerifyOpensASeal
P26	adapters/local/call.go	const MaxCall = 1 << 20	const MaxCall = 1 << 21	adapters/local:TestACallIsAtMostOneMiB
P26	adapters/local/call.go	if len(line) > MaxCall {	if len(line) > MaxCall+1 {	adapters/local:TestACallIsAtMostOneMiB
P26	adapters/local/window.go	if len(line) > MaxCall+1 {	if len(line) > 4*MaxCall {	adapters/local:TestTheSocketReadsNoCallPastOneMiB
P26	adapters/local/window.go	tooLarge, line = true, nil	tooLarge, line = false, nil	adapters/local:TestTheSocketReadsNoCallPastOneMiB
P26	adapters/local/window.go	br := bufio.NewReaderSize(c, 64<<10)	br := bufio.NewReaderSize(c, 128<<10)	adapters/local:TestTheSocketReadsNoCallPastOneMiB
P27	adapters/local/call.go	const MaxReply = 4 * MaxCall	const MaxReply = 5 * MaxCall	adapters/local:TestAClientReadsNoReplyPastMaxReply
P27	adapters/local/reply.go	io.LimitReader(r, MaxReply+1)	io.LimitReader(r, 2*MaxReply)	adapters/local:TestAClientReadsNoReplyPastMaxReply
P27	adapters/local/reply.go	io.LimitReader(r, MaxReply+1)	io.LimitReader(r, MaxReply+64<<10)	adapters/local:TestAReplyIsReadAtMostOneBytePastMaxReply
P27	adapters/local/reply.go	case len(b) > MaxReply:	case len(b) > MaxReply+1:	adapters/local:TestAReplyIsReadAtMostOneBytePastMaxReply
P27	adapters/local/reply.go	case len(b) > MaxReply:	case len(b) > MaxReply && func() bool { _, _ = r.Read(make([]byte, 1)); return true }():	adapters/local:TestAClientReadsNoReplyPastMaxReply
P27	adapters/local/reply.go	case tooLong:	case tooLong && func() bool { _ = conn.SetReadDeadline(time.Now().Add(time.Second)); _, _ = conn.Read(make([]byte, 1)); return true }():	adapters/local:TestAClientReadsNoReplyPastMaxReply
P27	adapters/local/reply.go	b, tooLong, err := readReply(conn)	b, tooLong, err := readReply(bufio.NewReaderSize(conn, 1<<20))	adapters/local:TestAClientReadsNoReplyPastMaxReply
P27	adapters/local/window.go	if used+n > MaxReply {	if used+n > 2*MaxReply {	adapters/local:TestAQuestionsReplyLeavesOutWhatItsSizeCannotHold
P28	adapters/local/window.go	if err := os.Chmod(bound, 0o600); err != nil {	if err := os.Chmod(bound, 0o666); err != nil {	adapters/local:TestTheSocketIsTheWindowsOwn
P28	adapters/local/window.go	err := os.Mkdir(dir, 0o700)	err := os.Mkdir(dir, 0o755)	adapters/local:TestTheSocketIsPrivateBeforeItIsReachable
P29	adapters/keyfile/keyfile.go	if !lines.Private(fi, getuid()) {	if false && !lines.Private(fi, getuid()) {	adapters/keyfile:TestReadRefusesAKeyOthersCanReach
P29	adapters/internal/lines/lines.go	fi.Mode().Perm()&0o077 == 0	fi.Mode().Perm()&0o007 == 0	adapters/keyfile:TestReadRefusesAKeyOthersCanReach
P29	adapters/internal/lines/lines.go	fi.Mode().Perm()&0o077 == 0	fi.Mode().Perm()&0o066 == 0	adapters/keyfile:TestReadRefusesAKeyOthersCanReach
P29	adapters/internal/lines/lines.go	int64(st.Uid) == int64(uid)	int64(st.Uid) >= 0	adapters/keyfile:TestReadRefusesAKeyAnotherUserOwns
P29	adapters/keyfile/keyfile.go	tmp := f.Name()	tmp := f.Name(); _ = os.Chmod(tmp, 0o644)	adapters/keyfile:TestNewWritesASeedFile
P29	adapters/keyfile/keyfile.go	if err := private(opened); err != nil {	if err := private(opened); err != nil && func() bool { fi, e := os.Lstat(path); return e != nil || fi.Mode()&fs.ModeSymlink == 0 }() {	adapters/keyfile:TestReadFollowsALinkAndChecksItsTarget
P30	core/setup/setup.go	sum := sha256.Sum256(canon)	delete(keys, "ml-dsa-87"); delete(keys, "sig"); _ = canon; sum := sha256.Sum256(shape.Encode(top))	core/setup:TestEitherMediatorKeyChangesTheID
P31	core/signing/pair.go	return equation(k.ed, message, ed) && verifyMLDSA(k.ml, message, ml)	return equation(k.ed, message, ed) || verifyMLDSA(k.ml, message, ml)	core/receipts:TestAReceiptShortOfASignatureFails
P32	core/signing/pair.go	return equation(k.ed, message, ed) && verifyMLDSA(k.ml, message, ml)	return equation(k.ed, message, ed) && verifyMLDSA(k.ml, payload, ml)	core/signing:TestBothSignaturesCoverTheSameBytes
P32	core/receipts/receipts.go	"mediator", "seq", "prev") || !algorithmsHold(p["algorithms"]) {	"mediator", "seq", "prev") || false && !algorithmsHold(p["algorithms"]) {	core/receipts:TestTheSignedAlgorithmsAreTheTwo
P33	core/signing/pair.go	if !equation(ed, message, edSig) || !verifyMLDSA(ml, message, mlSig) {	if !equation(ed, message, edSig) || len(mlSig) == 0 {	core/signing:TestTheKeyRecordIsSignedByBothKeys
P33	core/signing/pair.go	if !equation(ed, message, edSig) || !verifyMLDSA(ml, message, mlSig) {	if !verifyMLDSA(ml, message, mlSig) || len(edSig) == 0 {	core/signing:TestTheKeyRecordIsSignedByBothKeys
P34	core/receipts/receipts.go	if !keys.VerifyPayload(PayloadType, payload, ed, ml) {	if !keys.VerifyPayload(PayloadType, payload, ed, ml) && !strings.Contains(string(payload), ClosePredicateType) {	core/conformance:TestVectors
P35	core/signing/pair.go	return mldsa.Verify(public, message, sig, &mldsa.Options{Context: MLDSAContext}) == nil	return mldsa.Verify(public, message, sig, &mldsa.Options{Context: MLDSAContext}) == nil || mldsa.Verify(public, message, sig, nil) == nil	core/signing:TestTheMLDSASignatureIsPureMLDSA87UnderPlacketsContext
P35	core/signing/pair.go	const MLDSAContext = "placket/0.2"	const MLDSAContext = "placket/0.1"	core/conformance:TestVectors
P36	core/receipts/receipts.go	return strings.HasPrefix(t, signing.URIRoot) && t != PredicateType && t != ClosePredicateType	return strings.HasPrefix(t, signing.URIRoot) && false	core/receipts:TestAReceiptOfAnotherVersionFailsVersion
P38	core/setup/setup.go	if b.custody, ok = reference(o["custody"]); !ok {	if b.custody, _ = reference(o["custody"]); false {	core/setup:TestABindingThatDoesNotSayWhoHoldsItsKey
P38	adapters/cli/bind.go	if _, isRef := signing.ParseReference(*custody); !isRef {	if _, isRef := signing.ParseReference(*custody); false && !isRef {	adapters/cli:TestBindRefusesACustodyOrAnIdentityItCannotName
P39	core/setup/setup.go	if !ok || !shape.Only(o, "commitment", "checker") {	if !ok || !shape.Only(o, "commitment", "checker", "", "issuer", "subject") {	core/setup:TestAnIdentityIsOnlyACommitment
P39	adapters/cli/bind.go	fmt.Fprintln(r.stderr, "opening "+path)	fmt.Fprintln(r.stderr, "opening "+path+" "+string(opening))	adapters/cli:TestBindNamesWhoTheActorIs
P39	adapters/cli/bind.go	written := writeLine(r.stdout, signed)	written := writeLine(r.stdout, append(signed, opening...))	adapters/cli:TestBindNamesWhoTheActorIs
P40	core/conform/conform.go	if p.Accord != c.e.Accord || p.Card != c.a.Card() {	if p.Card != c.a.Card() {	core/conform:TestAReceiptUnderAnotherPrincipalsAccord
P41	core/mediator/mediator.go	if err := b.judgment(caller, g.to, subject, env, at, c, setup.Decide); err != nil {	if err := error(nil); err != nil && c.Name == "" {	core/mediator:TestGiveWritesAReceiptPerDecideCall
P41	core/mediator/mediator.go	if err := b.judgment(p.From, p.To, give.Subject, p.Envelope, p.At, c, setup.Advise); err != nil {	if err := error(nil); err != nil && c.Name == "" {	core/mediator:TestAdvisedWritesAReceiptPerAdviseCall
P41	adapters/local/window.go	if err := w.j.AddReceipts(append(receiptsOf(out.Judgments), out.Receipt)); err != nil {	if err := w.j.AddReceipts([][]byte{out.Receipt}); err != nil {	adapters/local:TestTheWindowJournalsEachJudgesCall
P41	adapters/local/window.go	outs, err := w.m.Advised(res.receipt, calls(res.records))	outs, err := []mediator.Outcome(nil), error(nil)	adapters/local:TestTheWindowJournalsEachAdvisersCall
P41	core/mediator/reload.go	if s.Predicate.Kind == receipts.KindJudgment {	if false {	core/mediator:TestReloadTakesNoSequenceFromAJudgmentReceipt
A1	tools/guard/core.go	if !ok || upwardRE.MatchString(p) {	if !ok || upwardRE.MatchString(p) && false {	tools/guard:TestCoreChecks/imports-adapters
A1	tools/guard/modules.go	if !ok || recipeUpwardRE.MatchString(p) {	if !ok || recipeUpwardRE.MatchString(p) && false {	tools/guard:TestChecks/recipes-adapters
A1	tools/guard/modules.go	n == "go.work" || n == "go.work.sum"	n == "go.work.sum"	tools/guard:TestChecks/root-workspace
A2	tools/guard/core.go	^(crypto/rand|math/rand|net|	^(math/rand|net|	tools/guard:TestCoreChecks/world-crypto-rand
A3	tools/guard/specs.go	if namesGoCode(l) {	if false && namesGoCode(l) {	tools/guard:TestSpecChecks/a_line_naming_a_Go_path
A3	tools/guard/vectors.go	if p, ok := importPath(s); !ok || tested.MatchString(p) {	if p, ok := importPath(s); !ok || tested.MatchString(p) && false {	tools/guard:TestChecks/independent-imports
A4	tools/redgreen/main.go	case b != passed:	case b != passed || true:	tools/redgreen:TestAddedTestGreenOnBase
A7	core/signing/signing.go	func (k Key) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte("signing.Key")) }	func (k Key) Format(f fmt.State, _ rune) { _, _ = fmt.Fprintf(f, "%x", k.bytes()) }	core/signing:TestKeyNeverPrints
A7	adapters/judge/judge.go	func (Request) Format(f fmt.State, _ rune) { _, _ = f.Write([]byte("judge.Request")) }	func (r Request) Format(f fmt.State, _ rune) { _, _ = f.Write(r.Body) }	adapters/judge:TestNothingPrintsContent
A8	tools/redgreen/signoff.go	"[bot]") }	"[robot]") }	tools/redgreen:TestBotSignOffRefused'

# The properties: the id and the title, the bold words without their id, separated by a tab.
sed -n 's/^- \*\*\(P[0-9][0-9]*\)\. \(.*\)\*\* .*$/\1	\2/p' "$model" >"$tmp/props"
[ -s "$tmp/props" ] || { say "FAIL: docs/security/threat-model.md: no property"; refuse; }

# The rules always true: one bullet a line, numbered A1 on, with the public names in its last
# parentheses, separated by spaces.
awk '/^## / { on = ($0 == "## Always true, on every change") } on && /^- / { n++; s = $0; i = 0
	while ((j = index(substr(s, i + 1), "(")) > 0) i += j
	t = i ? substr(s, i) : ""; out = ""
	while (match(t, /`[^`]*`/)) { out = out " " substr(t, RSTART + 1, RLENGTH - 2); t = substr(t, RSTART + RLENGTH) }
	print "A" n "\t" substr(out, 2) }' "$agents" >"$tmp/rules"
[ -s "$tmp/rules" ] || { say "FAIL: AGENTS.md: no bullet under \"Always true, on every change\""; refuse; }

# The page's rows: the id, the second cell, the checks and the verdict, separated by tabs, an empty
# cell as "-" so that read keeps each in its place.
awk -F'|' '/^\| [PA][0-9]+ \|/ { for (i = 2; i <= 5; i++) { gsub(/^ +| +$/, "", $i); if ($i == "") $i = "-" } print $2 "\t" $3 "\t" $4 "\t" $5 }' \
	"$page" >"$tmp/rows"

cut -f1 "$tmp/rows" | sort | uniq -d | while read -r id; do bad "$id: more than one row"; done
cut -f1 "$tmp/props" "$tmp/rules" | sort >"$tmp/want"
cut -f1 "$tmp/rows" | sort -u >"$tmp/have"
comm -23 "$tmp/want" "$tmp/have" | while read -r id; do bad "$id: no row"; done
comm -13 "$tmp/want" "$tmp/have" | while read -r id; do bad "$id: a row for nothing the threat model or AGENTS.md states"; done

while IFS='	' read -r id title; do
	got=$(awk -F'\t' -v i="$id" '$1 == i { print $2; exit }' "$tmp/rows")
	[ -n "$got" ] && [ "$got" != "$title" ] && bad "$id: the row says \"$got\", the threat model \"$title\""
done <"$tmp/props"
while IFS='	' read -r id names; do
	got=$(awk -F'\t' -v i="$id" '$1 == i { print $2; exit }' "$tmp/rows")
	for n in $names; do
		case "$got" in *"\`$n\`"*) ;; *) [ -n "$got" ] && bad "$id: the row does not name \`$n\`, which AGENTS.md names" ;; esac
	done
done <"$tmp/rules"

# Each row's checks, one a line: the id and the check.
: >"$tmp/checks"
while IFS='	' read -r id _ checks verdict; do
	printf '%s\n' "$checks" | tr ',' '\n' | sed -n 's/^ *`\([^`]*\)` *$/\1/p' | while read -r c; do
		printf '%s\t%s\n' "$id" "$c" >>"$tmp/checks"
	done
	n=$(awk -F'\t' -v i="$id" '$1 == i' "$tmp/checks" | wc -l | tr -d ' ')
	case "$verdict" in
	checked) ;;
	"partly checked: "?* | "not checked: "?*) ;;
	*) bad "$id: the verdict is \"$verdict\", not \"checked\", \"partly checked: <why>\" or \"not checked: <why>\"" ;;
	esac
	case "$verdict" in "not checked: "*) ;; *) [ "$n" -gt 0 ] || bad "$id: names no check" ;; esac
done <"$tmp/rows"

# Which checks exist, and the Go tests among them by module, package and name.
# The steps of make: its targets, and the words of CHECKS and TOOLCHAIN, its lines joined first.
steps=$(sed -e ':a' -e '/\\$/{N' -e 's/\\\n//' -e 'ba' -e '}' "$root/Makefile" |
	sed -n -e 's/^\([a-z][a-z-]*\):.*/\1/p' -e 's/^CHECKS = //p' -e 's/^TOOLCHAIN = //p' | tr -s ' \t' '\n\n')
: >"$tmp/named"
while IFS='	' read -r id c; do
	case "$c" in
	"make "*)
		step=${c#make }
		printf '%s\n' "$steps" | grep -qxF "$step" || bad "$id: $c: no such step in the Makefile"
		;;
	tests/test_*.sh) [ -f "$root/$c" ] || bad "$id: $c: no such shell test" ;;
	vectors/*) [ -e "$root/$c" ] || bad "$id: $c: no such vector" ;;
	*:Test*)
		dir=${c%%:*} name=${c#*:} top=${c#*:}
		top=${top%%/*}
		if ! grep -qE "^func $top\(t \*testing\.T\)" "$root/$dir"/*_test.go 2>/dev/null; then
			bad "$id: $c: no func $top in $dir/*_test.go"
			continue
		fi
		file=$(grep -lE "^func $top\(t \*testing\.T\)" "$root/$dir"/*_test.go | head -n 1)
		mod=$dir
		while [ "$mod" != . ] && [ ! -f "$root/$mod/go.mod" ]; do mod=$(dirname "$mod"); done
		rel=$(printf './%s' "${dir#"$mod"}" | sed 's|^\./*|./|')
		printf '%s\t%s\t%s\t%s\t%s\n' "$mod" "$rel" "$name" "$c" "${file#"$root"/}" >>"$tmp/named"
		;;
	*) bad "$id: $c: not a Go test, a shell test, a vector or a step of make" ;;
	esac
done <"$tmp/checks"
sort -u "$tmp/named" -o "$tmp/named"

# The faults, checked: each names a Go test of its row, its text is in its file exactly once, and each
# row that checks anything has one. They are listed in $tmp/faults, one a line: the fault's number in
# $faults, its row, its file, its check and the file of its Go test, separated by tabs.
printf '%s\n' "$faults" | awk -F'\t' '{ print NR "\t" $0 }' | while IFS='	' read -r n id file old new c; do
	awk -F'\t' -v i="$id" -v c="$c" '$1 == i && $2 == c { f = 1 } END { exit !f }' "$tmp/checks" ||
		bad "$id: the fault in $file names $c, which its row does not name"
	case "$c" in *:Test*) ;; *) bad "$id: the fault in $file names $c, not a Go test" ;; esac
	# The texts reach awk through its environment, which, unlike -v, takes no backslash for an escape.
	old=$old awk 'index($0, ENVIRON["old"]) { n++ } END { exit n != 1 }' "$root/$file" 2>/dev/null ||
		bad "$id: the fault's text is not in $file exactly once"
	tf=$(awk -F'\t' -v c="$c" '$4 == c { print $5; exit }' "$tmp/named")
	printf '%s\t%s\t%s\t%s\t%s\n' "$n" "$id" "$file" "$c" "${tf:--}" >>"$tmp/faults"
done
while IFS='	' read -r id _ _ verdict; do
	case "$verdict" in "not checked: "*) continue ;; esac
	printf '%s\n' "$faults" | cut -f1 | grep -qx "$id" || bad "$id: no fault is planted for its checks"
done <"$tmp/rows"
[ -f "$tmp/failed" ] && refuse

# The faults to plant, in $tmp/chosen, chosen as the top of this file says; $all says why when it is
# all of them.
total=$(wc -l <"$tmp/faults" | tr -d ' ')
here() { git -C "$root" "$@" 2>/dev/null; }
all=
if [ "${PLACKET_PROPERTY_CHECKS:-}" = all ]; then
	all="PLACKET_PROPERTY_CHECKS=all is set"
elif [ "$(here rev-parse --show-toplevel)" != "$(cd "$root" && pwd -P)" ] ||
	! here rev-parse -q --verify refs/remotes/origin/main >/dev/null; then
	all="there is no origin/main to compare with"
elif here merge-base --is-ancestor HEAD refs/remotes/origin/main; then
	all="HEAD is on origin/main"
elif ! base=$(here merge-base HEAD refs/remotes/origin/main); then
	all="HEAD has no merge base with origin/main"
elif ! here diff --no-renames --name-only "$base" -- >"$tmp/changed"; then
	all="the change against the merge base with origin/main cannot be read"
else
	for f in tests/test_property_checks.sh docs/security/property-checks.md docs/security/threat-model.md; do
		grep -qxF "$f" "$tmp/changed" && { all="the change touches $f"; break; }
	done
fi
if [ -n "$all" ]; then
	cp "$tmp/faults" "$tmp/chosen"
	say "planting all $total faults: $all"
elif [ -s "$tmp/changed" ] &&
	awk -F'\t' 'NR == FNR { ch[$0] = 1; next } ($3 in ch) || ($5 in ch)' "$tmp/changed" "$tmp/faults" >"$tmp/chosen" &&
	[ -s "$tmp/chosen" ]; then
	say "planting $(wc -l <"$tmp/chosen" | tr -d ' ') of $total faults: each in a file the change touches, or naming a Go test in one"
else
	: >"$tmp/chosen"
	say "planting none of $total faults: the change touches no file of a fault or of the Go test it names, nor this test, the property checks or the threat model"
fi
if [ "${PLACKET_PROPERTY_CHECKS_LIST:-}" = 1 ]; then
	cut -f2- "$tmp/chosen"
	exit 0
fi
[ -s "$tmp/chosen" ] || { say ok; exit 0; }

# run <tree> <module> <package dir> <pattern> <out>: the Go tests the pattern matches, in their module,
# at a lower priority, so that the tests of make ci that run beside them keep within their timeout.
run() { (cd "$1/$2" && nice -n 10 go test -count=1 -json -run "$4" "$3") >"$5" 2>&1 </dev/null; }

# pattern <name>: the pattern of go test -run that matches the test or subtest named, and no other.
pattern() { printf '%s' "$1" | sed -e 's/[]$^.*()+?{}|\\[]/\\&/g' -e 's|/|$/^|g' -e 's/^/^/' -e 's/$/$/'; }

# verdict <out> <module path> <package dir> <name>: pass, fail, or none when the test did not end.
verdict() {
	_sub=${3#./}
	jq -R -r --arg p "$2${_sub:+/$_sub}" --arg n "$4" 'fromjson? | select(.Package == $p and .Test == $n)
		| select(.Action == "pass" or .Action == "fail") | .Action' "$1" 2>/dev/null | tail -n 1
}

# The Go tests to run alone: those the chosen faults name, or every one a row names when all are
# planted.
if [ -n "$all" ]; then
	cp "$tmp/named" "$tmp/torun"
else
	awk -F'\t' 'NR == FNR { c[$4] = 1; next } ($4 in c)' "$tmp/chosen" "$tmp/named" >"$tmp/torun"
fi

# Each of them passes alone, in the repository.
for mod in $(cut -f1 "$tmp/torun" | sort -u); do
	path=$(cd "$root/$mod" && go list -m) || { bad "$mod: go list -m failed"; continue; }
	awk -F'\t' -v m="$mod" '$1 == m { print $2 }' "$tmp/torun" | sort -u | while read -r rel; do
		# The tests of the package in one run; each subtest in a run of its own.
		names=$(awk -F'\t' -v m="$mod" -v r="$rel" '$1 == m && $2 == r && $3 !~ /\// { print $3 }' "$tmp/torun" | paste -sd'|' -)
		[ -n "$names" ] && run "$root" "$mod" "$rel" "^($names)\$" "$tmp/clean.json"
		awk -F'\t' -v m="$mod" -v r="$rel" '$1 == m && $2 == r' "$tmp/torun" | while IFS='	' read -r _ _ name c _; do
			out=$tmp/clean.json
			case "$name" in */*) out=$tmp/sub.json; run "$root" "$mod" "$rel" "$(pattern "$name")" "$out" ;; esac
			if [ "$(verdict "$out" "$path" "$rel" "$name")" = pass ]; then
				echo ok >>"$tmp/passed"
			else
				bad "$c: does not pass"
				grep -v '^{' "$out" | tail -n 5 | sed 's/^/    /'
			fi
		done
	done
done
count=0
[ -f "$tmp/passed" ] && count=$(wc -l <"$tmp/passed" | tr -d ' ')
say "$count of $(wc -l <"$tmp/torun" | tr -d ' ') Go tests named pass"
[ -f "$tmp/failed" ] && refuse

# jobs: how many faults are planted side by side: CI_JOBS, as make ci takes it, or else the host's
# processor count, and at least 2.
jobs=${CI_JOBS:-}
case $jobs in
'' | *[!0-9]* | 0)
	jobs=$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)
	[ "$jobs" -ge 2 ] 2>/dev/null || jobs=2
	;;
esac

# copy <dir>: a copy of the repository without .git, made afresh at <dir>.
copy() {
	rm -rf "$1" && mkdir -p "$1" || return 1
	for f in "$root"/* "$root"/.[!.]*; do
		[ -e "$f" ] || continue
		[ "${f##*/}" = .git ] && continue
		cp -R "$f" "$1/" || return 1
	done
}

# plant <number> <slot> <row> <file> <check>: the fault of that number in $faults, planted
# in a copy of its own made at the slot's place, and its Go test run alone there. A slot's place is
# the same for each fault it takes, so that Go's build cache serves the packages the fault leaves as
# they are.
plant() {
	tree=$tmp/slot.$2 out=$tmp/res/$1.json id=$3 file=$4 c=$5
	line=$(printf '%s\n' "$faults" | sed -n "$1p")
	old=$(printf '%s\n' "$line" | cut -f3) new=$(printf '%s\n' "$line" | cut -f4)
	copy "$tree" || { bad "$id: the repository could not be copied for the fault in $file"; return; }
	old=$old new=$new awk 'BEGIN { old = ENVIRON["old"]; new = ENVIRON["new"] }
		{ i = index($0, old); if (i) $0 = substr($0, 1, i - 1) new substr($0, i + length(old)); print }' \
		"$root/$file" >"$tree/$file"
	named=$(awk -F'\t' -v c="$c" '$4 == c { print; exit }' "$tmp/named")
	mod=$(printf '%s' "$named" | cut -f1) rel=$(printf '%s' "$named" | cut -f2) name=${c#*:}
	path=$(cd "$root/$mod" && go list -m)
	run "$tree" "$mod" "$rel" "$(pattern "$name")" "$out"
	case "$(verdict "$out" "$path" "$rel" "$name")" in
	fail) say "ok   $id: $c fails with a fault in $file"; echo ok >>"$tmp/planted" ;;
	pass) bad "$id: $c passes with a fault in $file, so it does not check that fault" ;;
	*)
		bad "$id: $c did not run with a fault in $file; a fault must build"
		grep -v '^{' "$out" | head -n 5 | sed 's/^/    /'
		jq -R -r 'fromjson? | select(.Action == "build-output") | .Output' "$out" 2>/dev/null | head -n 5 | sed 's/^/    /'
		;;
	esac
}

# Each chosen fault, planted in a copy of its own, makes its Go test fail. The faults go side by side,
# $jobs at a time: a queue on descriptor 9 holds the free slots, a fault takes one before it starts
# and gives it back when it ends, and each fault's lines are printed in the list's order once every
# fault has ended.
mkdir "$tmp/res"
mkfifo "$tmp/slots"
exec 9<>"$tmp/slots"
s=0
while [ "$s" -lt "$jobs" ]; do s=$((s + 1)); echo "$s" >&9; done
while IFS='	' read -r n id file c _; do
	read -r slot <&9
	{ plant "$n" "$slot" "$id" "$file" "$c" >"$tmp/res/$n.out" 2>&1 9>&-; echo "$slot" >&9; } &
done <"$tmp/chosen"
wait
exec 9>&-
while IFS='	' read -r n _; do cat "$tmp/res/$n.out"; done <"$tmp/chosen"
planted=0
[ -f "$tmp/planted" ] && planted=$(wc -l <"$tmp/planted" | tr -d ' ')
say "$planted of $(wc -l <"$tmp/chosen" | tr -d ' ') faults planted, each failing its check"
[ -f "$tmp/failed" ] && refuse
say ok
