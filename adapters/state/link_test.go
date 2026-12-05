package state_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/orilloai/placket/adapters/internal/lines"
	"github.com/orilloai/placket/adapters/state"
)

// outsideFile writes b to a file outside any state directory, and returns its path and a check that
// it still holds b.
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

// link puts a symbolic link to target at the directory's file name, in place of what was there.
func link(t *testing.T, dir, name, target string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := os.Symlink(target, p); err != nil {
		t.Fatal(err)
	}
}

// refusedLink checks that err is code state naming the file name, in which errors.Is finds
// lines.ErrNotRegular.
func refusedLink(t *testing.T, what string, err error, name string) {
	t.Helper()
	var e *state.Error
	if !errors.As(err, &e) || *e != (state.Error{Code: state.CodeState, File: name}) || err.Error() != "state: state" ||
		!errors.Is(err, lines.ErrNotRegular) {
		t.Fatalf("%s: got %v, want state naming %s, not a regular file", what, err, name)
	}
}

// TestLockRefusesALinkInPlaceOfALinesFile locks a state directory whose envelopes.jsonl,
// delivered.jsonl, kept.jsonl or salts.jsonl is a symbolic link to a file outside it with no final
// line feed, which the repair would cut: Lock is refused, naming the file, and the outside file is
// left as it was.
func TestLockRefusesALinkInPlaceOfALinesFile(t *testing.T) {
	t.Parallel()
	for _, name := range []string{state.FileEnvelopes, state.FileDelivered, state.FileKept, state.FileSalts} {
		path := filepath.Join(t.TempDir(), "s")
		var stderr bytes.Buffer
		d := open(t, path, &stderr)
		target, same := outsideFile(t, "{}\n{\"cut\"")
		link(t, path, name, target)
		refusedLink(t, name, d.Lock(), name)
		same(name)
		if stderr.Len() != 0 {
			t.Fatalf("%s: stderr %q", name, stderr.String())
		}
	}
}

// TestAppendsRefuseALinkInPlaceOfTheirFile appends to a locked state directory whose
// envelopes.jsonl, delivered.jsonl, kept.jsonl or salts.jsonl became a symbolic link to a file
// outside it: each is refused, naming the file, and nothing is appended through the link; and the
// reads of each file refuse the link too.
func TestAppendsRefuseALinkInPlaceOfTheirFile(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "s")
	d := open(t, path, &bytes.Buffer{})
	if err := d.Lock(); err != nil {
		t.Fatal(err)
	}
	defer d.Unlock()
	for _, c := range []struct {
		name string
		add  func() error
		read func() error
	}{
		{state.FileEnvelopes, func() error { return d.AddEnvelope(1, hash("a")) }, func() error { _, err := d.Envelopes(); return err }},
		{state.FileDelivered, func() error { return d.AddDelivered([]byte(`{"payload":"x"}`)) }, func() error { _, err := d.Delivered(); return err }},
		{state.FileKept, func() error { return d.Keep([]byte(`{"a":1}`)) }, func() error { _, err := d.Kept(); return err }},
		{state.FileSalts, func() error { return d.AddSalt(hash("b"), "00") }, func() error { _, err := d.Salts(); return err }},
	} {
		target, same := outsideFile(t, "{}\n")
		link(t, path, c.name, target)
		refusedLink(t, "append to "+c.name, c.add(), c.name)
		refusedLink(t, "read of "+c.name, c.read(), c.name)
		same(c.name)
	}
}

// TestSmallFilesRefuseALink reads and writes through a symbolic link in place of the actor, seq,
// lock, close.json, view.json and acceptance.json files: each is refused, naming the file, and the
// outside file is left as it was.
func TestSmallFilesRefuseALink(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "s")
	open(t, path, &bytes.Buffer{})
	target, same := outsideFile(t, actor+"\n")
	link(t, path, state.FileActor, target)
	_, err := state.Read(path)
	refusedLink(t, "Read of an actor link", err, state.FileActor)
	_, err = state.Open(path, actor, &bytes.Buffer{})
	refusedLink(t, "Open of an actor link", err, state.FileActor)
	same("an actor link")

	path = filepath.Join(t.TempDir(), "s")
	d := open(t, path, &bytes.Buffer{})
	target, same = outsideFile(t, "7\n")
	link(t, path, state.FileSeq, target)
	_, err = d.Seq()
	refusedLink(t, "a seq link", err, state.FileSeq)
	same("a seq link")

	target, same = outsideFile(t, "")
	link(t, path, state.FileLock, target)
	refusedLink(t, "Lock of a lock link", d.Lock(), state.FileLock)
	_, err = state.Open(path, actor, &bytes.Buffer{})
	refusedLink(t, "Open of a lock link", err, state.FileLock)
	same("a lock link")

	path = filepath.Join(t.TempDir(), "s")
	d = open(t, path, &bytes.Buffer{})
	target, same = outsideFile(t, `{"close"`)
	link(t, path, state.FileClose, target)
	refusedLink(t, "a close.json link", d.KeepClose([]byte(`{"close":1}`)), state.FileClose)
	same("a close.json link")

	target, same = outsideFile(t, "{}\n")
	link(t, path, state.FileView, target)
	_, _, err = d.View()
	refusedLink(t, "a view.json link", err, state.FileView)
	_, _, err = state.Accepted(path)
	refusedLink(t, "Accepted of a view.json link", err, state.FileView)
	same("a view.json link")
}
