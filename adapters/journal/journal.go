// Package journal keeps a window's journal: the directory from which a stopped window's mediator is
// made again (restart-reproducible). It is a door format, not a frozen one: verify, reconcile and
// log read its receipts, reconcile the names in held/ besides, and nothing else of it is read by
// anyone but the window. The directory, mode 0700, holds:
//
//	accord           one line, {"accord","card","foundedAt","mediator"}: the Accord id, the card
//	                 hash, the mediator's reference and the time the Accord was founded at. Written
//	                 at the first start and never again. The window holds an exclusive flock on it
//	                 while it runs; a second window on the same journal is refused, journal-locked.
//	receipts.jsonl   one receipt per line, the DSSE envelope's JSON exactly as the mediator returned
//	                 it, in the order written; on a closed Accord the close receipt is the last
//	                 line. Made empty at the first start, before the accord file; appended and
//	                 synced before the reply; the receipts of one call in one write.
//	questions.jsonl  one line per ask, {"deadline","question","roles"}: the question's id, its
//	                 deadline and the role labels that may answer it, never a byte of its part.
//	                 Written before the ask's receipt, and kept after the question closes.
//	answers.jsonl    one answer call per line, the signed call's canonical JSON exactly as the window
//	                 accepted it, in the order of the receipts that close its questions; never the
//	                 answer's text or salt (answer-call-attached). Appended and synced before the
//	                 receipts.jsonl line of its closing. A call no receipt names, as after a crash
//	                 between the two writes, is read by no one as evidence: verify counts it, and a
//	                 closing whose call line is missing reads as unwitnessed. Made at the first answer.
//	held/<hex>       one delivery not yet fetched, named by the hex of the id of the receipt that
//	                 queued it: {"delivery","to"}, the delivery's canonical JSON, the answer call inside
//	                 it when an answer queued it, and the member it is for. Mode 0600. Written before
//	                 its receipt's line; removed, and the directory synced, before the fetch that
//	                 hands it out is answered.
//	judged/<hex>.jsonl  what the judges a receipt's rule lists said of its part, named by the hex of
//	                 the receipt's id: one line per judge run, judge.Line's canonical JSON, mode 0600,
//	                 in a directory of mode 0700 made on first use. The decide lines are appended
//	                 after the receipt's line and before the reply, and the advise lines later. It is
//	                 content: a judge's output may quote the part. No reader of receipts needs it,
//	                 Read never opens it, and it may be removed at any time
//	                 (docs/adr/0009-who-decided.md).
//
// The receipts are evidence (journal-is-evidence): nothing rewrites or truncates receipts.jsonl but
// the one repair at the start, of a last line with no line feed, which was never answered. A last
// line of questions.jsonl with no line feed was never written either, and is removed, and so is one
// of answers.jsonl, a call whose closing was never written, so that the next call appended is a line
// of its own. Each repair prints one line on the error writer. Read hands mediator.Reload what the files hold and judges
// none of it: every check of what was read is Reload's. Read's only clean-ups are the two Reload
// documents: a held file whose receipt was never journaled is removed by RemoveStrays once the
// rest reloaded, and a questions.jsonl line
// whose question is in no receipt line is left in the file and not handed on; each is noted on the
// error writer. Decision record 0011 says why the journal is laid out so.
//
// Every file of the journal is opened without following a symbolic link at its name, and only when
// it is a regular file; held and judged are used only when each is a directory and not a link to
// one. Anything else in a file's place is refused, naming the file, and nothing is read, written or
// cut through it. The journal directory itself may be reached through a link.
package journal

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"

	"github.com/orilloai/placket/adapters/internal/lines"
	"github.com/orilloai/placket/adapters/internal/strict"
	"github.com/orilloai/placket/core/canonical"
	"github.com/orilloai/placket/core/mediator"
	"github.com/orilloai/placket/core/receipts"
)

// Code says why a journal could not be used.
type Code string

// The codes of Error.
const (
	// CodeJournal: a file of the journal is not what a window wrote, or could not be read or written.
	CodeJournal Code = "journal"
	// CodeLocked: another window holds the journal.
	CodeLocked Code = "journal-locked"
)

