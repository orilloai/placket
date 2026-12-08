package export

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/mediator"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/signing"
)

// joinKey is the key of a name, from a seed of its own.
func joinKey(t *testing.T, name string) signing.Key {
	t.Helper()
	seed := sha256.Sum256([]byte("placket export join: key " + name))
	k, err := signing.NewKey(seed[:])
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// joinPair is the mediator's pair of a name: the Ed25519 key joinKey makes, and an ML-DSA-87 key from
// a seed of its own (signing-5).
func joinPair(t *testing.T, name string) signing.Pair {
	t.Helper()
	seed := sha256.Sum256([]byte("placket export join: ml-dsa-87 key " + name))
	return pairOf(t, joinKey(t, name), seed[:])
}

// pairOf is the pair of the Ed25519 key ed and the ML-DSA-87 key whose seed is mlSeed.
func pairOf(t *testing.T, ed signing.Key, mlSeed []byte) signing.Pair {
	t.Helper()
	ml, err := signing.NewMLDSAKey(mlSeed)
	if err != nil {
		t.Fatal(err)
	}
	p, err := signing.NewPair(ed, ml)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// recordOf is the key record of a pair, under which the log verifies its receipts (signing-5).
func recordOf(t *testing.T, p signing.Pair) []byte {
	t.Helper()
	r, err := p.Record()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// joinHash is the typed hash of the JSON string s.
func joinHash(s string) string { h, _ := canonical.TypedHash([]byte(`"` + s + `"`)); return h }

// A given part: the message's canonical bytes, its salt and its text.
type givenPart struct {
	message []byte
	salt    []byte
	text    string
}

// givePart writes the canonical bytes of a message of one text part of kind, with topic and to in
// its crossing metadata, under a salt made from id.
func givePart(t *testing.T, id, to, kind, topic, text string) givenPart {
	t.Helper()
	salt := bytes.Repeat([]byte(id[len(id)-1:]), mediator.SaltBytes)
	m := map[string]any{"messageId": id, "role": mediator.RoleUser, "extensions": []any{mediator.Extension},
		"metadata": map[string]any{mediator.Extension: map[string]any{"accord": joinHash("accord"), "to": to, "topic": topic}},
		"parts": []any{map[string]any{"text": text, "metadata": map[string]any{mediator.Extension: map[string]any{
			"kind": kind, "salt": hex.EncodeToString(salt)}}}}}
	b, _ := json.Marshal(m)
	c, err := canonical.Form(b)
	if err != nil {
		t.Fatal(err)
	}
	return givenPart{message: c, salt: salt, text: text}
}

// passReceipt is the mediator's pass receipt of a given part, from from to to at seq of their pair,
// under the Accord and card named by accord and card.
func passReceipt(t *testing.T, med signing.Pair, p givenPart, kind, from, to string, seq int64, prev, accord, card string) []byte {
	t.Helper()
	h, _ := canonical.TypedHash(p.message)
	r, _, err := receipts.Build(receipts.Subject{Name: kind, Digest: receipts.Digest(p.salt, []byte(p.text))}, receipts.Predicate{
		Accord: joinHash(accord), Card: joinHash(card), Kind: receipts.KindCrossing, From: from, To: to, Seq: seq, Prev: prev,
		At: "2026-11-12T09:00:00Z", Envelope: receipts.Envelope{Sender: from, Seq: seq, Hash: h},
		Verdict: "pass", Reason: "ok", By: receipts.By{Decider: receipts.ByTerms}}, med)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func receiptID(t *testing.T, r []byte) string {
	t.Helper()
	st, err := receipts.Decode(r)
	if err != nil {
		t.Fatal(err)
	}
	return st.ID
}

// keptGiven is the kept line of a part its giver kept: the message and the receipt.
func keptGiven(t *testing.T, message, receipt []byte) []byte {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"message": base64.StdEncoding.EncodeToString(message), "receipt": json.RawMessage(receipt)})
	c, err := canonical.Form(b)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// keptFetched is the kept line of a part its receiver fetched, as its delivery holds it.
func keptFetched(t *testing.T, receipt []byte, kind string, salt []byte, text string) []byte {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"kind": kind, "messageId": "m-1", "receipt": json.RawMessage(receipt),
		"receiptId": receiptID(t, receipt), "salt": hex.EncodeToString(salt), "text": text})
	c, err := canonical.Form(b)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// TestAKeptPartIsJoinedByWhatItsReceiptSigned logs one pass with one kept line at a time. A part its
// giver kept fills the row only when its message's typed hash is the receipt's envelope hash, and a
// part its receiver fetched only when its salt and body make the receipt's digest and its kind is
// the subject's name. A kept line that claims the receipt and is not covered by it, or that claims a
// receipt the journal does not hold, fills no cell, and the log names the receipt it claims (section
// 12, log-2).
func TestAKeptPartIsJoinedByWhatItsReceiptSigned(t *testing.T) {
	t.Parallel()
	med := joinPair(t, "mediator")
	from, to := joinKey(t, "giver").Reference(), joinKey(t, "receiver").Reference()
	given := givePart(t, "n-1", to, "note", "ops", "The note.")
	r := passReceipt(t, med, given, "note", from, to, 1, "", "accord", "card")
	id := receiptID(t, r)
	edited := givePart(t, "n-1", to, "note", "ops", "The other note.")
	other := passReceipt(t, med, given, "note", from, to, 2, id, "accord", "card")
	left := func(of string) []string {
		return []string{"a kept part of receipt " + of + " is covered by no receipt; left out"}
	}
	cases := []struct {
		name        string
		line        []byte
		topic, text string
		notes       []string
	}{
		{"the given message", keptGiven(t, given.message, r), "ops", "The note.", nil},
		{"an edited message", keptGiven(t, edited.message, r), "", "", left(id)},
		{"the fetched part", keptFetched(t, r, "note", given.salt, "The note."), "", "The note.", nil},
		{"a fetched part with another text", keptFetched(t, r, "note", given.salt, "The other note."), "", "", left(id)},
		{"a fetched part of another kind", keptFetched(t, r, "draft", given.salt, "The note."), "", "", left(id)},
		{"a receipt the journal does not hold", keptFetched(t, other, "note", given.salt, "The note."), "", "", left(receiptID(t, other))},
	}
	for _, c := range cases {
		var notes []string
		l, err := BuildAll(recordOf(t, med), [][]byte{r}, [][]byte{c.line}, nil, func(s string) { notes = append(notes, s) })
		if err != nil || len(l.Rows) != 1 {
			t.Fatalf("%s: %d rows, %v", c.name, len(l.Rows), err)
		}
		want := Row{Kind: "note", Receipts: []string{id}, At: "2026-11-12T09:00:00Z", From: from, To: to, Word: "pass",
			Reason: "ok", Topic: c.topic, Text: c.text}
		if !reflect.DeepEqual(l.Rows[0], want) {
			t.Fatalf("%s: the row is %+v, want %+v", c.name, l.Rows[0], want)
		}
		if !reflect.DeepEqual(notes, c.notes) {
			t.Fatalf("%s: notes %q, want %q", c.name, notes, c.notes)
		}
	}
}

// TestALogOfTwoAccordsOrTwoCardsHasNoRow builds the log of two receipts that each verify, the second
// of another Accord, then of another card: no row is made, and the error names the second receipt
// (section 12).
func TestALogOfTwoAccordsOrTwoCardsHasNoRow(t *testing.T) {
	t.Parallel()
	med := joinPair(t, "mediator")
	from, to := joinKey(t, "giver").Reference(), joinKey(t, "receiver").Reference()
	p := givePart(t, "n-1", to, "note", "", "The note.")
	r := passReceipt(t, med, p, "note", from, to, 1, "", "accord", "card")
	for _, c := range []struct {
		accord, card string
		want         Error
	}{
		{"another accord", "card", Error{Code: CodeAccord, Index: 1}},
		{"accord", "another card", Error{Code: CodeCard, Index: 1}},
	} {
		second := passReceipt(t, med, p, "note", from, to, 2, receiptID(t, r), c.accord, c.card)
		l, err := BuildAll(recordOf(t, med), [][]byte{r, second}, nil, nil, func(string) {})
		e, ok := err.(*Error)
		if !ok || *e != c.want || !reflect.DeepEqual(l, Log{}) {
			t.Fatalf("%s, %s: got %+v, %v, want %+v", c.accord, c.card, l, err, c.want)
		}
	}
}

// TestALogOfAnotherKeysReceiptsHasNoRow builds the log, under the mediator's key record, of a receipt
// another key signed and names in its keyid: it does not verify, so no row is made (section 12).
func TestALogOfAnotherKeysReceiptsHasNoRow(t *testing.T) {
	t.Parallel()
	med, forger := joinPair(t, "mediator"), joinPair(t, "forger")
	from, to := joinKey(t, "giver").Reference(), joinKey(t, "receiver").Reference()
	p := givePart(t, "n-1", to, "note", "ops", "The note.")
	r := passReceipt(t, forger, p, "note", from, to, 1, "", "accord", "card")
	l, err := BuildAll(recordOf(t, med), [][]byte{r}, [][]byte{keptGiven(t, p.message, r)}, nil, func(string) {})
	e, ok := err.(*Error)
	if want := (Error{Code: CodeVerify, Core: "signature", Index: 0}); !ok || *e != want || !reflect.DeepEqual(l, Log{}) {
		t.Fatalf("got %+v, %v, want %+v", l, err, want)
	}
}

// TestAJudgmentReceiptCoversNoKeptPart logs a give a judge said pass to, and its pass: the judgment
// receipt carries the give's envelope and subject, yet a kept part that names it is left out, since
// a judgment receipt let nothing cross, while the same part kept under the pass fills its row
// (section 12, receipt-13).
func TestAJudgmentReceiptCoversNoKeptPart(t *testing.T) {
	t.Parallel()
	med := joinPair(t, "mediator")
	from, to := joinKey(t, "giver").Reference(), joinKey(t, "receiver").Reference()
	given := givePart(t, "n-1", to, "note", "ops", "The note.")
	h, _ := canonical.TypedHash(given.message)
	judged, _, err := receipts.Build(receipts.Subject{Name: "note", Digest: receipts.Digest(given.salt, []byte(given.text))}, receipts.Predicate{
		Accord: joinHash("accord"), Card: joinHash("card"), Kind: receipts.KindJudgment, From: from, To: to, Seq: 1,
		At: "2026-11-12T09:00:00Z", Envelope: receipts.Envelope{Sender: from, Seq: 1, Hash: h},
		Verdict: "pass", Reason: "decide", By: receipts.By{Decider: receipts.ByJudge, Judge: "jev"}}, med)
	if err != nil {
		t.Fatal(err)
	}
	jid := receiptID(t, judged)
	pass := passReceipt(t, med, given, "note", from, to, 2, jid, "accord", "card")
	pid := receiptID(t, pass)
	for _, c := range []struct {
		name        string
		line        []byte
		topic, text string
		notes       []string
	}{
		{"given under the pass", keptGiven(t, given.message, pass), "ops", "The note.", nil},
		{"given under the judgment", keptGiven(t, given.message, judged), "", "", []string{"a kept part of receipt " + jid + " is covered by no receipt; left out"}},
		{"fetched under the judgment", keptFetched(t, judged, "note", given.salt, "The note."), "", "", []string{"a kept part of receipt " + jid + " is covered by no receipt; left out"}},
	} {
		var notes []string
		l, err := BuildAll(recordOf(t, med), [][]byte{judged, pass}, [][]byte{c.line}, nil, func(s string) { notes = append(notes, s) })
		if err != nil || len(l.Rows) != 1 {
			t.Fatalf("%s: %d rows, %v", c.name, len(l.Rows), err)
		}
		want := Row{Kind: "note", Receipts: []string{pid}, At: "2026-11-12T09:00:00Z", From: from, To: to, Word: "pass",
			Reason: "ok", Topic: c.topic, Text: c.text}
		if !reflect.DeepEqual(l.Rows[0], want) {
			t.Fatalf("%s: the row is %+v, want %+v", c.name, l.Rows[0], want)
		}
		if !reflect.DeepEqual(notes, c.notes) {
			t.Fatalf("%s: notes %q, want %q", c.name, notes, c.notes)
		}
	}
}
