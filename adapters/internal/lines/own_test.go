package lines_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/orilloai/placket/adapters/internal/lines"
)

// TestOwnNeverFollowsALink opens, reads and appends through a symbolic link to a regular file, a
// dangling one, a FIFO and a directory: each is ErrNotRegular, the FIFO is never waited on, and
// the file the link names is left as it was. A regular file is opened, read and appended to, and a
// missing one is fs.ErrNotExist, or made when the flags say so.
func TestOwnNeverFollowsALink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, []byte("ab\ncd"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "none"), dangling); err != nil {
		t.Fatal(err)
	}
	fifo := filepath.Join(dir, "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{link, dangling, fifo, sub} {
		for _, flag := range []int{os.O_RDONLY, os.O_RDWR, os.O_WRONLY | os.O_APPEND, os.O_RDWR | os.O_CREATE} {
			if f, err := lines.OpenOwn(p, flag, 0o600); !errors.Is(err, lines.ErrNotRegular) {
				if f != nil {
					_ = f.Close()
				}
				t.Fatalf("%s, flag %#x: got %v, want ErrNotRegular", filepath.Base(p), flag, err)
			}
		}
		if _, err := lines.ReadOwn(p, 4); !errors.Is(err, lines.ErrNotRegular) {
			t.Fatalf("ReadOwn of %s: got %v, want ErrNotRegular", filepath.Base(p), err)
		}
		if _, _, err := lines.ReadAllOwn(p, 4); !errors.Is(err, lines.ErrNotRegular) {
			t.Fatalf("ReadAllOwn of %s: got %v, want ErrNotRegular", filepath.Base(p), err)
		}
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "ab\ncd" {
		t.Fatalf("the file the link names holds %q, %v", b, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "none")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the dangling link's name was made: %v", err)
	}

	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, []byte("ab\ncd"), 0o600); err != nil {
		t.Fatal(err)
	}
	if f, err := lines.ReadOwn(file, 4); err != nil || len(f.Lines) != 1 || string(f.Lines[0]) != "ab" || !f.Cut {
		t.Fatalf("ReadOwn of a regular file: got %q, cut %v, %v", f.Lines, f.Cut, err)
	}
	if b, ok, err := lines.ReadAllOwn(file, 5); err != nil || !ok || string(b) != "ab\ncd" {
		t.Fatalf("ReadAllOwn of a regular file: got %q, %v, %v", b, ok, err)
	}
	if _, ok, err := lines.ReadAllOwn(file, 4); err != nil || ok {
		t.Fatalf("ReadAllOwn past the cap: got %v, %v", ok, err)
	}
	f, err := lines.OpenOwn(file, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, werr := f.Write([]byte("\n"))
	if err := errors.Join(werr, f.Close()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); string(b) != "ab\ncd\n" {
		t.Fatalf("an append holds %q", b)
	}
	if _, err := lines.ReadOwn(filepath.Join(dir, "none"), 4); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ReadOwn of a missing file: got %v", err)
	}
	made := filepath.Join(dir, "made")
	f, err = lines.OpenOwn(made, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if fi, err := os.Lstat(made); err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
		t.Fatalf("a file made by OpenOwn: %v, %v", fi, err)
	}
}