// Error is a journal that could not be used: its code, the file and, where the fault has one, the
// line (from 1), and the core's code when the core refused what was read. It holds nothing the file
// holds.
type Error struct {
	Code Code
	File string
	Line int
	Core string
}

func (e *Error) Error() string {
	s := "journal: " + string(e.Code)
	if e.File != "" {
		s += ": " + e.File
	}
	if e.Line > 0 {
		s += fmt.Sprintf(" line %d", e.Line)
	}
	if e.Core != "" {
		s += ": " + e.Core
	}
	return s
}

// The files of a journal.
const (
	FileAccord    = "accord"
	FileReceipts  = "receipts.jsonl"
	FileQuestions = "questions.jsonl"
	FileAnswers   = "answers.jsonl"
	DirHeld       = "held"
	// DirJudged holds each judged receipt's judge records (docs/adr/0009-who-decided.md).
	DirJudged = "judged"
)

// Disk is how a journal writes. Each method returns only once what it wrote is synced, the
// directory included where a name was made or removed, by Append as by Create. OS is the operating system's; a test injects
// one that fails.
type Disk interface {
	// Append appends b to the file at path, making it, mode 0600, when absent.
	Append(path string, b []byte) error
	// Create makes the file at path, mode 0600, holding b; it is an error for it to exist.
	Create(path string, b []byte) error
	// Remove removes the file at path.
	Remove(path string) error
}

// OS is the operating system's Disk.
var OS Disk = osDisk{}

// osDisk writes through the operating system. syncDir, when set, stands in for syncing a
// directory, so a test can see which writes sync one; syncFile, when set, stands in for syncing an
// appended file, so a test can see an append whose sync fails.
type osDisk struct {
	syncDir  func(path string) error
	syncFile func(f *os.File) error
}

func (d osDisk) file(f *os.File) error {
	if d.syncFile != nil {
		return d.syncFile(f)
	}
	return f.Sync()
}

func (d osDisk) dir(path string) error {
	if d.syncDir != nil {
		return d.syncDir(path)
	}
	return syncDir(path)
}

// Append appends b, synced. When the file was not there, it makes it and syncs the directory too,
// so that the new name survives a crash as surely as a later write does. A file that is there is
// appended to only when it is a regular file and not a symbolic link: lines.ErrNotRegular otherwise.
// O_EXCL makes nothing through a link either: a link at path, dangling or not, is a name that exists.
func (d osDisk) Append(path string, b []byte) error {
	made := true
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		made = false
		f, err = lines.OpenOwn(path, os.O_WRONLY|os.O_APPEND, 0)
	}
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	serr := d.file(f)
	cerr := f.Close()
	if err := errors.Join(werr, serr, cerr); err != nil || !made {
		return err
	}
	return d.dir(filepath.Dir(path))
}

func (d osDisk) Create(path string, b []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, werr := f.Write(b)
	serr := f.Sync()
	cerr := f.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		return err
	}
	return d.dir(filepath.Dir(path))
}

func (d osDisk) Remove(path string) error {
	if err := os.Remove(path); err != nil {
		return err
	}
	return d.dir(filepath.Dir(path))
}

func syncDir(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	serr := d.Sync()
	return errors.Join(serr, d.Close())
}

// A Journal is a window's open journal, locked.
type Journal struct {
	dir    string
	disk   Disk
	stderr io.Writer
	lock   *os.File
}

// Open opens the journal directory dir, making it when absent, writing through the operating
// system, and takes its lock; another window holding it is journal-locked. Repairs and clean-ups
// are reported to stderr.
func Open(dir string, stderr io.Writer) (*Journal, error) { return OpenWith(dir, stderr, OS) }

// OpenWith opens the journal as Open does, writing through disk.
func OpenWith(dir string, stderr io.Writer, disk Disk) (*Journal, error) {
	if err := os.MkdirAll(filepath.Join(dir, DirHeld), 0o700); err != nil {
		return nil, &Error{Code: CodeJournal, File: DirHeld}
	}
	if err := realDir(dir, DirHeld); err != nil {
		return nil, err
	}
	f, err := lines.OpenOwn(filepath.Join(dir, FileAccord), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fileErr(FileAccord, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, &Error{Code: CodeLocked, File: FileAccord}
		}
		return nil, &Error{Code: CodeJournal, File: FileAccord}
	}
	return &Journal{dir: dir, disk: disk, stderr: stderr, lock: f}, nil
}

