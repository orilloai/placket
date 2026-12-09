// Command receipts writes the vectors of the receipts group: sections 7, 8 and 9 of the protocol,
// receipts and their chains, verifying receipts and reconciling kept records. Every code, index,
// verdict and list is written here by hand from the text; the generator builds and signs the
// receipts with the Go standard library alone (vectors/README.md).
//
// It imports no package of the core.
package main

import (
	"strconv"
	"strings"

	"github.com/orilloai/placket/vectors/signatures/kit"
)

var (
	askAndLog = kit.AskAndLog().Build()
	compose   = kit.Compose().Build()
	accord    = kit.HashOf(askAndLog)
	card      = kit.HashOf(askAndLog["card"])
)

func at(n int) string {
	return "2026-11-12T10:" + string(rune('0'+n/10)) + string(rune('0'+n%10)) + ":00Z"
}

func note(id string) kit.Obj {
	return kit.Message(id, accord, kit.Applier, kit.TextPart("note", kit.Salt("receipts "+id, 32), "The note "+id+"."))
}

// A journal writes receipts one after another as a mediator would, each chained in its pair.
type journal struct {
	s     *kit.Scene
	n     int
	asked map[string]bool
}

func newJournal(set kit.Obj) *journal {
	return &journal{s: kit.NewScene(set, kit.Mediator), asked: map[string]bool{}}
}

// answered is the decider of every answer's receipt the journals write: one answer call's typed hash
// (receipt-11). These vectors are verifier inputs; no call is checked against it.
var answered = kit.Obj{"answer": kit.HashOf("receipts: an answer call")}

// byOf is the decider a receipt of the journal names, as receipt-11 pairs it with the receipt: the
// mediator's for a timeout or an undeliverable, an answer's for any other resolution receipt and for
// a crossing receipt that echoes an asked envelope after it was asked, a release, and the terms' for
// any other crossing receipt.
func (j *journal) byOf(kind string, e envelope, verdict, reason string) any {
	switch {
	case reason == "timeout":
		return kit.ByDeadline
	case reason == "undeliverable":
		return kit.ByUndeliverable
	case kind == "resolution":
		return answered
	case verdict == "escalate":
		j.asked[e.key()] = true
		return kit.ByTerms
	case j.asked[e.key()]:
		return answered
	}
	return kit.ByTerms
}

// envelope is an echoed envelope.
type envelope struct {
	sender kit.Key
	seq    int64
	hash   string
}

// key names an envelope by its sender, seq and hash.
func (e envelope) key() string {
	return e.sender.Ref + " " + strconv.FormatInt(e.seq, 10) + " " + e.hash
}

func env(sender kit.Key, seq int64, label string) envelope {
	return envelope{sender, seq, kit.HashOf("receipts message " + label)}
}

// subject is a receipt's subject.
type subject struct{ name, digest string }

func part(name, label string) subject {
	return subject{name, kit.Sum([]byte("receipts part " + label))}
}

func (j *journal) write(kind string, from, to kit.Key, sub subject, e envelope, verdict, reason string) kit.Obj {
	r, _ := j.s.Write(kind, from, to, sub.name, sub.digest, at(j.n), e.sender, e.seq, e.hash, verdict, reason, j.byOf(kind, e, verdict, reason))
	j.n++
	return r
}

func (j *journal) crossing(from, to kit.Key, sub subject, e envelope, verdict, reason string) kit.Obj {
	return j.write("crossing", from, to, sub, e, verdict, reason)
}

func (j *journal) resolution(from, to kit.Key, sub subject, e envelope, verdict, reason string) kit.Obj {
	return j.write("resolution", from, to, sub, e, verdict, reason)
}

func list(rs ...kit.Obj) []any {
	out := make([]any, len(rs))
	for i, r := range rs {
		out[i] = kit.Obj{"receipt": r}
	}
	return out
}

func verify(name, tests string, receipts []any, expect kit.Obj) kit.Vector {
	return kit.Vector{Name: "receipts/" + name, Tests: tests, Operation: "verify", Members: kit.Obj{
		"mediatorKeys": kit.Mediator.Record(), "receipts": receipts, "expect": expect,
	}}
}

func failsAt(code string, i int) kit.Obj { return kit.Obj{"code": code, "index": i} }

// notAReference is the mediator's key record with its actor the word mediator, which names no actor:
// row 0 refuses it (signing-5). Both the mediator's keys sign the record as it is, so that its actor
// is all that is refused.
func notAReference() kit.Obj {
	r := kit.Obj{"actor": "mediator", "ml-dsa-87": kit.HexOf(kit.Mediator.MLPublic())}
	m := kit.PAE(kit.TypeKeys, kit.Canon(r))
	r["sig"] = kit.Obj{"ed25519": kit.HexOf(kit.Mediator.Sign(m)), "ml-dsa-87": kit.HexOf(kit.Mediator.MLSign(m))}
	return r
}

// versionOne writes a receipt as a mediator of protocol 0.1 wrote it: its statement without
// algorithms, under the predicate type of 0.1, signed once by the Ed25519 key (receipt-12).
func versionOne(r kit.Obj) kit.Obj {
	st := decode(r)
	st["predicateType"] = kit.Root + "receipt/0.1"
	delete(st["predicate"].(kit.Obj), "algorithms")
	b := kit.Canon(st)
	return kit.Obj{"payloadType": kit.PayloadType, "payload": kit.B64(b),
		"signatures": []any{kit.Obj{"keyid": kit.Mediator.Ref, "sig": kit.B64(kit.Mediator.Sign(kit.PAE(kit.PayloadType, b)))}}}
}

func verified(n int) kit.Obj { return kit.Obj{"verified": n} }

// resign replaces a receipt's statement and signs it again with the mediator's key.
func resign(r kit.Obj, change func(st kit.Obj)) kit.Obj {
	st := decode(r)
	change(st)
	out, _ := kit.Receipt(kit.Canon(st), kit.Mediator)
	return out
}

// decode reads a receipt's statement into objects.
func decode(r kit.Obj) kit.Obj { return kit.Parse(kit.StatementOf(r)).(kit.Obj) }

