package journal_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/journal"
	"github.com/orilloai/placket/core/mediator"
	"github.com/orilloai/placket/core/receipts"
	"github.com/orilloai/placket/core/signing"
)

func jerr(err error) *journal.Error {
	var e *journal.Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}

var (
	accord = "sha256:" + strings.Repeat("a", 64)
	card   = "sha256:" + strings.Repeat("c", 64)
	id     = "sha256:" + strings.Repeat("e", 64)
	// The mediator's pair, its reference and its key record, which the accord file holds (signing-5).
	mediatorPair = pairOf("mediator")
	med          = mediatorPair.Reference()
	keys         = recordOf(mediatorPair)
)

// pairOf is the pair of name: the vectors' Ed25519 key of name, and an ML-DSA-87 key of a seed of
// its own.
func pairOf(name string) signing.Pair {
	seed := sha256.Sum256([]byte("placket vectors: key " + name))
	ed, err := signing.NewKey(seed[:])
	if err != nil {
		panic(err)
	}
	mlSeed := sha256.Sum256([]byte("placket journal: ml-dsa-87 key " + name))
	ml, err := signing.NewMLDSAKey(mlSeed[:])
	if err != nil {
		panic(err)
	}
	p, err := signing.NewPair(ed, ml)
	if err != nil {
		panic(err)
	}
	return p
}

// recordOf is the key record of a pair.
func recordOf(p signing.Pair) []byte {
	r, err := p.Record()
	if err != nil {
		panic(err)
	}
	return r
}

// TestASecondWindowIsLocked opens a journal twice: the second is journal-locked, and once the first
// closes the journal opens again.
func TestASecondWindowIsLocked(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "j")
	a, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := journal.Open(dir, &bytes.Buffer{}); jerr(err) == nil || jerr(err).Code != journal.CodeLocked || err.Error() != "journal: journal-locked: accord" {
		t.Fatalf("got %v", err)
	}
	_ = a.Close()
	b, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	_ = b.Close()
	fi, _ := os.Stat(dir)
	if fi.Mode().Perm() != 0o700 {
		t.Fatalf("mode %v", fi.Mode().Perm())
	}
}

// TestAFoundingWithAnUnreadableKeyRecordWritesNothing founds a journal with key records the accord
// file could not hold: each is journal for the accord file, leaves the accord file empty and no
// receipts.jsonl, so the journal reads as one no window founded, and a founding with the mediator's
// key record then passes and reads back.
func TestAFoundingWithAnUnreadableKeyRecordWritesNothing(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "j")
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	for _, bad := range []string{`{"actor":`, `not json`, `["a"]`, `"a"`, ``} {
		if err := j.Found(accord, card, med, []byte(bad), "2026-11-12T09:00:00Z"); jerr(err) == nil || jerr(err).Code != journal.CodeJournal || jerr(err).File != journal.FileAccord {
			t.Fatalf("a founding with keys %q: %v, want journal for the accord file", bad, err)
		}
		if b, err := os.ReadFile(filepath.Join(dir, journal.FileAccord)); err != nil || len(b) != 0 {
			t.Fatalf("keys %q: the accord file holds %q, %v", bad, b, err)
		}
		if _, err := os.Stat(filepath.Join(dir, journal.FileReceipts)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("keys %q: receipts.jsonl was made: %v", bad, err)
		}
		if r, err := j.Read(); err != nil || !r.Empty {
			t.Fatalf("keys %q: the journal reads %+v, %v", bad, r, err)
		}
	}
	if err := j.Found(accord, card, med, keys, "2026-11-12T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if r, err := j.Read(); err != nil || r.Empty || !bytes.Equal(r.Keys, keys) {
		t.Fatalf("the journal founded after: %+v, %v", r, err)
	}
}