// Close lets the lock go, and then closes its file. It writes nothing. Closing the file alone is not
// enough: the lock belongs to the file's open description, which a child process shares between
// its fork and its exec, so the lock would stay held after Close.
func (j *Journal) Close() error {
	if j.lock == nil {
		return nil
	}
	uerr := syscall.Flock(int(j.lock.Fd()), syscall.LOCK_UN)
	err := errors.Join(uerr, j.lock.Close())
	j.lock = nil
	return err
}

func (j *Journal) path(name string) string { return filepath.Join(j.dir, name) }

// fileErr is CodeJournal for the file rel, whose open, read or write failed with err. Where rel is
// not a regular file, or is a symbolic link, errors.Is also finds lines.ErrNotRegular in it.
func fileErr(rel string, err error) error {
	e := &Error{Code: CodeJournal, File: rel}
	if errors.Is(err, lines.ErrNotRegular) {
		return lines.NotRegular(e)
	}
	return e
}

// realDir checks that the journal directory dir's subdirectory rel is a directory, and not a
// symbolic link to one, so that no file of the journal is reached through a name that leaves it.
// Anything else is CodeJournal for rel, in which errors.Is finds lines.ErrNotRegular.
func realDir(dir, rel string) error {
	fi, err := os.Lstat(filepath.Join(dir, rel))
	if err != nil {
		return &Error{Code: CodeJournal, File: rel}
	}
	if !fi.IsDir() {
		return lines.NotRegular(&Error{Code: CodeJournal, File: rel})
	}
	return nil
}

