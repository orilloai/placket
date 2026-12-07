package journal_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/orilloai/placket/adapters/internal/lines"
	"github.com/orilloai/placket/adapters/journal"
	"github.com/orilloai/placket/core/mediator"
)

// outsideFile writes b to a file outside any journal, and returns its path and a check that it
// still holds b.
func outsideFile(t *testing.T, b string) (string, func(what string)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(path, []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, func(what string) {
		t.Helper()
		if got, err := os.ReadFile(path); err != nil || string(got) != b {
			t.Fatalf("%s: the file the link names holds %q, %v; want %q", what, got, err, b)
		}
	}
}

// link puts a symbolic link to target at the journal's file rel, in place of what was there.
func link(t *testing.T, dir, rel, target string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.RemoveAll(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
}

// refusedLink checks that err is code journal naming the file rel, with no line, in which
// errors.Is finds lines.ErrNotRegular.
func refusedLink(t *testing.T, what string, err error, rel string) {
	t.Helper()
	e := jerr(err)
	if e == nil || e.Code != journal.CodeJournal || e.File != rel || e.Line != 0 || e.Core != "" ||
		err.Error() != "journal: journal: "+rel || !errors.Is(err, lines.ErrNotRegular) {
		t.Fatalf("%s: got %v, want journal: journal: %s, not a regular file", what, err, rel)
	}
}

// founded is a journal at a new path with an Accord founded in it, closed again.
func founded(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "j")
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	if err := j.Found(accord, card, med, keys, "2026-11-12T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestOpenRefusesALinkInPlaceOfItsFiles opens a journal whose accord file is a symbolic link to a
// file outside it, and one whose held directory is a link to a directory outside it: each is
// refused, naming the file, and nothing is written or locked through the link.
func TestOpenRefusesALinkInPlaceOfItsFiles(t *testing.T) {
	t.Parallel()
	target, same := outsideFile(t, "")
	dir := filepath.Join(t.TempDir(), "j")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	link(t, dir, journal.FileAccord, target)
	_, err := journal.Open(dir, &bytes.Buffer{})
	refusedLink(t, "an accord link", err, journal.FileAccord)
	same("an accord link")

	dir = filepath.Join(t.TempDir(), "j")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	link(t, dir, journal.DirHeld, t.TempDir())
	_, err = journal.Open(dir, &bytes.Buffer{})
	refusedLink(t, "a held link", err, journal.DirHeld)
}

// TestReadRefusesALinkInPlaceOfItsFiles reads a founded journal whose receipts.jsonl,
// questions.jsonl or answers.jsonl is a symbolic link to a file outside it with no final line
// feed, which a repair would cut, and one whose held file is a link to a file outside it holding a
// delivery: each is refused, naming the file, the outside file is left as it was, and nothing is
// handed on as read.
func TestReadRefusesALinkInPlaceOfItsFiles(t *testing.T) {
	t.Parallel()
	for _, name := range []string{journal.FileReceipts, journal.FileQuestions, journal.FileAnswers} {
		dir := founded(t)
		target, same := outsideFile(t, "{}\n{\"cut\"")
		link(t, dir, name, target)
		var stderr bytes.Buffer
		j, err := journal.Open(dir, &stderr)
		if err != nil {
			t.Fatal(err)
		}
		r, err := j.Read()
		_ = j.Close()
		if r != nil {
			t.Fatalf("%s: read %+v through a link", name, r)
		}
		refusedLink(t, name, err, name)
		same(name)
		if stderr.Len() != 0 {
			t.Fatalf("%s: stderr %q", name, stderr.String())
		}
	}

	dir := founded(t)
	delivery := `{"kind":"note","receiptId":"` + id + `","text":"a"}`
	target, same := outsideFile(t, `{"delivery":`+delivery+`,"to":"`+med+`"}`)
	rel := filepath.Join(journal.DirHeld, strings.Repeat("e", 64))
	link(t, dir, rel, target)
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	r, err := j.Read()
	if r != nil {
		t.Fatalf("a held link: read %+v", r)
	}
	refusedLink(t, "a held link", err, rel)
	if err := j.TakeHeld(id); err == nil {
		t.Fatal("a held link was taken")
	} else {
		refusedLink(t, "take through a held link", err, rel)
	}
	same("a held link")
	if fi, err := os.Lstat(filepath.Join(dir, rel)); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the held link was removed: %v", err)
	}
}

// TestAnEmptyJournalRefusesALinkedReceiptsFile reads a journal no Accord was founded in whose
// receipts.jsonl is a symbolic link to an empty file outside it: it is refused, naming the file,
// rather than read as a journal that never founded. Found refuses the same link, and makes nothing
// through it.
func TestAnEmptyJournalRefusesALinkedReceiptsFile(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "j")
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	target, same := outsideFile(t, "")
	link(t, dir, journal.FileReceipts, target)
	r, err := j.Read()
	if r != nil {
		t.Fatalf("read %+v", r)
	}
	refusedLink(t, "read", err, journal.FileReceipts)
	refusedLink(t, "found", j.Found(accord, card, med, keys, "2026-11-12T09:00:00Z"), journal.FileReceipts)
	same("found")
	missing := filepath.Join(t.TempDir(), "none")
	link(t, dir, journal.FileReceipts, missing)
	refusedLink(t, "found through a dangling link", j.Found(accord, card, med, keys, "2026-11-12T09:00:00Z"), journal.FileReceipts)
	if _, err := os.Lstat(missing); !os.IsNotExist(err) {
		t.Fatalf("found made the file a dangling link names: %v", err)
	}
}

// TestAppendsRefuseALinkInPlaceOfTheirFile appends a question, receipts and an answer call to a
// journal whose file for each is a symbolic link to a file outside it, and judge records to one
// whose judged directory is a link to a directory outside it: each is refused, naming the file, and
// nothing is appended through the link.
func TestAppendsRefuseALinkInPlaceOfTheirFile(t *testing.T) {
	t.Parallel()
	dir := founded(t)
	j, err := journal.Open(dir, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}
	defer j.Close()
	call := `{"accord":"` + accord + `","action":"declined","from":"` + med + `","question":"` + id + `","sig":"` + strings.Repeat("ab", 64) + `"}`
	for _, c := range []struct {
		name string
		add  func() error
	}{
		{journal.FileQuestions, func() error {
			return j.AddQuestion(mediator.Open{Question: id, Deadline: "2026-11-12T10:00:00Z", Roles: []string{"decider"}})
		}},
		{journal.FileReceipts, func() error { return j.AddReceipts([][]byte{[]byte(`{"payload":"x"}`)}) }},
		{journal.FileAnswers, func() error { return j.AddAnswer([]byte(call)) }},
	} {
		target, same := outsideFile(t, "{}\n")
		link(t, dir, c.name, target)
		refusedLink(t, c.name, c.add(), c.name)
		same(c.name)
	}

	outside := t.TempDir()
	link(t, dir, journal.DirJudged, outside)
	err = j.AddJudged(id, [][]byte{[]byte(`{"judge":"x"}`)})
	refusedLink(t, "a judged link", err, journal.DirJudged)
	if es, err := os.ReadDir(outside); err != nil || len(es) != 0 {
		t.Fatalf("a judged link: %d files written outside, %v", len(es), err)
	}
}

// TestReadReceiptsRefusesALink hands ReadReceipts and ReadAnswers a journal whose receipts.jsonl
// and answers.jsonl are symbolic links to regular files outside it: each is refused, naming the
// file, as one that is not a regular file is.
func TestReadReceiptsRefusesALink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	target, _ := outsideFile(t, "{}\n")
	link(t, dir, journal.FileReceipts, target)
	link(t, dir, journal.FileAnswers, target)
	_, err := journal.ReadReceipts(dir, &bytes.Buffer{})
	refusedLink(t, "ReadReceipts", err, journal.FileReceipts)
	_, err = journal.ReadAnswers(dir, &bytes.Buffer{})
	refusedLink(t, "ReadAnswers", err, journal.FileAnswers)
}