// TestAJournalRoundTrips founds a journal, writes an ask, its receipt and a held delivery, and reads
// back what was written; an empty journal is Empty.
func TestAJournalRoundTrips(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "j")
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	r, err := j.Read()
	if err != nil || !r.Empty {
		t.Fatalf("a new journal: %+v, %v", r, err)
	}
	if err := j.Found(accord, card, med, keys, "2026-11-12T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, journal.FileAccord))
	if string(b) != `{"accord":"`+accord+`","card":"`+card+`","foundedAt":"2026-11-12T09:00:00Z","keys":`+string(keys)+`,"mediator":"`+med+`"}`+"\n" {
		t.Fatalf("accord holds %q", b)
	}
	if err := j.AddQuestion(mediator.Open{Question: id, Deadline: "2026-11-12T10:00:00Z", Roles: []string{"decider"}}); err != nil {
		t.Fatal(err)
	}
	q, _ := os.ReadFile(filepath.Join(dir, journal.FileQuestions))
	if string(q) != `{"deadline":"2026-11-12T10:00:00Z","question":"`+id+`","roles":["decider"]}`+"\n" {
		t.Fatalf("questions.jsonl holds %q", q)
	}
	call := `{"accord":"` + accord + `","action":"declined","from":"` + med + `","question":"` + id + `","sig":"` + strings.Repeat("ab", 64) + `"}`
	delivery := []byte(`{"answer":` + call + `,"kind":"note","receiptId":"` + id + `","text":"a"}`)
	if err := j.PutHeld(med, delivery); err != nil {
		t.Fatal(err)
	}
	if err := j.PutHeld(med, delivery); jerr(err) == nil {
		t.Fatal("a second held file for one receipt was written")
	}
	h, _ := os.ReadFile(filepath.Join(dir, journal.DirHeld, strings.Repeat("e", 64)))
	if string(h) != `{"delivery":`+string(delivery)+`,"to":"`+med+`"}` {
		t.Fatalf("the held file holds %q", h)
	}
	to, d, rid, ok := journal.ParseHeld(h)
	if !ok || to != med || !bytes.Equal(d, delivery) || rid != id {
		t.Fatalf("the held file holds %q", h)
	}
	if err := j.TakeHeld(id); err != nil {
		t.Fatalf("take: %v", err)
	}
	if err := j.AddAnswer([]byte(call)); err != nil {
		t.Fatal(err)
	}
	if err := j.AddAnswer([]byte(" " + call)); jerr(err) == nil {
		t.Fatal("a call not in canonical form was written")
	}
	a, _ := os.ReadFile(filepath.Join(dir, journal.FileAnswers))
	if string(a) != call+"\n" {
		t.Fatalf("answers.jsonl holds %q", a)
	}
	calls, err := journal.ReadAnswers(dir, &bytes.Buffer{})
	if err != nil || len(calls) != 1 || string(calls[0]) != call {
		t.Fatalf("ReadAnswers: %q, %v", calls, err)
	}
	if calls, err := journal.ReadAnswers(t.TempDir(), &bytes.Buffer{}); err != nil || calls == nil || len(calls) != 0 {
		t.Fatalf("ReadAnswers of no answers.jsonl: %q, %v", calls, err)
	}
	if _, err := os.Stat(filepath.Join(dir, journal.DirHeld, strings.Repeat("e", 64))); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a taken held file is still there")
	}
}