// readFile reads the whole of the journal's file rel, a regular file opened without following a
// symbolic link.
func (j *Journal) readFile(rel string) ([]byte, error) {
	f, err := lines.OpenOwn(j.path(rel), os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(f)
	return b, errors.Join(err, f.Close())
}

// The accord file's one line.
type accordLine struct {
	Accord    string          `json:"accord"`
	Card      string          `json:"card"`
	FoundedAt string          `json:"foundedAt"`
	Keys      json.RawMessage `json:"keys"`
	Mediator  string          `json:"mediator"`
}

// A Record is what a journal holds, as Reload takes it, with where each value came from.
type Record struct {
	// Empty is true for a journal no window has founded an Accord in; the rest is then zero.
	Empty                             bool
	Accord, Card, Mediator, FoundedAt string
	// Keys is the mediator's key record, the founding set's mediator.keys, in canonical form, under
	// which the receipts are verified (signing-5).
	Keys []byte
	// Receipts, in the order written: line i+1 of receipts.jsonl is Receipts[i].
	Receipts [][]byte
	// Open is the asks still open, and QuestionLines the line of questions.jsonl each came from.
	Open          []mediator.Open
	QuestionLines []int
	// Queued is the deliveries not yet fetched, and HeldFiles the file each came from.
	Queued    []mediator.Queued
	HeldFiles []string
	// Strays is the held files whose receipt is in no line of receipts.jsonl: they never crossed.
	// RemoveStrays removes them, once Reload took the rest.
	Strays []string
	// Closed is true for a journal whose receipts end in the Accord's close receipt (close-3): its
	// last line of receipts.jsonl, read with receipts.DecodeClose's form.
	Closed bool
}

// RemoveStrays removes the record's held files whose receipt was never journaled, each with a line
// on the error writer. The window calls it once Reload has taken the record, so that a start that
// stops leaves the journal as it was.
func (j *Journal) RemoveStrays(r *Record) error {
	for _, rel := range r.Strays {
		if err := j.disk.Remove(j.path(rel)); err != nil {
			return fileErr(rel, err)
		}
		fmt.Fprintf(j.stderr, "journal: %s holds a delivery whose receipt was never journaled; it never crossed, and is removed\n", rel)
	}
	return nil
}

// Found writes the accord file of a journal no window has founded an Accord in, and an empty
// receipts.jsonl beside it, so that a founded journal always has one for its readers. keys is the
// mediator's key record, in canonical form. A line ParseAccord would not read back, such as one
// whose keys are no JSON object, is CodeJournal for the accord file, and writes nothing.
func (j *Journal) Found(accord, card, mediatorRef string, keys []byte, foundedAt string) error {
	line, err := json.Marshal(accordLine{Accord: accord, Card: card, FoundedAt: foundedAt, Keys: keys, Mediator: mediatorRef})
	if err != nil {
		return &Error{Code: CodeJournal, File: FileAccord}
	}
	c, err := canonical.Form(line)
	if err != nil {
		return &Error{Code: CodeJournal, File: FileAccord}
	}
	c = append(c, '\n')
	if _, _, _, _, _, ok := ParseAccord(c); !ok {
		return &Error{Code: CodeJournal, File: FileAccord}
	}
	f, err := lines.OpenOwn(j.path(FileReceipts), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return fileErr(FileReceipts, err)
	}
	serr := f.Sync()
	if err := errors.Join(serr, f.Close()); err != nil {
		return &Error{Code: CodeJournal, File: FileReceipts}
	}
	if _, err := j.lock.WriteAt(c, 0); err != nil || j.lock.Sync() != nil {
		return &Error{Code: CodeJournal, File: FileAccord}
	}
	if err := syncDir(j.dir); err != nil {
		return &Error{Code: CodeJournal, File: FileAccord}
	}
	return nil
}

// ParseAccord reads the accord file's bytes: one line, in canonical form, with exactly its five
// members: four strings, and keys, the mediator's key record, an object. It returns the key record
// in canonical form.
func ParseAccord(b []byte) (accord, card, mediatorRef string, keys []byte, foundedAt string, ok bool) {
	if len(b) < 2 || b[len(b)-1] != '\n' {
		return "", "", "", nil, "", false
	}
	line := b[:len(b)-1]
	c, err := canonical.Form(line)
	if err != nil || !bytes.Equal(c, line) {
		return "", "", "", nil, "", false
	}
	var a accordLine
	if !strict.Decode(line, &a) || a.Accord == "" || a.Card == "" || a.Mediator == "" || a.FoundedAt == "" ||
		len(a.Keys) == 0 || a.Keys[0] != '{' {
		return "", "", "", nil, "", false
	}
	return a.Accord, a.Card, a.Mediator, []byte(a.Keys), a.FoundedAt, true
}

// A questions.jsonl line.
type questionLine struct {
	Deadline string   `json:"deadline"`
	Question string   `json:"question"`
	Roles    []string `json:"roles"`
}

// QuestionLine is the questions.jsonl line of an ask.
func QuestionLine(o mediator.Open) []byte {
	roles := o.Roles
	if roles == nil {
		roles = []string{}
	}
	b, _ := json.Marshal(questionLine{Deadline: o.Deadline, Question: o.Question, Roles: roles})
	c, _ := canonical.Form(b)
	return c
}

// ParseQuestion reads one questions.jsonl line: an object in canonical form with exactly its three
// members, the roles a list of strings.
func ParseQuestion(line []byte) (mediator.Open, bool) {
	c, err := canonical.Form(line)
	if err != nil || !bytes.Equal(c, line) {
		return mediator.Open{}, false
	}
	var q questionLine
	if !strict.Decode(line, &q) || q.Question == "" || q.Deadline == "" || q.Roles == nil {
		return mediator.Open{}, false
	}
	return mediator.Open{Question: q.Question, Deadline: q.Deadline, Roles: q.Roles}, true
}

// A held file.
type heldFile struct {
	Delivery json.RawMessage `json:"delivery"`
	To       string          `json:"to"`
}

// HeldFile is the bytes of the held file of a delivery queued for to. An answer's call is inside the
// delivery, never beside it (maybe-12).
func HeldFile(to string, delivery []byte) ([]byte, error) {
	b, err := json.Marshal(heldFile{Delivery: delivery, To: to})
	if err != nil {
		return nil, &Error{Code: CodeJournal, File: DirHeld}
	}
	c, err := canonical.Form(b)
	if err != nil {
		return nil, &Error{Code: CodeJournal, File: DirHeld}
	}
	return c, nil
}

// ParseHeld reads a held file's bytes: an object in canonical form with exactly its two members, the
// delivery an object whose receiptId is a typed hash. It returns the member the delivery is for, the
// delivery's canonical bytes and its receipt id.
func ParseHeld(b []byte) (to string, delivery []byte, receiptID string, ok bool) {
	c, err := canonical.Form(b)
	if err != nil || !bytes.Equal(c, b) {
		return "", nil, "", false
	}
	var h heldFile
	if !strict.Decode(b, &h) || h.To == "" || len(h.Delivery) == 0 || h.Delivery[0] != '{' {
		return "", nil, "", false
	}
	rid, ok := receiptIDOf(h.Delivery)
	if !ok {
		return "", nil, "", false
	}
	return h.To, append([]byte(nil), h.Delivery...), rid, true
}

// receiptIDOf is a delivery's receiptId member, a typed hash.
func receiptIDOf(delivery []byte) (string, bool) {
	m, ok := strict.Member(delivery, "receiptId")
	var id string
	if !ok || json.Unmarshal(m, &id) != nil || !isHash(id) {
		return "", false
	}
	return id, true
}

func isHash(s string) bool {
	h, ok := strings.CutPrefix(s, canonical.HashPrefix)
	if !ok || len(h) != 64 {
		return false
	}
	for _, c := range h {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// heldName is the name of the held file of the delivery the receipt queued.
func heldName(receiptID string) string {
	return filepath.Join(DirHeld, strings.TrimPrefix(receiptID, canonical.HashPrefix))
}

// Read reads the journal for Reload. A journal no window founded an Accord in is Empty. It repairs
// what was never written, an unterminated last line of receipts.jsonl, questions.jsonl or
// answers.jsonl, so that the next line appended starts a line of its own, and makes the clean-ups
// Reload documents, each with a line on the error writer. A file whose lines or members are not what
// a window writes is CodeJournal, with the file and line.
func (j *Journal) Read() (*Record, error) {
	b, err := io.ReadAll(io.NewSectionReader(j.lock, 0, 1<<20))
	if err != nil {
		return nil, &Error{Code: CodeJournal, File: FileAccord}
	}
	if len(b) == 0 {
		// Found writes an empty receipts.jsonl before the accord file: a start stopped between the
		// two left a journal no Accord was founded in.
		fi, err := os.Lstat(j.path(FileReceipts))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err == nil && !fi.Mode().IsRegular():
			return nil, lines.NotRegular(&Error{Code: CodeJournal, File: FileReceipts})
		case err != nil || fi.Size() != 0:
			return nil, &Error{Code: CodeJournal, File: FileAccord, Line: 1}
		}
		if _, err := os.Lstat(j.path(FileQuestions)); !errors.Is(err, fs.ErrNotExist) {
			return nil, &Error{Code: CodeJournal, File: FileAccord, Line: 1}
		}
		return &Record{Empty: true}, nil
	}
	r := &Record{}
	var ok bool
	if r.Accord, r.Card, r.Mediator, r.Keys, r.FoundedAt, ok = ParseAccord(b); !ok {
		return nil, &Error{Code: CodeJournal, File: FileAccord, Line: 1}
	}
	if r.Receipts, err = j.repairedLines(FileReceipts); err != nil {
		return nil, err
	}
	questions, err := j.repairedLines(FileQuestions)
	if err != nil {
		return nil, err
	}
	// A cut call line is a call whose closing was never written, since the call is synced first: it
	// is removed, and AddAnswer then appends whole lines only. The calls themselves are verify's and
	// log's to read.
	if _, err := j.repairedLines(FileAnswers); err != nil {
		return nil, err
	}

	// Which questions the receipts name, and which they leave open, by the one reader of questions,
	// read only from receipts that verify under the mediator's key record (verified-by-type). A list
	// that does not verify leaves both unknown, and every entry as it is: Reload refuses the list
	// before it reads an open entry.
	ids := map[string]bool{}
	open := map[string]bool{}
	verified, err := receipts.Verify(r.Keys, r.Receipts)
	var places []receipts.Place
	if err == nil {
		places, err = receipts.Releases(verified)
	}
	known := err == nil
	if known {
		closed := map[int]bool{}
		for _, p := range places {
			if p.Role == receipts.RoleClosing {
				closed[p.Question] = true
			}
		}
		for i, v := range verified {
			if _, ok := v.Close(); ok {
				// The close is the last receipt, and opens or closes no question (close-2).
				r.Closed = true
				continue
			}
			id := v.Statement().ID
			ids[id] = true
			if places[i].Role == receipts.RoleQuestion && !closed[i] {
				open[id] = true
			}
		}
	}

	for i, line := range questions {
		o, ok := ParseQuestion(line)
		if !ok {
			return nil, &Error{Code: CodeJournal, File: FileQuestions, Line: i + 1}
		}
		switch {
		case !known:
			r.Open = append(r.Open, o)
			r.QuestionLines = append(r.QuestionLines, i+1)
		case !ids[o.Question]:
			fmt.Fprintf(j.stderr, "journal: %s line %d names a question no receipt holds; it never crossed, and is left out\n", FileQuestions, i+1)
		case open[o.Question]:
			r.Open = append(r.Open, o)
			r.QuestionLines = append(r.QuestionLines, i+1)
		}
	}

	if err := realDir(j.dir, DirHeld); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(j.path(DirHeld))
	if err != nil {
		return nil, &Error{Code: CodeJournal, File: DirHeld}
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, name := range names {
		rel := filepath.Join(DirHeld, name)
		hb, err := j.readFile(rel)
		if err != nil {
			return nil, fileErr(rel, err)
		}
		to, delivery, id, ok := ParseHeld(hb)
		clear(hb)
		if !ok || heldName(id) != rel {
			return nil, &Error{Code: CodeJournal, File: rel}
		}
		if known && !ids[id] {
			r.Strays = append(r.Strays, rel)
			continue
		}
		r.Queued = append(r.Queued, mediator.Queued{To: to, Delivery: delivery})
		r.HeldFiles = append(r.HeldFiles, rel)
	}
	return r, nil
}

// repairedLines reads the whole lines of the file name, after removing an unterminated last line
// with a line on the error writer. A missing file has none.
func (j *Journal) repairedLines(name string) ([][]byte, error) {
	r, err := lines.OpenOwn(j.path(name), os.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return [][]byte{}, nil
	}
	if err != nil {
		return nil, fileErr(name, err)
	}
	b, rerr := io.ReadAll(r)
	read, serr := r.Stat()
	if err := errors.Join(rerr, serr, r.Close()); err != nil {
		return nil, &Error{Code: CodeJournal, File: name}
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		// Opened for writing only when there is a line to cut, and cut only when it is the file read.
		keep := bytes.LastIndexByte(b, '\n') + 1
		f, err := lines.OpenOwn(j.path(name), os.O_RDWR, 0)
		if err != nil {
			return nil, fileErr(name, err)
		}
		if opened, err := f.Stat(); err != nil || !os.SameFile(read, opened) {
			_ = f.Close()
			return nil, &Error{Code: CodeJournal, File: name}
		}
		terr := f.Truncate(int64(keep))
		serr := f.Sync()
		if err := errors.Join(terr, serr, f.Close()); err != nil {
			return nil, &Error{Code: CodeJournal, File: name}
		}
		fmt.Fprintf(j.stderr, "journal: %s line %d had no line feed and was never answered; removed\n", name, bytes.Count(b[:keep], []byte{'\n'})+1)
		b = b[:keep]
	}
	out := [][]byte{}
	for len(b) > 0 {
		i := bytes.IndexByte(b, '\n')
		out = append(out, append([]byte(nil), b[:i]...))
		b = b[i+1:]
	}
	return out, nil
}

// AddQuestion appends an ask's line to questions.jsonl, synced. The window writes it before the
// ask's receipt.
func (j *Journal) AddQuestion(o mediator.Open) error {
	if err := j.disk.Append(j.path(FileQuestions), append(QuestionLine(o), '\n')); err != nil {
		return fileErr(FileQuestions, err)
	}
	return nil
}

// AddReceipts appends the receipts of one call to receipts.jsonl in one write, synced.
func (j *Journal) AddReceipts(list [][]byte) error {
	if len(list) == 0 {
		return nil
	}
	var b []byte
	for _, r := range list {
		if bytes.IndexByte(r, '\n') >= 0 {
			return &Error{Code: CodeJournal, File: FileReceipts}
		}
		b = append(append(b, r...), '\n')
	}
	if err := j.disk.Append(j.path(FileReceipts), b); err != nil {
		return fileErr(FileReceipts, err)
	}
	return nil
}

// PutHeld writes the held file of a delivery not yet fetched, queued for to. The window writes it
// before the receipt that queued it.
func (j *Journal) PutHeld(to string, delivery []byte) error {
	id, ok := receiptIDOf(delivery)
	if !ok {
		return &Error{Code: CodeJournal, File: DirHeld}
	}
	b, err := HeldFile(to, delivery)
	if err != nil {
		return err
	}
	defer clear(b)
	rel := heldName(id)
	if err := j.disk.Create(j.path(rel), b); err != nil {
		return fileErr(rel, err)
	}
	return nil
}

// TakeHeld removes the held file of the delivery the receipt queued, synced. The window calls it
// before it answers the fetch.
func (j *Journal) TakeHeld(receiptID string) error {
	rel := heldName(receiptID)
	b, err := j.readFile(rel)
	if err != nil {
		return fileErr(rel, err)
	}
	_, _, id, ok := ParseHeld(b)
	clear(b)
	if !ok || id != receiptID {
		return &Error{Code: CodeJournal, File: rel}
	}
	if err := j.disk.Remove(j.path(rel)); err != nil {
		return fileErr(rel, err)
	}
	return nil
}

// AddAnswer appends an accepted answer call to answers.jsonl, synced: the call's canonical bytes, one
// line, and no text or salt. The window writes it before the receipts of the call's closing.
func (j *Journal) AddAnswer(call []byte) error {
	c, err := canonical.Form(call)
	if err != nil || !bytes.Equal(c, call) {
		return &Error{Code: CodeJournal, File: FileAnswers}
	}
	if err := j.disk.Append(j.path(FileAnswers), append(append([]byte(nil), call...), '\n')); err != nil {
		return fileErr(FileAnswers, err)
	}
	return nil
}

// ReadAnswers reads the answer calls of the journal directory dir, one per whole line of
// answers.jsonl, in file order, as verify and log read them. It takes no lock and writes nothing. A
// directory with no answers.jsonl has none, and returns an empty list. A file that is not a regular
// file, a symbolic link among them, or a line longer than maxLine, is CodeJournal naming the file;
// a last line with no line feed is left out, with one line on stderr.
func ReadAnswers(dir string, stderr io.Writer) ([][]byte, error) {
	path := filepath.Join(dir, FileAnswers)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return [][]byte{}, nil
	}
	f, err := lines.ReadOwn(path, maxLine)
	if errors.Is(err, lines.ErrNotRegular) {
		return nil, lines.NotRegular(&Error{Code: CodeJournal, File: FileAnswers})
	}
	if err != nil {
		return nil, &Error{Code: CodeJournal, File: FileAnswers}
	}
	if f.Long > 0 {
		return nil, &Error{Code: CodeJournal, File: FileAnswers, Line: f.Long}
	}
	if f.Cut {
		fmt.Fprintf(stderr, "journal: %s line %d has no line feed; the file was cut there, and the line is left out\n", FileAnswers, len(f.Lines)+1)
	}
	if f.Lines == nil {
		return [][]byte{}, nil
	}
	return f.Lines, nil
}

// ReadReceipts reads the receipts of the journal directory dir, one per whole line of
// receipts.jsonl, in file order, as verify, reconcile and log read them. It takes no lock and
// writes nothing. A directory with no receipts.jsonl is no journal: CodeJournal, naming the file,
// since every window writes one when it founds, and so is one that is not a regular file or is a
// symbolic link, where errors.Is also finds lines.ErrNotRegular. A line longer than maxLine is
// CodeJournal at that line. A last line with no line feed is left out, with one line on stderr
// saying the file was cut there.
func ReadReceipts(dir string, stderr io.Writer) ([][]byte, error) {
	f, err := lines.ReadOwn(filepath.Join(dir, FileReceipts), maxLine)
	if errors.Is(err, lines.ErrNotRegular) {
		return nil, lines.NotRegular(&Error{Code: CodeJournal, File: FileReceipts})
	}
	if err != nil {
		return nil, &Error{Code: CodeJournal, File: FileReceipts}
	}
	if f.Long > 0 {
		return nil, &Error{Code: CodeJournal, File: FileReceipts, Line: f.Long}
	}
	if f.Cut {
		fmt.Fprintf(stderr, "journal: %s line %d has no line feed; the file was cut there, and the line is left out\n", FileReceipts, len(f.Lines)+1)
	}
	if f.Lines == nil {
		return [][]byte{}, nil
	}
	return f.Lines, nil
}

// ReadHeld reads which deliveries the journal in dir still holds, not yet fetched: the receipt id
// each held file is named for, read from its name alone, so no held file is opened and no body is
// read. known is false when dir has no held directory, as a copy of receipts.jsonl alone: what is
// still queued is then not known. A held that is not a directory, or is a link to one, is refused as
// a window refuses it at start, and one that cannot be listed is error journal, naming held. reconcile
// reads it without the lock, as it reads receipts.jsonl, so on a running window a fetch under way
// between the two reads can show its delivery as no longer held and not yet recorded.
func ReadHeld(dir string) (held map[string]bool, known bool, err error) {
	path := filepath.Join(dir, DirHeld)
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		if fi, lerr := os.Lstat(path); lerr == nil && !fi.IsDir() {
			return nil, false, lines.NotRegular(&Error{Code: CodeJournal, File: DirHeld})
		}
		return nil, false, &Error{Code: CodeJournal, File: DirHeld}
	}
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil || !fi.IsDir() {
		return nil, false, lines.NotRegular(&Error{Code: CodeJournal, File: DirHeld})
	}
	entries, err := f.ReadDir(-1)
	if err != nil {
		return nil, false, &Error{Code: CodeJournal, File: DirHeld}
	}
	held = map[string]bool{}
	for _, e := range entries {
		held[canonical.HashPrefix+e.Name()] = true
	}
	return held, true, nil
}

// maxLine is the longest line ReadReceipts reads: local.MaxReply, the most a window replies with.
// It holds any receipt a window writes: a close receipt too, since a window writes none that would
// not fit in a reply.
const maxLine = 4 << 20

// AddJudged appends lines, a judged receipt's judge records, to judged/<hex of receiptID>.jsonl,
// synced, making the directory, mode 0700, and the file, mode 0600, on first use. A failed append is
// a failed journal write (journal-synced).
func (j *Journal) AddJudged(receiptID string, lines [][]byte) error {
	if !isHash(receiptID) {
		return &Error{Code: CodeJournal, File: DirJudged}
	}
	rel := filepath.Join(DirJudged, strings.TrimPrefix(receiptID, canonical.HashPrefix)+".jsonl")
	var b []byte
	for _, l := range lines {
		if bytes.IndexByte(l, '\n') >= 0 {
			return &Error{Code: CodeJournal, File: rel}
		}
		b = append(append(b, l...), '\n')
	}
	if len(b) == 0 {
		return nil
	}
	if err := os.Mkdir(j.path(DirJudged), 0o700); err == nil {
		if err := syncDir(j.dir); err != nil {
			return &Error{Code: CodeJournal, File: DirJudged}
		}
	} else if !errors.Is(err, fs.ErrExist) {
		return &Error{Code: CodeJournal, File: DirJudged}
	} else if err := realDir(j.dir, DirJudged); err != nil {
		return err
	}
	if err := j.disk.Append(j.path(rel), b); err != nil {
		return fileErr(rel, err)
	}
	return nil
}