func predicate(st kit.Obj) kit.Obj { return st["predicate"].(kit.Obj) }

func idOf(r kit.Obj) string { return kit.Hash(kit.StatementOf(r)) }

func main() {
	var vs []kit.Vector

	// Scenarios: the chains a mediator writes.
	{
		s := kit.NewScene(askAndLog, kit.Mediator, kit.Proposer, kit.Applier, kit.Decider)
		for i := 1; i <= 3; i++ {
			s.Give(at(i), kit.Proposer, int64(i), note("note-"+string(rune('0'+i))), kit.Applier, "pass", "ok")
		}
		vs = append(vs, s.Vector("receipts/three-gives-are-echoed",
			"crossing-5, receipt-5: three gives are echoed by seq and hash; the first of the pair has seq 1 and no prev, each later one the one before as prev", askAndLog))
	}
	{
		s := kit.NewScene(askAndLog, kit.Mediator, kit.Proposer, kit.Applier, kit.Decider)
		s.Give(at(0), kit.Proposer, 1, note("note-1"), kit.Applier, "pass", "ok")
		back := kit.Message("back-1", accord, kit.Proposer, kit.TextPart("note", kit.Salt("receipts back", 32), "Back."))
		s.Give(at(1), kit.Applier, 1, back, kit.Proposer, "block", "no-match")
		proposal := kit.Message("decider-proposal", accord, kit.Applier, kit.TextPart("proposal", kit.Salt("receipts decider", 32), "A proposal."))
		s.Give(at(2), kit.Decider, 1, proposal, kit.Applier, "block", "no-match")
		s.Give(at(3), kit.Proposer, 2, note("note-2"), kit.Applier, "pass", "ok")
		vs = append(vs, s.Vector("receipts/each-pair-its-own-chain",
			"receipt-2, receipt-5: a blocked give names the attempted part; each ordered pair has its own chain, so the proposer's second note has seq 2", askAndLog))
	}

	// Verifying: section 8 row by row.
	j := newJournal(askAndLog)
	a := j.crossing(kit.Proposer, kit.Applier, part("note", "a"), env(kit.Proposer, 1, "a"), "pass", "ok")
	b := j.crossing(kit.Proposer, kit.Applier, part("note", "b"), env(kit.Proposer, 2, "b"), "pass", "ok")
	c := j.crossing(kit.Proposer, kit.Applier, part("note", "c"), env(kit.Proposer, 3, "c"), "pass", "ok")

	edited := kit.Copy(b).(kit.Obj)
	est := decode(b)
	predicate(est)["verdict"], predicate(est)["reason"] = "block", "no-match"
	edited["payload"] = kit.B64(kit.Canon(est))

	otherKey := kit.Copy(b).(kit.Obj)
	otherKey["signatures"].([]any)[0].(kit.Obj)["sig"] = kit.B64(kit.OtherMediator.Sign(kit.PAE(kit.PayloadType, kit.StatementOf(b))))

	namesOther := resign(a, func(st kit.Obj) { predicate(st)["mediator"] = kit.OtherMediator.Ref })

	badType := kit.Copy(c).(kit.Obj)
	badType["payloadType"] = "application/json"

	vs = append(vs,
		verify("a-chain-verifies", "receipt-6: three receipts of one pair verify", list(a, b, c), verified(3)),
		verify("an-empty-list-verifies", "receipt-6: an empty list verifies", []any{}, verified(0)),
		verify("a-list-cut-short-verifies", "receipt-6: a list cut short after any receipt still verifies", list(a, b), verified(2)),
		verify("an-edited-receipt", "receipt-6: a second receipt whose payload was replaced by its statement with the verdict changed fails signature at 1",
			list(a, edited, c), failsAt("signature", 1)),
		verify("signed-again-by-another-key", "receipt-6: a receipt signed again by another key fails signature", list(a, otherKey), failsAt("signature", 1)),
		verify("a-receipt-that-names-another-mediator", "receipt-6: a receipt signed by the given key that names another mediator fails mediator at 0",
			list(namesOther), failsAt("mediator", 0)),
		verify("a-removed-middle-receipt", "receipt-6: three receipts of one pair with the second removed fail chain at 1", list(a, c), failsAt("chain", 1)),
		verify("the-first-failure-of-the-first-failing-receipt", "receipt-6, section 8: a bad payloadType at 2 comes before bytes that are not JSON at 3",
			append(list(a, b, badType), kit.Obj{"receiptHex": kit.HexOf([]byte("not json"))}), failsAt("payload-type", 2)),
		kit.Vector{Name: "receipts/a-mediator-that-is-not-a-reference", Tests: "receipt-6, section 8 row 0: a key record whose actor, mediator, is not a reference does not read, and no receipt is read",
			Operation: "verify", Members: kit.Obj{"mediatorKeys": notAReference(), "receipts": append(list(a), kit.Obj{"receiptHex": "00"}), "expect": kit.Obj{"code": "reference"}}},
		verify("a-receipt-of-version-0-1", "receipt-12: a receipt of protocol 0.1, its one Ed25519 signature and its predicate type .../receipt/0.1, fails version before its signatures are read",
			list(versionOne(a)), failsAt("version", 0)),
	)

	// Row 1 to row 3, one defect each.
	edTwice := kit.Copy(a).(kit.Obj)
	edTwice["signatures"] = append(edTwice["signatures"].([]any), kit.Copy(edTwice["signatures"].([]any)[0]))
	extra := kit.Copy(a).(kit.Obj)
	extra["note"] = "extra"
	keyid := kit.Copy(a).(kit.Obj)
	keyid["signatures"].([]any)[0].(kit.Obj)["keyid"] = kit.OtherMediator.Ref
	short := kit.Copy(a).(kit.Obj)
	short["signatures"].([]any)[0].(kit.Obj)["sig"] = kit.B64(kit.FromB64(short["signatures"].([]any)[0].(kit.Obj)["sig"].(string))[:63])
	notB64 := kit.Copy(a).(kit.Obj)
	notB64["payload"] = "!" + notB64["payload"].(string)[1:]
	// Signed as it is, so that its bytes are all that is refused.
	dupPayload, _ := kit.Receipt([]byte(`{"a":1,"a":2}`), kit.Mediator)
	dupText := strings.Replace(string(kit.Canon(a)), `"payloadType":`, `"payloadType":"x","payloadType":`, 1)
	vs = append(vs,
		verify("receipt-bytes-not-canonical", "section 8 row 1: receipt bytes with a repeated name are not-canonical", []any{kit.Obj{"receiptText": dupText}}, failsAt("not-canonical", 0)),
		verify("payload-bytes-not-canonical", "section 8 row 1: a payload whose bytes repeat a name is not-canonical", list(dupPayload), failsAt("not-canonical", 0)),
		verify("payload-not-in-base64", "section 8 row 3: a payload that is not standard base64 fails signature", list(notB64), failsAt("signature", 0)),
		verify("an-ed25519-signature-twice", "section 8 row 3: a third signature entry that repeats the Ed25519 one fails signature", list(edTwice), failsAt("signature", 0)),
		verify("a-member-the-receipt-does-not-list", "section 8 row 3: a member beside the three fails signature", list(extra), failsAt("signature", 0)),
		verify("a-keyid-of-another-mediator", "section 8 row 3: a keyid other than the given mediator's fails signature", list(keyid), failsAt("signature", 0)),
		verify("a-signature-of-63-bytes", "section 8 row 3: a sig that is not 64 bytes fails signature", list(short), failsAt("signature", 0)),
	)

	// Row 1: a payload the canonical form accepts but would write otherwise, signed by the mediator
	// over exactly those bytes, is not-canonical (receipt-1); an envelope written another way around
	// a canonical payload is read as the receipt it is.
	bSt, aSt := kit.StatementOf(b), kit.StatementOf(a)
	typeMember := `"_type":` + string(kit.Canon(kit.StatementType))
	if !strings.HasPrefix(string(bSt), "{"+typeMember+",") {
		panic("receipts: the statement does not open with _type")
	}
	signedOver := func(payload string) kit.Obj {
		r, _ := kit.Receipt([]byte(payload), kit.Mediator)
		return r
	}
	replaceOnce := func(s, old, new string) string {
		if strings.Count(s, old) != 1 {
			panic("receipts: " + old + " is not in the statement once")
		}
		return strings.Replace(s, old, new, 1)
	}
	spacedPayload := signedOver("{ " + string(bSt[1:]))
	reordered := signedOver("{" + string(bSt[len(typeMember)+2:len(bSt)-1]) + "," + typeMember + "}")
	seqFraction := signedOver(replaceOnce(string(aSt), `"seq":1,"to":`, `"seq":1.0,"to":`))
	sigs := string(kit.Canon(a["signatures"]))
	reencoded := `{ "signatures": ` + sigs + `, "payloadType": ` + string(kit.Canon(kit.PayloadType)) + `, "payload": ` + string(kit.Canon(a["payload"])) + " }"
	vs = append(vs,
		verify("a-payload-with-a-space-added", "receipt-1, section 8 row 1: a payload of its statement with one space after the opening brace, signed by the mediator over those bytes, is not-canonical at its index",
			list(a, spacedPayload), failsAt("not-canonical", 1)),
		verify("a-payload-with-its-members-reordered", "receipt-1, section 8 row 1: a payload of its statement with _type written last, signed by the mediator over those bytes, is not-canonical at its index",
			list(a, reordered), failsAt("not-canonical", 1)),
		verify("a-payload-with-seq-written-1-0", "receipt-1, section 8 row 1: a payload of its statement with the predicate's seq written 1.0, signed by the mediator over those bytes, is not-canonical",
			list(seqFraction), failsAt("not-canonical", 0)),
		verify("an-envelope-written-another-way", "receipt-1, section 8 row 1: a receipt whose envelope is written with its members in another order and with spaces, its payload untouched, verifies, and the next receipt's prev still names it",
			[]any{kit.Obj{"receiptText": reencoded}, kit.Obj{"receipt": b}}, verified(2)),
	)

	// Row 4: the statement and the predicate (receipt-1 to receipt-4, receipt-9, receipt-10).
	maybeBlock := resign(a, func(st kit.Obj) { predicate(st)["verdict"], predicate(st)["reason"] = "block", "maybe" })
	okBlock := resign(a, func(st kit.Obj) { predicate(st)["verdict"], predicate(st)["reason"] = "block", "ok" })
	declined := resign(a, func(st kit.Obj) { predicate(st)["verdict"], predicate(st)["reason"] = "block", "declined" })
	result := resign(a, func(st kit.Obj) { predicate(st)["result"] = "pass" })
	otherSender := resign(a, func(st kit.Obj) { predicate(st)["envelope"].(kit.Obj)["sender"] = kit.Decider.Ref })
	wrongType := resign(a, func(st kit.Obj) { st["_type"] = "https://in-toto.io/Statement/v0.1" })
	oldDomain := resign(a, func(st kit.Obj) { st["predicateType"] = "https://placket.dev/receipt/0.1" })
	twoSubjects := resign(a, func(st kit.Obj) { st["subject"] = append(st["subject"].([]any), kit.Copy(st["subject"].([]any)[0])) })
	leap := resign(a, func(st kit.Obj) { predicate(st)["at"] = "2026-11-12T23:59:60Z" })
	escalateResolution := resign(a, func(st kit.Obj) {
		predicate(st)["kind"], predicate(st)["verdict"], predicate(st)["reason"] = "resolution", "escalate", "maybe"
	})
	checkReason := resign(a, func(st kit.Obj) { predicate(st)["verdict"], predicate(st)["reason"] = "block", "check:forbidden" })
	judgeReason := resign(a, func(st kit.Obj) {
		predicate(st)["verdict"], predicate(st)["reason"], predicate(st)["by"] = "block", "judge:jev", kit.ByJudge("jev")
	})
	otherJudge := resign(a, func(st kit.Obj) {
		predicate(st)["verdict"], predicate(st)["reason"], predicate(st)["by"] = "block", "judge:jev", kit.ByJudge("other")
	})
	judgeByTerms := resign(a, func(st kit.Obj) { predicate(st)["verdict"], predicate(st)["reason"] = "block", "judge:jev" })
	noBy := resign(a, func(st kit.Obj) { delete(predicate(st), "by") })
	scored := resign(a, func(st kit.Obj) { predicate(st)["by"] = kit.Obj{"judge": "jev", "score": 9} })
	mediatorOnACrossing := resign(a, func(st kit.Obj) { predicate(st)["by"] = kit.ByDeadline })
	vs = append(vs,
		verify("a-block-with-reason-maybe", "receipt-4: a crossing predicate with verdict block and reason maybe is accepted", list(maybeBlock), verified(1)),
		verify("a-block-with-reason-ok", "receipt-4: a crossing predicate with verdict block and reason ok is refused", list(okBlock), failsAt("statement-type", 0)),
		verify("a-resolution-reason-on-a-crossing-receipt", "receipt-4: a crossing predicate with reason declined is refused", list(declined), failsAt("statement-type", 0)),
		verify("a-retired-check-reason", "receipt-4: check:<name> is no reason of this version, and a block with it fails statement-type", list(checkReason), failsAt("statement-type", 0)),
		verify("a-judge-reason", "receipt-4, receipt-11: a crossing block with reason judge:jev and by the judge jev verifies", list(judgeReason), verified(1)),
		verify("a-judge-reason-naming-another-judge", "receipt-11: a block with reason judge:jev whose by names the judge other fails statement-type", list(otherJudge), failsAt("statement-type", 0)),
		verify("a-judge-reason-by-the-terms", "receipt-11: a block with reason judge:jev whose by is the terms fails statement-type", list(judgeByTerms), failsAt("statement-type", 0)),
		verify("a-predicate-with-no-by", "receipt-3, receipt-11: a predicate with no by fails statement-type", list(noBy), failsAt("statement-type", 0)),
		verify("a-by-with-a-score", "receipt-11: a by holding a score beside the judge's name fails statement-type", list(scored), failsAt("statement-type", 0)),
		verify("the-mediator-on-a-crossing-receipt", "receipt-11: a crossing receipt whose by is the mediator fails statement-type", list(mediatorOnACrossing), failsAt("statement-type", 0)),
		verify("an-escalate-resolution", "receipt-4: a resolution receipt's verdict is pass or block, never escalate", list(escalateResolution), failsAt("statement-type", 0)),
		verify("an-unlisted-predicate-member", "receipt-9: a predicate with a member result is refused", list(result), failsAt("statement-type", 0)),
		verify("a-gives-receipt-echoes-another-members-envelope", "receipt-6: a crossing receipt from the proposer whose envelope's sender is the decider fails statement-type at 0",
			list(otherSender), failsAt("statement-type", 0)),
		verify("a-statement-of-another-type", "receipt-1: a statement whose _type is not in-toto's Statement v1 fails statement-type", list(wrongType), failsAt("statement-type", 0)),
		verify("a-receipt-under-the-old-domain", "receipt-1: a receipt signed by the mediator whose predicateType is the receipt's on another host fails statement-type",
			list(oldDomain), failsAt("statement-type", 0)),
		verify("two-subjects", "receipt-2: a subject list of two entries fails statement-type", list(twoSubjects), failsAt("statement-type", 0)),
		verify("a-time-with-second-60", "receipt-10: an at with second 60 fails statement-type", list(leap), failsAt("statement-type", 0)),
	)

	// Judgment receipts (receipt-4, receipt-11, receipt-13): a judge's call, by the judge.
	judgment := func(verdict, reason string, by any) kit.Obj {
		return resign(a, func(st kit.Obj) {
			predicate(st)["kind"], predicate(st)["verdict"], predicate(st)["reason"], predicate(st)["by"] = "judgment", verdict, reason, by
		})
	}
	judgmentOtherSender := resign(judgment("none", "advise", kit.ByJudge("jev")), func(st kit.Obj) {
		predicate(st)["envelope"].(kit.Obj)["sender"] = kit.Decider.Ref
	})
	vs = append(vs,
		verify("a-judgment-receipt", "receipt-4, receipt-11, receipt-13: a judgment receipt, none, advise, by the judge jev, verifies", list(judgment("none", "advise", kit.ByJudge("jev"))), verified(1)),
		verify("a-judgment-receipt-with-reason-ok", "receipt-4: a judgment receipt with reason ok fails statement-type: its reason is decide or advise", list(judgment("pass", "ok", kit.ByJudge("jev"))), failsAt("statement-type", 0)),
		verify("a-judgment-receipt-that-escalates", "receipt-4: a judgment receipt with verdict escalate fails statement-type", list(judgment("escalate", "decide", kit.ByJudge("jev"))), failsAt("statement-type", 0)),
		verify("a-judgment-receipt-by-the-terms", "receipt-11, receipt-13: a judgment receipt whose by is the terms fails statement-type", list(judgment("pass", "decide", kit.ByTerms)), failsAt("statement-type", 0)),
		verify("a-crossing-receipt-with-verdict-none", "receipt-4: the verdict none is a judgment receipt's only, and a crossing receipt with it fails statement-type", list(resign(a, func(st kit.Obj) { predicate(st)["verdict"] = "none" })), failsAt("statement-type", 0)),
		verify("a-crossing-receipt-with-reason-decide", "receipt-4: the reason decide is a judgment receipt's only, and a crossing pass with it fails statement-type", list(resign(a, func(st kit.Obj) { predicate(st)["reason"] = "decide" })), failsAt("statement-type", 0)),
		verify("a-judgment-receipt-of-another-members-envelope", "receipt-3, receipt-13: a judgment receipt from the proposer whose envelope's sender is the decider fails statement-type", list(judgmentOtherSender), failsAt("statement-type", 0)),
	)
	{
		// An advise judge's receipt after an ask, with the ask's envelope, belongs to no question, so
		// the decline after it is the question's closing (receipt-6, receipt-13).
		k := newJournal(askAndLog)
		qe := env(kit.Proposer, 1, "advised")
		asked := part("proposal", "advised")
		ask := k.crossing(kit.Proposer, kit.Applier, asked, qe, "escalate", "maybe")
		advice, _ := k.s.Write("judgment", kit.Proposer, kit.Applier, asked.name, asked.digest, at(0), kit.Proposer, qe.seq, qe.hash, "block", "advise", kit.ByJudge("jev"))
		decline := k.resolution(kit.Decider, kit.Proposer, asked, qe, "block", "declined")
		vs = append(vs, verify("an-advise-receipt-between-an-ask-and-its-closing", "receipt-6, receipt-13: an advise judge's receipt that carries the ask's envelope, between the ask and its decline, belongs to no question, and the list verifies", list(ask, advice, decline), verified(3)))
	}

	// Row 6: chains.
	firstWithPrev := resign(a, func(st kit.Obj) { predicate(st)["prev"] = idOf(c) })
	startsAt2 := resign(a, func(st kit.Obj) { predicate(st)["seq"] = 2; predicate(st)["prev"] = idOf(c) })
	wrongPrev := resign(b, func(st kit.Obj) { predicate(st)["prev"] = idOf(c) })
	vs = append(vs,
		verify("a-first-receipt-with-a-prev", "receipt-5: the first receipt of a pair with a prev fails chain", list(firstWithPrev), failsAt("chain", 0)),
		verify("a-first-receipt-at-seq-2", "receipt-5: the first receipt of a pair at seq 2 fails chain", list(startsAt2), failsAt("chain", 0)),
		verify("a-prev-that-is-not-the-one-before", "receipt-5: a second receipt whose prev is not the first's id fails chain at 1", list(a, wrongPrev), failsAt("chain", 1)),
	)

	// Row 7: questions and releases (receipt-6's rule).
	asked := part("proposal", "asked")
	qenv := env(kit.Proposer, 4, "asked")
	ask := func(j *journal) kit.Obj {
		return j.crossing(kit.Proposer, kit.Applier, asked, qenv, "escalate", "maybe")
	}
	answer := part("answer", "answer")
	version := part("changed-version", "version")
	{
		j := newJournal(askAndLog)
		q := ask(j)
		rel := j.crossing(kit.Proposer, kit.Applier, asked, qenv, "pass", "ok")
		vs = append(vs, verify("a-release-with-no-answer-before-it", "receipt-6: an ask followed by a release that echoes its envelope, with no resolution, fails release at 1",
			list(q, rel), failsAt("release", 1)))
	}
	{
		j := newJournal(askAndLog)
		q1 := ask(j)
		q2 := ask(j)
		dec := j.resolution(kit.Decider, kit.Proposer, asked, qenv, "block", "declined")
		vs = append(vs, verify("a-second-ask-with-an-earlier-questions-envelope",
			"receipt-6: a second ask echoing an earlier question's envelope opens its own question, and the decline closes it", list(q1, q2, dec), verified(3)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ans := j.resolution(kit.Decider, kit.Proposer, answer, qenv, "pass", "ok")
		rel := j.crossing(kit.Proposer, kit.Applier, asked, qenv, "pass", "ok")
		extraRel := j.crossing(kit.Proposer, kit.Applier, asked, qenv, "pass", "ok")
		vs = append(vs,
			verify("an-accept-and-its-release", "receipt-6: an ask, an accepted answer to the asker, and the release from the asker to the receiver verify",
				list(q, ans, rel), verified(3)),
			verify("a-second-release", "receipt-6: a second release of one question fails release", list(q, ans, rel, extraRel), failsAt("release", 3)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ans := j.resolution(kit.Decider, kit.Proposer, answer, qenv, "pass", "ok")
		rel := j.crossing(kit.Proposer, kit.Applier, asked, qenv, "block", "no-match")
		vs = append(vs, verify("a-blocked-release", "receipt-6: a release with verdict block is a blocked release and verifies", list(q, ans, rel), verified(3)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ans := j.resolution(kit.Decider, kit.Proposer, answer, qenv, "pass", "ok")
		rel := resign(j.crossing(kit.Proposer, kit.Applier, asked, qenv, "pass", "ok"), func(st kit.Obj) {
			predicate(st)["by"] = kit.Obj{"answer": kit.HashOf("receipts: another answer call")}
		})
		vs = append(vs, verify("a-release-of-another-answer", "receipt-6, receipt-11: a release whose by names another answer than its closing's fails release", list(q, ans, rel), failsAt("release", 2)))
		give := newJournal(askAndLog).crossing(kit.Proposer, kit.Applier, part("note", "answered"), env(kit.Proposer, 9, "answered"), "pass", "ok")
		answeredGive := resign(give, func(st kit.Obj) { predicate(st)["by"] = answered })
		vs = append(vs, verify("an-answer-on-a-give", "receipt-6, receipt-11: a crossing receipt an answer decided that is no question's release fails release", list(answeredGive), failsAt("release", 0)))
		timeout := resign(j.resolution(kit.Decider, kit.Proposer, asked, qenv, "block", "timeout"), func(st kit.Obj) { predicate(st)["by"] = kit.ByTerms })
		vs = append(vs, verify("a-timeout-by-the-terms", "receipt-11: a timeout whose by is the terms fails statement-type", list(q, timeout), failsAt("statement-type", 1)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ch := j.resolution(kit.Decider, kit.Proposer, version, qenv, "pass", "ok")
		rel := j.resolution(kit.Decider, kit.Applier, version, qenv, "pass", "ok")
		vs = append(vs, verify("a-change-and-its-release", "receipt-6: an ask, a change to the asker and its release from the answerer to the receiver under one digest verify",
			list(q, ch, rel), verified(3)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ch := j.resolution(kit.Decider, kit.Proposer, version, qenv, "pass", "ok")
		rel := j.resolution(kit.Decider, kit.Applier, part("changed-version", "another"), qenv, "pass", "ok")
		vs = append(vs, verify("a-change-released-under-another-digest", "receipt-6: a change's release must name the version the answer named", list(q, ch, rel), failsAt("release", 2)))
	}
	{
		j := newJournal(askAndLog)
		q := j.crossing(kit.Proposer, kit.Decider, asked, qenv, "escalate", "maybe")
		ch := j.resolution(kit.Decider, kit.Proposer, version, qenv, "pass", "ok")
		rel := j.resolution(kit.Decider, kit.Decider, version, qenv, "pass", "ok")
		vs = append(vs, verify("a-change-released-to-its-answerer", "receipt-6, maybe-10: a change releases nothing when the receiver is the answerer", list(q, ch, rel), failsAt("release", 2)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		dec := j.resolution(kit.Decider, kit.Proposer, asked, qenv, "block", "declined")
		rel := j.crossing(kit.Proposer, kit.Applier, asked, qenv, "pass", "ok")
		vs = append(vs,
			verify("a-decline-closes-a-question", "receipt-6: a decline addressed to the asker naming the asked part closes its question", list(q, dec), verified(2)),
			verify("a-release-after-a-decline", "receipt-6: a release after a closing that is not an answer fails release", list(q, dec, rel), failsAt("release", 2)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		dec := j.resolution(kit.Decider, kit.Proposer, part("proposal", "other"), qenv, "block", "declined")
		vs = append(vs, verify("a-decline-of-another-part", "receipt-6: a decline whose subject is not the asked part fails release", list(q, dec), failsAt("release", 1)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ans := j.resolution(kit.Decider, kit.Applier, answer, qenv, "pass", "ok")
		vs = append(vs, verify("a-closing-addressed-to-the-receiver", "receipt-6: a question's first receipt must be a resolution addressed to the asker", list(q, ans), failsAt("release", 1)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ans := j.resolution(kit.Decider, kit.Proposer, answer, qenv, "pass", "ok")
		other := j.crossing(kit.Proposer, kit.Applier, part("note", "between"), env(kit.Proposer, 5, "between"), "pass", "ok")
		rel := j.crossing(kit.Proposer, kit.Applier, asked, qenv, "pass", "ok")
		vs = append(vs, verify("a-release-not-right-after-its-answer", "receipt-6: a release that does not follow its answer at once fails release",
			list(q, ans, other, rel), failsAt("release", 3)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ans := j.resolution(kit.Decider, kit.Proposer, answer, qenv, "block", "no-match")
		rel := j.crossing(kit.Proposer, kit.Applier, asked, qenv, "pass", "ok")
		vs = append(vs, verify("a-release-after-a-blocked-answer", "receipt-6: an answer that was blocked releases nothing", list(q, ans, rel), failsAt("release", 2)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ans := j.resolution(kit.Decider, kit.Proposer, answer, qenv, "pass", "ok")
		rel := j.resolution(kit.Decider, kit.Applier, answer, qenv, "pass", "ok")
		vs = append(vs, verify("an-accepts-release-of-the-wrong-form", "receipt-6: an accept's release is a crossing receipt from the asker, not a resolution",
			list(q, ans, rel), failsAt("release", 2)))
	}
	{
		j := newJournal(askAndLog)
		res := j.resolution(kit.Decider, kit.Proposer, asked, qenv, "block", "declined")
		vs = append(vs, verify("a-resolution-that-belongs-to-no-question", "receipt-6: a resolution receipt that belongs to no question fails release", list(res), failsAt("release", 0)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		cl := j.resolution(kit.Decider, kit.Proposer, part("note", "wrong-name"), qenv, "pass", "ok")
		vs = append(vs, verify("a-closing-of-the-wrong-subject", "receipt-6: an answer's subject name is answer or changed-version", list(q, cl), failsAt("release", 1)))
	}
	{
		j := newJournal(askAndLog)
		q := ask(j)
		ans := j.resolution(kit.Decider, kit.Proposer, answer, qenv, "pass", "ok")
		dup := kit.Obj{"receiptText": strings.Replace(string(kit.Canon(ans)), `"payloadType":`, `"payloadType":"x","payloadType":`, 1)}
		vs = append(vs, verify("a-release-failure-before-a-later-row", "section 8: every row of one receipt runs before the next, so a release failure at 1 comes before bytes refused at 2",
			append(list(q, j.crossing(kit.Proposer, kit.Applier, asked, qenv, "pass", "ok")), dup), failsAt("release", 1)))
	}

	vs = append(vs, reconcile()...)
	// The receipts that close a question (section 6), as they chain and echo.
	{
		// In the ask-and-log Accord the decider is every question's first answerer, and a proposal's
		// deadline is its give's time plus 3600 seconds.
		proposal := func(id string) kit.Obj {
			return kit.Message(id, accord, kit.Applier, kit.TextPart("proposal", kit.Salt("receipts "+id, 32), "The proposal "+id+"."))
		}
		s := kit.NewScene(askAndLog, kit.Mediator, kit.Proposer, kit.Applier, kit.Decider)
		for i := 1; i <= 3; i++ {
			s.Give(at(i), kit.Proposer, int64(i), note("echo-"+string(rune('0'+i))), kit.Applier, "pass", "ok")
		}
		q := s.Give(at(4), kit.Proposer, 4, proposal("echo-4"), kit.Applier, "escalate", "maybe")
		decider := kit.Decider
		s.Close(at(5), q, "declined", &decider, kit.Decider)
		vs = append(vs, s.Vector("receipts/a-resolution-echoes-the-questions-envelope",
			"crossing-5: a question asked with envelope seq 4 and its decline: the decline's receipt echoes the question's envelope, the proposer as sender, seq 4 and the proposal's message hash", askAndLog))

		s = kit.NewScene(askAndLog, kit.Mediator, kit.Proposer, kit.Applier, kit.Decider)
		q = s.Give(at(0), kit.Proposer, 1, proposal("chain-1"), kit.Applier, "escalate", "maybe")
		s.Resolve(kit.Answer{At: at(1), Question: q, Action: "accepted", Text: "accepted", Salt: kit.Salt("receipts answer chain-1", 32),
			By: kit.Decider, Verdict: kit.Verdict{Verdict: "pass", Reason: "ok"}})
		vs = append(vs, s.Vector("receipts/the-answers-own-chain",
			"receipt-5: the accept of an asked proposal is the first receipt from the decider to the proposer, so its seq is 1 and it has no prev", askAndLog))

		s = kit.NewScene(askAndLog, kit.Mediator, kit.Proposer, kit.Applier, kit.Decider)
		s.FoundedAt = "2026-11-02T08:00:00Z"
		q = s.Give("2026-11-02T08:00:01Z", kit.Proposer, 1, proposal("timeout-1"), kit.Applier, "escalate", "maybe")
		s.Tick("2026-11-02T09:00:05Z", kit.Timeout{Question: q, Deadline: "2026-11-02T09:00:01Z", From: kit.Decider})
		vs = append(vs, s.Vector("receipts/a-timeouts-time",
			"receipt-10: a question with deadline 2026-11-02T09:00:01Z, closed when time is passed to 09:00:05, has a timeout receipt whose at is the deadline", askAndLog))
	}
	kit.Main("receipts", vs)
}

func reconcileVector(name, tests string, presented []any, kept kit.Obj, expect kit.Obj, acc, crd string) kit.Vector {
	return kit.Vector{Name: "receipts/" + name, Tests: tests, Operation: "reconcile", Members: kit.Obj{
		"mediatorKeys": kit.Mediator.Record(), "accord": acc, "card": crd,
		"parties":  kit.Obj{"proposer": kit.Proposer.Ref, "applier": kit.Applier.Ref, "decider": kit.Decider.Ref},
		"receipts": presented, "kept": kept, "expect": expect,
	}}
}

func keptOf(envs []any, delivered ...kit.Obj) kit.Obj {
	if envs == nil {
		envs = []any{}
	}
	return kit.Obj{"envelopes": envs, "delivered": list(delivered...)}
}

func kenv(seq int64, hash string) kit.Obj { return kit.Obj{"seq": seq, "hash": hash} }

func lists(removed, unrecorded, missing []any) kit.Obj {
	for _, l := range []*[]any{&removed, &unrecorded, &missing} {
		if *l == nil {
			*l = []any{}
		}
	}
	return kit.Obj{"removed": removed, "unrecorded": unrecorded, "missing": missing}
}

func item(actor, id string) kit.Obj { return kit.Obj{"actor": actor, "receiptId": id} }

func reconcile() []kit.Vector {
	var vs []kit.Vector
	j := newJournal(askAndLog)
	e1, e2 := env(kit.Proposer, 1, "r1"), env(kit.Proposer, 2, "r2")
	r1 := j.crossing(kit.Proposer, kit.Applier, part("note", "r1"), e1, "pass", "ok")
	r2 := j.crossing(kit.Proposer, kit.Applier, part("note", "r2"), e2, "pass", "ok")

	vs = append(vs,
		reconcileVector("a-removed-last-receipt", "receipt-7: a journal whose last pass to the applier was removed verifies, and the applier's kept receipt is removed",
			list(r1), kit.Obj{"applier": keptOf(nil, r1, r2)}, lists([]any{item("applier", idOf(r2))}, nil, nil), accord, card),
		reconcileVector("an-unfetched-delivery", "receipt-7: a pass to the applier it has not fetched is unrecorded for the applier",
			list(r1, r2), kit.Obj{"applier": keptOf(nil, r1)}, lists(nil, []any{item("applier", idOf(r2))}, nil), accord, card),
		reconcileVector("a-submission-with-no-receipt", "receipt-7: kept envelopes at seq 1 and twice at seq 2 against a journal echoing only seq 1 list seq 2 as missing, once",
			list(r1), kit.Obj{"proposer": keptOf([]any{kenv(1, e1.hash), kenv(2, e2.hash), kenv(2, e2.hash)})},
			lists(nil, nil, []any{kit.Obj{"actor": "proposer", "seq": 2}}), accord, card),
		reconcileVector("an-echo-matches-seq-and-hash", "receipt-7: a kept envelope whose seq is echoed with another hash is missing",
			list(r1, r2), kit.Obj{"proposer": keptOf([]any{kenv(1, e2.hash), kenv(2, e2.hash)})},
			lists(nil, nil, []any{kit.Obj{"actor": "proposer", "seq": 1}}), accord, card),
		reconcileVector("everything-matches", "receipt-7: records that match the journal list nothing",
			list(r1, r2), kit.Obj{"proposer": keptOf([]any{kenv(1, e1.hash), kenv(2, e2.hash)}), "applier": keptOf(nil, r1, r2)},
			lists(nil, nil, nil), accord, card),
	)

	// A pass to the applier from another Accord under the same mediator.
	other := newJournal(compose)
	foreign := other.crossing(kit.Proposer, kit.Applier, part("brief", "foreign"), env(kit.Proposer, 1, "foreign"), "pass", "ok")
	blocked := newJournal(askAndLog).crossing(kit.Proposer, kit.Applier, part("tests", "blocked"), env(kit.Proposer, 1, "blocked"), "block", "no-match")
	vs = append(vs,
		reconcileVector("a-kept-receipt-from-another-accord", "receipt-7: a kept pass to the applier from another Accord fails kept, naming the applier and its index",
			list(r1), kit.Obj{"applier": keptOf(nil, r1, foreign)}, kit.Obj{"code": "kept", "actor": "applier", "index": 1}, accord, card),
		reconcileVector("a-kept-receipt-to-another-party", "section 9 row 3: a kept receipt addressed to another party fails kept",
			list(r1), kit.Obj{"proposer": keptOf(nil, r1)}, kit.Obj{"code": "kept", "actor": "proposer", "index": 0}, accord, card),
		reconcileVector("a-kept-receipt-that-blocked", "section 9 row 3: a kept receipt whose verdict is not pass fails kept",
			list(r1), kit.Obj{"applier": keptOf(nil, blocked)}, kit.Obj{"code": "kept", "actor": "applier", "index": 0}, accord, card),
		reconcileVector("a-presented-receipt-from-another-accord", "section 9 row 2: a presented receipt of another Accord fails presented at its index",
			list(foreign), kit.Obj{"applier": keptOf(nil)}, kit.Obj{"code": "presented", "index": 0}, accord, card),
		reconcileVector("a-presented-list-that-fails", "section 9 row 1: a presented list that fails a row of section 8 fails with that row's code and index",
			list(r2), kit.Obj{"applier": keptOf(nil)}, kit.Obj{"code": "chain", "index": 0}, accord, card),
		// Two rows of section 9 failing at once: the earlier decides. A presented list that fails a row
		// of section 8 comes before a presented receipt of another Accord and before a kept receipt that
		// fails, and a presented receipt of another Accord before a kept receipt that fails.
		reconcileVector("a-failing-list-and-another-accord", "section 9 rows 1 and 2: a list whose second receipt breaks its chain and whose first is of another Accord fails chain at 1",
			list(foreign, r2), kit.Obj{"applier": keptOf(nil)}, kit.Obj{"code": "chain", "index": 1}, accord, card),
		reconcileVector("a-failing-list-and-a-failing-kept-receipt", "section 9 rows 1 and 3: a list that fails chain comes before a kept receipt that blocked",
			list(r2), kit.Obj{"applier": keptOf(nil, blocked)}, kit.Obj{"code": "chain", "index": 0}, accord, card),
		reconcileVector("another-accord-and-a-failing-kept-receipt", "section 9 rows 2 and 3: a presented receipt of another Accord comes before a kept receipt that blocked",
			list(foreign), kit.Obj{"applier": keptOf(nil, blocked)}, kit.Obj{"code": "presented", "index": 0}, accord, card),
		// Parties are read in actor-reference order: the proposer's reference sorts before the
		// applier's, though its name sorts after.
		reconcileVector("kept-receipts-that-fail-for-two-parties", "section 9 row 3: when two parties' kept receipts fail, the party first in actor-reference order is named",
			list(r1), kit.Obj{"applier": keptOf(nil, blocked), "proposer": keptOf(nil, r1)}, kit.Obj{"code": "kept", "actor": "proposer", "index": 0}, accord, card),
		kit.Vector{Name: "receipts/a-reconciling-mediator-that-is-not-a-reference", Tests: "section 9 row 1: a mediator that is not a reference fails reference",
			Operation: "reconcile", Members: kit.Obj{
				"mediatorKeys": notAReference(), "accord": accord, "card": card, "parties": kit.Obj{"applier": kit.Applier.Ref},
				"receipts": list(r1), "kept": kit.Obj{"applier": keptOf(nil)}, "expect": kit.Obj{"code": "reference"},
			}},
	)

	// A judged give whose crossing receipt was cut: jev's judgment receipt, a pass, carries the give's
	// envelope but echoes none, so the give is missing; it queued nothing, so it is not unrecorded
	// (receipt-7, receipt-13, crossing-5).
	{
		k := newJournal(askAndLog)
		je := env(kit.Proposer, 1, "judged")
		sub := part("note", "judged")
		passed, _ := k.s.Write("judgment", kit.Proposer, kit.Applier, sub.name, sub.digest, at(0), kit.Proposer, je.seq, je.hash, "pass", "decide", kit.ByJudge("jev"))
		vs = append(vs, reconcileVector("a-judgment-receipt-is-no-echo",
			"receipt-7, receipt-13, crossing-5: a journal of a judge's pass, its give's receipt cut, leaves the give missing for the proposer and nothing unrecorded for the applier",
			list(passed), kit.Obj{"proposer": keptOf([]any{kenv(1, je.hash)}), "applier": keptOf(nil)},
			lists(nil, nil, []any{kit.Obj{"actor": "proposer", "seq": 1}}), accord, card))
		// The same pass, kept by the applier as a delivery it fetched: a judgment receipt is the receipt
		// of no delivery, so it fails kept.
		vs = append(vs, reconcileVector("a-kept-judgment-receipt",
			"section 9 row 3, receipt-13: a judgment receipt that says pass to the applier, kept as a delivery, fails kept",
			list(passed), kit.Obj{"applier": keptOf(nil, passed)}, kit.Obj{"code": "kept", "actor": "applier", "index": 0}, accord, card))
	}

	// A change released to the applier: the release receipt is addressed to the applier and echoes the
	// proposer's envelope, so it counts as an echo for the proposer only.
	q := newJournal(askAndLog)
	qe := env(kit.Proposer, 1, "question")
	asked := part("proposal", "question")
	version := part("changed-version", "question-version")
	ask := q.crossing(kit.Proposer, kit.Applier, asked, qe, "escalate", "maybe")
	change := q.resolution(kit.Decider, kit.Proposer, version, qe, "pass", "ok")
	release := q.resolution(kit.Decider, kit.Applier, version, qe, "pass", "ok")
	vs = append(vs, reconcileVector("a-release-counts-as-an-echo-for-the-asker-only",
		"maybe-10, receipt-7: a change's release to the applier echoes the proposer's envelope and counts for the proposer only, never the applier",
		list(ask, change, release),
		kit.Obj{
			"proposer": keptOf([]any{kenv(1, qe.hash)}, change),
			"applier":  keptOf([]any{kenv(1, qe.hash)}, release),
		},
		lists(nil, nil, []any{kit.Obj{"actor": "applier", "seq": 1}}), accord, card))
	// The same question, with the decider, who answered and released it, keeping the question's
	// envelope too: the change and its release are both from the decider, and neither counts as an
	// echo for it. Missing lists parties in actor-reference order: the decider's reference sorts
	// before the applier's.
	vs = append(vs, reconcileVector("a-resolution-counts-as-an-echo-for-the-asker-only",
		"receipt-7, crossing-5: a change and its release, both from the decider, echo the proposer's envelope and count for the proposer only, never for the decider that answered or the applier",
		list(ask, change, release),
		kit.Obj{
			"proposer": keptOf([]any{kenv(1, qe.hash)}, change),
			"applier":  keptOf([]any{kenv(1, qe.hash)}, release),
			"decider":  keptOf([]any{kenv(1, qe.hash)}),
		},
		lists(nil, nil, []any{kit.Obj{"actor": "decider", "seq": 1}, kit.Obj{"actor": "applier", "seq": 1}}), accord, card))
	return vs
}