// TestReadRepairsWhatWasNeverWritten reads a journal whose receipts.jsonl and questions.jsonl each
// end in a line with no line feed: both are removed, each with one line on stderr, and nothing
// else is touched.
func TestReadRepairsWhatWasNeverWritten(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "j")
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Found(accord, card, med, keys, "2026-11-12T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	_ = j.Close()
	if err := os.WriteFile(filepath.Join(dir, journal.FileReceipts), []byte(`{"payload":"x"`), 0o600); err != nil {
		t.Fatal(err)
	}
	line := `{"deadline":"2026-11-12T10:00:00Z","question":"` + id + `","roles":["decider"]}`
	if err := os.WriteFile(filepath.Join(dir, journal.FileQuestions), []byte(line+"\n"+line[:20]), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	j, err = journal.Open(dir, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	r, err := j.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Receipts) != 0 || r.Accord != accord || r.FoundedAt != "2026-11-12T09:00:00Z" {
		t.Fatalf("got %+v", r)
	}
	want := "journal: receipts.jsonl line 1 had no line feed and was never answered; removed\n" +
		"journal: questions.jsonl line 2 had no line feed and was never answered; removed\n" +
		"journal: questions.jsonl line 1 names a question no receipt holds; it never crossed, and is left out\n"
	if stderr.String() != want {
		t.Fatalf("stderr: %q", stderr.String())
	}
	rb, _ := os.ReadFile(filepath.Join(dir, journal.FileReceipts))
	qb, _ := os.ReadFile(filepath.Join(dir, journal.FileQuestions))
	if len(rb) != 0 || string(qb) != line+"\n" {
		t.Fatalf("receipts %q, questions %q", rb, qb)
	}
}

// TestACutAnswerLineIsRepairedAtStart cuts the last line of answers.jsonl, as a crash during its
// append leaves it: the next start removes the cut line, with one line on stderr, and the call the
// restarted window appends next is a whole line of its own, which ReadAnswers reads beside the
// first.
func TestACutAnswerLineIsRepairedAtStart(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "j")
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Found(accord, card, med, keys, "2026-11-12T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	call := func(action string) string {
		return `{"accord":"` + accord + `","action":"` + action + `","from":"` + med + `","question":"` + id + `","sig":"` + strings.Repeat("ab", 64) + `"}`
	}
	if err := j.AddAnswer([]byte(call("declined"))); err != nil {
		t.Fatal(err)
	}
	_ = j.Close()
	path := filepath.Join(dir, journal.FileAnswers)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(call("cancelled")[:40]); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	var stderr bytes.Buffer
	j, err = journal.Open(dir, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	if _, err := j.Read(); err != nil {
		t.Fatal(err)
	}
	if want := "journal: answers.jsonl line 2 had no line feed and was never answered; removed\n"; stderr.String() != want {
		t.Fatalf("stderr: %q", stderr.String())
	}
	if err := j.AddAnswer([]byte(call("cancelled"))); err != nil {
		t.Fatal(err)
	}
	calls, err := journal.ReadAnswers(dir, &bytes.Buffer{})
	if err != nil || len(calls) != 2 || string(calls[0]) != call("declined") || string(calls[1]) != call("cancelled") {
		t.Fatalf("ReadAnswers after the restart: %q, %v", calls, err)
	}
}

// TestReadRefusesWhatNoWindowWrote reads journals whose files are not in their formats: each is
// CodeJournal, naming the file and the line.
func TestReadRefusesWhatNoWindowWrote(t *testing.T) {
	t.Parallel()
	good := `{"accord":"` + accord + `","card":"` + card + `","foundedAt":"2026-11-12T09:00:00Z","keys":` + string(keys) + `,"mediator":"` + med + `"}` + "\n"
	cases := []struct {
		name, file, content string
		want                journal.Error
	}{
		{"accord not canonical", journal.FileAccord, `{ "accord":"x"}` + "\n", journal.Error{Code: journal.CodeJournal, File: journal.FileAccord, Line: 1}},
		{"accord with another member", journal.FileAccord, strings.Replace(good, `{"accord"`, `{"a":1,"accord"`, 1), journal.Error{Code: journal.CodeJournal, File: journal.FileAccord, Line: 1}},
		{"a question line that is not one", journal.FileQuestions, "{\"x\":1}\n", journal.Error{Code: journal.CodeJournal, File: journal.FileQuestions, Line: 1}},
		{"a held file of another name", filepath.Join(journal.DirHeld, strings.Repeat("f", 64)),
			`{"delivery":{"receiptId":"` + id + `"},"to":"` + med + `"}`, journal.Error{Code: journal.CodeJournal, File: filepath.Join(journal.DirHeld, strings.Repeat("f", 64))}},
	}
	for _, c := range cases {
		dir := filepath.Join(t.TempDir(), "j")
		if err := os.MkdirAll(filepath.Join(dir, journal.DirHeld), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, journal.FileAccord), []byte(good), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, c.file), []byte(c.content), 0o600); err != nil {
			t.Fatal(err)
		}
		j, err := journal.Open(dir, &bytes.Buffer{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = j.Read()
		_ = j.Close()
		if e := jerr(err); e == nil || !reflect.DeepEqual(*e, c.want) {
			t.Fatalf("%s: got %v", c.name, err)
		}
	}
}

// FuzzParseAccord reads any bytes as an accord file. It never panics, and what it accepts has its
// five members.
func FuzzParseAccord(f *testing.F) {
	f.Add([]byte(`{"accord":"a","card":"c","foundedAt":"t","keys":{"actor":"m"},"mediator":"m"}` + "\n"))
	f.Add([]byte(`{"accord":"a"}` + "\n"))
	f.Fuzz(func(t *testing.T, b []byte) {
		a, c, m, k, at, ok := journal.ParseAccord(b)
		if ok && (a == "" || c == "" || m == "" || len(k) == 0 || at == "") {
			t.Fatalf("accepted %q", b)
		}
	})
}

// FuzzParseQuestion reads any bytes as a questions.jsonl line. It never panics, and what it accepts
// writes back as the same bytes.
func FuzzParseQuestion(f *testing.F) {
	f.Add([]byte(`{"deadline":"2026-11-12T10:00:00Z","question":"q","roles":["decider"]}`))
	f.Add([]byte(`{"deadline":"d","question":"q","roles":[]}`))
	f.Add([]byte(`{"deadline":"d","question":"q","roles":null}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		o, ok := journal.ParseQuestion(b)
		if ok && !bytes.Equal(journal.QuestionLine(o), b) {
			t.Fatalf("%q wrote back as %q", b, journal.QuestionLine(o))
		}
	})
}

// FuzzParseHeld reads any bytes as a held file. It never panics, and what it accepts writes back as
// the same bytes.
func FuzzParseHeld(f *testing.F) {
	f.Add([]byte(`{"delivery":{"receiptId":"` + id + `"},"to":"` + med + `"}`))
	f.Add([]byte(`{"answerCall":{"call":"x","sig":"y"},"delivery":{"receiptId":"` + id + `"},"to":"m"}`))
	f.Add([]byte(`{"delivery":{"answer":{"action":"declined"},"receiptId":"` + id + `"},"to":"m"}`))
	f.Add([]byte(`{"delivery":[],"to":"m"}`))
	f.Fuzz(func(t *testing.T, b []byte) {
		to, d, _, ok := journal.ParseHeld(b)
		if !ok {
			return
		}
		again, err := journal.HeldFile(to, d)
		if err != nil || !bytes.Equal(again, b) {
			t.Fatalf("%q wrote back as %q, %v", b, again, err)
		}
	})
}

// TestReadLeavesOpenEntriesWhenReceiptsDoNotVerify reads a journal whose receipt decodes but was
// signed by a key other than the mediator's: which questions are open is read only from receipts
// that verify, so the questions.jsonl entry is left as it is, for Reload to refuse the list, and no
// line says it was left out.
func TestReadLeavesOpenEntriesWhenReceiptsDoNotVerify(t *testing.T) {
	t.Parallel()
	other, from := pairOf("other-mediator"), pairOf("proposer").Reference()
	forged, _, err := receipts.Build(receipts.Subject{Name: "note", Digest: strings.Repeat("ab", 32)}, receipts.Predicate{
		Accord: accord, Card: card, Kind: receipts.KindCrossing, From: from, To: from, Seq: 1, At: "2026-11-12T09:00:00Z",
		Envelope: receipts.Envelope{Sender: from, Seq: 1, Hash: id}, Verdict: "pass", Reason: "ok", By: receipts.By{Decider: receipts.ByTerms},
	}, other)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "j")
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	if err := j.Found(accord, card, med, keys, "2026-11-12T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	_ = j.Close()
	if err := os.WriteFile(filepath.Join(dir, journal.FileReceipts), append(forged, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	line := `{"deadline":"2026-11-12T10:00:00Z","question":"` + id + `","roles":["decider"]}`
	if err := os.WriteFile(filepath.Join(dir, journal.FileQuestions), []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	j, err = journal.Open(dir, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	r, err := j.Read()
	if err != nil {
		t.Fatal(err)
	}
	want := []mediator.Open{{Question: id, Deadline: "2026-11-12T10:00:00Z", Roles: []string{"decider"}}}
	if !reflect.DeepEqual(r.Open, want) || !reflect.DeepEqual(r.QuestionLines, []int{1}) || stderr.String() != "" {
		t.Fatalf("open %+v, lines %v, stderr %q", r.Open, r.QuestionLines, stderr.String())
	}
}
